package blendconstraint

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Armature constraint flag bits.
const (
	armaturePreserveVolume = 1
	armatureEnvelopes      = 2
	armatureCurrentLoc     = 4
)

// armature moves its owner with its target bones as an Armature modifier moves a vertex: by each bone's pose relative to its rest, in proportion to its weight, the weights each held to at most one and then scaled to sum to one, as Blender 5.2 does. Preserve Volume blends the bones as dual quaternions: each bone's scale in its rest axes is taken out about the owner's location, as a vertex scales about itself, and blended apart from the rigid rest, which matches Blender for armature objects without scale.
func armature(x *solveCtx) (blend.Mat4, bool) {
	var lin, scl blend.Mat4
	var dq dualQuat
	total := 0.0
	p := translation(x.world)
	for i, t := range x.c.Targets {
		w := min(t.Weight, 1)
		if !x.valid[i] || t.Object == nil || w <= 0 {
			continue
		}
		b := boneNamed(t.Object, t.Bone)
		if b == nil {
			continue
		}
		aw := x.sv.world(t.Object)
		pm := x.sv.bone(t.Object, b)
		d := aw.Mul(pm).Mul(invert(b.Rest)).Mul(invert(aw))
		rest := normalized3(aw.Mul(b.Rest))
		sv := axisLengths(invert(b.Rest).Mul(pm))
		s3 := rest.mul(mat3{sv[0], 0, 0, 0, sv[1], 0, 0, 0, sv[2]}).mul(rest.transpose())
		sm := fromMat3(s3, p.sub(s3.apply(p)))
		rig := d.Mul(invert(sm))
		dq.add(rigidDual(normalized3(rig), translation(rig)), w)
		for k := range lin {
			lin[k] += d[k] * w
			scl[k] += sm[k] * w
		}
		total += w
	}
	if total == 0 {
		return x.own, false
	}
	for k := range lin {
		lin[k] /= total
		scl[k] /= total
	}
	if x.c.Data.Int("flag")&armaturePreserveVolume != 0 {
		r, l := dq.rigid()
		return fromMat3(r, l).Mul(scl).Mul(x.world), true
	}
	return lin.Mul(x.world), true
}

// dualQuat is a sum of weighted dual quaternions: the rotation q and the dual part e, which with q holds a translation.
type dualQuat struct {
	q, e quat
	n    int
}

// rigidDual is the dual quaternion of rotation r then translation l.
func rigidDual(r mat3, l vec3) dualQuat {
	q := matQuat(r).normalized()
	t := quat{0, l[0], l[1], l[2]}
	e := t.mul(q)
	for i := range e {
		e[i] *= 0.5
	}
	return dualQuat{q: q, e: e}
}

// add adds b weighted by w, turned to the same hemisphere as the first added so the blend takes the short way.
func (a *dualQuat) add(b dualQuat, w float64) {
	if a.n > 0 && a.q.dot(b.q) < 0 {
		w = -w
	}
	for i := range 4 {
		a.q[i] += b.q[i] * w
		a.e[i] += b.e[i] * w
	}
	a.n++
}

// rigid normalizes the sum and returns its rotation and translation.
func (a *dualQuat) rigid() (mat3, vec3) {
	l := math.Sqrt(a.q.dot(a.q))
	q, e := a.q, a.e
	for i := range 4 {
		q[i] /= l
		e[i] /= l
	}
	t := e.mul(quat{q[0], -q[1], -q[2], -q[3]})
	return quatMat(q), vec3{2 * t[1], 2 * t[2], 2 * t[3]}
}
