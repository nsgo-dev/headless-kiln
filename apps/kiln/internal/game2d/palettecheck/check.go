package palettecheck

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/colora11y"
)

// Options are what a check measures against.
type Options struct {
	// Visions are the visions every set is checked under, in order; nil checks colora11y.DefaultVisions.
	Visions []colora11y.Vision
	// Severity is the strength of every deficiency simulated, in (0, 1].
	Severity float64
	// MinDeltaE is the smallest CIEDE2000 difference of a distinct set that sets none.
	MinDeltaE float64
}

// Color is a named colour of a set.
type Color struct {
	Name string `json:"name"`
	Hex  string `json:"hex"`
}

// Closest is a distinct set's closest pair of colours under one vision.
type Closest struct {
	Vision string  `json:"vision"`
	A      string  `json:"a"`
	B      string  `json:"b"`
	DeltaE float64 `json:"deltaE"`
}

// Delta is a pair's CIEDE2000 difference under one vision.
type Delta struct {
	Vision string  `json:"vision"`
	DeltaE float64 `json:"deltaE"`
}

// Confusion is a pair of a distinct set's colours closer than its minimum under one vision or more.
type Confusion struct {
	A      string `json:"a"`
	B      string `json:"b"`
	AIndex int    `json:"aIndex"`
	BIndex int    `json:"bIndex"`
	// Visions are the visions under which the pair is too close, with its difference there.
	Visions []Delta `json:"visions"`
}

// Ratio is a pair's WCAG contrast ratio under one vision, rounded down to 0.01.
type Ratio struct {
	Vision string  `json:"vision"`
	Ratio  float64 `json:"ratio"`
}

// PairReport is a contrast set's pair checked under every vision.
type PairReport struct {
	Name   string  `json:"name"`
	Index  int     `json:"index"`
	FG     string  `json:"fg"`
	BG     string  `json:"bg"`
	Target float64 `json:"target"`
	Large  bool    `json:"large"`
	// Ratios are the pair's contrast under each vision checked.
	Ratios []Ratio `json:"ratios"`
	// Low lists the visions under which the ratio is below Target.
	Low []string `json:"low,omitempty"`
	// Fix is a foreground meeting Target under every vision, nearest the original in lightness; empty when none does.
	Fix string `json:"fix,omitempty"`
}

// Fix is a colour of a set the check suggests replacing.
type Fix struct {
	Name  string `json:"name"`
	Index int    `json:"index"`
	From  string `json:"from"`
	To    string `json:"to"`
	// DeltaE is how far To is from From under normal vision, in CIEDE2000.
	DeltaE float64 `json:"deltaE"`
}

// SetReport is one set's result.
type SetReport struct {
	Name  string `json:"name"`
	Kind  string `json:"kind"`
	Index int    `json:"index"`
	// MinDeltaE, Colors, Closest and Confusable are a distinct set's.
	MinDeltaE  float64     `json:"minDeltaE,omitempty"`
	Colors     []Color     `json:"colors,omitempty"`
	Closest    []Closest   `json:"closest,omitempty"`
	Confusable []Confusion `json:"confusable,omitempty"`
	// Pairs are a contrast set's.
	Pairs []PairReport `json:"pairs,omitempty"`
	// Fixes are the colour changes suggested, and Fixed whether they clear every finding of the set.
	Fixes []Fix `json:"fixes,omitempty"`
	Fixed bool  `json:"fixed"`

	colors, fixed []core.Color
}

// Failed reports whether the set has a finding.
func (s *SetReport) Failed() bool {
	if len(s.Confusable) > 0 {
		return true
	}
	for _, p := range s.Pairs {
		if len(p.Low) > 0 {
			return true
		}
	}
	return false
}

// Report is a whole check.
type Report struct {
	Visions  []string    `json:"visions"`
	Severity float64     `json:"severity"`
	Sets     []SetReport `json:"sets"`
}

func (o Options) visions() []colora11y.Vision {
	if len(o.Visions) == 0 {
		return colora11y.DefaultVisions
	}
	return o.Visions
}

