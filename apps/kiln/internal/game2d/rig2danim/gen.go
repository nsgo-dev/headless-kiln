package rig2danim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/game2d/rig2d"
)

// The clips Generate keys: three loops and four one-shots.
const (
	Idle   = "idle"
	Walk   = "walk"
	Run    = "run"
	Jump   = "jump"
	Attack = "attack"
	Hit    = "hit"
	Death  = "death"
)

// Kinds lists every clip Generate keys.
var Kinds = []string{Idle, Walk, Run, Jump, Attack, Hit, Death}

// Loops reports whether a clip kind loops.
func Loops(kind string) bool { return kind == Idle || kind == Walk || kind == Run }

// Options shape the clips.
type Options struct {
	// FPS is the key rate; a loop is rounded to whole frames of it, and events land on frames.
	FPS int
	// Facing is the way the character faces in its art, "right" or "left": a walk steps that way and an attack swings that way.
	Facing string
	// Speed scales how fast every clip plays: a walk's or run's cadence and a one-shot's timing.
	Speed float64
	// Stride is how far in pixels the body travels per walk or run cycle of two steps, and Bounce the hips' rise and fall per step, peak to peak; 0 takes 1.1 leg lengths walking and 1.6 running, and the gait's bounce.
	Stride, Bounce float64
	// Exaggeration scales how far every pose moves from standing: leans, swings, crouches, squash and stretch and the jump's height; 1 is the default.
	Exaggeration float64
}

// DefaultOptions returns the defaults kiln rig2d -clips uses.
func DefaultOptions() Options {
	return Options{FPS: 30, Facing: "right", Speed: 1, Exaggeration: 1}
}

// Validate reports the first option out of range.
func (o Options) Validate() error {
	switch {
	case o.FPS < 1 || o.FPS > animcore.MaxFPS:
		return fmt.Errorf("fps must be from 1 to %d, got %d", animcore.MaxFPS, o.FPS)
	case o.Facing != "right" && o.Facing != "left":
		return fmt.Errorf("facing must be right or left, got %q", o.Facing)
	case !(o.Speed >= 0.1 && o.Speed <= 10):
		return fmt.Errorf("speed must be from 0.1 to 10, got %v", o.Speed)
	case !(o.Stride >= 0 && o.Stride <= 1e5):
		return fmt.Errorf("stride must be 0 (default) or a positive number of pixels, got %v", o.Stride)
	case !(o.Bounce >= 0 && o.Bounce <= 1e5):
		return fmt.Errorf("bounce must be 0 (default) or a positive number of pixels, got %v", o.Bounce)
	case !(o.Exaggeration >= 0 && o.Exaggeration <= 3):
		return fmt.Errorf("exaggeration must be from 0 to 3, got %v", o.Exaggeration)
	}
	return nil
}

