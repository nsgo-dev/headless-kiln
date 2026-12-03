package anim

import (
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
)

// minBone is the shortest bone, in metres, Compile accepts.
const minBone = 1e-6

// ikChain is a compiled two-bone chain.
type ikChain struct {
	spec                      *TwoBone
	upper, lower, end, target *scene3d.Node // target is nil for a point target
	// hinge is the rest-pose knee hinge axis in the space of upper's parent, the reference IKResult.Bend is signed against.
	hinge vec
}

// bindRest records the chain's rest-pose hinge axis. Compile calls it while the scene is still in its rest pose.
func (k *ikChain) bindRest() {
	a, b, c := pos(k.upper), pos(k.lower), pos(k.end)
	h := b.sub(a).cross(c.sub(b))
	if h.len() < 1e-9 {
		// A straight leg has no hinge yet; use the one the solver will pick for this pole.
		h = c.sub(a).cross(k.pole().sub(a))
	}
	if h.len() < 1e-9 {
		h = perpendicular(c.sub(a))
	}
	k.hinge = rotate(quat(parentRot(k.upper)).conj(), h.norm())
}

func (k *ikChain) pole() vec {
	return vec{float64(k.spec.Pole[0]), float64(k.spec.Pole[1]), float64(k.spec.Pole[2])}
}

func (k *ikChain) goal() vec {
	if k.target != nil {
		return pos(k.target)
	}
	p := k.spec.Target.Point
	return vec{float64(p[0]), float64(p[1]), float64(p[2])}
}

// solve turns the upper and lower joints so the end reaches the target, the knee bending towards the pole. The geometry is solved analytically in float64: the knee goes where the two bone lengths and the clamped hip-to-target distance put it, on the pole side of the hip-target line; then each joint is turned by the shortest arc that carries its bone onto the solved one.
func (k *ikChain) solve() IKResult {
	a, b, c := pos(k.upper), pos(k.lower), pos(k.end)
	t, p := k.goal(), k.pole()
	l1, l2 := b.sub(a).len(), c.sub(b).len()
	reach := l1 + l2
	d := t.sub(a).len()

	dir := t.sub(a)
	if dir.len() < 1e-12 {
		dir = c.sub(a)
	}
	if dir.len() < 1e-12 {
		dir = vec{1, 0, 0}
	}
	dir = dir.norm()
	lo := math.Abs(l1 - l2)
	dc := min(max(d, lo), reach)
	clamped := d > reach || d < lo

	// The knee's side: the pole's offset from the hip-target line, else the current knee's, else any.
	side := reject(p.sub(a), dir)
	if side.len() < 1e-9 {
		side = reject(b.sub(a), dir)
	}
	if side.len() < 1e-9 {
		side = perpendicular(dir)
	}
	side = side.norm()
	cosA := 1.0
	if dc > 1e-12 {
		cosA = min(max((l1*l1+dc*dc-l2*l2)/(2*l1*dc), -1), 1)
	}
	sinA := math.Sqrt(max(0, 1-cosA*cosA))
	knee := a.add(dir.scale(l1 * cosA)).add(side.scale(l1 * sinA))
	aim := a.add(dir.scale(dc))

	turn(k.upper, b.sub(a), knee.sub(a))
	b2, c2 := pos(k.lower), pos(k.end)
	turn(k.lower, c2.sub(b2), aim.sub(b2))

	a, b, c = pos(k.upper), pos(k.lower), pos(k.end)
	bend := 0.0
	if u, l := b.sub(a), c.sub(b); u.len() > 0 && l.len() > 0 {
		bend = u.norm().cross(l.norm()).dot(rotate(quat(parentRot(k.upper)), k.hinge))
	}
	return IKResult{
		Name:    k.spec.Name,
		Dist:    float32(d),
		Reach:   float32(reach),
		Error:   float32(c.sub(aim).len()),
		Clamped: clamped,
		Bend:    float32(bend),
	}
}

// turn rotates node n in world space by the shortest arc that carries direction from onto direction to, writing the result as its local rotation.
func turn(n *scene3d.Node, from, to vec) {
	if from.len() < 1e-12 || to.len() < 1e-12 {
		return
	}
	q := fromTo(from.norm(), to.norm())
	pr := quat(parentRot(n))
	// world = parent · local, so the new local is parent⁻¹ · q · parent · local.
	local := pr.conj().mul(q).mul(pr).mul(quat(n.Local.Rot)).norm()
	n.SetRotation(math3d.Quat{X: float32(local.x), Y: float32(local.y), Z: float32(local.z), W: float32(local.w)})
}

func pos(n *scene3d.Node) vec {
	p := n.WorldTransform().Pos
	return vec{float64(p.X), float64(p.Y), float64(p.Z)}
}

func parentRot(n *scene3d.Node) math3d.Quat {
	return n.Parent().WorldTransform().Rot // a nil parent gives the identity
}

// vec is a float64 3-vector for the solver's arithmetic.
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

// reject returns v without its component along the unit vector u.
func reject(v, u vec) vec { return v.sub(u.scale(v.dot(u))) }

// perpendicular returns a unit vector perpendicular to v.
func perpendicular(v vec) vec {
	axis := vec{1, 0, 0}
	if math.Abs(v.norm()[0]) > 0.9 {
		axis = vec{0, 1, 0}
	}
	return reject(axis, v.norm()).norm()
}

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

// fromTo returns the shortest-arc rotation that carries unit vector u onto unit vector v.
func fromTo(u, v vec) q {
	d := u.dot(v)
	if d < -1+1e-12 {
		p := perpendicular(u)
		return q{p[0], p[1], p[2], 0}
	}
	c := u.cross(v)
	return q{c[0], c[1], c[2], 1 + d}.norm()
}
