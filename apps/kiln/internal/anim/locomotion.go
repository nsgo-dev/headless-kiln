package anim

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Locomotion transitions Gait generates: a turn in place from standing back to standing, a start from standing into a walk or run, a stop from one back to standing, and a pivot, a plant-and-turn change of direction while moving.
const (
	GaitTurn  = "turn"
	GaitStart = "start"
	GaitStop  = "stop"
	GaitPivot = "pivot"
)

// isTransition reports whether kind is a locomotion transition.
func isTransition(kind string) bool {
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
		return side + fmt.Sprint(r6(math.Abs(angle)))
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
	turnLeadIn = 0.2
	turnStep   = 0.34
	turnGap    = 0.1
	turnSettle = 0.25
	// turnLook is how far ahead in seconds the chest and head look along the turn, leading the hips.
	turnLook = 0.15
)

// transitionLead is how long in seconds on 0.9 m legs a start spends shifting its weight before its first step, and a stop settling after its last.
const transitionLead = 0.35

// transition poses a locomotion transition as segments played one after another, each in its own heading frame.
type transition struct {
	stand, gait *gaitPose
	// v is the gait's speed in metres a second.
	v    float64
	segs []transSeg
}

// transSeg is a segment of a transition starting start seconds into the clip and lasting length, posed at its own time by pose in a frame that at places in the clip; past its length it holds its last pose.
type transSeg struct {
	start, length float64
	at            heading
	pose          func(t float64) (bodyPose, [2]footPose)
}

// heading is a frame on the ground turned yaw radians toward the rig's left about the origin and moved by at.
type heading struct {
	yaw float64
	at  math3d.Vec3
}

func (h heading) point(p math3d.Vec3) math3d.Vec3 { return h.at.Add(rotY(h.yaw).RotateVec3(p)) }

// body is b moved into the frame: the hips' position and the absolute turns of the hips to the head; the arms turn with their parents.
func (h heading) body(b bodyPose) bodyPose {
	if h.yaw == 0 && h.at == (math3d.Vec3{}) {
		return b
	}
	r := rotY(h.yaw)
	b.hipsPos = h.point(b.hipsPos)
	for _, q := range []*math3d.Quat{&b.hipsRot, &b.spine, &b.chest, &b.neck, &b.head} {
		*q = r.Mul(*q)
	}
	if b.upperChest != (math3d.Quat{}) {
		b.upperChest = r.Mul(b.upperChest)
	}
	return b
}

// foot is f moved into the frame.
func (h heading) foot(f footPose) footPose {
	if h.yaw == 0 && h.at == (math3d.Vec3{}) {
		return f
	}
	f.ankle, f.contact = h.point(f.ankle), h.point(f.contact)
	f.yaw += h.yaw
	return f
}

// then is the frame of something posed in frame o after being posed in h.
func (h heading) then(o heading) heading {
	return heading{yaw: h.yaw + o.yaw, at: h.point(o.at)}
}

// pose returns the body and feet of the transition at t.
func (tr *transition) pose(t float64) (bodyPose, [2]footPose) {
	s := tr.segs[len(tr.segs)-1]
	for _, x := range tr.segs {
		if t < x.start+x.length {
			s = x
			break
		}
	}
	b, feet := s.pose(min(max(0, t-s.start), s.length))
	return s.at.body(b), [2]footPose{s.at.foot(feet[0]), s.at.foot(feet[1])}
}

// duration is the length of the segments together.
func (tr *transition) duration() float64 {
	s := tr.segs[len(tr.segs)-1]
	return s.start + s.length
}

// standPose is the standing pose every transition leaves from or comes to rest in: the first pose of the standing clip.
func (tr *transition) standPose() (bodyPose, [2]footPose) {
	b, feet, _ := tr.stand.pose(0, tr.stand.drop)
	return b, feet
}

// gaitAt is the gait's pose at its own time tau: the body kept over the origin, the feet where the travelling gait sets them down.
func (tr *transition) gaitAt(tau float64) (bodyPose, [2]footPose) {
	b, feet, _ := tr.gait.pose(tau, tr.gait.drop)
	b.hipsPos.Z -= float32(tr.v * tau)
	return b, feet
}

