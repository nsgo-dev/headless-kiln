package scenecore3

import (
	"math"
)

type SurfaceNode struct {
	Lo, Hi [3]float64 `json:"-" yaml:"-" xml:"-"`
	// left is the first child, or -1 for a leaf holding order[start:start+count].
	Left, Right  int32 `json:"-" yaml:"-" xml:"-"`
	Start, Count int32 `json:"-" yaml:"-" xml:"-"`
}

const SurfaceLeafSize = 4

// surfaceRayBox reports whether the ray o + t·d, with inv the reciprocal of d, meets the box for some t in [tmin, tmax], touching included. On an axis d runs parallel to (an infinite inv) the ray lies in the slab for every t when o does, its faces included, and for none otherwise; the slab formula there would multiply a zero offset by infinity, or, with a large finite reciprocal, keep only one side of an origin on a face and so miss a box a ray starts on the face of.
func SurfaceRayBox(o, inv, lo, hi [3]float64, tmin, tmax float64) bool {
	for a := range 3 {
		if math.IsInf(inv[a], 0) {
			if o[a] < lo[a] || o[a] > hi[a] {
				return false
			}
			continue
		}
		t0, t1 := (lo[a]-o[a])*inv[a], (hi[a]-o[a])*inv[a]
		if t0 > t1 {
			t0, t1 = t1, t0
		}
		// The built-in functions, which are compiled in place: this is the hot loop of every ray.
		tmin, tmax = max(tmin, t0), min(tmax, t1)
		if tmax < tmin {
			return false
		}
	}
	return true
}

// reciprocal returns 1/d per axis, infinite on an axis d runs parallel to, which surfaceRayBox tests apart.
func Reciprocal(d [3]float64) [3]float64 {
	var inv [3]float64
	for a := range 3 {
		if math.Abs(d[a]) < 1e-30 {
			inv[a] = math.Inf(1)
		} else {
			inv[a] = 1 / d[a]
		}
	}
	return inv
}
