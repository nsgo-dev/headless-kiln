package animcore

import (
	"math"
)

func (q Quat64) Mul(o Quat64) Quat64 {
	return Quat64{
		X: q.W*o.X + q.X*o.W + q.Y*o.Z - q.Z*o.Y,
		Y: q.W*o.Y - q.X*o.Z + q.Y*o.W + q.Z*o.X,
		Z: q.W*o.Z + q.X*o.Y - q.Y*o.X + q.Z*o.W,
		W: q.W*o.W - q.X*o.X - q.Y*o.Y - q.Z*o.Z,
	}
}

func (q Quat64) Conj() Quat64 { return Quat64{X: -q.X, Y: -q.Y, Z: -q.Z, W: q.W} }

// pow scales the shortest-arc rotation of q by e.
func (q Quat64) Pow(e float64) Quat64 {
	if q.W < 0 {
		q = q.Neg()
	}
	s := math.Sqrt(q.X*q.X + q.Y*q.Y + q.Z*q.Z)
	if s < 1e-12 {
		return Quat64{W: 1}
	}
	half := math.Atan2(s, q.W) * e
	k := math.Sin(half) / s
	return Quat64{X: q.X * k, Y: q.Y * k, Z: q.Z * k, W: math.Cos(half)}
}

// afcvExpMap turns a rotation vector in radians into a unit quaternion.
func AfcvExpMap(x, y, z float64) Quat64 {
	angle := math.Sqrt(x*x + y*y + z*z)
	if angle < 1e-12 {
		return Quat64{W: 1}
	}
	k := math.Sin(angle/2) / angle
	return Quat64{X: x * k, Y: y * k, Z: z * k, W: math.Cos(angle / 2)}
}
