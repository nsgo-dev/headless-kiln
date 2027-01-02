package animclipedit

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

var degree = math.Pi / 180

var birdSides = [2]struct {
	p string
	s float64
}{{"Left", 1}, {"Right", -1}}

// tuckLegs folds the legs up and back under the body in flight.
func (c *creaturePose) tuckLegs(set map[int]quadDelta) {
	for _, sd := range birdSides {
		put(set, c.j(sd.p+"UpperLeg"), c.noseUp(30*degree), false)
		put(set, c.j(sd.p+"LowerLeg"), c.noseUp(-90*degree), false)
		put(set, c.j(sd.p+"Foot"), c.noseUp(-10*degree), false)
		put(set, c.j(sd.p+"Toe"), c.noseUp(50*degree), false)
	}
}

// pitchWings turns both wings nose up by rad against the body, after poseWing.
func (c *creaturePose) pitchWings(set map[int]quadDelta, rad float64) {
	if rad == 0 {
		return
	}
	for _, sd := range birdSides {
		if j := c.j(sd.p + "WingUpper"); j >= 0 {
			set[j] = quadDelta{c.noseUp(rad).Mul(set[j].q), false}
		}
	}
}

// poseWing poses the wing on side p: raised by lift above its rest, its forearm and hand swept back by fold degrees and 1.3 times as far, the hand pitched leading edge down by pitch and the trailing primary spread back by spread.
func (c *creaturePose) poseWing(set map[int]quadDelta, k int, lift, fold, pitch, spread float64) {
	p, s := birdSides[k].p, birdSides[k].s
	put(set, c.j(p+"WingUpper"), c.roll(s*lift), false)
	put(set, c.j(p+"WingLower"), c.Turn(s*fold), false)
	put(set, c.j(p+"WingHand"), c.Turn(s*1.3*fold).Mul(c.noseUp(-pitch)), false)
	put(set, c.j(p+"WingPrimary1"), c.Turn(-s*0.3*spread), false)
	put(set, c.j(p+"WingPrimary2"), c.Turn(s*spread), false)
	if w := c.wings[k]; w != nil {
		// The feathers of the hand fan out between those two.
		n := 0
		for _, q := range w.quills {
			if q.primary {
				n++
			}
		}
		for i, q := range w.quills[:n] {
			put(set, q.joint, c.Turn(s*spread*mixed(-.3, .7, float64(i)/float64(max(n-1, 1)))), false)
		}
	}
}

func (c *creaturePose) fanTail(set map[int]quadDelta, spread, pitch float64) {
	put(set, c.j("Tail"), c.noseUp(pitch), false)
	put(set, c.j("TailFeatherLeft"), c.Turn(-spread), false)
	put(set, c.j("TailFeatherRight"), c.Turn(spread), false)
}

// flapBird poses the bird at the share phi of a wingbeat and returns how far its body stands over its mean height. The wings sweep down over the downstroke spread and pronated, then up folded and supinated; the body rises as they push down.
func (c *creaturePose) flapBird(set map[int]quadDelta, phi float64) float64 {
	var lift, fold, pitch float64
	if phi < c.down {
		u := animcore.Ease(phi / c.down)
		lift = c.strokeUp - (c.strokeUp+c.strokeDown)*u
		pitch = 8 * degree * math.Sin(math.Pi*phi/c.down)
	} else {
		s := (phi - c.down) / (1 - c.down)
		lift = -c.strokeDown + (c.strokeUp+c.strokeDown)*animcore.Ease(s)
		fold = math.Sin(math.Pi * s)
		pitch = -6 * degree * fold
	}
	for k := range birdSides {
		c.poseWing(set, k, lift, 35*degree*fold, pitch, 15*degree*(1-fold))
	}
	c.pitchWings(set, c.level)
	c.fanTail(set, 12*degree, 3*degree*math.Cos(2*math.Pi*phi))
	c.tuckLegs(set)
	put(set, c.root, c.noseUp(2*degree*math.Cos(2*math.Pi*(phi-c.down))-c.level), true)
	return c.bounce * math.Cos(2*math.Pi*(phi-c.down))
}

