package animbvh

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Paired animation kinds: two characters, A and B, play one clip each, of the same length on the same frames, standing where the pair's alignment puts them.
const (
	PairHandshake = "handshake"
	PairHighFive  = "high_five"
	PairHug       = "hug"
	PairTakedown  = "takedown"
	PairThrow     = "throw"
	PairLift      = "lift"
)

// PairKinds are the paired animation kinds, in the order the command lists them.
var PairKinds = []string{PairHandshake, PairHighFive, PairHug, PairTakedown, PairThrow, PairLift}

// pairDurations are the pairs' default lengths in seconds on 0.9 m legs, scaling with the square root of the pair's mean leg length.
var pairDurations = map[string]float64{PairHandshake: 2.6, PairHighFive: 1.8, PairHug: 3.2, PairTakedown: 2.4, PairThrow: 2.6, PairLift: 3.6}

// pairRolePrefix starts the internal action kinds that pose one character of a pair.
const pairRolePrefix = "pair_"

// isPairRole reports whether kind is the internal action of one character of a pair, keyed by newPairRole.
func isPairRole(kind string) bool { return strings.HasPrefix(kind, pairRolePrefix) }

// PairOptions are what Pair generates.
type PairOptions struct {
	// Kind is one of PairKinds.
	Kind string
	// MapA and MapB map the humanoid roles to each rig's bone names; nil infers them, as Gait does.
	MapA, MapB *anim3d.BoneMap
	// FPS is the key rate both clips share.
	FPS int
	// Duration is the pair's length in seconds; 0 takes the kind's default for the pair's legs.
	Duration float64
}

// PairOffset is where B's root stands relative to A's root at frame 0: B's root is A's root moved by Translation, in metres in A's frame, and turned by Rotation (x, y, z, w), Yaw degrees about +Y; B faces A. NSGo Game has no paired-animation format or player (nsgo-game#4252), so it travels in the .pair.json sidecar.
type PairOffset struct {
	Translation [3]float64 `json:"translation"`
	Rotation    [4]float64 `json:"rotation"`
	Yaw         float64    `json:"yaw"`
}

// PairRole is one character's side of a pair: its clip, rig and output (set by the command), its leg length and scale against A, and how far its planted feet slip, and the events only its own clip carries, such as its footsteps.
type PairRole struct {
	Role       string               `json:"role"`
	Clip       string               `json:"clip,omitempty"`
	Rig        string               `json:"rig,omitempty"`
	Output     string               `json:"output,omitempty"`
	LegLength  float64              `json:"legLength"`
	Scale      float64              `json:"scale"`
	HipDrop    float64              `json:"hipDrop"`
	PlantError float64              `json:"plantError"`
	Events     []animcore.GaitEvent `json:"events,omitempty"`
	// Face is what the character's eyes do by themselves.
	Face *animcore.FaceReport `json:"face,omitempty"`
}

// PairContact is one hand of one character held on the other: Holder's Hand (left or right) on Target, from the On event to the Off event; Error is the largest distance in metres between the hand's touching point and the point it holds over that span, and AtEvents the largest at those two events' frames.
type PairContact struct {
	Holder   string  `json:"holder"`
	Hand     string  `json:"hand"`
	Target   string  `json:"target"`
	On       string  `json:"on"`
	Off      string  `json:"off"`
	Error    float64 `json:"error"`
	AtEvents float64 `json:"atEvents"`
}

// PairReport is what Pair generated: the kind, the shared length and frames, the alignment, the events both clips carry on the same frames, each hand contact and each character's side.
type PairReport struct {
	Kind     string  `json:"kind"`
	Duration float64 `json:"duration"`
	Frames   int     `json:"frames"`
	FPS      int     `json:"fps"`
	// Offset is the sync offset an engine snaps B to A with before playing both clips from frame 0.
	Offset PairOffset `json:"offset"`
	// Distance is how far apart the roots stand at frame 0, in metres.
	Distance float64 `json:"distance"`
	// Events are the shared events, at the same time on both clips.
	Events   []animcore.GaitEvent `json:"events"`
	Contacts []PairContact        `json:"contacts"`
	// ContactError is the largest Error of the contacts.
	ContactError float64     `json:"contactError"`
	Roles        [2]PairRole `json:"roles"`
}

// pairPalm is a hand's palm in the rig's rest space: its finger direction f and palm normal n, the palm's centre v0 from the hand joint, and h, half the hand's thickness, so the palm's touching point is h along n from its centre.
type pairPalm struct {
	f, n, v0 math3d.Vec3
	h        float64
}

// pairBody is one character of a pair: its gait pose, its place in the pair's world, its arms by hand index, their mean length, the torso joints contacts hold and the torso's depth and width in rest space, measured from the skin.
type pairBody struct {
	g     *gaitPose
	off   math3d.Transform
	arms  [2]animcore.GaitArm
	palms [2]pairPalm
	L     float64
	// chest is the topmost spine joint, spine the one the lower back follows.
	chest, spine int
	// chestFront and chestBack are how far the chest's skin stands ahead of and behind the hips, hipsFront the belly's, chestHalf and hipsHalf half the chest's and the waist's width.
	chestFront, chestBack, hipsFront, chestHalf, hipsHalf float64
	// skin samples the body's skin but for the arms, the feet, which step in between the other's, and a skirt riding the hips below them, for pairGap.
	skin []pairPoint
	// delay is how many seconds the action waits at its first pose, lift how far the whole body is raised at a time, for a character carried by the other.
	delay float64
	lift  func(t float64) float64
	// events are the action's own events, shifted by delay.
	events []animcore.GaitEvent
	// local and world are the pose at the frame being sampled, in the rig's frame and in the pair's world.
	local []math3d.Transform
	world []math3d.Transform
	feet  [2]animcore.FootPose
}

// pairContact holds holder's hand (an index of its arms) on a point target gives, in the pair's world, with the palm's normal into the point and its fingers pointing along f; the hand eases onto it from on to full, holds it until end and eases back off by off, in seconds.
type pairContact struct {
	holder, hand       int
	name               string
	on, full, end, off float64
	// onEvent and offEvent name the events at full and end.
	onEvent, offEvent string
	target            func(b [2]*pairBody, t float64) (p, n, f math3d.Vec3)
	pole              math3d.Vec3
	err, atEvents     float64
}

