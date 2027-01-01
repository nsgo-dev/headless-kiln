package propkit

import (
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

// Number is a flag of a prop that takes a number.
type Number struct {
	Name, Usage       string
	Default, Min, Max float64
}

// Color is a flag of a prop that takes a colour; without it the style has its own.
type Color struct {
	Name, Usage string
	// Most is how many colours the flag takes with commas between them, one when 0.
	Most int
}

// Switch is a flag of a prop that is on or off.
type Switch struct{ Name, Usage string }

// Choice is a flag of a prop that takes one of a few words, the first by default.
type Choice struct {
	Name, Usage string
	Values      []string
}

// Spec describes a prop generator.
type Spec struct {
	// Kind is the name after kiln gen mesh.
	Kind, Summary string
	// Styles are the styles, the default one first, and StyleNote what follows their list in the help.
	Styles    []string
	StyleNote string
	Numbers   []Number
	Colors    []Color
	Switches  []Switch
	Choices   []Choice
	Build     func(o *Options) (*Model, error)
}

// Options are the values a prop is built from.
type Options struct {
	Style string
	Seed  int64
	Rand  *Rand

	numbers  map[string]float64
	colors   map[string]string
	switches map[string]bool
	choices  map[string]string
}

// Num is the value of a number flag.
func (o *Options) Num(name string) float64 { return o.numbers[name] }

// Or is the value of a number flag, or other when it is 0.
func (o *Options) Or(name string, other float64) float64 {
	if v := o.numbers[name]; v != 0 {
		return v
	}
	return other
}

// Color is the value of a colour flag, or other when it is not given.
func (o *Options) Color(name, other string) string {
	if v := o.colors[name]; v != "" {
		return v
	}
	return other
}

// Palette is the values of a colour flag that takes several, or others when it is not given.
func (o *Options) Palette(name string, others ...string) []string {
	if v := o.colors[name]; v != "" {
		return strings.Split(v, ",")
	}
	return others
}

// Pick is the value of a choice.
func (o *Options) Pick(name string) string { return o.choices[name] }

// On is the value of a switch.
func (o *Options) On(name string) bool { return o.switches[name] }

type result struct {
	clikit.Result
	Style     string     `json:"style"`
	Seed      int64      `json:"seed"`
	File      string     `json:"file"`
	Bytes     int        `json:"bytes"`
	Materials []string   `json:"materials"`
	Vertices  int        `json:"vertices"`
	Triangles int        `json:"triangles"`
	BoundsMin [3]float64 `json:"boundsMin"`
	BoundsMax [3]float64 `json:"boundsMax"`
}

// Command returns the generator kiln gen mesh runs for s.
func Command(s Spec) *clikit.Command {
	return &clikit.Command{Name: "mesh" + s.Kind, Summary: s.Summary, Define: func(a *clikit.IO, fs *flag.FlagSet) func([]string) error {
		o := &Options{numbers: map[string]float64{}, colors: map[string]string{}, switches: map[string]bool{}, choices: map[string]string{}}
		out := fs.String("o", "", "output .glb `file` (required)")
		fs.StringVar(&o.Style, "style", s.Styles[0], s.Kind+" `style`: "+strings.Join(s.Styles, ", ")+s.StyleNote)
		fs.Int64Var(&o.Seed, "seed", 1, "random `seed`: another seed makes another of the same style")
		numbers, colors, switches := make([]*float64, len(s.Numbers)), make([]*string, len(s.Colors)), make([]*bool, len(s.Switches))
		for i, n := range s.Numbers {
			numbers[i] = fs.Float64(n.Name, n.Default, n.Usage)
		}
		for i, c := range s.Colors {
			colors[i] = fs.String(c.Name, "", c.Usage+" (empty uses the style's own)")
		}
		for i, w := range s.Switches {
			switches[i] = fs.Bool(w.Name, false, w.Usage)
		}
		choices := make([]*string, len(s.Choices))
		for i, c := range s.Choices {
			choices[i] = fs.String(c.Name, c.Values[0], c.Usage+": "+strings.Join(c.Values, ", "))
		}
		asJSON := fs.Bool("json", false, "write one JSON document to stdout, also on failure")
		return func(args []string) error {
			if len(args) > 0 {
				return clikit.Usagef("gen mesh %s takes no positional arguments, got %d", s.Kind, len(args))
			}
			file := strings.TrimSpace(*out)
			if !strings.EqualFold(filepath.Ext(file), ".glb") {
				return clikit.Usagef("gen mesh %s needs -o <file.glb>, got %q", s.Kind, file)
			}
			o.Style = strings.ToLower(strings.TrimSpace(o.Style))
			if !slices.Contains(s.Styles, o.Style) {
				return clikit.Usagef("-style must be one of %s, got %q", strings.Join(s.Styles, ", "), o.Style)
			}
			for i, n := range s.Numbers {
				v := *numbers[i]
				if v != n.Default && (math.IsNaN(v) || v < n.Min || v > n.Max) {
					return clikit.Usagef("-%s must be from %g to %g, got %v", n.Name, n.Min, n.Max, v)
				}
				o.numbers[n.Name] = v
			}
			for i, c := range s.Colors {
				if *colors[i] == "" {
					continue
				}
				list := strings.Split(*colors[i], ",")
				if most := max(1, c.Most); len(list) > most {
					return clikit.Usagef("-%s takes at most %d colours, got %d", c.Name, most, len(list))
				}
				for _, one := range list {
					if _, err := ParseColor(one); err != nil {
						return clikit.Usagef("-%s: %v", c.Name, err)
					}
				}
				o.colors[c.Name] = *colors[i]
			}
			for i, w := range s.Switches {
				o.switches[w.Name] = *switches[i]
			}
			for i, c := range s.Choices {
				if !slices.Contains(c.Values, *choices[i]) {
					return clikit.Usagef("-%s must be one of %s, got %q", c.Name, strings.Join(c.Values, ", "), *choices[i])
				}
				o.choices[c.Name] = *choices[i]
			}
			o.Rand = NewRand(o.Seed)
			m, err := s.Build(o)
			if err != nil {
				return err
			}
			built, err := m.Built(s.Kind)
			if err != nil {
				return err
			}
			data, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				return err
			}
			if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
				return err
			}
			if err := mediaexr.WriteFile(file, data); err != nil {
				return err
			}
			doc := &result{Result: clikit.Result{Version: clikit.JSONVersion, Command: "mesh" + s.Kind}, Style: o.Style, Seed: o.Seed, File: file, Bytes: len(data)}
			lo, hi := Vec{math.Inf(1), math.Inf(1), math.Inf(1)}, Vec{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			for _, p := range built.Drawables[0].Parts {
				doc.Materials = append(doc.Materials, p.Material.Name)
				doc.Vertices += len(p.Mesh.Positions)
				doc.Triangles += len(p.Mesh.Indices) / 3
				for _, q := range p.Mesh.Positions {
					for k, v := range []float32{q.X, q.Y, q.Z} {
						lo[k], hi[k] = min(lo[k], float64(v)), max(hi[k], float64(v))
					}
				}
			}
			for k := range 3 {
				doc.BoundsMin[k], doc.BoundsMax[k] = math.Round(lo[k]*1e4)/1e4+0, math.Round(hi[k]*1e4)/1e4+0
			}
			return a.FinishReport(*asJSON, doc, &doc.Result, func(w io.Writer) {
				fmt.Fprintf(w, "%s (style=%s, %.3g x %.3g x %.3g m, %d materials, %d triangles, seed=%d)\n", file, o.Style, hi[0]-lo[0], hi[1]-lo[1], hi[2]-lo[2], len(doc.Materials), doc.Triangles, o.Seed)
			})
		}
	}}
}
