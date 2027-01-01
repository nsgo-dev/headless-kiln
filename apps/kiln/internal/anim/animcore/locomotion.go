package animcore

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Locomotion transitions Gait generates: a turn in place from standing back to standing, a start from standing into a walk or run, a stop from one back to standing, and a pivot, a plant-and-turn change of direction while moving.
const (
	GaitTurn  = "turn"
	GaitStart = "start"
	GaitStop  = "stop"
	GaitPivot = "pivot"
)

// isTransition reports whether kind is a locomotion transition.
func IsTransition(kind string) bool {
	return kind == GaitTurn || kind == GaitStart || kind == GaitStop || kind == GaitPivot
}

// TransitionName is the clip name a transition is written under by default: turn_l90 and turn_r180 for turns, start_walk and stop_run, and pivot_walk_l90 for pivots, l turning to the character's left.
func TransitionName(kind, gait string, angle float64) string {
	if gait == "" {
		gait = GaitWalk
	}
	turn := func() string {
		side := "l"
		if angle < 0 {
			side = "r"
		}
		return side + fmt.Sprint(R6(math.Abs(angle)))
	}
	switch kind {
	case GaitTurn:
		return kind + "_" + turn()
	case GaitPivot:
		return kind + "_" + gait + "_" + turn()
	}
	return kind + "_" + gait
}

// Turn timing in seconds on 0.9 m legs, scaling with the square root of leg length as the actions' do: the weight shift before the first step, each step, the pause with both feet down between steps, and the settle after the last.
const (
	TurnLeadIn = 0.2
	TurnStep   = 0.34
	TurnGap    = 0.1
	TurnSettle = 0.25
	// turnLook is how far ahead in seconds the chest and head look along the turn, leading the hips.
	TurnLook = 0.15
)

// transitionLead is how long in seconds on 0.9 m legs a start spends shifting its weight before its first step, and a stop settling after its last.
const TransitionLead = 0.35

// transSeg is a segment of a transition starting start seconds into the clip and lasting length, posed at its own time by pose in a frame that at places in the clip; past its length it holds its last pose.
type TransSeg struct {
	Start, Length float64 `json:"-" yaml:"-" xml:"-"`
	At            Heading
	Pose          func(t float64) (BodyPose, [2]FootPose)
}

// heading is a frame on the ground turned yaw radians toward the rig's left about the origin and moved by at.
type Heading struct {
	Yaw float64 `json:"-" yaml:"-" xml:"-"`
	At  math3d.Vec3
}

func (h Heading) point(p math3d.Vec3) math3d.Vec3 { return h.At.Add(RotY(h.Yaw).RotateVec3(p)) }

// body is b moved into the frame: the hips' position and the absolute turns of the hips to the head; the arms turn with their parents.
func (h Heading) Body(b BodyPose) BodyPose {
	if h.Yaw == 0 && h.At == (math3d.Vec3{}) {
		return b
	}
	r := RotY(h.Yaw)
	b.HipsPos = h.point(b.HipsPos)
	for _, q := range []*math3d.Quat{&b.HipsRot, &b.Spine, &b.Chest, &b.Neck, &b.Head} {
		*q = r.Mul(*q)
	}
	if b.UpperChest != (math3d.Quat{}) {
		b.UpperChest = r.Mul(b.UpperChest)
	}
	return b
}

// foot is f moved into the frame.
func (h Heading) Foot(f FootPose) FootPose {
	if h.Yaw == 0 && h.At == (math3d.Vec3{}) {
		return f
	}
	f.Ankle, f.Contact = h.point(f.Ankle), h.point(f.Contact)
	f.Yaw += h.Yaw
	return f
}

// then is the frame of something posed in frame o after being posed in h.
func (h Heading) Then(o Heading) Heading {
	return Heading{Yaw: h.Yaw + o.Yaw, At: h.point(o.At)}
}

// blendBody is a's pose eased w of the way to b's: the positions and elbows interpolated, the turns slerped and the detail layer mixed.
func BlendBody(a, b BodyPose, w float64) BodyPose {
	if w <= 0 {
		return a
	}
	if w >= 1 {
		return b
	}
	f := float32(w)
	upper := func(x BodyPose) math3d.Quat {
		if x.UpperChest == (math3d.Quat{}) {
			return x.Chest
		}
		return x.UpperChest
	}
	out := BodyPose{
		HipsPos:    a.HipsPos.Lerp(b.HipsPos, f),
		HipsRot:    a.HipsRot.Slerp(b.HipsRot, f),
		Spine:      a.Spine.Slerp(b.Spine, f),
		Chest:      a.Chest.Slerp(b.Chest, f),
		UpperChest: upper(a).Slerp(upper(b), f),
		Neck:       a.Neck.Slerp(b.Neck, f),
		Head:       a.Head.Slerp(b.Head, f),
		ArmRot:     func(arm GaitArm) math3d.Quat { return a.ArmRot(arm).Slerp(b.ArmRot(arm), f) },
		ElbowOf:    func(arm GaitArm) float64 { return a.ElbowOf(arm) + (b.ElbowOf(arm)-a.ElbowOf(arm))*w },
	}
	for i := range out.Blade {
		for k := range out.Blade[i] {
			out.Blade[i][k] = a.Blade[i][k] + (b.Blade[i][k]-a.Blade[i][k])*w
		}
	}
	if a.ShoulderRot != nil || b.ShoulderRot != nil {
		lift := func(x BodyPose, arm GaitArm) math3d.Quat {
			if x.ShoulderRot == nil {
				return math3d.QuatIdentity()
			}
			return x.ShoulderRot(arm)
		}
		out.ShoulderRot = func(arm GaitArm) math3d.Quat { return lift(a, arm).Slerp(lift(b, arm), f) }
	}
	out.Detail = func(d *DetailState) {
		da, db := *d, *d
		for _, x := range []struct {
			p   BodyPose
			dst *DetailState
		}{{a, &da}, {b, &db}} {
			if x.p.Detail != nil {
				x.p.Detail(x.dst)
			}
		}
		mix := func(u, v float64) float64 { return u + (v-u)*w }
		for i := range 2 {
			d.Hand[i], d.Wrist[i] = mix(da.Hand[i], db.Hand[i]), mix(da.Wrist[i], db.Wrist[i])
		}
		d.Yaw, d.Pitch, d.Jaw, d.Blink = mix(da.Yaw, db.Yaw), mix(da.Pitch, db.Pitch), mix(da.Jaw, db.Jaw), mix(da.Blink, db.Blink)
	}
	return out
}

// easeKeys eases through keys of time and value, holding the first and last values outside them.
func EaseKeys(keys [][2]float64, t float64) float64 {
	if t <= keys[0][0] {
		return keys[0][1]
	}
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		if t <= b[0] {
			if b[0] <= a[0] {
				return b[1]
			}
			return a[1] + (b[1]-a[1])*Ease((t-a[0])/(b[0]-a[0]))
		}
	}
	return keys[len(keys)-1][1]
}

// turnSteps is how many steps a turn of angle radians takes by default: two for each quarter turn or part of one, so no step turns a foot more than 90 degrees.
func TurnSteps(angle float64) int {
	return 2 * int(math.Ceil(math.Abs(angle)/(math.Pi/2)-1e-9))
}

// moved is f moved by d.
func Moved(f FootPose, d math3d.Vec3) FootPose {
	f.Ankle = f.Ankle.Add(d)
	if f.Down {
		f.Contact = f.Contact.Add(d)
	}
	return f
}
