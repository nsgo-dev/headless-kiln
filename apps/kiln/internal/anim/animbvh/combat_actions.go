package animbvh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Extended game-character procedural action clip kinds.
const (
	GaitCrouch   = "crouch"
	GaitDodge    = "dodge"
	GaitBlock    = "block"
	GaitStrafeL  = "strafe_l"
	GaitStrafeR  = "strafe_r"
	GaitDeath    = "death"
	GaitInteract = "interact"
	GaitClimb    = "climb"
)

// actionEvent is a timed clip event attached to an action: when key >= 0 it snaps and tracks a.keys[key].t, otherwise it snaps frac*a.duration to a frame.
type actionEvent struct {
	key     int
	frac    float64
	name    string
	payload string
}

// isCombatAction reports whether kind is one of the extended game-character action clips.
func isCombatAction(kind string) bool {
	switch kind {
	case GaitCrouch, GaitDodge, GaitBlock, GaitStrafeL, GaitStrafeR, GaitDeath, GaitInteract, GaitClimb:
		return true
	}
	return false
}

// isCombatPose reports whether kind uses custom foot/body kinematics in poseCombat rather than the default planted action.pose.
func isCombatPose(kind string) bool {
	switch kind {
	case GaitDodge, GaitStrafeL, GaitStrafeR, GaitDeath, GaitClimb:
		return true
	}
	return false
}

// crouchDuration is crouch's default loop length in seconds.
const crouchDuration = 3.2

