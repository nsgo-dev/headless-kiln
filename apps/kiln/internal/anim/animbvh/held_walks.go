package animbvh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Walks with the hands on something: a carry holding a box before the body, a push leaning into an object ahead with the hands on its face, and a pull leaning away from it, stepping backward and drawing it along.
const (
	GaitCarry = "carry"
	GaitPush  = "push"
	GaitPull  = "pull"
)

// HeldKinds are the carry, push and pull clip kinds, in the order the command lists them.
var HeldKinds = []string{GaitCarry, GaitPush, GaitPull}

// isHeldWalk reports whether kind is a carry, push or pull, walked as Gait walks with the hands held by heldWalk.
func isHeldWalk(kind string) bool {
	return kind == GaitCarry || kind == GaitPush || kind == GaitPull
}

// heldParams returns the walk a carry, push or pull of load from 0 to 1 takes on legs S metres long: a carry walks with the arms still and leans back under the weight, a push and a pull step slowly, a foot down for most of each step, the push rolling off its toes and the pull stepping back on flat feet; a heavier load shortens and slows the steps and leans the body further.
func heldParams(kind string, S, load float64) *animcore.GaitParams {
	deg := math.Pi / 180
	froude := math.Sqrt(0.9 / S)
	p := animcore.GaitDefaults(animcore.GaitWalk, S)
	p.Arm, p.ElbowSwing = 0, 0
	switch kind {
	case GaitCarry:
		p.Stride *= 1 - 0.3*load
		p.Cadence *= 1 - 0.15*load
		// The shorter steps flatten the hips' arc and the swing on their own, but the heel would still peel up as far as in a full stride and lift the foot higher the heavier the load.
		p.Foot.Toe *= 1 - 0.3*load
		p.Foot.MaxLift *= 1 - 0.3*load
		p.Yaw *= 0.5
		p.Lean = -(2 + 6*load) * deg
	case GaitPush, GaitPull:
		// Bent into the load the whole way, the legs drive low, so they keep one hip height.
		p.Shape = nil
		p.Duty, p.Reach = 0.72, 0.97
		p.Stride = (0.65 - 0.1*b2f(kind == GaitPull)) * S * (1 - 0.35*load)
		p.Cadence = 80 * froude * (1 - 0.25*load)
		p.StepH, p.Bounce, p.Lateral = 0.05*S, 0.006*S, 0.015*S
		p.Yaw, p.Roll = 3*deg, 2*deg
		if kind == GaitPush {
			p.Lean = (16 + 14*load) * deg
			p.Foot.Heel, p.Foot.Toe = 6*deg, 25*deg
		} else {
			p.Lean = -(10 + 12*load) * deg
			p.Foot = nil
		}
	}
	return p
}

