package animbvh

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// transition poses a locomotion transition as segments played one after another, each in its own heading frame.
type transition struct {
	stand, gait *gaitPose
	// v is the gait's speed in metres a second.
	v    float64
	segs []animcore.TransSeg
	// low is how far the hips give at each frame, frameTime apart, for both feet to reach where they stand.
	low       []float64
	frameTime float64
}

// pose returns the body and feet of the transition at t.
func (tr *transition) Pose(t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	s := tr.segs[len(tr.segs)-1]
	for _, x := range tr.segs {
		if t < x.Start+x.Length {
			s = x
			break
		}
	}
	b, feet := s.Pose(min(max(0, t-s.Start), s.Length))
	b = s.At.Body(b)
	if len(tr.low) > 0 {
		x := min(max(0, t/tr.frameTime), float64(len(tr.low)-1))
		i := min(int(x), len(tr.low)-2)
		b.HipsPos.Y -= float32(tr.low[i] + (x-float64(i))*(tr.low[i+1]-tr.low[i]))
	}
	return b, [2]animcore.FootPose{s.At.Foot(feet[0]), s.At.Foot(feet[1])}
}

// give plans low for g: the hips sink before a step longer than the leg from their height and rise again after it, the first and last frames, which belong to other clips, kept.
func (tr *transition) give(g *gaitPose, times []float64) {
	n := len(times)
	need := make([]float64, n)
	worst := 0.0
	for f, t := range times {
		b, feet := tr.Pose(t)
		for i, hip := range g.upperJoints(b) {
			if !feet[i].Down {
				continue
			}
			d := feet[i].Ankle.Sub(hip)
			reach := 0.9995 * g.legs[i].Length
			flat := float64(d.X*d.X + d.Z*d.Z)
			if up := math.Sqrt(max(0, reach*reach-flat)); -float64(d.Y) > up {
				need[f] = max(need[f], -float64(d.Y)-up)
			}
		}
		worst = max(worst, need[f])
	}
	if worst == 0 || n < 3 {
		return
	}
	span := max(2, int(0.13/(times[1]-times[0])+0.5))
	around := func(v []float64, of func(sum []float64) float64) []float64 {
		out := make([]float64, n)
		for f := range out {
			r := min(span, f, n-1-f)
			out[f] = of(v[f-r : f+r+1])
		}
		return out
	}
	low := around(need, slices.Max[[]float64])
	low = around(low, func(v []float64) float64 {
		sum := 0.0
		for _, x := range v {
			sum += x
		}
		return sum / float64(len(v))
	})
	for f := range low {
		low[f] = max(low[f], need[f])
	}
	tr.low, tr.frameTime = low, times[1]-times[0]
}

// duration is the length of the segments together.
func (tr *transition) duration() float64 {
	s := tr.segs[len(tr.segs)-1]
	return s.Start + s.Length
}

// standPose is the standing pose every transition leaves from or comes to rest in: the first pose of the standing clip.
func (tr *transition) standPose() (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet, _ := tr.stand.Pose(0, tr.stand.drop)
	return b, feet
}

// gaitAt is the gait's pose at its own time tau: the body kept over the origin, the feet where the travelling gait sets them down.
func (tr *transition) gaitAt(tau float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b, feet, _ := tr.gait.Pose(tau, tr.gait.drop)
	b.HipsPos.Z -= float32(tr.v * tau)
	return b, feet
}

// flatFrom is the share of a stance after which the gait's planted foot stands flat, until it peels off its toe.
func (tr *transition) flatFrom() float64 {
	if r := tr.gait.p.Foot; r != nil {
		return r.HeelEnd * tr.gait.p.Duty
	}
	return 0
}

