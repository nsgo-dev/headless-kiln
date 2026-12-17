package anim

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// retargetIKBlendFrames eases each foot lock in and out over this many frames, as rigik does by default.
const retargetIKBlendFrames = 3

// RetargetIK turns on Retarget's contact pass, which runs on every written clip with rigik's two-bone solver.
type RetargetIK struct {
	// Feet locks each target foot, while the source foot is planted, to where the source foot stands scaled by the hip scale.
	Feet bool
	// Hands moves the left hand to keep the source's hand-to-hand relationship in the right hand's space, or with Prop each hand to keep its hold on the prop.
	Hands bool
	// KeepContacts writes each foot contact's onset as the footstep_l or footstep_r event clip events -auto-footsteps would add, unless the clip has one within 50 ms.
	KeepContacts bool
	// Prop names a joint both rigs have that the hands hold; a hand above it in the hierarchy keeps its motion and every other hand follows it.
	Prop string
}

// RetargetFeetIK is what the foot pass did to one clip. Slides are the largest horizontal distance a foot travels over one contact, measured against the ground the source foot is planted on, in the target's units.
type RetargetFeetIK struct {
	Contacts       int     `json:"contacts"`
	MaxSlideBefore float64 `json:"maxSlideBefore"`
	MaxSlideAfter  float64 `json:"maxSlideAfter"`
	Events         int     `json:"events,omitempty"`
}

// RetargetHandsIK is what the hand pass did to one clip. Gaps are the largest distance, over every frame, from a moved hand to where the source relationship puts it.
type RetargetHandsIK struct {
	Target       string   `json:"target"`
	Hands        []string `json:"hands"`
	MaxGapBefore float64  `json:"maxGapBefore"`
	MaxGapAfter  float64  `json:"maxGapAfter"`
}

// retargetIKRigs holds the joints the contact pass reads on the source and moves on the target; index 0 is the left side and 1 the right.
type retargetIKRigs struct {
	opt      RetargetIK
	src, dst *rigPose
	tHips    int
	sFeet    [2]int
	tLegs    [2]rigIKLeg
	sHands   [2]int
	tArms    [2]rigIKLeg
	ikHands  []int
	tMain    int
	sProp    int
	tProp    int
}

// newRetargetIK resolves the legs, arms and prop the pass needs through the humanoid maps of both rigs.
func newRetargetIK(o RetargetIK, sr, tr *anim3d.Rig, sMap, tMap *anim3d.BoneMap) (*retargetIKRigs, error) {
	ik := &retargetIKRigs{opt: o, src: newRigPose(sr), dst: newRigPose(tr), tHips: -1, sProp: -1, tProp: -1}
	joint := func(rig *anim3d.Rig, m *anim3d.BoneMap, role string) int {
		if j, ok := rig.BoneIndex(m.Bones[role]); ok && m.Bones[role] != "" {
			return j
		}
		return -1
	}
	ik.tHips = joint(tr, tMap, "Hips")
	chain := func(prefix, upper, lower, end string) (int, rigIKLeg) {
		s := joint(sr, sMap, prefix+end)
		leg := resolveRigIKLeg(ik.dst, joint(tr, tMap, prefix+upper), joint(tr, tMap, prefix+lower), joint(tr, tMap, prefix+end))
		if s < 0 {
			leg.valid = false
		}
		return s, leg
	}
	for side, prefix := range []string{"Left", "Right"} {
		ik.sFeet[side], ik.tLegs[side] = chain(prefix, "UpperLeg", "LowerLeg", "Foot")
		ik.sHands[side], ik.tArms[side] = chain(prefix, "UpperArm", "LowerArm", "Hand")
	}
	if o.Feet && !ik.tLegs[0].valid && !ik.tLegs[1].valid {
		return nil, errors.New("retarget: -ik feet needs a foot both models map and an upper leg, lower leg and foot chain on the target")
	}
	if !o.Hands {
		return ik, nil
	}
	if o.Prop == "" {
		ik.tMain = joint(tr, tMap, "RightHand")
		if !ik.tArms[0].valid || ik.sHands[1] < 0 || ik.tMain < 0 {
			return nil, errors.New("retarget: -ik hands needs both hands on both models and a left upper arm, lower arm and hand chain on the target")
		}
		ik.ikHands = []int{0}
		return ik, nil
	}
	var ok bool
	if ik.sProp, ok = sr.BoneIndex(o.Prop); !ok {
		return nil, fmt.Errorf("retarget: -hand-target prop %q is not a joint of the source model", o.Prop)
	}
	if ik.tProp, ok = tr.BoneIndex(o.Prop); !ok {
		return nil, fmt.Errorf("retarget: -hand-target prop %q is not a joint of the target model", o.Prop)
	}
	for side, arm := range ik.tArms {
		// A hand the prop hangs from carries it, so it keeps its own motion.
		if arm.valid && !tr.IsDescendant(arm.upper, ik.tProp) && arm.upper != ik.tProp {
			ik.ikHands = append(ik.ikHands, side)
		}
	}
	if len(ik.ikHands) == 0 {
		return nil, fmt.Errorf("retarget: -hand-target prop %q leaves no hand to move: both arms carry it or neither has an upper arm, lower arm and hand chain", o.Prop)
	}
	return ik, nil
}