// newCombatAction configures one of the extended game-character action clips on a.
func newCombatAction(a *action, p *animcore.GaitParams, o animcore.GaitOptions, S, froude float64, arms []animcore.GaitArm, legs [2]animcore.GaitLeg) (*action, *animcore.GaitParams, error) {
	switch o.Kind {
	case GaitCrouch:
		// Seamless looping low stealth crouch idle with bent knees, lowered hips, forward-pitched torso, and alert breathing with subtle left/right scans.
		a.loop = true
		a.side = -1
		a.keys = []actionKey{
			{t: 0, flex: 24, abd: 10, elbow: 64, oflex: 18, oabd: 10, oelbow: 58, lean: 25, drop: 0.28, shift: 0.03, headPitch: 19, hand: 0.25, ohand: 0.25},
			{t: 0.22, flex: 26, abd: 12, elbow: 67, oflex: 20, oabd: 12, oelbow: 61, yaw: 4, roll: 1.5, lean: 24, drop: 0.268, shift: 0.032, sway: 0.022, headYaw: 14, headPitch: 20, hand: 0.28, ohand: 0.26, lookYaw: 5, blink: 0.9},
			{t: 0.34, flex: 25, abd: 11, elbow: 65, oflex: 19, oabd: 11, oelbow: 59, yaw: 5, roll: 2, lean: 25.5, drop: 0.285, shift: 0.03, sway: 0.024, headYaw: 18, headPitch: 20, hand: 0.26, ohand: 0.25, lookYaw: 3},
			{t: 0.50, flex: 24, abd: 10, elbow: 64, oflex: 18, oabd: 10, oelbow: 58, lean: 26, drop: 0.292, shift: 0.028, headPitch: 19, hand: 0.24, ohand: 0.24, flow: true},
			{t: 0.72, flex: 26, abd: 12, elbow: 67, oflex: 20, oabd: 12, oelbow: 61, yaw: -4, roll: -1.5, lean: 24, drop: 0.268, shift: 0.032, sway: -0.022, headYaw: -14, headPitch: 20, hand: 0.28, ohand: 0.26, lookYaw: -5, blink: 0.9},
			{t: 0.84, flex: 25, abd: 11, elbow: 65, oflex: 19, oabd: 11, oelbow: 59, yaw: -5, roll: -2, lean: 25.5, drop: 0.285, shift: 0.03, sway: -0.024, headYaw: -18, headPitch: 20, hand: 0.26, ohand: 0.25, lookYaw: -3},
			{t: 1, flex: 24, abd: 10, elbow: 64, oflex: 18, oabd: 10, oelbow: 58, lean: 25, drop: 0.28, shift: 0.03, headPitch: 19, hand: 0.25, ohand: 0.25},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = crouchDuration
		}

	case GaitDodge:
		// Quick evasive dash/dodge-roll: anticipation dip, rapid low tucked burst with invulnerability window, and grounded recovery stance.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		a.distance = o.Distance
		if a.distance <= 0 {
			a.distance = 0.9 * S
		}
		if o.InPlace {
			a.distance = 0
		}
		a.inPlace = o.InPlace
		s := a.side
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.16, flex: 45, abd: 14, sweep: -20, elbow: 85, oflex: 42, oabd: 14, oelbow: 82, yaw: -16 * s, hipsYaw: -10 * s, roll: -8 * s, lean: 26, drop: 0.22, shift: -0.04, sway: -0.04 * s, headYaw: 12 * s, headPitch: 12, hand: 0.45, ohand: 0.45, jaw: 3},
			{t: 0.34, flex: 70, abd: 16, sweep: -38, elbow: 108, oflex: 64, oabd: 16, oelbow: 102, yaw: 24 * s, hipsYaw: 18 * s, hipsPitch: 24, roll: 16 * s, lean: 46, drop: 0.32, shift: 0.06, sway: 0.14 * s, headYaw: -16 * s, headPitch: 22, hand: 0.5, ohand: 0.5, jaw: 4, blink: 0.4, easeIn: true},
			{t: 0.48, flex: 62, abd: 18, sweep: -28, elbow: 96, oflex: 56, oabd: 18, oelbow: 90, yaw: 18 * s, hipsYaw: 12 * s, hipsPitch: 16, roll: 10 * s, lean: 36, drop: 0.28, shift: 0.04, sway: 0.10 * s, headYaw: -10 * s, headPitch: 18, hand: 0.45, ohand: 0.45, jaw: 3, flow: true},
			{t: 0.62, flex: 38, abd: 14, sweep: -12, elbow: 70, oflex: 34, oabd: 14, oelbow: 64, yaw: 8 * s, hipsYaw: 4 * s, hipsPitch: 4, roll: 4 * s, lean: 20, drop: 0.20, shift: 0.02, sway: 0.04 * s, headYaw: -4 * s, headPitch: 10, hand: 0.35, ohand: 0.35},
			{t: 0.80, flex: 16, abd: 6, elbow: 30, oflex: 14, oabd: 6, oelbow: 26, yaw: 2 * s, lean: 8, drop: 0.07, sway: 0.01 * s, headPitch: 4, hand: 0.15, ohand: 0.15, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
		a.eventSpecs = []actionEvent{
			{key: 1, name: "iframe_start", payload: a.sideName},
			{key: 4, name: "iframe_end", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 0.75 * froude
		}

	case GaitBlock:
		// Raised defensive guard/parry stance: guard arm snaps across chest, off arm braces, front foot steps forward to anchor, then lowers cleanly to standing.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		if err := requireActionArm(o.Kind, a.side, a.sideName, arms); err != nil {
			return nil, nil, err
		}
		s := a.side
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.08, flex: 18, abd: 8, elbow: 36, oflex: 10, oabd: 6, oelbow: 24, yaw: -4 * s, lean: 3, drop: 0.03, hand: 0.3, ohand: 0.2, flow: true},
			{t: 0.20, flex: 74, abd: 14, sweep: -42, elbow: 98, wrist: -12, oflex: 36, oabd: 16, oelbow: 68, owrist: 6, yaw: -22 * s, hipsYaw: -12 * s, roll: -2 * s, lean: 10, drop: 0.11, shift: -0.03, sway: -0.025 * s, headYaw: 16 * s, headPitch: 4, hand: 0.5, ohand: 0.45, jaw: 3, lookYaw: 4 * s, easeIn: true},
			{t: 0.46, flex: 76, abd: 15, sweep: -44, elbow: 102, wrist: -14, oflex: 38, oabd: 17, oelbow: 72, owrist: 8, yaw: -24 * s, hipsYaw: -13 * s, roll: -2.5 * s, lean: 11, drop: 0.12, shift: -0.035, sway: -0.028 * s, headYaw: 18 * s, headPitch: 5, hand: 0.5, ohand: 0.45, jaw: 3, lookYaw: 4 * s},
			{t: 0.72, flex: 72, abd: 14, sweep: -40, elbow: 96, wrist: -10, oflex: 34, oabd: 15, oelbow: 66, owrist: 6, yaw: -20 * s, hipsYaw: -11 * s, roll: -2 * s, lean: 9, drop: 0.10, shift: -0.03, sway: -0.022 * s, headYaw: 15 * s, headPitch: 4, hand: 0.45, ohand: 0.4, jaw: 2, lookYaw: 3 * s},
			{t: 0.86, flex: 26, abd: 6, sweep: -12, elbow: 38, oflex: 12, oabd: 6, oelbow: 26, yaw: -6 * s, hipsYaw: -4 * s, lean: 3, drop: 0.03, shift: -0.01, headYaw: 5 * s, hand: 0.2, ohand: 0.15, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
		a.steps = []actionStep{
			{side: -s, lift: 0.06, plant: 0.20, to: 0.18},
			{side: -s, lift: 0.74, plant: 0.90},
		}
		a.eventSpecs = []actionEvent{
			{key: 2, name: "block_start", payload: a.sideName},
			{key: 4, name: "block_end", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.1 * froude
		}

	case GaitStrafeL, GaitStrafeR:
		// Cyclic lateral combat sidestepping with planted feet and upright forward-facing torso.
		a.loop = true
		a.inPlace = o.InPlace
		a.side = 1
		if o.Kind == GaitStrafeR {
			a.side = -1
		}
		// Keep lateral stride modest relative to stance width so the feet never cross over each other.
		stance := math.Abs(float64(legs[0].Ankle.X - legs[1].Ankle.X))
		step := 0.30 * S * a.intensity
		if stance > 1e-4 {
			step = min(step, 1.6*stance*a.intensity)
		}
		a.distance = step
		a.eventSpecs = []actionEvent{
			{key: -1, frac: 0.0, name: "footstep_l"},
			{key: -1, frac: 0.5, name: "footstep_r"},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 0.85 * froude
		}

	case GaitDeath:
		// Dramatic non-looping collapse-to-ground knockback and fall settling cleanly on the floor.
		a.both = true
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.14, flex: 28, abd: 22, elbow: 42, wrist: 16, yaw: 12, hipsYaw: 5, roll: 3, lean: -22, drop: 0.08, shift: -0.08, headPitch: 16, hand: -0.35, jaw: 6, blink: 1, easeIn: true},
			{t: 0.34, flex: 42, abd: 32, elbow: 54, wrist: 20, yaw: 14, hipsYaw: 6, hipsPitch: -26, roll: 5, lean: -34, drop: 0.36, shift: -0.18, headPitch: 18, hand: -0.4, jaw: 7, blink: 1, flow: true},
			{t: 0.54, flex: 22, abd: 40, elbow: 38, wrist: 12, yaw: 10, hipsYaw: 5, hipsPitch: -62, roll: 4, lean: -66, drop: 0.64, shift: -0.30, headPitch: 10, hand: -0.3, jaw: 5, blink: 1, flow: true},
			{t: 0.68, flex: -8, abd: 48, elbow: 22, wrist: 6, yaw: 6, hipsYaw: 4, hipsPitch: -82, roll: 2, lean: -84, drop: 0.80, shift: -0.36, headPitch: -6, hand: -0.2, jaw: 4, blink: 1, easeIn: true},
			{t: 0.77, flex: -4, abd: 52, elbow: 26, wrist: 8, yaw: 5, hipsYaw: 3, hipsPitch: -78, roll: 2, lean: -80, drop: 0.77, shift: -0.37, headPitch: -2, hand: -0.15, jaw: 3, blink: 1, flow: true},
			{t: 0.88, flex: -10, abd: 46, elbow: 20, wrist: 4, yaw: 5, hipsYaw: 3, hipsPitch: -82, roll: 2, lean: -84, drop: 0.80, shift: -0.38, headPitch: -8, hand: -0.1, jaw: 2, blink: 1},
			{t: 1, flex: -10, abd: 46, elbow: 20, wrist: 4, yaw: 5, hipsYaw: 3, hipsPitch: -82, roll: 2, lean: -84, drop: 0.80, shift: -0.38, headPitch: -8, hand: -0.1, jaw: 2, blink: 1},
		}
		a.eventSpecs = []actionEvent{
			{key: 4, name: "fall_impact"},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.6 * froude
		}

	case GaitInteract:
		// Reach-forward / lever-pull / chest-open interaction gesture with peak-reach event.
		if err := setActionSide(a, o.Kind, o.Side, "right"); err != nil {
			return nil, nil, err
		}
		if err := requireActionArm(o.Kind, a.side, a.sideName, arms); err != nil {
			return nil, nil, err
		}
		s := a.side
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.14, flex: 24, abd: 6, elbow: 38, oflex: -6, oabd: 6, oelbow: 18, yaw: -4 * s, lean: 6, drop: 0.03, shift: 0.02, hand: -0.25, flow: true},
			{t: 0.42, flex: 82, abd: 8, sweep: -10, elbow: 16, wrist: -12, oflex: -16, oabd: 12, oelbow: 28, yaw: -14 * s, hipsYaw: -6 * s, lean: 18, drop: 0.09, shift: 0.07, sway: -0.02 * s, headYaw: 8 * s, headPitch: 4, hand: 0.45, ohand: -0.1, lookPitch: -4},
			{t: 0.58, flex: 56, abd: 10, sweep: -4, elbow: 58, wrist: 10, oflex: -12, oabd: 10, oelbow: 24, yaw: -4 * s, hipsYaw: -2 * s, lean: 12, drop: 0.07, shift: 0.04, sway: -0.01 * s, headYaw: 4 * s, headPitch: 2, hand: 0.5, ohand: -0.05},
			{t: 0.74, flex: 32, abd: 6, elbow: 42, wrist: 4, oflex: -6, oabd: 6, oelbow: 16, yaw: -2 * s, lean: 6, drop: 0.03, shift: 0.02, hand: -0.15, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
		a.eventSpecs = []actionEvent{
			{key: 2, name: "interact", payload: a.sideName},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.2 * froude
		}

	case GaitClimb:
		// Cyclic vertical ladder/wall climbing alternating left/right hands and contralateral knees.
		a.loop = true
		a.eventSpecs = []actionEvent{
			{key: -1, frac: 0.0, name: "hand_l"},
			{key: -1, frac: 0.5, name: "hand_r"},
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = 1.2 * froude
		}
	}
	return a, p, nil
}

