package blend

import (
	"cmp"
	"slices"
)

// Absolute shape keys were written from the Blender manual (Shape Keys: Relative and Absolute; the key interpolation types) and the weights Blender 5.2 gives each key, observed through bpy by keys that each move only their own vertex, without reference to Blender's source.

// Absolute key interpolations (ShapeKey.Interp), numbered as bpy's ShapeKey.interpolation enum numbers them.
const (
	keyLinear     = 0
	keyCardinal   = 1
	keyBSpline    = 2
	keyCatmullRom = 3
)

// AbsoluteWeights returns the weight of each of the mesh's absolute shape keys but the reference key (whose weight is what the rest leave) at evaluation time t: the mesh takes the shape the keys, in the order of their frames, pass through at t, clamped to the first and last. Between two keys the shape is a cubic of the four keys around them, a key missing past either end standing in for the end key, by the interpolation of each of the two, blended from the first's to the second's across the span.
func (m *Mesh) AbsoluteWeights(t float64) []float64 {
	if len(m.ShapeKeys) < 2 {
		return nil
	}
	// The keys in the order of their frames.
	order := make([]int, len(m.ShapeKeys))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(m.ShapeKeys[a].Frame, m.ShapeKeys[b].Frame) })
	key := func(i int) ShapeKey { return m.ShapeKeys[order[i]] }
	n := len(order)
	i := 0
	for i < n-2 && t >= key(i+1).Frame {
		i++
	}
	a, b := key(i), key(i+1)
	u := 0.0
	if span := b.Frame - a.Frame; span > 0 {
		u = max(0, min(1, (t-a.Frame)/span))
	}
	near := [4]int{max(i-1, 0), i, i + 1, min(i+2, n-1)}
	wa, wb := keyBasis(a.Interp, u), keyBasis(b.Interp, u)
	w := make([]float64, n)
	for j, k := range near {
		w[order[k]] += (1-u)*wa[j] + u*wb[j]
	}
	return w[1:]
}

// keyBasis is the weight of each of four keys in a row at u of the way from the second to the third, by interpolation interp: straight between the middle two, or a cardinal (tension 0.71), Catmull-Rom or uniform B-spline cubic through all four.
func keyBasis(interp int, u float64) [4]float64 {
	u2, u3 := u*u, u*u*u
	cardinal := func(s float64) [4]float64 {
		return [4]float64{s * (-u3 + 2*u2 - u), (2-s)*u3 + (s-3)*u2 + 1, (s-2)*u3 + (3-2*s)*u2 + s*u, s * (u3 - u2)}
	}
	switch interp {
	case keyCardinal:
		return cardinal(0.71)
	case keyCatmullRom:
		return cardinal(0.5)
	case keyBSpline:
		v := 1 - u
		return [4]float64{v * v * v / 6, (3*u3 - 6*u2 + 4) / 6, (-3*u3 + 3*u2 + 3*u + 1) / 6, u3 / 6}
	default:
		return [4]float64{0, 1 - u, u, 0}
	}
}