// flatFrom is the share of a stance after which the gait's planted foot stands flat, until it peels off its toe.
func (tr *transition) flatFrom() float64 {
	if r := tr.gait.p.foot; r != nil {
		return r.heelEnd * tr.gait.p.duty
	}
	return 0
}

// blendBody is a's pose eased w of the way to b's: the positions and elbows interpolated, the turns slerped and the detail layer mixed.
func blendBody(a, b bodyPose, w float64) bodyPose {
	if w <= 0 {
		return a
	}
	if w >= 1 {
		return b
	}
	f := float32(w)
	upper := func(x bodyPose) math3d.Quat {
		if x.upperChest == (math3d.Quat{}) {
			return x.chest
		}
		return x.upperChest
	}
	out := bodyPose{
		hipsPos:    a.hipsPos.Lerp(b.hipsPos, f),
		hipsRot:    a.hipsRot.Slerp(b.hipsRot, f),
		spine:      a.spine.Slerp(b.spine, f),
		chest:      a.chest.Slerp(b.chest, f),
		upperChest: upper(a).Slerp(upper(b), f),
		neck:       a.neck.Slerp(b.neck, f),
		head:       a.head.Slerp(b.head, f),
		armRot:     func(arm gaitArm) math3d.Quat { return a.armRot(arm).Slerp(b.armRot(arm), f) },
		elbowOf:    func(arm gaitArm) float64 { return a.elbowOf(arm) + (b.elbowOf(arm)-a.elbowOf(arm))*w },
	}
	if a.shoulderRot != nil || b.shoulderRot != nil {
		lift := func(x bodyPose, arm gaitArm) math3d.Quat {
			if x.shoulderRot == nil {
				return math3d.QuatIdentity()
			}
			return x.shoulderRot(arm)
		}
		out.shoulderRot = func(arm gaitArm) math3d.Quat { return lift(a, arm).Slerp(lift(b, arm), f) }
	}
	out.detail = func(d *detailState) {
		da, db := *d, *d
		for _, x := range []struct {
			p   bodyPose
			dst *detailState
		}{{a, &da}, {b, &db}} {
			if x.p.detail != nil {
				x.p.detail(x.dst)
			}
		}
		mix := func(u, v float64) float64 { return u + (v-u)*w }
		for i := range 2 {
			d.hand[i], d.wrist[i] = mix(da.hand[i], db.hand[i]), mix(da.wrist[i], db.wrist[i])
		}
		d.yaw, d.pitch, d.jaw, d.blink = mix(da.yaw, db.yaw), mix(da.pitch, db.pitch), mix(da.jaw, db.jaw), mix(da.blink, db.blink)
	}
	return out
}

// easeKeys eases through keys of time and value, holding the first and last values outside them.
func easeKeys(keys [][2]float64, t float64) float64 {
	if t <= keys[0][0] {
		return keys[0][1]
	}
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		if t <= b[0] {
			if b[0] <= a[0] {
				return b[1]
			}
			return a[1] + (b[1]-a[1])*ease((t-a[0])/(b[0]-a[0]))
		}
	}
	return keys[len(keys)-1][1]
}

// turnSteps is how many steps a turn of angle radians takes by default: two for each quarter turn or part of one, so no step turns a foot more than 90 degrees.
func turnSteps(angle float64) int {
	return 2 * int(math.Ceil(math.Abs(angle)/(math.Pi/2)-1e-9))
}

