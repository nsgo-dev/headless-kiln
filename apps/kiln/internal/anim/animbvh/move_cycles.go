package animbvh

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Locomotion cycles off the feet: a swim and a tread-water idle, which float with no ground contact, a crawl on the hands and knees and a prone army crawl on the belly, pulling with the forearms and pushing with one knee at a time.
const (
	GaitSwim  = "swim"
	GaitTread = "tread"
	GaitCrawl = "crawl"
	GaitProne = "prone"
)

// MoveKinds are the swim, tread, crawl and prone clip kinds, in the order the command lists them.
var MoveKinds = []string{GaitSwim, GaitTread, GaitCrawl, GaitProne}

// Swim strokes, the default first.
const (
	StrokeFreestyle    = "freestyle"
	StrokeBreaststroke = "breaststroke"
)

// SwimStrokes are the strokes a swim takes.
var SwimStrokes = []string{StrokeFreestyle, StrokeBreaststroke}

// isMoveCycle reports whether kind is a swim, tread, crawl or prone cycle, planned by planMove.
func isMoveCycle(kind string) bool {
	return slices.Contains(MoveKinds, kind)
}

// Cycle lengths in seconds on 0.9 m legs, scaling with the square root of leg length, and strides in leg lengths.
const (
	crawlCycle, crawlStride = 1.3, 0.42
	proneCycle, proneStride = 1.8, 0.3
	freeCycle, freeStride   = 1.6, 1.8
	breastCycle, breastSwim = 1.8, 1.2
	treadCycle              = 2.4
)

// Heights above the ground of a joint resting on it, in leg lengths: a kneeling knee's, a flat palm's wrist and a forearm's elbow.
const (
	handHeight  = 0.035
	elbowHeight = 0.04
)

// moveCycle is the plan of a swim, tread, crawl or prone cycle on a rig: one cycle of T seconds carries the hips stride metres along +Z, repeated cycles times, and each limb either holds a contact or moves along a path that repeats every cycle, so the clip loops one stride on, or in place with InPlace.
type moveCycle struct {
	kind, stroke string
	S, T, stride float64
	speed        float64
	cycles       int
	inPlace      bool
	// water is the height of the water's surface, floor that of the ground, both in model space.
	water, floor float64
	hips0        math3d.Vec3
	// hipOff is each leg's UpperLeg joint from the hips at rest, in the gait's leg order, and thigh and shin its bones' lengths.
	hipOff      [2]math3d.Vec3
	thigh, shin [2]float64
	// arms are the arms by hand index, 0 left and 1 right, and upper and fore their bones' lengths; reach is how far each reaches.
	arms        [2]animcore.GaitArm
	upper, fore [2]float64
	reach       [2]float64
	// The body's world pitch forward from standing, in radians: the hips, spine, chest (and upper chest), neck and head; hipsY is the hips' height lying or crawling.
	hipsPitch, spinePitch, chestPitch float64
	neckPitch, headPitch              float64
	hipsY                             float64
	// A crawl's knees and hands rest at kneeY and handY, each at kneeX and handX, kneeZ and handZ ahead of the hips at the middle of its contact.
	kneeY, handY float64
	kneeX, kneeZ [2]float64
	handX        [2]float64
	handZ        float64
	// A prone crawl's shoulder joints at the start, uaRest; where each elbow plants from its shoulder, elbowOff, and its hand from its elbow, foreOff; where each knee plants from its hip joint, kneeOff, and its ankle from its knee, shinOff.
	uaRest            [2]math3d.Vec3
	elbowOff, foreOff [2]math3d.Vec3
	kneeOff, shinOff  [2]math3d.Vec3
}

// Limb schedules: the phase offsets of a crawl's knees (in leg order) and hands (left, right), which move in diagonal pairs with the hand a little ahead, the share of a cycle each is down, and a prone crawl's forearms and knees, the knee pushing while the other side's forearm pulls.
var (
	crawlKneeOff  = [2]float64{0, 0.5}
	crawlHandOff  = [2]float64{0.55, 0.05}
	proneElbowOff = [2]float64{0.5, 0}
	proneKneeOff  = [2]float64{-0.05, 0.45}
)

const (
	crawlDuty      = 0.72
	proneElbowDuty = 0.5
	proneKneeDuty  = 0.4
)