// turn is a turn in place of angle radians in n steps from standing back to standing, starting with the foot on the side it turns to: each step lifts a foot and sets it down turned about the point between the feet, the hips face midway between the feet, shifting over the planted one and dipping a little while the feet step, and the chest and head lead the turn. Its end is the standing pose turned by angle about that point, held for one frame so the clip comes to rest.
func (tr *transition) Turn(angle float64, n int, fps, froude float64) (seg animcore.TransSeg, end animcore.Heading) {
	snap := func(t float64) float64 { return math.Round(t*fps) / fps }
	standB, standF := tr.standPose()
	S := tr.stand.S
	legs := tr.stand.legs
	c := standF[0].Ankle.Add(standF[1].Ankle).Scale(0.5)
	c.Y = 0
	first := 1
	if angle > 0 {
		first = 0
	}
	type step struct {
		foot        int
		lift, plant float64
	}
	steps := make([]step, n)
	yawKeys := [2][][2]float64{{{0, 0}}, {{0, 0}}}
	sway := [][2]float64{{0, float64(standB.HipsPos.X)}}
	from := snap(animcore.TurnLeadIn * froude)
	for k := range steps {
		foot := first
		if k%2 == 1 {
			foot = 1 - first
		}
		lift := max(from, snap(animcore.TurnLeadIn*froude+float64(k)*(animcore.TurnStep+animcore.TurnGap)*froude))
		plant := max(lift+1/fps, snap(lift+animcore.TurnStep*froude))
		steps[k] = step{foot, lift, plant}
		from = plant + 1/fps
		// The lead foot turns furthest first; every foot ends turned the whole way.
		to := angle * min(1, float64(k+2)/float64(n))
		prev := yawKeys[foot][len(yawKeys[foot])-1][1]
		yawKeys[foot] = append(yawKeys[foot], [2]float64{lift, prev}, [2]float64{plant, to})
		// The hips move half way over the planted foot while the other is in the air.
		stance := standF[1-foot].Ankle
		x := float64(c.X) + 0.5*float64(stance.X-c.X)
		sway = append(sway, [2]float64{lift, x}, [2]float64{plant, x})
	}
	last := steps[n-1].plant
	stop := snap(last + animcore.TurnSettle*froude)
	sway = append(sway, [2]float64{stop, float64(standB.HipsPos.X)})
	dip := 0.015 * S
	drops := [][2]float64{{0, 0}, {steps[0].lift, dip}, {last, dip}, {stop, 0}}
	facing := func(t float64) float64 {
		return (animcore.EaseKeys(yawKeys[0], t) + animcore.EaseKeys(yawKeys[1], t)) / 2
	}
	pose := func(t float64) (animcore.BodyPose, [2]animcore.FootPose) {
		theta := facing(t)
		lead := facing(t+animcore.TurnLook*froude) - theta
		b := standB
		b.HipsPos.X = float32(animcore.EaseKeys(sway, t))
		b.HipsPos.Y -= float32(animcore.EaseKeys(drops, t))
		b.HipsPos = c.Add(animcore.RotY(theta).RotateVec3(b.HipsPos.Sub(c)))
		b.HipsRot = animcore.RotY(theta).Mul(b.HipsRot)
		b.Spine = animcore.RotY(theta + 0.3*lead).Mul(b.Spine)
		b.Chest = animcore.RotY(theta + 0.6*lead).Mul(b.Chest)
		if b.UpperChest == (math3d.Quat{}) {
			b.UpperChest = standB.Chest
		}
		b.UpperChest = animcore.RotY(theta + 0.8*lead).Mul(b.UpperChest)
		b.Neck = animcore.RotY(theta + 0.9*lead).Mul(b.Neck)
		b.Head = animcore.RotY(theta + lead).Mul(b.Head)
		var feet [2]animcore.FootPose
		for i, l := range legs {
			yaw := animcore.EaseKeys(yawKeys[i], t)
			f := animcore.FootPose{Ankle: c.Add(animcore.RotY(yaw).RotateVec3(l.Ankle.Sub(c))), Yaw: yaw, Down: true}
			for _, st := range steps {
				if st.foot == i && t > st.lift && t < st.plant {
					x := (t - st.lift) / (st.plant - st.lift)
					f.Ankle.Y += float32(stepLift * S * (1 - math.Cos(2*math.Pi*x)) / 2)
					f.Down = false
				}
			}
			if f.Down {
				f.Contact = f.Ankle
			}
			feet[i] = f
		}
		return b, feet
	}
	return animcore.TransSeg{Length: stop, Pose: pose}, animcore.Heading{Yaw: angle, At: c.Sub(animcore.RotY(angle).RotateVec3(c))}
}

