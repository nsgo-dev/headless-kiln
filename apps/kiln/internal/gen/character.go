package gen

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/game/pkg/loaderr"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/formspec"
)

// CharacterVersion is the *.character.yaml version kiln reads.
const CharacterVersion = 1

// Views a turnaround can draw, front first.
var CharacterViews = []string{"front", "back", "left", "right", "left_front", "right_front"}

// DefaultViews are drawn when a character names none.
var DefaultViews = []string{"front", "back", "left", "right"}

// Character is a *.character.yaml file: who to draw, turned into the prompts of kiln gen turnaround and kiln character.
type Character struct {
	Version     int            `yaml:"version"`
	Name        string         `yaml:"name"`
	Description string         `yaml:"description"`
	Style       string         `yaml:"style"`
	Height      float64        `yaml:"height"`
	Palette     []string       `yaml:"palette"`
	Hair        string         `yaml:"hair"`
	Outfit      []string       `yaml:"outfit"`
	Props       []string       `yaml:"props"`
	Avoid       []string       `yaml:"avoid"`
	Views       []string       `yaml:"views"`
	Pose        string         `yaml:"pose"`
	Image       CharacterImage `yaml:"image"`
	Mesh        CharacterMesh  `yaml:"mesh"`
}

// CharacterImage picks the image model and its settings.
type CharacterImage struct {
	Model   string `yaml:"model"`
	Size    string `yaml:"size"`
	Quality string `yaml:"quality"`
}

// CharacterMesh picks the image-to-3D model and its settings.
type CharacterMesh struct {
	Model string `yaml:"model"`
	Faces int    `yaml:"faces"`
	PBR   *bool  `yaml:"pbr"`
}

// Defaults of a character.
const (
	DefaultHeight     = 1.6
	DefaultImageSize  = "1024x1536"
	DefaultQuality    = "high"
	DefaultCharPose   = "a"
	defaultMeshFormat = "GLB"
)

// DefaultCharFaces keeps a character within a hero game budget that rigging and real-time rendering handle, where Hunyuan's own default is several hundred thousand faces.
const DefaultCharFaces = 100000

var yamlLine = regexp.MustCompile(`^line (\d+): (.*)$`)

// ParseCharacter decodes a *.character.yaml strictly, fills its defaults and checks it.
func ParseCharacter(file string, data []byte) (*Character, []diag.Diagnostic) {
	var c Character
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && !errors.Is(err, io.EOF) {
		var te *yaml.TypeError
		var ds []diag.Diagnostic
		msgs := []string{err.Error()}
		if errors.As(err, &te) {
			msgs = te.Errors
		}
		for _, m := range msgs {
			d := diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Message: strings.TrimPrefix(m, "yaml: ")}
			if sm := yamlLine.FindStringSubmatch(d.Message); sm != nil {
				d.Line, _ = strconv.Atoi(sm[1])
				d.Message = sm[2]
			}
			ds = append(ds, d)
		}
		return nil, ds
	}
	var ds []diag.Diagnostic
	bad := func(field, fix, format string, args ...any) {
		line, col := loaderr.FindField(data, field)
		ds = append(ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeSchema, Stage: diag.StageSchema, File: file, Line: line, Column: col, Field: field, Message: fmt.Sprintf(format, args...), Fix: fix})
	}
	if c.Version != CharacterVersion {
		bad("version", fmt.Sprintf("set version: %d", CharacterVersion), "version is %d; kiln reads character files of version %d", c.Version, CharacterVersion)
	}
	if strings.TrimSpace(c.Name) == "" {
		bad("name", "name the character", "the character has no name")
	}
	if strings.TrimSpace(c.Description) == "" {
		bad("description", "describe the character in a sentence or two", "the character has no description")
	}
	if c.Height == 0 {
		c.Height = DefaultHeight
	}
	if c.Height < 0.05 || c.Height > 100 {
		bad("height", "give the standing height in metres", "height %g m is outside 0.05-100", c.Height)
	}
	if c.Pose == "" {
		c.Pose = DefaultCharPose
	}
	if c.Pose != "a" && c.Pose != "t" {
		bad("pose", "use a or t", "unknown pose %q", c.Pose)
	}
	if len(c.Views) == 0 {
		c.Views = slices.Clone(DefaultViews)
	}
	seen := map[string]bool{}
	for _, v := range c.Views {
		if !slices.Contains(CharacterViews, v) {
			bad("views", "use "+strings.Join(CharacterViews, ", "), "unknown view %q", v)
		} else if seen[v] {
			bad("views", "list each view once", "view %s is listed twice", v)
		}
		seen[v] = true
	}
	if !seen["front"] {
		bad("views", "add front: the other views are drawn from it", "views must include front")
	}
	for _, p := range c.Palette {
		if strings.TrimSpace(p) == "" {
			bad("palette", "give each colour as #rrggbb or a word", "the palette has an empty colour")
		}
	}
	if c.Image.Size == "" {
		c.Image.Size = DefaultImageSize
	}
	if err := ValidImageSize(c.Image.Size); err != nil {
		bad("image.size", "write WxH such as 1024x1536, or auto", "%v", err)
	}
	if c.Image.Quality == "" {
		c.Image.Quality = DefaultQuality
	}
	if c.Mesh.Model != "" && !slices.Contains(HunyuanModels, c.Mesh.Model) {
		bad("mesh.model", "use "+strings.Join(HunyuanModels, ", "), "unknown mesh model %q", c.Mesh.Model)
	}
	if c.Mesh.Faces != 0 && (c.Mesh.Faces < 3000 || c.Mesh.Faces > 1500000) {
		bad("mesh.faces", "give 3000-1500000, or leave it out for 100000", "faces %d is outside 3000-1500000", c.Mesh.Faces)
	}
	if len(ds) > 0 {
		diag.Sort(ds)
		return nil, ds
	}
	return &c, nil
}