// planMove plans a's swim, tread, crawl or prone cycle on g's rig from o, checking the rig has the arms it needs and the stride is in reach.
func (a *action) planMove(g *gaitPose, o animcore.GaitOptions) error {
	rp := g.rp
	S := g.S
	froude := math.Sqrt(S / 0.9)
	m := &moveCycle{kind: o.Kind, S: S, cycles: max(1, o.Cycles), inPlace: o.InPlace && o.Kind != GaitTread, hips0: rp.RestG[g.hips].Pos, speed: o.TravelSpeed}
	for i, l := range g.legs {
		m.hipOff[i] = rp.RestG[l.Upper].Pos.Sub(m.hips0)
		m.thigh[i] = float64(rp.RestG[l.Lower].Pos.Sub(rp.RestG[l.Upper].Pos).Len())
		m.shin[i] = float64(rp.RestG[l.Foot].Pos.Sub(rp.RestG[l.Lower].Pos).Len())
		m.floor += float64(l.SoleY) / 2
	}
	var have [2]bool
	for _, arm := range g.arms {
		if arm.Lower < 0 || arm.Hand < 0 {
			continue
		}
		i := animcore.HandIndex(arm)
		have[i] = true
		m.arms[i] = arm
		m.upper[i] = float64(rp.RestG[arm.Lower].Pos.Sub(rp.RestG[arm.Upper].Pos).Len())
		m.fore[i] = float64(rp.RestG[arm.Hand].Pos.Sub(rp.RestG[arm.Lower].Pos).Len())
		m.reach[i] = m.upper[i] + m.fore[i]
	}
	for i, side := range []string{"Left", "Right"} {
		if !have[i] {
			return fmt.Errorf("clip %s: the rig maps no bones to %sUpperArm, %sLowerArm and %sHand, which the clip moves by IK; name them in a boneMap file passed with -map", o.Kind, side, side, side)
		}
	}
	a.both, a.loop, a.intensity = true, true, 1
	var maxStride float64
	switch o.Kind {
	case GaitSwim:
		m.stroke = o.Stroke
		if m.stroke == "" {
			m.stroke = StrokeFreestyle
		}
		switch m.stroke {
		case StrokeFreestyle:
			m.T, m.stride, maxStride = freeCycle*froude, freeStride*S, 3*S
		case StrokeBreaststroke:
			m.T, m.stride, maxStride = breastCycle*froude, breastSwim*S, 2.5*S
		default:
			return fmt.Errorf("clip swim: unknown stroke %q (want freestyle or breaststroke)", o.Stroke)
		}
		m.water = o.WaterHeight
		if m.water <= 0 {
			m.water = 0.9 * S
		}
		if m.water < 0.7*S {
			return fmt.Errorf("clip swim: -water-height %.3g m is too shallow for the strokes to clear the bottom; it must be at least %.3g m (0.7 leg lengths)", m.water, 0.7*S)
		}
		m.water += m.floor
	case GaitTread:
		// The head floats with the chin at the surface; the feet, kicking below the hips, need the water about the rig's standing height deep.
		head := m.hips0
		if j, ok := g.idx["Head"]; ok {
			head = rp.RestG[j].Pos
		} else if j, ok := g.idx["Neck"]; ok {
			head = rp.RestG[j].Pos
		}
		stand := float64(head.Y) - m.floor
		m.water = o.WaterHeight
		if m.water <= 0 {
			m.water = stand + 0.1*S
		}
		if m.water < stand-0.15*S {
			return fmt.Errorf("clip tread: -water-height %.3g m lets the treading feet touch the bottom; it must be at least %.3g m", m.water, stand-0.15*S)
		}
		m.water += m.floor
		m.T = treadCycle * froude
		if o.Duration > 0 {
			m.T = o.Duration
		}
	case GaitCrawl:
		m.T, m.stride, maxStride = crawlCycle*froude, crawlStride*S, 0.65*S
	case GaitProne:
		m.T, m.stride, maxStride = proneCycle*froude, proneStride*S, 0.45*S
	}
	if o.Kind != GaitTread {
		if o.Stride > 0 {
			m.stride = o.Stride
		}
		if m.speed > 0 {
			// Keep the stride and set the cycle by the speed, within a pace the limbs can keep.
			T0 := m.T
			if o.Stride <= 0 {
				m.T = min(2*T0, max(0.6*T0, m.stride/m.speed))
			} else {
				m.T = m.stride / m.speed
			}
			m.stride = m.speed * m.T
		}
		if m.stride > maxStride {
			return fmt.Errorf("clip %s: a stride of %.3g m is beyond the %.3g m this rig covers in one cycle; lower -stride or -travel-speed", o.Kind, m.stride, maxStride)
		}
	}
	a.Move = m
	switch o.Kind {
	case GaitCrawl:
		return m.planCrawl(g)
	case GaitProne:
		return m.planProne(g)
	}
	return nil
}

// moveContact names the event a limb with phase offset off writes as it makes each contact, with its side as payload.
type moveContact struct {
	name, side string
	off        float64
}

// quantize rounds the cycle to whole frames of fps, keeping a requested speed by the stride, and fixes a's length and contact events.
func (m *moveCycle) quantize(a *action, fps float64) float64 {
	frames := max(4, math.Round(m.T*fps))
	m.T = frames / fps
	if m.speed > 0 && m.kind != GaitTread {
		m.stride = m.speed * m.T
		if m.kind == GaitProne {
			m.replanProne()
		}
	}
	a.duration = m.T * float64(m.cycles)
	var limbs []moveContact
	add := func(name string, offs [2]float64) {
		for i, side := range []string{"left", "right"} {
			limbs = append(limbs, moveContact{name, side, offs[i]})
		}
	}
	switch m.kind {
	case GaitCrawl:
		add("knee_plant", crawlKneeOff)
		add("hand_plant", crawlHandOff)
	case GaitProne:
		add("forearm_plant", proneElbowOff)
		add("knee_plant", proneKneeOff)
	case GaitSwim:
		if m.stroke == StrokeFreestyle {
			add("stroke", [2]float64{0, 0.5})
		} else {
			limbs = append(limbs, moveContact{"stroke", "", -breastPull})
		}
	}
	var events []animcore.GaitEvent
	for _, l := range limbs {
		// A contact lands at (k - off) cycles; its event goes on the first frame it holds.
		for k := math.Floor(l.off); ; k++ {
			at := (k - l.off) * m.T
			if at < -1e-9 {
				continue
			}
			at = max(0, math.Ceil(at*fps-1e-6)/fps)
			if at >= a.duration-1e-9 {
				break
			}
			events = append(events, animcore.GaitEvent{Time: animcore.R6(at), Name: l.name, Payload: l.side})
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Time < events[j].Time })
	a.events = events
	return a.duration
}

// report records the cycle's parameters in rep.
func (m *moveCycle) report(rep *animcore.GaitReport) {
	rep.Intensity = 0
	if m.kind != GaitTread {
		rep.Stride = animcore.R6(m.stride)
		if !m.inPlace {
			rep.Speed = animcore.R6(m.stride / m.T)
		}
	}
	if m.kind == GaitSwim || m.kind == GaitTread {
		rep.WaterHeight = animcore.R6(m.water - m.floor)
		rep.Stroke = m.stroke
	}
}

// travel is how far the body has moved along +Z at t, and shift what -in-place moves everything by to hold it at the origin.
func (m *moveCycle) travel(t float64) float64 {
	if m.kind == GaitTread {
		return 0
	}
	return m.stride / m.T * t
}

func (m *moveCycle) shift(t float64) math3d.Vec3 {
	if !m.inPlace {
		return math3d.Vec3{}
	}
	return tvec(0, 0, -m.travel(t))
}

