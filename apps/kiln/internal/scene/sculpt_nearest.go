package scene

import (
	"cmp"
	"math"
	"slices"
)

// SculptNearest is a primitive near a point of a sculpt, as NearestPrimitives ranks them.
type SculptNearest struct {
	// Path is the primitive's field path: "primitives[i]", or "primitives[i]#j" for the j-th copy of a repeat.
	Path string `json:"path"`
	// Line is where the primitive is written in the file, filled in by the caller that has the file (SculptFieldLine).
	Line int `json:"line,omitempty"`
	// Mirrored is whether the primitive's mirrored reflection, not the primitive itself, is the nearer.
	Mirrored bool `json:"mirrored,omitempty"`
	// Distance is the primitive's own signed distance at the point in metres, negative inside it, before any blend.
	Distance float64 `json:"distance"`
}

// NearestPrimitives ranks the primitives that shape the surface (every one but paints) by the magnitude of their own signed distance at p, joined with their reflection when they mirror, and returns the first n, nearest first; equal distances keep file order. It names the parts a surface point most likely belongs to: a point on a smooth blend between two primitives is near both, which is why callers report more than one.
func (f *SculptField) NearestPrimitives(p [3]float64, n int) []SculptNearest {
	type cand struct {
		i        int
		d        float64
		mirrored bool
	}
	cands := make([]cand, 0, len(f.prims))
	for i := range f.prims {
		if f.prims[i].op == "paint" {
			continue
		}
		d, m := f.primDistance(i, p[0], p[1], p[2])
		cands = append(cands, cand{i, d, m})
	}
	slices.SortStableFunc(cands, func(a, b cand) int { return cmp.Compare(math.Abs(a.d), math.Abs(b.d)) })
	out := make([]SculptNearest, 0, min(n, len(cands)))
	for _, c := range cands[:min(n, len(cands))] {
		out = append(out, SculptNearest{Path: f.paths[c.i], Mirrored: c.mirrored, Distance: c.d})
	}
	return out
}

// SculptFieldLine is the line and column of a sculpt field path in data, a repeated copy ("primitives[i]#j") placed on its repeat.
func SculptFieldLine(data []byte, field string) (line, col int) {
	return sculptFindField(data, field)
}