// weight is how far the hand is on its hold at t, from 0 to 1.
func (c *pairContact) weight(t float64) float64 {
	switch {
	case t <= c.on || t >= c.off:
		return 0
	case t < c.full:
		return animcore.Ease((t - c.on) / (c.full - c.on))
	case t <= c.end:
		return 1
	}
	return 1 - animcore.Ease((t-c.end)/(c.off-c.end))
}

// bodyHeight is how tall d's skinned mesh stands at rest, 0 without one.
func bodyHeight(d *gltf.Document, rp *animclipedit.RigPose) float64 {
	low, high := math.Inf(1), math.Inf(-1)
	animclipedit.RestSkin(d, rp, func(p math3d.Vec3, _ int, _ float32) {
		low, high = min(low, float64(p.Y)), max(high, float64(p.Y))
	})
	return max(0, high-low)
}

// Pair generates a paired animation of kind o.Kind on rigs a and b: one clip each, of the same length on the same frames, posed for A standing at the origin facing +Z and B facing it from Distance metres along +Z, which the report's offset gives, with each hand that holds the other solved by two-bone IK onto the point it holds. Each clip carries the shared events, contact, grab, impact and release among them, at the same times, and its own footsteps.
func Pair(a, b *gltf.Document, o PairOptions) ([2]scenecore4.GLBNodeAnimation, PairReport, error) {
	var out [2]scenecore4.GLBNodeAnimation
	rep := PairReport{Kind: o.Kind, FPS: o.FPS}
	if !slices.Contains(PairKinds, o.Kind) {
		return out, rep, fmt.Errorf("clip pair: unknown kind %q (want %s)", o.Kind, strings.Join(PairKinds, ", "))
	}
	if o.FPS <= 0 {
		return out, rep, fmt.Errorf("clip pair: fps must be positive")
	}
	var legs [2]float64
	for i, d := range []*gltf.Document{a, b} {
		m := o.MapA
		if i == 1 {
			m = o.MapB
		}
		S, err := pairLegLength(d, m)
		if err != nil {
			return out, rep, fmt.Errorf("clip pair: rig %s: %w", "ab"[i:i+1], err)
		}
		legs[i] = S
	}
	s := (legs[0] + legs[1]) / 2
	D := o.Duration
	if D <= 0 {
		D = pairDurations[o.Kind] * math.Sqrt(s/0.9)
	}
	fps := float64(o.FPS)
	N := max(8, int(math.Round(D*fps)))
	D = float64(N) / fps
	at := func(frac float64) float64 { return math.Round(frac*float64(N)) / fps }
	plan := *pairPlans[o.Kind]

	var bodies [2]*pairBody
	for i, d := range []*gltf.Document{a, b} {
		m := o.MapA
		if i == 1 {
			m = o.MapB
		}
		role := plan.roles[i]
		g := animcore.GaitOptions{Kind: role, Map: m, FPS: o.FPS, Cycles: 1, Duration: D, Intensity: 1}
		delay := 0.0
		if role == GaitKnockdown {
			delay = at(plan.delay)
			g.Dir, g.Duration, g.Distance = plan.dir, D-delay, plan.distance*legs[i]
		}
		gp, _, grep, err := PrepareGait(d, g)
		if err != nil {
			return out, rep, fmt.Errorf("clip pair: rig %s: %w", "ab"[i:i+1], err)
		}
		body, err := newPairBody(d, gp)
		if err != nil {
			return out, rep, fmt.Errorf("clip pair %s: rig %s: %w", o.Kind, "ab"[i:i+1], err)
		}
		body.delay = delay
		for _, e := range grep.Events {
			e.Time = animcore.R6(e.Time + delay)
			if e.Name == "fall_impact" {
				continue
			}
			body.events = append(body.events, e)
		}
		rep.Roles[i] = PairRole{Role: "ab"[i : i+1], LegLength: animcore.R6(gp.S), Scale: animcore.R6(gp.S / legs[0]), HipDrop: grep.HipDrop}
		bodies[i] = body
		if role == GaitKnockdown {
			for _, e := range grep.Events {
				if e.Name == "fall_impact" {
					plan.fall = e.Time + delay
				}
			}
		}
	}
	if plan.liftB != nil {
		bodies[1].lift = plan.liftB(bodies[1].g.S, D)
	}
	contacts := plan.contacts(bodies, at, D)
	times := animcore.FrameTimes(D, o.FPS)

	// The partner stands as far off as the hands need at the frames they hold still, reaching rho of the arm, and no nearer than the bodies' clearance.
	hold := func(c *pairContact) []float64 {
		var ts []float64
		end := c.end
		if plan.delay > 0 {
			end = min(end, at(plan.delay))
		}
		for _, t := range times {
			if t >= c.full-1e-9 && t <= end+1e-9 {
				ts = append(ts, t)
			}
		}
		return ts
	}
	// The bodies stay clear of each other on every frame: their gap grows one for one with the distance, so the nearest the partner may stand is measured once with it at A's root.
	clear := 0.0
	bodies[1].off = pairOffset(0)
	for _, t := range times {
		pairPose(bodies, t)
		clear = max(clear, plan.gap*s-pairGap(bodies))
	}
	reach := func(d float64) float64 {
		bodies[1].off = pairOffset(d)
		r := -math.Inf(1)
		for _, c := range contacts {
			for _, t := range hold(c) {
				pairPose(bodies, t)
				goal, _ := c.wrist(bodies, t)
				h := bodies[c.holder]
				sh := h.g.rp.Globals(h.local)[h.arms[c.hand].Upper].Pos
				r = max(r, float64(goal.Sub(sh).Len())/h.arms[c.hand].Length)
			}
		}
		return r
	}
	dist := clear
	if plan.rho > 0 {
		dist = max(dist, bisect(0.05*s, 4*s, func(d float64) float64 { return reach(d) - plan.rho }))
	}
	if r := reach(dist); r > 0.98 {
		if big, small := max(legs[0], legs[1]), min(legs[0], legs[1]); big > 1.1*small {
			ha, hb := bodyHeight(a, bodies[0].g.rp), bodyHeight(b, bodies[1].g.rp)
			what := fmt.Sprintf("A is %.3g m tall and B %.3g m", ha, hb)
			if ha <= 0 || hb <= 0 {
				what = fmt.Sprintf("A's legs are %.3g m long and B's %.3g m", legs[0], legs[1])
			}
			return out, rep, fmt.Errorf("clip pair %s: %s, so their hands cannot reach their holds with the characters clear of each other (%.0f%% of an arm); pair rigs of similar height, or scale one to the other's", o.Kind, what, 100*r)
		}
		return out, rep, fmt.Errorf("clip pair %s: the hands cannot reach their holds with the characters clear of each other (%.0f%% of an arm); the rigs' arms are too short for their bodies", o.Kind, 100*r)
	}
	bodies[1].off = pairOffset(dist)
	rep.Distance = animcore.R6(dist)
	q := bodies[1].off.Rot
	rep.Offset = PairOffset{Translation: [3]float64{0, 0, animcore.R6(dist)}, Rotation: [4]float64{animcore.R6(float64(q.X)), animcore.R6(float64(q.Y)), animcore.R6(float64(q.Z)), animcore.R6(float64(q.W))}, Yaw: 180}

	// A hand holding a character that falls away lets go on the last frame it still reaches it.
	for _, c := range contacts {
		if !plan.letGo || c.end <= at(plan.delay) {
			continue
		}
		last := c.full
		for _, t := range times {
			if t < c.full-1e-9 || t > c.end+1e-9 {
				continue
			}
			pairPose(bodies, t)
			goal, _ := c.wrist(bodies, t)
			h := bodies[c.holder]
			sh := h.g.rp.Globals(h.local)[h.arms[c.hand].Upper].Pos
			if float64(goal.Sub(sh).Len())/h.arms[c.hand].Length > 0.97 {
				break
			}
			last = t
		}
		c.off += last - c.end
		c.end = last
	}
	// Both hands of a character, and the characters' holds, let go together, on the earlier frame.
	release := math.Inf(1)
	for _, c := range contacts {
		if c.offEvent == "release" {
			release = min(release, c.end)
		}
	}
	for _, c := range contacts {
		if c.offEvent == "release" && c.end > release {
			c.off -= c.end - release
			c.end = release
		}
	}

	events := plan.events(at, release, plan.fall)
	rep.Events = events
	var clips [2]animcore.SampledClip
	var states [2][]animcore.DetailState
	var plant [2]float64
	for i := range clips {
		clips[i].Times = times
	}
	for _, t := range times {
		pairPose(bodies, t)
		for i, bd := range bodies {
			for k, l := range bd.g.legs {
				if !bd.feet[k].Down {
					continue
				}
				gl := bd.g.rp.Globals(bd.local)
				p := gl[l.Foot].Pos
				if bd.feet[k].Pivot != (math3d.Vec3{}) {
					p = gl[l.Foot].TransformPoint(bd.feet[k].Pivot)
				}
				plant[i] = max(plant[i], float64(p.Sub(bd.feet[k].Contact).Len()))
			}
		}
		for _, c := range contacts {
			w := c.weight(t)
			if w <= 0 {
				continue
			}
			e := c.solve(bodies, t, w)
			if w >= 1 {
				c.err = max(c.err, e)
				for _, ev := range []float64{c.full, c.end} {
					if math.Abs(t-ev) < 0.5/fps {
						c.atEvents = max(c.atEvents, e)
					}
				}
			}
		}
		for i, bd := range bodies {
			states[i] = append(states[i], bd.g.state)
			clips[i].Frames = append(clips[i].Frames, slices.Clone(bd.local))
		}
	}
	for i, bd := range bodies {
		an := bd.g.rp.Animation("", clips[i])
		rep.Roles[i].Face = bd.g.det.Face.Liven(bd.g.rp, [2]*anim3d.BoneMap{o.MapA, o.MapB}[i], math3d.Vec3{}, clips[i], &an, states[i])
		all := slices.Clone(events)
		all = append(all, bd.events...)
		slices.SortStableFunc(all, func(x, y animcore.GaitEvent) int {
			if x.Time < y.Time {
				return -1
			}
			if x.Time > y.Time {
				return 1
			}
			return 0
		})
		for _, e := range all {
			an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: float32(e.Time), Name: e.Name, Payload: e.Payload})
		}
		out[i] = an
		rep.Roles[i].PlantError = animcore.R6(plant[i])
		rep.Roles[i].Events = bd.events
	}
	for _, c := range contacts {
		target := "back"
		switch o.Kind {
		case PairHandshake, PairHighFive:
			target = "hand"
		case PairTakedown:
			target = "chest"
		case PairThrow:
			target = "collar"
		case PairLift:
			target = "waist"
			if c.holder == 1 {
				target = "shoulder"
			}
		}
		rep.Contacts = append(rep.Contacts, PairContact{Holder: "ab"[c.holder : c.holder+1], Hand: [2]string{"left", "right"}[c.hand], Target: target, On: c.onEvent, Off: c.offEvent, Error: animcore.R6(c.err), AtEvents: animcore.R6(c.atEvents)})
		rep.ContactError = max(rep.ContactError, animcore.R6(c.err))
	}
	rep.Duration, rep.Frames = animcore.R6(D), len(times)
	return out, rep, nil
}

