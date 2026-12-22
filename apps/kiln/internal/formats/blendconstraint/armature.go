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

// envelope is a bone's envelope in its armature's rest space: the segment from its head to its tail, the radius at either end, which runs evenly between them and rounds off past the ends, and the distance it falls off over beyond that. The bone's envelope weight, which the Armature modifier multiplies by, the constraint leaves out.
type envelope struct {
	head, tail             vec3
	radHead, radTail, dist float64
}

// envelopeOf is bone b's envelope; its envelope weight is left out.
func envelopeOf(b *blend.Bone) envelope {
	e := b.Envelope
	return envelope{head: vec3(b.Head), tail: vec3(b.Tail), radHead: e.HeadRadius, radTail: e.TailRadius, dist: e.Distance}
}

// at is the envelope's weight at p, in the armature's rest space: one inside the radius, falling off as one less the square of how far past the radius p is over the falloff distance, to nothing at its end.
func (e envelope) at(p vec3) float64 {
	seg := e.tail.sub(e.head)
	t := 0.0
	if l2 := seg.dot(seg); l2 > 0 {
		t = min(max(p.sub(e.head).dot(seg)/l2, 0), 1)
	}
	rad := e.radHead + (e.radTail-e.radHead)*t
	d := p.sub(e.head.add(seg.scale(t))).length()
	switch {
	case d <= rad:
		return 1
	case d < rad+e.dist:
		f := (d - rad) / e.dist
		return 1 - f*f
	}
	return 0
}

// armature moves its owner with its target bones as an Armature modifier moves a vertex: by each bone's pose relative to its rest, in proportion to its weight, the weights each held to at most one, times each bone's envelope weight at the owner with Multiply by Envelope, and then scaled to sum to one, as Blender 5.2 does. Preserve Volume blends the bones as dual quaternions: each bone's scale in its rest axes is taken out about the owner's location, as a vertex scales about itself, and blended apart from the rigid rest, which matches Blender for armature objects without scale.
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
		if x.c.Data.Int("flag")&armatureEnvelopes != 0 {
			w *= envelopeOf(b).at(transformPoint(invert(aw), p))
			if w <= 0 {
				continue
			}
		}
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
