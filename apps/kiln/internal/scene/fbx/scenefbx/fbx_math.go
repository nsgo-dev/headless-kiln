package scenefbx

import (
	"math"
)

// dquat is a double-precision quaternion, in which the FBX reader composes Euler, pre and post rotations before rounding to float32.
type dquat struct{ x, y, z, w float64 }

func (a dquat) Mul(b dquat) dquat {
	return dquat{
		x: a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		y: a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		z: a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		w: a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func (a dquat) Conj() dquat { return dquat{-a.x, -a.y, -a.z, a.w} }

func (a dquat) Rotate(v [3]float64) [3]float64 {
	return d3Mul(a.mat(), v)
}

// mat returns the row-major rotation matrix of the normalised quaternion.
func (a dquat) mat() [9]float64 {
	n := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z + a.w*a.w)
	if n == 0 {
		return [9]float64{1, 0, 0, 0, 1, 0, 0, 0, 1}
	}
	x, y, z, w := a.x/n, a.y/n, a.z/n, a.w/n
	return [9]float64{
		1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y),
		2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x),
		2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y),
	}
}

func dquatAxis(axis int, deg float64) dquat {
	h := deg * math.Pi / 360
	s := math.Sin(h)
	q := dquat{w: math.Cos(h)}
	switch axis {
	case 0:
		q.x = s
	case 1:
		q.y = s
	default:
		q.z = s
	}
	return q
}

// fbxEulerOrders lists, for each FBX RotationOrder, the axes in the order they turn: eEulerXYZ turns about X first, so its matrix is Rz·Ry·Rx.
var fbxEulerOrders = [6][3]int{{0, 1, 2}, {0, 2, 1}, {1, 2, 0}, {1, 0, 2}, {2, 0, 1}, {2, 1, 0}}

// eulerOrder returns the rotation of Euler angles e (degrees, per X, Y and Z) applied in FBX RotationOrder order.
func eulerOrder(e [3]float64, order int) dquat {
	axes := fbxEulerOrders[order]
	q := dquat{w: 1}
	for _, ax := range axes {
		q = dquatAxis(ax, e[ax]).Mul(q)
	}
	return q
}

func eulerXYZ(e [3]float64) dquat { return eulerOrder(e, 0) }

// quatFromMat3d returns the unit quaternion of a row-major rotation matrix.
func quatFromMat3d(m [9]float64) dquat {
	tr := m[0] + m[4] + m[8]
	var q dquat
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = dquat{w: s / 4, x: (m[7] - m[5]) / s, y: (m[2] - m[6]) / s, z: (m[3] - m[1]) / s}
	case m[0] > m[4] && m[0] > m[8]:
		s := math.Sqrt(1+m[0]-m[4]-m[8]) * 2
		q = dquat{w: (m[7] - m[5]) / s, x: s / 4, y: (m[1] + m[3]) / s, z: (m[2] + m[6]) / s}
	case m[4] > m[8]:
		s := math.Sqrt(1+m[4]-m[0]-m[8]) * 2
		q = dquat{w: (m[2] - m[6]) / s, x: (m[1] + m[3]) / s, y: s / 4, z: (m[5] + m[7]) / s}
	default:
		s := math.Sqrt(1+m[8]-m[0]-m[4]) * 2
		q = dquat{w: (m[3] - m[1]) / s, x: (m[2] + m[6]) / s, y: (m[5] + m[7]) / s, z: s / 4}
	}
	n := math.Sqrt(q.x*q.x + q.y*q.y + q.z*q.z + q.w*q.w)
	if n == 0 || math.IsNaN(n) {
		return dquat{w: 1}
	}
	return dquat{q.x / n, q.y / n, q.z / n, q.w / n}
}

func d3Mul(m [9]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0]*v[0] + m[1]*v[1] + m[2]*v[2],
		m[3]*v[0] + m[4]*v[1] + m[5]*v[2],
		m[6]*v[0] + m[7]*v[1] + m[8]*v[2],
	}
}

func d3MulM(a, b [9]float64) [9]float64 {
	var out [9]float64
	for r := range 3 {
		for c := range 3 {
			out[r*3+c] = a[r*3]*b[c] + a[r*3+1]*b[3+c] + a[r*3+2]*b[6+c]
		}
	}
	return out
}

func d3T(m [9]float64) [9]float64 {
	return [9]float64{m[0], m[3], m[6], m[1], m[4], m[7], m[2], m[5], m[8]}
}

func d3Det(m [9]float64) float64 {
	return m[0]*(m[4]*m[8]-m[5]*m[7]) - m[1]*(m[3]*m[8]-m[5]*m[6]) + m[2]*(m[3]*m[7]-m[4]*m[6])
}

func d3Inv(m [9]float64) ([9]float64, bool) {
	det := d3Det(m)
	if math.Abs(det) < 1e-300 {
		return [9]float64{}, false
	}
	inv := [9]float64{
		m[4]*m[8] - m[5]*m[7], m[2]*m[7] - m[1]*m[8], m[1]*m[5] - m[2]*m[4],
		m[5]*m[6] - m[3]*m[8], m[0]*m[8] - m[2]*m[6], m[2]*m[3] - m[0]*m[5],
		m[3]*m[7] - m[4]*m[6], m[1]*m[6] - m[0]*m[7], m[0]*m[4] - m[1]*m[3],
	}
	for i := range inv {
		inv[i] /= det
	}
	return inv, true
}
