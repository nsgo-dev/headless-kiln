package smear

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Epsilon is the length, in the mesh's own units, below which a smear delta counts as none: a vertex displaced less stays still and a frame displacing none smears nothing. Frames whose deltas are scaled copies of each other share a target when they agree within Epsilon, or within Epsilon of their largest delta when that is above 1.
const Epsilon = 1e-6

// deltas is one smeared frame's morph deltas: pos[s] and nrm[s] for each slot s, a mesh part, nil where the slot does not move.
type deltas struct{ pos, nrm [][]math3d.Vec3 }

// use is the target a smeared frame plays and the weight it plays it at; t is -1 for a frame the budget dropped.
type use struct {
	t int
	w float32
}

// play is the target frame k turns on and its weight.
type play struct {
	k, t int
	w    float32
}

// peak locates the largest position delta of d, by slot and vertex, with its squared length; zero when d moves nothing.
type peak struct {
	s, v int
	len2 float64
}

func peakOf(d deltas) peak {
	var p peak
	for s, vs := range d.pos {
		for v, x := range vs {
			if l := float64(x.LenSq()); l > p.len2 {
				p = peak{s, v, l}
			}
		}
	}
	return p
}

// compact gives every frame a target and a weight: a frame whose deltas are a positive multiple of an earlier target's plays that target scaled, the target taking the larger of the two so every weight stays in (0, 1], and any other frame gets its own. With budget above 0 and more targets than it, only the budget's strongest targets, by largest delta, are kept, in their order, and the frames playing the others are dropped. The targets are returned in the order of the first frame each plays.
func compact(frames []deltas, budget int) ([]deltas, []use) {
	var targets []deltas
	var peaks []peak
	uses := make([]use, len(frames))
	for i, f := range frames {
		fp := peakOf(f)
		tol := Epsilon * max(1, math.Sqrt(fp.len2))
		matched := false
		for t := range targets {
			s, ok := scaledCopy(targets[t], peaks[t], f, tol)
			if !ok {
				continue
			}
			if s > 1 {
				targets[t] = scaled(targets[t], s)
				peaks[t].len2 *= float64(s) * float64(s)
				for j := range i {
					if uses[j].t == t {
						uses[j].w /= s
					}
				}
				s = 1
			}
			uses[i], matched = use{t, s}, true
			break
		}
		if !matched {
			uses[i] = use{len(targets), 1}
			targets, peaks = append(targets, f), append(peaks, fp)
		}
	}
	if budget <= 0 || len(targets) <= budget {
		return targets, uses
	}
	order := make([]int, len(targets))
	for t := range order {
		order[t] = t
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case peaks[a].len2 > peaks[b].len2:
			return -1
		case peaks[a].len2 < peaks[b].len2:
			return 1
		}
		return 0
	})
	keep := make([]bool, len(targets))
	for _, t := range order[:budget] {
		keep[t] = true
	}
	remap := make([]int, len(targets))
	var kept []deltas
	for t := range targets {
		remap[t] = -1
		if keep[t] {
			remap[t] = len(kept)
			kept = append(kept, targets[t])
		}
	}
	for i := range uses {
		if uses[i].t = remap[uses[i].t]; uses[i].t < 0 {
			uses[i].w = 0
		}
	}
	return kept, uses
}

// scaledCopy reports whether f is target t scaled by some s > 0 within tol at every vertex, and s, fitted at t's peak p.
func scaledCopy(t deltas, p peak, f deltas, tol float64) (float32, bool) {
	if p.len2 == 0 || len(f.pos) != len(t.pos) || len(f.nrm) != len(t.nrm) || f.pos[p.s] == nil {
		return 0, false
	}
	s := float32(float64(t.pos[p.s][p.v].Dot(f.pos[p.s][p.v])) / p.len2)
	if !(s > 0) {
		return 0, false
	}
	for _, pair := range [2][2][][]math3d.Vec3{{t.pos, f.pos}, {t.nrm, f.nrm}} {
		for slot := range pair[0] {
			if !near(pair[0][slot], pair[1][slot], s, tol) {
				return 0, false
			}
		}
	}
	return s, true
}

// near reports whether b is a scaled by s within tol at every element, a nil slice standing for zeros.
func near(a, b []math3d.Vec3, s float32, tol float64) bool {
	n := max(len(a), len(b))
	for v := range n {
		var x, y math3d.Vec3
		if a != nil {
			x = a[v].Scale(s)
		}
		if b != nil {
			y = b[v]
		}
		if float64(y.Sub(x).Len()) > tol {
			return false
		}
	}
	return true
}

// scaled returns d with every delta multiplied by s.
func scaled(d deltas, s float32) deltas {
	mul := func(in [][]math3d.Vec3) [][]math3d.Vec3 {
		out := make([][]math3d.Vec3, len(in))
		for i, vs := range in {
			if vs == nil {
				continue
			}
			out[i] = make([]math3d.Vec3, len(vs))
			for v, x := range vs {
				out[i][v] = x.Scale(s)
			}
		}
		return out
	}
	return deltas{pos: mul(d.pos), nrm: mul(d.nrm)}
}
