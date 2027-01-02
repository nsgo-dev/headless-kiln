package scenesculpt

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

// TubeStation is one place along a compiled tube's centre line: its point, the cross-section's radius, half-width and unit side vector there, and the fraction of the tube's length.
type TubeStation struct {
	Pos, Side [3]float64
	R, W, T   float64
}

// Reach is how far the cross-section stands off the centre line along the unit direction n: the radius, and what the width adds that way.
func (s *TubeStation) Reach(n [3]float64) float64 {
	return s.R + s.W*math.Abs(scenecore3.Dot3(s.Side, n))
}

// Stations are places along the tube at most step apart, every end of a sub-segment among them. A closed tube's last station is its first point again.
func (t *compiledTube) Stations(step float64) []TubeStation {
	var out []TubeStation
	for j := range t.Segs {
		s := &t.Segs[j]
		n := 1
		if l := math.Sqrt(s.B2); step > 0 && l > step {
			n = int(math.Ceil(l / step))
		}
		for k := range n + 1 {
			if k == 0 && j > 0 {
				continue
			}
			h := float64(k) / float64(n)
			at := func(a, b float64) float64 { return a + (b-a)*h }
			q := TubeStation{R: at(s.Ra, s.Rb), W: at(s.Wa, s.Wb), T: at(s.ta, s.tb)}
			for c := range 3 {
				q.Pos[c], q.Side[c] = at(s.A[c], s.B[c]), at(s.Sa[c], s.Sb[c])
			}
			q.Side = Unit3(q.Side)
			out = append(out, q)
		}
	}
	return out
}

// Length is the length of the tube's centre line.
func (t *compiledTube) Length() float64 {
	l := 0.0
	for j := range t.Segs {
		l += math.Sqrt(t.Segs[j].B2)
	}
	return l
}

// Through is the tube with its centre line led through the stations instead of its own: its section, colours, bones and gather stay at the fractions of the length they were at.
func (t *compiledTube) Through(sts []TubeStation) *compiledTube {
	nt := *t
	nt.chunks, nt.Rmax = nil, 0
	nt.Segs = make([]tubeSeg, len(sts)-1)
	for k := range nt.Segs {
		a, b := &sts[k], &sts[k+1]
		s := newTubeSeg(a.Pos, b.Pos, a.R, b.R, a.W, b.W, a.Side, b.Side)
		s.ta, s.tb, s.g = a.T, b.T, t.Gather
		if nt.Section != tubeStadium {
			s.sec, s.qa, s.qb = nt.Section, nt.Edge*a.R, nt.Edge*b.R
		}
		nt.Segs[k] = s
	}
	for k := range sts {
		nt.Rmax = math.Max(nt.Rmax, sts[k].R)
	}
	if !nt.Closed {
		nt.Tips = [2]float64{sts[0].R, sts[len(sts)-1].R}
	}
	if nt.Section != tubeStadium {
		for k := range nt.Segs {
			next := k + 1
			if next == len(nt.Segs) {
				if !nt.Closed {
					break
				}
				next = 0
			}
			mitre(&nt.Segs[k], &nt.Segs[next])
		}
	}
	if nt.curl > 0 {
		nt.bend()
	}
	nt.rebuildBounds()
	return &nt
}

// CapsuleTube is the capsule cp as a tube, which can bend.
func CapsuleTube(cp *CompiledPrim) *compiledTube {
	t := &compiledTube{PointT: []float64{0, 1}}
	up := defaultTubeUp(Unit3(scenecore3.Sub3(cp.B, cp.A)))
	return t.Through([]TubeStation{{Pos: cp.A, Side: up, R: cp.R1}, {Pos: cp.B, Side: up, R: cp.R2, T: 1}})
}

// A smoothed tube turns by at most tubeSmoothTurn radians between two of its sub-segments, which no normal map shows, and has at most tubeSmoothPieces of them for each one it had.
const (
	tubeSmoothTurn   = 0.3 * math.Pi / 180
	tubeSmoothPieces = 12
)

