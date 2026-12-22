package sceneuvtransform

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// UVWarpOptions configures WarpUVs, which moves UVs as Blender's UV Warp modifier does: about Center, by Offset, turned counter-clockwise by RotateDeg, scaled by Scale, then by the transform taking the From frame to the To frame, read on its AxisU and AxisV axes as U and V. The coordinates are the stored UVs, as TransformBuiltUVs takes them.
type UVWarpOptions struct {
	// Center is the point the warp turns and scales about; when HasCenter is false, (0.5, 0.5) is used.
	Center    [2]float64
	HasCenter bool
	Offset    [2]float64
	// Scale multiplies U and V; zero components default to 1.
	Scale     [2]float64
	RotateDeg float64
	// From and To are the two frames' transforms, column-major with the translation in elements 12 to 14; both or neither are set.
	From, To *[16]float64
	// AxisU and AxisV are the frame axes (0 for X, 1 for Y, 2 for Z) read as U and V; with frames they must differ.
	AxisU, AxisV int
}

// warp returns the function that moves one UV.
func (o UVWarpOptions) warp() (func(u, v float64) (float64, float64), error) {
	for _, x := range []float64{o.Center[0], o.Center[1], o.Offset[0], o.Offset[1], o.Scale[0], o.Scale[1], o.RotateDeg} {
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, errors.New("uv warp: non-finite parameter")
		}
	}
	if (o.From == nil) != (o.To == nil) {
		return nil, errors.New("uv warp: from and to must be set together")
	}
	if o.From != nil && (o.AxisU < 0 || o.AxisU > 2 || o.AxisV < 0 || o.AxisV > 2 || o.AxisU == o.AxisV) {
		return nil, fmt.Errorf("uv warp: axes %d and %d must be two different axes of 0, 1 and 2", o.AxisU, o.AxisV)
	}
	c := [2]float64{0.5, 0.5}
	if o.HasCenter {
		c = o.Center
	}
	sx, sy := o.Scale[0], o.Scale[1]
	if sx == 0 {
		sx = 1
	}
	if sy == 0 {
		sy = 1
	}
	// m is the 2D affine transform the frames give: rows U and V, the last column the move.
	m := [2][3]float64{{1, 0, 0}, {0, 1, 0}}
	if o.From != nil {
		inv, ok := affineInverse(*o.To)
		if !ok {
			return nil, errors.New("uv warp: the to frame cannot be inverted")
		}
		t := affineMul(inv, *o.From)
		axes := [2]int{o.AxisU, o.AxisV}
		for r, i := range axes {
			for k, j := range axes {
				m[r][k] = t[j*4+i]
			}
			m[r][2] = t[12+i]
		}
	}
	sin, cos := math.Sincos(o.RotateDeg * math.Pi / 180)
	return func(u, v float64) (float64, float64) {
		x, y := u-c[0]+o.Offset[0], v-c[1]+o.Offset[1]
		x, y = cos*x-sin*y, sin*x+cos*y
		x, y = x*sx, y*sy
		return m[0][0]*x + m[0][1]*y + m[0][2] + c[0], m[1][0]*x + m[1][1]*y + m[1][2] + c[1]
	}, nil
}

// WarpUVs moves each UV by the warp, blended in by its weight in weights (all of it when weights is nil, which must otherwise hold one weight per UV).
func WarpUVs(uvs []math3d.Vec2, opts UVWarpOptions, weights []float64) error {
	if weights != nil && len(weights) != len(uvs) {
		return fmt.Errorf("uv warp: %d weights for %d UVs", len(weights), len(uvs))
	}
	warp, err := opts.warp()
	if err != nil {
		return err
	}
	for i, uv := range uvs {
		u, v := float64(uv.X), float64(uv.Y)
		x, y := warp(u, v)
		if weights != nil {
			w := weights[i]
			x, y = u+(x-u)*w, v+(y-v)*w
		}
		uvs[i] = math3d.Vec2{X: float32(x), Y: float32(y)}
	}
	return nil
}

// affineMul multiplies two column-major affine transforms.
func affineMul(a, b [16]float64) [16]float64 {
	var r [16]float64
	for i := range 4 {
		for j := range 4 {
			for k := range 4 {
				r[j*4+i] += a[k*4+i] * b[j*4+k]
			}
		}
	}
	return r
}

// affineInverse inverts a column-major affine transform, reporting false for one with no inverse.
func affineInverse(m [16]float64) ([16]float64, bool) {
	a := [3][3]float64{{m[0], m[4], m[8]}, {m[1], m[5], m[9]}, {m[2], m[6], m[10]}}
	det := a[0][0]*(a[1][1]*a[2][2]-a[1][2]*a[2][1]) - a[0][1]*(a[1][0]*a[2][2]-a[1][2]*a[2][0]) + a[0][2]*(a[1][0]*a[2][1]-a[1][1]*a[2][0])
	if det == 0 || math.IsNaN(det) {
		return [16]float64{}, false
	}
	var inv [3][3]float64
	for i := range 3 {
		for j := range 3 {
			// The cofactor of a[j][i], over the determinant.
			r0, r1 := (j+1)%3, (j+2)%3
			c0, c1 := (i+1)%3, (i+2)%3
			inv[i][j] = (a[r0][c0]*a[r1][c1] - a[r0][c1]*a[r1][c0]) / det
		}
	}
	var out [16]float64
	for i := range 3 {
		for j := range 3 {
			out[j*4+i] = inv[i][j]
		}
		out[12+i] = -(inv[i][0]*m[12] + inv[i][1]*m[13] + inv[i][2]*m[14])
	}
	out[15] = 1
	return out, true
}
