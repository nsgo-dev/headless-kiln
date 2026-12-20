// Package portrait is the engine behind kiln portrait: the *.portrait.yaml file of characters and their expressions, the expression presets bound to a model's morph target names, the head, bust and full framings measured from the rig, and the portrait atlas, its sidecar, NSGo Game's visual novel cast file and the contact sheet.
package portrait

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/nsgo-game/pkg/vn"
	"go.yaml.in/yaml/v3"
)

// Version is the *.portrait.yaml schema version.
const Version = 1

// Limits of a portrait file.
const (
	MaxCharacters  = 64
	MaxExpressions = 64
	// MaxHeadAngle and MaxEyeAngle bound a pose's head and eye turns in degrees.
	MaxHeadAngle = 60.0
	MaxEyeAngle  = 40.0
	// MaxWeight bounds a morph target weight's magnitude.
	MaxWeight = 2.0
)

// File is a *.portrait.yaml: the characters a run draws, each a model and its expressions, the expressions characters without their own share, and the cast's stage slots.
type File struct {
	Version     int          `yaml:"version"`
	Slots       []vn.Slot    `yaml:"slots,omitempty"`
	Expressions []Expression `yaml:"expressions,omitempty"`
	Characters  []Character  `yaml:"characters,omitempty"`
}

// Character is one cast member: its model and the fields of its vn.Character.
type Character struct {
	ID          string       `yaml:"id"`
	Name        string       `yaml:"name,omitempty"`
	Color       string       `yaml:"color,omitempty"`
	Slot        string       `yaml:"slot,omitempty"`
	Model       string       `yaml:"model"`
	Default     string       `yaml:"default,omitempty"`
	Expressions []Expression `yaml:"expressions,omitempty"`
}

// Expression is one portrait: a preset, morph target weights over it and a head and eye pose.
type Expression struct {
	Name    string             `yaml:"name"`
	Preset  string             `yaml:"preset,omitempty"`
	Weights map[string]float64 `yaml:"weights,omitempty"`
	Head    *Turn              `yaml:"head,omitempty"`
	Eyes    *Turn              `yaml:"eyes,omitempty"`
}

// Turn is a pose's turn in degrees: yaw toward the character's own left, pitch up and roll toward its own left shoulder.
type Turn struct {
	Yaw   float64 `yaml:"yaw,omitempty"`
	Pitch float64 `yaml:"pitch,omitempty"`
	Roll  float64 `yaml:"roll,omitempty"`
}

