package animbvh

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Hit reaction clip kinds besides animcore.GaitHit: a stagger of a few stumbling steps, a knockdown to the ground, the getup from it and a dazed stun loop.
const (
	GaitStagger   = "stagger"
	GaitKnockdown = "knockdown"
	GaitGetup     = "getup"
	GaitStun      = "stun"
)

// HitDirs are the sides a blow comes from, front first, the default.
var HitDirs = []string{"front", "back", "left", "right"}

// Default lengths in seconds on 0.9 m legs, scaling with the square root of leg length, and the stun's loop length.
const (
	staggerDuration   = 1.3
	knockdownDuration = 1.7
	getupDuration     = 2.2
	stunDuration      = 3.0
)

// lieHeight and lieFaceHeight are how high the hips lie above the ground on the back and on the face, in leg lengths, the pelvis's front holding them higher; lieBack and lieFace how far ahead of where they stand at rest the hips and the feet lie on the back and on the face, in leg lengths.
const lieHeight, lieFaceHeight = 0.12, 0.16

var (
	lieBack = [2]float64{-0.38, 0.22}
	lieFace = [2]float64{0.42, -0.52}
)

// lyingBack and lyingFace are the poses a knockdown ends in and a getup starts from, on the back and on the face; their drop is the share of the way from standing to lying.
var (
	lyingBack = actionKey{flex: -10, abd: 46, elbow: 20, wrist: 4, yaw: 4, hipsYaw: 2, hipsPitch: -84, lean: -86, drop: 1, shift: lieBack[0], headPitch: -6, hand: -0.1, jaw: 2, blink: 0.6}
	lyingFace = actionKey{flex: -10, abd: 30, elbow: 10, wrist: 10, yaw: -4, hipsYaw: -2, hipsPitch: 78, lean: 84, drop: 1, shift: lieFace[0], headYaw: 25, headPitch: 20, hand: -0.1, jaw: 2, blink: 0.6}
)

// isHitReaction reports whether kind is a stagger, knockdown, getup or stun.
func isHitReaction(kind string) bool {
	switch kind {
	case GaitStagger, GaitKnockdown, GaitGetup, GaitStun:
		return true
	}
	return false
}

// isHitReactionPose reports whether kind carries the hips with its feet or lays the body on the ground, posed by poseHitReaction.
func isHitReactionPose(kind string) bool {
	return kind == GaitStagger || kind == GaitKnockdown || kind == GaitGetup
}

// setHitDir sets the side a's blow comes from and the way it pushes the body: a blow from the front pushes it back along -Z, one from the left (+X) pushes it to the right.
func setHitDir(a *action, kind, dir string) error {
	if dir == "" {
		dir = "front"
	}
	a.dirName = dir
	switch dir {
	case "front":
		a.ux, a.uz = 0, -1
	case "back":
		a.ux, a.uz = 0, 1
	case "left":
		a.ux, a.uz = -1, 0
	case "right":
		a.ux, a.uz = 1, 0
	default:
		return fmt.Errorf("clip %s: unknown direction %q (want front, back, left or right)", kind, dir)
	}
	return nil
}

// pushFoot is the foot that steps first to catch a push: the one on the side the body is pushed toward, or the right one for a push forward or back.
func (a *action) pushFoot() float64 {
	if a.ux != 0 {
		return a.ux
	}
	return -1
}

// dirKeys turns keys authored for a blow from the front to one pushing the body along (ux, uz): the recoil back becomes one forward or a bend to the side, the arms flung forward swing back or out, and a blow from the right mirrors one from the left.
func dirKeys(keys []actionKey, ux, uz float64) []actionKey {
	c, sx := -uz, -ux
	out := slices.Clone(keys)
	for i := range out {
		k := &out[i]
		lean, shift, head := k.lean, k.shift, k.headPitch
		k.lean, k.bend = lean*c, -lean*sx
		k.shift, k.sway = shift*c, k.sway+shift*sx
		k.headPitch, k.headRoll = head*c, head*sx
		k.hipsPitch, k.lookPitch = k.hipsPitch*c, k.lookPitch*c
		switch {
		case c < 0:
			k.flex = -0.5 * k.flex
		case c == 0:
			k.flex, k.abd = 0.3*k.flex, 1.4*k.abd
			k.yaw, k.hipsYaw, k.roll = k.yaw*sx, k.hipsYaw*sx, k.roll*sx
		}
	}
	return out
}