func setActionSide(a *action, kind, side, def string) error {
	a.sideName = side
	if a.sideName == "" {
		a.sideName = def
	}
	switch a.sideName {
	case "left":
		a.side = 1
	case "right":
		a.side = -1
	default:
		return fmt.Errorf("clip %s: unknown side %q (want left or right)", kind, side)
	}
	return nil
}

func requireActionArm(kind string, side float64, sideName string, arms []animcore.GaitArm) error {
	for _, arm := range arms {
		if arm.Side == side {
			return nil
		}
	}
	role := "RightUpperArm"
	if side > 0 {
		role = "LeftUpperArm"
	}
	return fmt.Errorf("clip %s: the rig maps no bone to %s, the arm a %s %s uses; name it in a boneMap file passed with -map", kind, role, sideName, kind)
}

// poseCombat poses the extended actions that need custom foot/hip trajectories (dodge, strafe_l, strafe_r, death, climb).
func (a *action) poseCombat(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	switch a.kind {
	case GaitDodge:
		return a.poseDodge(g, t, drop)
	case GaitStrafeL, GaitStrafeR:
		return a.poseStrafe(g, t, drop)
	case GaitDeath:
		return a.poseDeath(g, t, drop)
	case GaitClimb:
		return a.poseClimb(g, t, drop)
	}
	return animcore.BodyPose{}, [2]animcore.FootPose{}
}