// cycleAt is where a limb with phase offset off is in its cycle at t: the index k of the contact it last made, and how far it is past it, from 0 to 1.
func (m *moveCycle) cycleAt(t, off float64) (k, ph float64) {
	u := t/m.T + off
	k = math.Floor(u)
	ph = u - k
	if ph > 1-1e-9 {
		k, ph = k+1, 0
	}
	return k, ph
}

// step is where along the travel a limb with phase offset off, down for duty of each cycle, is at t: its contact's distance, the travel at its middle being where the body is then, while down, and in the swing the share of the way to the next and that distance.
func (m *moveCycle) step(t, off, duty float64) (z float64, down bool, s float64) {
	k, ph := m.cycleAt(t, off)
	z = (k-off)*m.stride + duty*m.stride/2
	if ph < duty {
		return z, true, 0
	}
	s = (ph - duty) / (1 - duty)
	return z + m.stride*animcore.SmoothCycle(s), false, s
}

// hipJoint is where leg i's UpperLeg joint is with the hips at h turned by rot.
func (m *moveCycle) hipJoint(i int, h math3d.Vec3, rot math3d.Quat) math3d.Vec3 {
	return h.Add(rot.RotateVec3(m.hipOff[i]))
}

// lying returns a body whose hips are at h turned by roll radians about +Z after their pitch, and whose spine, chest, neck and head pitch as m's posture has them, the chest rolled by chestRoll and the head by headRoll.
func (m *moveCycle) lying(g *gaitPose, h math3d.Vec3, roll, chestRoll, headRoll float64) animcore.BodyPose {
	turn := func(r, p float64) math3d.Quat { return animcore.RotZ(r).Mul(animcore.RotX(p)) }
	var b animcore.BodyPose
	b.HipsPos = h
	b.HipsRot = turn(roll, m.hipsPitch)
	b.Spine = turn((roll+chestRoll)/2, m.spinePitch)
	b.Chest = turn(chestRoll, m.chestPitch)
	b.UpperChest = b.Chest
	b.Neck = turn((chestRoll+headRoll)/2, m.neckPitch)
	b.Head = turn(headRoll, m.headPitch)
	flex := m.chestPitch
	b.ArmRot = func(animcore.GaitArm) math3d.Quat { return animcore.RotX(-flex) }
	b.ElbowOf = func(animcore.GaitArm) float64 { return 15 * math.Pi / 180 }
	curl := -0.25
	switch m.kind {
	case GaitProne:
		curl = -0.1
	case GaitSwim:
		curl = -0.15
	case GaitTread:
		curl = 0
	}
	b.Detail = func(d *animcore.DetailState) {
		d.Hand = [2]float64{animcore.RelaxedCurl + curl, animcore.RelaxedCurl + curl}
	}
	return b
}

// pose returns the body and feet of the cycle at t.
func (m *moveCycle) pose(g *gaitPose, t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	var b animcore.BodyPose
	var feet [2]animcore.FootPose
	switch m.kind {
	case GaitCrawl:
		b, feet = m.poseCrawl(g, t)
	case GaitProne:
		b, feet = m.poseProne(g, t)
	case GaitSwim:
		b, feet = m.poseSwim(g, t)
	default:
		b, feet = m.poseTread(g, t)
	}
	if sh := m.shift(t); sh != (math3d.Vec3{}) {
		b.HipsPos = b.HipsPos.Add(sh)
		for i := range feet {
			feet[i].Ankle = feet[i].Ankle.Add(sh)
			if feet[i].KneeAt != (math3d.Vec3{}) {
				feet[i].KneeAt = feet[i].KneeAt.Add(sh)
			}
		}
	}
	return b, feet
}

// solve turns each arm in local, the rest of the pose at t already set, so its hand reaches the cycle's target, and returns how far a planted knee and a planted hand or elbow are from where they are held.
func (m *moveCycle) solve(g *gaitPose, local []math3d.Transform, t float64) (plant, hand float64) {
	rp := g.rp
	sh := m.shift(t)
	switch m.kind {
	case GaitCrawl, GaitProne:
		gl := rp.Globals(local)
		for i, l := range g.legs {
			var k math3d.Vec3
			var down bool
			if m.kind == GaitCrawl {
				k, down = m.crawlKnee(i, t)
			} else {
				k, down, _ = m.proneKnee(i, t)
			}
			if down {
				plant = max(plant, float64(gl[l.Lower].Pos.Sub(k.Add(sh)).Len()))
			}
		}
	}
	for i := range 2 {
		arm := m.arms[i]
		gl := rp.Globals(local)
		u, e := gl[arm.Upper].Pos, gl[arm.Lower].Pos
		var goal, pole math3d.Vec3
		var palm *math3d.Quat
		var elbow math3d.Vec3
		down := false
		switch m.kind {
		case GaitCrawl:
			goal, down = m.crawlHand(i, t)
			goal = goal.Add(sh)
			pole = e.Add(tvec(arm.Side*0.25*m.S, 0, -m.S))
			q := animcore.RotZ(arm.Side * math.Pi / 2).Mul(animcore.RotX(-math.Pi / 2)).Mul(arm.Hang).Mul(rp.RestG[arm.Hand].Rot)
			palm = &q
		case GaitProne:
			elbow, goal, down = m.proneArm(i, t)
			elbow, goal = elbow.Add(sh), goal.Add(sh)
			pole = elbow
			q := animcore.RotY(-arm.Side * 20 * math.Pi / 180).Mul(animcore.RotZ(arm.Side * math.Pi / 2)).Mul(animcore.RotX(-math.Pi / 2)).Mul(arm.Hang).Mul(rp.RestG[arm.Hand].Rot)
			palm = &q
		case GaitSwim:
			goal = u.Add(m.swimHand(i, t).Scale(float32(m.reach[i])))
			pole = e.Add(tvec(arm.Side*0.7*m.S, 0.5*m.S, -0.2*m.S))
			if m.stroke != StrokeBreaststroke {
				out := cyclePath(freeElbow, t/m.T+0.5*float64(i))
				pole = u.Add(goal.Sub(u).Scale(0.5)).Add(tvec(arm.Side*float64(out.X), float64(out.Y), float64(out.Z)).Scale(float32(m.S)))
			}
		default:
			goal = u.Add(m.treadHand(i, t).Scale(float32(m.reach[i])))
			pole = e.Add(tvec(arm.Side*m.S, 0, -0.5*m.S))
		}
		got := reachHand(rp, local, arm, goal, pole, palm)
		if down {
			hand = max(hand, got)
			if m.kind == GaitProne {
				hand = max(hand, float64(rp.Globals(local)[arm.Lower].Pos.Sub(elbow).Len()))
			}
		}
	}
	return plant, hand
}

