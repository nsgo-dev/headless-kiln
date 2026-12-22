package blend

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/polymesh"
)

// Mat4 is a column-major 4x4 matrix, as Blender stores float[4][4]: m[12], m[13], m[14] is the translation.
type Mat4 = polymesh.Mat4

// Identity returns the identity matrix.
func Identity() Mat4 { return polymesh.Identity() }

func mat4From(v []float64) Mat4 {
	var m Mat4
	if len(v) == 16 {
		copy(m[:], v)
		return m
	}
	return Identity()
}

// rot3 is a 3x3 rotation in column-major order.
type rot3 [9]float64

func (a rot3) mul(b rot3) rot3 {
	var out rot3
	for c := range 3 {
		for r := range 3 {
			out[c*3+r] = a[r]*b[c*3] + a[3+r]*b[c*3+1] + a[6+r]*b[c*3+2]
		}
	}
	return out
}

func axisRot(axis int, angle float64) rot3 {
	s, c := math.Sincos(angle)
	switch axis {
	case 0:
		return rot3{1, 0, 0, 0, c, s, 0, -s, c}
	case 1:
		return rot3{c, 0, -s, 0, 1, 0, s, 0, c}
	}
	return rot3{c, s, 0, -s, c, 0, 0, 0, 1}
}

// eulerOrders are the axes of Blender's rotation modes 1 to 6 (XYZ, XZY, YXZ, YZX, ZXY, ZYX), in the order they apply.
var eulerOrders = [7][3]int{{}, {0, 1, 2}, {0, 2, 1}, {1, 0, 2}, {1, 2, 0}, {2, 0, 1}, {2, 1, 0}}

// eulerRot returns the rotation of euler angles e applied in Blender rotation mode order: the first axis first.
func eulerRot(e []float64, order int) rot3 {
	if order < 1 || order > 6 {
		order = 1
	}
	ax := eulerOrders[order]
	r := axisRot(ax[0], at(e, ax[0]))
	r = axisRot(ax[1], at(e, ax[1])).mul(r)
	return axisRot(ax[2], at(e, ax[2])).mul(r)
}

// quatRot returns the rotation of quaternion q (w, x, y, z, as Blender stores it), normalised; an all-zero one is the identity.
func quatRot(q []float64) rot3 {
	w, x, y, z := at(q, 0), at(q, 1), at(q, 2), at(q, 3)
	n := math.Sqrt(w*w + x*x + y*y + z*z)
	if n == 0 {
		return rot3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	w, x, y, z = w/n, x/n, y/n, z/n
	return rot3{
		1 - 2*(y*y+z*z), 2 * (x*y + w*z), 2 * (x*z - w*y),
		2 * (x*y - w*z), 1 - 2*(x*x+z*z), 2 * (y*z + w*x),
		2 * (x*z + w*y), 2 * (y*z - w*x), 1 - 2*(x*x+y*y),
	}
}

// axisAngleRot returns the rotation of angle radians about axis; a zero axis is the identity.
func axisAngleRot(axis []float64, angle float64) rot3 {
	x, y, z := at(axis, 0), at(axis, 1), at(axis, 2)
	n := math.Sqrt(x*x + y*y + z*z)
	if n == 0 {
		return rot3{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	s, c := math.Sin(angle/2), math.Cos(angle/2)
	return quatRot([]float64{c, s * x / n, s * y / n, s * z / n})
}

func at(v []float64, i int) float64 {
	if i < len(v) {
		return v[i]
	}
	return 0
}

// compose returns the matrix that scales by s, rotates by r and translates by t.
func compose(t [3]float64, r rot3, s [3]float64) Mat4 {
	return Mat4{
		r[0] * s[0], r[1] * s[0], r[2] * s[0], 0,
		r[3] * s[1], r[4] * s[1], r[5] * s[1], 0,
		r[6] * s[2], r[7] * s[2], r[8] * s[2], 0,
		t[0], t[1], t[2], 1,
	}
}
