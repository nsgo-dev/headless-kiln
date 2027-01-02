package animbvh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Ambient, social and emote procedural humanoid clip kinds.
const (
	GaitStand        = "stand"
	GaitSit          = "sit"
	GaitWave         = "wave"
	GaitCheer        = "cheer"
	GaitTalk         = "talk"
	GaitSleep        = "sleep"
	GaitPatrolLook   = "patrol_look"
	GaitGuardSalute  = "guard_salute"
	GaitPickupGround = "pickup_ground"
)

// isAmbientAction reports whether kind is one of the ambient/social/emote action clips.
func isAmbientAction(kind string) bool {
	switch kind {
	case GaitStand, GaitSit, GaitWave, GaitCheer, GaitTalk, GaitSleep, GaitPatrolLook, GaitGuardSalute, GaitPickupGround:
		return true
	}
	return false
}

// isAmbientPose reports whether kind uses custom foot/body kinematics in poseAmbient rather than the default planted action.pose.
func isAmbientPose(kind string) bool {
	switch kind {
	case GaitStand, GaitSit, GaitSleep:
		return true
	}
	return false
}

// Default loop durations in seconds for ambient looping clips.
const (
	standDuration      = 4.0
	sitDuration        = 4.0
	talkDuration       = 3.6
	sleepDuration      = 4.4
	patrolLookDuration = 4.8
)

