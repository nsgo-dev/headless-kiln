package sceneclothedit2

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// PaintAt is the paint primitive that colours the surface at p, the last in the file of those that cover it, and false where none does.
func (f *SculptField) PaintAt(p [3]float64) (scenesculpt.SculptNearest, bool) {
	for i := len(f.Prims) - 1; i >= 0; i-- {
		if f.Prims[i].Op != "paint" {
			continue
		}
		if d, m := f.PrimDistance(i, p[0], p[1], p[2]); d <= 0 {
			return scenesculpt.SculptNearest{Path: f.Paths[i], Mirrored: m, Distance: d}, true
		}
	}
	return scenesculpt.SculptNearest{}, false
}

// NearestPrimitives ranks the primitives that shape the surface (every one but paints) by the magnitude of their own signed distance at p, joined with their reflection when they mirror, and returns the first n, nearest first; equal distances keep file order. It names the parts a surface point most likely belongs to: a point on a smooth blend between two primitives is near both, which is why callers report more than one.
func (f *SculptField) NearestPrimitives(p [3]float64, n int) []scenesculpt.SculptNearest {
	type cand struct {
		i        int
		d        float64
		mirrored bool
	}
	cands := make([]cand, 0, len(f.Prims))
	for i := range f.Prims {
		if f.Prims[i].Op == "paint" {
			continue
		}
		d, m := f.PrimDistance(i, p[0], p[1], p[2])
		cands = append(cands, cand{i, d, m})
	}
	slices.SortStableFunc(cands, func(a, b cand) int { return cmp.Compare(math.Abs(a.d), math.Abs(b.d)) })
	out := make([]scenesculpt.SculptNearest, 0, min(n, len(cands)))
	for _, c := range cands[:min(n, len(cands))] {
		out = append(out, scenesculpt.SculptNearest{Path: f.Paths[c.i], Mirrored: c.mirrored, Distance: c.d})
	}
	return out
}