// Subject is the character's description as the prompts state it.
func (c *Character) Subject() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s.", strings.TrimSpace(c.Name), strings.TrimSuffix(strings.TrimSpace(c.Description), "."))
	if c.Style != "" {
		fmt.Fprintf(&b, "\nStyle: %s.", strings.TrimSuffix(strings.TrimSpace(c.Style), "."))
	}
	if c.Hair != "" {
		fmt.Fprintf(&b, "\nHair: %s.", strings.TrimSuffix(strings.TrimSpace(c.Hair), "."))
	}
	if len(c.Outfit) > 0 {
		fmt.Fprintf(&b, "\nOutfit: %s.", strings.Join(c.Outfit, "; "))
	}
	if len(c.Props) > 0 {
		fmt.Fprintf(&b, "\nProps, held or worn by the character, never drawn beside the figure: %s.", strings.Join(c.Props, "; "))
	}
	if len(c.Palette) > 0 {
		fmt.Fprintf(&b, "\nColour palette: %s.", strings.Join(c.Palette, ", "))
	}
	return b.String()
}

// viewText says where the camera is for each view, in the character's own left and right.
var viewText = map[string]string{
	"front":       "front view: the character faces the camera directly",
	"back":        "back view: seen directly from behind, the back of the head and outfit fully visible, the face not visible",
	"left":        "left side view: an exact profile seen from the character's left side, the character facing the left edge of the image",
	"right":       "right side view: an exact profile seen from the character's right side, the character facing the right edge of the image",
	"left_front":  "three-quarter view from the character's front left, turned 45 degrees",
	"right_front": "three-quarter view from the character's front right, turned 45 degrees",
}

// poseText is the pose every view shares.
var poseText = map[string]string{
	"a": "standing upright in a neutral A-pose: arms straight and angled about 45 degrees down and away from the body, palms facing the thighs, fingers together, legs straight and slightly apart, feet flat, neutral expression, mouth closed",
	"t": "standing upright in a neutral T-pose: arms straight out to the sides at shoulder height, palms down, legs straight and slightly apart, feet flat, neutral expression, mouth closed",
}

