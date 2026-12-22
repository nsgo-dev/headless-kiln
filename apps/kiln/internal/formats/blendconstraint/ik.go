package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// IK constraint flag bits.
const ikTail = 1

// ik turns the chain of bones ending at its owner so the owner's tail (its head without Use Tail) reaches the target, the chain as many bones up as its chain count (all of them for 0), solved by damped least squares from the chain's pose, which leaves each bone's twist about its own axis as it was. A pole target then turns the whole chain about the line from its root to the target until the root bone's X axis, turned by the pole angle, faces the pole. This approximates Blender's standard IK solver, which kiln reports.
func ik(x *solveCtx) (blend.Mat4, bool) {
	o, b := x.owner.o, x.owner.b
	if b == nil || len(x.tars) == 0 || !x.valid[0] {
		return x.own, false
	}
	d := x.c.Data
	var chain []*blend.Bone
	for c := b; c != nil; c = c.Parent {
		chain = append([]*blend.Bone{c}, chain...)
		if n := int(d.Int("rootbone")); n > 0 && len(chain) == n {
			break
		}
	}
	aw := x.sv.world(o)
	awi := invert(aw)
	goal := translation(awi.Mul(x.tarWorld[0]))
	// Pose matrices of the chain in armature space, the owner's as its stack has it so far.
	poses := make([]blend.Mat4, len(chain))
	for i, c := range chain[:len(chain)-1] {
		poses[i] = x.sv.bone(o, c)
	}
	poses[len(chain)-1] = awi.Mul(x.world)
	// Each bone's pose relative to its parent's, which turning a bone carries its children by.
	rel := make([]blend.Mat4, len(chain))
	for i := 1; i < len(chain); i++ {
		rel[i] = invert(poses[i-1]).Mul(poses[i])
	}
	tail := d.Int("flag")&ikTail != 0
	end := func() vec3 {
		p := poses[len(chain)-1]
		if tail {
			return transformPoint(p, vec3{0, b.Length, 0})
		}
		return translation(p)
	}
	rebuild := func(from int) {
		for i := max(from, 1); i < len(chain); i++ {
			poses[i] = poses[i-1].Mul(rel[i])
		}
	}
	turn := func(i int, r mat3) {
		h := translation(poses[i])
		m := fromMat3(r, h.sub(r.apply(h))).Mul(poses[i])
		poses[i] = m
		if i > 0 {
			rel[i] = invert(poses[i-1]).Mul(poses[i])
		}
		rebuild(i + 1)
	}
	iters := int(d.Int("iterations"))
	if iters <= 0 {
		iters = 500
	}
	n := len(chain)
	if !tail {
		n--
	}
	for range iters * 4 {
		e := end()
		err := goal.sub(e)
		if err.length() < 1e-9 || n == 0 {
			break
		}
		// Jacobian of the end point by a turn of each bone about each armature axis through its head.
		cols := make([]vec3, 0, 3*n)
		for i := range n {
			arm := e.sub(translation(poses[i]))
			for a := range 3 {
				var ax vec3
				ax[a] = 1
				cols = append(cols, ax.cross(arm))
			}
		}
		var jjt mat3
		for _, c := range cols {
			for r := range 3 {
				for k := range 3 {
					jjt[k*3+r] += c[r] * c[k]
				}
			}
		}
		const damp = 1e-4
		for k := range 3 {
			jjt[k*3+k] += damp
		}
		y := inverse3(jjt).apply(err)
		for i := range n {
			w := vec3{cols[3*i].dot(y), cols[3*i+1].dot(y), cols[3*i+2].dot(y)}
			if l := w.length(); l > 1e-15 {
				turn(i, axisAngle(w.scale(1/l), math.Min(l, 0.5)))
			}
		}
	}
	if pole, ok := x.sv.ikPole(x.c); ok {
		root := translation(poses[0])
		axis := goal.sub(root).normalized()
		flat := func(v vec3) vec3 { return v.sub(axis.scale(v.dot(axis))).normalized() }
		want := flat(transformPoint(awi, pole).sub(root))
		have := flat(axisAngle(axis, d.Float("poleangle")).apply(normalized3(poses[0]).col(0)))
		ang := math.Atan2(have.cross(want).dot(axis), have.dot(want))
		turn(0, axisAngle(axis, ang))
	}
	// The chain's other bones take their solved pose; the owner's returns as the result.
	for i, c := range chain[:len(chain)-1] {
		x.sv.setBone(o, c, poses[i])
	}
	return invert(x.space).Mul(aw.Mul(poses[len(chain)-1])), true
}

// ikPole is the world location of c's pole target, if it has one.
func (sv *solver) ikPole(c *Constraint) (vec3, bool) {
	d := c.Data
	ob := sv.s.object(d.Deref("poletar"))
	if ob == nil {
		return vec3{}, false
	}
	r := ref{o: ob}
	if name := d.String("polesubtarget"); name != "" {
		if r.b = boneNamed(ob, name); r.b == nil {
			return vec3{}, false
		}
	}
	return translation(sv.refWorld(r, 0)), true
}
