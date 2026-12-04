package anim

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

// The sweep measures poses in float64, so its checks do not pick up float32 noise. NSGo Game's timeline player does the posing and the IK solve; these helpers only measure.

func pos(n *scene3d.Node) vec {
	p := n.WorldTransform().Pos
	return vec{float64(p.X), float64(p.Y), float64(p.Z)}
}

func vecOf(p math3d.Vec3) vec { return vec{float64(p.X), float64(p.Y), float64(p.Z)} }

func parentRot(n *scene3d.Node) math3d.Quat {
	return n.Parent().WorldTransform().Rot // a nil parent gives the identity
}

// vec is a float64 3-vector.
type vec [3]float64

func (v vec) add(b vec) vec       { return vec{v[0] + b[0], v[1] + b[1], v[2] + b[2]} }
func (v vec) sub(b vec) vec       { return vec{v[0] - b[0], v[1] - b[1], v[2] - b[2]} }
func (v vec) scale(s float64) vec { return vec{v[0] * s, v[1] * s, v[2] * s} }
func (v vec) dot(b vec) float64   { return v[0]*b[0] + v[1]*b[1] + v[2]*b[2] }
func (v vec) len() float64        { return math.Sqrt(v.dot(v)) }
func (v vec) cross(b vec) vec {
	return vec{v[1]*b[2] - v[2]*b[1], v[2]*b[0] - v[0]*b[2], v[0]*b[1] - v[1]*b[0]}
}

func (v vec) norm() vec {
	if l := v.len(); l > 0 {
		return v.scale(1 / l)
	}
	return v
}

// perpendicular returns a unit vector perpendicular to v.
func perpendicular(v vec) vec {
	axis := vec{1, 0, 0}
	if math.Abs(v.norm()[0]) > 0.9 {
		axis = vec{0, 1, 0}
	}
	return reject(axis, v.norm()).norm()
}

// reject returns v without its component along the unit vector u.
func reject(v, u vec) vec { return v.sub(u.scale(v.dot(u))) }

// q is a float64 quaternion, (x, y, z, w) like math3d.Quat.
type q struct{ x, y, z, w float64 }

func quat(r math3d.Quat) q { return q{float64(r.X), float64(r.Y), float64(r.Z), float64(r.W)} }

func (a q) conj() q { return q{-a.x, -a.y, -a.z, a.w} }

// mul is the Hamilton product a·b, which applies b first, as math3d.Quat.Mul.
func (a q) mul(b q) q {
	return q{
		a.w*b.x + a.x*b.w + a.y*b.z - a.z*b.y,
		a.w*b.y - a.x*b.z + a.y*b.w + a.z*b.x,
		a.w*b.z + a.x*b.y - a.y*b.x + a.z*b.w,
		a.w*b.w - a.x*b.x - a.y*b.y - a.z*b.z,
	}
}

func (a q) norm() q {
	l := math.Sqrt(a.x*a.x + a.y*a.y + a.z*a.z + a.w*a.w)
	if l == 0 {
		return q{w: 1}
	}
	return q{a.x / l, a.y / l, a.z / l, a.w / l}
}

// rotate rotates v by the rotation a, which need not be normalized.
func rotate(a q, v vec) vec {
	n := a.norm()
	u := vec{n.x, n.y, n.z}
	t := u.cross(v).scale(2)
	return v.add(t.scale(n.w)).add(u.cross(t))
}

// transformDelta returns how far b is from a: the position distance, the rotation angle in degrees and the largest scale component difference. The angle is 2·atan2(|v|, |w|) of a⁻¹·b in float64, which stays accurate near zero where acos does not.
func transformDelta(a, b math3d.Transform) (pos, rotDeg, scale float64) {
	pos = float64(b.Pos.Sub(a.Pos).Len())
	rotDeg = angleDeg(a.Rot, b.Rot)
	s := b.Scale.Sub(a.Scale)
	scale = float64(max(abs32(s.X), abs32(s.Y), abs32(s.Z)))
	return pos, rotDeg, scale
}

// angleDeg returns the angle in degrees of the rotation that takes a to b.
func angleDeg(a, b math3d.Quat) float64 {
	d := quat(a).conj().mul(quat(b))
	return 2 * math.Atan2(math.Sqrt(d.x*d.x+d.y*d.y+d.z*d.z), math.Abs(d.w)) * 180 / math.Pi
}

func abs32(v float32) float32 { return float32(math.Abs(float64(v))) }