// Smoothed is the tube with every sub-segment divided along a curve through their ends, for a map that shows what the mesh does not: CompileTube's sub-segments turn by up to two degrees from one to the next, which the grid samples away but a normal baked from the field shows as ridges across the tube and as a comb along its rim, where they gape. The curve is the cubic Hermite with the mean of the neighbours' directions at each end, and the radius, width and side follow the same way. A tube that turns nowhere is returned as it is.
func (t *compiledTube) Smoothed(maxPieces int) *compiledTube {
	n := len(t.Segs)
	maxPieces = min(maxPieces, tubeSmoothPieces)
	if n < 2 || maxPieces < 2 {
		return t
	}
	// rate is how a sub-segment's values change per metre: its direction, side, radius and width.
	type rate struct {
		pos, side [3]float64
		r, w      float64
	}
	rates := make([]rate, n)
	for j := range t.Segs {
		s := &t.Segs[j]
		l := math.Sqrt(s.B2)
		if l < 1e-9 {
			return t
		}
		rates[j] = rate{pos: Scale3(s.Ba, 1/l), side: Scale3(s.ds, 1/l), r: (s.Rb - s.Ra) / l, w: (s.Wb - s.Wa) / l}
	}
	mean := func(a, b *rate) rate {
		var m rate
		for c := range 3 {
			m.pos[c], m.side[c] = (a.pos[c]+b.pos[c])/2, (a.side[c]+b.side[c])/2
		}
		m.pos = Unit3(m.pos)
		m.r, m.w = (a.r+b.r)/2, (a.w+b.w)/2
		return m
	}
	// turns is how sharply the surface turns at the end of each sub-segment, and joint what its values change by there.
	joint := make([]rate, n+1)
	turns := make([]float64, n+1)
	for j := range n + 1 {
		a, b := j-1, j
		if t.Closed {
			a, b = (j-1+n)%n, j%n
		} else if j == 0 || j == n {
			joint[j] = rates[min(j, n-1)]
			continue
		}
		joint[j] = mean(&rates[a], &rates[b])
		reach := max(t.Segs[a].Rb, 1e-9) + t.Segs[a].Wb
		turns[j] = math.Acos(ClampF64(scenecore3.Dot3(rates[a].pos, rates[b].pos), -1, 1)) + math.Abs(rates[a].r-rates[b].r) + math.Abs(rates[a].w-rates[b].w) + reach*Dist3(rates[a].side, rates[b].side)
	}
	var out []TubeStation
	divided := false
	for j := range t.Segs {
		s := &t.Segs[j]
		m := min(max(int(math.Ceil(max(turns[j], turns[j+1])/tubeSmoothTurn)), 1), maxPieces)
		divided = divided || m > 1
		l := math.Sqrt(s.B2)
		a, b := &joint[j], &joint[j+1]
		for k := range m + 1 {
			if k == 0 && j > 0 {
				continue
			}
			h := float64(k) / float64(m)
			h2, h3 := h*h, h*h*h
			at := func(y0, y1, m0, m1 float64) float64 {
				return (2*h3-3*h2+1)*y0 + (h3-2*h2+h)*l*m0 + (-2*h3+3*h2)*y1 + (h3-h2)*l*m1
			}
			q := TubeStation{R: max(at(s.Ra, s.Rb, a.r, b.r), 0), W: max(at(s.Wa, s.Wb, a.w, b.w), 0), T: s.ta + (s.tb-s.ta)*h}
			for c := range 3 {
				q.Pos[c], q.Side[c] = at(s.A[c], s.B[c], a.pos[c], b.pos[c]), at(s.Sa[c], s.Sb[c], a.side[c], b.side[c])
			}
			q.Side = Unit3(q.Side)
			out = append(out, q)
		}
	}
	if !divided {
		return t
	}
	nt := t.Through(out)
	nt.fine = true
	return nt
}