// newAmbientAction configures one of the ambient/social/emote action clips on a.
func newAmbientAction(a *action, p *animcore.GaitParams, o animcore.GaitOptions, S, froude float64, arms []animcore.GaitArm, legs [2]animcore.GaitLeg) (*action, *animcore.GaitParams, error) {
	switch o.Kind {
	case GaitStand:
		// The weight rests on one leg: the hip on that side is out and up, the shoulder over it down, the other knee loose, and two breaths pass.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		a.loop = true
		p.Reach = 1
		s := a.side
		out := actionKey{flex: -5, abd: 2, elbow: 1, oflex: -2, oabd: 2, oelbow: 6, hipsYaw: 3 * s, yaw: -2 * s, roll: 3 * s, bend: -2 * s, lean: -1, headYaw: 4 * s, headRoll: 2.5 * s}
		in := out
		in.lean, in.bend, in.headPitch, in.abd, in.oabd = -2.2, -2.4*s, 0.8, 2.6, 2.6
		for i, k := range []actionKey{out, in, out, in, out} {
			k.t = float64(i) / 4
			if i == 3 {
				k.blink = 1
			}
			a.keys = append(a.keys, k)
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = standDuration
		}

	case GaitSit:
		// Seamless looping seated idle: hips lowered to seat height with ~90 deg thigh/knee bend, relaxed torso breathing, and hands resting on knees/lap.
		a.loop = true
		a.side = -1
		a.keys = []actionKey{
			{t: 0, flex: 40, abd: 8, sweep: -10, elbow: 60, wrist: -6, oflex: 40, oabd: 8, oelbow: 60, owrist: -6, lean: 5, drop: 0.44, shift: -0.10, headPitch: 2, hand: 0.12, ohand: 0.12},
			{t: 0.25, flex: 41, abd: 9, sweep: -10, elbow: 62, wrist: -5, oflex: 41, oabd: 9, oelbow: 62, owrist: -5, yaw: 2, roll: 0.8, lean: 3.5, drop: 0.434, shift: -0.10, sway: 0.012, headYaw: 5, headPitch: 3, hand: 0.14, ohand: 0.14, lookYaw: 2, blink: 0.9},
			{t: 0.50, flex: 40, abd: 8, sweep: -10, elbow: 60, wrist: -6, oflex: 40, oabd: 8, oelbow: 60, owrist: -6, lean: 5.5, drop: 0.444, shift: -0.10, headPitch: 1.5, hand: 0.11, ohand: 0.11, flow: true},
			{t: 0.75, flex: 41, abd: 9, sweep: -10, elbow: 62, wrist: -5, oflex: 41, oabd: 9, oelbow: 62, owrist: -5, yaw: -2, roll: -0.8, lean: 3.5, drop: 0.434, shift: -0.10, sway: -0.012, headYaw: -5, headPitch: 3, hand: 0.14, ohand: 0.14, lookYaw: -2, blink: 0.9},
			{t: 1, flex: 40, abd: 8, sweep: -10, elbow: 60, wrist: -6, oflex: 40, oabd: 8, oelbow: 60, owrist: -6, lean: 5, drop: 0.44, shift: -0.10, headPitch: 2, hand: 0.12, ohand: 0.12},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = sitDuration
		}

	case GaitWave:
		// The hand goes up beside the head, where a wave swings it, and the body leans a little away from it.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		if err := requireActionArm(o.Kind, a.side, a.sideName, arms); err != nil {
			return nil, nil, err
		}
		s := a.side
		a.keys = []actionKey{{t: 0, elbow: restElbow, oelbow: restElbow}}
		// The shoulders and the head go a little with the hand, from where it is farthest out to where it is nearest the head, which gives way to it.
		for k := range 2*waveSwings + 1 {
			out := 1.0 - 2*float64(k%2)
			a.keys = append(a.keys, actionKey{t: waveUp - 0.03 + float64(k)*(waveDown-waveUp+0.03)/(2*waveSwings), elbow: restElbow, oabd: 2, oelbow: 12, yaw: -(3 + out) * s, roll: -(2.5 + 0.5*out) * s, lean: -2, bend: (5 - out) * s, drop: 0.01, sway: -(0.03 + 0.004*out) * s, headYaw: 3 * s, headPitch: 3, headRoll: (waveTilt - 2*out) * s, hand: -0.45, jaw: 2, flow: k > 0 && k < 2*waveSwings})
		}
		a.keys = append(a.keys, actionKey{t: 1, elbow: restElbow, oelbow: restElbow})
		a.eventSpecs = []actionEvent{
			// The hand is farthest out after its first swing.
			{key: 3, name: "wave_peak", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = waveDuration
		}

	case GaitCheer:
		// Celebratory dual-arm fist-pump raise with energetic torso bounce and cheer_peak event.
		a.both = true
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.14, flex: -16, abd: 14, elbow: 52, wrist: 12, lean: 12, drop: 0.10, shift: -0.02, headPitch: -4, hand: 0.45, jaw: 2},
			{t: 0.34, elbow: restElbow, lean: -10, drop: 0.0, shift: 0.03, headPitch: 12, hand: 0.5, jaw: 8, lookPitch: 6, easeIn: true},
			{t: 0.48, elbow: restElbow, lean: -3, drop: 0.065, shift: 0.01, headPitch: 6, hand: 0.5, jaw: 5, lookPitch: 3, flow: true},
			{t: 0.62, elbow: restElbow, lean: -8, drop: 0.008, shift: 0.025, headPitch: 10, hand: 0.5, jaw: 7, lookPitch: 5},
			{t: 0.78, elbow: restElbow, lean: 2, drop: 0.03, shift: 0.01, headPitch: 3, hand: 0.3, jaw: 2, flow: true},
			{t: 1, elbow: restElbow},
		}
		a.eventSpecs = []actionEvent{
			{key: 2, name: "cheer_peak"},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.7 * froude
		}

	case GaitTalk:
		// Seamless looping expressive NPC dialogue gesture loop with alternating open-hand gestures, subtle head nods and torso weight shifts.
		a.loop = true
		a.side = -1
		a.keys = []actionKey{
			{t: 0, flex: 26, abd: 8, sweep: 4, elbow: 58, wrist: -6, oflex: 22, oabd: 8, oelbow: 52, owrist: -4, yaw: 0, lean: 3, drop: 0.02, headPitch: 1, hand: -0.25, ohand: -0.20, jaw: 1},
			{t: 0.16, flex: 52, abd: 18, sweep: 14, elbow: 78, wrist: -14, oflex: 26, oabd: 10, oelbow: 60, owrist: -6, yaw: -5, roll: -1.5, lean: 5, drop: 0.025, sway: -0.022, headYaw: -6, headPitch: 5, hand: -0.38, ohand: -0.22, jaw: 5, lookYaw: -2},
			{t: 0.32, flex: 38, abd: 12, sweep: 6, elbow: 68, wrist: 4, oflex: 34, oabd: 12, oelbow: 68, owrist: -8, yaw: -2, roll: -0.5, lean: 4, drop: 0.022, sway: -0.01, headYaw: -2, headPitch: -3, hand: -0.30, ohand: -0.28, jaw: 2, blink: 0.95, flow: true},
			{t: 0.50, flex: 24, abd: 10, sweep: 4, elbow: 56, wrist: -4, oflex: 54, oabd: 18, oelbow: 80, owrist: -14, yaw: 6, roll: 1.8, lean: 5, drop: 0.025, sway: 0.024, headYaw: 7, headPitch: 4, hand: -0.22, ohand: -0.38, jaw: 6, lookYaw: 3},
			{t: 0.68, flex: 44, abd: 16, sweep: 12, elbow: 72, wrist: -10, oflex: 42, oabd: 16, oelbow: 70, owrist: -10, yaw: 2, roll: 0.6, lean: 6, drop: 0.028, sway: 0.01, headYaw: 2, headPitch: -4, hand: -0.36, ohand: -0.35, jaw: 4, flow: true},
			{t: 0.84, flex: 34, abd: 12, sweep: 8, elbow: 64, wrist: -8, oflex: 28, oabd: 10, oelbow: 58, owrist: -6, yaw: -3, roll: -1.0, lean: 4, drop: 0.022, sway: -0.014, headYaw: -4, headPitch: 3, hand: -0.30, ohand: -0.24, jaw: 3, blink: 0.9},
			{t: 1, flex: 26, abd: 8, sweep: 4, elbow: 58, wrist: -6, oflex: 22, oabd: 8, oelbow: 52, owrist: -4, yaw: 0, lean: 3, drop: 0.02, headPitch: 1, hand: -0.25, ohand: -0.20, jaw: 1},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = talkDuration
		}

	case GaitSleep:
		// Seamless looping peaceful lying-down breathing rest with relaxed limbs and non-clipping floor alignment.
		a.loop = true
		a.both = true
		a.keys = []actionKey{
			{t: 0, flex: -8, abd: 22, elbow: 22, wrist: 4, hipsPitch: -84, lean: -84, drop: 0.82, shift: -0.36, headPitch: -4, hand: -0.15, blink: 1},
			{t: 0.25, flex: -6, abd: 24, elbow: 24, wrist: 5, hipsPitch: -83.5, lean: -80.5, drop: 0.812, shift: -0.36, headPitch: -3, hand: -0.12, jaw: 1.5, blink: 1},
			{t: 0.50, flex: -8, abd: 22, elbow: 22, wrist: 4, hipsPitch: -84, lean: -84, drop: 0.82, shift: -0.36, headPitch: -4, hand: -0.15, blink: 1, flow: true},
			{t: 0.75, flex: -6, abd: 24, elbow: 24, wrist: 5, hipsPitch: -83.5, lean: -80.5, drop: 0.812, shift: -0.36, headPitch: -3, hand: -0.12, jaw: 1.5, blink: 1},
			{t: 1, flex: -8, abd: 22, elbow: 22, wrist: 4, hipsPitch: -84, lean: -84, drop: 0.82, shift: -0.36, headPitch: -4, hand: -0.15, blink: 1},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = sleepDuration
		}

	case GaitPatrolLook:
		// Seamless looping alert guard idle scanning left, pausing, scanning right, with subtle breathing.
		a.loop = true
		a.side = -1
		a.keys = []actionKey{
			{t: 0, flex: 10, abd: 8, elbow: 26, oflex: 10, oabd: 8, oelbow: 26, lean: 2, drop: 0.025, hand: 0.2, ohand: 0.2},
			{t: 0.12, flex: 11, abd: 9, elbow: 28, oflex: 11, oabd: 9, oelbow: 28, yaw: 4, roll: 1.2, lean: 1.2, drop: 0.022, sway: 0.018, headYaw: 12, headPitch: 1, hand: 0.22, ohand: 0.22, lookYaw: 14, blink: 1, flow: true},
			{t: 0.24, flex: 12, abd: 9, elbow: 28, oflex: 12, oabd: 9, oelbow: 28, yaw: 10, hipsYaw: 4, roll: 1.8, lean: 1.8, drop: 0.026, sway: 0.024, headYaw: 34, headPitch: 2, hand: 0.22, ohand: 0.22, lookYaw: 6},
			{t: 0.38, flex: 11, abd: 8, elbow: 27, oflex: 11, oabd: 8, oelbow: 27, yaw: 9, hipsYaw: 3.5, roll: 1.6, lean: 1.0, drop: 0.022, sway: 0.022, headYaw: 32, headPitch: 1, hand: 0.2, ohand: 0.2, lookYaw: 8},
			{t: 0.50, flex: 10, abd: 8, elbow: 26, oflex: 10, oabd: 8, oelbow: 26, lean: 2.2, drop: 0.027, hand: 0.2, ohand: 0.2, flow: true},
			{t: 0.62, flex: 11, abd: 9, elbow: 28, oflex: 11, oabd: 9, oelbow: 28, yaw: -4, roll: -1.2, lean: 1.2, drop: 0.022, sway: -0.018, headYaw: -12, headPitch: 1, hand: 0.22, ohand: 0.22, lookYaw: -14, blink: 1, flow: true},
			{t: 0.74, flex: 12, abd: 9, elbow: 28, oflex: 12, oabd: 9, oelbow: 28, yaw: -10, hipsYaw: -4, roll: -1.8, lean: 1.8, drop: 0.026, sway: -0.024, headYaw: -34, headPitch: 2, hand: 0.22, ohand: 0.22, lookYaw: -6},
			{t: 0.88, flex: 11, abd: 8, elbow: 27, oflex: 11, oabd: 8, oelbow: 27, yaw: -9, hipsYaw: -3.5, roll: -1.6, lean: 1.0, drop: 0.022, sway: -0.022, headYaw: -32, headPitch: 1, hand: 0.2, ohand: 0.2, lookYaw: -8},
			{t: 1, flex: 10, abd: 8, elbow: 26, oflex: 10, oabd: 8, oelbow: 26, lean: 2, drop: 0.025, hand: 0.2, ohand: 0.2},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = patrolLookDuration
		}

	case GaitGuardSalute:
		// Crisp formal military/knight salute raising hand to brow, holding with salute_hold event, and returning cleanly to attention.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		if err := requireActionArm(o.Kind, a.side, a.sideName, arms); err != nil {
			return nil, nil, err
		}
		s := a.side
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.12, elbow: restElbow, oelbow: 6, lean: -1.5, drop: 0.005, headPitch: 1, hand: -0.30, ohand: 0.15, flow: true},
			{t: 0.26, elbow: restElbow, oelbow: 6, yaw: -3 * s, lean: -3, drop: 0.004, headPitch: 2, hand: -0.38, ohand: 0.18, easeIn: true},
			{t: 0.66, elbow: restElbow, oelbow: 6, yaw: -3 * s, lean: -3, drop: 0.004, headPitch: 2, hand: -0.38, ohand: 0.18},
			{t: 0.84, elbow: restElbow, oelbow: 7, yaw: -1 * s, lean: -1, drop: 0.004, headPitch: 1, hand: -0.15, ohand: 0.10, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
		a.eventSpecs = []actionEvent{
			{key: 2, name: "salute_hold", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.6 * froude
		}

	case GaitPickupGround:
		// Smoothly bends knees and torso to floor level, grasps item with -side hand at lowest reach (pickup_grab event), and returns upright.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		if err := requireActionArm(o.Kind, a.side, a.sideName, arms); err != nil {
			return nil, nil, err
		}
		s := a.side
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.18, flex: 32, abd: 8, elbow: 24, oflex: -10, oabd: 8, oelbow: 22, yaw: -4 * s, hipsPitch: 8, lean: 20, drop: 0.16, shift: 0.02, sway: -0.012 * s, headPitch: -12, hand: -0.35, lookPitch: -6, flow: true},
			{t: 0.44, flex: 76, abd: 6, sweep: -10, elbow: 12, wrist: -10, oflex: -20, oabd: 14, oelbow: 34, yaw: -10 * s, hipsYaw: -4 * s, hipsPitch: 18, lean: 46, drop: 0.40, shift: 0.04, sway: -0.02 * s, headYaw: 6 * s, headPitch: -20, hand: 0.50, ohand: -0.10, lookPitch: -10},
			{t: 0.56, flex: 66, abd: 6, sweep: -8, elbow: 26, wrist: -4, oflex: -18, oabd: 12, oelbow: 32, yaw: -8 * s, hipsYaw: -3 * s, hipsPitch: 16, lean: 40, drop: 0.36, shift: 0.035, sway: -0.016 * s, headYaw: 4 * s, headPitch: -16, hand: 0.50, ohand: -0.08, lookPitch: -8},
			{t: 0.78, flex: 26, abd: 6, elbow: 46, wrist: 4, oflex: -6, oabd: 6, oelbow: 18, yaw: -2 * s, hipsPitch: 5, lean: 14, drop: 0.12, shift: 0.015, sway: -0.006 * s, headPitch: -4, hand: 0.40, lookPitch: -2, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
		a.eventSpecs = []actionEvent{
			{key: 2, name: "pickup_grab", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.8 * froude
		}
	}
	return a, p, nil
}

