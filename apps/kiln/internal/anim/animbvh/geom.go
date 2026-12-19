package animbvh

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
)

// The sweep measures poses in float64, so its checks do not pick up float32 noise. NSGo Game's timeline player does the posing and the IK solve; these helpers only measure.

// pos returns where n is drawn: the origin of its world matrix. WorldTransform drops the shear a non-uniformly scaled ancestor adds to a rotated descendant, so its position can be off what is drawn.
func Pos(n *scene3d.Node) Vec {
	return VecOf(n.WorldMatrix().TransformPoint(math3d.Vec3{}))
}

func VecOf(p math3d.Vec3) Vec { return Vec{float64(p.X), float64(p.Y), float64(p.Z)} }

// vec is a float64 3-vector.
type Vec [3]float64

func (v Vec) Add(b Vec) Vec { return Vec{v[0] + b[0], v[1] + b[1], v[2] + b[2]} }

func (v Vec) Sub(b Vec) Vec { return Vec{v[0] - b[0], v[1] - b[1], v[2] - b[2]} }

func (v Vec) Scale(s float64) Vec { return Vec{v[0] * s, v[1] * s, v[2] * s} }

func (v Vec) Dot(b Vec) float64 { return v[0]*b[0] + v[1]*b[1] + v[2]*b[2] }

func (v Vec) Len() float64 { return math.Sqrt(v.Dot(v)) }

func (v Vec) Cross(b Vec) Vec {
	return Vec{v[1]*b[2] - v[2]*b[1], v[2]*b[0] - v[0]*b[2], v[0]*b[1] - v[1]*b[0]}
}

func (v Vec) Norm() Vec {
	if l := v.Len(); l > 0 {
		return v.Scale(1 / l)
	}
	return v
}

// perpendicular returns a unit vector perpendicular to v.
func Perpendicular(v Vec) Vec {
	axis := Vec{1, 0, 0}
	if math.Abs(v.Norm()[0]) > 0.9 {
		axis = Vec{0, 1, 0}
	}
	return reject(axis, v.Norm()).Norm()
}

// reject returns v without its component along the unit vector u.
func reject(v, u Vec) Vec { return v.Sub(u.Scale(v.Dot(u))) }

// q is a float64 quaternion, (x, y, z, w) like math3d.Quat.
type q struct {
	X, Y, Z, W float64 `json:"-" yaml:"-" xml:"-"`
}

func quat(r math3d.Quat) q { return q{float64(r.X), float64(r.Y), float64(r.Z), float64(r.W)} }

func (a q) Conj() q { return q{-a.X, -a.Y, -a.Z, a.W} }

// mul is the Hamilton product a·b, which applies b first, as math3d.Quat.Mul.
func (a q) Mul(b q) q {
	return q{
		a.W*b.X + a.X*b.W + a.Y*b.Z - a.Z*b.Y,
		a.W*b.Y - a.X*b.Z + a.Y*b.W + a.Z*b.X,
		a.W*b.Z + a.X*b.Y - a.Y*b.X + a.Z*b.W,
		a.W*b.W - a.X*b.X - a.Y*b.Y - a.Z*b.Z,
	}
}

// transformDelta returns how far b is from a: the position distance, the rotation angle in degrees and the largest scale component difference. The angle is 2·atan2(|v|, |w|) of a⁻¹·b in float64, which stays accurate near zero where acos does not.
func TransformDelta(a, b math3d.Transform) (pos, rotDeg, scale float64) {
	pos = float64(b.Pos.Sub(a.Pos).Len())
	rotDeg = AngleDeg(a.Rot, b.Rot)
	s := b.Scale.Sub(a.Scale)
	scale = float64(max(abs32(s.X), abs32(s.Y), abs32(s.Z)))
	return pos, rotDeg, scale
}

// angleDeg returns the angle in degrees of the rotation that takes a to b.
func AngleDeg(a, b math3d.Quat) float64 {
	d := quat(a).Conj().Mul(quat(b))
	return 2 * math.Atan2(math.Sqrt(d.X*d.X+d.Y*d.Y+d.Z*d.Z), math.Abs(d.W)) * 180 / math.Pi
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }
