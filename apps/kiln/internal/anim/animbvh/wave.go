package animbvh

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// waveDuration is how long a wave lasts in seconds, and waveUp and waveDown when, in parts of it, the hand starts and stops swinging. A figure of any size waves as fast.
const (
	waveDuration = 2.4
	waveUp       = 0.16
	waveDown     = 0.82
)

// waveSwings is how many times the hand goes over and back.
const waveSwings = 3

// How a raised arm waves, in degrees: the forearm swings waveSwing to either side and the hand trails it by up to waveFlick, the collar bone lifts the shoulder by waveCollar, and the whole arm leans waveAhead forward.
const (
	waveSwing  = 22.0
	waveFlick  = 14.0
	waveCollar = 16.0
	waveAhead  = 12.0
)

// wave is the arm of a wave: raised out to its side with the forearm upright beside the head, as near to it as the head, and what it wears, let it swing, the palm to the front.
type wave struct {
	arm animcore.GaitArm
	// out is how far the upper arm is raised from straight down, and lean how far the forearm leans out from straight up midway through its swing, in degrees. swing is how far it goes to either side of that.
	out, lean, swing float64
	// palm is the way the palm faces at rest.
	palm     math3d.Vec3
	duration float64
}

// planWave finds how a's arm waves on doc's rig in the pose g, keeping off the body but for what skip reports, by node and primitive.
func planWave(doc *gltf.Document, g *gaitPose, a *action, skip func(node, prim int) bool) *wave {
	i := slices.IndexFunc(g.arms, func(arm animcore.GaitArm) bool { return arm.Side == a.side })
	arm := g.arms[i]
	w := &wave{arm: arm, out: 100, lean: 8, swing: min(40, waveSwing*a.intensity), duration: a.duration}
	// An arm brought down to hang from the pose it was modelled in has its palm to the thigh.
	w.palm = arm.Hang.Inverse().RotateVec3(math3d.Vec3{X: float32(-arm.Side)})
	if hr := g.det.Hands[animcore.HandIndex(arm)]; hr.Palm.LenSq() > 0.5 {
		w.palm = hr.Palm
	}
	rp := g.rp
	if arm.Lower < 0 || arm.Hand < 0 {
		// An arm of one bone swings whole.
		w.out = 145
		return w
	}
	body, points := restParts(doc, rp, g.arms, true, skip)
	field := newSideField(body, arm.Side, 0.02*g.S)
	if len(field.out) == 0 {
		return w
	}
	shoulder, elbow := rp.RestG[arm.Upper].Pos, rp.RestG[arm.Lower].Pos
	raised := shoulder
	if arm.Shoulder >= 0 {
		collar := rp.RestG[arm.Shoulder].Pos
		raised = collar.Add(animcore.RotZ(arm.Side * waveCollar * math.Pi / 180).RotateVec3(shoulder.Sub(collar)))
	}
	margin := 0.05 * g.S
	clear := func(out, lean float64) bool {
		upper, lower := w.turns(rp, out, lean)
		at := raised.Add(upper.RotateVec3(elbow.Sub(shoulder)))
		total, near := 0, 0
		for _, p := range points[i] {
			q := raised.Add(upper.RotateVec3(p.at.Sub(shoulder)))
			if p.fore {
				q = at.Add(lower.RotateVec3(p.at.Sub(elbow)))
			}
			total++
			if arm.Side*float64(q.X)-field.at(float64(q.Y), float64(q.Z)) < margin {
				near++
			}
		}
		// A few points, such as an antenna's, may come nearer.
		return near*100 <= total
	}
	best := math.Inf(1)
	for out := 70.0; out <= 130; out += 5 {
		for lean := 0.0; lean <= 60; lean += 4 {
			// The elbow stays bent, and the forearm never goes past the line of the upper arm.
			if out+lean+w.swing > 150 {
				break
			}
			cost := (out-100)*(out-100)/225 + (lean-8)*(lean-8)/100
			if cost < best && clear(out, lean) && clear(out, lean-w.swing-waveFlick/3) {
				best, w.out, w.lean = cost, out, lean
			}
		}
	}
	if math.IsInf(best, 1) {
		// Nowhere beside the head is free of it: the arm goes as far out as it waves well.
		w.out, w.lean = 85, 150-85-w.swing
	}
	return w
}