// poseAmbient poses ambient clips that need custom grounded floor/seat foot kinematics (sit, sleep).
func (a *action) poseAmbient(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	switch a.kind {
	case GaitStand:
		return a.poseStand(g, t, drop)
	case GaitSit:
		return a.poseSit(g, t, drop)
	case GaitSleep:
		return a.poseSleep(g, t, drop)
	}
	return animcore.BodyPose{}, [2]animcore.FootPose{}
}

// The stance of a stand, in leg lengths: how far to its own side of the hips' middle the ankle under the weight stays, the least and the most the hips go over to it, how far forward the other foot is put and how little when its knee would be straight, and how far out; and how far in degrees from straight ahead each foot points out, the one it was built with counted in.
const (
	standAnkle    = 0.05
	standSwayMin  = 0.03
	standSwayMax  = 0.09
	standAhead    = 0.12
	standAheadMin = 0.05
	standApart    = 0.045
	standToe      = 7.0
	standToeFree  = 10.0
	// standBroad is how far apart the hip joints are at most for the hips to tip fully.
	standBroad = 0.25
	// standLoose is how far the leg that carries nothing reaches at most, as a share of its length: a knee bent by 12 degrees.
	standLoose = 0.9945
)

// poseStand puts the hips over the foot on the action's side, as high as that leg held straight carries them, and sets the other foot down ahead, turned out, with its knee over its toes.
func (a *action) poseStand(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	share := min(a.intensity, 1.5)
	sway := 0.0
	for i, l := range g.legs {
		turn, off := standToe, math3d.Vec3{}
		if l.Side == a.side {
			sway = l.Side * min(standSwayMax*a.S, max(standSwayMin*a.S, l.Side*float64(l.Ankle.X-hips0.X)-standAnkle*a.S)) * share
		} else {
			turn, off = standToeFree, math3d.Vec3{X: float32(l.Side * standApart * a.S * share), Z: float32(standAhead * a.S * share)}
		}
		for j, parent := range g.rp.Parents {
			if parent == l.Foot {
				ahead := g.rp.RestG[j].Pos.Sub(g.rp.RestG[l.Foot].Pos)
				turn = max(0, turn-max(0, l.Side*math.Atan2(float64(ahead.X), float64(ahead.Z))*180/math.Pi))
				break
			}
		}
		yaw := l.Side * turn * share * math.Pi / 180
		at := l.Ankle.Add(off)
		feet[i] = animcore.FootPose{Ankle: at, Yaw: yaw, Down: true, Contact: at, Knee: animcore.RotY(yaw).RotateVec3(math3d.Vec3{Z: 1})}
	}
	b.HipsPos = hips0.Add(math3d.Vec3{X: float32(sway), Y: float32(-drop)})
	// Hips broad for the length of the legs tip less, or one leg would fold.
	broad := float64(g.rp.RestG[g.legs[0].Upper].Pos.Sub(g.rp.RestG[g.legs[1].Upper].Pos).Len())
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotZ(k.roll * min(1, standBroad*a.S/max(broad, 1e-6))))
	rise := math.Inf(1)
	for i, hip := range g.upperJoints(b) {
		l := g.legs[i]
		d := feet[i].Ankle.Sub(hip)
		span := float64(l.Ankle.Sub(g.rp.RestG[l.Upper].Pos).Len()) / l.Length
		reach := min(standReach, span+standReach-straightRest) * l.Length
		rise = min(rise, float64(d.Y)+math.Sqrt(max(0, reach*reach-float64(d.X)*float64(d.X)-float64(d.Z)*float64(d.Z))))
	}
	b.HipsPos.Y += float32(rise)
	for i, hip := range g.upperJoints(b) {
		if l := g.legs[i]; l.Side != a.side {
			// Narrow hips drop too little for a knee to bend over the whole step, which is then shorter.
			d := feet[i].Ankle.Sub(hip)
			reach := standLoose * l.Length
			step := math.Sqrt(max(0, reach*reach-float64(d.X)*float64(d.X)-float64(d.Y)*float64(d.Y)))
			if over := float64(d.Z) - step; over > 0 {
				feet[i].Ankle.Z -= float32(min(over, (standAhead-standAheadMin)*a.S*share))
				feet[i].Contact = feet[i].Ankle
			}
		}
	}
	return b, feet
}