// reachHand turns arm's upper and lower joints in local so its hand reaches goal, the elbow bending toward pole as far as an elbow does, and, with palm, turns the hand to that world orientation; it returns how far the hand ends from goal.
func reachHand(rp *animclipedit.RigPose, local []math3d.Transform, arm animcore.GaitArm, goal, pole math3d.Vec3, palm *math3d.Quat) float64 {
	gl := rp.Globals(local)
	u, e, h := gl[arm.Upper].Pos, gl[arm.Lower].Pos, gl[arm.Hand].Pos
	if out := rejection(pole.Sub(u), goal.Sub(u)); out.Len() > 1e-6 {
		if swung, moved := elbowSide(rp, gl, arm, goal, out.Norm(), math.Pi/2); moved {
			pole = u.Add(goal.Sub(u).Scale(0.5)).Add(swung.Scale(float32(e.Sub(u).Len() + h.Sub(e).Len())))
		}
	}
	_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, e, h, goal, pole)
	upperRot := rootRot.Mul(gl[arm.Upper].Rot).Norm()
	lowerRot := midRot.Mul(rootRot).Mul(gl[arm.Lower].Rot).Norm()
	local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(upperRot).Norm()
	gl = rp.Globals(local)
	local[arm.Lower].Rot = rp.ParentG(gl, arm.Lower).Rot.Inverse().Mul(lowerRot).Norm()
	gl = rp.Globals(local)
	if palm != nil {
		local[arm.Hand].Rot = rp.ParentG(gl, arm.Hand).Rot.Inverse().Mul(*palm).Norm()
		gl = rp.Globals(local)
	}
	return float64(gl[arm.Hand].Pos.Sub(goal).Len())
}

// shoulders returns the UpperArm joints of body b, by hand index.
func (m *moveCycle) shoulders(g *gaitPose, b animcore.BodyPose) [2]math3d.Vec3 {
	gl := g.rp.Globals(g.Apply(b))
	return [2]math3d.Vec3{gl[m.arms[0].Upper].Pos, gl[m.arms[1].Upper].Pos}
}

// bisect finds x in [lo, hi] where f, increasing, crosses zero, or the end nearer it.
func bisect(lo, hi float64, f func(float64) float64) float64 {
	flo, fhi := f(lo), f(hi)
	if flo >= 0 {
		return lo
	}
	if fhi <= 0 {
		return hi
	}
	for range 48 {
		mid := (lo + hi) / 2
		if f(mid) < 0 {
			lo = mid
		} else {
			hi = mid
		}
	}
	return (lo + hi) / 2
}

// ---- crawl ----

// crawlPosture sets the crawl's body pitches for a torso pitched theta radians forward, and where each knee rests below its hip joint.
func (m *moveCycle) crawlPosture(theta float64) {
	deg := math.Pi / 180
	m.hipsPitch, m.spinePitch, m.chestPitch = theta-20*deg, theta-8*deg, theta
	m.neckPitch, m.headPitch = theta-40*deg, theta-75*deg
	rot := animcore.RotX(m.hipsPitch)
	for i := range 2 {
		o := rot.RotateVec3(m.hipOff[i])
		m.kneeX[i] = float64(m.hips0.X + o.X)
		m.kneeZ[i] = float64(m.hips0.Z + o.Z)
	}
}

// planCrawl fits the crawl to the rig: the knees rest on the ground below the hips, and the torso pitches until the shoulders stand over the hands with the arms a little short of straight across the hands' contact.
func (m *moveCycle) planCrawl(g *gaitPose) error {
	S := m.S
	m.kneeY = m.floor + kneeHeight*S
	m.handY = m.floor + handHeight*S
	for i := range 2 {
		if a := crawlDuty * m.stride / 2; a > 0.8*m.thigh[i] {
			return fmt.Errorf("clip crawl: a stride of %.3g m swings the thighs past their reach; lower -stride or -travel-speed", m.stride)
		}
	}
	reach := (m.reach[0] + m.reach[1]) / 2
	lead := crawlDuty*m.stride/2 + 0.04*S
	if lead > 0.85*reach {
		return fmt.Errorf("clip crawl: a stride of %.3g m reaches the hands past the arms; lower -stride or -travel-speed", m.stride)
	}
	target := m.handY + math.Sqrt(math.Pow(0.93*reach, 2)-lead*lead)
	deg := math.Pi / 180
	theta := bisect(35*deg, 125*deg, func(th float64) float64 {
		m.crawlPosture(th)
		sh := m.shoulders(g, m.crawlBody(g, 0))
		return target - float64(sh[0].Y+sh[1].Y)/2
	})
	m.crawlPosture(theta)
	m.handZ = 0.04 * S
	sh := m.shoulders(g, m.crawlBody(g, 0))
	hz := float64(m.crawlBody(g, 0).HipsPos.Z)
	for i := range 2 {
		m.handX[i] = float64(sh[i].X)
	}
	m.handZ += float64(sh[0].Z+sh[1].Z)/2 - hz
	return nil
}

// crawlKnee is where leg i's knee is at t and whether it is down: resting on the ground for its contact, then lifted a little and swung a stride on.
func (m *moveCycle) crawlKnee(i int, t float64) (math3d.Vec3, bool) {
	z, down, s := m.step(t, crawlKneeOff[i], crawlDuty)
	y := m.kneeY
	if !down {
		y += 0.03 * m.S * (1 - math.Cos(2*math.Pi*s)) / 2
	}
	return tvec(m.kneeX[i], y, m.kneeZ[i]+z), down
}

