package anim

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/game/pkg/math3d"
)

// gravity is the jump's downward acceleration in metres per second squared.
const gravity = 9.81

// action is an attack or jump: one-shot motions keyed in time from standing back to standing, with the feet planted except while a jump is in the air.
type action struct {
	kind      string
	S         float64
	intensity float64
	duration  float64
	keys      []actionKey
	events    []GaitEvent

	// side is the attack's arm, +1 left and -1 right, and sideName its name or that of a one-footed jump's leading foot.
	side     float64
	sideName string
	// lead is the leg a one-footed jump lands on first, an index of the gait's legs, or -1 landing on both; the other leg lands at touch.
	lead  int
	touch float64

	// A jump crouches until crouchEnd, pushes off with its heels rising until takeoff, flies air seconds leaving upward at v0 metres a second, lands at land and absorbs the landing until absorbEnd. crouch, absorb and tuck are depths in metres, push the toe-off pitch in radians, rise how far the hips rise above standing as the heels do, height and distance the flight's rise and travel.
	crouchEnd, takeoff, air, land, absorbEnd float64
	v0, height, distance                     float64
	crouch, absorb, tuck, push, rise         float64
}

// actionKey is an action's pose at time t: the angles in degrees and the hips' drop and forward shift in leg lengths. flex lifts an arm forward from hanging, abd out to its side, sweep turns it, so lifted, out to its side about the vertical, and elbow bends it; the o-fields are the other arm's. yaw turns the chest and hipsYaw the hips toward the rig's left, and lean bends the body forward. easeIn makes the span ending at the key accelerate into it, as a strike does.
type actionKey struct {
	t                               float64
	flex, abd, sweep, elbow         float64
	oflex, oabd, oelbow             float64
	yaw, hipsYaw, lean, drop, shift float64
	easeIn                          bool
}

// restElbow is the elbow bend in degrees of an arm hanging at rest.
const restElbow = 8