// apply runs the pass on an, the clip just retargeted from the source that sample poses, rewriting the rotation channels of the joints it moves; scale is the hip scale the clip's root travel was written with.
func (ik *retargetIKRigs) apply(an *scene.GLBNodeAnimation, sample func(t time.Duration, local []math3d.Transform), scale float64) (*RetargetFeetIK, *RetargetHandsIK) {
	n := len(an.Times)
	times := make([]float64, n)
	frames := make([][]math3d.Transform, n)
	srcG := make([][]math3d.Transform, n)
	for k, t := range an.Times {
		times[k] = float64(t)
		frames[k] = slices.Clone(ik.dst.restLocal)
		local := slices.Clone(ik.src.restLocal)
		sample(time.Duration(math.Round(float64(t)*float64(time.Second))), local)
		srcG[k] = ik.src.globals(local)
	}
	for _, ch := range an.Channels {
		if ch.Times != nil || ch.Node < 0 || ch.Node >= len(ik.dst.restLocal) {
			continue
		}
		for k := range frames {
			switch v := ch.Values; ch.Path {
			case "rotation":
				frames[k][ch.Node].Rot = math3d.Quat{X: v[4*k], Y: v[4*k+1], Z: v[4*k+2], W: v[4*k+3]}
			case "translation":
				frames[k][ch.Node].Pos = math3d.Vec3{X: v[3*k], Y: v[3*k+1], Z: v[3*k+2]}
			}
		}
	}
	var moved []int
	var feet *RetargetFeetIK
	var hands *RetargetHandsIK
	if ik.opt.Feet {
		feet = &RetargetFeetIK{}
		for side, leg := range ik.tLegs {
			if leg.valid {
				ik.lockFoot(side, leg, an, frames, srcG, times, scale, feet)
				moved = append(moved, leg.upper, leg.lower, leg.foot)
			}
		}
		feet.MaxSlideBefore, feet.MaxSlideAfter = r6(feet.MaxSlideBefore), r6(feet.MaxSlideAfter)
		if feet.Events > 0 {
			sortGLBClipEvents(an.Events)
		}
	}
	if ik.opt.Hands {
		hands = ik.holdHands(frames, srcG, scale)
		for _, side := range ik.ikHands {
			arm := ik.tArms[side]
			moved = append(moved, arm.upper, arm.lower, arm.foot)
		}
	}
	writeRotationChannels(an, frames, moved)
	return feet, hands
}

