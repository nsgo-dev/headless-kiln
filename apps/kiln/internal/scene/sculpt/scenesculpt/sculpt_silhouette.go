package scenesculpt

import (
	"math"
)

// Silhouette bounds the field over tiles of silhouetteTile pixels a side, each cut into depth slabs, and splits a block the surface can cross across its pixels or its depth, whichever is the larger, down to stretches of a single ray at most half a voxel long, which it samples.
const SilhouetteTile = 8

// rayBox clips the ray o + t*d to the box [lo, hi] and returns its depth range there.
func RayBox(o, d, lo, hi [3]float64) (enter, leave float64, ok bool) {
	enter, leave = math.Inf(-1), math.Inf(1)
	for c := range 3 {
		if math.Abs(d[c]) < 1e-12 {
			if o[c] < lo[c] || o[c] > hi[c] {
				return 0, 0, false
			}
			continue
		}
		a, b := (lo[c]-o[c])/d[c], (hi[c]-o[c])/d[c]
		if a > b {
			a, b = b, a
		}
		enter, leave = max(enter, a), min(leave, b)
	}
	return enter, leave, enter <= leave
}
