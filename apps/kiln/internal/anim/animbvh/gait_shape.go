package animbvh

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// A run leaves the ground runRise leg lengths above where it landed, sinks by runGive of what its hips would fall in the time between, and never lower than runLow.
const (
	runRise = 0.045
	runGive = 0.45
	runLow  = 0.08
)

// shapePhases is how many equal phases of a cycle a gait's hip height is planned at.
const shapePhases = 240

// gaitShape is the plan of a walk or run with a GaitShape: how high the hips ride at each moment, so the leg on the ground is as straight there as a person's, and how each leg folds and swings through between its contacts.
type gaitShape struct {
	// height is how far the hips stand above their rest height at shapePhases equal phases of the cycle.
	height []float64
	legs   [2]legSwing
	// lift is how high above rest the higher ankle rises in the swing.
	lift float64
	// ready is false while the plan is being made and the swinging legs have none.
	ready bool
}

// legSwing is a leg's swing: its thigh angle ahead of vertical and its knee bend at toe-off and landing, the thigh's speed at toe-off per swing, their peaks between, and the ankle's bend at each end.
type legSwing struct {
	thigh, knee, ankle [2]float64
	speed              float64
	thighMax, kneeMax  float64
}

// at is the hips' height at phase phi of the cycle.
func (s *gaitShape) at(phi float64) float64 {
	x := animcore.Frac(phi) * shapePhases
	i := int(x) % shapePhases
	j := (i + 1) % shapePhases
	return s.height[i] + (s.height[j]-s.height[i])*(x-math.Floor(x))
}

// mean is the hips' mean height, 0 without a plan.
func (s *gaitShape) mean() float64 {
	if s == nil {
		return 0
	}
	sum := 0.0
	for _, h := range s.height {
		sum += h
	}
	return sum / shapePhases
}

// track is how far a gait moves leg l's foot in toward the body's middle from where it stands, along X. Broad feet stop short of each other.
func (g *gaitPose) track(l animcore.GaitLeg) float32 {
	if g.p.Shape == nil {
		return 0
	}
	mid := float64(g.legs[0].Ankle.X+g.legs[1].Ankle.X) / 2
	out := math.Abs(float64(l.Ankle.X) - mid)
	inner := float64(g.legs[0].RightWidth+g.legs[1].LeftWidth)/2 + 0.01*g.S
	want := min(out, max(out*g.p.Shape.Track, inner))
	return float32((want - out) * l.Side)
}

// animKeys are (position, value) keys eased from each to the next.
type animKeys [][2]float64

// at is the value at x, held past the ends.
func (s animKeys) at(x float64) float64 {
	for i := 1; i < len(s); i++ {
		if a, b := s[i-1], s[i]; x <= b[0] {
			return a[1] + (b[1]-a[1])*animcore.Ease(max(0, x-a[0])/(b[0]-a[0]))
		}
	}
	return s[len(s)-1][1]
}

// downFoot is leg i's foot at ph of its cycle, on the ground, at time t.
func (g *gaitPose) downFoot(l animcore.GaitLeg, ph, plant, t float64) animcore.FootPose {
	if g.p.Foot != nil {
		return g.rollFoot(l, min(ph, g.p.Duty*(1-1e-12)), plant, t)
	}
	z := plant
	if g.inPlace {
		z -= g.p.Stride / g.p.Duration * t
	}
	at := l.Ankle.Add(math3d.Vec3{X: g.track(l), Z: float32(z)})
	return animcore.FootPose{Ankle: at, Down: true, Contact: at}
}

// lead is how far ahead of the hips' own place, midway between its steps, a foot lands: half of what the body travels over it, less how far the hips ride ahead of the middle of a contact.
func (g *gaitPose) lead() float64 {
	at := g.p.Duty * g.p.Stride / 2
	if g.p.Shape != nil {
		at -= g.p.Shape.HipsAhead * g.S
	}
	return at
}