// newAction sets up an attack or jump for legs S metres long from o.
func newAction(o GaitOptions, S float64, arms []gaitArm, legs [2]gaitLeg) (*action, *gaitParams, error) {
	a := &action{kind: o.Kind, S: S, intensity: o.Intensity}
	if a.intensity <= 0 {
		a.intensity = 1
	}
	froude := math.Sqrt(S / 0.9)
	p := &gaitParams{reach: 0.98}
	switch o.Kind {
	case GaitAttack:
		a.sideName = o.Side
		if a.sideName == "" {
			a.sideName = "right"
		}
		switch a.sideName {
		case "left":
			a.side = 1
		case "right":
			a.side = -1
		default:
			return nil, nil, fmt.Errorf("clip attack: unknown side %q (want left or right)", o.Side)
		}
		armed := false
		for _, arm := range arms {
			armed = armed || arm.side == a.side
		}
		if !armed {
			role := "RightUpperArm"
			if a.side > 0 {
				role = "LeftUpperArm"
			}
			return nil, nil, fmt.Errorf("clip attack: the rig maps no bone to %s, the arm a %s attack swings; name it in a boneMap file passed with -map", role, a.sideName)
		}
		a.duration = o.Duration
		if a.duration <= 0 {
			a.duration = froude
		}
		s := a.side
		// Wind-up: the arm swings out and back at shoulder height behind a chest turned to its side as the weight sits back; the strike sweeps it forward and across as the chest turns through and the weight drives forward; then the body settles back to standing. Kept level, the arm clears a large head and ears.
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.32, flex: 85, sweep: 85, elbow: 60, oflex: 30, oabd: 10, oelbow: 60, yaw: 30 * s, hipsYaw: 10 * s, lean: -6, drop: 0.03, shift: -0.04},
			{t: 0.40, flex: 90, sweep: 95, elbow: 70, oflex: 30, oabd: 10, oelbow: 60, yaw: 34 * s, hipsYaw: 10 * s, lean: -6, drop: 0.03, shift: -0.04},
			{t: 0.52, flex: 75, sweep: -5, elbow: 10, oflex: -30, oabd: 15, oelbow: 30, yaw: -34 * s, hipsYaw: -12 * s, lean: 16, drop: 0.08, shift: 0.07, easeIn: true},
			{t: 0.62, flex: 65, sweep: -25, elbow: 18, oflex: -25, oabd: 15, oelbow: 30, yaw: -38 * s, hipsYaw: -12 * s, lean: 18, drop: 0.09, shift: 0.07},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
	case GaitJump:
		a.lead = -1
		switch o.Land {
		case "", "both":
		case "one":
			a.sideName = o.Side
			switch a.sideName {
			case "", "right":
				a.sideName, a.lead = "right", 1
			case "left":
				a.lead = 0
			default:
				return nil, nil, fmt.Errorf("clip jump: unknown side %q (want left or right)", o.Side)
			}
		default:
			return nil, nil, fmt.Errorf("clip jump: unknown landing %q (want one or both)", o.Land)
		}
		a.height = o.Height
		if a.height <= 0 {
			a.height = 0.35 * S
		}
		a.distance = o.Distance
		if a.distance <= 0 {
			a.distance = 0.8 * S
		}
		if o.InPlace {
			a.distance = 0
		}
		a.crouch, a.absorb, a.tuck = 0.22*S*a.intensity, 0.18*S*a.intensity, 0.25*S*a.intensity
		a.push = 35 * math.Pi / 180
		for _, l := range legs {
			a.push = min(a.push, math.Asin(min(1, maxRollLift*S/l.toeZ())))
		}
		for _, l := range legs {
			up, _, _ := l.rolled(-a.push, math3d.Vec3{})
			a.rise += float64(up.Y-l.ankle.Y) / 2
		}
		// The ground phases scale with the square root of leg length, as gait timing does; -duration stretches them around the flight.
		a.crouchEnd, a.takeoff = 0.32*froude, 0.44*froude
		a.absorbEnd, a.duration = 0.14*froude, 0.48*froude
		a.air = 2 * math.Sqrt(2*a.height/gravity)
		if o.Duration > 0 {
			ground := o.Duration - a.air
			if ground < 0.2*froude {
				return nil, nil, fmt.Errorf("clip jump: -duration %.3g s leaves %.3g s on the ground around %.3g s in the air; raise -duration or lower -height", o.Duration, max(0, ground), a.air)
			}
			k := ground / (a.takeoff + a.duration)
			a.crouchEnd, a.takeoff, a.absorbEnd, a.duration = k*a.crouchEnd, k*a.takeoff, k*a.absorbEnd, k*a.duration
		}
	}
	return a, p, nil
}

// quantize puts the action's events on frames of fps, fixes its timeline in seconds and returns its length. A jump keeps whole frames in the air, so its height becomes that of the flight that lasts them.
func (a *action) quantize(fps float64) float64 {
	snap := func(t float64) float64 { return math.Round(t*fps) / fps }
	if a.kind == GaitAttack {
		a.duration = max(4, math.Round(a.duration*fps)) / fps
		hit := snap(0.52 * a.duration)
		for i := range a.keys {
			a.keys[i].t *= a.duration
		}
		a.keys[3].t = hit
		a.events = []GaitEvent{{Time: r6(hit), Name: "hit", Payload: a.sideName}}
		return a.duration
	}
	// The ground after landing is a.duration long until here; the crouch and push before takeoff are a.takeoff long.
	after := a.duration
	a.takeoff = max(2/fps, snap(a.takeoff))
	a.crouchEnd = min(a.crouchEnd, a.takeoff-1/fps)
	a.air = max(2, math.Round(a.air*fps)) / fps
	// The hips leave the ground rise above standing, on raised heels, and land at standing height on flat feet.
	a.v0 = (gravity*a.air*a.air/2 - a.rise) / a.air
	a.height = max(0, a.v0) * max(0, a.v0) / (2 * gravity)
	a.land = a.takeoff + a.air
	a.duration = a.land + max(2/fps, snap(after))
	a.absorbEnd = a.land + min(a.absorbEnd, a.duration-a.land-1/fps)
	// A one-footed landing sets the other foot down halfway through the absorb, still on a frame before the end.
	a.touch = a.land
	if a.lead >= 0 {
		a.touch = min(a.duration-1/fps, a.land+max(1/fps, snap((a.absorbEnd-a.land)/2)))
	}
	top := a.takeoff + a.air/2
	// Arms swing back in the crouch, up through the takeoff and forward to balance the landing; the body folds forward in the crouch and the landing.
	a.keys = []actionKey{
		{t: 0, elbow: restElbow},
		{t: a.crouchEnd, flex: -45, elbow: 25, lean: 28},
		{t: a.takeoff, flex: 120, abd: 12, elbow: 20, lean: 4, easeIn: true},
		{t: top, flex: 100, abd: 25, elbow: 20},
		{t: a.land, flex: 40, abd: 20, elbow: 30, lean: 10},
		{t: a.absorbEnd, flex: 25, abd: 10, elbow: 35, lean: 24},
		{t: a.duration, elbow: restElbow},
	}
	land := GaitEvent{Time: r6(a.land), Name: "land"}
	if a.lead >= 0 {
		land.Payload = a.sideName
	}
	a.events = []GaitEvent{{Time: r6(a.takeoff), Name: "takeoff"}, land}
	return a.duration
}

