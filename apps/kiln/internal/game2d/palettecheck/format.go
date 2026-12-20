// Package palettecheck checks a game's gameplay colour sets for colour-blind players for kiln palettecheck, as Xbox Accessibility Guidelines 102 and 103, Color Oracle and Coblis do: every pair of a distinct set (team colours, rarity tiers, gem colours, a map legend) stays apart in CIEDE2000 under normal vision and simulated colour vision deficiencies, and every foreground of a contrast set keeps its WCAG ratio on its background. It suggests the nearest colours that pass and draws a swatch sheet.
package palettecheck

import (
	"bytes"
	"fmt"
	"io"
	"reflect"

	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo/core"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

// FormatVersion is the only version of the *.palette.yaml format.
const FormatVersion = 1

// Set kinds: every pair of a distinct set's colours must stay apart; every pair of a contrast set is a foreground on a background that must stay readable.
const (
	KindDistinct = "distinct"
	KindContrast = "contrast"
)

// DefaultMinDeltaE is the smallest CIEDE2000 difference two colours of a distinct set may have under any vision checked. Okabe and Ito's colour-blind-safe palette keeps at least 11.1 under the three dichromacies, while Tableau 10's red and green fall to 4.8 under deuteranopia.
const DefaultMinDeltaE = 10

// MaxColors is the most colours one set may hold.
const MaxColors = 64

// File is a *.palette.yaml file: a game's named colour sets.
type File struct {
	Version int   `yaml:"version"`
	Sets    []Set `yaml:"sets"`
}

// Set is one gameplay colour set.
type Set struct {
	Name string `yaml:"name"`
	Kind string `yaml:"kind"`
	// Colors are a distinct set's colours, each #rrggbb or name=#rrggbb.
	Colors    []string `yaml:"colors,omitempty"`
	MinDeltaE float64  `yaml:"minDeltaE,omitempty"`
	// Ratio and Large are a contrast set's target for pairs that set neither.
	Ratio float64 `yaml:"ratio,omitempty"`
	Large bool    `yaml:"large,omitempty"`
	Pairs []Pair  `yaml:"pairs,omitempty"`

	colors []colora11y.PaletteEntry
}

// Pair is a foreground, such as text or an icon, on the background fill it is drawn on.
type Pair struct {
	Name  string  `yaml:"name,omitempty"`
	FG    string  `yaml:"fg"`
	BG    string  `yaml:"bg"`
	Ratio float64 `yaml:"ratio,omitempty"`
	Large *bool   `yaml:"large,omitempty"`

	fg, bg core.Color
}

const fixDoc = "correct the palette to match kiln spec palette"

// Parse decodes a *.palette.yaml file strictly and checks it; an error carries the field, line and column it is about.
func Parse(file string, data []byte) (*File, error) {
	f, err := parse(data)
	if err != nil {
		return nil, loaderr.Locate(err, file, data, fixDoc)
	}
	return f, nil
}

func parse(data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", "write a version: 1 palette with sets", "palette: empty file")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("palette: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the file", "palette: unexpected trailing YAML document")
	}
	if err := f.check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// check validates f and parses its colours.
func (f *File) check() error {
	if f.Version != FormatVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "palette: unsupported version %d", f.Version)
	}
	if len(f.Sets) == 0 {
		return loaderr.Errorf("sets", "list at least one set", "palette: no sets")
	}
	names := map[string]bool{}
	for i := range f.Sets {
		s := &f.Sets[i]
		at := func(k string) string { return loaderr.Join("sets", i, k) }
		if s.Name == "" {
			return loaderr.Errorf(at("name"), "name the set, such as teams or rarity", "palette: set %d has no name", i+1)
		}
		if names[s.Name] {
			return loaderr.Errorf(at("name"), "give each set its own name", "palette: two sets are named %q", s.Name)
		}
		names[s.Name] = true
		switch s.Kind {
		case KindDistinct:
			if err := s.checkDistinct(at); err != nil {
				return err
			}
		case KindContrast:
			if err := s.checkContrast(at); err != nil {
				return err
			}
		default:
			return loaderr.Errorf(at("kind"), "use distinct or contrast", "palette: set %q has kind %q", s.Name, s.Kind)
		}
	}
	return nil
}

func (s *Set) checkDistinct(at func(string) string) error {
	switch {
	case len(s.Pairs) > 0 || s.Ratio != 0 || s.Large:
		return loaderr.Errorf(at("kind"), "give a distinct set colors and minDeltaE, or make it a contrast set", "palette: distinct set %q has contrast keys", s.Name)
	case len(s.Colors) < 2 || len(s.Colors) > MaxColors:
		return loaderr.Errorf(at("colors"), fmt.Sprintf("list 2 to %d colours", MaxColors), "palette: distinct set %q has %d colours", s.Name, len(s.Colors))
	case s.MinDeltaE < 0 || s.MinDeltaE > 100:
		return loaderr.Errorf(at("minDeltaE"), "give a CIEDE2000 difference from 0 to 100", "palette: minDeltaE %g is out of range", s.MinDeltaE)
	}
	entries, bad, err := Entries(s.Colors)
	if err != nil {
		return loaderr.Errorf(loaderr.Join(at("colors"), bad), "write #rrggbb or name=#rrggbb, each name once", "palette: set %q: %v", s.Name, err)
	}
	s.colors = entries
	return nil
}