// pairOffset is the transform from A's root to B's root standing d metres along +Z, facing A.
func pairOffset(d float64) math3d.Transform {
	return math3d.Transform{Pos: tvec(0, 0, d), Rot: animcore.RotY(math.Pi), Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}}
}

// pairLegLength is the mean hip-to-ankle length of doc's humanoid legs.
func pairLegLength(doc *gltf.Document, m *anim3d.BoneMap) (float64, error) {
	_, _, rep, err := PrepareGait(doc, animcore.GaitOptions{Kind: animcore.GaitIdle, Map: m, FPS: 30, Duration: 1})
	if err != nil {
		return 0, err
	}
	return rep.LegLength, nil
}

// newPairBody measures the character g poses for a pair: its arms, palms, torso joints and the depth and width of the torso's skin, falling back to a person's proportions without skin.
func newPairBody(doc *gltf.Document, g *gaitPose) (*pairBody, error) {
	rp := g.rp
	b := &pairBody{g: g, off: math3d.TransformIdentity(), chest: g.hips, spine: g.hips}
	var have [2]bool
	for _, a := range g.arms {
		if a.Lower >= 0 && a.Hand >= 0 {
			i := animcore.HandIndex(a)
			b.arms[i], have[i] = a, true
		}
	}
	for i, side := range []string{"Left", "Right"} {
		if !have[i] {
			return nil, fmt.Errorf("the rig maps no bones to %sUpperArm, %sLowerArm and %sHand, which the pair's hands hold by IK; name them in a boneMap file passed with -map", side, side, side)
		}
	}
	if j, ok := g.idx["Spine"]; ok {
		b.chest, b.spine = j, j
	}
	if j, ok := g.idx["Chest"]; ok {
		b.chest = j
	}
	if g.upperChest >= 0 {
		b.chest = g.upperChest
	}
	S := g.S
	for i, a := range b.arms {
		b.L += a.Length / 2
		hand := rp.RestG[a.Hand].Pos
		side := [2]string{"Left", "Right"}[i]
		f := hand.Sub(rp.RestG[a.Lower].Pos).Norm()
		n := a.Hang.Inverse().RotateVec3(tvec(-a.Side, 0, 0))
		v0 := f.Scale(float32(0.2 * a.Length))
		mid, okM := rp.Rig.BoneIndex(side + "MiddleProximal")
		idx, okI := rp.Rig.BoneIndex(side + "IndexProximal")
		lit, okL := rp.Rig.BoneIndex(side + "LittleProximal")
		if okM {
			v0 = rp.RestG[mid].Pos.Sub(hand).Scale(0.5)
			f = v0.Norm()
			if okI && okL {
				n = f.Cross(rp.RestG[idx].Pos.Sub(rp.RestG[lit].Pos).Norm()).Scale(float32(a.Side))
			}
		}
		n = n.Sub(f.Scale(n.Dot(f))).Norm()
		b.palms[i] = pairPalm{f: f, n: n, v0: v0, h: 0.03 * a.Length}
	}
	// The torso's skin: the rest positions of the vertices weighted most to the chest, and to the hips and spine at the waist.
	hips0 := rp.RestG[g.hips].Pos
	chest := map[int]bool{b.chest: true}
	if j, ok := g.idx["Chest"]; ok {
		chest[j] = true
	}
	var cz, cx, hz, hx []float64
	var skin []pairPoint
	animclipedit.RestSkin(doc, rp, func(p math3d.Vec3, j int, w float32) {
		if w < 0.5 {
			return
		}
		arm := slices.ContainsFunc(b.arms[:], func(a animcore.GaitArm) bool { return j == a.Upper || rp.Rig.IsDescendant(a.Upper, j) })
		foot := slices.ContainsFunc(g.legs[:], func(l animcore.GaitLeg) bool { return j == l.Foot || rp.Rig.IsDescendant(l.Foot, j) })
		// A skirt gives way, whether it hangs on the hips or on chains.
		skirt := j == g.hips && p.Y < hips0.Y || strings.HasPrefix(rp.Rig.BoneName(j), "Skirt")
		if !arm && !foot && !skirt {
			skin = append(skin, pairPoint{j, p})
		}
		dz, dx := float64(p.Z-hips0.Z), math.Abs(float64(p.X-hips0.X))
		switch {
		case chest[j]:
			cz, cx = append(cz, dz), append(cx, dx)
		case (j == g.hips || j == b.spine) && p.Y > hips0.Y+float32(0.04*S) && p.Y < rp.RestG[b.chest].Pos.Y:
			// The waist, above the hip joints, where a skirt riding the hips has not flared out.
			hz, hx = append(hz, dz), append(hx, dx)
		}
	})
	b.chestFront, b.chestBack, b.hipsFront, b.chestHalf, b.hipsHalf = 0.15*S, 0.13*S, 0.13*S, 0.2*S, 0.17*S
	// About pairSkinSamples points spread evenly over the skin are enough to find where the bodies meet.
	step := max(1, len(skin)/pairSkinSamples)
	for i := 0; i < len(skin); i += step {
		b.skin = append(b.skin, skin[i])
	}
	pct := func(v []float64, q float64) float64 {
		v = slices.Clone(v)
		slices.Sort(v)
		return v[int(q*float64(len(v)-1))]
	}
	neg := func(v []float64) []float64 {
		out := make([]float64, len(v))
		for i, x := range v {
			out[i] = -x
		}
		return out
	}
	if len(cz) >= 16 {
		b.chestFront, b.chestBack, b.chestHalf = pct(cz, 0.97), pct(neg(cz), 0.97), pct(cx, 0.95)
	}
	if len(hz) >= 16 {
		b.hipsFront, b.hipsHalf = pct(hz, 0.97), pct(hx, 0.95)
	}
	return b, nil
}

