package blendconstraint

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Spline IK flags (bSplineIKConstraint.flag) and scale modes (yScaleMode, xzScaleMode).
const (
	splineChainOffset = 2
	splineEven        = 8
	splineNoRadius    = 16
	splineBulgeMin    = 32
	splineBulgeMax    = 64
	splineOrigScale   = 128

	yScaleNone     = 0
	yScaleFit      = 1
	yScaleOriginal = 2

	xzScaleNone     = 0
	xzScaleOriginal = 1
	xzScaleInverse  = 2
	xzScaleVolume   = 3
)

// splineIK lays the chain of bones ending at its owner (as many as its chain count) along the target curve's path, in the armature object's space: each joint at a point of the path, spaced by the bones' lengths (or evenly), over the whole path when the chain fits the curve or over the length of the chain otherwise, the chain's root on the path's start (or kept where it is with Chain Offset). Each bone then turns by the shortest rotation from where its parent's turn carried it to point from its head's point to its tail's, keeping its twist, its Y scale stretches it to that length when it fits the curve, and its X and Z scales follow the scale mode, times the path's radius at the bone's middle.
func splineIK(x *solveCtx) (blend.Mat4, bool) {
	o, b := x.owner.o, x.owner.b
	d := x.c.Data
	co := x.c.Targets[0].Object
	p := x.sv.pathOf(co)
	n := int(d.Int("chainlen"))
	if b == nil || p == nil || p.length == 0 || n <= 0 {
		return x.own, false
	}
	var chain []*blend.Bone
	for c := b; c != nil && len(chain) < n; c = c.Parent {
		chain = append([]*blend.Bone{c}, chain...)
	}
	aw := x.sv.world(o)
	awi := invert(aw)
	toWorld := x.tarWorld[0]
	if d.Int("flag")&splineChainOffset != 0 {
		// With Chain Offset Blender 5.2 reads the curve's points without the curve object's transform, its location being moved to the root anyway.
		toWorld = identity()
	}
	poses := make([]blend.Mat4, len(chain))
	for i, c := range chain[:len(chain)-1] {
		poses[i] = x.sv.bone(o, c)
	}
	poses[len(chain)-1] = awi.Mul(x.world)
	flag := d.Int("flag")
	yMode, xzMode := d.Int("yScaleMode"), d.Int("xzScaleMode")
	total := 0.0
	for _, c := range chain {
		total += c.Length
	}
	// Each joint's fraction of the way along the path.
	joints := make([]float64, len(chain)+1)
	acc := 0.0
	for i, c := range chain {
		acc += c.Length
		joints[i+1] = acc / total
		if flag&splineEven != 0 && yMode == yScaleFit {
			joints[i+1] = float64(i+1) / float64(len(chain))
		}
	}
	local := func(t float64) vec3 { return p.at(t).pos }
	at := func(t float64) pathSample {
		s := p.at(t)
		s.pos = transformPoint(awi.Mul(toWorld), s.pos)
		return s
	}
	// reach is the first bone whose head the path does not reach, which, like those after it, keeps the pose its parent's turn carries it to.
	reach := len(chain)
	if yMode != yScaleFit {
		// Each joint is where the path, in the curve object's own space, comes as far from the joint before as the bone is long: its rest length, or its posed length under Bone Original.
		for i, c := range chain {
			l := c.Length
			if yMode == yScaleOriginal {
				l *= axisLengths(poses[i])[1]
			}
			if i >= reach {
				break
			}
			from := local(joints[i])
			lo, hi := joints[i], 1.0
			if local(hi).sub(from).length() < l {
				joints[i+1], reach = hi, i+1
				continue
			}
			for range 60 {
				mid := (lo + hi) / 2
				if local(mid).sub(from).length() < l {
					lo = mid
				} else {
					hi = mid
				}
			}
			joints[i+1] = (lo + hi) / 2
		}
	}
	var off vec3
	if flag&splineChainOffset != 0 {
		off = translation(poses[0]).sub(at(joints[0]).pos)
	}
	orig := append([]blend.Mat4(nil), poses...)
	var parent blend.Mat4
	for i, c := range chain {
		if i >= reach {
			parent = parent.Mul(invert(orig[i-1])).Mul(orig[i])
			poses[i] = parent
			continue
		}
		h, t := at(joints[i]), at(joints[i+1])
		dir := t.pos.sub(h.pos)
		// The bone as its parent's turn has carried it, its scale and any shear its parent's scale gives it kept.
		old := to3(orig[i])
		if i > 0 {
			old = to3(parent.Mul(invert(orig[i-1])).Mul(orig[i]))
		}
		turned := old
		if dir.length() > 0 {
			turned = rotationBetween(old.col(1).normalized(), dir.normalized()).mul(old)
		}
		if i > 0 && flag&splineChainOffset != 0 {
			// With Chain Offset a bone keeps its head's offset from its parent's tail, turned as its parent turned.
			prevTail := transformPoint(orig[i-1], vec3{0, chain[i-1].Length, 0})
			turn := to3(parent).mul(inverse3(to3(orig[i-1])))
			off = off.add(turn.apply(translation(orig[i]).sub(prevTail)))
		}
		parent = fromMat3(turned, h.pos.add(off))
		r := normalized3(parent)
		ps := axisLengths(orig[i])
		// The bone stretches from its head's joint to its tail's, which is its own length in world space unless it fits the curve.
		sy := dir.length() / c.Length
		// Inverse Scale and Volume Preserve scale X and Z against the bone's stretch, from its original scale under Use Original Scale.
		stretch, bx, bz := sy, 1.0, 1.0
		if flag&splineOrigScale != 0 {
			stretch, bx, bz = sy/ps[1], ps[0], ps[2]
		}
		sx, sz := 1.0, 1.0
		switch xzMode {
		case xzScaleOriginal:
			sx, sz = ps[0], ps[2]
		case xzScaleInverse:
			sx, sz = bx/stretch, bz/stretch
		case xzScaleVolume:
			bulge := math.Pow(1/stretch, d.Float("bulge"))
			switch {
			case bulge > 1 && flag&splineBulgeMax != 0:
				bulge = softLimit(bulge, d.Float("bulge_max"), d.Float("bulge_smooth"))
			case bulge < 1 && flag&splineBulgeMin != 0:
				bulge = softLimit(bulge, d.Float("bulge_min"), d.Float("bulge_smooth"))
			}
			sx, sz = bx*math.Sqrt(bulge), bz*math.Sqrt(bulge)
		}
		if flag&splineNoRadius == 0 {
			rad := (h.radius + t.radius) / 2
			sx, sz = sx*rad, sz*rad
		}
		poses[i] = compose(h.pos.add(off), r, vec3{sx, sy, sz})
	}
	for i, c := range chain[:len(chain)-1] {
		x.sv.setBone(o, c, poses[i])
	}
	return x.toOwn(aw.Mul(poses[len(chain)-1])), true
}

// splineWarnings reports the Spline IK settings kiln approximates: Even Divisions on a chain that does not fit the curve, and a chain longer than its curve, whose bones past the curve's end Blender lays otherwise, the curve taken as the file saved it.
func (s *Stacks) splineWarnings(o *blend.Object, bone, owner string, c *Constraint) {
	d := c.Data
	if d.Int("yScaleMode") == yScaleFit {
		return
	}
	if d.Int("flag")&splineEven != 0 {
		s.warn(owner, fmt.Sprintf("the spline_ik constraint %q spaces its bones evenly without fitting the curve, which is approximated", c.Name))
	}
	t := c.Targets[0].Object
	if t == nil {
		return
	}
	p := s.pathOf(t)
	total := 0.0
	n := int(d.Int("chainlen"))
	for b := boneNamed(o, bone); b != nil && n > 0; b, n = b.Parent, n-1 {
		total += b.Length
	}
	if p != nil && total > p.length {
		s.warn(owner, fmt.Sprintf("the spline_ik constraint %q's chain is longer than its curve, which is approximated", c.Name))
	}
}