// hitFrom turns a hit to the side its blow comes from: a blow from the front keeps the hit as it is, any other recoils away from it and catches the push with a small step out and back.
func hitFrom(a *action, o animcore.GaitOptions) error {
	if err := setHitDir(a, o.Kind, o.Dir); err != nil {
		return err
	}
	if a.dirName == "front" {
		return nil
	}
	a.keys = dirKeys(a.keys, a.ux, a.uz)
	f, d := a.pushFoot(), 0.12
	a.steps = []actionStep{{side: f, lift: 0.08, plant: 0.26, to: d * a.uz, x: d * a.ux}, {side: f, lift: 0.56, plant: 0.78}}
	a.eventSpecs = footsteps(a.steps)
	return nil
}

// footsteps returns a footstep event naming the foot at each of steps' plants.
func footsteps(steps []actionStep) []actionEvent {
	var ev []actionEvent
	for _, st := range steps {
		ev = append(ev, actionEvent{key: -1, frac: st.plant, name: "footstep", payload: footName(st.side)})
	}
	return ev
}

func footName(side float64) string {
	if side > 0 {
		return "left"
	}
	return "right"
}

// newHitReaction configures a stagger, knockdown, getup or stun on a.
func newHitReaction(a *action, p *animcore.GaitParams, o animcore.GaitOptions, S, froude float64) (*action, *animcore.GaitParams, error) {
	a.both = true
	a.duration = o.Duration
	switch o.Kind {
	case GaitStagger:
		if err := setHitDir(a, o.Kind, o.Dir); err != nil {
			return nil, nil, err
		}
		// A heavy blow from the front: the head and chest snap back, the hips knocked back under them and the arms flung forward, and the body stumbles back a few steps with its arms out for balance, still leaning back, before it catches itself and settles to standing.
		a.keys = dirKeys([]actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.06, flex: 34, abd: 26, elbow: 46, wrist: 16, yaw: 12, hipsYaw: 5, roll: 3, lean: -26, drop: 0.05, shift: -0.08, headPitch: 18, hand: -0.35, jaw: 6, blink: 1, easeIn: true},
			{t: 0.16, flex: 40, abd: 34, elbow: 56, wrist: 22, yaw: 14, hipsYaw: 6, roll: 3, lean: -32, drop: 0.08, shift: -0.11, headPitch: 22, hand: -0.4, jaw: 6, blink: 1, flow: true},
			{t: 0.40, flex: 28, abd: 42, elbow: 40, wrist: 10, yaw: -8, hipsYaw: -3, roll: -2, lean: -18, drop: 0.09, shift: -0.06, headPitch: 10, hand: -0.3, jaw: 4, blink: 0.4},
			{t: 0.64, flex: 14, abd: 18, elbow: 26, wrist: 4, yaw: -3, hipsYaw: -1, lean: -8, drop: 0.06, shift: -0.03, headPitch: 3, hand: 0.05, jaw: 2, blink: 0.1, lookPitch: -3, flow: true},
			{t: 1, elbow: restElbow},
		}, a.ux, a.uz)
		a.distance = o.Distance
		if a.distance <= 0 {
			a.distance = 0.55 * S * a.intensity
		}
		if o.InPlace {
			a.distance = 0
		}
		a.inPlace = o.InPlace
		dx, dz := a.distance*a.ux/(S*a.intensity), a.distance*a.uz/(S*a.intensity)
		f := a.pushFoot()
		if a.ux == 0 {
			// Back or forward: the right foot, the left past it, then the right again to stand square.
			a.steps = []actionStep{{side: f, lift: 0.08, plant: 0.26, to: 0.5 * dz}, {side: -f, lift: 0.24, plant: 0.44, to: dz}, {side: f, lift: 0.46, plant: 0.64, to: dz}}
		} else {
			// Sideways: the foot on the pushed side steps out and the other closes up to it, so the feet never cross.
			a.steps = []actionStep{{side: f, lift: 0.08, plant: 0.30, x: dx}, {side: -f, lift: 0.30, plant: 0.54, x: dx}}
		}
		a.eventSpecs = footsteps(a.steps)
		if a.duration <= 0 {
			a.duration = staggerDuration * froude
		}

	case GaitKnockdown:
		if err := setHitDir(a, o.Kind, o.Dir); err != nil {
			return nil, nil, err
		}
		a.intensity = 1
		a.distance = o.Distance
		if a.distance <= 0 {
			a.distance = 0.45 * S
		}
		if o.InPlace {
			a.distance = 0
		}
		a.inPlace = o.InPlace
		lie, lying := lieBack, lyingBack
		if a.dirName == "back" {
			// A blow from behind: the body pitches forward, takes a step to catch itself, reaches out with both arms and lands on its face.
			lie, lying = lieFace, lyingFace
			a.keys = []actionKey{
				{t: 0, elbow: restElbow},
				{t: 0.08, flex: -30, abd: 20, elbow: 30, wrist: 10, hipsPitch: 6, lean: 22, drop: 0.04, shift: 0.08, headPitch: -10, hand: -0.3, jaw: 6, blink: 1, easeIn: true},
				{t: 0.22, flex: 40, abd: 24, elbow: 30, wrist: -6, hipsPitch: 14, lean: 32, drop: 0.12, shift: 0.14, headPitch: 6, hand: -0.4, jaw: 5, blink: 0.6, flow: true},
				{t: 0.40, flex: 90, abd: 30, elbow: 20, wrist: -20, hipsPitch: 45, lean: 55, drop: 0.55, shift: 0.30, headPitch: 14, hand: -0.45, jaw: 5, blink: 0.8, flow: true},
				{t: 0.56, flex: -5, abd: 35, elbow: 15, wrist: 10, yaw: -4, hipsYaw: -2, hipsPitch: 80, lean: 86, drop: 1, shift: 0.43, headYaw: 20, headPitch: 16, hand: -0.2, jaw: 4, blink: 1, easeIn: true},
				{t: 0.66, flex: -8, abd: 32, elbow: 12, wrist: 10, yaw: -4, hipsYaw: -2, hipsPitch: 76, lean: 82, drop: 0.97, shift: 0.42, headYaw: 24, headPitch: 22, hand: -0.15, jaw: 3, blink: 0.8, flow: true},
				{t: 0.80},
				{t: 1},
			}
		} else {
			// A blow from the front or side: the head and chest snap back and the body stumbles a step, tips past catching itself, sits back and lands on its back, the head knocking the ground, and lies there dazed.
			a.keys = []actionKey{
				{t: 0, elbow: restElbow},
				{t: 0.08, flex: 30, abd: 22, elbow: 40, wrist: 14, yaw: 10, hipsYaw: 4, roll: 2, lean: -24, drop: 0.04, shift: -0.08, headPitch: 16, hand: -0.35, jaw: 6, blink: 1, easeIn: true},
				{t: 0.22, flex: 38, abd: 30, elbow: 50, wrist: 18, yaw: 12, hipsYaw: 5, roll: 3, hipsPitch: -12, lean: -30, drop: 0.10, shift: -0.12, headPitch: 18, hand: -0.4, jaw: 6, blink: 1, flow: true},
				{t: 0.40, flex: 30, abd: 40, elbow: 40, wrist: 12, yaw: 8, hipsYaw: 4, roll: 2, hipsPitch: -50, lean: -55, drop: 0.55, shift: -0.28, headPitch: 10, hand: -0.3, jaw: 5, blink: 1, flow: true},
				{t: 0.56, flex: -6, abd: 48, elbow: 22, wrist: 6, yaw: 5, hipsYaw: 3, hipsPitch: -86, lean: -88, drop: 1, shift: -0.39, headPitch: -10, hand: -0.2, jaw: 4, blink: 1, easeIn: true},
				{t: 0.66, flex: -4, abd: 50, elbow: 24, wrist: 6, yaw: 4, hipsYaw: 2, hipsPitch: -81, lean: -83, drop: 0.96, shift: -0.38, headPitch: -2, hand: -0.15, jaw: 3, blink: 0.8, flow: true},
				{t: 0.80},
				{t: 1},
			}
			if a.ux != 0 {
				// From the side the body is knocked over sideways first, twisting onto its back as it lands.
				for i, w := range []float64{0, 0.8, 1, 0.6} {
					k := &a.keys[i]
					k.bend += 22 * w * -a.ux
					k.headRoll += 12 * w * -a.ux
					k.sway += 0.08 * w * a.ux
					k.roll += 4 * w * a.ux
				}
			}
		}
		a.keys[len(a.keys)-2], a.keys[len(a.keys)-1] = lying, lying
		a.keys[len(a.keys)-2].t, a.keys[len(a.keys)-1].t = 0.80, 1
		dx, dz := a.distance*a.ux/S, a.distance*a.uz/S
		f := a.pushFoot()
		a.steps = []actionStep{
			{side: f, lift: 0.10, plant: 0.28, to: 0.4 * dz, x: 0.4 * dx},
			{side: -f, lift: 0.34, plant: 0.58, to: dz + lie[1], x: dx},
			{side: f, lift: 0.36, plant: 0.58, to: dz + lie[1], x: dx},
		}
		a.eventSpecs = []actionEvent{footsteps(a.steps[:1])[0], {key: 4, name: "fall_impact"}}
		if a.duration <= 0 {
			a.duration = knockdownDuration * froude
		}

	case GaitGetup:
		if err := setHitDir(a, o.Kind, o.Dir); err != nil {
			return nil, nil, err
		}
		a.intensity = 1
		if a.dirName == "back" {
			// From lying on the face: the arms push the chest up, the hips rise and draw back onto the knees, the feet come in under them and the body rises from a crouch to standing.
			a.from = [2][2]float64{{0, lieFace[1]}, {0, lieFace[1]}}
			a.keys = []actionKey{
				lyingFace,
				{t: 0.08, flex: -5, abd: 30, elbow: 12, wrist: 6, yaw: -2, hipsYaw: -1, hipsPitch: 70, lean: 70, drop: 0.95, shift: 0.41, headYaw: 10, headPitch: 22, hand: -0.2, jaw: 2, blink: 0.5, flow: true},
				{t: 0.16, flex: 85, abd: 25, elbow: 15, wrist: -20, hipsPitch: 50, lean: 58, drop: 0.8, shift: 0.36, headPitch: 15, hand: -0.4, jaw: 3, blink: 0.4, flow: true},
				{t: 0.32, flex: 75, abd: 20, elbow: 10, wrist: -24, hipsPitch: 35, lean: 50, drop: 0.5, shift: 0.22, headPitch: 10, hand: -0.4, jaw: 2, blink: 0.2},
				{t: 0.52, flex: 35, abd: 14, elbow: 25, wrist: -8, hipsPitch: 25, lean: 45, drop: 0.47, shift: 0.06, headPitch: 5, hand: -0.1, jaw: 2, flow: true},
				{t: 0.72, flex: 14, abd: 8, elbow: 18, hipsPitch: 10, lean: 25, drop: 0.3, shift: 0.02, headPitch: 2, hand: 0.1},
				{t: 0.88, flex: 4, abd: 3, elbow: 12, hipsPitch: 2, lean: 8, drop: 0.08, flow: true},
				{t: 1, elbow: restElbow},
			}
			a.steps = []actionStep{{side: -1, lift: 0.30, plant: 0.48}, {side: 1, lift: 0.40, plant: 0.58}}
		} else {
			// From lying on the back: the body curls up and sits, a hand back on the ground, draws its feet in, leans forward over them and pushes up from a crouch to standing.
			a.from = [2][2]float64{{0, lieBack[1]}, {0, lieBack[1]}}
			a.keys = []actionKey{
				lyingBack,
				{t: 0.14, flex: 10, abd: 35, elbow: 40, wrist: 6, yaw: 2, hipsYaw: 1, hipsPitch: -70, lean: -50, drop: 1, shift: -0.38, headPitch: 10, hand: -0.1, jaw: 1, blink: 0.3, flow: true},
				{t: 0.28, flex: -35, abd: 20, elbow: 15, wrist: -30, hipsPitch: -35, lean: 20, drop: 1, shift: -0.36, hand: -0.3, jaw: 1},
				{t: 0.50, flex: 30, abd: 15, elbow: 30, wrist: -6, hipsPitch: -30, lean: 45, drop: 0.92, shift: -0.30, headPitch: -5, flow: true},
				{t: 0.66, flex: 20, abd: 12, elbow: 30, hipsPitch: 0, lean: 40, drop: 0.55, shift: -0.12, headPitch: 5, hand: 0.1},
				{t: 0.84, flex: 6, abd: 6, elbow: 15, hipsPitch: 4, lean: 12, drop: 0.15, shift: -0.02, flow: true},
				{t: 1, elbow: restElbow},
			}
			a.steps = []actionStep{{side: -1, lift: 0.30, plant: 0.46}, {side: 1, lift: 0.36, plant: 0.52}}
		}
		a.keys[0].t = 0
		a.eventSpecs = footsteps(a.steps)
		if a.duration <= 0 {
			a.duration = getupDuration * froude
		}

	case GaitStun:
		// Dazed on the spot: the knees soften and the weight wanders from one leg to the other, the head lolls round in a slow circle with the eyes half shut and the jaw slack, and the arms hang loose; the loop ends where it starts.
		a.loop = true
		a.keys = []actionKey{
			{t: 0, elbow: 14, lean: 6, drop: 0.03, headPitch: -8, headRoll: 6, hand: -0.05, jaw: 3, blink: 0.45},
			{t: 0.18, flex: 4, abd: 4, elbow: 16, yaw: 3, roll: 2.5, bend: -3, lean: 8, drop: 0.035, sway: 0.025, headYaw: 8, headPitch: -12, headRoll: -4, hand: -0.05, jaw: 4, blink: 0.55, lookYaw: -6, flow: true},
			{t: 0.36, flex: 2, abd: 5, elbow: 15, yaw: 2, roll: 3, bend: -2, lean: 4, drop: 0.045, sway: 0.03, headYaw: 2, headPitch: -4, headRoll: -10, hand: -0.05, jaw: 3, blink: 0.9, lookYaw: -2},
			{t: 0.55, flex: 3, abd: 4, elbow: 14, yaw: -1, roll: -1, lean: 7, drop: 0.03, sway: -0.01, headYaw: -10, headPitch: -10, headRoll: 2, hand: -0.05, jaw: 4, blink: 0.4, lookYaw: 5, flow: true},
			{t: 0.75, flex: 5, abd: 5, elbow: 17, yaw: -3, roll: -3, bend: 3, lean: 5, drop: 0.05, sway: -0.03, headYaw: -4, headPitch: -6, headRoll: 10, hand: -0.05, jaw: 3, blink: 0.7, lookYaw: 2},
			{t: 1, elbow: 14, lean: 6, drop: 0.03, headPitch: -8, headRoll: 6, hand: -0.05, jaw: 3, blink: 0.45},
		}
		if a.duration <= 0 {
			a.duration = stunDuration
		}
	}
	return a, p, nil
}