// poseDodge poses the evasive burst: upper body from action keys, hips translating smoothly across [iframe_start, iframe_end], and feet lifting briefly during the dash before planting at the landed distance.
func (a *action) poseDodge(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	tStart, tEnd := a.keys[1].t, a.keys[4].t
	u := 0.0
	if t >= tEnd {
		u = 1
	} else if t > tStart && tEnd > tStart {
		u = animcore.Ease((t - tStart) / (tEnd - tStart))
	}
	travelZ := a.distance * u
	b.HipsPos = hips0.Add(math3d.Vec3{X: float32(k.sway), Y: float32(-drop - k.drop), Z: float32(k.shift + travelZ)})
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(k.hipsPitch)).Mul(animcore.RotZ(k.roll))
	liftH := 0.12 * a.S * a.intensity
	for i, l := range g.legs {
		switch {
		case t <= tStart:
			feet[i] = animcore.FootPose{Ankle: l.Ankle, Down: true, Contact: l.Ankle}
		case t >= tEnd:
			at := l.Ankle.Add(math3d.Vec3{Z: float32(a.distance)})
			feet[i] = animcore.FootPose{Ankle: at, Down: true, Contact: at}
		default:
			x := (t - tStart) / (tEnd - tStart)
			off := math3d.Vec3{Y: float32(liftH * math.Sin(math.Pi*x)), Z: float32(a.distance * animcore.Ease(x))}
			feet[i] = animcore.FootPose{Ankle: l.Ankle.Add(off)}
		}
	}
	return b, feet
}