// crawlHand is where hand i's wrist is at t and whether the hand is down, flat on the ground for its contact, then lifted and reached a stride on.
func (m *moveCycle) crawlHand(i int, t float64) (math3d.Vec3, bool) {
	z, down, s := m.step(t, crawlHandOff[i], crawlDuty)
	y := m.handY
	if !down {
		y += 0.07 * m.S * (1 - math.Cos(2*math.Pi*s)) / 2
	}
	return tvec(m.handX[i], y, float64(m.hips0.Z)+m.handZ+z), down
}

// crawlHips returns the hips' height and roll at which each hip joint is its thigh's length from its knee, the hips at x and z along the ground.
func (m *moveCycle) crawlHips(x, z float64, knees [2]math3d.Vec3) (y, roll float64) {
	// In float64, the hips pitched by hipsPitch and then rolled about +Z.
	cp, sp := math.Cos(m.hipsPitch), math.Sin(m.hipsPitch)
	f := func(y, r float64) [2]float64 {
		var out [2]float64
		cr, sr := math.Cos(r), math.Sin(r)
		for i := range 2 {
			o := m.hipOff[i]
			ox, oy, oz := float64(o.X), float64(o.Y)*cp-float64(o.Z)*sp, float64(o.Y)*sp+float64(o.Z)*cp
			px, py, pz := x+ox*cr-oy*sr, y+ox*sr+oy*cr, z+oz
			dx, dy, dz := px-float64(knees[i].X), py-float64(knees[i].Y), pz-float64(knees[i].Z)
			out[i] = math.Sqrt(dx*dx+dy*dy+dz*dz) - m.thigh[i]
		}
		return out
	}
	y = (float64(knees[0].Y+knees[1].Y))/2 + (m.thigh[0]+m.thigh[1])/2 - (float64(m.hipOff[0].Y+m.hipOff[1].Y)/2)*cp
	for range 30 {
		f0 := f(y, roll)
		if math.Abs(f0[0])+math.Abs(f0[1]) < 1e-12 {
			break
		}
		const h = 1e-7
		fy, fr := f(y+h, roll), f(y, roll+h)
		a, b := (fy[0]-f0[0])/h, (fr[0]-f0[0])/h
		c, d := (fy[1]-f0[1])/h, (fr[1]-f0[1])/h
		det := a*d - b*c
		if math.Abs(det) < 1e-12 {
			break
		}
		dy := (d*f0[0] - b*f0[1]) / det
		dr := (a*f0[1] - c*f0[0]) / det
		y, roll = y-dy, roll-dr
	}
	return y, roll
}

// crawlBody is the crawl's body at t, the hips set on the knees.
func (m *moveCycle) crawlBody(g *gaitPose, t float64) animcore.BodyPose {
	var knees [2]math3d.Vec3
	for i := range 2 {
		knees[i], _ = m.crawlKnee(i, t)
	}
	z := float64(m.hips0.Z) + m.travel(t)
	y, roll := m.crawlHips(float64(m.hips0.X), z, knees)
	phi := animcore.Frac(t / m.T)
	b := m.lying(g, tvec(float64(m.hips0.X), y, z), roll, -0.5*roll+0.03*math.Sin(2*math.Pi*phi), -0.3*roll)
	return b
}

// poseCrawl poses the crawl at t: the hips ride on the knees, each shin lies back along the ground from its knee with the foot pointed, and the hands are solved after the legs.
func (m *moveCycle) poseCrawl(g *gaitPose, t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	b := m.crawlBody(g, t)
	var feet [2]animcore.FootPose
	rise := 8 * math.Pi / 180
	for i := range 2 {
		k, _ := m.crawlKnee(i, t)
		feet[i] = animcore.FootPose{Ankle: k.Add(tvec(0, m.shin[i]*math.Sin(rise), -m.shin[i]*math.Cos(rise))), KneeAt: k, Pitch: -165 * math.Pi / 180}
	}
	return b, feet
}

// ---- prone ----

// pronePosture sets a prone crawl's pitches for a chest raised to theta radians forward of standing on the forearms, the hips lying flat.
func (m *moveCycle) pronePosture(theta float64) {
	deg := math.Pi / 180
	m.hipsPitch = 84 * deg
	m.spinePitch = (m.hipsPitch + theta) / 2
	m.chestPitch = theta
	m.neckPitch, m.headPitch = theta-45*deg, theta-82*deg
}

// planProne fits the prone crawl to the rig: the hips lie at the knockdown's face-down height, each forearm plants out to its side and the chest rises until the shoulders stand an upper arm from where the elbows plant, and each knee plants out to its side a thigh's length from its hip joint.
func (m *moveCycle) planProne(g *gaitPose) error {
	S := m.S
	m.hipsY = m.floor + lieFaceHeight*S
	u := (m.upper[0] + m.upper[1]) / 2
	a := proneElbowDuty * m.stride / 2
	dx := 0.5 * u
	if u*u-dx*dx-a*a < (0.3*u)*(0.3*u) {
		return fmt.Errorf("clip prone: a stride of %.3g m pulls the forearms past their reach; lower -stride or -travel-speed", m.stride)
	}
	elbowY := m.floor + elbowHeight*S
	target := elbowY + math.Sqrt(u*u-dx*dx-a*a)
	deg := math.Pi / 180
	theta := bisect(40*deg, 100*deg, func(th float64) float64 {
		m.pronePosture(th)
		sh := m.shoulders(g, m.lying(g, m.proneHips(0), 0, 0, 0))
		return target - float64(sh[0].Y+sh[1].Y)/2
	})
	m.pronePosture(theta)
	m.uaRest = m.shoulders(g, m.lying(g, m.proneHips(0), 0, 0, 0))
	for i := range 2 {
		side := m.arms[i].Side
		dy := math.Sqrt(max(0, m.upper[i]*m.upper[i]-dx*dx-a*a))
		m.elbowOff[i] = tvec(side*dx, -dy, a)
		e := m.uaRest[i].Add(m.elbowOff[i])
		vy := (m.floor + handHeight*S - float64(e.Y)) / m.fore[i]
		vy = min(0.5, max(-0.5, vy))
		hz := math.Sqrt(1 - vy*vy)
		d := tvec(-side*0.3, 0, 0.954).Norm()
		m.foreOff[i] = tvec(float64(d.X)*hz, vy, float64(d.Z)*hz).Scale(float32(m.fore[i]))
	}
	return m.replanProneKnees()
}

