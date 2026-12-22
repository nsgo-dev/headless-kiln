package gn

import "math"

// Rotation and matrix conversions the core and the function nodes share, by the standard formulas, in float64 and rounded to float32 at the end.

// M returns element (row r, column c).
func (m Mat4) M(r, c int) float32 { return m[c*4+r] }

// Set sets element (row r, column c).
func (m *Mat4) Set(r, c int, v float32) { m[c*4+r] = v }

// QuatToMat3 returns the rotation matrix of q, rows by columns, normalizing q first.
func QuatToMat3(q Quat) [3][3]float64 {
	w, x, y, z := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	l := math.Sqrt(w*w + x*x + y*y + z*z)
	if l == 0 {
		return [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	}
	w, x, y, z = w/l, x/l, y/l, z/l
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

// QuatToMat4 returns the transform matrix that rotates by q.
func QuatToMat4(q Quat) Mat4 {
	r := QuatToMat3(q)
	out := Identity
	for i := range 3 {
		for j := range 3 {
			out.Set(i, j, float32(r[i][j]))
		}
	}
	return out
}

// Mat3ToQuat returns the rotation of rotation matrix r (rows by columns), which should be orthonormal, with W not negative.
func Mat3ToQuat(r [3][3]float64) Quat {
	q := mat3ToQuatRaw(r)
	if q[0] < 0 {
		q = Quat{-q[0], -q[1], -q[2], -q[3]}
	}
	return q
}

// mat3ToQuatRaw is Mat3ToQuat leaving the sign as the branch on the largest diagonal term gives it.
func mat3ToQuatRaw(r [3][3]float64) Quat {
	var w, x, y, z float64
	tr := r[0][0] + r[1][1] + r[2][2]
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		w, x, y, z = 0.25*s, (r[2][1]-r[1][2])/s, (r[0][2]-r[2][0])/s, (r[1][0]-r[0][1])/s
	case r[0][0] > r[1][1] && r[0][0] > r[2][2]:
		s := math.Sqrt(1+r[0][0]-r[1][1]-r[2][2]) * 2
		w, x, y, z = (r[2][1]-r[1][2])/s, 0.25*s, (r[0][1]+r[1][0])/s, (r[0][2]+r[2][0])/s
	case r[1][1] > r[2][2]:
		s := math.Sqrt(1+r[1][1]-r[0][0]-r[2][2]) * 2
		w, x, y, z = (r[0][2]-r[2][0])/s, (r[0][1]+r[1][0])/s, 0.25*s, (r[1][2]+r[2][1])/s
	default:
		s := math.Sqrt(1+r[2][2]-r[0][0]-r[1][1]) * 2
		w, x, y, z = (r[1][0]-r[0][1])/s, (r[0][2]+r[2][0])/s, (r[1][2]+r[2][1])/s, 0.25*s
	}
	l := math.Sqrt(w*w + x*x + y*y + z*z)
	return Quat{float32(w / l), float32(x / l), float32(y / l), float32(z / l)}
}

// Mat3ToEuler returns the XYZ Euler angles of rotation matrix r, of the two that give it the one with the smaller sum of absolute angles.
func Mat3ToEuler(r [3][3]float64) Vec3 {
	cy := math.Hypot(r[0][0], r[1][0])
	var e1, e2 [3]float64
	if cy > 16*1.1920928955078125e-07 {
		e1 = [3]float64{math.Atan2(r[2][1], r[2][2]), math.Atan2(-r[2][0], cy), math.Atan2(r[1][0], r[0][0])}
		e2 = [3]float64{math.Atan2(-r[2][1], -r[2][2]), math.Atan2(-r[2][0], -cy), math.Atan2(-r[1][0], -r[0][0])}
	} else {
		e1 = [3]float64{math.Atan2(-r[1][2], r[1][1]), math.Atan2(-r[2][0], cy), 0}
		e2 = e1
	}
	e := e1
	if math.Abs(e2[0])+math.Abs(e2[1])+math.Abs(e2[2]) < math.Abs(e1[0])+math.Abs(e1[1])+math.Abs(e1[2]) {
		e = e2
	}
	return Vec3{X: float32(e[0]), Y: float32(e[1]), Z: float32(e[2])}
}

// QuatToEuler returns the XYZ Euler angles of q.
func QuatToEuler(q Quat) Vec3 { return Mat3ToEuler(QuatToMat3(q)) }

// quatToExpMap returns the exponential map of rotation q: its axis times its angle, the angle in [0, 2π] from the normalized quaternion as stored, without choosing the shorter way round.
func quatToExpMap(q Quat) [3]float64 {
	w, x, y, z := float64(q[0]), float64(q[1]), float64(q[2]), float64(q[3])
	l := math.Sqrt(w*w + x*x + y*y + z*z)
	if l == 0 {
		return [3]float64{}
	}
	w, x, y, z = w/l, x/l, y/l, z/l
	angle := 2 * math.Acos(max(-1, min(1, w)))
	s := math.Sqrt(x*x + y*y + z*z)
	if s < 1e-10 {
		return [3]float64{}
	}
	return [3]float64{x / s * angle, y / s * angle, z / s * angle}
}

// expMapToQuat returns the rotation of exponential map e, with W not negative.
func expMapToQuat(e [3]float64) Quat {
	angle := math.Sqrt(e[0]*e[0] + e[1]*e[1] + e[2]*e[2])
	if angle < 1e-10 {
		return QuatIdentity
	}
	s := math.Sin(angle/2) / angle
	w := math.Cos(angle / 2)
	if w < 0 {
		w, s = -w, -s
	}
	return Quat{float32(w), float32(e[0] * s), float32(e[1] * s), float32(e[2] * s)}
}

// slerpHalf returns the rotation halfway between a and b along the shorter way, the quaternion on a's side, or with W not negative when canonical is set.
func slerpHalf(a, b Quat, canonical bool) Quat {
	var d float64
	for k := range 4 {
		d += float64(a[k]) * float64(b[k])
	}
	sign := 1.0
	if d < 0 {
		sign = -1
	}
	var s [4]float64
	var l float64
	for k := range 4 {
		s[k] = float64(a[k]) + sign*float64(b[k])
		l += s[k] * s[k]
	}
	l = math.Sqrt(l)
	if l == 0 {
		return QuatIdentity
	}
	if canonical && s[0] < 0 {
		l = -l
	}
	return Quat{float32(s[0] / l), float32(s[1] / l), float32(s[2] / l), float32(s[3] / l)}
}

// Decompose splits transform m into its translation, rotation matrix and scale, a negative determinant giving negative scales.
func Decompose(m Mat4) (loc [3]float64, r [3][3]float64, scale [3]float64) {
	for c := range 3 {
		loc[c] = float64(m.M(c, 3))
		var l float64
		for k := range 3 {
			l += float64(m.M(k, c)) * float64(m.M(k, c))
		}
		scale[c] = math.Sqrt(l)
	}
	det := float64(m.M(0, 0))*(float64(m.M(1, 1))*float64(m.M(2, 2))-float64(m.M(2, 1))*float64(m.M(1, 2))) -
		float64(m.M(0, 1))*(float64(m.M(1, 0))*float64(m.M(2, 2))-float64(m.M(2, 0))*float64(m.M(1, 2))) +
		float64(m.M(0, 2))*(float64(m.M(1, 0))*float64(m.M(2, 1))-float64(m.M(2, 0))*float64(m.M(1, 1)))
	if det < 0 {
		for c := range 3 {
			scale[c] = -scale[c]
		}
	}
	for c := range 3 {
		for k := range 3 {
			if scale[c] != 0 {
				r[k][c] = float64(m.M(k, c)) / scale[c]
			}
		}
	}
	return loc, r, scale
}

// Recompose returns the transform that scales, rotates and then translates.
func Recompose(loc [3]float64, rot Quat, scale [3]float64) Mat4 {
	r := QuatToMat3(rot)
	out := Identity
	for c := range 3 {
		for k := range 3 {
			out.Set(k, c, float32(r[k][c]*scale[c]))
		}
		out.Set(c, 3, float32(loc[c]))
	}
	return out
}
