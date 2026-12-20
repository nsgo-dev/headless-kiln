package danmaku

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
)

// Window kinds.
const (
	// NoSafeSpot is a window in which the player's hitbox fits nowhere in the checked area.
	NoSafeSpot = "no-safe-spot"
	// OutOfReach is a window in which safe spots exist but none can be reached from the spots safe a step before at the player's speed.
	OutOfReach = "out-of-reach"
)

// MaxCells bounds the clearance grid of one step.
const MaxCells = 4 << 20

// QAOptions are what Analyze checks a run against.
type QAOptions struct {
	// Hitbox is the player's hit radius in points.
	Hitbox float64
	// PlayerSpeed is how fast the player moves in points a second; 0 checks only that a safe spot exists.
	PlayerSpeed float64
	// Budget is the most bullets that may be on screen at once; 0 checks none.
	Budget int
	// Near, when above 0, checks only the disc of this radius around the player's position instead of the whole area.
	Near float64
	// Cell is the clearance grid's cell size in points.
	Cell float64
}

// Sample is what Analyze measured at the end of one step.
type Sample struct {
	Frame int     `json:"frame"`
	T     float64 `json:"t"`
	// Count is the bullets whose centres are in the play area.
	Count int `json:"count"`
	// Density is Count per 100x100 points of the play area.
	Density float64 `json:"density"`
	// Gap is the radius of the largest empty disc within the play area (and the checked disc), with its centre at GapX, GapY: the bullets' hit circles and the area's edges bound it.
	Gap  float64 `json:"gap"`
	GapX float64 `json:"gapX"`
	GapY float64 `json:"gapY"`
	// Safe is the share of the checked cells the hitbox fits in.
	Safe float64 `json:"safe"`
	// Kind is NoSafeSpot or OutOfReach when the step is in such a window, else empty.
	Kind string `json:"kind,omitempty"`
}

// Window is a run of consecutive steps of one kind of undodgeable moment.
type Window struct {
	Kind       string  `json:"kind"`
	FirstFrame int     `json:"firstFrame"`
	LastFrame  int     `json:"lastFrame"`
	Start      float64 `json:"start"`
	End        float64 `json:"end"`
	// MinGap is the smallest Gap in the window.
	MinGap float64 `json:"minGap"`
	// RequiredSpeed, for OutOfReach, is the fastest the player would have had to move in one of its steps, in points a second.
	RequiredSpeed float64 `json:"requiredSpeed,omitempty"`
	// Pattern is the index of the pattern with the most bullets in the checked area over the window.
	Pattern int `json:"pattern"`
}

// Report is Analyze's result.
type Report struct {
	Samples []Sample `json:"-"`
	// PeakCount is the most bullets on screen at once, first reached at PeakFrame, with PeakPattern the pattern with the most of them.
	PeakCount   int     `json:"peakCount"`
	PeakFrame   int     `json:"peakFrame"`
	PeakT       float64 `json:"peakT"`
	PeakPattern int     `json:"peakPattern"`
	// MinGap is the smallest Gap of any step, first at MinGapFrame.
	MinGap      float64  `json:"minGap"`
	MinGapFrame int      `json:"minGapFrame"`
	MinGapT     float64  `json:"minGapT"`
	MinGapX     float64  `json:"minGapX"`
	MinGapY     float64  `json:"minGapY"`
	Windows     []Window `json:"windows"`
}

// Grid is the clearance grid of a run's play area: cells of Cell points, measured at their centres.
type Grid struct {
	W, H  int
	Cell  float64
	scope []bool
	wall  []float64
}