// replanProneKnees places each knee's contact out to its side, a thigh's length from its hip joint at the start and end of the contact.
func (m *moveCycle) replanProneKnees() error {
	S := m.S
	ak := proneKneeDuty * m.stride / 2
	rot := animcore.RotX(m.hipsPitch)
	for i := range 2 {
		side := 1.0
		if i == 1 {
			side = -1
		}
		p := m.proneHips(0).Add(rot.RotateVec3(m.hipOff[i]))
		dy := float64(p.Y) - (m.floor + kneeHeight*S)
		dx2 := m.thigh[i]*m.thigh[i] - dy*dy - ak*ak
		if dx2 <= 0 {
			return fmt.Errorf("clip prone: a stride of %.3g m pushes the knees past the thighs' reach; lower -stride or -travel-speed", m.stride)
		}
		m.kneeOff[i] = tvec(side*math.Sqrt(dx2), -dy, ak)
		m.shinOff[i] = tvec(-side*0.5, 0.1, -0.86).Norm().Scale(float32(m.shin[i]))
	}
	return nil
}

// replanProne refits the prone contacts after the stride changed with the cycle's rounding.
func (m *moveCycle) replanProne() {
	u := (m.upper[0] + m.upper[1]) / 2
	a := proneElbowDuty * m.stride / 2
	dx := 0.5 * u
	for i := range 2 {
		dy := math.Sqrt(max(0, m.upper[i]*m.upper[i]-dx*dx-a*a))
		m.elbowOff[i] = tvec(m.arms[i].Side*dx, -dy, a)
	}
	_ = m.replanProneKnees()
}

// proneHips is where the lying hips are at t, before any roll.
func (m *moveCycle) proneHips(t float64) math3d.Vec3 {
	return tvec(float64(m.hips0.X), m.hipsY, float64(m.hips0.Z)+m.travel(t))
}

// proneKnee is where leg i's knee is at t, whether it holds its contact, and, in the air, how far through the drawing in and stretching back of the leg it is.
func (m *moveCycle) proneKnee(i int, t float64) (math3d.Vec3, bool, float64) {
	k, ph := m.cycleAt(t, proneKneeOff[i])
	at := func(k float64) math3d.Vec3 {
		start := (k - proneKneeOff[i]) * m.T
		return m.proneHips(start).Add(animcore.RotX(m.hipsPitch).RotateVec3(m.hipOff[i])).Add(m.kneeOff[i])
	}
	if ph < proneKneeDuty {
		return at(k), true, 0
	}
	return at(k), false, (ph - proneKneeDuty) / (1 - proneKneeDuty)
}

// proneArm is where hand i's elbow and wrist are at t and whether the forearm holds its contact: planted out to its side ahead of the shoulder, then lifted and reached a stride on.
func (m *moveCycle) proneArm(i int, t float64) (elbow, hand math3d.Vec3, down bool) {
	k, ph := m.cycleAt(t, proneElbowOff[i])
	base := m.uaRest[i].Add(m.elbowOff[i]).Add(tvec(0, 0, (k-proneElbowOff[i])*m.stride))
	elbow, down = base, ph < proneElbowDuty
	if !down {
		s := (ph - proneElbowDuty) / (1 - proneElbowDuty)
		elbow = base.Add(tvec(0, 0.08*m.S*math.Sin(math.Pi*s), m.stride*animcore.SmoothCycle(s)))
	}
	return elbow, elbow.Add(m.foreOff[i]), down
}

// proneRoll is the roll of the lying hips at t that holds a planted knee a thigh's length from its hip joint, lifting that hip; zero with neither knee down.
func (m *moveCycle) proneRoll(t float64) float64 {
	h := m.proneHips(t)
	for i := range 2 {
		k, down, _ := m.proneKnee(i, t)
		if !down {
			continue
		}
		side := 1.0
		if i == 1 {
			side = -1
		}
		return side * bisect(0, 0.9, func(r float64) float64 {
			rot := animcore.RotZ(side * r).Mul(animcore.RotX(m.hipsPitch))
			return float64(m.hipJoint(i, h, rot).Sub(k).Len()) - m.thigh[i]
		})
	}
	return 0
}