// attach is where the rest-space point p, carried by joint j, is in the posed character, in its own frame.
func (b *pairBody) attach(j int, p math3d.Vec3) math3d.Vec3 {
	return b.attachGl(b.g.rp.Globals(b.local), j, p)
}

// at is where the point p of b's own frame is in the pair's world, and dir the direction v of b's frame.
func (b *pairBody) at(p math3d.Vec3) math3d.Vec3  { return b.off.TransformPoint(p) }
func (b *pairBody) dir(v math3d.Vec3) math3d.Vec3 { return b.off.Rot.RotateVec3(v) }

// pairPose poses both characters at t, without their held hands: the action's body at t less its delay, raised by its lift, and the legs and detail.
func pairPose(bodies [2]*pairBody, t float64) {
	for _, b := range bodies {
		g := b.g
		body, feet, _ := g.Pose(max(0, t-b.delay), g.drop)
		if b.lift != nil {
			if h := b.lift(t); h > 0 {
				// Carried, the body rises with the feet off the ground, the legs hanging with the knees a little bent and the feet a little behind them.
				body.HipsPos.Y += float32(h)
				share := min(1, h/(0.08*g.S))
				for i := range feet {
					feet[i].Ankle = feet[i].Ankle.Add(tvec(0, h+0.04*g.S*share, -0.08*g.S*share))
					feet[i].Down = false
					feet[i].Pitch = -0.5 * share
				}
			}
		}
		b.local = g.Apply(body)
		b.feet = feet
		g.SolveLegs(b.local, feet)
		g.det.Apply(b.local, g.state)
		gl := g.rp.Globals(b.local)
		b.world = b.world[:0]
		for _, x := range gl {
			b.world = append(b.world, b.off.Mul(x))
		}
	}
}

