// Package soundscaperules is the `kiln soundscape -rules` file format: its Go types, strict decoder, checks and built-in rules, apart from the placement so that `kiln spec` can describe it without importing what placement needs.
package soundscaperules

import (
	"bytes"
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"path"
	"reflect"
	"regexp"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"go.yaml.in/yaml/v3"
)

// RulesVersion is the version of the rules file format.
const RulesVersion = 1

//go:embed default_rules.yaml
var defaultRules []byte

// DefaultRulesYAML returns the built-in rules as `kiln soundscape -print-rules` prints them.
func DefaultRulesYAML() []byte { return bytes.Clone(defaultRules) }

// DefaultRules returns the built-in rules.
func DefaultRules() *Rules {
	r, err := ParseRules(defaultRules)
	if err != nil {
		panic(fmt.Sprintf("soundscaperules: built-in rules: %v", err))
	}
	return r
}

// Rules is a soundscape rules file: the beds rooms and open levels get, and the rules that find point sources.
type Rules struct {
	Version int    `yaml:"version" json:"version"`
	Beds    Beds   `yaml:"beds" json:"beds"`
	Sources []Rule `yaml:"sources" json:"sources"`
}

// Beds configures the looping ambience of each acoustic room, picked by the room's volume, and of a level with no enclosed rooms.
type Beds struct {
	Bus    string  `yaml:"bus" json:"bus,omitempty"`
	Volume float64 `yaml:"volume" json:"volume"`
	// Margin is how far in metres a bed carries beyond its room's bounds.
	Margin float64   `yaml:"margin" json:"margin"`
	Rooms  []BedSize `yaml:"rooms" json:"rooms"`
	// Outdoor is the sound of the one bed a level without enclosed rooms gets; empty places none.
	Outdoor string `yaml:"outdoor" json:"outdoor,omitempty"`
}

// BedSize is the bed of rooms whose volume is below Below cubic metres, or of every larger room when Below is 0, which only the last size may leave.
type BedSize struct {
	Size  string  `yaml:"size" json:"size"`
	Below float64 `yaml:"below" json:"below,omitempty"`
	Sound string  `yaml:"sound" json:"sound"`
}

// Rule finds the sources of one sound: objects whose id or name matches Objects, triangles whose material name matches Materials or whose surface is one of Surfaces. Globs follow path.Match and ignore case; a source goes to the first rule that matches it.
type Rule struct {
	Name string `yaml:"name" json:"name"`
	// Category defaults to Name.
	Category  string   `yaml:"category" json:"category"`
	Sound     string   `yaml:"sound" json:"sound"`
	Objects   []string `yaml:"objects" json:"objects,omitempty"`
	Materials []string `yaml:"materials" json:"materials,omitempty"`
	Surfaces  []string `yaml:"surfaces" json:"surfaces,omitempty"`
	// Near is the distance in metres up to which an emitter plays at full volume, Far the distance at which it falls silent.
	Near   float64 `yaml:"near" json:"near"`
	Far    float64 `yaml:"far" json:"far"`
	Volume float64 `yaml:"volume" json:"volume"`
	Bus    string  `yaml:"bus" json:"bus,omitempty"`
	// Spacing is the least distance in metres between two of the rule's emitters.
	Spacing float64 `yaml:"spacing" json:"spacing"`
	// Max keeps the rule's largest sources when it finds more; 0 keeps all.
	Max int `yaml:"max" json:"max,omitempty"`
}

// namePattern is what rule names, categories and bed sizes must look like, since they become object ids and scene groups.
var namePattern = regexp.MustCompile(`^[a-z][a-z0-9_-]*$`)

// ParseRules parses and checks a rules file, rejecting unknown keys.
func ParseRules(data []byte) (*Rules, error) {
	var r Rules
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("parse rules: %w", err)
	}
	if err := r.Validate(); err != nil {
		return nil, err
	}
	return &r, nil
}