// bird turns the bird's wings, tail, head and legs for t and returns where its hips go.
func (c *creaturePose) bird(set map[int]quadDelta, t, travel float64, rootPos math3d.Vec3) math3d.Vec3 {
	tau := t / c.T
	phi := animcore.Frac(tau)
	// The head holds level whatever the body does, as a bird's does.
	put(set, c.j("Head"), math3d.QuatIdentity(), true)
	switch c.gait {
	case CreatureFlap:
		rise := c.flapBird(set, phi)
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(rise)))
	case CreatureTakeOff:
		return rootPos.Add(c.takeOff(set, t))
	case CreatureLand:
		return rootPos.Add(c.land(set, t))
	case CreatureGlide:
		// Wings held out with a little dihedral, the hands and tail trimming against a slow roll of the body.
		roll := 2 * degree * math.Sin(2*math.Pi*tau)
		for k, sd := range birdSides {
			c.poseWing(set, k, 4*degree+1.5*degree*math.Sin(4*math.Pi*tau), 0, 2*degree*math.Sin(6*math.Pi*tau+sd.s*0.8), 10*degree)
		}
		c.pitchWings(set, c.level)
		c.fanTail(set, 15*degree, 2*degree*math.Sin(2*math.Pi*tau+1))
		put(set, c.j("Tail"), c.roll(-1.5*roll).Mul(c.noseUp(2*degree*math.Sin(2*math.Pi*tau+1))), false)
		c.tuckLegs(set)
		put(set, c.root, c.roll(roll), true)
		if c.level > 0 {
			put(set, c.root, c.roll(roll).Mul(c.noseUp(-c.level)), true)
		}
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(c.bounce * math.Sin(2*math.Pi*tau))))
	case CreatureHop:
		// Both feet push off together; the body crouches over the stance, flies a parabola and lands, the wings flicking open in the air.
		rise := 0.0
		if phi < c.duty {
			rise = -c.bounce * math.Sin(math.Pi*phi/c.duty)
		} else {
			u := (phi - c.duty) / (1 - c.duty)
			rise = 4 * c.stepH * u * (1 - u)
			for k := range birdSides {
				c.poseWing(set, k, 12*degree*math.Sin(math.Pi*u), 0, 0, 0)
			}
		}
		put(set, c.root, c.noseUp(rise/c.stepH*4*degree), true)
		c.fanTail(set, 8*degree*max(0, rise/c.stepH), 0)
		return rootPos.Add(c.fwd.Scale(float32(travel))).Add(c.up.Scale(float32(rise - c.drop)))
	}
	// Idle: two breaths lift the chest and settle the wings, the head turns in quick glances and holds, and the tail flicks once.
	breath := (1 - math.Cos(4*math.Pi*tau)) / 2
	put(set, c.j("Chest"), c.noseUp(1.5*degree*breath), false)
	for _, sd := range birdSides {
		put(set, c.j(sd.p+"WingUpper"), c.roll(sd.s*1.5*degree*breath), false)
	}
	glances := []struct{ at, yaw float64 }{{0.2, 25}, {0.45, -20}, {0.7, 10}, {0.95, 0}}
	yaw, prev := 0.0, 0.0
	for _, g := range glances {
		yaw += (g.yaw - prev) * animcore.Ease(min(1, max(0, (phi-(g.at-0.05))/0.05)))
		prev = g.yaw
	}
	put(set, c.j("Head"), c.Turn(yaw*degree), true)
	flick := math.Exp(-math.Pow((phi-0.6)/0.03, 2))
	c.fanTail(set, 6*degree*flick, 8*degree*flick)
	return rootPos.Add(c.up.Scale(float32(-c.bounce*breath - c.drop)))
}

// departure is the course of a take-off, or of a landing, which runs it backwards: ground seconds with the feet down, crouch of them going down, and air seconds of whole wingbeats.
type departure struct {
	ground, crouch, air float64
	// deep is how far the hips sink, push how far out from their rest the legs carry them, and far and high where the bird is from its perch when it flies.
	deep, push, far, high float64
	// steep is how far the body turns up to leave the ground and to brake.
	steep float64
}

// depart plans the take-off or landing of a bird whose hips stand height over its feet and returns how long it takes.
func (c *creaturePose) depart(height, fps float64, rep *CreatureReport) float64 {
	d := &c.leave
	frames := func(seconds float64) float64 { return max(3, math.Round(seconds*fps)) / fps }
	slow := math.Sqrt(c.size / .5)
	d.crouch = frames(.2 * slow)
	d.ground = d.crouch + frames(.1*slow)
	d.air = 4 * c.T
	d.deep = .18 * height
	slope := c.level + 15*degree
	d.steep = max(0, 62*degree-slope)
	if c.gait == CreatureLand {
		d.ground = frames(.5 * slow)
		d.crouch = frames(.16 * slow)
		d.steep = max(0, 70*degree-slope)
	}
	// The feet stay down for as long as the legs reach.
	for d.push = .5 * height; d.push > 0; d.push -= .02 * height {
		far := false
		hips := c.launch()
		for _, l := range c.legs {
			ankle := c.ankle(l, quadFoot{contact: l.contact})
			for _, back := range []float32{1, -1} {
				to := c.fwd.Scale(hips.X * back).Add(c.up.Scale(hips.Y))
				far = far || float64(ankle.Sub(c.rp.RestG[l.upper].Pos.Add(to)).Len()) > .97*l.reach
			}
		}
		if !far {
			break
		}
	}
	d.push = max(d.push, 0)
	d.far = .55 * c.v * d.air
	d.high = .45 * c.size
	rep.Travel, rep.Climb = animcore.R6(d.far), animcore.R6(d.high)
	if c.inPlace {
		d.far, d.high = 0, 0
	}
	return d.ground + d.air
}