// poseProne poses the prone crawl at t: the hips lie on the ground, rolling up on the side of a pushing knee, each shoulder lifts as its forearm pulls so the elbow stays planted, a planted knee lies out to its side with the shin back along the ground, and a leg in the air draws its knee up from lying straight behind or stretches back to it.
func (m *moveCycle) poseProne(g *gaitPose, t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	roll := m.proneRoll(t)
	h := m.proneHips(t)
	b := m.lying(g, h, roll, -0.4*roll, -0.2*roll)
	hipsRot := b.HipsRot
	// Each pulling forearm's shoulder lifts until its shoulder joint is an upper arm from the elbow.
	var lift [2]float64
	b.ShoulderRot = func(a animcore.GaitArm) math3d.Quat {
		return animcore.RotY(a.Side * lift[animcore.HandIndex(a)])
	}
	for i := range 2 {
		elbow, _, down := m.proneArm(i, t)
		if !down || m.arms[i].Shoulder < 0 {
			continue
		}
		lift[i] = bisect(-0.3, 0.7, func(x float64) float64 {
			lift[i] = x
			return float64(m.shoulders(g, b)[i].Sub(elbow).Len()) - m.upper[i]
		})
	}
	var feet [2]animcore.FootPose
	deg := math.Pi / 180
	for i := range 2 {
		side := 1.0
		if i == 1 {
			side = -1
		}
		k, down, s := m.proneKnee(i, t)
		a := k.Add(m.shinOff[i])
		if down {
			feet[i] = animcore.FootPose{Ankle: a, KneeAt: k, Pitch: -150 * deg}
			continue
		}
		// The thigh and shin turn from the planted knee's pose toward lying straight behind, trailing the hips along the ground, then forward to the next plant, lifted clear of the ground on the way: the knee stays a thigh's length from the hip and the ankle a shin's from the knee, so the leg lands on the plant exactly.
		p := m.hipJoint(i, h, hipsRot)
		e1 := float32(animcore.Ease(min(1, s/0.45)))
		e2 := float32(animcore.Ease(max(0, (s-0.55)/0.45)))
		up := tvec(0, 0.15*math.Sin(math.Pi*s), 0)
		thigh := k.Sub(p).Norm().Lerp(tvec(side*0.15, -0.14, -1).Norm(), e1).Lerp(k.Add(tvec(0, 0, m.stride)).Sub(p).Norm(), e2).Add(up).Norm()
		frog := m.shinOff[i].Norm()
		shin := frog.Lerp(tvec(side*0.05, -0.05, -1).Norm(), e1).Lerp(frog, e2).Norm()
		knee := p.Add(thigh.Scale(float32(m.thigh[i])))
		ankle := knee.Add(shin.Scale(float32(m.shin[i])))
		pitch := -150 + (-15)*float64(e1) + 15*float64(e2)
		feet[i] = animcore.FootPose{Ankle: ankle, KneeAt: knee, Pitch: pitch * deg}
	}
	return b, feet
}

// ---- swim and tread ----

// cycleKey is a point a periodic path passes at phase ph of its cycle, in [0, 1).
type cycleKey struct{ ph, x, y, z float64 }

// cyclePath is the closed path through keys, in phase order, at phase ph: a cubic through each key with the slope between its neighbours, wrapping from the last key to the first, so it repeats exactly every cycle.
func cyclePath(keys []cycleKey, ph float64) math3d.Vec3 {
	ph = animcore.Frac(ph)
	n := len(keys)
	at := func(j int) cycleKey {
		k := keys[((j%n)+n)%n]
		k.ph += math.Floor(float64(j) / float64(n))
		return k
	}
	i := n - 1
	for j := range n {
		if keys[j].ph > ph {
			i = j - 1
			break
		}
	}
	p0, p1 := at(i), at(i+1)
	if i < 0 {
		p0, p1 = at(-1), at(0)
	}
	slope := func(j int) [3]float64 {
		a, c := at(j-1), at(j+1)
		d := c.ph - a.ph
		return [3]float64{(c.x - a.x) / d, (c.y - a.y) / d, (c.z - a.z) / d}
	}
	j0 := i
	if i < 0 {
		j0 = -1
	}
	m0, m1 := slope(j0), slope(j0+1)
	h := p1.ph - p0.ph
	x := (ph - p0.ph) / h
	if ph < p0.ph {
		x = (ph + 1 - p0.ph) / h
	}
	x2, x3 := x*x, x*x*x
	h00, h10, h01, h11 := 2*x3-3*x2+1, x3-2*x2+x, -2*x3+3*x2, x3-x2
	return tvec(h00*p0.x+h10*h*m0[0]+h01*p1.x+h11*h*m1[0], h00*p0.y+h10*h*m0[1]+h01*p1.y+h11*h*m1[1], h00*p0.z+h10*h*m0[2]+h01*p1.z+h11*h*m1[2])
}

// Freestyle: the left hand's path from its shoulder in arm lengths, x out to its side, from entering the water ahead through the catch, the pull under the body and the push past the hip to the recovery over the water with the elbow high; the right hand's is half a cycle on, mirrored.
var freeHand = []cycleKey{
	{0, 0.05, -0.15, 0.90},
	{0.12, 0.10, -0.45, 0.78},
	{0.30, -0.15, -0.88, 0.15},
	{0.45, 0.05, -0.55, -0.70},
	{0.55, 0.20, -0.10, -0.86},
	{0.70, 0.48, 0.12, -0.38},
	{0.85, 0.36, 0.14, 0.35},
}

// freeElbow is the way the left elbow points along that path: up and out under the water, the high elbow of the catch, and straight up over it.
var freeElbow = []cycleKey{
	{0, 0.7, 0.5, -0.2},
	{0.3, 0.7, 0.5, -0.2},
	{0.6, 0.5, 1, 0},
	{0.8, 0.5, 1, 0},
}

// Breaststroke: both hands glide ahead, sweep out and in under the chest, and shoot forward again, the legs drawing the heels up, kicking out and sweeping together into the glide; breastPull is where the pull starts.
const breastPull = 0.12

var (
	breastHand = []cycleKey{
		{0, -0.02, -0.10, 0.93},
		{breastPull, 0.12, -0.12, 0.90},
		{0.28, 0.48, -0.18, 0.72},
		{0.40, 0.25, -0.55, 0.38},
		{0.50, -0.05, -0.45, 0.22},
		{0.62, -0.04, -0.22, 0.62},
		{0.76, -0.02, -0.10, 0.93},
	}
	breastFoot = []cycleKey{
		{0, 0, 0, -0.95},
		{0.40, 0, 0, -0.95},
		{0.55, 0.16, 0.14, -0.42},
		{0.68, 0.45, 0, -0.70},
		{0.80, 0.03, -0.02, -0.94},
	}
)

// swimHand is hand i's target at t from its shoulder, in arm lengths.
func (m *moveCycle) swimHand(i int, t float64) math3d.Vec3 {
	phi := t / m.T
	keys := freeHand
	if m.stroke == StrokeBreaststroke {
		keys = breastHand
	} else if i == 1 {
		phi += 0.5
	}
	p := cyclePath(keys, phi)
	if i == 1 {
		p.X = -p.X
	}
	if p.LenSq() > 0.96*0.96 {
		p = p.Norm().Scale(0.96)
	}
	return p
}

