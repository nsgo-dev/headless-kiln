package rig2danim

import (
	"errors"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// Easings of a key's segment, from the key before it: smooth eases in and out along a half cosine, in starts slow and leaves at speed, out arrives at speed and settles.
const (
	smooth = iota
	easeIn
	easeOut
)

// key is a value at a time in a one-shot's own seconds, reached from the key before it with an easing.
type key struct {
	t, v float64
	ease int
}

// curve is the value at t of keys in time order, held before the first and after the last.
func curve(t float64, keys ...key) float64 {
	if t <= keys[0].t {
		return keys[0].v
	}
	for i := 1; i < len(keys); i++ {
		a, b := keys[i-1], keys[i]
		if t > b.t {
			continue
		}
		if b.t <= a.t {
			return b.v
		}
		x := (t - a.t) / (b.t - a.t)
		switch b.ease {
		case easeIn:
			x = 1 - math.Cos(x*math.Pi/2)
		case easeOut:
			x = math.Sin(x * math.Pi / 2)
		default:
			x = animcore.Ease(x)
		}
		return a.v + (b.v-a.v)*x
	}
	return keys[len(keys)-1].v
}

// k is a key with the smooth easing, kin and kout with ease-in and ease-out.
func k(t, v float64) key    { return key{t, v, smooth} }
func kin(t, v float64) key  { return key{t, v, easeIn} }
func kout(t, v float64) key { return key{t, v, easeOut} }

// frames snaps a one-shot's phase boundaries, in time order, to frames, each at least a frame after the one before, so its events and phases land on the keys.
func (g *gen) frames(ts ...float64) []float64 {
	fps := float64(g.o.FPS)
	out := make([]float64, len(ts))
	last := 0
	for i, t := range ts {
		f := max(last+1, int(math.Round(t*fps)))
		out[i], last = float64(f)/fps, f
	}
	return out
}

// planted keeps both feet flat where the setup pose has them.
func planted() [2]foot { return [2]foot{{down: true}, {down: true}} }

// footLen is a leg's foot length, 0 without a foot bone.
func (l leg) footLen() float64 {
	if l.End < 0 {
		return 0
	}
	return dist(l.ankle, l.toe)
}

// footC is a leg's foot from ankle to toe in the character's frame.
func (g *gen) footC(l leg) rig2d.Vec { return rig2d.Vec{g.f * l.footVec[0], l.footVec[1]} }

// onToe is where the ankle is, from its setup place in the character's frame, when the foot stands on its toe moved x forward of its setup place and pitched pitch toe up (negative, heel raised).
func (g *gen) onToe(l leg, x, pitch float64) rig2d.Vec {
	fv := g.footC(l)
	rx, ry := rot(fv[0], fv[1], -pitch)
	return rig2d.Vec{fv[0] + x - rx, fv[1] - ry}
}

// idle is a breath with the weight easing forward and back over the planted feet, the chest lifting and the arms and head drifting a little behind it.
func (g *gen) idle() *clip {
	fps := float64(g.o.FPS)
	T := float64(max(2, int(math.Round(2.4*g.ts*fps)))) / fps
	S, e := g.S, g.e
	at := func(t float64) params {
		s := t / T
		b := math.Sin(2 * math.Pi * s)
		lag := math.Sin(2 * math.Pi * (s - 0.12))
		p := params{
			hipX:   0.012 * S * e * math.Sin(2*math.Pi*(s+0.1)),
			hipY:   0.02*S + 0.012*S*e*math.Cos(2*math.Pi*s),
			lean:   -deg(1.6) * e * b,
			squash: 1 + 0.022*e*b,
			head:   deg(2)*e*lag + deg(0.8)*e*b,
			feet:   planted(),
		}
		for i := range 2 {
			ph := s - 0.2 - 0.05*float64(i)
			p.arms[i] = arm{swing: deg(3) * e * math.Sin(2*math.Pi*ph), bend: deg(8) + deg(4)*e*math.Sin(2*math.Pi*(ph+0.04))}
		}
		return p
	}
	return &clip{duration: T, loop: true, at: at, reach: 0.99}
}

// cycleGait is the shape of a walk or run seen from the side, on legs S metres long: lengths in metres, angles in radians and the foot roll's times as shares of the contact, or for liftPeak of the swing.
type cycleGait struct {
	duty, reach, stride, cadence, stepH, bounce, arm, elbow, elbowSwing, lean float64
	heel, toe, heelEnd, toeStart, liftPeak                                    float64
}

// cycleShape is the 2D walk's or run's own shape. The 3D gait of package animcore plans its hips and swinging legs moment by moment, which a cycle's cosines do not, so its longer strides and straighter legs do not suit this one.
func cycleShape(run bool, S float64) cycleGait {
	deg := math.Pi / 180
	if run {
		return cycleGait{duty: 0.38, reach: 0.97, stride: 1.9 * S, cadence: 165, stepH: 0.22 * S, bounce: 0.04 * S,
			arm: 32 * deg, elbow: 80 * deg, elbowSwing: 10 * deg, lean: 10 * deg,
			heel: 10 * deg, toe: 40 * deg, heelEnd: 0.2, toeStart: 0.35, liftPeak: 0.4}
	}
	return cycleGait{duty: 0.6, reach: 0.985, stride: 1.3 * S, cadence: 110, stepH: 0.08 * S, bounce: 0.02 * S,
		arm: 18 * deg, elbow: 10 * deg, elbowSwing: 12 * deg, lean: 3 * deg,
		heel: 15 * deg, toe: 30 * deg, heelEnd: 0.18, toeStart: 0.55, liftPeak: 0.4}
}

// cycle is a walk or run: two steps a cycle, each foot planted for the gait's duty share and still on the ground while it is (the ground moving back under it at the clip's ground speed), rolling heel to toe on a foot bone; the swinging foot travels in an arc, lifting by the step height early in the swing. The hips bob twice a cycle, lowest just after a walk's contact and at a run's mid-stance, where the body squashes; the arms swing against the legs a beat behind them.
func (g *gen) cycle(kind string) (*clip, error) {
	r := g.r
	if !r.hasLegs || !g.legs[0].ok || !g.legs[1].ok {
		return nil, errors.New(kind + " needs both legs' upper and lower bones; name them, or map them with roles in the skeleton file")
	}
	run := kind == Run
	gp := cycleShape(run, 0.9)
	S, e, px := g.S, g.e, g.S/0.9
	// A side view shows every step's length, which reads long at a body's own stride: 2D steps are a sixth shorter.
	stride := gp.stride * px * 0.85
	if g.o.Stride > 0 {
		stride = g.o.Stride
	}
	// 2D animation reads its motion at a glance: a body's own bounce and arm swing, right for one seen in depth, are doubled and half again.
	bounce := 2 * gp.bounce * px * e
	if run {
		// A run's flight shows in its rise between steps.
		bounce *= 1.5
	}
	if g.o.Bounce > 0 {
		bounce = g.o.Bounce
	}
	stepH := gp.stepH * px * (0.6 + 0.4*e)
	if run {
		// A run's knee drives up in front: the swing lifts higher than a body's own.
		stepH *= 1.3
	}
	fps := float64(g.o.FPS)
	cadence := gp.cadence * g.o.Speed
	frames := max(4, int(math.Round(120/cadence*fps)))
	T := float64(frames) / fps
	cadence = 120 / T
	duty := gp.duty
	half := stride * duty / 2
	heel, toe := gp.heel, gp.toe
	for _, l := range g.legs {
		if fl := l.footLen(); fl > 0 {
			lim := math.Asin(min(1, animcore.MaxRollLift*S/fl))
			heel, toe = min(heel, lim), min(toe, lim)
		} else {
			heel, toe = 0, 0
		}
	}
	lift := func(s float64) float64 {
		return stepH * (1 - math.Cos(2*math.Pi*math.Pow(s, math.Log(0.5)/math.Log(gp.liftPeak)))) / 2
	}
	footAt := func(l leg, ph float64) foot {
		if ph < duty {
			sp := ph / duty
			x := half * (1 - 2*sp)
			ft := foot{down: true, ankle: rig2d.Vec{x, 0}, contact: rig2d.Vec{x, 0}}
			switch {
			case sp < gp.heelEnd:
				ft.pitch = heel * (1 - animcore.Ease(sp/gp.heelEnd))
			case sp >= gp.toeStart && l.End >= 0:
				ft.pitch = -toe * animcore.Ease((sp-gp.toeStart)/(1-gp.toeStart))
				ft.toe = true
				ft.ankle = g.onToe(l, x, ft.pitch)
			}
			return ft
		}
		s := (ph - duty) / (1 - duty)
		from := rig2d.Vec{-half, 0}
		if l.End >= 0 {
			from = g.onToe(l, -half, -toe)
		}
		to := rig2d.Vec{half, 0}
		m := animcore.SmoothCycle(s)
		return foot{
			ankle: rig2d.Vec{from[0] + (to[0]-from[0])*m, from[1] + (to[1]-from[1])*m - lift(s)},
			pitch: -toe + (heel+toe)*animcore.Ease(s),
		}
	}
	armA := gp.arm * 1.5 * e
	lean := gp.lean * 1.3 * e
	at := func(t float64) params {
		s := t / T
		p := params{lean: lean, squash: 1}
		if run {
			c := math.Cos(4 * math.Pi * (s - duty/2))
			p.hipY = bounce / 2 * c
			p.squash = 1 - 0.05*e*c
			p.lean += deg(1.5) * e * c
			p.head = -0.5*p.lean + deg(2.5)*e*math.Cos(4*math.Pi*(s-duty/2-0.08))
		} else {
			c := math.Cos(4 * math.Pi * (s - 0.1))
			p.hipY = bounce / 2 * c
			p.squash = 1 - 0.015*e*c
			p.lean += deg(1) * e * c
			p.head = -0.6*p.lean + deg(2)*e*math.Cos(4*math.Pi*(s-0.2))
		}
		for i, l := range g.legs {
			p.feet[i] = footAt(l, animcore.Frac(s-0.5*float64(i)))
		}
		for i := range 2 {
			// The left arm swings with the right leg, a beat behind it.
			sw := -armA * math.Cos(2*math.Pi*(s-0.5*float64(i)-0.06))
			fwd := 0.5 + 0.5*sw/max(armA, 1e-9)
			p.arms[i] = arm{swing: sw, bend: gp.elbow + gp.elbowSwing*e*fwd, wrist: deg(8) * e * math.Cos(2*math.Pi*(s-0.5*float64(i)-0.16))}
		}
		return p
	}
	c := &clip{duration: T, loop: true, at: at, reach: gp.reach}
	c.events = []rig2d.Event{{Time: 0, Name: "footstep", Payload: "left"}, {Time: T / 2, Name: "footstep", Payload: "right"}}
	c.rep.Stride, c.rep.Cadence, c.rep.GroundSpeed = r6(stride), r6(cadence), r6(stride/T)
	return c, nil
}

// jump crouches, springs up off its toes with the arms thrown up, tucks its legs in the air, lands and absorbs the landing, the body squashing in the crouch and the landing and stretching at takeoff.
func (g *gen) jump() (*clip, error) {
	if !g.r.hasLegs || !g.legs[0].ok || !g.legs[1].ok {
		return nil, errors.New("jump needs both legs' upper and lower bones; name them, or map them with roles in the skeleton file")
	}
	S, e, ts := g.S, g.e, g.ts
	ft := g.frames(0.24*ts, 0.34*ts, 0.8*ts, 0.9*ts, 1.26*ts)
	tA, tT, tL, tC, tEnd := ft[0], ft[1], ft[2], ft[3], ft[4]
	air := tL - tT
	push := deg(35)
	fl := min(g.legs[0].footLen(), g.legs[1].footLen())
	rise := 0.85 * fl * math.Sin(push)
	crouch := 0.2 * S * min(e, 1.5)
	H := 0.55 * S * e
	hipAir := func(u float64) float64 {
		// A parabola from takeoff to touchdown, its top H above standing.
		y0 := -rise
		c := H + y0/2
		return y0*(1-u) - 4*c*u*(1-u)
	}
	hipY := func(t float64) float64 {
		switch {
		case t < tT:
			return curve(t, k(0, 0), k(tA, crouch), kin(tT, -rise))
		case t < tL:
			return hipAir((t - tT) / air)
		}
		return curve(t, k(tL, 0), kout(tC, 0.22*S*min(e, 1.5)), k(tEnd, 0))
	}
	at := func(t float64) params {
		p := params{hipY: hipY(t)}
		p.lean = curve(t, k(0, 0), k(tA, deg(24)*e), kin(tT, deg(-6)*e), k(tT+0.35*air, 0), k(tL-0.04*ts, deg(6)*e), kout(tC, deg(22)*e), k(tC+0.14*ts, deg(-2)*e), k(tEnd, 0))
		p.head = -0.5*p.lean + curve(t, k(0, 0), k(tA, deg(6)), k(tT, deg(-14)*e), k(tT+0.5*air, 0), k(tC, deg(8)), k(tEnd, 0))
		p.squash = curve(t, k(0, 1), k(tA, 1-0.12*e), kin(tT, 1+0.12*e), k(tT+0.4*air, 1), k(tL, 1+0.04*e), kout(tC, 1-0.14*e), k(tC+0.12*ts, 1+0.03*e), k(tEnd, 1))
		for i := range 2 {
			d := 0.025 * ts * float64(i)
			p.arms[i] = arm{
				swing: curve(t-d, k(0, 0), k(tA, deg(-55)*e), kin(tT, deg(150)), k(tT+0.5*air, deg(75)), k(tL, deg(30)), kout(tC, deg(45)), k(tEnd-0.05*ts, 0)),
				bend:  curve(t-d, k(0, 0), k(tA, deg(18)), k(tT, deg(8)), k(tT+0.5*air, deg(35)), k(tL, deg(20)), k(tC, deg(30)), k(tEnd-0.05*ts, 0)),
			}
		}
		for i, l := range g.legs {
			switch {
			case t < tA:
				p.feet[i] = foot{down: true}
			case t < tT:
				pitch := -push * animcore.Ease((t-tA)/(tT-tA))
				p.feet[i] = foot{down: true, toe: true, pitch: pitch, ankle: g.onToe(l, 0, pitch)}
				if l.End < 0 {
					p.feet[i] = foot{down: true}
				}
			case t < tL:
				u := (t - tT) / air
				tuck := 0.3 * S * min(e, 1.5) * math.Pow(math.Sin(math.Pi*u), 1.3)
				start := g.onToe(l, 0, -push)
				w := 1 - animcore.Ease(min(u/0.25, 1))
				ax := start[0]*w - 0.04*S*math.Sin(math.Pi*u)*float64(1-2*i)
				ay := (start[1]-hipAir(0))*w + p.hipY - tuck
				p.feet[i] = foot{ankle: rig2d.Vec{ax, min(ay, 0)}, pitch: curve(u, k(0, -push), k(0.5, deg(-10)), k(0.85, deg(10)), k(1, 0))}
			default:
				p.feet[i] = foot{down: true}
			}
		}
		return p
	}
	c := &clip{duration: tEnd, at: at}
	c.events = []rig2d.Event{{Time: tT, Name: "takeoff"}, {Time: tL, Name: "land"}}
	c.phases = []Phase{{"anticipation", 0, tA}, {"takeoff", tA, tT}, {"airborne", tT, tL}, {"land", tL, tEnd}}
	return c, nil
}

// attack winds the front arm (the left, else the right) up behind the head with the body leaning back, chops it forward and down as the body lunges after it, follows through and recovers; the hit lands mid-swing.
func (g *gen) attack() (*clip, error) {
	r := g.r
	if !r.hasArms {
		return nil, errors.New("attack needs an upper arm bone; name it, or map it with roles in the skeleton file")
	}
	front := 0
	if r.Arms[0].Upper < 0 {
		front = 1
	}
	S, e, ts := g.S, g.e, g.ts
	ft := g.frames(0.3*ts, 0.34*ts, 0.385*ts, 0.43*ts, 0.58*ts, 1.0*ts)
	tW, tH, mid, tS, tF, tEnd := ft[0], ft[1], ft[2], ft[3], ft[4], ft[5]
	at := func(t float64) params {
		p := params{feet: planted()}
		p.hipX = S * curve(t, k(0, 0), k(tW, -0.05*e), k(tH, -0.055*e), kin(tS, 0.07*e), kout(tF, 0.09*e), k(tEnd, 0))
		p.hipY = S * curve(t, k(0, 0), k(tW, 0.04*e), kin(tS, 0.1*e), kout(tF, 0.12*e), k(tEnd, 0))
		p.lean = curve(t, k(0, 0), k(tW, deg(-14)*e), k(tH, deg(-15)*e), kin(tS, deg(16)*e), kout(tF, deg(22)*e), k(tEnd, 0))
		p.head = -0.45*p.lean + curve(t, k(0, 0), k(tW, deg(-4)), k(tS, deg(6)), k(tEnd, 0))
		p.squash = curve(t, k(0, 1), k(tW, 1-0.07*e), k(tH, 1+0.03*e), kin(tS, 1+0.08*e), kout(tF, 1-0.05*e), k(tEnd, 1))
		p.arms[front] = arm{
			swing: curve(t, k(0, 0), k(tW, deg(205)), k(tH, deg(200)), kin(mid, deg(118)), kout(tS, deg(35)), k(tF, deg(22)), k(tEnd, 0)),
			bend:  curve(t, k(0, 0), k(tW, deg(85)), k(tH, deg(80)), kin(mid, deg(30)), kout(tS, deg(4)), k(tF, deg(12)), k(tEnd, 0)),
			wrist: curve(t, k(0, 0), k(tW, deg(-30)), kin(mid, deg(10)), kout(tS, deg(28)), k(tF, deg(10)), k(tEnd, 0)),
		}
		p.arms[1-front] = arm{
			swing: curve(t, k(0, 0), k(tW, deg(40)*e), kin(tS, deg(-28)*e), k(tF, deg(-20)*e), k(tEnd, 0)),
			bend:  curve(t, k(0, 0), k(tW, deg(35)), k(tS, deg(20)), k(tEnd, 0)),
		}
		return p
	}
	c := &clip{duration: tEnd, at: at}
	c.events = []rig2d.Event{{Time: mid, Name: "hit"}}
	c.phases = []Phase{{"anticipation", 0, tH}, {"strike", tH, tS}, {"follow-through", tS, tF}, {"recover", tF, tEnd}}
	return c, nil
}

// impact is a blow's push over time: a snap to full, a slower recovery past rest and a settle.
func impact(t, ts float64) float64 {
	return curve(t, k(0, 0), kout(0.05*ts, 1), k(0.15*ts, 0.7), k(0.27*ts, -0.12), k(0.37*ts, 0.04), k(0.45*ts, 0))
}

// hit snaps the body back from a blow from the front, the head whipping after it and the arms flung forward, and recovers past standing.
func (g *gen) hit() *clip {
	S, e, ts := g.S, g.e, g.ts
	at := func(t float64) params {
		h, hl := impact(t, ts), impact(t-0.035*ts, ts)
		p := params{feet: planted(), hipX: -0.08 * S * e * h, hipY: 0.05 * S * e * max(h, 0), lean: deg(-22) * e * h, head: deg(-16) * e * hl, squash: 1 - 0.1*e*h}
		for i := range 2 {
			p.arms[i] = arm{swing: deg(30) * e * impact(t-0.05*ts-0.02*ts*float64(i), ts), bend: deg(25) * e * max(hl, 0)}
		}
		return p
	}
	ft := g.frames(0.05*ts, 0.55*ts)
	c := &clip{duration: ft[1], at: at}
	c.events = []rig2d.Event{{Time: 0, Name: "hit"}}
	c.phases = []Phase{{"impact", 0, ft[0]}, {"recover", ft[0], ft[1]}}
	return c
}

// death takes a blow, buckles at the knees with the head dropping, topples back and lands on its back, bouncing once; the feet stay planted until the body tips past them, then the legs go limp.
func (g *gen) death() *clip {
	S, e, ts := g.S, g.e, g.ts
	ground := 0.0
	n := 0.0
	for _, l := range g.legs {
		if l.ok {
			ground += l.ankle[1]
			n++
		}
	}
	lie := 0.86 * S
	if n > 0 {
		lie = ground/n - g.bones[g.r.Hips].Head[1] - 0.14*S
	}
	ft := g.frames(0.08*ts, 0.42*ts, 0.95*ts, 1.6*ts)
	tI, tB, tF, tEnd := ft[0], ft[1], ft[2], ft[3]
	at := func(t float64) params {
		p := params{}
		p.hipX = S * curve(t, k(0, 0), kout(0.06*ts, -0.07*e), k(tB, -0.02), kin(tF, -0.32), k(tF+0.1*ts, -0.34), k(tEnd, -0.34))
		p.hipY = curve(t, k(0, 0), kout(0.06*ts, 0.04*S), k(tB, 0.3*S), kin(tF, lie), kout(tF+0.08*ts, lie-0.05*S), k(tF+0.18*ts, lie), k(tEnd, lie))
		p.hipRot = curve(t, k(0, 0), k(tB, deg(-6)), kin(tF, deg(-90)), kout(tF+0.08*ts, deg(-86)), k(tF+0.18*ts, deg(-90)), k(tEnd, deg(-90)))
		p.lean = curve(t, k(0, 0), kout(0.06*ts, deg(-18)*e), k(tB, deg(20)*e), k(tF, deg(-8)), kout(tF+0.08*ts, deg(6)), k(tF+0.25*ts, 0), k(tEnd, 0))
		p.head = curve(t, k(0, 0), kout(tI, deg(-18)*e), k(tB, deg(26)), k(tF, deg(-12)), kout(tF+0.08*ts, deg(14)), k(tF+0.3*ts, deg(8)), k(tEnd, deg(8)))
		p.squash = curve(t, k(0, 1), kout(0.06*ts, 1-0.07*e), k(tB, 0.96), k(tF, 1), kout(tF+0.04*ts, 1-0.1*e), k(tF+0.15*ts, 1.02), k(tF+0.25*ts, 1), k(tEnd, 1))
		for i := range 2 {
			d := 0.03 * ts * float64(i)
			p.arms[i] = arm{
				swing: curve(t-d, k(0, 0), kout(tI, deg(30)*e), k(tB, deg(8)), k(tF-0.1*ts, deg(-45)), kout(tF+0.05*ts, deg(25)), k(tF+0.2*ts, deg(18-10*float64(i))), k(tEnd, deg(18-10*float64(i)))),
				bend:  curve(t-d, k(0, 0), k(tI, deg(25)), k(tB, deg(15)), k(tF, deg(40)), k(tF+0.2*ts, deg(25)), k(tEnd, deg(25))),
			}
		}
		p.free = curve(t, k(0, 0), k(tB+0.03*ts, 0), k(0.8*ts, 1), k(tEnd, 1))
		for i := range 2 {
			p.feet[i] = foot{down: p.free == 0}
			p.legSwing[i] = curve(t, k(tB, deg(10)), k(tF, deg(28-14*float64(i))), kout(tF+0.08*ts, deg(16-8*float64(i))), k(tF+0.25*ts, deg(20-10*float64(i))), k(tEnd, deg(20-10*float64(i))))
			p.knee[i] = curve(t, k(tB, deg(40)), k(tF, deg(50-20*float64(i))), k(tF+0.25*ts, deg(35-15*float64(i))), k(tEnd, deg(35-15*float64(i))))
		}
		return p
	}
	c := &clip{duration: tEnd, at: at}
	c.events = []rig2d.Event{{Time: 0, Name: "hit"}, {Time: tF, Name: "fall"}}
	c.phases = []Phase{{"impact", 0, tI}, {"buckle", tI, tB}, {"fall", tB, tF}, {"settle", tF, tEnd}}
	return c
}