// report records the action's parameters in rep.
func (a *action) report(rep *GaitReport) {
	rep.Intensity = r6(a.intensity)
	rep.Events = a.events
	if a.kind == GaitAttack {
		rep.Side = a.sideName
		return
	}
	rep.Height, rep.Distance, rep.AirTime = r6(a.height), r6(a.distance), r6(a.air)
	rep.Land = "both"
	if a.lead >= 0 {
		rep.Land, rep.Side = "one", a.sideName
	}
}

// at returns the action's key at t: the keys either side eased into each other, scaled from standing by the intensity.
func (a *action) at(t float64) actionKey {
	k := a.keys[len(a.keys)-1]
	for i := 1; i < len(a.keys); i++ {
		if t > a.keys[i].t && i < len(a.keys)-1 {
			continue
		}
		p, n := a.keys[i-1], a.keys[i]
		x := 0.0
		if n.t > p.t {
			x = min(1, max(0, (t-p.t)/(n.t-p.t)))
		}
		w := ease(x)
		if n.easeIn {
			w = x * x
		}
		mix := func(u, v float64) float64 { return u + (v-u)*w }
		k = actionKey{t: t,
			flex: mix(p.flex, n.flex), abd: mix(p.abd, n.abd), sweep: mix(p.sweep, n.sweep), elbow: mix(p.elbow, n.elbow),
			oflex: mix(p.oflex, n.oflex), oabd: mix(p.oabd, n.oabd), oelbow: mix(p.oelbow, n.oelbow),
			yaw: mix(p.yaw, n.yaw), hipsYaw: mix(p.hipsYaw, n.hipsYaw), lean: mix(p.lean, n.lean), drop: mix(p.drop, n.drop), shift: mix(p.shift, n.shift)}
		break
	}
	deg := math.Pi / 180 * a.intensity
	return actionKey{t: t,
		flex: k.flex * deg, abd: k.abd * deg, sweep: k.sweep * deg, elbow: (restElbow + (k.elbow-restElbow)*a.intensity) * math.Pi / 180,
		oflex: k.oflex * deg, oabd: k.oabd * deg, oelbow: (restElbow + (k.oelbow-restElbow)*a.intensity) * math.Pi / 180,
		yaw: k.yaw * deg, hipsYaw: k.hipsYaw * deg, lean: k.lean * deg, drop: k.drop * a.S * a.intensity, shift: k.shift * a.S * a.intensity}
}