// ViewPrompt is the prompt for one view of a turnaround. The front is generated from the subject; every other view edits the front image, so it describes the view and repeats the subject to keep details. The scaffolding (pose, whole figure, orthographic, plain white background) is always added, since a mesh reconstruction needs it.
func ViewPrompt(subject, view, pose string, avoid []string) string {
	if pose == "" {
		pose = DefaultCharPose
	}
	var b strings.Builder
	if view == "front" {
		b.WriteString("Character turnaround reference sheet, single figure, ")
	} else {
		b.WriteString("The same character as in the reference image, identical design, face, proportions, colours, outfit, accessories and props; redraw it as the ")
	}
	b.WriteString(viewText[view])
	b.WriteString(".\n")
	b.WriteString(strings.TrimSpace(subject))
	b.WriteString("\nPose: ")
	b.WriteString(poseText[pose])
	b.WriteString(".\nFraming: the whole figure from the top of the head to the soles of the feet, centred, nothing cropped, orthographic camera at chest height, no perspective distortion, same scale as a model sheet.\n")
	b.WriteString("Background: plain pure white (#FFFFFF), no floor, no shadow, no scenery, no text, no labels, no watermark, no border.\n")
	b.WriteString("Lighting: even, soft and frontal, so colours read true.\n")
	avoidAll := append([]string{"extra limbs", "extra fingers", "multiple characters", "cropped feet", "dynamic pose", "motion blur"}, avoid...)
	b.WriteString("Avoid: ")
	b.WriteString(strings.Join(avoidAll, ", "))
	b.WriteString(".")
	return b.String()
}

var characterFormat = sync.OnceValues(func() (*formspec.Format, error) {
	words := formspec.List(formspec.Str())
	root, _, err := formspec.FromStruct(reflect.TypeFor[Character](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Character" {
				return "File"
			}
			return strings.TrimPrefix(n, "Character")
		},
		Notes: map[string]formspec.Note{
			"Character.version":      {Required: true, Doc: "1"},
			"Character.name":         {Required: true},
			"Character.description":  {Required: true, Doc: "who they are and what they look like"},
			"Character.style":        {Doc: "art style, such as anime game character, cel shaded"},
			"Character.height":       {Default: "1.6", Unit: "m", Doc: "standing height; kiln character scales the model to it"},
			"Character.palette":      {Type: words, Doc: "#rrggbb or colour words"},
			"Character.outfit":       {Type: words, Doc: "garment layers"},
			"Character.props":        {Type: words},
			"Character.avoid":        {Type: words, Doc: "what no view may show"},
			"Character.views":        {Type: formspec.List(formspec.Enum(CharacterViews...)), Default: "[front,back,left,right]", Doc: "front is generated, the others edited from it"},
			"Character.pose":         {Default: "a", Enum: []string{"a", "t"}},
			"CharacterImage.model":   {Default: "gpt-image-2"},
			"CharacterImage.size":    {Default: DefaultImageSize, Doc: "WxH or auto"},
			"CharacterImage.quality": {Default: DefaultQuality, Doc: "low, medium, high or auto"},
			"CharacterMesh.model":    {Default: "hy-3d-3.1", Enum: HunyuanModels},
			"CharacterMesh.faces":    {Doc: "3000-1500000; 100000 when absent, the provider's default for hy-3d-express"},
			"CharacterMesh.pbr":      {Default: "true", Doc: "PBR materials"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "character",
		Title: "kiln character: *.character.yaml, a character described for kiln gen turnaround and kiln character, which generate its views, model, scene and turntable",
		Notes: []string{
			"Every view is prompted in the file's pose, whole, orthographic, on plain white; the front is generated and the others edited from it.",
			"Types: s string, i integer, n number, b bool, [t] list. ! required, =default, a|b choice.",
		},
		Root: root,
		Example: `version: 1
name: Mira
description: a young tide healer with a calm smile
style: anime game character, cel shaded
height: 1.6
palette: ["#2b6f9e", "#f4efe6", "#d9a441"]
hair: long silver-blue hair in a low ponytail
outfit: [white hooded robe with blue trim, brown leather boots]
props: [short coral staff]
avoid: [weapons other than the staff]
`,
	}, nil
})

// CharacterFormat returns the description of *.character.yaml, read from the Go types ParseCharacter decodes.
func CharacterFormat() (*formspec.Format, error) { return characterFormat() }