// Phase is a stretch of a one-shot clip, in seconds.
type Phase struct {
	Name  string  `json:"name"`
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// Report is what Generate keyed.
type Report struct {
	Name     string  `json:"name"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	Loop     bool    `json:"loop"`
	// Stride and Cadence are a walk's or run's after defaults and rounding the cycle to frames: pixels per cycle and steps per minute. GroundSpeed is the pixels per second the ground moves under the feet, the speed a game moves the character at so its planted feet do not slide.
	Stride      float64 `json:"stride,omitempty"`
	Cadence     float64 `json:"cadence,omitempty"`
	GroundSpeed float64 `json:"groundSpeed,omitempty"`
	// LegLength is the rig's mean hip-to-ankle length in pixels, which the defaults scale with.
	LegLength float64 `json:"legLength"`
	// PlantError is the farthest, in pixels, a planted foot's contact (its heel or toe as it rolls) strays from where it is planted, over every frame it is down.
	PlantError float64       `json:"plantError"`
	Events     []rig2d.Event `json:"events,omitempty"`
	Phases     []Phase       `json:"phases,omitempty"`
}

// foot is where a leg's foot is in a frame, in the character's own frame: x forward, y down, pixels from where the setup pose has it, and pitch in radians toe up. A planted (down) foot stands on its heel (the ankle) or, rolling off, its toe, contact pixels from where that point is in the setup pose.
type foot struct {
	ankle   rig2d.Vec
	pitch   float64
	down    bool
	toe     bool
	contact rig2d.Vec
}

// arm is an arm's pose: swing turns it forward (its hand toward where the character faces), bend folds the elbow and wrist the hand the same way; radians.
type arm struct{ swing, bend, wrist float64 }

// params is a frame's pose in the character's own frame (x forward, y down, turns positive leaning forward): the hips' move and turn, the spine's lean, the neck and head's, the squash and stretch of the body along the spine (1 none), the arms and the feet. free blends the legs from IK on the feet (0) to legSwing and knee, each leg's forward swing and knee bend.
type params struct {
	hipX, hipY, hipRot, lean, head, squash float64
	arms                                   [2]arm
	feet                                   [2]foot
	free                                   float64
	legSwing, knee                         [2]float64
}

// leg is a leg's setup geometry on the canvas: hip, knee, ankle and toe, the thigh's and shin's lengths, each bone's angle less its segment's, the ankle in the shin's space and the foot's angle and vector to its toe.
type leg struct {
	Limb
	ok                    bool
	hip, knee, ankle, toe rig2d.Vec
	l1, l2, off1, off2    float64
	ankleLocal            rig2d.Vec
	footAngle             float64
	footVec               rig2d.Vec
}

type gen struct {
	bones []rig2d.Bone
	r     *Roles
	o     Options
	// f is 1 facing right, -1 left; e the exaggeration; ts how long a second of the clip's timing takes.
	f, e, ts float64
	rest     []rig2d.Affine
	// S is the leg length the clips scale with.
	S    float64
	legs [2]leg
}

func deg(d float64) float64 { return d * math.Pi / 180 }

func newGen(bones []rig2d.Bone, r *Roles, o Options) *gen {
	g := &gen{bones: bones, r: r, o: o, f: 1, e: o.Exaggeration, ts: 1 / o.Speed, rest: rig2d.Pose(bones, nil)}
	if o.Facing == "left" {
		g.f = -1
	}
	n := 0.0
	for s, lb := range r.Legs {
		if !lb.ok() {
			continue
		}
		l := leg{Limb: lb, hip: bones[lb.Upper].Head, knee: bones[lb.Lower].Head, ankle: bones[lb.Lower].Tail}
		if lb.End >= 0 {
			l.ankle = bones[lb.End].Head
		}
		l.toe = l.ankle
		l.l1, l.l2 = dist(l.hip, l.knee), dist(l.knee, l.ankle)
		if l.l1 < 0.5 || l.l2 < 0.5 {
			continue
		}
		l.ok = true
		l.off1 = bones[lb.Upper].Angle() - math.Atan2(l.knee[1]-l.hip[1], l.knee[0]-l.hip[0])
		l.off2 = bones[lb.Lower].Angle() - math.Atan2(l.ankle[1]-l.knee[1], l.ankle[0]-l.knee[0])
		lr := g.rest[lb.Lower]
		x, y := rot(l.ankle[0]-lr.X, l.ankle[1]-lr.Y, -lr.Rotation)
		l.ankleLocal = rig2d.Vec{x, y}
		if lb.End >= 0 {
			l.toe = bones[lb.End].Tail
			l.footAngle = bones[lb.End].Angle()
		}
		l.footVec = rig2d.Vec{l.toe[0] - l.ankle[0], l.toe[1] - l.ankle[1]}
		g.legs[s] = l
		g.S += l.l1 + l.l2
		n++
	}
	if n > 0 {
		g.S /= n
	} else {
		// No legs: half the skeleton's height stands in for a leg.
		y0, y1 := math.Inf(1), math.Inf(-1)
		for _, b := range bones {
			y0, y1 = min(y0, b.Head[1], b.Tail[1]), max(y1, b.Head[1], b.Tail[1])
		}
		g.S = max(1, (y1-y0)/2)
	}
	return g
}

func rot(x, y, a float64) (float64, float64) {
	s, c := math.Sincos(a)
	return x*c - y*s, x*s + y*c
}

// wrap wraps a into (-pi, pi].
func wrap(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	switch {
	case a > math.Pi:
		a -= 2 * math.Pi
	case a <= -math.Pi:
		a += 2 * math.Pi
	}
	return a
}

// world turns a vector in the character's frame into the canvas's.
func (g *gen) world(v rig2d.Vec) rig2d.Vec { return rig2d.Vec{g.f * v[0], v[1]} }

// descends reports whether bone b is a descendant of a.
func (g *gen) descends(b, a int) bool {
	for p := g.bones[b].Parent; p >= 0; p = g.bones[p].Parent {
		if p == a {
			return true
		}
	}
	return false
}

// toLocal turns a move of bone b on the canvas into its parent's axes at offs.
func (g *gen) toLocal(offs []rig2d.Offset, b int, dx, dy float64) (float64, float64) {
	p := g.bones[b].Parent
	if p < 0 {
		return dx, dy
	}
	w := rig2d.Pose(g.bones, offs)[p]
	det := w.A*w.D - w.B*w.C
	if math.Abs(det) < 1e-12 {
		return 0, 0
	}
	return (w.D*dx - w.C*dy) / det, (-w.B*dx + w.A*dy) / det
}

// apply poses the bones as p says; with legs false, the legs stay as the body carries them.
func (g *gen) apply(p params, legs bool) []rig2d.Offset {
	r, f := g.r, g.f
	offs := make([]rig2d.Offset, len(g.bones))
	for i := range offs {
		offs[i] = rig2d.NoOffset
	}
	h := r.Hips
	offs[h].Rotation += f * p.hipRot
	dx, dy := g.toLocal(offs, h, f*p.hipX, p.hipY)
	offs[h].X += dx
	offs[h].Y += dy
	if k := len(r.Spine); k > 0 {
		for _, b := range r.Spine {
			offs[b].Rotation += f * p.lean / float64(k)
		}
		if sq := p.squash; sq > 0 {
			offs[r.Spine[0]].ScaleX, offs[r.Spine[0]].ScaleY = sq, 1/sq
		}
	}
	switch {
	case r.Neck >= 0 && r.Head >= 0:
		offs[r.Neck].Rotation += f * 0.4 * p.head
		offs[r.Head].Rotation += f * 0.6 * p.head
	case r.Head >= 0:
		offs[r.Head].Rotation += f * p.head
	case r.Neck >= 0:
		offs[r.Neck].Rotation += f * p.head
	}
	for s, a := range r.Arms {
		// A forward swing turns a hanging arm's hand toward where the character faces: anticlockwise facing right.
		for _, j := range [3]struct {
			b int
			v float64
		}{{a.Upper, p.arms[s].swing}, {a.Lower, p.arms[s].bend}, {a.End, p.arms[s].wrist}} {
			if j.b >= 0 {
				offs[j.b].Rotation -= f * j.v
			}
		}
	}
	if !legs {
		return offs
	}
	w := rig2d.Pose(g.bones, offs)
	for s, l := range g.legs {
		if !l.ok {
			continue
		}
		var ik, free [3]float64
		if p.free < 1 {
			ik = g.solve(w, l, p.feet[s])
		}
		if p.free > 0 {
			free = [3]float64{-f * p.legSwing[s], f * p.knee[s], 0}
		}
		for k, b := range [3]int{l.Upper, l.Lower, l.End} {
			if b >= 0 {
				offs[b].Rotation += ik[k]*(1-p.free) + free[k]*p.free
			}
		}
	}
	return offs
}

// solve bends leg l, as the body poses it at w, so its ankle reaches the foot's and the foot lies at its pitch, the knee bending forward; it returns the turns of the thigh, shin and foot.
func (g *gen) solve(w []rig2d.Affine, l leg, ft foot) [3]float64 {
	hip := w[l.Upper].Head()
	d := g.world(ft.ankle)
	target := rig2d.Vec{l.ankle[0] + d[0], l.ankle[1] + d[1]}
	dx, dy := target[0]-hip[0], target[1]-hip[1]
	reach := min(max(math.Hypot(dx, dy), math.Abs(l.l1-l.l2)+1e-6), (l.l1+l.l2)*(1-1e-9))
	base := math.Atan2(dy, dx)
	cosA := (l.l1*l.l1 + reach*reach - l.l2*l.l2) / (2 * l.l1 * reach)
	seg1 := base - g.f*math.Acos(min(max(cosA, -1), 1))
	var out [3]float64
	out[0] = wrap(seg1 + l.off1 - w[l.Upper].Rotation)
	knee := rig2d.Vec{hip[0] + l.l1*math.Cos(seg1), hip[1] + l.l1*math.Sin(seg1)}
	seg2 := math.Atan2(target[1]-knee[1], target[0]-knee[0])
	lower := w[l.Lower].Rotation
	if g.descends(l.Lower, l.Upper) {
		lower += out[0]
	}
	out[1] = wrap(seg2 + l.off2 - lower)
	if l.End >= 0 {
		fa := w[l.End].Rotation
		if g.descends(l.End, l.Upper) {
			fa += out[0]
		}
		if g.descends(l.End, l.Lower) {
			fa += out[1]
		}
		out[2] = wrap(l.footAngle - g.f*ft.pitch - fa)
	}
	return out
}

// contact is where a leg's planted point is at w: its toe while it rolls onto it, else its ankle.
func (g *gen) contact(w []rig2d.Affine, l leg, toe bool) rig2d.Vec {
	if toe && l.End >= 0 {
		return w[l.End].Apply(rig2d.Vec{dist(l.ankle, l.toe), 0})
	}
	return w[l.Lower].Apply(l.ankleLocal)
}

// clip is one kind's timing and poses.
type clip struct {
	duration float64
	loop     bool
	at       func(t float64) params
	events   []rig2d.Event
	phases   []Phase
	// reach is the share of a leg's length a loop's hips sit low enough for every foot to reach, 0 for a one-shot.
	reach float64
	rep   Report
}

// Generate keys a clip of kind on bones with the given roles.
func Generate(bones []rig2d.Bone, roles *Roles, kind string, o Options) (*rig2d.Animation, Report, error) {
	if err := o.Validate(); err != nil {
		return nil, Report{}, err
	}
	g := newGen(bones, roles, o)
	var c *clip
	var err error
	switch kind {
	case Idle:
		c = g.idle()
	case Walk, Run:
		c, err = g.cycle(kind)
	case Jump:
		c, err = g.jump()
	case Attack:
		c, err = g.attack()
	case Hit:
		c = g.hit()
	case Death:
		c = g.death()
	default:
		return nil, Report{}, fmt.Errorf("unknown clip %q, want one of %s", kind, strings.Join(Kinds, ", "))
	}
	if err != nil {
		return nil, Report{}, err
	}
	times := animcore.FrameTimes(c.duration, o.FPS)
	ps := make([]params, len(times))
	for k, t := range times {
		ps[k] = c.at(t)
	}
	if c.reach > 0 {
		drop, err := g.drop(ps, c.reach)
		if err != nil {
			return nil, Report{}, fmt.Errorf("clip %s: %w", kind, err)
		}
		for k := range ps {
			ps[k].hipY += drop
		}
	}
	a := &rig2d.Animation{Name: kind, Duration: c.duration, Loop: c.loop, Times: times}
	for _, p := range ps {
		a.Keys = append(a.Keys, g.apply(p, true))
	}
	for _, ch := range roles.Chains {
		g.spring(a.Keys, times, c.loop, ch)
	}
	if c.loop {
		a.Keys[len(a.Keys)-1] = slices.Clone(a.Keys[0])
	}
	rep := c.rep
	rep.Name, rep.Duration, rep.Frames, rep.Loop, rep.LegLength = kind, r6(c.duration), len(times), c.loop, r6(g.S)
	for k, p := range ps {
		if p.free > 0 {
			continue
		}
		w := rig2d.Pose(bones, a.Keys[k])
		for s, l := range g.legs {
			ft := p.feet[s]
			if !l.ok || !ft.down {
				continue
			}
			at := l.ankle
			if ft.toe && l.End >= 0 {
				at = l.toe
			}
			d := g.world(ft.contact)
			got := g.contact(w, l, ft.toe)
			rep.PlantError = max(rep.PlantError, math.Hypot(got[0]-at[0]-d[0], got[1]-at[1]-d[1]))
		}
	}
	rep.PlantError = r6(rep.PlantError)
	snap := func(t float64) float64 { return r6(math.Round(t*float64(o.FPS)) / float64(o.FPS)) }
	for _, e := range c.events {
		e.Time = min(snap(e.Time), r6(c.duration))
		a.Events = append(a.Events, e)
	}
	slices.SortStableFunc(a.Events, func(x, y rig2d.Event) int {
		if x.Time < y.Time {
			return -1
		}
		if x.Time > y.Time {
			return 1
		}
		return 0
	})
	rep.Events = a.Events
	for _, ph := range c.phases {
		rep.Phases = append(rep.Phases, Phase{Name: ph.Name, Start: snap(ph.Start), End: min(snap(ph.End), r6(c.duration))})
	}
	return a, rep, nil
}

// drop is how far the hips must sit below where ps put them for every planted foot to stay within reach times its leg's length of its hip; a swinging foot short of its path only straightens its leg.
func (g *gen) drop(ps []params, reach float64) (float64, error) {
	need := 0.0
	for _, p := range ps {
		w := rig2d.Pose(g.bones, g.apply(p, false))
		for s, l := range g.legs {
			if !l.ok || !p.feet[s].down {
				continue
			}
			hip := w[l.Upper].Head()
			d := g.world(p.feet[s].ankle)
			dx, dy := l.ankle[0]+d[0]-hip[0], l.ankle[1]+d[1]-hip[1]
			r := reach * (l.l1 + l.l2)
			if math.Abs(dx) >= r {
				return 0, fmt.Errorf("a foot lands %.3g pixels ahead of or behind its hip, beyond the leg's %.3g pixel reach; lower -stride", math.Abs(dx), r)
			}
			need = max(need, dy-math.Sqrt(r*r-dx*dx))
		}
	}
	return need, nil
}

// r6 rounds x to six decimals for reports.
func r6(x float64) float64 { return math.Round(x*1e6) / 1e6 }
