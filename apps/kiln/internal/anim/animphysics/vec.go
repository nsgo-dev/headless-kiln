package animphysics

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// vec is a point or direction in model space in float64, so sums over every body segment and frame differences keep their precision.
type vec [3]float64

func vecOf(v math3d.Vec3) vec { return vec{float64(v.X), float64(v.Y), float64(v.Z)} }

func (a vec) m3() math3d.Vec3 {
	return math3d.Vec3{X: float32(a[0]), Y: float32(a[1]), Z: float32(a[2])}
}

func (a vec) add(b vec) vec { return vec{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func (a vec) sub(b vec) vec { return vec{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func (a vec) scale(s float64) vec { return vec{a[0] * s, a[1] * s, a[2] * s} }

func (a vec) dot(b vec) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func (a vec) cross(b vec) vec {
	return vec{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func (a vec) len() float64 { return math.Sqrt(a.dot(a)) }

// flat is a with its height dropped, the point on the ground below it.
func (a vec) flat() vec { return vec{a[0], 0, a[2]} }

// mat3 is a 3x3 matrix, row-major.
type mat3 [3][3]float64

func (m mat3) mulVec(v vec) vec {
	return vec{m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2], m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2], m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2]}
}

func (m mat3) mul(b mat3) mat3 {
	var o mat3
	for i := range 3 {
		for j := range 3 {
			o[i][j] = m[i][0]*b[0][j] + m[i][1]*b[1][j] + m[i][2]*b[2][j]
		}
	}
	return o
}

func (m mat3) add(b mat3) mat3 {
	for i := range 3 {
		for j := range 3 {
			m[i][j] += b[i][j]
		}
	}
	return m
}

func (m mat3) transpose() mat3 {
	var o mat3
	for i := range 3 {
		for j := range 3 {
			o[i][j] = m[j][i]
		}
	}
	return o
}

// inverse returns m's inverse, or the zero matrix when m is singular.
func (m mat3) inverse() mat3 {
	c := mat3{
		{m[1][1]*m[2][2] - m[1][2]*m[2][1], m[0][2]*m[2][1] - m[0][1]*m[2][2], m[0][1]*m[1][2] - m[0][2]*m[1][1]},
		{m[1][2]*m[2][0] - m[1][0]*m[2][2], m[0][0]*m[2][2] - m[0][2]*m[2][0], m[0][2]*m[1][0] - m[0][0]*m[1][2]},
		{m[1][0]*m[2][1] - m[1][1]*m[2][0], m[0][1]*m[2][0] - m[0][0]*m[2][1], m[0][0]*m[1][1] - m[0][1]*m[1][0]},
	}
	det := m[0][0]*c[0][0] + m[0][1]*c[1][0] + m[0][2]*c[2][0]
	if math.Abs(det) < 1e-18 {
		return mat3{}
	}
	for i := range 3 {
		for j := range 3 {
			c[i][j] /= det
		}
	}
	return c
}

// rotMat is the rotation matrix of q.
func rotMat(q math3d.Quat) mat3 {
	q = q.Norm()
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	return mat3{
		{1 - 2*(y*y+z*z), 2 * (x*y - z*w), 2 * (x*z + y*w)},
		{2 * (x*y + z*w), 1 - 2*(x*x+z*z), 2 * (y*z - x*w)},
		{2 * (x*z - y*w), 2 * (y*z + x*w), 1 - 2*(x*x+y*y)},
	}
}

// pointInertia is the inertia about the origin of a unit mass at r: |r|^2 E - r r^T.
func pointInertia(r vec) mat3 {
	d := r.dot(r)
	var o mat3
	for i := range 3 {
		for j := range 3 {
			o[i][j] = -r[i] * r[j]
			if i == j {
				o[i][j] += d
			}
		}
	}
	return o
}

func (m mat3) scale(s float64) mat3 {
	for i := range 3 {
		for j := range 3 {
			m[i][j] *= s
		}
	}
	return m
}

// rotationVector is the axis times the angle in radians of the rotation q, taking the short way round.
func rotationVector(q math3d.Quat) vec {
	q = q.Norm()
	x, y, z, w := float64(q.X), float64(q.Y), float64(q.Z), float64(q.W)
	if w < 0 {
		x, y, z, w = -x, -y, -z, -w
	}
	s := math.Sqrt(x*x + y*y + z*z)
	if s < 1e-12 {
		return vec{2 * x, 2 * y, 2 * z}
	}
	a := 2 * math.Atan2(s, w)
	return vec{x / s * a, y / s * a, z / s * a}
}

// quatOf is the rotation by the rotation vector r.
func quatOf(r vec) math3d.Quat {
	a := r.len()
	if a < 1e-12 {
		return math3d.QuatIdentity()
	}
	return math3d.QuatFromAxisAngle(r.scale(1/a).m3(), float32(a))
}

// smoothstep eases u from 0 to 1 with zero slope at both ends.
func smoothstep(u float64) float64 {
	u = min(1, max(0, u))
	return u * u * (3 - 2*u)
}

func r6(x float64) float64 { return math.Round(x*1e6) / 1e6 }

func r6v(v vec) [3]float64 { return [3]float64{r6(v[0]), r6(v[1]), r6(v[2])} }

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