// turn is a turn in place of angle radians in n steps from standing back to standing, starting with the foot on the side it turns to: each step lifts a foot and sets it down turned about the point between the feet, the hips face midway between the feet, shifting over the planted one and dipping a little while the feet step, and the chest and head lead the turn. Its end is the standing pose turned by angle about that point, held for one frame so the clip comes to rest.
func (tr *transition) turn(angle float64, n int, fps, froude float64) (seg transSeg, end heading) {
	snap := func(t float64) float64 { return math.Round(t*fps) / fps }
	standB, standF := tr.standPose()
	S := tr.stand.S
	legs := tr.stand.legs
	c := standF[0].ankle.Add(standF[1].ankle).Scale(0.5)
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
	sway := [][2]float64{{0, float64(standB.hipsPos.X)}}
	from := snap(turnLeadIn * froude)
	for k := range steps {
		foot := first
		if k%2 == 1 {
			foot = 1 - first
		}
		lift := max(from, snap(turnLeadIn*froude+float64(k)*(turnStep+turnGap)*froude))
		plant := max(lift+1/fps, snap(lift+turnStep*froude))
		steps[k] = step{foot, lift, plant}
		from = plant + 1/fps
		// The lead foot turns furthest first; every foot ends turned the whole way.
		to := angle * min(1, float64(k+2)/float64(n))
		prev := yawKeys[foot][len(yawKeys[foot])-1][1]
		yawKeys[foot] = append(yawKeys[foot], [2]float64{lift, prev}, [2]float64{plant, to})
		// The hips move half way over the planted foot while the other is in the air.
		stance := standF[1-foot].ankle
		x := float64(c.X) + 0.5*float64(stance.X-c.X)
		sway = append(sway, [2]float64{lift, x}, [2]float64{plant, x})
	}
	last := steps[n-1].plant
	stop := snap(last + turnSettle*froude)
	sway = append(sway, [2]float64{stop, float64(standB.hipsPos.X)})
	dip := 0.015 * S
	drops := [][2]float64{{0, 0}, {steps[0].lift, dip}, {last, dip}, {stop, 0}}
	facing := func(t float64) float64 {
		return (easeKeys(yawKeys[0], t) + easeKeys(yawKeys[1], t)) / 2
	}
	pose := func(t float64) (bodyPose, [2]footPose) {
		theta := facing(t)
		lead := facing(t+turnLook*froude) - theta
		b := standB
		b.hipsPos.X = float32(easeKeys(sway, t))
		b.hipsPos.Y -= float32(easeKeys(drops, t))
		b.hipsPos = c.Add(rotY(theta).RotateVec3(b.hipsPos.Sub(c)))
		b.hipsRot = rotY(theta).Mul(b.hipsRot)
		b.spine = rotY(theta + 0.3*lead).Mul(b.spine)
		b.chest = rotY(theta + 0.6*lead).Mul(b.chest)
		if b.upperChest == (math3d.Quat{}) {
			b.upperChest = standB.chest
		}
		b.upperChest = rotY(theta + 0.8*lead).Mul(b.upperChest)
		b.neck = rotY(theta + 0.9*lead).Mul(b.neck)
		b.head = rotY(theta + lead).Mul(b.head)
		var feet [2]footPose
		for i, l := range legs {
			yaw := easeKeys(yawKeys[i], t)
			f := footPose{ankle: c.Add(rotY(yaw).RotateVec3(l.ankle.Sub(c))), yaw: yaw, down: true}
			for _, st := range steps {
				if st.foot == i && t > st.lift && t < st.plant {
					x := (t - st.lift) / (st.plant - st.lift)
					f.ankle.Y += float32(stepLift * S * (1 - math.Cos(2*math.Pi*x)) / 2)
					f.down = false
				}
			}
			if f.down {
				f.contact = f.ankle
			}
			feet[i] = f
		}
		return b, feet
	}
	return transSeg{length: stop, pose: pose}, heading{yaw: angle, at: c.Sub(rotY(angle).RotateVec3(c))}
}