// poseHitReaction poses a stagger, knockdown or getup: the upper body from the keys, the feet from the steps, and the hips carried with the feet, or for a knockdown and getup lowered from standing to lying by the share the keys' drop gives, the lying pose not depending on how low the hips stand, so a getup starts exactly where a knockdown ends.
func (a *action) poseHitReaction(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet := a.poseKeyedBody(g, t)
	k := a.At(t)
	hips0 := g.rp.RestG[g.hips].Pos
	for i, l := range g.legs {
		feet[i] = a.stepFoot(l, t)
	}
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(k.hipsPitch)).Mul(animcore.RotZ(k.roll))
	if a.kind == GaitStagger {
		// The hips travel with the feet, halfway between them.
		var mid math3d.Vec3
		for i, l := range g.legs {
			mid = mid.Add(feet[i].Ankle.Sub(l.Ankle).Scale(0.5))
		}
		b.HipsPos = hips0.Add(math3d.Vec3{X: mid.X + float32(k.sway), Y: float32(-drop - k.drop), Z: mid.Z + float32(k.shift)})
		return b, feet
	}
	// Lying, the spine lines up with the hips: the bend is shared more evenly than standing's, as death's is.
	h := a.lagged(t)
	b.Spine = tilt(animcore.RotY(0.5*(k.hipsYaw+k.yaw)).Mul(animcore.RotX(0.85*k.lean)), 0.6*k.bend)
	b.Chest = tilt(animcore.RotY(0.8*k.yaw).Mul(animcore.RotX(0.95*k.lean)), 0.85*k.bend)
	b.UpperChest = tilt(animcore.RotY(k.yaw).Mul(animcore.RotX(k.lean)), k.bend)
	if g.upperChest < 0 {
		b.Chest = b.UpperChest
	}
	b.Neck = tilt(animcore.RotY(0.8*h.yaw+0.4*h.headYaw).Mul(animcore.RotX(0.95*h.lean-0.3*h.headPitch)), 0.8*h.bend+0.4*h.headRoll)
	b.Head = tilt(animcore.RotY(0.6*h.yaw+h.headYaw).Mul(animcore.RotX(0.95*h.lean-0.6*h.headPitch)), 0.6*h.bend+h.headRoll)
	floorY := float64(g.legs[0].SoleY+g.legs[1].SoleY) / 2
	share := min(1, max(0, k.drop/a.S))
	stand := float64(hips0.Y) - drop
	lie := lieHeight
	if a.dirName == "back" {
		lie = lieFaceHeight
	}
	y := stand + (floorY+lie*a.S-stand)*share
	var travel float64
	if a.kind == GaitKnockdown {
		t0, t1 := a.keys[1].t, a.steps[1].plant
		travel = a.distance * animcore.Ease(min(1, max(0, (t-t0)/(t1-t0))))
	}
	b.HipsPos = math3d.Vec3{X: hips0.X + float32(k.sway+travel*a.ux), Y: float32(y), Z: hips0.Z + float32(k.shift+travel*a.uz)}
	for i, l := range g.legs {
		a.proneLeg(g, &b, l, &feet[i], floorY, share, t)
	}
	return b, feet
}