// legRoom is what a leg on the ground allows at a phase of the cycle: up, how far above their planned height the hips may stand with the leg reach metres long, for leg i at ph of its contact when the cycle is at phi.
func (g *gaitPose) legRoom(i int, phi, ph, reach float64) (up float64, ok bool) {
	T := g.p.Duration
	t := phi * T
	l := g.legs[i]
	k := math.Round(phi + l.PhaseOffset - ph)
	plant := (k-l.PhaseOffset)*g.p.Stride + g.lead()
	d := g.downFoot(l, ph, plant, t).Ankle.Sub(g.hipJoint(i, t))
	dh := math.Hypot(float64(d.X), float64(d.Z))
	if dh >= reach {
		return 0, false
	}
	return float64(d.Y) + math.Sqrt(reach*reach-dh*dh), true
}

// hipJoint is where leg i's upper joint is at t.
func (g *gaitPose) hipJoint(i int, t float64) math3d.Vec3 {
	b, _, _ := g.Pose(t, 0)
	return g.upperJoints(b)[i]
}

// upperJoints are where the legs' upper joints are in body b, the hips' turn carrying them.
func (g *gaitPose) upperJoints(b animcore.BodyPose) [2]math3d.Vec3 {
	var at [2]math3d.Vec3
	rest := g.rp.RestG[g.hips]
	// The pelvis turns b.HipsRot from its rest orientation about its joint; a joint between it and a leg keeps its rest pose.
	for i, l := range g.legs {
		at[i] = b.HipsPos.Add(b.HipsRot.RotateVec3(g.rp.RestG[l.Upper].Pos.Sub(rest.Pos)))
	}
	return at
}

// planShape plans the hip height and the swings of g's walk or run.
func (g *gaitPose) planShape(o animcore.GaitOptions) error {
	p := g.p
	sh := &gaitShape{height: make([]float64, shapePhases)}
	g.shape = sh
	ground := g.ground
	stairs := g.stairs
	g.ground, g.stairs = nil, nil
	defer func() { g.ground, g.stairs = ground, stairs }()
	tooFar := func(i int, phi, ph, reach float64) error {
		hint := "lower -stride"
		if o.TravelSpeed > 0 {
			hint = "raise -cadence or lower -travel-speed"
		}
		return fmt.Errorf("clip %s: a foot stands farther from its hip than the leg's %.3g m reach; %s", o.Kind, reach, hint)
	}
	var err error
	if p.Run {
		err = g.planRunHips(o, sh, tooFar)
	} else {
		err = g.planWalkHips(o, sh, tooFar)
	}
	if err != nil {
		return err
	}
	g.planSwings(o, sh)
	return nil
}