// poseStrafe poses cyclic lateral combat sidestepping along +X (strafe_l) or -X (strafe_r) with planted stance feet and an upright forward-facing combat stance.
func (a *action) poseStrafe(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	T := a.duration
	phi := animcore.Frac(t / T)
	dir := a.side // +1 left (+X), -1 right (-X)
	stride := a.distance
	duty := 0.58
	stepH := 0.075 * a.S * a.intensity
	deg := math.Pi / 180
	hips0 := g.rp.RestG[g.hips].Pos
	v := dir * stride / T

	var feet [2]animcore.FootPose
	for i, l := range g.legs {
		u := t/T + l.PhaseOffset
		k := math.Floor(u)
		ph := u - k
		plantX := dir * ((k-l.PhaseOffset)*stride + duty*stride/2)
		x, y := plantX, 0.0
		if ph >= duty {
			s := (ph - duty) / (1 - duty)
			x += dir * stride * animcore.SmoothCycle(s)
			y = stepH * (1 - math.Cos(2*math.Pi*s)) / 2
		} else {
			feet[i].Down = true
		}
		if a.inPlace {
			x -= v * t
		}
		feet[i].Ankle = l.Ankle.Add(math3d.Vec3{X: float32(x), Y: float32(y)})
		feet[i].Contact = feet[i].Ankle
	}

	travelX := v * t
	if a.inPlace {
		travelX = 0
	}
	bounce := 0.018 * a.S * a.intensity * math.Cos(4*math.Pi*(phi-duty/2))
	crouchDrop := 0.10 * a.S * a.intensity
	sway := 0.016 * a.S * a.intensity * math.Cos(2*math.Pi*(phi-duty/2))
	lean := 8 * deg * a.intensity
	yaw := -4 * deg * a.intensity * math.Cos(2*math.Pi*phi)
	roll := (2.5*dir + 2*math.Cos(2*math.Pi*(phi-duty/2))) * deg * a.intensity

	var b animcore.BodyPose
	b.HipsPos = hips0.Add(math3d.Vec3{X: float32(travelX + sway), Y: float32(bounce - crouchDrop - drop)})
	b.HipsRot = animcore.RotY(yaw).Mul(animcore.RotZ(roll))
	b.Spine = animcore.RotY(0.3 * yaw).Mul(animcore.RotX(0.6 * lean))
	b.Chest = animcore.RotY(-0.5 * yaw).Mul(animcore.RotX(0.85 * lean))
	b.UpperChest = animcore.RotY(-0.7 * yaw).Mul(animcore.RotX(lean))
	if g.upperChest < 0 {
		b.Chest = b.UpperChest
	}
	b.Neck = animcore.RotY(-0.3 * yaw).Mul(animcore.RotX(0.4 * lean))
	b.Head = math3d.QuatIdentity()

	armBob := 4 * deg * a.intensity * math.Cos(4*math.Pi*(phi-duty/2))
	b.ArmRot = func(arm animcore.GaitArm) math3d.Quat {
		flex := (38*deg + armBob) * a.intensity
		abd := 12 * deg * a.intensity
		sweep := -14 * deg * a.intensity
		return animcore.RotY(arm.Side * sweep).Mul(animcore.RotZ(arm.Side * abd)).Mul(animcore.RotX(-flex))
	}
	b.ElbowOf = func(arm animcore.GaitArm) float64 {
		return (restElbow + (78-restElbow)*a.intensity) * deg
	}
	b.Detail = func(d *animcore.DetailState) {
		d.Hand = [2]float64{animcore.RelaxedCurl + 0.4, animcore.RelaxedCurl + 0.4}
	}
	return b, feet
}