func b2f(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// heldWalk is what a carry's or push's or pull's hands hold. A carry's box rides with the chest joint chest, its centre box from that joint in rest space and its sides halfWidth either side of it along the chest's X; a push's or pull's face is the plane Z = planeZ at the start, travelling with the hips, which the hands hold at handX and handY. The hips pitch hipsPitch radians forward and stand shift metres ahead of where the walk carries them.
type heldWalk struct {
	kind             string
	load             float64
	hipsPitch, shift float64
	arms             [2]animcore.GaitArm
	chest            int
	box              math3d.Vec3
	halfWidth        float64
	planned          bool
	planeZ, handY    float64
	handX            [2]float64
}

// newHeldWalk sets up the hold of g's carry, push or pull from o, failing without two complete arms.
func newHeldWalk(g *gaitPose, o animcore.GaitOptions) (*heldWalk, error) {
	rp := g.rp
	h := &heldWalk{kind: o.Kind, load: min(1, max(0, o.Load)), chest: g.hips}
	var have [2]bool
	for _, a := range g.arms {
		if a.Lower >= 0 && a.Hand >= 0 {
			i := animcore.HandIndex(a)
			h.arms[i], have[i] = a, true
		}
	}
	for i, side := range []string{"Left", "Right"} {
		if !have[i] {
			return nil, fmt.Errorf("clip %s: the rig maps no bones to %sUpperArm, %sLowerArm and %sHand, which the clip holds by IK; name them in a boneMap file passed with -map", o.Kind, side, side, side)
		}
	}
	deg, S, f := math.Pi/180, g.S, h.load
	switch o.Kind {
	case GaitCarry:
		h.hipsPitch, h.shift = -2*f*deg, -0.03*S*f
	case GaitPush:
		h.hipsPitch, h.shift = (6+6*f)*deg, 0.06*S*(1+f)
	case GaitPull:
		h.hipsPitch, h.shift = -(6+6*f)*deg, -0.05*S*(1+f)
	}
	if g.upperChest >= 0 {
		h.chest = g.upperChest
	} else if j, ok := g.idx["Chest"]; ok {
		h.chest = j
	} else if j, ok := g.idx["Spine"]; ok {
		h.chest = j
	}
	// The box sits before the belly, a little more than half an arm below and ahead of the shoulders, and a heavier one is hugged lower and closer; its sides are a little inside the shoulders.
	var ua math3d.Vec3
	A := 0.0
	for _, a := range h.arms {
		ua = ua.Add(rp.RestG[a.Upper].Pos.Scale(0.5))
		A += a.Length / 2
		h.halfWidth += math.Abs(float64(rp.RestG[a.Upper].Pos.X-rp.RestG[g.hips].Pos.X)) * 0.85 / 2
	}
	centre := ua.Add(tvec(0, -(0.55+0.1*f)*A, (0.5-0.12*f)*A))
	centre.X = rp.RestG[g.hips].Pos.X
	h.box = centre.Sub(rp.RestG[h.chest].Pos)
	return h, nil
}

// adjust turns the walk's body b into the hold's posture: the hips pitched and shifted, the arms brought forward toward what they hold, and the fingers gripping a box or a handle or spread flat on a face.
func (h *heldWalk) adjust(b *animcore.BodyPose) {
	deg := math.Pi / 180
	b.HipsRot = animcore.RotX(h.hipsPitch).Mul(b.HipsRot)
	b.HipsPos.Z += float32(h.shift)
	flex, elbow, curl := 35*deg, 70*deg, 0.35
	switch h.kind {
	case GaitPush:
		flex, elbow, curl = 70*deg, 40*deg, -0.3
	case GaitPull:
		flex, elbow, curl = 75*deg, 15*deg, 0.5
	}
	b.ArmRot = func(animcore.GaitArm) math3d.Quat { return animcore.RotX(-flex) }
	b.ElbowOf = func(animcore.GaitArm) float64 { return elbow }
	b.Detail = func(d *animcore.DetailState) {
		d.Hand = [2]float64{animcore.RelaxedCurl + curl, animcore.RelaxedCurl + curl}
	}
}

// solve turns each arm in local, the rest of the pose at t already set, so its hand holds the box's side or the face, and returns the farther hand's distance from its hold. A push's or pull's face is placed on the first call, at t = 0, at chest height, the arms bent for a push and nearly straight for a pull.
func (h *heldWalk) solve(g *gaitPose, local []math3d.Transform, t float64) float64 {
	rp := g.rp
	gl := rp.Globals(local)
	S := g.S
	if h.kind != GaitCarry && !h.planned {
		h.planned = true
		var ua math3d.Vec3
		A := 0.0
		for i, a := range h.arms {
			p := gl[a.Upper].Pos
			ua = ua.Add(p.Scale(0.5))
			A += a.Length / 2
			h.handX[i] = float64(p.X) * 0.9
		}
		reach := 0.85
		if h.kind == GaitPull {
			reach = 0.9
		}
		drop := 0.3 * A
		h.handY = float64(ua.Y) - drop
		h.planeZ = float64(ua.Z) + math.Sqrt(math.Pow(reach*A, 2)-drop*drop)
	}
	travel := 0.0
	if !g.inPlace {
		travel = g.p.Stride / g.p.Duration * t
	}
	turn := gl[h.chest].Rot.Mul(rp.RestG[h.chest].Rot.Inverse()).Norm()
	worst := 0.0
	for i, a := range h.arms {
		e := gl[a.Lower].Pos
		var goal, pole math3d.Vec3
		var palm math3d.Quat
		rest := a.Hang.Mul(rp.RestG[a.Hand].Rot)
		switch h.kind {
		case GaitCarry:
			centre := gl[h.chest].Pos.Add(turn.RotateVec3(h.box))
			goal = centre.Add(turn.RotateVec3(tvec(a.Side*h.halfWidth, 0, 0)))
			pole = e.Add(tvec(a.Side*0.5*S, -0.6*S, -0.5*S))
			palm = turn.Mul(animcore.RotX(-math.Pi / 2)).Mul(rest)
		case GaitPush:
			goal = tvec(h.handX[i], h.handY, h.planeZ+travel)
			pole = e.Add(tvec(a.Side*0.5*S, -S, -0.3*S))
			palm = animcore.RotY(a.Side * math.Pi / 2).Mul(animcore.RotX(math.Pi)).Mul(rest)
		default:
			goal = tvec(h.handX[i], h.handY, h.planeZ+travel)
			pole = e.Add(tvec(a.Side*0.4*S, -S, 0))
			palm = animcore.RotZ(a.Side * math.Pi / 2).Mul(animcore.RotX(-math.Pi / 2)).Mul(rest)
		}
		worst = max(worst, reachHand(rp, local, a, goal, pole, &palm))
		gl = rp.Globals(local)
	}
	return worst
}