// launch is where the legs at full stretch carry the hips, X ahead and Y up.
func (c *creaturePose) launch() math3d.Vec3 {
	return math3d.Vec3{X: float32(.6 * c.leave.push), Y: float32(.8 * c.leave.push)}
}

// hermite goes from a to b in the time u takes from 0 to 1, leaving at the slope va and arriving at vb.
func hermite(a, va, b, vb, u float64) float64 {
	u2, u3 := u*u, u*u*u
	return (2*u3-3*u2+1)*a + (u3-2*u2+u)*va + (3*u2-2*u3)*b + (u3-u2)*vb
}

func ramp(t, from, to float64) float64 { return animcore.Ease(min(1, max(0, (t-from)/(to-from)))) }

// takeOff crouches, opens the wings, springs off both feet and climbs over whole wingbeats into the first pose of the flap.
func (c *creaturePose) takeOff(set map[int]quadDelta, t float64) math3d.Vec3 {
	d := &c.leave
	hips := c.launch()
	hx, hy := float64(hips.X), float64(hips.Y)
	tp := d.ground - d.crouch
	if t < d.ground-1e-9 {
		c.flapBird(set, 0)
		down, up := ramp(t, 0, d.crouch), 0.0
		if t > d.crouch {
			up = (t - d.crouch) / tp
			up *= up
		}
		pitch := mixed(-10*degree*down, d.steep, up)
		open := ramp(t, .45*d.crouch, d.ground)
		for k := range birdSides {
			c.poseWing(set, k, c.strokeUp*open, 0, 0, 15*degree*open)
		}
		c.pitchWings(set, (.5*d.steep-pitch)*open)
		c.fanTail(set, 12*degree*open, -6*degree*down*(1-up))
		put(set, c.root, c.noseUp(pitch), true)
		return c.fwd.Scale(float32(hx * up)).Add(c.up.Scale(float32(mixed(-d.deep*down, hy, up) - c.drop)))
	}
	u := (t - d.ground) / d.air
	rise := c.flapBird(set, animcore.Frac((t-d.ground)/c.T+1e-9))
	settle := ramp(u, 0, 1)
	c.attitude(set, mixed(d.steep, -c.level, settle), .5*d.steep*(1-settle))
	// The climb starts at the speed the push gave it and ends in level flight.
	v := c.v
	if c.inPlace {
		v = 0
	}
	x := hermite(hx, 2*hx/tp*d.air, d.far, v*d.air, u)
	y := hermite(hy, 2*(hy+d.deep)/tp*d.air, d.high, 0, u)
	return c.fwd.Scale(float32(x)).Add(c.up.Scale(float32(y + rise*ramp(u, 0, .3) - c.drop*(1-ramp(u, 0, .3)))))
}

// attitude turns the body nose up by pitch and keeps the wings at wing over the level, on top of the flap's own sway.
func (c *creaturePose) attitude(set map[int]quadDelta, pitch, wing float64) {
	c.pitchWings(set, wing-pitch-c.level)
	set[c.root] = quadDelta{c.noseUp(pitch + c.level).Mul(set[c.root].q), true}
}