// poseDeath poses the backward knockback collapse settling cleanly on the floor without dipping below it.
func (a *action) poseDeath(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	floorY := float64(g.legs[0].SoleY+g.legs[1].SoleY) / 2
	// Keep hips pitch and torso lean bounded to supine (-86 deg) and hips above floor clearance even at high intensity.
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

	minHipsY := floorY + 0.12*a.S
	hipsY := max(minHipsY, float64(hips0.Y)-drop-k.drop)
	shiftZ := max(-0.42*a.S, k.shift)
	b.HipsPos = math3d.Vec3{X: hips0.X + float32(k.sway), Y: float32(hipsY), Z: hips0.Z + float32(shiftZ)}
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(hipsPitch)).Mul(animcore.RotZ(k.roll))

	tSlide, tImpact := a.keys[2].t, a.keys[4].t
	footExtend := 0.22 * a.S
	for i, l := range g.legs {
		switch {
		case t <= tSlide:
			feet[i] = animcore.FootPose{Ankle: l.Ankle, Down: true, Contact: l.Ankle}
		case t >= tImpact:
			at := l.Ankle.Add(math3d.Vec3{Z: float32(footExtend)})
			feet[i] = animcore.FootPose{Ankle: at, Down: true, Contact: at}
		default:
			x := animcore.Ease((t - tSlide) / (tImpact - tSlide))
			at := l.Ankle.Add(math3d.Vec3{Z: float32(footExtend * x)})
			feet[i] = animcore.FootPose{Ankle: at}
		}
	}
	return b, feet
}