// pairGap is how far apart the two characters' bodies, arms aside, are along the line between them, negative where they overlap: the least distance from A's front to B's front over the places they share across that line, sampled on cells of pairCell metres. A rig without skin stands for its chest and belly.
func pairGap(bodies [2]*pairBody) float64 {
	type cell struct{ x, y int }
	key := func(p math3d.Vec3) cell {
		return cell{int(math.Floor(float64(p.X) / pairCell)), int(math.Floor(float64(p.Y) / pairCell))}
	}
	front := map[cell]float64{}
	gap := math.Inf(1)
	for i, b := range bodies {
		gl := b.g.rp.Globals(b.local)
		for _, sp := range b.profile() {
			p := b.at(b.attachGl(gl, sp.j, sp.p))
			k, z := key(p), float64(p.Z)
			if i == 0 {
				// Spread A's front over the neighbouring cells, so sparse samples of B's cannot slip between them.
				for dx := -1; dx <= 1; dx++ {
					for dy := -1; dy <= 1; dy++ {
						n := cell{k.x + dx, k.y + dy}
						if f, ok := front[n]; !ok || z > f {
							front[n] = z
						}
					}
				}
				continue
			}
			if f, ok := front[k]; ok {
				gap = min(gap, z-f)
			}
		}
	}
	return gap
}

// pairSkinSamples is about how many skin points a body is measured by.
const pairSkinSamples = 2500

// pairCell is the size in metres of the cells pairGap compares the bodies' fronts on.
const pairCell = 0.04

// pairPoint is a rest-space point of a body's skin and the joint that carries it.
type pairPoint struct {
	j int
	p math3d.Vec3
}

// profile is the skin pairGap measures b by: its own, or without one a column down its middle from the belly's front to the chest's.
func (b *pairBody) profile() []pairPoint {
	if len(b.skin) > 0 {
		return b.skin
	}
	rp := b.g.rp
	h0, c := rp.RestG[b.g.hips].Pos, rp.RestG[b.chest].Pos
	var col []pairPoint
	for y := float64(h0.Y); y <= float64(c.Y); y += pairCell / 2 {
		x := (y - float64(h0.Y)) / max(1e-6, float64(c.Y-h0.Y))
		j := b.g.hips
		if x > 0.5 {
			j = b.chest
		}
		col = append(col, pairPoint{j, tvec(float64(h0.X), y, float64(h0.Z)+b.hipsFront+(b.chestFront-b.hipsFront)*x)})
	}
	return col
}

// attachGl is attach on the globals gl of the posed character.
func (b *pairBody) attachGl(gl []math3d.Transform, j int, p math3d.Vec3) math3d.Vec3 {
	rest := b.g.rp.RestG[j]
	return gl[j].Pos.Add(gl[j].Rot.Mul(rest.Rot.Inverse()).RotateVec3(p.Sub(rest.Pos)))
}

// wrist is where the holder's wrist goes for its palm to touch the contact's point at t, in the holder's own frame, and the hand's world-space turn there, both in the holder's frame.
func (c *pairContact) wrist(bodies [2]*pairBody, t float64) (math3d.Vec3, math3d.Quat) {
	h := bodies[c.holder]
	p, n, f := c.target(bodies, t)
	inv := h.off.Inverse()
	p, n, f = inv.TransformPoint(p), inv.Rot.RotateVec3(n).Norm(), inv.Rot.RotateVec3(f)
	f = f.Sub(n.Scale(f.Dot(n))).Norm()
	pm := h.palms[c.hand]
	turn := frameQuat(f, n).Mul(frameQuat(pm.f, pm.n).Inverse()).Norm()
	goal := p.Sub(n.Scale(float32(pm.h))).Sub(turn.RotateVec3(pm.v0))
	return goal, turn.Mul(h.g.rp.RestG[h.arms[c.hand].Hand].Rot).Norm()
}

// solve turns the holder's arm in its pose so its hand is w of the way from where the action holds it to touching the contact's point, palm on it, and returns how far the touching point ends from the point.
func (c *pairContact) solve(bodies [2]*pairBody, t, w float64) float64 {
	h := bodies[c.holder]
	rp := h.g.rp
	arm := h.arms[c.hand]
	goal, palm := c.wrist(bodies, t)
	gl := rp.Globals(h.local)
	if w < 1 {
		goal = gl[arm.Hand].Pos.Add(goal.Sub(gl[arm.Hand].Pos).Scale(float32(w)))
		palm = gl[arm.Hand].Rot.Slerp(palm, float32(w)).Norm()
	}
	e := gl[arm.Lower].Pos
	pole := e.Add(c.pole.Scale(float32(h.g.S)))
	reachHand(rp, h.local, arm, goal, pole, &palm)
	gl = rp.Globals(h.local)
	for j := range h.world {
		h.world[j] = h.off.Mul(gl[j])
	}
	p, _, _ := c.target(bodies, t)
	pm := h.palms[c.hand]
	turn := gl[arm.Hand].Rot.Mul(rp.RestG[arm.Hand].Rot.Inverse())
	touch := gl[arm.Hand].Pos.Add(turn.RotateVec3(pm.v0)).Add(turn.RotateVec3(pm.n).Scale(float32(pm.h)))
	return float64(h.at(touch).Sub(p).Len())
}

// frameQuat turns +X, +Y and +Z onto f, n and f x n.
func frameQuat(f, n math3d.Vec3) math3d.Quat {
	return math3d.QuatFromMat3(math3d.Mat3FromCols(f, n, f.Cross(n))).Norm()
}

// pairPlan is how a kind poses its pair: each character's action, B's delay before a knockdown, the side its blow comes from and how far it carries B in leg lengths (0 for the knockdown's own), how far each hand reaches when holding still (rho, 0 to stand at the bodies' clearance) and the clearance in leg lengths, whether hands let go of a falling partner where they stop reaching it, B's lift, the contacts and the shared events.
type pairPlan struct {
	roles    [2]string
	delay    float64
	dir      string
	distance float64
	rho, gap float64
	letGo    bool
	// fall is when a knocked-down B hits the ground, in seconds, set as it is generated.
	fall     float64
	liftB    func(S, D float64) func(t float64) float64
	contacts func(b [2]*pairBody, at func(float64) float64, D float64) []*pairContact
	events   func(at func(float64) float64, release, fall float64) []animcore.GaitEvent
}