// land flies the last wingbeats down to the perch, the body turning up to brake and the legs reaching forward, takes the weight on the legs and folds the wings into the first pose of the idle.
func (c *creaturePose) land(set map[int]quadDelta, t float64) math3d.Vec3 {
	d := &c.leave
	hips := c.launch()
	hx, hy := float64(hips.X), float64(hips.Y)
	const arrive = .12
	if t < d.air-1e-9 {
		u := t / d.air
		rise := c.flapBird(set, animcore.Frac(t/c.T+1e-9))
		brake := ramp(u, .05, .65) * (1 - .5*ramp(u, .7, 1))
		c.attitude(set, mixed(-c.level, d.steep, brake), .8*d.steep*brake)
		c.fanTail(set, mixed(12, 25, brake)*degree, mixed(3*math.Cos(2*math.Pi*t/c.T), -8, brake)*degree)
		v := c.v
		if c.inPlace {
			v = 0
		}
		x := hermite(0, v*d.air, d.far-hx, arrive*v*d.air, u)
		y := hermite(d.high, 0, hy, -2*(hy+d.deep)/d.crouch*d.air, u)
		return c.fwd.Scale(float32(x)).Add(c.up.Scale(float32(y + rise*(1-ramp(u, .7, 1)) - c.drop*ramp(u, .7, 1))))
	}
	s := t - d.air
	c.flapBird(set, 0)
	open := 1 - ramp(s, .1*d.ground, .75*d.ground)
	pitch := .5 * d.steep * (1 - ramp(s, 0, .7*d.ground))
	for k := range birdSides {
		c.poseWing(set, k, c.strokeUp*open, 0, 0, 15*degree*open)
	}
	c.pitchWings(set, (.4*d.steep-pitch)*open)
	c.fanTail(set, 25*degree*open, -8*degree*open)
	put(set, c.root, c.noseUp(pitch), true)
	// The legs give under the weight and straighten again.
	y := 0.0
	if s < d.crouch {
		k := s / d.crouch
		y = mixed(hy, -d.deep, k*(2-k))
	} else {
		y = -d.deep * (1 - ramp(s, d.crouch, d.ground))
	}
	x := d.far - hx*(1-ramp(s, 0, .6*d.ground))
	return c.fwd.Scale(float32(x)).Add(c.up.Scale(float32(y - c.drop)))
}

// grounded is whether the feet of a bird taking off or landing are down at t, and tucked how far its legs are drawn up.
func (c *creaturePose) grounded(t float64) (down bool, tucked float64) {
	d := &c.leave
	if c.gait == CreatureTakeOff {
		return t < d.ground-1e-9, ramp(t, d.ground, d.ground+.45*d.air)
	}
	return t > d.air-1e-9, 1 - ramp(t, .35*d.air, .85*d.air)
}

// standing puts the feet of a bird taking off or landing where they stand at t, and has them hang below the hips, moved by gone from their rest, while it is in the air.
func (c *creaturePose) standing(feet []quadFoot, t float64, gone math3d.Vec3) {
	down, _ := c.grounded(t)
	hips := c.launch()
	at := c.fwd.Scale(hips.X)
	perch := math3d.Vec3{}
	if c.gait == CreatureLand {
		perch = c.fwd.Scale(float32(c.leave.far))
		at = perch.Sub(at)
	}
	at = at.Add(c.up.Scale(hips.Y - float32(c.drop)))
	for i := range feet {
		feet[i].contact = feet[i].contact.Add(perch)
		if !down {
			feet[i].contact = feet[i].contact.Add(gone.Sub(at))
			feet[i].down = false
		}
	}
}

// closedAt is how far the wings of a bird that can fold them are closed at t.
func (c *creaturePose) closedAt(t float64) float64 {
	d := &c.leave
	switch c.gait {
	case CreatureIdle:
		return 1
	case CreatureHop:
		if phi := animcore.Frac(t / c.T); phi > c.duty {
			return 1 - .3*math.Sin(math.Pi*(phi-c.duty)/(1-c.duty))
		}
		return 1
	case CreatureTakeOff:
		return 1 - ramp(t, .3*d.crouch, d.ground)
	case CreatureLand:
		return ramp(t, d.air+.1*d.ground, d.air+d.ground)
	}
	return 0
}

// beating returns how long the bird has beaten its wings at t, and whether it does.
func (c *creaturePose) beating(t float64) (float64, bool) {
	switch c.gait {
	case CreatureFlap:
		return t, true
	case CreatureTakeOff:
		return t - c.leave.ground, t > c.leave.ground-1e-9
	case CreatureLand:
		return t, t < c.leave.air-1e-9
	}
	return 0, false
}

// solvePose stands local on feet and folds the wings of a bird that can, the parts of its pose that depend on the rest of it.
func (c *creaturePose) solvePose(local []math3d.Transform, feet []quadFoot, t float64) {
	if c.gait == CreatureTakeOff || c.gait == CreatureLand {
		_, tucked := c.grounded(t)
		legs := map[int]math3d.Quat{}
		for _, l := range c.legs {
			for _, j := range []int{l.upper, l.lower, l.foot} {
				legs[j] = local[j].Rot
			}
		}
		c.SolveLegs(local, feet)
		for j, r := range legs {
			local[j].Rot = local[j].Rot.Slerp(r, float32(tucked)).Norm()
		}
		for _, sd := range birdSides {
			if j := c.j(sd.p + "Toe"); j >= 0 {
				local[j].Rot = c.rp.RestLocal[j].Rot.Slerp(local[j].Rot, float32(tucked)).Norm()
			}
		}
	} else {
		c.SolveLegs(local, feet)
	}
	c.foldWings(local, c.closedAt(t))
}