func (s *Set) checkContrast(at func(string) string) error {
	switch {
	case len(s.Colors) > 0 || s.MinDeltaE != 0:
		return loaderr.Errorf(at("kind"), "give a contrast set pairs of fg and bg, or make it a distinct set", "palette: contrast set %q has distinct keys", s.Name)
	case len(s.Pairs) == 0 || len(s.Pairs) > MaxColors:
		return loaderr.Errorf(at("pairs"), fmt.Sprintf("list 1 to %d pairs of fg and bg", MaxColors), "palette: contrast set %q has %d pairs", s.Name, len(s.Pairs))
	case s.Ratio != 0 && (s.Ratio < 1 || s.Ratio > 21):
		return loaderr.Errorf(at("ratio"), "give a WCAG ratio from 1 to 21, such as 4.5 for text or 3 for large text and icons", "palette: ratio %g is out of range", s.Ratio)
	}
	names := map[string]bool{}
	for j := range s.Pairs {
		p := &s.Pairs[j]
		pat := func(k string) string { return loaderr.Join(at("pairs"), j, k) }
		if p.Name == "" {
			p.Name = fmt.Sprintf("pair%d", j+1)
		}
		if names[p.Name] {
			return loaderr.Errorf(pat("name"), "give each pair its own name", "palette: set %q has two pairs named %q", s.Name, p.Name)
		}
		names[p.Name] = true
		fg, err := colora11y.ParseHex(p.FG, true)
		if err != nil {
			return loaderr.Errorf(pat("fg"), "write #rrggbb, or #rrggbbaa for a translucent foreground", "palette: pair %q fg: %v", p.Name, err)
		}
		bg, err := colora11y.ParseHex(p.BG, false)
		if err != nil {
			return loaderr.Errorf(pat("bg"), "write an opaque #rrggbb", "palette: pair %q bg: %v", p.Name, err)
		}
		if p.Ratio != 0 && (p.Ratio < 1 || p.Ratio > 21) {
			return loaderr.Errorf(pat("ratio"), "give a WCAG ratio from 1 to 21", "palette: ratio %g is out of range", p.Ratio)
		}
		p.fg, p.bg = fg, bg
	}
	return nil
}

// Entries parses a distinct set's colours, naming each unnamed one by its hex; it refuses a name given twice, and an error comes with the index of the entry it is about.
func Entries(list []string) ([]colora11y.PaletteEntry, int, error) {
	out := make([]colora11y.PaletteEntry, 0, len(list))
	seen := map[string]bool{}
	for i, s := range list {
		e, err := colora11y.ParsePaletteEntry(s)
		if err != nil {
			return nil, i, err
		}
		if e.Name == "" {
			e.Name = colora11y.Hex(colora11y.FromNRGBA(e.RGB))
		}
		if seen[e.Name] {
			return nil, i, fmt.Errorf("two colours are named %q", e.Name)
		}
		seen[e.Name] = true
		out = append(out, e)
	}
	return out, 0, nil
}

// Marshal writes f as a *.palette.yaml file.
func Marshal(f *File) ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(f); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

const example = `version: 1
sets:
  - name: teams
    kind: distinct
    colors: [red=#d62728, green=#2ca02c, blue=#1f77b4, gold=#e6b800]
  - name: hud
    kind: contrast
    pairs:
      - {name: score, fg: "#ffffff", bg: "#f5a623"}
      - {name: warning, fg: "#ffe14d", bg: "#202020", large: true}
`

// Format describes *.palette.yaml for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Notes: map[string]formspec.Note{
			"File.version":  {Required: true, Doc: "1"},
			"File.sets":     {Required: true},
			"Set.name":      {Required: true},
			"Set.kind":      {Required: true, Enum: []string{KindDistinct, KindContrast}, Doc: "distinct: every pair of colors stays apart; contrast: every pair is fg on bg"},
			"Set.colors":    {Doc: "distinct: rrggbb or name=rrggbb"},
			"Set.minDeltaE": {Default: "-min-delta-e (10)", Doc: "distinct: smallest CIEDE2000 difference"},
			"Set.ratio":     {Default: "4.5, or 3 when large", Doc: "contrast: smallest WCAG ratio"},
			"Set.large":     {Doc: "contrast: large text or an icon"},
			"Pair.name":     {Default: "pair<i>"},
			"Pair.fg":       {Required: true, Doc: "#rrggbb or #rrggbbaa"},
			"Pair.bg":       {Required: true, Doc: "#rrggbb"},
			"Pair.ratio":    {Doc: "default the set's"},
			"Pair.large":    {Doc: "default the set's"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "palette",
		Title: "kiln palette: *.palette.yaml, a game's gameplay colour sets checked for colour-blind players; check with kiln palettecheck <file>",
		Notes: []string{
			"Types: s string, b bool, n number, [t] list. ! required, =default. The # of a colour is optional; quote one written with it unless a name= comes first, since YAML reads ' #' as a comment.",
			"Each set is checked under normal vision, protanopia, deuteranopia and tritanopia (-visions all adds achromatopsia) at -severity.",
		},
		Root:    root,
		Example: example,
	}, nil
}