// pairEvents returns the events named at the given fractions of the pair, the release at its own time.
func pairEvents(at func(float64) float64, release float64, named ...any) []animcore.GaitEvent {
	var ev []animcore.GaitEvent
	for i := 0; i+1 < len(named); i += 2 {
		name := named[i].(string)
		t := 0.0
		switch v := named[i+1].(type) {
		case float64:
			t = at(v)
		case nil:
			t = release
		}
		ev = append(ev, animcore.GaitEvent{Time: animcore.R6(t), Name: name})
	}
	return ev
}

// bothHands returns a contact for each hand of holder, from on to off with the hold from full to end, the events named onEvent and offEvent, its elbow bending toward pole (in leg lengths, X toward the hand's side) and the point target gives for the hand.
func bothHands(holder int, at func(float64) float64, on, full, end, off float64, onEvent, offEvent string, pole math3d.Vec3, target func(hand int, side float64) func(b [2]*pairBody, t float64) (p, n, f math3d.Vec3)) []*pairContact {
	var cs []*pairContact
	for hand, side := range []float64{1, -1} {
		cs = append(cs, &pairContact{holder: holder, hand: hand, on: at(on), full: at(full), end: at(end), off: at(off), onEvent: onEvent, offEvent: offEvent,
			pole: tvec(side*float64(pole.X), float64(pole.Y), float64(pole.Z)), target: target(hand, side)})
	}
	return cs
}

// onBody is a target on the partner of holder: the point p of the partner's rest space, carried by the joint joint picks, with the palm pressing along the partner's direction n and the fingers along the holder's direction f, both in their own frames.
func onBody(holder int, joint func(b *pairBody) int, p func(b *pairBody) math3d.Vec3, n, f math3d.Vec3) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
	return func(bs [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
		h, o := bs[holder], bs[1-holder]
		j := joint(o)
		pt := o.at(o.attach(j, p(o)))
		gl := o.g.rp.Globals(o.local)
		turn := o.off.Rot.Mul(gl[j].Rot.Mul(o.g.rp.RestG[j].Rot.Inverse())).Norm()
		return pt, turn.RotateVec3(n), h.dir(f)
	}
}

// meeting is the point two right hands meet at t: between the characters' right shoulders, rise arm lengths above them, bobbing amp arm lengths cycles times between from and to.
func meeting(rise, amp, cycles, from, to float64) func(b [2]*pairBody) func(t float64) math3d.Vec3 {
	return func(bs [2]*pairBody) func(t float64) math3d.Vec3 {
		return func(t float64) math3d.Vec3 {
			var p math3d.Vec3
			L := 0.0
			for _, b := range bs {
				p = p.Add(b.world[b.arms[1].Upper].Pos.Scale(0.5))
				L += b.L / 2
			}
			y := rise * L
			if t > from && t < to && amp > 0 {
				x := (t - from) / (to - from)
				y += amp * L * math.Sin(2*math.Pi*cycles*x) * math.Sin(math.Pi*x)
			}
			return p.Add(tvec(0, y, 0))
		}
	}
}

// palmToPalm holds each character's right hand at the meeting point, the palm pressing along its own direction n and the fingers along f.
func palmToPalm(at func(float64) float64, on, full, end, off float64, meet func(b [2]*pairBody) func(t float64) math3d.Vec3, n, f, pole math3d.Vec3, bs [2]*pairBody) []*pairContact {
	var cs []*pairContact
	m := meet(bs)
	for holder := range 2 {
		cs = append(cs, &pairContact{holder: holder, hand: 1, on: at(on), full: at(full), end: at(end), off: at(off), onEvent: "contact", offEvent: "release", pole: pole,
			target: func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return m(t), b[holder].dir(n), b[holder].dir(f)
			}})
	}
	return cs
}