// lockFoot detects the source foot's contacts with clip events -auto-footsteps' detector and pins the target foot through each one, easing in and out, to the source foot's position scaled by scale about the origin, with its height kept above the target's rest foot height as the source's is above its own. The anchor moves with the ground, so a clip walked in place keeps its treadmill.
func (ik *retargetIKRigs) lockFoot(side int, leg rigIKLeg, an *scene.GLBNodeAnimation, frames [][]math3d.Transform, srcG [][]math3d.Transform, times []float64, scale float64, rep *RetargetFeetIK) {
	sFoot := ik.sFeet[side]
	srcPos := make([][3]float64, len(frames))
	for k := range frames {
		p := srcG[k][sFoot].Pos
		srcPos[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	spans, ground := cevxContactSpansGround(srcPos, times, 0, 0)
	if len(spans) == 0 {
		return
	}
	drift := math3d.Vec3{X: float32(scale * ground[0]), Z: float32(scale * ground[1])}
	sRestY, tRestY := float64(ik.src.restG[sFoot].Pos.Y), float64(ik.dst.restG[leg.foot].Pos.Y)
	windows := make([]FootLockWindow, len(spans))
	for i, sp := range spans {
		var sum [3]float64
		for k := sp[0]; k <= sp[1]; k++ {
			dt := times[k] - times[sp[0]]
			sum[0] += scale*srcPos[k][0] - float64(drift.X)*dt
			sum[1] += tRestY + scale*(srcPos[k][1]-sRestY)
			sum[2] += scale*srcPos[k][2] - float64(drift.Z)*dt
		}
		c := float64(sp[1] - sp[0] + 1)
		windows[i] = FootLockWindow{StartFrame: sp[0], EndFrame: sp[1], StartTime: r6(times[sp[0]]), EndTime: r6(times[sp[1]]), Anchor: [3]float64{sum[0] / c, sum[1] / c, sum[2] / c}}
	}
	slide := func() float64 {
		pos := sampleJointWorldPositions(ik.dst, frames, leg.foot)
		worst := 0.0
		for _, w := range windows {
			rel := make([]math3d.Vec3, len(pos))
			for k := w.StartFrame; k <= w.EndFrame; k++ {
				rel[k] = pos[k].Sub(drift.Scale(float32(times[k] - w.StartTime)))
			}
			worst = max(worst, measureFootSlide(rel, []FootLockWindow{w}))
		}
		return worst
	}
	rep.Contacts += len(windows)
	rep.MaxSlideBefore = max(rep.MaxSlideBefore, slide())
	for k := range frames {
		weight, wi := footLockWeight(k, windows, retargetIKBlendFrames)
		if weight <= 0 {
			continue
		}
		w := windows[wi]
		anchor := math3d.Vec3{X: float32(w.Anchor[0]), Y: float32(w.Anchor[1]), Z: float32(w.Anchor[2])}.Add(drift.Scale(float32(times[k] - w.StartTime)))
		cur := ik.dst.globals(frames[k])[leg.foot].Pos
		solveLegTwoBoneIK(ik.dst, frames[k], ik.tHips, leg, cur.Lerp(anchor, float32(weight)))
	}
	rep.MaxSlideAfter = max(rep.MaxSlideAfter, slide())
	if !ik.opt.KeepContacts {
		return
	}
	name := [2]string{"footstep_l", "footstep_r"}[side]
	for _, w := range windows {
		if w.StartFrame > 0 && !hasNearbyClipEvent(an.Events, name, w.StartTime, 0.05) {
			an.Events = append(an.Events, scene.GLBClipEvent{Time: float32(w.StartTime), Name: name})
			rep.Events++
		}
	}
}

// holdHands moves each hand of ik.ikHands to the goal the source relationship gives it on every frame: the source left hand's transform in the source right hand's space, its offset scaled by scale, placed on the target right hand; or with a prop the source hand's transform in the source prop's space placed on the target prop.
func (ik *retargetIKRigs) holdHands(frames [][]math3d.Transform, srcG [][]math3d.Transform, scale float64) *RetargetHandsIK {
	rep := &RetargetHandsIK{Target: "source-relative"}
	if ik.opt.Prop != "" {
		rep.Target = "prop=" + ik.opt.Prop
	}
	for _, side := range ik.ikHands {
		rep.Hands = append(rep.Hands, ik.dst.rig.BoneName(ik.tArms[side].foot))
	}
	goals := make([]math3d.Transform, len(ik.ikHands))
	for k := range frames {
		g := ik.dst.globals(frames[k])
		for i, side := range ik.ikHands {
			if ik.opt.Prop == "" {
				rel := srcG[k][ik.sHands[1]].Inverse().Mul(srcG[k][ik.sHands[side]])
				rel.Pos = rel.Pos.Scale(float32(scale))
				goals[i] = g[ik.tMain].Mul(rel)
			} else {
				goals[i] = g[ik.tProp].Mul(srcG[k][ik.sProp].Inverse().Mul(srcG[k][ik.sHands[side]]))
			}
			rep.MaxGapBefore = max(rep.MaxGapBefore, float64(g[ik.tArms[side].foot].Pos.Sub(goals[i].Pos).Len()))
		}
		for i, side := range ik.ikHands {
			arm := ik.tArms[side]
			g = ik.dst.globals(frames[k])
			u, e, h := g[arm.upper].Pos, g[arm.lower].Pos, g[arm.foot].Pos
			bend := e.Sub(u.Add(h).Scale(0.5))
			if bend.LenSq() < 1e-10 {
				bend = math3d.Vec3{Z: -1}
			}
			solveTwoBoneChain(ik.dst, frames[k], arm, goals[i].Pos, e.Add(bend.Norm().Scale(arm.length)), goals[i].Rot.Norm())
		}
		g = ik.dst.globals(frames[k])
		for i, side := range ik.ikHands {
			rep.MaxGapAfter = max(rep.MaxGapAfter, float64(g[ik.tArms[side].foot].Pos.Sub(goals[i].Pos).Len()))
		}
	}
	rep.MaxGapBefore, rep.MaxGapAfter = r6(rep.MaxGapBefore), r6(rep.MaxGapAfter)
	return rep
}

// writeRotationChannels rewrites, from frames, the rotation channel of every joint in joints, adding one where an has none, with each key in the hemisphere of the one before.
func writeRotationChannels(an *scene.GLBNodeAnimation, frames [][]math3d.Transform, joints []int) {
	for _, j := range joints {
		values := make([]float32, 0, 4*len(frames))
		var prev math3d.Quat
		for k, f := range frames {
			q := f[j].Rot.Norm()
			if k > 0 && prev.Dot(q) < 0 {
				q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
			}
			prev = q
			values = append(values, q.X, q.Y, q.Z, q.W)
		}
		i := slices.IndexFunc(an.Channels, func(c scene.GLBNodeChannel) bool {
			return c.Node == j && c.Path == "rotation" && c.Times == nil
		})
		if i < 0 {
			an.Channels = append(an.Channels, scene.GLBNodeChannel{Node: j, Path: "rotation"})
			i = len(an.Channels) - 1
		}
		an.Channels[i].Values = values
	}
}
