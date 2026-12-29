package animbvh

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// retargetIKRigs holds the joints the contact pass reads on the source and moves on the target; index 0 is the left side and 1 the right.
type retargetIKRigs struct {
	opt      animcore.RetargetIK
	src, dst *animclipedit.RigPose
	tHips    int
	sFeet    [2]int
	tLegs    [2]animcore.RigIKLeg
	sHands   [2]int
	tArms    [2]animcore.RigIKLeg
	ikHands  []int
	tMain    int
	sProp    int
	tProp    int
}

// newRetargetIK resolves the legs, arms and prop the pass needs through the humanoid maps of both rigs.
func newRetargetIK(o animcore.RetargetIK, sr, tr *anim3d.Rig, sMap, tMap *anim3d.BoneMap) (*retargetIKRigs, error) {
	ik := &retargetIKRigs{opt: o, src: animclipedit.NewRigPose(sr), dst: animclipedit.NewRigPose(tr), tHips: -1, sProp: -1, tProp: -1}
	joint := func(rig *anim3d.Rig, m *anim3d.BoneMap, role string) int {
		if j, ok := rig.BoneIndex(m.Bones[role]); ok && m.Bones[role] != "" {
			return j
		}
		return -1
	}
	ik.tHips = joint(tr, tMap, "Hips")
	chain := func(prefix, upper, lower, end string) (int, animcore.RigIKLeg) {
		s := joint(sr, sMap, prefix+end)
		leg := ResolveRigIKLeg(ik.dst, joint(tr, tMap, prefix+upper), joint(tr, tMap, prefix+lower), joint(tr, tMap, prefix+end))
		if s < 0 {
			leg.Valid = false
		}
		return s, leg
	}
	for side, prefix := range []string{"Left", "Right"} {
		ik.sFeet[side], ik.tLegs[side] = chain(prefix, "UpperLeg", "LowerLeg", "Foot")
		ik.sHands[side], ik.tArms[side] = chain(prefix, "UpperArm", "LowerArm", "Hand")
	}
	if o.Feet && !ik.tLegs[0].Valid && !ik.tLegs[1].Valid {
		return nil, errors.New("retarget: -ik feet needs a foot both models map and an upper leg, lower leg and foot chain on the target")
	}
	if !o.Hands {
		return ik, nil
	}
	if o.Prop == "" {
		ik.tMain = joint(tr, tMap, "RightHand")
		if !ik.tArms[0].Valid || ik.sHands[1] < 0 || ik.tMain < 0 {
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
		if arm.Valid && !tr.IsDescendant(arm.Upper, ik.tProp) && arm.Upper != ik.tProp {
			ik.ikHands = append(ik.ikHands, side)
		}
	}
	if len(ik.ikHands) == 0 {
		return nil, fmt.Errorf("retarget: -hand-target prop %q leaves no hand to move: both arms carry it or neither has an upper arm, lower arm and hand chain", o.Prop)
	}
	return ik, nil
}

// apply runs the pass on an, the clip just retargeted from the source that sample poses, rewriting the rotation channels of the joints it moves; scale is the hip scale the clip's root travel was written with.
func (ik *retargetIKRigs) Apply(an *scenecore4.GLBNodeAnimation, sample func(t time.Duration, local []math3d.Transform), scale float64) (*animcore.RetargetFeetIK, *animcore.RetargetHandsIK) {
	n := len(an.Times)
	times := make([]float64, n)
	frames := make([][]math3d.Transform, n)
	srcG := make([][]math3d.Transform, n)
	for k, t := range an.Times {
		times[k] = float64(t)
		frames[k] = slices.Clone(ik.dst.RestLocal)
		local := slices.Clone(ik.src.RestLocal)
		sample(time.Duration(math.Round(float64(t)*float64(time.Second))), local)
		srcG[k] = ik.src.Globals(local)
	}
	for _, ch := range an.Channels {
		if ch.Times != nil || ch.Node < 0 || ch.Node >= len(ik.dst.RestLocal) {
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
	var feet *animcore.RetargetFeetIK
	var hands *animcore.RetargetHandsIK
	if ik.opt.Feet {
		feet = &animcore.RetargetFeetIK{}
		travel, loops := loopTravel(ik.dst, frames, ik.tHips, ik.tLegs)
		for side, leg := range ik.tLegs {
			if leg.Valid {
				ik.lockFoot(side, leg, an, frames, srcG, times, scale, travel, loops, feet)
				moved = append(moved, leg.Upper, leg.Lower, leg.Foot)
			}
		}
		feet.MaxSlideBefore, feet.MaxSlideAfter = animcore.R6(feet.MaxSlideBefore), animcore.R6(feet.MaxSlideAfter)
		if feet.Events > 0 {
			animcore.SortGLBClipEvents(an.Events)
		}
	}
	if ik.opt.Hands {
		hands = ik.holdHands(frames, srcG, scale)
		for _, side := range ik.ikHands {
			arm := ik.tArms[side]
			moved = append(moved, arm.Upper, arm.Lower, arm.Foot)
		}
	}
	animcore.WriteRotationChannels(an, frames, moved)
	return feet, hands
}

// lockFoot detects the source foot's contacts with clip events -auto-footsteps' detector and pins the target foot through each one, easing in and out, to the source foot's position scaled by scale about the origin, with its height kept above the target's rest foot height as the source's is above its own. The anchor moves with the ground, so a clip walked in place keeps its treadmill. On a clip that loops, its last frame its first moved by travel, a contact running over the loop point is one contact, and both ends of the clip get the same correction.
func (ik *retargetIKRigs) lockFoot(side int, leg animcore.RigIKLeg, an *scenecore4.GLBNodeAnimation, frames [][]math3d.Transform, srcG [][]math3d.Transform, times []float64, scale float64, travel math3d.Vec3, loops bool, rep *animcore.RetargetFeetIK) {
	sFoot := ik.sFeet[side]
	srcPos := make([][3]float64, len(frames))
	for k := range frames {
		p := srcG[k][sFoot].Pos
		srcPos[k] = [3]float64{float64(p.X), float64(p.Y), float64(p.Z)}
	}
	spans, ground := animcore.CevxContactSpansGround(srcPos, times, 0, 0)
	if len(spans) == 0 {
		return
	}
	drift := math3d.Vec3{X: float32(scale * ground[0]), Z: float32(scale * ground[1])}
	sRestY, tRestY := float64(ik.src.RestG[sFoot].Pos.Y), float64(ik.dst.RestG[leg.Foot].Pos.Y)
	windows := make([]animcore.FootLockWindow, len(spans))
	for i, sp := range spans {
		var sum [3]float64
		for k := sp[0]; k <= sp[1]; k++ {
			dt := times[k] - times[sp[0]]
			sum[0] += scale*srcPos[k][0] - float64(drift.X)*dt
			sum[1] += tRestY + scale*(srcPos[k][1]-sRestY)
			sum[2] += scale*srcPos[k][2] - float64(drift.Z)*dt
		}
		c := float64(sp[1] - sp[0] + 1)
		windows[i] = animcore.FootLockWindow{StartFrame: sp[0], EndFrame: sp[1], StartTime: animcore.R6(times[sp[0]]), EndTime: animcore.R6(times[sp[1]]), Anchor: [3]float64{sum[0] / c, sum[1] / c, sum[2] / c}}
	}
	contacts := windows
	if loops {
		windows = loopLockWindows(windows, times, travel, drift)
		contacts = windows[len(windows)/3 : 2*len(windows)/3]
	}
	slide := func() float64 {
		pos := sampleJointWorldPositions(ik.dst, frames, leg.Foot)
		worst := 0.0
		for _, w := range windows {
			w.StartFrame, w.EndFrame = max(w.StartFrame, 0), min(w.EndFrame, len(pos)-1)
			if w.StartFrame >= w.EndFrame {
				continue
			}
			rel := make([]math3d.Vec3, len(pos))
			for k := w.StartFrame; k <= w.EndFrame; k++ {
				rel[k] = pos[k].Sub(drift.Scale(float32(times[k] - w.StartTime)))
			}
			worst = max(worst, measureFootSlide(rel, []animcore.FootLockWindow{w}))
		}
		return worst
	}
	rep.Contacts += len(contacts)
	rep.MaxSlideBefore = max(rep.MaxSlideBefore, slide())
	for k := range frames {
		weight, wi := footLockWeight(k, windows, animcore.RetargetIKBlendFrames)
		if weight <= 0 {
			continue
		}
		w := windows[wi]
		anchor := math3d.Vec3{X: float32(w.Anchor[0]), Y: float32(w.Anchor[1]), Z: float32(w.Anchor[2])}.Add(drift.Scale(float32(times[k] - w.StartTime)))
		cur := ik.dst.Globals(frames[k])[leg.Foot].Pos
		solveLegTwoBoneIK(ik.dst, frames[k], ik.tHips, leg, cur.Lerp(anchor, float32(weight)))
	}
	rep.MaxSlideAfter = max(rep.MaxSlideAfter, slide())
	if !ik.opt.KeepContacts {
		return
	}
	name := [2]string{"footstep_l", "footstep_r"}[side]
	for _, w := range contacts {
		if w.StartFrame > 0 && !animcore.HasNearbyClipEvent(an.Events, name, w.StartTime, 0.05) {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: float32(w.StartTime), Name: name})
			rep.Events++
		}
	}
}

// holdHands moves each hand of ik.ikHands to the goal the source relationship gives it on every frame: the source left hand's transform in the source right hand's space, its offset scaled by scale, placed on the target right hand; or with a prop the source hand's transform in the source prop's space placed on the target prop.
func (ik *retargetIKRigs) holdHands(frames [][]math3d.Transform, srcG [][]math3d.Transform, scale float64) *animcore.RetargetHandsIK {
	rep := &animcore.RetargetHandsIK{Target: "source-relative"}
	if ik.opt.Prop != "" {
		rep.Target = "prop=" + ik.opt.Prop
	}
	for _, side := range ik.ikHands {
		rep.Hands = append(rep.Hands, ik.dst.Rig.BoneName(ik.tArms[side].Foot))
	}
	goals := make([]math3d.Transform, len(ik.ikHands))
	for k := range frames {
		g := ik.dst.Globals(frames[k])
		for i, side := range ik.ikHands {
			if ik.opt.Prop == "" {
				rel := srcG[k][ik.sHands[1]].Inverse().Mul(srcG[k][ik.sHands[side]])
				rel.Pos = rel.Pos.Scale(float32(scale))
				goals[i] = g[ik.tMain].Mul(rel)
			} else {
				goals[i] = g[ik.tProp].Mul(srcG[k][ik.sProp].Inverse().Mul(srcG[k][ik.sHands[side]]))
			}
			rep.MaxGapBefore = max(rep.MaxGapBefore, float64(g[ik.tArms[side].Foot].Pos.Sub(goals[i].Pos).Len()))
		}
		for i, side := range ik.ikHands {
			arm := ik.tArms[side]
			g = ik.dst.Globals(frames[k])
			u, e, h := g[arm.Upper].Pos, g[arm.Lower].Pos, g[arm.Foot].Pos
			bend := e.Sub(u.Add(h).Scale(0.5))
			if bend.LenSq() < 1e-10 {
				bend = math3d.Vec3{Z: -1}
			}
			SolveTwoBoneChain(ik.dst, frames[k], arm, goals[i].Pos, e.Add(bend.Norm().Scale(arm.Length)), goals[i].Rot.Norm())
		}
		g = ik.dst.Globals(frames[k])
		for i, side := range ik.ikHands {
			rep.MaxGapAfter = max(rep.MaxGapAfter, float64(g[ik.tArms[side].Foot].Pos.Sub(goals[i].Pos).Len()))
		}
	}
	rep.MaxGapBefore, rep.MaxGapAfter = animcore.R6(rep.MaxGapBefore), animcore.R6(rep.MaxGapAfter)
	return rep
}