var pairPlans = map[string]*pairPlan{
	PairHandshake: {
		roles: [2]string{"pair_handshake", "pair_handshake"}, rho: 0.88, gap: 0.3,
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// The right hands meet low between the right shoulders, palms inward and thumbs up, and pump three times.
			return palmToPalm(at, 0.20, 0.36, 0.70, 0.84, meeting(-0.62, 0.06, 3, at(0.38), at(0.68)), tvec(1, 0, 0), tvec(0, -0.25, 1), tvec(-0.4, -1, -0.3), bs)
		},
		events: func(at func(float64) float64, release, _ float64) []animcore.GaitEvent {
			return pairEvents(at, release, "contact", 0.36, "release", nil)
		},
	},
	PairHighFive: {
		roles: [2]string{"pair_high_five", "pair_high_five"}, rho: 0.9, gap: 0.3,
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// The raised right hands slap palm to palm above and between the shoulders.
			return palmToPalm(at, 0.24, 0.40, 0.45, 0.60, meeting(0.5, 0, 0, 0, 0), tvec(0.2, 0, 1), tvec(0, 1, 0), tvec(-0.8, -0.4, 0.1), bs)
		},
		events: func(at func(float64) float64, release, _ float64) []animcore.GaitEvent {
			return pairEvents(at, release, "contact", 0.40, "release", nil)
		},
	},
	PairHug: {
		roles: [2]string{"pair_hug_a", "pair_hug_b"}, gap: 0.01,
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// A's arms go round B's upper back, B's round A's lower back, each hand flat on the back beside the spine with its fingers toward it.
			back := func(holder int, high bool) func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
					joint := func(o *pairBody) int { return o.chest }
					if !high {
						joint = func(o *pairBody) int { return o.spine }
					}
					return onBody(holder, joint, func(o *pairBody) math3d.Vec3 {
						h0 := o.g.rp.RestG[o.g.hips].Pos
						y := float64(o.g.rp.RestG[o.chest].Pos.Y) - 0.02*o.g.S
						depth := o.chestBack
						if !high {
							y = float64(o.g.rp.RestG[o.spine].Pos.Y) + 0.08*o.g.S
							depth = 0.9 * o.chestBack
						}
						return tvec(float64(h0.X)-side*0.45*o.chestHalf, y, float64(h0.Z)-depth)
					}, tvec(0, 0, 1), tvec(-side, 0, 0))
				}
			}
			cs := bothHands(0, at, 0.22, 0.40, 0.74, 0.88, "contact", "release", tvec(0.9, 0.2, 0.2), back(0, true))
			return append(cs, bothHands(1, at, 0.22, 0.40, 0.74, 0.88, "contact", "release", tvec(0.9, -0.1, 0.2), back(1, false))...)
		},
		events: func(at func(float64) float64, release, _ float64) []animcore.GaitEvent {
			return pairEvents(at, release, "contact", 0.40, "release", nil)
		},
	},
	PairTakedown: {
		roles: [2]string{"pair_takedown_a", GaitKnockdown}, delay: 0.40, dir: "front", rho: 0.8, gap: 0.05, letGo: true,
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// Both palms flat on B's chest, fingers up, shoving it back.
			return bothHands(0, at, 0.22, 0.34, 0.47, 0.58, "contact", "release", tvec(0.5, -1, -0.3), func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return onBody(0, func(o *pairBody) int { return o.chest }, func(o *pairBody) math3d.Vec3 {
					h0 := o.g.rp.RestG[o.g.hips].Pos
					return tvec(float64(h0.X)-side*0.4*o.chestHalf, float64(o.g.rp.RestG[o.chest].Pos.Y)-0.04*o.g.S, float64(h0.Z)+0.92*o.chestFront)
				}, tvec(0, 0, -1), tvec(0, 1, 0.2))
			})
		},
		events: func(at func(float64) float64, release, fall float64) []animcore.GaitEvent {
			return pairEvents(at, release, "contact", 0.34, "impact", 0.40, "release", nil, "fall_impact", fall/at(1))
		},
	},
	PairThrow: {
		roles: [2]string{"pair_throw_a", GaitKnockdown}, delay: 0.40, dir: "right", distance: 0.8, rho: 0.72, gap: 0.03, letGo: true,
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// Both hands grip B's collar high on the chest, then pull it over and down across A's right hip.
			return bothHands(0, at, 0.14, 0.28, 0.60, 0.72, "grab", "release", tvec(0.5, -1, -0.2), func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return onBody(0, func(o *pairBody) int { return o.chest }, func(o *pairBody) math3d.Vec3 {
					h0 := o.g.rp.RestG[o.g.hips].Pos
					return tvec(float64(h0.X)-side*0.35*o.chestHalf, float64(o.g.rp.RestG[o.chest].Pos.Y)+0.06*o.g.S, float64(h0.Z)+0.85*o.chestFront)
				}, tvec(0, 0, -1), tvec(0, 1, 0))
			})
		},
		events: func(at func(float64) float64, release, fall float64) []animcore.GaitEvent {
			return pairEvents(at, release, "grab", 0.28, "throw", 0.40, "release", nil, "fall_impact", fall/at(1))
		},
	},
	PairLift: {
		roles: [2]string{"pair_lift_a", "pair_lift_b"}, gap: 0.03,
		liftB: func(S, D float64) func(t float64) float64 {
			// B rises a fifth of its legs off the ground between the lift and the landing, held up in between.
			return func(t float64) float64 {
				x := t / D
				switch {
				case x <= 0.32 || x >= 0.80:
					return 0
				case x < 0.52:
					return 0.2 * S * animcore.Ease((x-0.32)/0.2)
				case x <= 0.66:
					return 0.2 * S
				}
				return 0.2 * S * (1 - animcore.Ease((x-0.66)/0.14))
			}
		},
		contacts: func(bs [2]*pairBody, at func(float64) float64, D float64) []*pairContact {
			// A's hands hold B's waist at its sides, fingers toward its back; B's rest on A's shoulders.
			cs := bothHands(0, at, 0.14, 0.30, 0.86, 0.96, "grab", "release", tvec(0.7, -0.8, -0.3), func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return onBody(0, func(o *pairBody) int { return o.spine }, func(o *pairBody) math3d.Vec3 {
					h0 := o.g.rp.RestG[o.g.hips].Pos
					return tvec(float64(h0.X)-side*o.hipsHalf, float64(h0.Y)+0.14*o.g.S, float64(h0.Z))
				}, tvec(side, 0, 0), tvec(0, 0, 1))
			})
			return append(cs, bothHands(1, at, 0.14, 0.30, 0.86, 0.96, "grab", "release", tvec(0.6, -0.6, 0), func(hand int, side float64) func(b [2]*pairBody, t float64) (math3d.Vec3, math3d.Vec3, math3d.Vec3) {
				return onBody(1, func(o *pairBody) int { return o.chest }, func(o *pairBody) math3d.Vec3 {
					sh := o.g.rp.RestG[o.arms[hand^1].Upper].Pos
					return sh.Add(tvec(side*0.02*o.g.S, 0.05*o.g.S, 0))
				}, tvec(0, -1, 0), tvec(0, 0, 1))
			})...)
		},
		events: func(at func(float64) float64, release, _ float64) []animcore.GaitEvent {
			return pairEvents(at, release, "grab", 0.30, "lift", 0.32, "land", 0.80, "release", nil)
		},
	},
}