// planWalkHips lets the hips ride as high as the straighter of the feet on the ground allows, smoothed so they vault over each leg in one arc: over the lowest height within Smooth of the cycle either side, averaged over as much again.
func (g *gaitPose) planWalkHips(o animcore.GaitOptions, sh *gaitShape, tooFar func(int, float64, float64, float64) error) error {
	p := g.p
	extend := animKeys(p.Shape.Extend)
	room := make([]float64, shapePhases)
	for n := range room {
		phi := float64(n) / shapePhases
		room[n] = 0.004 * g.S
		for i, l := range g.legs {
			ph := animcore.Frac(phi + l.PhaseOffset)
			if ph >= p.Duty {
				continue
			}
			reach := l.Length * extend.at(ph/p.Duty)
			up, ok := g.legRoom(i, phi, ph, reach)
			if !ok {
				return tooFar(i, phi, ph, reach)
			}
			room[n] = min(room[n], up)
		}
	}
	w := max(1, int(math.Round(p.Shape.Smooth*shapePhases)))
	low := make([]float64, shapePhases)
	for n := range low {
		low[n] = math.Inf(1)
		for d := -w; d <= w; d++ {
			low[n] = min(low[n], room[(n+d+shapePhases)%shapePhases])
		}
	}
	for n := range sh.height {
		sum, weight := 0.0, 0.0
		for d := -w; d <= w; d++ {
			k := 1 + math.Cos(math.Pi*float64(d)/float64(w+1))
			sum += k * low[(n+d+shapePhases)%shapePhases]
			weight += k
		}
		sh.height[n] = sum / weight
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, h := range sh.height {
		lo, hi = min(lo, h), max(hi, h)
	}
	if o.Bounce > 0 && hi-lo > 1e-9 {
		// The bounce asked for scales the arc about its lowest point, where the legs are straightest, so it stays in reach.
		k := 2 * o.Bounce / (hi - lo)
		for n, h := range sh.height {
			if k <= 1 {
				sh.height[n] = lo + (h-lo)*k
			} else {
				sh.height[n] = hi - (hi-h)*k
			}
		}
		return nil
	}
	p.Bounce = (hi - lo) / 2
	return nil
}

// planRunHips plans a run's hips as a runner's go: down onto a landing leg that gives, up off a leg that straightens to push, and through the air under gravity between. The heel rises at push-off as far as it takes to have the leg straight there, before the hips give any height.
func (g *gaitPose) planRunHips(o animcore.GaitOptions, sh *gaitShape, tooFar func(int, float64, float64, float64) error) error {
	p, S := g.p, g.S
	extend := animKeys(p.Shape.Extend)
	T := p.Duration
	flight := (0.5 - p.Duty) * T
	contact := p.Duty * T
	// A slow run would hang in the air longer than it looks to run: its flight rises 0.05 leg lengths at most.
	grav := min(gravity, 8*0.05*S/(flight*flight))
	land, off := -0.012*S, math.Inf(1)
	for i, l := range g.legs {
		reach := l.Length * extend.at(0)
		up, ok := g.legRoom(i, 0.5*float64(i), 0, reach)
		if !ok {
			return tooFar(i, 0, 0, reach)
		}
		land = min(land, up)
	}
	// pushed is the least hip height the push-off leg leaves with the heel raised toe radians.
	pushed := func(toe float64) (float64, bool) {
		if p.Foot != nil {
			p.Foot.Toe = toe
		}
		h := math.Inf(1)
		for i, l := range g.legs {
			up, ok := g.legRoom(i, 0.5*float64(i)+p.Duty, p.Duty, l.Length*extend.at(1))
			if !ok {
				return 0, false
			}
			h = min(h, up)
		}
		return h, true
	}
	want := land + runRise*S
	if p.Foot != nil && o.FootRoll == 0 {
		most, least := p.Foot.Toe, 0.2*p.Foot.Toe
		top, ok := pushed(most)
		if ok && top > want {
			lo, hi := least, most
			for range 40 {
				mid := (lo + hi) / 2
				if h, ok := pushed(mid); ok && h > want {
					hi = mid
				} else {
					lo = mid
				}
			}
			most = hi
		}
		p.Foot.Toe = most
	}
	var ok bool
	if p.Foot != nil {
		off, ok = pushed(p.Foot.Toe)
	} else {
		off, ok = pushed(0)
	}
	if !ok {
		return tooFar(0, 0, p.Duty, g.legs[0].Length)
	}
	// A leg that straightens above the wanted height keeps its push, the hips rising to it, but the hips never leave the ground falling: a stride too long to push off high lowers the landing instead.
	off = min(off, land+(runRise+0.005)*S)
	land = min(land, off+0.03*S)
	up := (land-off)/flight + grav*flight/2
	down := up - grav*flight
	give := runGive * (up - down) / 2 * contact / 2
	mid := max(min(land, off)-give, -runLow*S-max(0, -0.03*S-min(land, off)))
	mid = min(mid, min(land, off)-0.012*S)
	top := off
	if up > 0 {
		top = max(top, off+up*up/(2*grav))
	}
	if o.Bounce > 0 {
		mid = min(min(land, off)-0.002*S, top-2*o.Bounce)
	} else {
		p.Bounce = (top - mid) / 2
	}
	hermite := func(a, b, ma, mb, x float64) float64 {
		x2, x3 := x*x, x*x*x
		return (2*x3-3*x2+1)*a + (x3-2*x2+x)*ma + (-2*x3+3*x2)*b + (x3-x2)*mb
	}
	// A slope over three times its span's rise would carry the hips past their lowest point.
	limit := func(m, rise float64) float64 { return math.Copysign(min(math.Abs(m), 2.6*math.Abs(rise)), m) }
	for n := range sh.height {
		tau := math.Mod(float64(n)/shapePhases, 0.5) * T
		switch {
		case tau < contact/2:
			sh.height[n] = hermite(land, mid, limit(min(0, down)*contact/2, land-mid), 0, tau/(contact/2))
		case tau < contact:
			sh.height[n] = hermite(mid, off, 0, limit(max(0, up)*contact/2, off-mid), tau/(contact/2)-1)
		default:
			f := tau - contact
			sh.height[n] = off + up*f - grav*f*f/2
		}
	}
	return nil
}

// legAngles returns the thigh's angle ahead of vertical and the knee's bend of leg i with its upper joint at hip and its ankle at ankle, seen from the side.
func (g *gaitPose) legAngles(i int, hip, ankle math3d.Vec3) (thigh, knee float64) {
	a, b := g.segments(i)
	y, z := float64(ankle.Y-hip.Y), float64(ankle.Z-hip.Z)
	d := min(max(math.Hypot(y, z), math.Abs(a-b)+1e-6), (a+b)*(1-1e-6))
	knee = math.Pi - math.Acos((a*a+b*b-d*d)/(2*a*b))
	return math.Atan2(z, -y) + math.Acos(min(1, max(-1, (a*a+d*d-b*b)/(2*a*d)))), knee
}

// segments are the lengths of leg i's thigh and shin.
func (g *gaitPose) segments(i int) (thigh, shin float64) {
	l, r := g.legs[i], g.rp.RestG
	return float64(r[l.Lower].Pos.Sub(r[l.Upper].Pos).Len()), float64(r[l.Foot].Pos.Sub(r[l.Lower].Pos).Len())
}

// planSwings plans how each leg swings from its toe-off to its landing: the knee folds so the heel kicks up behind, the thigh drives forward and the shin reaches out as the thigh comes back down to the landing. A step height asked for sets the fold.
func (g *gaitPose) planSwings(o animcore.GaitOptions, sh *gaitShape) {
	p := g.p
	T := p.Duration
	// Shorter steps than the gait's own swing the thigh less and fold the knee less.
	size := 1.0
	kind := o.Kind
	if isHeldWalk(kind) {
		kind = animcore.GaitWalk
	}
	if d := animcore.GaitDefaults(kind, g.S); d != nil {
		size = min(1.15, math.Abs(p.Stride)/d.Stride)
	}
	const eps = 0.005
	for i, l := range g.legs {
		at := func(ph float64, next float64) (thigh, knee, shin, pitch float64) {
			phi := next + ph - l.PhaseOffset
			t := phi * T
			f := g.downFoot(l, ph, (next-l.PhaseOffset)*p.Stride+g.lead(), t)
			thigh, knee = g.legAngles(i, g.hipJoint(i, t), f.Ankle)
			return thigh, knee, knee - thigh, f.Pitch
		}
		s := &sh.legs[i]
		var shin, pitch float64
		s.thigh[0], s.knee[0], shin, pitch = at(p.Duty, 0)
		s.ankle[0] = pitch + shin
		before, _, _, _ := at(p.Duty-eps, 0)
		s.speed = (s.thigh[0] - before) / eps * (1 - p.Duty)
		s.thigh[1], s.knee[1], shin, pitch = at(0, 1)
		s.ankle[1] = pitch + shin
		s.thighMax = max(s.thigh[1]+0.04, p.Shape.Thigh*size)
		least := max(s.knee[0], s.knee[1]) + 0.1
		s.kneeMax = max(least, p.Shape.Knee*(0.35+0.65*size))
		lift := func(knee float64) float64 {
			s.kneeMax = knee
			top := 0.0
			for n := range 25 {
				u := float64(n) / 24
				phi := p.Duty + u*(1-p.Duty) - l.PhaseOffset
				hip := g.hipJoint(i, phi*T)
				top = max(top, float64(g.swingFoot(i, u, hip).Ankle.Y-l.Ankle.Y))
			}
			return top
		}
		if o.StepHeight > 0 {
			lo, hi := least, max(least, 2.5)
			for range 30 {
				if mid := (lo + hi) / 2; lift(mid) < o.StepHeight {
					lo = mid
				} else {
					hi = mid
				}
			}
			s.kneeMax = hi
		}
		sh.lift = max(sh.lift, lift(s.kneeMax))
	}
	sh.ready = true

}

// swingFoot is leg i's foot at u of its swing with its upper joint at hip.
func (g *gaitPose) swingFoot(i int, u float64, hip math3d.Vec3) animcore.FootPose {
	s, l, shape := g.shape.legs[i], g.legs[i], g.p.Shape
	piece := func(a, b, ma, mb, x float64) float64 {
		x2, x3 := x*x, x*x*x
		return (2*x3-3*x2+1)*a + (x3-2*x2+x)*ma + (-2*x3+3*x2)*b + (x3-x2)*mb
	}
	var thigh, knee float64
	if at := shape.ThighAt; u < at {
		// The thigh trails a little farther as the toe leaves, and no more.
		thigh = piece(s.thigh[0], s.thighMax, max(-0.6, s.speed*at), 0, u/at)
	} else {
		// It is still coming back as the foot lands, so the foot has slowed over the ground by then.
		thigh = piece(s.thighMax, s.thigh[1], 0, 1.2*(s.thigh[1]-s.thighMax), (u-at)/(1-at))
	}
	if at := shape.KneeAt; u < at {
		knee = piece(s.knee[0], s.kneeMax, 0, 0, u/at)
	} else {
		// The shin is out before the landing, the leg reaching for the ground.
		knee = piece(s.kneeMax, s.knee[1], 0, 0, min(1, (u-at)/(shape.KneeOut-at)))
	}
	a, b := g.segments(i)
	shin := knee - thigh
	f := animcore.FootPose{
		Ankle: math3d.Vec3{X: l.Ankle.X + g.track(l), Y: hip.Y - float32(a*math.Cos(thigh)+b*math.Cos(shin)), Z: hip.Z + float32(a*math.Sin(thigh)-b*math.Sin(shin))},
		Pitch: s.ankle[0] + (s.ankle[1]-s.ankle[0])*animcore.Ease(u) - shin,
	}
	// The sole clears the ground from its first moment in the air.
	low := math.Inf(1)
	q := animcore.RotX(-f.Pitch)
	for _, p := range l.Sole {
		low = min(low, float64(f.Ankle.Y+q.RotateVec3(p.Sub(l.Ankle)).Y-l.SoleY))
	}
	if clear := 0.02 * g.S * (1 - math.Pow(1-math.Sin(math.Pi*u), 3)); low < clear {
		f.Ankle.Y += float32(clear - low)
	}
	return f
}

// swingLegs places the feet of b that are in the air at t, setting how far each has travelled over the ground in travelZ.
func (g *gaitPose) swingLegs(t float64, b animcore.BodyPose, feet *[2]animcore.FootPose, travelZ *[2]float64) {
	if !g.shape.ready || g.stairs != nil {
		return
	}
	p := g.p
	var hips [2]math3d.Vec3
	for i, l := range g.legs {
		u := t/p.Duration + l.PhaseOffset
		k := math.Floor(u)
		ph := u - k
		if ph < p.Duty {
			continue
		}
		if hips == ([2]math3d.Vec3{}) {
			hips = g.upperJoints(b)
		}
		feet[i] = g.swingFoot(i, (ph-p.Duty)/(1-p.Duty), hips[i])
		// Over uneven ground the foot rides the surface below it, from where it stood to where it lands.
		plant := (k-l.PhaseOffset)*p.Stride + g.lead()
		from, to := g.downFoot(l, p.Duty, plant, t).Ankle.Z, g.downFoot(l, 0, plant+p.Stride, t).Ankle.Z
		if d := float64(to - from); math.Abs(d) > 1e-9 {
			travelZ[i] = plant + p.Stride*min(1, max(0, float64(feet[i].Ankle.Z-from)/d))
		}
	}
}

// shapeBody lays the shape's posture over a walk's or run's body b at phase phi: the pelvis tipped forward, the trunk leaning from the ankles rather than the waist, and the arms driving from the shoulder ahead of the legs, in across the body in front and back past the hip behind. yaw is the pelvis's turn.
func (g *gaitPose) shapeBody(b *animcore.BodyPose, phi, yaw, side float64) {
	p, s := g.p, g.p.Shape
	b.HipsRot = animcore.RotY(yaw).Mul(animcore.RotX(s.HipsPitch)).Mul(animcore.RotZ(p.Roll * side))
	lean := animcore.RotX(max(s.HipsPitch, 0.5*p.Lean) + 0.25*max(0, p.Lean-s.HipsPitch))
	b.Spine = animcore.RotY(0.3 * yaw).Mul(lean).Mul(animcore.RotZ(0.35 * p.Roll * side))
	swing := func(a animcore.GaitArm) float64 { return a.Side * math.Cos(2*math.Pi*(phi+s.ArmLead)) }
	b.ArmRot = func(a animcore.GaitArm) math3d.Quat {
		w := swing(a)
		in := s.ArmIn * max(0, -w)
		return animcore.RotY(-a.Side * in).Mul(animcore.RotZ(a.Side * s.ArmOut)).Mul(animcore.RotX(p.Arm*w - s.ArmForward))
	}
	b.ElbowOf = func(a animcore.GaitArm) float64 {
		w := -swing(a)
		if p.Run {
			return p.Elbow + p.ElbowSwing*w
		}
		return p.Elbow + p.ElbowSwing*(0.5+0.5*w)
	}
}

// standReach is how much of their length a standing figure's legs span: nearly all of it, a knee a few degrees off straight. straightRest is the span at rest below which a figure is modelled with bent legs, which straighten by only as much as those of one that just is not.
const (
	standReach   = 0.998
	straightRest = 0.985
)

// standTall is how far above their height in b the hips stand so that the leg under the higher hip, the one that carries the weight, is nearly straight with both feet on the spots they have at rest; the other hip is lower, and its knee softer.
func (g *gaitPose) standTall(b animcore.BodyPose) float64 {
	at, up := g.upperJoints(b), [2]float64{}
	for i, l := range g.legs {
		span := float64(l.Ankle.Sub(g.rp.RestG[l.Upper].Pos).Len()) / l.Length
		reach := min(standReach, span+standReach-straightRest) * l.Length
		d := l.Ankle.Sub(at[i])
		up[i] = float64(d.Y) + math.Sqrt(max(0, reach*reach-float64(d.X)*float64(d.X)-float64(d.Z)*float64(d.Z)))
	}
	// The lower of the two, rounded where the weight changes legs.
	round := 0.0008 * g.S
	low := min(up[0], up[1])
	return low - round*math.Log(math.Exp((low-up[0])/round)+math.Exp((low-up[1])/round))
}

// ankleHigh is how high over its soles, in leg lengths from hip to ankle, a figure's ankles are before the boots under them count as legs too.
const ankleHigh = 0.25

// stepLeg is the leg length a figure's steps are sized by: its own, S from hip to ankle, but for one whose feet are a good part of its legs, as a gnome's in boots, half of what they are too high more. Steps for the short legs alone would be a shuffle, too quick to see.
func stepLeg(S float64, legs [2]animcore.GaitLeg) float64 {
	ankle := float64(legs[0].Ankle.Y+legs[1].Ankle.Y) / 2
	return S + min(max(ankle-ankleHigh*S, 0)/2, S)
}