// pose returns the body and feet of the action at t, with the hips drop metres lower.
func (a *action) pose(g *gaitPose, t, drop float64) (bodyPose, [2]footPose) {
	k := a.at(t)
	var b bodyPose
	var feet [2]footPose
	hips0 := g.rp.restG[g.hips].Pos
	if a.kind == GaitJump {
		rise := smoothstep(math.Pi/6, 2*math.Pi/3, k.flex)
		b.shoulderRot = func(arm gaitArm) math3d.Quat {
			return rotY(-arm.side * 0.28 * rise).Mul(rotZ(arm.side * 0.18 * rise)).Mul(rotX(-0.45 * rise))
		}
	}
	b.armRot = func(arm gaitArm) math3d.Quat {
		if a.kind == GaitJump || arm.side == a.side {
			return rotY(arm.side * k.sweep).Mul(rotZ(arm.side * k.abd)).Mul(rotX(-k.flex))
		}
		return rotZ(arm.side * k.oabd).Mul(rotX(-k.oflex))
	}
	b.elbowOf = func(arm gaitArm) float64 {
		if a.kind == GaitJump || arm.side == a.side {
			return k.elbow
		}
		return k.oelbow
	}
	b.spine = rotY(0.5 * (k.hipsYaw + k.yaw)).Mul(rotX(0.6 * k.lean))
	b.chest = rotY(k.yaw).Mul(rotX(k.lean))
	b.neck = rotY(0.8 * k.yaw).Mul(rotX(0.8 * k.lean))
	b.head = rotY(0.6 * k.yaw).Mul(rotX(0.6 * k.lean))
	if a.kind == GaitAttack {
		b.hipsPos = hips0.Add(math3d.Vec3{Y: float32(-drop - k.drop), Z: float32(k.shift)})
		b.hipsRot = rotY(k.hipsYaw)
		for i, l := range g.legs {
			feet[i] = footPose{ankle: l.ankle, down: true, contact: l.ankle}
		}
		return b, feet
	}

	// Jump: the hips sink into the crouch, accelerate up as the heels rise, fly a ballistic arc, and sink into the landing before standing.
	var y, z float64
	var lift math3d.Vec3
	switch {
	case t <= a.crouchEnd:
		y = -a.crouch * ease(t/a.crouchEnd)
	case t <= a.takeoff:
		x := (t - a.crouchEnd) / (a.takeoff - a.crouchEnd)
		y = -a.crouch + (a.crouch+a.rise)*x*x
	case t < a.land:
		tau := t - a.takeoff
		y, z = a.rise+a.v0*tau-gravity*tau*tau/2, a.distance*tau/a.air
		// The feet rise with the hips but for the heels' lift, which they lose as they level out.
		lift = math3d.Vec3{Y: float32(y - a.rise*(1-tau/a.air)), Z: float32(z)}
	case t <= a.absorbEnd:
		x := (t - a.land) / (a.absorbEnd - a.land)
		y, z = -a.absorb*math.Sin(math.Pi/2*x), a.distance
	default:
		y, z = -a.absorb*(1-ease((t-a.absorbEnd)/(a.duration-a.absorbEnd))), a.distance
	}
	b.hipsPos = hips0.Add(math3d.Vec3{Y: float32(y - drop), Z: float32(z)})
	b.hipsRot = rotX(0.35 * k.lean)
	for i, l := range g.legs {
		f := footPose{down: true}
		// Each foot is off the ground for air seconds but for the trailing foot of a one-footed landing, which stays tucked over its landing spot until touch.
		end, span := a.land, a.air
		if a.lead >= 0 && i != a.lead {
			end, span = a.touch, a.touch-a.takeoff
		}
		switch {
		case t <= a.crouchEnd:
			f.ankle, f.contact = l.ankle, l.ankle
		case t <= a.takeoff:
			f.pitch = -a.push * ease((t-a.crouchEnd)/(a.takeoff-a.crouchEnd))
			f.ankle, f.contact, f.pivot = l.rolled(f.pitch, math3d.Vec3{})
		case t < end:
			// In the air the feet ride with the hips, tucked up, and level out from the push to land flat.
			tau := (t - a.takeoff) / span
			tuck := math3d.Vec3{Y: float32(a.tuck * math.Sin(math.Pi*tau))}
			f.down = false
			f.pitch = -a.push * (1 - ease(tau))
			ride := lift
			if t >= a.land {
				ride = math3d.Vec3{Z: float32(a.distance)}
			}
			f.ankle, _, _ = l.rolled(f.pitch, ride.Add(tuck))
		default:
			f.ankle = l.ankle.Add(math3d.Vec3{Z: float32(a.distance)})
			f.contact = f.ankle
		}
		feet[i] = f
	}
	return b, feet
}