// tokenPattern is what ids and expression names are made of, so a frame name and a VN line tag read them as one word.
var tokenPattern = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]*$`)

// CheckToken reports whether s can be an id or an expression name.
func CheckToken(what, s string) error {
	if !tokenPattern.MatchString(s) {
		return fmt.Errorf("%s %q must be letters, digits, _, . and -, not starting with . or -", what, s)
	}
	return nil
}

// Parse decodes a *.portrait.yaml strictly and checks it; file names it in errors.
func Parse(file string, data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("%s: the file is empty", file)
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("%s: keep one YAML document in the file", file)
	}
	if err := f.Check(); err != nil {
		return nil, fmt.Errorf("%s: %w", file, err)
	}
	return &f, nil
}

// Check validates f against the schema: the version, unique ids, known presets, finite weights and turns in range, and expressions every character has.
func (f *File) Check() error {
	if f.Version != Version {
		return fmt.Errorf("version: want %d, got %d", Version, f.Version)
	}
	if len(f.Characters) > MaxCharacters {
		return fmt.Errorf("characters: at most %d, got %d", MaxCharacters, len(f.Characters))
	}
	if err := CheckExpressions("expressions", f.Expressions); err != nil {
		return err
	}
	ids := map[string]bool{}
	for i, c := range f.Characters {
		at := fmt.Sprintf("characters[%d]", i)
		if err := CheckToken(at+".id", c.ID); err != nil {
			return err
		}
		if ids[c.ID] {
			return fmt.Errorf("%s.id: %q is given twice", at, c.ID)
		}
		ids[c.ID] = true
		if strings.TrimSpace(c.Model) == "" {
			return fmt.Errorf("%s.model: name the character's model file", at)
		}
		if err := CheckExpressions(at+".expressions", c.Expressions); err != nil {
			return err
		}
		if len(c.Expressions) == 0 && len(f.Expressions) == 0 {
			continue // the defaults
		}
		if c.Default != "" && !slices.ContainsFunc(f.CharacterExpressions(i), func(e Expression) bool { return e.Name == c.Default }) {
			return fmt.Errorf("%s.default: %q is none of the character's expressions", at, c.Default)
		}
	}
	return nil
}

// CharacterExpressions returns character i's expressions: its own, else the file's, else the default presets.
func (f *File) CharacterExpressions(i int) []Expression {
	if e := f.Characters[i].Expressions; len(e) > 0 {
		return e
	}
	if len(f.Expressions) > 0 {
		return f.Expressions
	}
	return PresetExpressions(DefaultPresets)
}

// PresetExpressions returns one expression per preset name.
func PresetExpressions(names []string) []Expression {
	out := make([]Expression, len(names))
	for i, n := range names {
		out[i] = Expression{Name: n}
	}
	return out
}

// CheckExpressions validates a list of expressions at path at.
func CheckExpressions(at string, es []Expression) error {
	if len(es) > MaxExpressions {
		return fmt.Errorf("%s: at most %d, got %d", at, MaxExpressions, len(es))
	}
	names := map[string]bool{}
	for j, e := range es {
		ep := fmt.Sprintf("%s[%d]", at, j)
		if err := CheckToken(ep+".name", e.Name); err != nil {
			return err
		}
		if names[e.Name] {
			return fmt.Errorf("%s.name: %q is given twice", ep, e.Name)
		}
		names[e.Name] = true
		preset := e.Preset
		if preset != "" && !IsPreset(preset) {
			return fmt.Errorf("%s.preset: unknown preset %q, want %s", ep, preset, strings.Join(Presets(), ", "))
		}
		if preset == "" && !IsPreset(e.Name) && len(e.Weights) == 0 && e.Head == nil && e.Eyes == nil {
			return fmt.Errorf("%s: %q is no preset (%s); give it a preset, weights or a pose", ep, e.Name, strings.Join(Presets(), ", "))
		}
		for _, k := range sortedKeys(e.Weights) {
			w := e.Weights[k]
			if strings.TrimSpace(k) == "" {
				return fmt.Errorf("%s.weights: a morph target name is empty", ep)
			}
			if math.IsNaN(w) || math.IsInf(w, 0) || math.Abs(w) > MaxWeight {
				return fmt.Errorf("%s.weights.%s: must be finite and within ±%g, got %v", ep, k, MaxWeight, w)
			}
		}
		if err := checkTurn(ep+".head", e.Head, MaxHeadAngle); err != nil {
			return err
		}
		if err := checkTurn(ep+".eyes", e.Eyes, MaxEyeAngle); err != nil {
			return err
		}
		if e.Eyes != nil && e.Eyes.Roll != 0 {
			return fmt.Errorf("%s.eyes.roll: eyes take only yaw and pitch", ep)
		}
	}
	return nil
}

func checkTurn(at string, t *Turn, limit float64) error {
	if t == nil {
		return nil
	}
	for _, v := range []struct {
		name string
		v    float64
	}{{"yaw", t.Yaw}, {"pitch", t.Pitch}, {"roll", t.Roll}} {
		if math.IsNaN(v.v) || math.IsInf(v.v, 0) || math.Abs(v.v) > limit {
			return fmt.Errorf("%s.%s: must be finite and within ±%g degrees, got %v", at, v.name, limit, v.v)
		}
	}
	return nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

var (
	formatOnce sync.Once
	formatDesc *formspec.Format
	formatErr  error
)

// Format describes the *.portrait.yaml file for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	formatOnce.Do(func() {
		root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
			Notes: map[string]formspec.Note{
				"File.version":          {Required: true, Doc: "1"},
				"File.slots":            {Doc: "the cast's stage slots; default left 0.2, center 0.5, right 0.8"},
				"File.expressions":      {Doc: "for characters without their own; default " + strings.Join(DefaultPresets, ",")},
				"File.characters":       {Doc: "one atlas and cast for all; kiln portrait -expressions reads only expressions"},
				"Slot.name":             {Required: true},
				"Slot.x":                {Required: true, Doc: "portrait centre as a fraction of the stage width, 0 to 1"},
				"Character.id":          {Required: true, Doc: "cast id; frames are <id>/<expression>"},
				"Character.name":        {Doc: "name plate; default id"},
				"Character.color":       {Doc: "name plate CSS colour"},
				"Character.slot":        {Doc: "a slot name"},
				"Character.model":       {Required: true, Doc: "rigged *.glb or other model, relative to this file"},
				"Character.default":     {Doc: "the cast's defaultExpression; default the first"},
				"Expression.name":       {Required: true, Doc: "a preset name takes that preset"},
				"Expression.preset":     {Enum: Presets(), Doc: "base weights, bound to the model's VRM, ARKit or kiln morph names"},
				"Expression.weights":    {Doc: "morph target name to weight, over the preset's; names must exist"},
				"Expression.head":       {Doc: "turns the Head joint, degrees within ±60"},
				"Expression.eyes":       {Doc: "turns LeftEye and RightEye, else drives eyeLook shapes; within ±40"},
				"Turn.yaw":              {Default: "0", Unit: "deg", Doc: "toward the character's own left"},
				"Turn.pitch":            {Default: "0", Unit: "deg", Doc: "up"},
				"Turn.roll":             {Default: "0", Unit: "deg", Doc: "head only"},
			},
		})
		if err != nil {
			formatErr = err
			return
		}
		formatDesc = &formspec.Format{
			Name:  "portrait",
			Title: "kiln portrait: *.portrait.yaml, a visual novel cast's characters and the expressions kiln portrait draws for each into one atlas and NSGo Game cast file; run with kiln portrait cast.portrait.yaml",
			Notes: []string{
				"Paths resolve against this file's directory. Types: s string, n number, [t] list, {name:t} mapping. ! required, =default.",
				"Ids and expression names are letters, digits, _, . and -. Presets: " + strings.Join(Presets(), ", ") + ".",
			},
			Root: root,
			Example: `version: 1
expressions:
  - {name: neutral}
  - {name: smile}
  - {name: wink, weights: {eyeBlinkLeft: 1}, head: {roll: 6}}
characters:
  - {id: aiko, name: Aiko, color: "#e06c75", slot: left, model: aiko.glb}
  - {id: ren, model: ren.glb, default: smile}
`,
		}
	})
	return formatDesc, formatErr
}