// Check measures every set of f.
func Check(f *File, o Options) *Report {
	r := &Report{Severity: o.Severity, Sets: []SetReport{}}
	for _, v := range o.visions() {
		r.Visions = append(r.Visions, string(v))
	}
	for i := range f.Sets {
		s := &f.Sets[i]
		var sr SetReport
		if s.Kind == KindDistinct {
			sr = checkDistinct(s, o)
		} else {
			sr = checkContrast(s, o)
		}
		sr.Name, sr.Kind, sr.Index = s.Name, s.Kind, i
		r.Sets = append(r.Sets, sr)
	}
	return r
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func floor2(v float64) float64 { return math.Floor(v*100+1e-9) / 100 }

// confusions returns every pair of cs closer than minDE under some vision.
func confusions(cs []core.Color, names []string, minDE float64, o Options) []Confusion {
	var out []Confusion
	labs := simLabs(cs, o)
	for i := range cs {
		for j := i + 1; j < len(cs); j++ {
			var under []Delta
			for k, v := range o.visions() {
				if d := colora11y.DeltaE2000(labs[k][i], labs[k][j]); d < minDE {
					under = append(under, Delta{Vision: string(v), DeltaE: round2(d)})
				}
			}
			if under != nil {
				out = append(out, Confusion{A: names[i], B: names[j], AIndex: i, BIndex: j, Visions: under})
			}
		}
	}
	return out
}

// simLabs returns each colour as each vision sees it, by vision then colour.
func simLabs(cs []core.Color, o Options) [][]colora11y.Lab {
	vs := o.visions()
	out := make([][]colora11y.Lab, len(vs))
	for k, v := range vs {
		out[k] = make([]colora11y.Lab, len(cs))
		for i, c := range cs {
			out[k][i] = colora11y.ToLab(colora11y.Simulate(c, v, o.Severity))
		}
	}
	return out
}

func checkDistinct(s *Set, o Options) SetReport {
	minDE := s.MinDeltaE
	if minDE == 0 {
		minDE = o.MinDeltaE
	}
	sr := SetReport{MinDeltaE: minDE}
	names := make([]string, len(s.colors))
	for i, e := range s.colors {
		c := colora11y.FromNRGBA(e.RGB)
		sr.colors = append(sr.colors, c)
		names[i] = e.Name
		sr.Colors = append(sr.Colors, Color{Name: e.Name, Hex: colora11y.Hex(c)})
	}
	labs := simLabs(sr.colors, o)
	for k, v := range o.visions() {
		cl := Closest{Vision: string(v), DeltaE: math.Inf(1)}
		for i := range sr.colors {
			for j := i + 1; j < len(sr.colors); j++ {
				if d := colora11y.DeltaE2000(labs[k][i], labs[k][j]); d < cl.DeltaE {
					cl.DeltaE, cl.A, cl.B = d, names[i], names[j]
				}
			}
		}
		cl.DeltaE = round2(cl.DeltaE)
		sr.Closest = append(sr.Closest, cl)
	}
	sr.Confusable = confusions(sr.colors, names, minDE, o)
	if len(sr.Confusable) == 0 {
		sr.Fixed = true
		return sr
	}
	fixed, ok := FixDistinct(sr.colors, minDE, o)
	sr.fixed, sr.Fixed = fixed, ok
	for i, c := range fixed {
		if c != sr.colors[i] {
			sr.Fixes = append(sr.Fixes, Fix{Name: names[i], Index: i, From: colora11y.Hex(sr.colors[i]), To: colora11y.Hex(c),
				DeltaE: round2(colora11y.DeltaE2000(colora11y.ToLab(sr.colors[i]), colora11y.ToLab(c)))})
		}
	}
	return sr
}

// FixDistinct returns cs with as few colours moved as it can find so that every pair stays minDE apart under every vision of o, and whether it got there. It moves the colour in the most too-close pairs first, the later one on a tie so the first listed keep theirs, each to the nearest colour in CIEDE2000 that clears every other, and moves each colour at most once.
func FixDistinct(cs []core.Color, minDE float64, o Options) ([]core.Color, bool) {
	cur := slices.Clone(cs)
	tried := make([]bool, len(cs))
	names := make([]string, len(cs))
	for range cs {
		bad := confusions(cur, names, minDE, o)
		if len(bad) == 0 {
			return cur, true
		}
		count := make([]int, len(cs))
		for _, c := range bad {
			count[c.AIndex]++
			count[c.BIndex]++
		}
		pick := -1
		for i := range cur {
			if !tried[i] && count[i] > 0 && (pick < 0 || count[i] >= count[pick]) {
				pick = i
			}
		}
		if pick < 0 {
			break
		}
		tried[pick] = true
		if c, ok := nearestDistinct(cur, pick, minDE, o); ok {
			cur[pick] = c
		}
	}
	return cur, len(confusions(cur, names, minDE, o)) == 0
}

// Search grid of nearestDistinct, in CIE LCh around the colour moved.
const (
	searchLStep   = 2
	searchHueStep = 10
)

var searchChroma = []float64{1, 0.6, 1.3}

// nearestDistinct returns the colour nearest cur[i] in CIEDE2000 under normal vision that stays minDE apart from every other colour of cur under every vision.
func nearestDistinct(cur []core.Color, i int, minDE float64, o Options) (core.Color, bool) {
	vs := o.visions()
	others := simLabs(cur, o)
	orig := colora11y.ToLab(cur[i])
	c0, h0 := math.Hypot(orig.A, orig.B), math.Atan2(orig.B, orig.A)
	type cand struct {
		c core.Color
		d float64
	}
	seen := map[core.Color]bool{cur[i]: true}
	var cands []cand
	chromas := []float64{0}
	for _, f := range searchChroma {
		chromas = append(chromas, c0*f, c0+20*f)
	}
	for l := 0.0; l <= 100; l += searchLStep {
		for _, ch := range chromas {
			for dh := 0; dh < 360; dh += searchHueStep {
				h := h0 + float64(dh)*math.Pi/180
				c, in := colora11y.FromLab(colora11y.Lab{L: l, A: ch * math.Cos(h), B: ch * math.Sin(h)})
				if !in || seen[c] {
					continue
				}
				seen[c] = true
				cands = append(cands, cand{c, colora11y.DeltaE2000(orig, colora11y.ToLab(c))})
				if ch == 0 {
					break
				}
			}
		}
	}
	slices.SortFunc(cands, func(a, b cand) int {
		if a.d != b.d {
			if a.d < b.d {
				return -1
			}
			return 1
		}
		return cmp.Compare(a.c, b.c)
	})
next:
	for _, cd := range cands {
		for k, v := range vs {
			lab := colora11y.ToLab(colora11y.Simulate(cd.c, v, o.Severity))
			for j := range cur {
				if j != i && colora11y.DeltaE2000(lab, others[k][j]) < minDE {
					continue next
				}
			}
		}
		return cd.c, true
	}
	return 0, false
}

func checkContrast(s *Set, o Options) SetReport {
	sr := SetReport{Fixed: true}
	for j, p := range s.Pairs {
		large := s.Large
		if p.Large != nil {
			large = *p.Large
		}
		target := p.Ratio
		if target == 0 {
			target = s.Ratio
		}
		if target == 0 {
			target = colora11y.MinContrast
			if large {
				target = colora11y.MinContrastLarge
			}
		}
		pr := PairReport{Name: p.Name, Index: j, FG: colora11y.Hex(p.fg), BG: colora11y.Hex(p.bg), Target: target, Large: large}
		for _, v := range o.visions() {
			r := colora11y.Contrast(p.fg, p.bg, v, o.Severity)
			pr.Ratios = append(pr.Ratios, Ratio{Vision: string(v), Ratio: floor2(r)})
			if r < target {
				pr.Low = append(pr.Low, string(v))
			}
		}
		fg := p.fg
		if len(pr.Low) > 0 {
			if c, ok := FixContrast(p.fg, p.bg, target, o); ok {
				pr.Fix, fg = colora11y.Hex(c), c
				sr.Fixes = append(sr.Fixes, Fix{Name: p.Name, Index: j, From: pr.FG, To: pr.Fix,
					DeltaE: round2(colora11y.DeltaE2000(colora11y.ToLab(p.fg.Over(p.bg)), colora11y.ToLab(c.Over(p.bg))))})
			} else {
				sr.Fixed = false
			}
		}
		sr.colors = append(sr.colors, p.fg, p.bg)
		sr.fixed = append(sr.fixed, fg, p.bg)
		sr.Pairs = append(sr.Pairs, pr)
	}
	return sr
}

// contrastStep is how far FixContrast raises the ratio it asks a11y.EnsureContrast for when the result falls short under a deficiency.
const contrastStep = 0.05

// FixContrast returns the foreground a11y.EnsureContrast moves fg to, in lightness and keeping its hue and alpha, so that it meets target on bg under every vision of o, asking for a little more than target until it does.
func FixContrast(fg, bg core.Color, target float64, o Options) (core.Color, bool) {
	for ask := target; ask <= 21+contrastStep/2; ask += contrastStep {
		c := a11y.EnsureContrast(fg, bg, min(ask, 21))
		ok := true
		for _, v := range o.visions() {
			if colora11y.Contrast(c, bg, v, o.Severity) < target {
				ok = false
				break
			}
		}
		if ok {
			return c, true
		}
	}
	return 0, false
}