// start is a start from standing into the gait: the weight shifts onto the right foot, the left steps forward into the gait's first stride and lands on the gait's first frame, the right foot peels off as the gait's does, and the hips accelerate from rest along join's planted easing to the gait's speed as the body eases into the gait. Its last pose is the gait's first, moved forward by how far the hips travelled, returned as the frame the gait carries on in.
func (tr *transition) start(fps, froude float64) (seg transSeg, end heading) {
	p := tr.gait.p
	T, L, d := p.duration, p.stride, p.duty
	length := math.Round(((1-d)*T+transitionLead*froude)*fps) / fps
	// The right foot is planted where it stands, half a cycle back from its next landing.
	dist := (0.5 - d/2) * L
	power := tr.v * length / dist
	shift := math3d.Vec3{Z: float32(dist)}
	standB, standF := tr.standPose()
	_, land := tr.gaitAt(0)
	lift, swing := (d-1)*T, (1-d)*T
	flat := (tr.flatFrom() - 0.5) * T
	pose := func(t float64) (bodyPose, [2]footPose) {
		tau, u := t-length, t/length
		gb, _ := tr.gaitAt(tau)
		b := blendBody(standB, gb, ease(u))
		b.hipsPos.Z += float32(dist * plantedEase(u, power, false))
		var feet [2]footPose
		_, right := tr.gaitAt(max(tau, flat))
		feet[1] = moved(right[1], shift)
		switch {
		case tau >= 0:
			feet[0] = moved(land[0], shift)
		case tau <= lift:
			feet[0] = standF[0]
		default:
			feet[0] = tr.gait.swing(footPose{ankle: standF[0].ankle}, moved(land[0], shift), (tau-lift)/swing)
		}
		return b, feet
	}
	return transSeg{length: length, pose: pose}, heading{at: shift}
}

// stop is a stop from the gait's first frame to standing: the left foot, landing, stays planted, the right finishes its stance as the gait's does and swings forward to land flat beside it, and the hips brake along join's planted easing from the gait's speed to rest over both feet as the body eases into the standing pose. Its end is the standing pose moved forward to the left foot's landing.
func (tr *transition) stop(fps, froude float64) (seg transSeg, end heading) {
	p := tr.gait.p
	T, L, d := p.duration, p.stride, p.duty
	land := 0.5 * T
	length := math.Round((land+transitionLead*froude)*fps) / fps
	dist := d * L / 2
	power := tr.v * length / dist
	standB, _ := tr.standPose()
	lift, swing := (d-0.5)*T, (1-d)*T
	flat := tr.flatFrom() * T
	_, off := tr.gaitAt(lift)
	_, on := tr.gaitAt(land)
	rest := tr.stand.legs[1].ankle.Add(math3d.Vec3{Z: float32(dist)})
	target := footPose{ankle: rest, down: true, contact: rest}
	pose := func(t float64) (bodyPose, [2]footPose) {
		u := min(1, t/length)
		gb, gf := tr.gaitAt(t)
		b := blendBody(gb, standB, ease(u))
		b.hipsPos.Z += float32(dist * plantedEase(u, power, true))
		var feet [2]footPose
		_, left := tr.gaitAt(min(t, flat))
		feet[0] = left[0]
		switch {
		case t < lift:
			feet[1] = gf[1]
		case t >= land:
			feet[1] = target
		default:
			// A swing already under way when the stop starts turns toward its new landing gradually, so the foot keeps its course and speed at first.
			r := 1.0
			if lift < 0 {
				r = smoothstep(0, land, t)
			}
			to := footPose{ankle: on[1].ankle.Lerp(rest, float32(r)), pitch: on[1].pitch * (1 - r)}
			feet[1] = tr.gait.swing(off[1], to, (t-lift)/swing)
		}
		return b, feet
	}
	return transSeg{length: length, pose: pose}, heading{at: math3d.Vec3{Z: float32(dist)}}
}

// moved is f moved by d.
func moved(f footPose, d math3d.Vec3) footPose {
	f.ankle = f.ankle.Add(d)
	if f.down {
		f.contact = f.contact.Add(d)
	}
	return f
}