// start is a start from standing into the gait: the weight shifts onto the right foot, the left steps forward into the gait's first stride and lands on the gait's first frame, the right foot peels off as the gait's does, and the hips accelerate from rest along join's planted easing to the gait's speed as the body eases into the gait. Its last pose is the gait's first, moved forward by how far the hips travelled, returned as the frame the gait carries on in.
func (tr *transition) start(fps, froude float64) (seg animcore.TransSeg, end animcore.Heading) {
	p := tr.gait.p
	T, L, d := p.Duration, p.Stride, p.Duty
	length := math.Round(((1-d)*T+animcore.TransitionLead*froude)*fps) / fps
	// The right foot is planted where it stands, half a cycle back from its next landing.
	dist := L/2 - tr.gait.lead()
	power := tr.v * length / dist
	// The gait steps closer to the body's middle than it stands, so the body moves over beside the foot that stays.
	aside := -tr.gait.track(tr.gait.legs[1])
	shift := math3d.Vec3{X: aside, Z: float32(dist)}
	standB, standF := tr.standPose()
	_, land := tr.gaitAt(0)
	lift, swing := (d-1)*T, (1-d)*T
	flat := (tr.flatFrom() - 0.5) * T
	pose := func(t float64) (animcore.BodyPose, [2]animcore.FootPose) {
		tau, u := t-length, t/length
		gb, _ := tr.gaitAt(tau)
		b := animcore.BlendBody(standB, gb, animcore.Ease(u))
		b.HipsPos.Z += float32(dist * animclipedit.PlantedEase(u, power, false))
		b.HipsPos.X += aside * float32(animcore.Ease(u))
		var feet [2]animcore.FootPose
		_, right := tr.gaitAt(max(tau, flat))
		feet[1] = animcore.Moved(right[1], shift)
		if p.Run && tau > (d-0.5)*T-0.5/fps {
			// The body, still gathering speed, is further ahead than the run has it, so the toe leaves a frame early instead of pulling the hips down.
			feet[1].Down = false
		}
		switch {
		case tau >= 0:
			feet[0] = animcore.Moved(land[0], shift)
		case tau <= lift:
			feet[0] = standF[0]
		default:
			feet[0] = tr.gait.swing(animcore.FootPose{Ankle: standF[0].Ankle}, animcore.Moved(land[0], shift), (tau-lift)/swing)
		}
		return b, feet
	}
	return animcore.TransSeg{Length: length, Pose: pose}, animcore.Heading{At: shift}
}

// stop is a stop from the gait's first frame to standing: the left foot, landing, stays planted, the right finishes its stance as the gait's does and swings forward to land flat beside it, and the hips brake along join's planted easing from the gait's speed to rest over both feet as the body eases into the standing pose. Its end is the standing pose moved forward to the left foot's landing.
func (tr *transition) stop(fps, froude float64) (seg animcore.TransSeg, end animcore.Heading) {
	p := tr.gait.p
	T, d := p.Duration, p.Duty
	land := 0.5 * T
	length := math.Round((land+animcore.TransitionLead*froude)*fps) / fps
	dist := tr.gait.lead()
	aside := tr.gait.track(tr.gait.legs[0])
	power := tr.v * length / dist
	standB, _ := tr.standPose()
	lift, swing := (d-0.5)*T, (1-d)*T
	flat := tr.flatFrom() * T
	_, off := tr.gaitAt(lift)
	rest := tr.stand.legs[1].Ankle.Add(math3d.Vec3{X: aside, Z: float32(dist)})
	target := animcore.FootPose{Ankle: rest, Down: true, Contact: rest}
	pose := func(t float64) (animcore.BodyPose, [2]animcore.FootPose) {
		u := min(1, t/length)
		gb, gf := tr.gaitAt(t)
		b := animcore.BlendBody(gb, standB, animcore.Ease(u))
		b.HipsPos.Z += float32(dist * animclipedit.PlantedEase(u, power, true))
		b.HipsPos.X += aside * float32(animcore.Ease(u))
		var feet [2]animcore.FootPose
		_, left := tr.gaitAt(min(t, flat))
		feet[0] = left[0]
		switch {
		case t < lift:
			feet[1] = gf[1]
		case t >= land:
			feet[1] = target
		default:
			feet[1] = tr.gait.swing(off[1], animcore.FootPose{Ankle: rest}, (t-lift)/swing)
			if lift < 0 {
				// A swing already under way when the stop starts leaves the gait's course gradually, so the foot keeps its place and speed at first.
				r, f := animcore.Smoothstep(0, land, t), gf[1]
				feet[1] = animcore.FootPose{Ankle: f.Ankle.Lerp(feet[1].Ankle, float32(r)), Pitch: f.Pitch + (feet[1].Pitch-f.Pitch)*r}
			}
		}
		return b, feet
	}
	return animcore.TransSeg{Length: length, Pose: pose}, animcore.Heading{At: math3d.Vec3{X: aside, Z: float32(dist)}}
}