// NewGrid returns the grid of s's play area at o's cell size, with the cells o checks.
func NewGrid(s Setup, o QAOptions) (*Grid, error) {
	if !(o.Cell > 0) || math.IsInf(o.Cell, 0) {
		return nil, fmt.Errorf("cell must be above 0, got %g", o.Cell)
	}
	w, h := int(math.Ceil(s.W/o.Cell)), int(math.Ceil(s.H/o.Cell))
	if w*h > MaxCells {
		return nil, fmt.Errorf("a %gx%g area in %g-point cells is %d cells, over the %d a check may take; raise cell", s.W, s.H, o.Cell, w*h, MaxCells)
	}
	g := &Grid{W: w, H: h, Cell: o.Cell, scope: make([]bool, w*h), wall: make([]float64, w*h)}
	in := 0
	for y := range h {
		cy := (float64(y) + 0.5) * o.Cell
		for x := range w {
			cx := (float64(x) + 0.5) * o.Cell
			i := y*w + x
			g.wall[i] = max(0, min(cx, s.W-cx, cy, s.H-cy))
			g.scope[i] = o.Near <= 0 || math.Hypot(cx-s.PlayerX, cy-s.PlayerY) <= o.Near
			if g.scope[i] {
				in++
			}
		}
	}
	if in == 0 {
		return nil, fmt.Errorf("the %g-point disc around the player at %g,%g holds no cell of the play area", o.Near, s.PlayerX, s.PlayerY)
	}
	return g, nil
}

// Center returns the centre of cell i in points.
func (g *Grid) Center(i int) (x, y float64) {
	return (float64(i%g.W) + 0.5) * g.Cell, (float64(i/g.W) + 0.5) * g.Cell
}

// InScope reports whether cell i is checked.
func (g *Grid) InScope(i int) bool { return g.scope[i] }

// Clearance returns, for every cell, the radius of the largest disc centred there that overlaps no bullet's hit circle and stays in the play area, never below 0. Each bullet counts from the centre of the cell it is in, so a clearance is within about 0.71 cells of the exact one.
func (g *Grid) Clearance(bs []Bullet) []float64 {
	out := slices.Clone(g.wall)
	var radii []float32
	for _, b := range bs {
		if !slices.Contains(radii, b.Radius) {
			radii = append(radii, b.Radius)
		}
	}
	slices.Sort(radii)
	mask := make([]bool, len(out))
	for _, r := range radii {
		clear(mask)
		hit := false
		for _, b := range bs {
			if b.Radius != r {
				continue
			}
			x, y := int(math.Floor(float64(b.X)/g.Cell)), int(math.Floor(float64(b.Y)/g.Cell))
			if x < 0 || y < 0 || x >= g.W || y >= g.H {
				continue
			}
			mask[y*g.W+x], hit = true, true
		}
		if !hit {
			continue
		}
		d := mediacore.MaskEDT(mask, g.W, g.H)
		for i, v := range d {
			out[i] = min(out[i], max(0, v*g.Cell-float64(r)))
		}
	}
	return out
}