// poseClimb poses cyclic vertical ladder/wall climbing with alternating left/right overhead reaches and contralateral high knees.
func (a *action) poseClimb(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	phi := animcore.Frac(t / a.duration)
	deg := math.Pi / 180
	hips0 := g.rp.RestG[g.hips].Pos
	c1 := math.Cos(2 * math.Pi * phi)
	c2 := math.Cos(4 * math.Pi * phi)

	var b animcore.BodyPose
	hipDrop := (0.12 - 0.035*c2) * a.S * a.intensity
	swayX := 0.03 * a.S * a.intensity * c1
	hipsYaw := 8 * deg * a.intensity * c1
	roll := 5 * deg * a.intensity * c1
	lean := 10 * deg * a.intensity
	chestYaw := -10 * deg * a.intensity * c1
	headPitch := 20 * deg * a.intensity

	b.HipsPos = hips0.Add(math3d.Vec3{X: float32(swayX), Y: float32(-drop - hipDrop)})
	b.HipsRot = animcore.RotY(hipsYaw).Mul(animcore.RotZ(roll))
	b.Spine = animcore.RotY(0.4 * (hipsYaw + chestYaw)).Mul(animcore.RotX(0.6 * lean))
	b.Chest = animcore.RotY(0.8 * chestYaw).Mul(animcore.RotX(0.85 * lean))
	b.UpperChest = animcore.RotY(chestYaw).Mul(animcore.RotX(lean))
	if g.upperChest < 0 {
		b.Chest = b.UpperChest
	}
	b.Neck = animcore.RotY(0.4 * chestYaw).Mul(animcore.RotX(0.6*lean - 0.4*headPitch))
	b.Head = animcore.RotX(0.4*lean - headPitch)

	armFlex := func(arm animcore.GaitArm) (flex, abd, elbow, grip float64) {
		ap := phi
		if arm.Side < 0 {
			ap = animcore.Frac(phi + 0.5)
		}
		ca := math.Cos(2 * math.Pi * ap)
		sa := math.Sin(2 * math.Pi * ap)
		flex = min(155*deg, (97+45*ca)*deg*min(1.15, a.intensity))
		abd = (14 + 8*max(0, -sa)) * deg
		elbow = (restElbow + (66-42*ca-restElbow)*min(1.15, a.intensity)) * deg
		if ap < 0.5 {
			grip = 0.5
		} else {
			grip = -0.25
		}
		return flex, abd, elbow, grip
	}
	b.ShoulderRot = func(arm animcore.GaitArm) math3d.Quat {
		flex, _, _, _ := armFlex(arm)
		rise := animcore.Smoothstep(math.Pi/4, 3*math.Pi/4, flex)
		return animcore.RotY(-arm.Side * 0.22 * rise).Mul(animcore.RotZ(arm.Side * 0.16 * rise)).Mul(animcore.RotX(-0.38 * rise))
	}
	b.ArmRot = func(arm animcore.GaitArm) math3d.Quat {
		flex, abd, _, _ := armFlex(arm)
		return animcore.RotZ(arm.Side * abd).Mul(animcore.RotX(-flex))
	}
	b.ElbowOf = func(arm animcore.GaitArm) float64 {
		_, _, elbow, _ := armFlex(arm)
		return elbow
	}
	b.Detail = func(d *animcore.DetailState) {
		for _, arm := range g.arms {
			_, _, _, grip := armFlex(arm)
			idx := 0
			if arm.Side < 0 {
				idx = 1
			}
			d.Hand[idx] = animcore.RelaxedCurl + grip
		}
		d.Pitch = 6 * deg
	}

	var feet [2]animcore.FootPose
	for i, l := range g.legs {
		// Contralateral to the arm on the same side: left hand high (phi=0) pairs with right knee high (i=1, lp=0).
		lp := animcore.Frac(phi + 0.5)
		if i == 1 {
			lp = phi
		}
		cl := math.Cos(2 * math.Pi * lp)
		liftY := (0.16 + 0.14*cl) * a.S * min(1.2, a.intensity)
		stepZ := (0.09 + 0.05*cl) * a.S * min(1.2, a.intensity)
		at := l.Ankle.Add(math3d.Vec3{Y: float32(liftY), Z: float32(stepZ)})
		feet[i] = animcore.FootPose{Ankle: at, Down: lp < 0.5, Contact: at}
	}
	return b, feet
}