// newPairRole keys one character of a pair: its arms reaching toward what its hands hold, where IK takes them on, and its body leaning into the pair, stepping in and back where the pair closes up.
func newPairRole(a *action, p *animcore.GaitParams, o animcore.GaitOptions, S, froude float64) (*action, *animcore.GaitParams, error) {
	a.duration = o.Duration
	a.both = true
	a.side, a.sideName = -1, "right"
	switch o.Kind {
	case "pair_handshake":
		a.both = false
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.2, flex: 20, abd: 4, elbow: 30, oelbow: 10, lean: 2, flow: true},
			{t: 0.36, flex: 40, abd: 6, elbow: 45, oelbow: 12, lean: 5, drop: 0.01, headPitch: -4, hand: 0.3, jaw: 2},
			{t: 0.70, flex: 40, abd: 6, elbow: 45, oelbow: 12, lean: 5, drop: 0.01, headPitch: -4, hand: 0.3, jaw: 2},
			{t: 0.86, flex: 12, elbow: 22, oelbow: 9, lean: 1, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
	case "pair_high_five":
		a.both = false
		a.keys = []actionKey{
			{t: 0, elbow: restElbow, oelbow: restElbow},
			{t: 0.24, flex: 125, abd: 18, elbow: 75, wrist: -25, oelbow: 12, lean: -3, headPitch: 10, hand: -0.45, lookPitch: 4},
			{t: 0.40, flex: 118, abd: 12, elbow: 18, wrist: -15, oelbow: 14, lean: 6, drop: 0.02, shift: 0.03, headPitch: 8, hand: -0.45, jaw: 5, easeIn: true},
			{t: 0.48, flex: 110, abd: 18, elbow: 28, oelbow: 14, lean: 5, drop: 0.02, shift: 0.03, headPitch: 6, hand: -0.3, flow: true},
			{t: 0.62, flex: 70, abd: 40, elbow: 40, oelbow: 12, lean: 3, drop: 0.01, flow: true},
			{t: 0.80, flex: 18, abd: 14, elbow: 22, oelbow: 10, lean: 1, flow: true},
			{t: 1, elbow: restElbow, oelbow: restElbow},
		}
	case "pair_hug_a", "pair_hug_b":
		// Standing close, each shifts its weight in, leans in from the hips and wraps its arms round the other, the head turned and tipped to its left past the other's, and lets go. The feet stay put: bent knees set a standing pair as close as a hug brings them.
		flex := 72.0
		if o.Kind == "pair_hug_b" {
			flex = 55
		}
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.22, flex: 0.75 * flex, abd: 30, elbow: 40, lean: 3, shift: 0.02, hand: -0.2, flow: true},
			{t: 0.40, flex: flex, abd: 28, elbow: 75, wrist: 10, lean: 6, shift: 0.03, bend: -5, headYaw: 30, headPitch: -6, headRoll: -12, hand: 0.25, blink: 0.5, jaw: 1},
			{t: 0.74, flex: flex, abd: 28, elbow: 75, wrist: 10, lean: 6, shift: 0.03, bend: -5, headYaw: 30, headPitch: -6, headRoll: -12, hand: 0.25, blink: 0.5, jaw: 1},
			{t: 0.88, flex: 20, abd: 10, elbow: 25, lean: 2, shift: 0.01, flow: true},
			{t: 1, elbow: restElbow},
		}
	case "pair_takedown_a":
		// A winds up, steps in on the right foot and drives both palms into B's chest, follows through and brings the left foot up.
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.22, flex: 25, abd: 14, elbow: 80, wrist: -25, lean: -3, drop: 0.04, shift: -0.03, hand: -0.25, jaw: 2},
			{t: 0.34, flex: 60, abd: 14, elbow: 60, wrist: -45, lean: 6, drop: 0.06, shift: 0.05, hand: -0.45, flow: true},
			{t: 0.40, flex: 80, abd: 10, elbow: 12, wrist: -50, lean: 16, drop: 0.07, shift: 0.08, hand: -0.45, jaw: 6, blink: 0.3, easeIn: true},
			{t: 0.50, flex: 72, abd: 10, elbow: 16, wrist: -40, lean: 13, drop: 0.06, shift: 0.10, hand: -0.4, flow: true},
			{t: 0.80, flex: 15, abd: 5, elbow: 22, lean: 3, drop: 0.01, shift: 0.14, hand: 0.05, flow: true},
			{t: 1, elbow: restElbow, shift: 0.16},
		}
		a.steps = []actionStep{{side: -1, lift: 0.26, plant: 0.38, to: 0.16}, {side: 1, lift: 0.62, plant: 0.80, to: 0.16}}
	case "pair_throw_a":
		// A grips B's collar, sinks its hips and turns to its right, pulling B over its hip and down, and straightens.
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.16, flex: 40, abd: 10, elbow: 50, lean: 3, hand: -0.2, flow: true},
			{t: 0.28, flex: 58, abd: 12, elbow: 78, wrist: -10, lean: 5, drop: 0.03, hand: 0.55},
			{t: 0.40, flex: 50, abd: 14, elbow: 85, wrist: -10, yaw: -20, hipsYaw: -15, lean: 10, drop: 0.10, hand: 0.55},
			{t: 0.52, flex: 30, abd: 20, elbow: 70, yaw: -45, hipsYaw: -30, lean: 28, drop: 0.10, hand: 0.55, jaw: 5, easeIn: true},
			{t: 0.62, flex: 20, abd: 18, elbow: 55, yaw: -50, hipsYaw: -32, lean: 32, drop: 0.11, hand: 0.3, flow: true},
			{t: 0.82, flex: 8, abd: 8, elbow: 30, yaw: -15, hipsYaw: -10, lean: 10, drop: 0.05, flow: true},
			{t: 1, elbow: restElbow},
		}
	case "pair_lift_a":
		// A bends its knees to take B's waist, straightens lifting it, holds it up and sets it down.
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.14, flex: 35, abd: 20, elbow: 40, lean: 4, drop: 0.04, hand: -0.1, flow: true},
			{t: 0.30, flex: 45, abd: 28, elbow: 80, lean: 8, drop: 0.06, hand: 0.3},
			{t: 0.52, flex: 65, abd: 30, elbow: 90, lean: 2, drop: 0.03, hand: 0.4},
			{t: 0.66, flex: 65, abd: 30, elbow: 90, lean: 2, drop: 0.03, hand: 0.4},
			{t: 0.80, flex: 45, abd: 28, elbow: 80, lean: 7, drop: 0.06, hand: 0.3},
			{t: 0.92, flex: 25, abd: 15, elbow: 35, lean: 3, drop: 0.03, flow: true},
			{t: 1, elbow: restElbow},
		}
	case "pair_lift_b":
		// B puts its hands on A's shoulders, dips to spring as A lifts, rides up looking down at A, and lands.
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.14, flex: 30, abd: 15, elbow: 30, lean: 2, flow: true},
			{t: 0.30, flex: 55, abd: 20, elbow: 50, lean: 10, drop: 0.02, hand: 0.2},
			{t: 0.52, flex: 40, abd: 25, elbow: 60, lean: 8, headPitch: -8, hand: 0.2},
			{t: 0.66, flex: 40, abd: 25, elbow: 60, lean: 8, headPitch: -8, hand: 0.2},
			{t: 0.80, flex: 55, abd: 20, elbow: 50, lean: 10, drop: 0.02, hand: 0.2},
			{t: 0.92, flex: 20, abd: 10, elbow: 25, lean: 2, flow: true},
			{t: 1, elbow: restElbow},
		}
	default:
		return nil, nil, fmt.Errorf("clip: unknown pair role %q", o.Kind)
	}
	a.eventSpecs = footsteps(a.steps)
	return a, p, nil
}