// Analyze measures every step of run: the bullets on screen and their density, the largest empty disc, and the windows in which the player's hitbox fits nowhere, or fits only where the player cannot get to at o.PlayerSpeed from anywhere it was safe a step before. A player may stand anywhere safe at the first step.
func Analyze(run *Run, o QAOptions) (*Report, error) {
	if !(o.Hitbox >= 0) || math.IsInf(o.Hitbox, 0) {
		return nil, fmt.Errorf("hitbox must not be negative, got %g", o.Hitbox)
	}
	if !(o.PlayerSpeed >= 0) || math.IsInf(o.PlayerSpeed, 0) {
		return nil, fmt.Errorf("player speed must not be negative, got %g", o.PlayerSpeed)
	}
	if o.Budget < 0 {
		return nil, fmt.Errorf("budget must not be negative, got %d", o.Budget)
	}
	g, err := NewGrid(run.Setup, o)
	if err != nil {
		return nil, err
	}
	s := run.Setup
	area := s.W * s.H
	rep := &Report{Samples: make([]Sample, len(run.Steps)), MinGap: math.Inf(1), Windows: []Window{}}
	reach := math.Max(o.PlayerSpeed*run.Dt, g.Cell)
	var prev []bool
	required := make([]float64, len(run.Steps))
	for i, bs := range run.Steps {
		count := 0
		for _, b := range bs {
			if b.X >= 0 && b.Y >= 0 && float64(b.X) <= s.W && float64(b.Y) <= s.H {
				count++
			}
		}
		c := g.Clearance(bs)
		smp := Sample{Frame: i + 1, T: run.Times[i], Count: count, Density: float64(count) / area * 1e4, Gap: -1}
		safe := make([]bool, len(c))
		nSafe, nScope := 0, 0
		for j, v := range c {
			if !g.scope[j] {
				continue
			}
			nScope++
			if v > smp.Gap {
				smp.Gap = v
				smp.GapX, smp.GapY = g.Center(j)
			}
			if v >= o.Hitbox {
				safe[j] = true
				nSafe++
			}
		}
		smp.Safe = float64(nSafe) / float64(nScope)
		cur := safe
		switch {
		case nSafe == 0:
			smp.Kind = NoSafeSpot
		case o.PlayerSpeed > 0 && slices.Contains(prev, true):
			d := mediacore.MaskEDT(prev, g.W, g.H)
			cur = make([]bool, len(safe))
			ok := false
			best := math.Inf(1)
			for j, sf := range safe {
				if !sf {
					continue
				}
				dist := d[j] * g.Cell
				if dist <= reach+1e-9 {
					cur[j], ok = true, true
				}
				best = min(best, dist)
			}
			if !ok {
				smp.Kind = OutOfReach
				required[i] = best / run.Dt
				cur = safe
			}
		}
		prev = cur
		if count > rep.PeakCount {
			rep.PeakCount, rep.PeakFrame, rep.PeakT = count, i+1, smp.T
			rep.PeakPattern = dominant(bs, len(run.Patterns), func(b Bullet) bool {
				return b.X >= 0 && b.Y >= 0 && float64(b.X) <= s.W && float64(b.Y) <= s.H
			})
		}
		if smp.Gap < rep.MinGap {
			rep.MinGap, rep.MinGapFrame, rep.MinGapT, rep.MinGapX, rep.MinGapY = smp.Gap, i+1, smp.T, smp.GapX, smp.GapY
		}
		rep.Samples[i] = smp
	}
	for i := 0; i < len(rep.Samples); {
		k := rep.Samples[i].Kind
		if k == "" {
			i++
			continue
		}
		j := i
		for j+1 < len(rep.Samples) && rep.Samples[j+1].Kind == k {
			j++
		}
		w := Window{Kind: k, FirstFrame: i + 1, LastFrame: j + 1, Start: rep.Samples[i].T, End: rep.Samples[j].T, MinGap: math.Inf(1)}
		counts := make([]int, len(run.Patterns))
		for f := i; f <= j; f++ {
			w.MinGap = min(w.MinGap, rep.Samples[f].Gap)
			w.RequiredSpeed = max(w.RequiredSpeed, required[f])
			for _, b := range run.Steps[f] {
				if x, y := int(math.Floor(float64(b.X)/g.Cell)), int(math.Floor(float64(b.Y)/g.Cell)); x >= 0 && y >= 0 && x < g.W && y < g.H && g.scope[y*g.W+x] {
					counts[b.Pattern]++
				}
			}
		}
		w.Pattern = argmax(counts)
		rep.Windows = append(rep.Windows, w)
		i = j + 1
	}
	return rep, nil
}

// dominant returns the index of the pattern with the most of bs that keep accepts.
func dominant(bs []Bullet, n int, keep func(Bullet) bool) int {
	counts := make([]int, n)
	for _, b := range bs {
		if keep(b) {
			counts[b.Pattern]++
		}
	}
	return argmax(counts)
}

// argmax returns the index of the largest of counts, the first on a tie.
func argmax(counts []int) int {
	best := 0
	for i, c := range counts {
		if c > counts[best] {
			best = i
		}
	}
	return best
}