// poseSwim poses a swim at t: the body lies along the surface with the hips just below it, rolling toward each pulling arm in freestyle or lifting the chest to breathe in breaststroke, the legs kick from the hips, and the hands are solved after the legs.
func (m *moveCycle) poseSwim(g *gaitPose, t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	S := m.S
	deg := math.Pi / 180
	phi := animcore.Frac(t / m.T)
	h := tvec(float64(m.hips0.X), m.water-0.06*S, float64(m.hips0.Z)+m.travel(t))
	var b animcore.BodyPose
	var feet [2]animcore.FootPose
	L := (m.thigh[0] + m.thigh[1] + m.shin[0] + m.shin[1]) / 2
	if m.stroke == StrokeFreestyle {
		m.hipsPitch, m.spinePitch, m.chestPitch, m.neckPitch, m.headPitch = 90*deg, 90*deg, 90*deg, 95*deg, 100*deg
		// The body rolls toward the pulling arm, the left from the entry at phase 0, and the head turns to breathe to the right as the right arm recovers.
		roll := -35 * deg * math.Sin(2*math.Pi*phi)
		breathe := -55 * deg * math.Pow(math.Sin(math.Pi*animcore.Smoothstep(0.05, 0.45, phi)), 2)
		b = m.lying(g, h, 0.6*roll, roll, roll+breathe)
		for i := range 2 {
			side := 1.0
			if i == 1 {
				side = -1
			}
			// Three kicks a leg each cycle, the legs opposite, in the body's rolled plane.
			kick := 0.1 * L * math.Sin(2*math.Pi*(3*phi+0.5*float64(i)))
			p := m.hipJoint(i, h, b.HipsRot)
			turn := animcore.RotZ(0.6 * roll)
			feet[i] = animcore.FootPose{
				Ankle:  p.Add(turn.RotateVec3(tvec(side*0.02, kick, -0.975*L))),
				KneeAt: p.Add(turn.RotateVec3(tvec(0, -0.4*L, -0.45*L))),
				Pitch:  -170*deg + 0.6*kick/L,
				Bank:   0.6 * roll,
			}
		}
		return b, feet
	}
	// Breaststroke: the chest and head rise to breathe through the pull and sink into the glide.
	up := math.Pow(math.Sin(math.Pi*animcore.Smoothstep(breastPull, 0.62, phi)), 2)
	m.hipsPitch, m.spinePitch, m.chestPitch = (86-6*up)*deg, (88-14*up)*deg, (88-24*up)*deg
	m.neckPitch, m.headPitch = (92-40*up)*deg, (96-60*up)*deg
	b = m.lying(g, h.Add(tvec(0, 0.03*S*up, 0)), 0, 0, 0)
	for i := range 2 {
		side := 1.0
		if i == 1 {
			side = -1
		}
		p := m.hipJoint(i, b.HipsPos, b.HipsRot)
		f := cyclePath(breastFoot, phi)
		feet[i] = animcore.FootPose{
			Ankle:  p.Add(tvec(side*float64(f.X)*L, float64(f.Y)*L, float64(f.Z)*L)),
			KneeAt: p.Add(tvec(side*0.3*L, -0.6*L, -0.35*L)),
			Pitch:  (-170 + 80*math.Pow(math.Sin(math.Pi*animcore.Smoothstep(0.45, 0.8, phi)), 2)) * deg,
		}
	}
	return b, feet
}

// treadHand is hand i's sculling target at t from its shoulder, in arm lengths: two sweeps out and in a cycle at chest depth.
func (m *moveCycle) treadHand(i int, t float64) math3d.Vec3 {
	phi := t / m.T
	side := 1.0
	if i == 1 {
		side = -1
	}
	sweep := math.Sin(4 * math.Pi * phi)
	return tvec(side*(0.5+0.2*sweep), -0.55, 0.35+0.12*math.Cos(4*math.Pi*phi))
}

// poseTread poses treading water at t: the body upright with the chin at the surface and a little forward lean, bobbing with each pair of kicks, the legs beating eggbeater circles in turn and the hands sculling, solved after the legs.
func (m *moveCycle) poseTread(g *gaitPose, t float64) (animcore.BodyPose, [2]animcore.FootPose) {
	S := m.S
	deg := math.Pi / 180
	phi := t / m.T
	headY := float64(m.hips0.Y)
	if j, ok := g.idx["Head"]; ok {
		headY = float64(g.rp.RestG[j].Pos.Y)
	} else if j, ok := g.idx["Neck"]; ok {
		headY = float64(g.rp.RestG[j].Pos.Y)
	}
	bob := 0.015 * S * math.Sin(4*math.Pi*phi)
	h := tvec(float64(m.hips0.X), m.water+0.04*S-(headY-float64(m.hips0.Y))+bob, float64(m.hips0.Z))
	m.hipsPitch, m.spinePitch, m.chestPitch, m.neckPitch, m.headPitch = 12*deg, 10*deg, 8*deg, 0, -4*deg
	b := m.lying(g, h, 0, 0, 0)
	b.ArmRot = func(a animcore.GaitArm) math3d.Quat {
		return animcore.RotZ(a.Side * 40 * deg).Mul(animcore.RotX(-30 * deg))
	}
	L := (m.thigh[0] + m.thigh[1] + m.shin[0] + m.shin[1]) / 2
	var feet [2]animcore.FootPose
	for i := range 2 {
		side := 1.0
		if i == 1 {
			side = -1
		}
		psi := 2*math.Pi*phi + math.Pi*float64(i)
		p := m.hipJoint(i, h, b.HipsRot)
		feet[i] = animcore.FootPose{
			Ankle:  p.Add(tvec(side*(0.22+0.1*math.Cos(psi))*L, (-0.66+0.08*math.Sin(psi))*L, (0.08+0.16*math.Sin(psi))*L)),
			KneeAt: p.Add(tvec(side*0.6*L, -0.25*L, 0.7*L)),
			Pitch:  10 * deg,
		}
	}
	return b, feet
}
