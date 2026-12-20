package mediaachieve

import (
	"fmt"
	"image/color"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"go.yaml.in/yaml/v3"
)

// Frame shapes an icon's backdrop takes.
const (
	FrameNone   = "none"
	FrameSquare = "square"
	FrameRound  = "round"
	FrameCircle = "circle"
	// FrameHex is a pointy-top hexagon. kiln abilityicons draws it; the achievement manifest does not offer it, so Frames leaves it out.
	FrameHex = "hex"
)

// Frames lists the frame shapes.
var Frames = []string{FrameNone, FrameSquare, FrameRound, FrameCircle}

// MaxAchievements bounds the entries of one manifest.
const MaxAchievements = 1000

// Manifest is the file kiln icon -achievement reads: the achievements of one game.
type Manifest struct {
	Achievements []Entry `yaml:"achievements"`
}

// Entry is one achievement.
type Entry struct {
	ID     string `yaml:"id"`
	Name   string `yaml:"name"`
	Model  string `yaml:"model"`
	Scene  string `yaml:"scene"`
	Image  string `yaml:"image"`
	Rarity string `yaml:"rarity"`
	Frame  string `yaml:"frame"`
	BG     string `yaml:"bg"`
	Hidden bool   `yaml:"hidden"`
	// Line and Column place the entry in its file, 1-based.
	Line   int `yaml:"-"`
	Column int `yaml:"-"`
}

// Source is the entry's art file and which key named it, "" when it has none.
func (e Entry) Source() (key, path string) {
	switch {
	case e.Model != "":
		return "model", e.Model
	case e.Scene != "":
		return "scene", e.Scene
	case e.Image != "":
		return "image", e.Image
	}
	return "", ""
}

// BGColor is the entry's bg colour; ok is false when it has none.
func (e Entry) BGColor() (color.RGBA, bool) {
	c, err := parseHex(e.BG)
	return c, err == nil && e.BG != ""
}

// Error is a manifest problem at a place in its file.
type Error struct {
	File         string
	Line, Column int
	Msg          string
}

func (e *Error) Error() string {
	switch {
	case e.Line > 0 && e.Column > 0:
		return fmt.Sprintf("%s:%d:%d: %s", e.File, e.Line, e.Column, e.Msg)
	case e.Line > 0:
		return fmt.Sprintf("%s:%d: %s", e.File, e.Line, e.Msg)
	}
	return e.File + ": " + e.Msg
}

var (
	idPattern   = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)
	yamlLineErr = regexp.MustCompile(`^(?:yaml: )?line (\d+): (.*)$`)
)

// ParseManifest decodes a YAML or JSON manifest strictly, a mapping with an achievements list or that list alone, and checks every entry; file names the file in errors, which carry the line and column of what they are about.
func ParseManifest(file string, data []byte) (*Manifest, error) {
	fail := func(n *yaml.Node, format string, args ...any) error {
		e := &Error{File: file, Msg: fmt.Sprintf(format, args...)}
		if n != nil {
			e.Line, e.Column = n.Line, n.Column
		}
		return e
	}
	var root yaml.Node
	if err := yaml.Unmarshal(data, &root); err != nil {
		return nil, yamlError(file, err)
	}
	if root.Kind == 0 || len(root.Content) == 0 {
		return nil, fail(nil, "the file is empty")
	}
	doc := root.Content[0]
	list := doc
	switch doc.Kind {
	case yaml.MappingNode:
		list = nil
		for i := 0; i+1 < len(doc.Content); i += 2 {
			k := doc.Content[i]
			if k.Value != "achievements" {
				return nil, fail(k, "unknown key %q: a manifest holds only achievements", k.Value)
			}
			list = doc.Content[i+1]
		}
		if list == nil {
			return nil, fail(doc, "no achievements list")
		}
	case yaml.SequenceNode:
	default:
		return nil, fail(doc, "expected a mapping with an achievements list, or the list")
	}
	if list.Kind != yaml.SequenceNode {
		return nil, fail(list, "achievements must be a list")
	}
	if len(list.Content) == 0 {
		return nil, fail(list, "achievements lists no achievement")
	}
	if len(list.Content) > MaxAchievements {
		return nil, fail(list, "%d achievements, more than %d", len(list.Content), MaxAchievements)
	}
	keys := entryKeys()
	m := &Manifest{}
	ids := map[string]*yaml.Node{}
	for _, item := range list.Content {
		if item.Kind != yaml.MappingNode {
			return nil, fail(item, "an achievement must be a mapping of %s", strings.Join(keys, ", "))
		}
		field := map[string]*yaml.Node{}
		for i := 0; i+1 < len(item.Content); i += 2 {
			k := item.Content[i]
			if !slices.Contains(keys, k.Value) {
				return nil, fail(k, "unknown key %q; an achievement takes %s", k.Value, strings.Join(keys, ", "))
			}
			field[k.Value] = item.Content[i+1]
		}
		var e Entry
		if err := item.Decode(&e); err != nil {
			return nil, yamlError(file, err)
		}
		e.Line, e.Column = item.Line, item.Column
		at := func(key string) *yaml.Node {
			if n, ok := field[key]; ok {
				return n
			}
			return item
		}
		if e.ID == "" {
			return nil, fail(at("id"), "an achievement needs an id")
		}
		if !idPattern.MatchString(e.ID) {
			return nil, fail(at("id"), "id %q must be letters, digits, _, . and -, not starting with . or -", e.ID)
		}
		folded := strings.ToLower(e.ID)
		if prev, dup := ids[folded]; dup {
			return nil, fail(at("id"), "id %q repeats the id at line %d (ids differing only in case would share a file)", e.ID, prev.Line)
		}
		ids[folded] = at("id")
		var sources []string
		for _, k := range []string{"model", "scene", "image"} {
			if n, ok := field[k]; ok && n.Value != "" {
				sources = append(sources, k)
			}
		}
		if len(sources) > 1 {
			return nil, fail(at(sources[1]), "achievement %q names both %s and %s; give one", e.ID, sources[0], sources[1])
		}
		if len(sources) == 0 && !e.Hidden {
			return nil, fail(item, "achievement %q needs a model, scene or image, or hidden: true", e.ID)
		}
		if e.Rarity != "" {
			r, err := mediatexdelight.ParseIconRarity(e.Rarity)
			if err != nil {
				return nil, fail(at("rarity"), "rarity %v", err)
			}
			e.Rarity = r
		}
		if e.Frame != "" {
			f := strings.ToLower(strings.TrimSpace(e.Frame))
			if !slices.Contains(Frames, f) {
				return nil, fail(at("frame"), "frame must be %s, got %q", strings.Join(Frames, ", "), e.Frame)
			}
			e.Frame = f
		}
		if e.BG != "" {
			if _, err := parseHex(e.BG); err != nil {
				return nil, fail(at("bg"), "bg %v", err)
			}
		}
		m.Achievements = append(m.Achievements, e)
	}
	return m, nil
}