// transitionClip generates the turn, start, stop or pivot o asks for, built from the standing clip's first pose and the gait as Gait generates them with the same options, so a start ends on the gait's first frame and a stop leaves from it.
func transitionClip(doc *gltf.Document, o GaitOptions) (scene.GLBNodeAnimation, GaitReport, error) {
	rep := GaitReport{Kind: o.Kind}
	var none scene.GLBNodeAnimation
	if o.Ground != nil || o.Platform != nil || o.Stairs || o.InPlace {
		return none, rep, fmt.Errorf("clip %s: transitions travel on level ground", o.Kind)
	}
	if o.FPS <= 0 {
		return none, rep, fmt.Errorf("clip %s: fps must be positive", o.Kind)
	}
	stand, gaitKind := o.Stand, o.Gait
	if stand == "" {
		stand = GaitIdle
	}
	if gaitKind == "" {
		gaitKind = GaitWalk
	}
	if stand != GaitIdle && stand != GaitIdleAlt {
		return none, rep, fmt.Errorf("clip %s: the standing pose must be idle or idle_alt, got %q", o.Kind, stand)
	}
	if gaitKind != GaitWalk && gaitKind != GaitRun {
		return none, rep, fmt.Errorf("clip %s: the gait must be walk or run, got %q", o.Kind, gaitKind)
	}
	angle := o.Angle * math.Pi / 180
	n := o.Steps
	if o.Kind == GaitTurn || o.Kind == GaitPivot {
		if !(math.Abs(o.Angle) > 0 && math.Abs(o.Angle) <= 180) {
			return none, rep, fmt.Errorf("clip %s: the angle must be above 0 and at most 180 degrees either way, got %g", o.Kind, o.Angle)
		}
		if n == 0 {
			n = turnSteps(angle)
		}
		if n < 2 {
			return none, rep, fmt.Errorf("clip %s: a turn takes at least 2 steps, one for each foot, got %d", o.Kind, n)
		}
	}
	so := o
	so.Kind, so.Cycles = stand, 1
	sg, _, srep, err := prepareGait(doc, so)
	if err != nil {
		return none, rep, err
	}
	tr := &transition{stand: sg}
	rep.LegLength, rep.Bones, rep.Unmapped, rep.HipDrop = srep.LegLength, srep.Bones, srep.Unmapped, srep.HipDrop
	rep.Stand = stand
	if o.Kind != GaitTurn {
		gopt := o
		gopt.Kind, gopt.Cycles = gaitKind, 1
		gg, _, grep, err := prepareGait(doc, gopt)
		if err != nil {
			return none, rep, err
		}
		tr.gait, tr.v = gg, gg.p.stride/gg.p.duration
		rep.Gait, rep.Stride, rep.Cadence, rep.Speed = gaitKind, grep.Stride, grep.Cadence, grep.Speed
		rep.FootRoll, rep.HeelStrike = grep.FootRoll, grep.HeelStrike
	}
	fps, froude := float64(o.FPS), math.Sqrt(sg.S/0.9)
	// A stop leaves the gait's first frame with the left foot landing and the right still down behind; a start or turn leaves standing on both.
	wasDown := [2]bool{true, true}
	var travel heading
	switch o.Kind {
	case GaitTurn:
		seg, _ := tr.turn(angle, n, fps, froude)
		seg.length += 1 / fps
		tr.segs = []transSeg{seg}
	case GaitStart:
		seg, end := tr.start(fps, froude)
		tr.segs, travel = []transSeg{seg}, end
	case GaitStop:
		seg, end := tr.stop(fps, froude)
		seg.length += 1 / fps
		tr.segs, travel = []transSeg{seg}, end
		wasDown = [2]bool{false, true}
	case GaitPivot:
		// Brake onto both feet, step round and set off again in the new direction.
		stop, at := tr.stop(fps, froude)
		turn, turned := tr.turn(angle, n, fps, froude)
		turn.start, turn.at = stop.length, at
		start, ahead := tr.start(fps, froude)
		start.start, start.at = turn.start+turn.length, at.then(turned)
		tr.segs, travel = []transSeg{stop, turn, start}, start.at.then(ahead)
		wasDown = [2]bool{false, true}
	}
	if o.Kind == GaitTurn || o.Kind == GaitPivot {
		rep.Angle, rep.Steps = r6(o.Angle), n
	}
	rep.Distance = r6(math.Hypot(float64(travel.at.X), float64(travel.at.Z)))
	g := *sg
	g.tr, g.act = tr, nil
	times := frameTimes(tr.duration(), o.FPS)
	rep.Duration, rep.Frames = r6(tr.duration()), len(times)
	return g.sample(times, o, rep, true, wasDown)
}