// poseSit places the hips at seat height with feet planted forward on the floor so thighs and knees hold a ~90 deg seated bend.
func (a *action) poseSit(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	floorY := float64(g.legs[0].SoleY+g.legs[1].SoleY) / 2
	// Keep seat height bounded above floor clearance and within comfortable leg reach even at high intensity.
	minHipsY := floorY + 0.42*a.S
	hipDrop := min(0.50*a.S, k.drop)
	hipsY := max(minHipsY, float64(hips0.Y)-drop-hipDrop)
	shiftZ := max(-0.16*a.S, k.shift)
	b.HipsPos = math3d.Vec3{X: hips0.X + float32(k.sway), Y: float32(hipsY), Z: hips0.Z + float32(shiftZ)}
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(k.hipsPitch)).Mul(animcore.RotZ(k.roll))

	footForward := 0.32 * a.S
	for i, l := range g.legs {
		at := l.Ankle.Add(math3d.Vec3{Z: float32(footForward)})
		feet[i] = animcore.FootPose{Ankle: at, Down: true, Contact: at}
	}
	return b, feet
}

// poseSleep poses a peaceful supine breathing loop resting cleanly on the floor without clipping below it.
func (a *action) poseSleep(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	floorY := float64(g.legs[0].SoleY+g.legs[1].SoleY) / 2
	// Keep supine orientation bounded to -86 deg and hips safely above floor clearance across all intensities.
	maxPitch := -86 * math.Pi / 180
	hipsPitch := max(maxPitch, k.hipsPitch)
	lean := max(maxPitch, k.lean)
	b.Spine = animcore.RotY(0.5 * (k.hipsYaw + k.yaw)).Mul(animcore.RotX(0.85 * lean))
	b.Chest = animcore.RotY(0.8 * k.yaw).Mul(animcore.RotX(0.95 * lean))
	b.UpperChest = animcore.RotY(k.yaw).Mul(animcore.RotX(lean))
	if g.upperChest < 0 {
		b.Chest = b.UpperChest
	}
	h := a.lagged(t)
	hLean := max(maxPitch, h.lean)
	b.Neck = animcore.RotY(0.8*h.yaw + 0.4*h.headYaw).Mul(animcore.RotX(0.95*hLean - 0.3*h.headPitch))
	b.Head = animcore.RotY(0.6*h.yaw + h.headYaw).Mul(animcore.RotX(0.95*hLean - 0.6*h.headPitch))

	minHipsY := floorY + 0.13*a.S
	hipsY := max(minHipsY, float64(hips0.Y)-drop-k.drop)
	shiftZ := max(-0.40*a.S, k.shift)
	b.HipsPos = math3d.Vec3{X: hips0.X + float32(k.sway), Y: float32(hipsY), Z: hips0.Z + float32(shiftZ)}
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(hipsPitch)).Mul(animcore.RotZ(k.roll))

	footExtend := 0.24 * a.S
	for i, l := range g.legs {
		at := l.Ankle.Add(math3d.Vec3{Z: float32(footExtend)})
		feet[i] = animcore.FootPose{Ankle: at, Down: true, Contact: at}
	}
	return b, feet
}