// yamlError places a yaml.v3 error at the line it names.
func yamlError(file string, err error) error {
	msg := strings.TrimPrefix(err.Error(), "yaml: unmarshal errors:\n")
	msg = strings.TrimSpace(strings.SplitN(msg, "\n", 2)[0])
	if m := yamlLineErr.FindStringSubmatch(msg); m != nil {
		line, _ := strconv.Atoi(m[1])
		return &Error{File: file, Line: line, Msg: m[2]}
	}
	return &Error{File: file, Msg: strings.TrimPrefix(msg, "yaml: ")}
}

func parseHex(s string) (color.RGBA, error) {
	h := strings.TrimPrefix(strings.TrimSpace(s), "#")
	v, err := strconv.ParseUint(h, 16, 32)
	if len(h) != 6 || err != nil {
		return color.RGBA{}, fmt.Errorf("must be a #rrggbb colour, got %q", s)
	}
	return color.RGBA{R: uint8(v >> 16), G: uint8(v >> 8), B: uint8(v), A: 255}, nil
}

var (
	formatOnce sync.Once
	formatDesc *formspec.Format
	formatErr  error
)

// entryKeys are the keys an achievement takes, read from its description so the parser and kiln spec agree.
var entryKeys = sync.OnceValue(func() []string {
	f, err := Format()
	if err != nil {
		panic(err)
	}
	achievements, _ := f.Root.Field("achievements")
	return achievements.Type.Elem.Obj.Keys()
})

// Format describes the manifest kiln icon -achievement reads, reflected from Manifest, for kiln spec achievements.
func Format() (*formspec.Format, error) {
	formatOnce.Do(func() {
		root, _, err := formspec.FromStruct(reflect.TypeFor[Manifest](), formspec.StructOptions{
			Name: func(n string) string {
				if n == "Manifest" {
					return "File"
				}
				return "Achievement"
			},
			Notes: map[string]formspec.Note{
				"Manifest.achievements": {Required: true, Doc: "written in this order"},
				"Entry.id":              {Required: true, Doc: "the store's API name; names the files"},
				"Entry.name":            {Doc: "contact sheet label"},
				"Entry.model":           {Doc: "*.glb, *.sculpt.yaml, *.cad.yaml or *.assembly.yaml to render"},
				"Entry.scene":           {Doc: "*.scene.yaml to render"},
				"Entry.image":           {Doc: "PNG or JPEG art, framed as is"},
				"Entry.rarity":          {Enum: []string{"none", "common", "uncommon", "rare", "epic", "legendary"}, Default: "-rarity", Doc: "backdrop and border colours"},
				"Entry.frame":           {Enum: Frames, Default: FrameSquare},
				"Entry.bg":              {Doc: "#rrggbb backdrop, over rarity's"},
				"Entry.hidden":          {Default: "false", Doc: "the locked icon is the hidden placeholder; art optional"},
			},
		})
		if err != nil {
			formatErr = err
			return
		}
		formatDesc = &formspec.Format{
			Name:  "achievements",
			Title: "kiln achievements: *.achievements.yaml or .json, a game's achievements that kiln icon -achievement draws unlocked and locked at a store's sizes; run with kiln icon -achievement <file> -platform steam",
			Notes: []string{
				"Paths resolve against this file's directory. Types: s string, b bool, [t] list. ! required, =default.",
				"Each achievement gives one of model, scene or image, or is hidden. Ids are unique ignoring case.",
			},
			Root:    root,
			BareKey: "achievements",
			Example: `achievements:
  - {id: FIRST_BLOOD, name: First Blood, model: sword.glb, rarity: common}
  - {id: TREASURE, name: Treasure Hunter, image: chest.png, frame: round, bg: "#3a2a10"}
  - {id: SECRET_ENDING, name: Secret Ending, hidden: true}
`,
		}
	})
	return formatDesc, formatErr
}
