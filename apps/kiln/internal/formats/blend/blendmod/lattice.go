package blendmod

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// The lattice interpolations.
const (
	latLinear     = 0
	latCardinal   = 1
	latBSpline    = 2
	latCatmullRom = 3
)

// Lattice is the Lattice modifier: in the lattice object's space each vertex moves by the lattice points' offsets from their places on the undeformed grid, blended per axis over the four grid points around it by the lattice's interpolation (linear, cardinal, B-spline or Catmull-Rom) with indices past the grid's ends held at its last point, by strength times its vertex group weight. A modifier without a lattice object moves nothing.
func Lattice(o *blend.Object, m *blend.Mesh, md blend.Modifier) (*blend.Mesh, error) {
	v := md.Value
	lat := md.Objects["object"]
	if lat == nil || lat.Type != "lattice" {
		return m, nil
	}
	lt := lat.Value.Get("data")
	if !lt.Valid() {
		return m, nil
	}
	if g := lt.String("vgroup"); g != "" {
		return nil, fmt.Errorf("the lattice's own vertex group %q is not evaluated", g)
	}
	if lt.Ptr("key") != 0 {
		return nil, errors.New("the lattice's shape keys are not evaluated")
	}
	n := [3]int{int(lt.Int("pntsu")), int(lt.Int("pntsv")), int(lt.Int("pntsw"))}
	kinds := [3]int64{lt.Int("typeu"), lt.Int("typev"), lt.Int("typew")}
	start := [3]float64{lt.Float("fu"), lt.Float("fv"), lt.Float("fw")}
	step := [3]float64{lt.Float("du"), lt.Float("dv"), lt.Float("dw")}
	points := lt.Elems("def")
	if n[0] < 1 || n[1] < 1 || n[2] < 1 || len(points) < n[0]*n[1]*n[2] {
		return m, nil
	}
	for _, k := range kinds {
		if k < latLinear || k > latCatmullRom {
			return nil, fmt.Errorf("lattice interpolation %d is not evaluated", k)
		}
	}
	// offset holds each lattice point's move from its place on the grid.
	offset := make([][3]float64, n[0]*n[1]*n[2])
	for w := range n[2] {
		for u := range n[1] {
			for i := range n[0] {
				idx := (w*n[1]+u)*n[0] + i
				vec := points[idx].Floats("vec")
				grid := [3]int{i, u, w}
				for a := range 3 {
					rest := start[a]
					if n[a] > 1 {
						rest += float64(grid[a]) * step[a]
					}
					offset[idx][a] = vec[a] - rest
				}
			}
		}
	}
	to, from := localTo(o, lat)
	strength := v.Float("strength")
	weights := groupWeights(o, m, v.String("name"), v.Int("flag")&1 != 0)
	return moved(m, func(vi int, p [3]float64) [3]float64 {
		w := strength * weightAt(weights, vi)
		if w == 0 {
			return p
		}
		q := to.Point(p)
		var spans [3][4]latticeTap
		for a := range 3 {
			spans[a] = taps(kinds[a], n[a], q[a], start[a], step[a])
		}
		var d [3]float64
		for _, tw := range spans[2] {
			for _, tv := range spans[1] {
				for _, tu := range spans[0] {
					f := tu.w * tv.w * tw.w
					if f == 0 {
						continue
					}
					off := offset[(tw.i*n[1]+tv.i)*n[0]+tu.i]
					for a := range 3 {
						d[a] += f * off[a]
					}
				}
			}
		}
		return lerp3(p, from.Point([3]float64{q[0] + d[0], q[1] + d[1], q[2] + d[2]}), w)
	}), nil
}

// latticeTap is one grid point an axis blends and its weight.
type latticeTap struct {
	i int
	w float64
}

// taps returns the four grid points along one axis around coordinate x and their weights, indices clamped to the grid.
func taps(kind int64, n int, x, start, step float64) [4]latticeTap {
	var out [4]latticeTap
	if n == 1 || step == 0 {
		out[1] = latticeTap{0, 1}
		return out
	}
	f := (x - start) / step
	base := math.Floor(f)
	w := splineWeights(kind, f-base)
	for k := range 4 {
		i := int(base) - 1 + k
		out[k] = latticeTap{min(max(i, 0), n-1), w[k]}
	}
	return out
}

// splineWeights are the weights of the four grid points around a coordinate t of the way from the second to the third.
func splineWeights(kind int64, t float64) [4]float64 {
	t2, t3 := t*t, t*t*t
	switch kind {
	case latLinear:
		return [4]float64{0, 1 - t, t, 0}
	case latBSpline:
		return [4]float64{(1 - t) * (1 - t) * (1 - t) / 6, (3*t3 - 6*t2 + 4) / 6, (-3*t3 + 3*t2 + 3*t + 1) / 6, t3 / 6}
	}
	// A cardinal spline of tension c: Catmull-Rom's is 0.5, Blender's cardinal 0.71.
	c := 0.71
	if kind == latCatmullRom {
		c = 0.5
	}
	return [4]float64{-c*t3 + 2*c*t2 - c*t, (2-c)*t3 + (c-3)*t2 + 1, (c-2)*t3 + (3-2*c)*t2 + c*t, c*t3 - c*t2}
}