// Validate checks the rules and fills in each rule's default category, lowercasing its surfaces.
func (r *Rules) Validate() error {
	if r.Version != RulesVersion {
		return fmt.Errorf("rules version %d: want %d", r.Version, RulesVersion)
	}
	var errs []error
	b := &r.Beds
	if !(b.Volume > 0 && b.Volume <= 1) {
		errs = append(errs, fmt.Errorf("beds.volume %v: want a number in (0, 1]", b.Volume))
	}
	if !finite(b.Margin) || b.Margin < 0 {
		errs = append(errs, fmt.Errorf("beds.margin %v: want a finite number >= 0", b.Margin))
	}
	if b.Outdoor != "" && !validSound(b.Outdoor) {
		errs = append(errs, fmt.Errorf("beds.outdoor %q: want a slash-separated path relative to the project root", b.Outdoor))
	}
	sizes := map[string]bool{}
	for i, s := range b.Rooms {
		at := fmt.Sprintf("beds.rooms[%d]", i)
		if !namePattern.MatchString(s.Size) || sizes[s.Size] {
			errs = append(errs, fmt.Errorf("%s.size %q: want a unique lowercase name of letters, digits, _ and -", at, s.Size))
		}
		sizes[s.Size] = true
		if !validSound(s.Sound) {
			errs = append(errs, fmt.Errorf("%s.sound %q: want a slash-separated path relative to the project root", at, s.Sound))
		}
		last := i == len(b.Rooms)-1
		switch {
		case !finite(s.Below) || s.Below < 0:
			errs = append(errs, fmt.Errorf("%s.below %v: want a finite number >= 0", at, s.Below))
		case s.Below == 0 && !last:
			errs = append(errs, fmt.Errorf("%s: only the last size may leave out below", at))
		case i > 0 && s.Below != 0 && s.Below <= b.Rooms[i-1].Below:
			errs = append(errs, fmt.Errorf("%s.below %v: want more than the size before it (%v)", at, s.Below, b.Rooms[i-1].Below))
		}
	}
	names := map[string]bool{}
	for i := range r.Sources {
		s := &r.Sources[i]
		at := fmt.Sprintf("sources[%d]", i)
		if s.Name != "" {
			at = fmt.Sprintf("sources[%d] (%s)", i, s.Name)
		}
		if !namePattern.MatchString(s.Name) || names[s.Name] {
			errs = append(errs, fmt.Errorf("%s.name %q: want a unique lowercase name of letters, digits, _ and -", at, s.Name))
		}
		names[s.Name] = true
		if s.Category == "" {
			s.Category = s.Name
		}
		if !namePattern.MatchString(s.Category) {
			errs = append(errs, fmt.Errorf("%s.category %q: want a lowercase name of letters, digits, _ and -", at, s.Category))
		}
		if !validSound(s.Sound) {
			errs = append(errs, fmt.Errorf("%s.sound %q: want a slash-separated path relative to the project root", at, s.Sound))
		}
		if len(s.Objects)+len(s.Materials)+len(s.Surfaces) == 0 {
			errs = append(errs, fmt.Errorf("%s: give objects, materials or surfaces to match", at))
		}
		for _, g := range append(append([]string{}, s.Objects...), s.Materials...) {
			if _, err := path.Match(strings.ToLower(g), ""); err != nil || g == "" {
				errs = append(errs, fmt.Errorf("%s: bad glob %q", at, g))
			}
		}
		for j, sf := range s.Surfaces {
			s.Surfaces[j] = strings.ToLower(strings.TrimSpace(sf))
		}
		switch {
		case !finite(s.Near) || s.Near < 0:
			errs = append(errs, fmt.Errorf("%s.near %v: want a finite number >= 0", at, s.Near))
		case !finite(s.Far) || s.Far <= 0 || s.Far < s.Near:
			errs = append(errs, fmt.Errorf("%s.far %v: want a finite number above 0 and at least near", at, s.Far))
		}
		if !(s.Volume > 0 && s.Volume <= 1) {
			errs = append(errs, fmt.Errorf("%s.volume %v: want a number in (0, 1]", at, s.Volume))
		}
		if !finite(s.Spacing) || s.Spacing <= 0 {
			errs = append(errs, fmt.Errorf("%s.spacing %v: want a finite number above 0", at, s.Spacing))
		}
		if s.Max < 0 {
			errs = append(errs, fmt.Errorf("%s.max %d: want 0 (no limit) or more", at, s.Max))
		}
	}
	return errors.Join(errs...)
}