// Face down the knees rest on the ground kneeHeight leg lengths up, the joint inside the skin, with the shins rising shinRise radians toward the feet and the feet pointed back along them, faceToes radians from standing flat.
const (
	kneeHeight = 0.06
	shinRise   = 20 * math.Pi / 180
	faceToes   = -150 * math.Pi / 180
)

// proneLeg points leg l's knee up off the ground as the hips sink by share toward lying, rather than along the hips' forward as standing, which tips toward the ground as the pelvis does. Face down it then lays the knee on the ground behind the hips, or kneels on it on all fours, the shin rising behind it with the foot off the ground: it moves the ankle there and points the knee at the ground, by the share proneShare gives, from where the steps put the foot.
func (a *action) proneLeg(g *gaitPose, b *animcore.BodyPose, l animcore.GaitLeg, f *animcore.FootPose, floorY, share, t float64) {
	fwd := b.HipsRot.RotateVec3(math3d.Vec3{Z: 1})
	if share > 0 {
		fwd = fwd.Add(math3d.Vec3{Y: float32(share)}).Norm()
		f.Knee = fwd
	}
	w := a.proneShare(l, t)
	if w == 0 {
		return
	}
	rg := g.rp.RestG
	thigh := float64(rg[l.Lower].Pos.Sub(rg[l.Upper].Pos).Len())
	shin := float64(rg[l.Foot].Pos.Sub(rg[l.Lower].Pos).Len())
	hip := b.HipsPos.Add(b.HipsRot.RotateVec3(rg[l.Upper].Pos.Sub(rg[g.hips].Pos)))
	ky := floorY + kneeHeight*g.S
	kz := float64(hip.Z)
	if dy := float64(hip.Y) - ky; dy < thigh {
		kz -= math.Sqrt(thigh*thigh - dy*dy)
	} else {
		ky = float64(hip.Y) - thigh
	}
	prone := math3d.Vec3{X: f.Ankle.X, Y: float32(ky + shin*math.Sin(shinRise)), Z: float32(kz - shin*math.Cos(shinRise))}
	f.Ankle = f.Ankle.Add(prone.Sub(f.Ankle).Scale(float32(w)))
	// The knee turns down only as the leg settles, so a foot drawn in under the hips kneels forward rather than through the ground.
	f.Knee = fwd.Scale(float32(1 - w*w)).Add(math3d.Vec3{Y: -float32(w * w)}).Norm()
	f.Pitch = faceToes * w
	f.Down = false
}

// tilt bends q over toward the rig's right by z radians, leaving it untouched when z is 0.
func tilt(q math3d.Quat, z float64) math3d.Quat {
	if z == 0 {
		return q
	}
	return q.Mul(animcore.RotZ(z))
}

// proneShare is how far leg l is laid face down at t, from 0 to 1: as a knockdown from behind slides the foot out to lie on its face, and back as the getup from the face draws it in, over that foot's slide.
func (a *action) proneShare(l animcore.GaitLeg, t float64) float64 {
	if a.dirName != "back" || (a.kind != GaitKnockdown && a.kind != GaitGetup) {
		return 0
	}
	var slide actionStep
	found := false
	for _, st := range a.steps {
		if st.side == l.Side && (a.kind == GaitKnockdown || !found) {
			slide, found = st, true
		}
	}
	x := animcore.Ease(min(1, max(0, (t-slide.lift)/(slide.plant-slide.lift))))
	if a.kind == GaitGetup {
		x = 1 - x
	}
	return x
}