// turns are the turns from rest of the upper arm raised out degrees and of the forearm leaning lean degrees out, the trunk upright. The elbow bends as an elbow does, which brings the palm of an arm so raised to the front.
func (w *wave) turns(rp *animclipedit.RigPose, out, lean float64) (upper, lower math3d.Quat) {
	deg := math.Pi / 180
	arm := w.arm
	sin, cos := math.Sincos(out * deg)
	up := tvec(arm.Side*sin*math.Cos(waveAhead*deg), -cos, sin*math.Sin(waveAhead*deg)).Norm()
	sin, cos = math.Sincos(lean * deg)
	fore := tvec(arm.Side*sin, cos, math.Sin(waveAhead*deg)).Norm()
	// An arm that hangs bends its elbow to the front.
	upper = animcore.QuatFromTo(math3d.Vec3{Y: -1}, up)
	hinge := rejection(fore, up)
	if hinge.Len() > 1e-4 {
		upper = math3d.QuatFromAxisAngle(up, float32(turnFrom(rejection(upper.RotateVec3(math3d.Vec3{Z: 1}), up), hinge, up))).Mul(upper)
	}
	upper = upper.Mul(arm.Hang)
	aim := arm.Lower
	if aim < 0 {
		aim = arm.Hand
	}
	if aim < 0 {
		return upper, upper
	}
	upper = animcore.QuatFromTo(upper.RotateVec3(rp.RestG[aim].Pos.Sub(rp.RestG[arm.Upper].Pos)), up).Mul(upper).Norm()
	if arm.Lower < 0 || arm.Hand < 0 {
		return upper, upper
	}
	lower = animcore.QuatFromTo(upper.RotateVec3(rp.RestG[arm.Hand].Pos.Sub(rp.RestG[arm.Lower].Pos)), fore).Mul(upper).Norm()
	return upper, lower
}

// solve raises the arm of local, the rest of the pose at t already set, as far as the wave has it then, and swings it.
func (w *wave) solve(g *gaitPose, local []math3d.Transform, t float64) {
	deg := math.Pi / 180
	rp, arm := g.rp, w.arm
	x := t / w.duration
	// The elbow bends ahead of the arm's rise and straightens after it has come down.
	raise := func(from, to, back, end float64) float32 {
		return float32(animcore.Smoothstep(from, to, x) * (1 - animcore.Smoothstep(back, end, x)))
	}
	rise, bend := raise(0, waveUp+0.03, waveDown, 1), raise(0, waveUp-0.02, waveDown+0.02, 1)
	if rise == 0 && bend == 0 {
		return
	}
	phase := 2 * math.Pi * waveSwings * min(1, max(0, (x-waveUp+0.03)/(waveDown-waveUp+0.03)))
	// The elbow gives a little against the swing.
	upper, lower := w.turns(rp, w.out-3*math.Cos(phase), w.lean+w.swing*math.Cos(phase))

	gl := rp.Globals(local)
	trunk := trunkTurn(rp, gl, arm)
	was := trunk.Inverse().Mul(gl[arm.Upper].Rot)
	if arm.Shoulder >= 0 {
		lift := trunk.Mul(animcore.RotZ(arm.Side * waveCollar * deg * float64(rise))).Mul(trunk.Inverse())
		local[arm.Shoulder].Rot = rp.ParentG(gl, arm.Shoulder).Rot.Inverse().Mul(lift).Mul(gl[arm.Shoulder].Rot).Norm()
		gl = rp.Globals(local)
	}
	top := upper.Mul(rp.RestG[arm.Upper].Rot)
	local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(trunk).Mul(was.Slerp(top, rise)).Norm()
	if arm.Lower < 0 || arm.Hand < 0 {
		return
	}
	// The forearm and the wrist share the turn that brings the palm to the front.
	fore := lower.RotateVec3(rp.RestG[arm.Hand].Pos.Sub(rp.RestG[arm.Lower].Pos)).Norm()
	twist := 0.0
	if palm := rejection(lower.RotateVec3(w.palm), fore); palm.Len() > 0.2 {
		twist = min(110*deg, max(-110*deg, turnFrom(palm, rejection(math3d.Vec3{Z: 1}, fore), fore)))
	}
	about := func(share float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(fore, float32(share*twist)).Mul(lower)
	}
	elbow := about(0.6).Mul(rp.RestG[arm.Lower].Rot)
	flick := animcore.RotZ(-arm.Side * w.swing / waveSwing * waveFlick * deg * math.Sin(phase))
	hand := flick.Mul(about(1)).Mul(rp.RestG[arm.Hand].Rot)
	local[arm.Lower].Rot = local[arm.Lower].Rot.Slerp(w.under(rp, arm.Lower, arm.Upper, top, elbow), bend).Norm()
	local[arm.Hand].Rot = local[arm.Hand].Rot.Slerp(w.under(rp, arm.Hand, arm.Lower, elbow, hand), bend).Norm()
}

// under is the local rotation of joint j turned to rot below its ancestor above turned to parent, with the joints between them as at rest.
func (w *wave) under(rp *animclipedit.RigPose, j, above int, parent, rot math3d.Quat) math3d.Quat {
	p := rp.Parents[j]
	held := parent
	if p != above && p >= 0 {
		held = parent.Mul(rp.RestG[above].Rot.Inverse()).Mul(rp.RestG[p].Rot)
	}
	return held.Inverse().Mul(rot)
}