// transitionClip generates the turn, start, stop or pivot o asks for, built from the standing clip's first pose and the gait as Gait generates them with the same options, so a start ends on the gait's first frame and a stop leaves from it.
func transitionClip(doc *gltf.Document, o animcore.GaitOptions) (scenecore4.GLBNodeAnimation, animcore.GaitReport, error) {
	rep := animcore.GaitReport{Kind: o.Kind}
	var none scenecore4.GLBNodeAnimation
	if o.Ground != nil || o.Platform != nil || o.Stairs || o.InPlace {
		return none, rep, fmt.Errorf("clip %s: transitions travel on level ground", o.Kind)
	}
	if o.FPS <= 0 {
		return none, rep, fmt.Errorf("clip %s: fps must be positive", o.Kind)
	}
	stand, gaitKind := o.Stand, o.Gait
	if stand == "" {
		stand = animcore.GaitIdle
	}
	if gaitKind == "" {
		gaitKind = animcore.GaitWalk
	}
	if stand != animcore.GaitIdle && stand != animcore.GaitIdleAlt {
		return none, rep, fmt.Errorf("clip %s: the standing pose must be idle or idle_alt, got %q", o.Kind, stand)
	}
	if gaitKind != animcore.GaitWalk && gaitKind != animcore.GaitRun {
		return none, rep, fmt.Errorf("clip %s: the gait must be walk or run, got %q", o.Kind, gaitKind)
	}
	angle := o.Angle * math.Pi / 180
	n := o.Steps
	if o.Kind == animcore.GaitTurn || o.Kind == animcore.GaitPivot {
		if !(math.Abs(o.Angle) > 0 && math.Abs(o.Angle) <= 180) {
			return none, rep, fmt.Errorf("clip %s: the angle must be above 0 and at most 180 degrees either way, got %g", o.Kind, o.Angle)
		}
		if n == 0 {
			n = animcore.TurnSteps(angle)
		}
		if n < 2 {
			return none, rep, fmt.Errorf("clip %s: a turn takes at least 2 steps, one for each foot, got %d", o.Kind, n)
		}
	}
	so := o
	so.Kind, so.Cycles = stand, 1
	sg, _, srep, err := PrepareGait(doc, so)
	if err != nil {
		return none, rep, err
	}
	tr := &transition{stand: sg}
	rep.LegLength, rep.Bones, rep.Unmapped, rep.HipDrop = srep.LegLength, srep.Bones, srep.Unmapped, srep.HipDrop
	rep.Stand = stand
	if o.Kind != animcore.GaitTurn {
		gopt := o
		gopt.Kind, gopt.Cycles = gaitKind, 1
		gg, _, grep, err := PrepareGait(doc, gopt)
		if err != nil {
			return none, rep, err
		}
		tr.gait, tr.v = gg, gg.p.Stride/gg.p.Duration
		rep.Gait, rep.Stride, rep.Cadence, rep.Speed = gaitKind, grep.Stride, grep.Cadence, grep.Speed
		rep.FootRoll, rep.HeelStrike = grep.FootRoll, grep.HeelStrike
	}
	fps, froude := float64(o.FPS), math.Sqrt(sg.S/0.9)
	// A stop leaves the gait's first frame with the left foot landing and the right still down behind; a start or turn leaves standing on both.
	wasDown := [2]bool{true, true}
	var travel animcore.Heading
	switch o.Kind {
	case animcore.GaitTurn:
		seg, _ := tr.Turn(angle, n, fps, froude)
		seg.Length += 1 / fps
		tr.segs = []animcore.TransSeg{seg}
	case animcore.GaitStart:
		seg, end := tr.start(fps, froude)
		tr.segs, travel = []animcore.TransSeg{seg}, end
	case animcore.GaitStop:
		seg, end := tr.stop(fps, froude)
		seg.Length += 1 / fps
		tr.segs, travel = []animcore.TransSeg{seg}, end
		wasDown = [2]bool{false, true}
	case animcore.GaitPivot:
		// Brake onto both feet, step round and set off again in the new direction.
		stop, at := tr.stop(fps, froude)
		turn, turned := tr.Turn(angle, n, fps, froude)
		turn.Start, turn.At = stop.Length, at
		start, ahead := tr.start(fps, froude)
		start.Start, start.At = turn.Start+turn.Length, at.Then(turned)
		tr.segs, travel = []animcore.TransSeg{stop, turn, start}, start.At.Then(ahead)
		wasDown = [2]bool{false, true}
	}
	if o.Kind == animcore.GaitTurn || o.Kind == animcore.GaitPivot {
		rep.Angle, rep.Steps = animcore.R6(o.Angle), n
	}
	rep.Distance = animcore.R6(math.Hypot(float64(travel.At.X), float64(travel.At.Z)))
	g := *sg
	g.tr, g.Act = tr, nil
	times := animcore.FrameTimes(tr.duration(), o.FPS)
	rep.Duration, rep.Frames = animcore.R6(tr.duration()), len(times)
	tr.give(&g, times)
	return g.Sample(times, o, rep, true, wasDown)
}