// SizeFor returns the size of a room of the given volume, or nil when the rules give rooms no bed.
func (b *Beds) SizeFor(volume float64) *BedSize {
	for i := range b.Rooms {
		if s := &b.Rooms[i]; s.Below == 0 || volume < s.Below {
			return s
		}
	}
	return nil
}

func validSound(p string) bool { return p != "." && fs.ValidPath(p) }

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// Format describes the `kiln soundscape -rules` file, reflected from the Go types ParseRules decodes, for kiln spec soundscape.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[Rules](), formspec.StructOptions{
		Name: func(n string) string {
			if n == "Rules" {
				return "File"
			}
			return n
		},
		Notes: map[string]formspec.Note{
			"Rules.version":  {Required: true, Doc: "1"},
			"Rules.beds":     {Required: true},
			"Rules.sources":  {Doc: "point source rules; a source goes to the first that matches it"},
			"Beds.bus":       {Doc: "audio bus of every bed"},
			"Beds.volume":    {Required: true, Doc: "(0, 1]"},
			"Beds.margin":    {Unit: "m", Doc: "how far a bed carries beyond its room's bounds"},
			"Beds.rooms":     {Doc: "by ascending below; empty gives rooms no bed"},
			"Beds.outdoor":   {Doc: "sound of the one bed a level without enclosed rooms gets; empty places none"},
			"BedSize.size":   {Required: true, Doc: "unique lowercase name"},
			"BedSize.below":  {Unit: "m^3", Doc: "rooms smaller than this; only the last size may leave it out, taking every larger room"},
			"BedSize.sound":  {Required: true, Doc: "*.sound.yaml path relative to the project root"},
			"Rule.name":      {Required: true, Doc: "unique lowercase name; becomes part of emitter ids"},
			"Rule.category":  {Doc: "scene group soundscape-<category>; default the name"},
			"Rule.sound":     {Required: true, Doc: "*.sound.yaml path relative to the project root"},
			"Rule.objects":   {Doc: "globs on object ids or names, ignoring case"},
			"Rule.materials": {Doc: "globs on material names, ignoring case; give objects, materials or surfaces"},
			"Rule.surfaces":  {Doc: "kiln surfacetype surfaces"},
			"Rule.near":      {Unit: "m", Doc: "full volume up to here"},
			"Rule.far":       {Required: true, Unit: "m", Doc: "silent from here; at least near"},
			"Rule.volume":    {Required: true, Doc: "(0, 1]"},
			"Rule.bus":       {Doc: "audio bus"},
			"Rule.spacing":   {Required: true, Unit: "m", Doc: "least distance between two of the rule's emitters"},
			"Rule.max":       {Doc: "keep the largest sources; 0 keeps all"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "soundscape",
		Title: "kiln soundscape: -rules files mapping a level's rooms and sound sources to ambient emitters; place with kiln soundscape <scene> -rules <file> -write-scene",
		Notes: []string{
			"Types: s string, b bool, i integer, n number. ! required, =default. Metres. kiln soundscape -print-rules prints the built-in rules.",
			"Each room bed picks the first size whose below exceeds the room's volume. Globs follow path.Match.",
		},
		Root:    root,
		Example: rulesExample,
	}, nil
}

const rulesExample = `version: 1
beds:
  volume: 0.5
  margin: 2
  rooms:
    - {size: small, below: 60, sound: audio/room_small.sound.yaml}
    - {size: large, sound: audio/room_large.sound.yaml}
  outdoor: audio/outdoor.sound.yaml
sources:
  - name: fire
    sound: audio/fire.sound.yaml
    objects: ["*torch*", "*brazier*"]
    materials: ["*lava*"]
    near: 1
    far: 10
    volume: 0.8
    spacing: 3
`
