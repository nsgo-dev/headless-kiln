package animbvh

import (
	"fmt"
	"math"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Traversal clip kinds: a vault over a low obstacle, a mantle onto a ledge (low with a hop into support, high with a jump to the edge and the feet on the wall), a jump up to hang from a ledge, and a shimmy along it while hanging.
const (
	GaitVault     = "vault"
	GaitMantle    = "mantle"
	GaitLedgeHang = "ledge_hang"
	GaitShimmy    = "shimmy"
)

// TraversalKinds are the traversal clip kinds, in the order the command lists them.
var TraversalKinds = []string{GaitVault, GaitMantle, GaitLedgeHang, GaitShimmy}

// isTraversal reports whether kind is a traversal clip, posed against an obstacle by poseTraversal.
func isTraversal(kind string) bool {
	switch kind {
	case GaitVault, GaitMantle, GaitLedgeHang, GaitShimmy:
		return true
	}
	return false
}

// traversal is the plan of a traversal clip in model space: the obstacle, a box across X from front to front+depth along Z and height metres above the ground, and the tracks the hips and each foot and hand follow. Track times are fractions of the clip until quantize makes them seconds.
type Traversal struct {
	Height, Depth, Front, Ground float64 `json:"-" yaml:"-" xml:"-"`
	variant                      string
	hips                         travTrack
	// feet are indexed as the gait's legs, hands 0 left and 1 right.
	feet, hands [2]travLimb
	// reach is how far each arm reaches, shoulder to hand joint, when it holds a contact.
	reach [2]float64
}

// travLimb is one foot's or hand's path: where it is (for a hand, its IK target), how much a hand follows it rather than its keyed swing, and the spans it holds a contact.
type travLimb struct {
	pos, weight travTrack
	plants      []travPlant
}

// travPlant is a contact held from t0 to t1 at at: a foot on the ground, the wall or the top, a hand on the top edge.
type travPlant struct {
	t0, t1 float64
	at     math3d.Vec3
}

// down reports whether the limb holds a contact at t, and where.
func (l *travLimb) down(t float64) (math3d.Vec3, bool) {
	for _, p := range l.plants {
		if t >= p.t0-1e-9 && t <= p.t1+1e-9 {
			return p.at, true
		}
	}
	return math3d.Vec3{}, false
}

// plant holds the limb at p from t0 to t1, keying both ends.
func (l *travLimb) plant(t0, t1 float64, p math3d.Vec3) {
	l.plants = append(l.plants, travPlant{t0: t0, t1: t1, at: p})
	l.pos.Key(t0, p)
	l.pos.Key(t1, p)
}

// travTrack is a path through keys, interpolated per component by a monotone cubic (Fritsch and Carlson's PCHIP): it passes each key with a continuous velocity, never overshoots a key, holds still between equal keys and starts and ends at rest. A path built from keys that each stay clear of the obstacle so stays clear between them.
type travTrack struct {
	t []float64
	p []math3d.Vec3
	m [][3]float64
}

// key adds p at t, after the last key; a key at or before the last one replaces nothing and is dropped.
func (tr *travTrack) Key(t float64, p math3d.Vec3) {
	if n := len(tr.t); n > 0 && t <= tr.t[n-1]+1e-9 {
		if math.Abs(t-tr.t[n-1]) <= 1e-9 {
			tr.p[n-1] = p
		}
		return
	}
	tr.t = append(tr.t, t)
	tr.p = append(tr.p, p)
}

// scale makes the key times seconds of a clip d seconds long and sets the slopes.
func (tr *travTrack) Scale(d float64) {
	for i := range tr.t {
		tr.t[i] *= d
	}
	n := len(tr.t)
	tr.m = make([][3]float64, n)
	for c := range 3 {
		for i := 1; i < n-1; i++ {
			h0, h1 := tr.t[i]-tr.t[i-1], tr.t[i+1]-tr.t[i]
			d0 := (comp(tr.p[i], c) - comp(tr.p[i-1], c)) / h0
			d1 := (comp(tr.p[i+1], c) - comp(tr.p[i], c)) / h1
			if d0*d1 <= 0 {
				continue
			}
			tr.m[i][c] = 3 * (h0 + h1) / ((2*h1+h0)/d0 + (h1+2*h0)/d1)
		}
	}
}

// at returns the path at t, held at its ends.
func (tr *travTrack) At(t float64) math3d.Vec3 {
	n := len(tr.t)
	if n == 0 {
		return math3d.Vec3{}
	}
	if t <= tr.t[0] {
		return tr.p[0]
	}
	if t >= tr.t[n-1] {
		return tr.p[n-1]
	}
	i := sort.SearchFloat64s(tr.t, t) - 1
	h := tr.t[i+1] - tr.t[i]
	x := (t - tr.t[i]) / h
	x2, x3 := x*x, x*x*x
	var out [3]float64
	for c := range 3 {
		out[c] = (2*x3-3*x2+1)*comp(tr.p[i], c) + (x3-2*x2+x)*h*tr.m[i][c] + (-2*x3+3*x2)*comp(tr.p[i+1], c) + (x3-x2)*h*tr.m[i+1][c]
	}
	return math3d.Vec3{X: float32(out[0]), Y: float32(out[1]), Z: float32(out[2])}
}

// scalar keys a one-component track.
func (tr *travTrack) scalar(t, v float64) { tr.Key(t, math3d.Vec3{X: float32(v)}) }

func comp(v math3d.Vec3, c int) float64 {
	switch c {
	case 0:
		return float64(v.X)
	case 1:
		return float64(v.Y)
	}
	return float64(v.Z)
}

func tvec(x, y, z float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)}
}

// travRig is the rest geometry a traversal is planned on.
type travRig struct {
	S        float64
	hips     math3d.Vec3
	ankle    [2]math3d.Vec3
	hipJoint [2]math3d.Vec3 // each leg's UpperLeg joint at rest
	legLen   [2]float64
	// ground is the floor's height, toe and heel how far the soles reach ahead of and behind the ankles, ankleZ the foremost ankle.
	ground, toe, heel, ankleZ float64
	// shoulder is each arm's UpperArm joint at rest, 0 left and 1 right, armLen its shoulder-to-hand length; torso is how far the shoulders stand above the hips.
	shoulder [2]math3d.Vec3
	armLen   [2]float64
	torso    float64
}

// Traversal margins in leg lengths: how far a foot keeps clear of the obstacle, and how far behind its top edge a hand lands.
const (
	travClear = 0.04
	travInset = 0.06
)

// handReach is the share of an arm's length the shoulder may be from a hand holding a contact, so the elbow never locks.
const handReach = 0.94

// travFold is the share of an arm's length the shoulder stays from a hand holding a contact, so the elbow never folds shut.
const travFold = 0.3

// newTravRig measures g's rig for a traversal and fails without two complete arms.
func newTravRig(g *gaitPose) (travRig, error) {
	rp := g.rp
	r := travRig{S: g.S, hips: rp.RestG[g.hips].Pos, toe: math.Inf(-1), heel: math.Inf(-1), ankleZ: math.Inf(-1)}
	for i, l := range g.legs {
		r.ankle[i] = l.Ankle
		r.hipJoint[i] = rp.RestG[l.Upper].Pos
		r.legLen[i] = l.Length
		r.ground += float64(l.SoleY) / 2
		r.toe = max(r.toe, l.ToeZ())
		r.heel = max(r.heel, l.HeelZ())
		r.ankleZ = max(r.ankleZ, float64(l.Ankle.Z))
	}
	var have [2]bool
	for _, a := range g.arms {
		i := animcore.HandIndex(a)
		if a.Lower < 0 || a.Hand < 0 {
			continue
		}
		have[i] = true
		r.shoulder[i] = rp.RestG[a.Upper].Pos
		r.armLen[i] = a.Length
	}
	for i, side := range []string{"Left", "Right"} {
		if !have[i] {
			return r, fmt.Errorf("clip %s: the rig maps no bones to %sUpperArm, %sLowerArm and %sHand, which a traversal plants on the obstacle; name them in a boneMap file passed with -map", g.Act.kind, side, side, side)
		}
	}
	r.torso = float64(r.shoulder[0].Y+r.shoulder[1].Y)/2 - float64(r.hips.Y)
	return r, nil
}

// armLength is the mean of the arms' lengths.
func (r travRig) armLength() float64 { return (r.armLen[0] + r.armLen[1]) / 2 }

// hipHeight is how far the hips stand above the ground.
func (r travRig) hipHeight() float64 { return float64(r.hips.Y) - r.ground }

// reachHips lowers hips, if need be, until leg i reaches foot with 0.96 of its length.
func (r travRig) reachHips(hips math3d.Vec3, i int, foot math3d.Vec3) math3d.Vec3 {
	off := r.hipJoint[i].Sub(r.hips)
	j := hips.Add(off)
	dx, dz := float64(j.X-foot.X), float64(j.Z-foot.Z)
	reach := 0.96 * r.legLen[i]
	h := reach*reach - dx*dx - dz*dz
	if h <= 0 {
		return hips
	}
	if top := float64(foot.Y) + math.Sqrt(h) - float64(off.Y); float64(hips.Y) > top {
		hips.Y = float32(top)
	}
	return hips
}

// hangY is the hips' height hanging from hands at handZ on a top edge at top, with the hips at hipsZ: the shoulders 0.92 of an arm's length from the hands.
func (r travRig) hangY(top, handZ, hipsZ float64) float64 {
	dz := handZ - hipsZ
	L := 0.92 * r.armLength()
	return top - math.Sqrt(max(0, L*L-dz*dz)) - r.torso
}

// planTraversal plans the traversal a poses on g's rig against an obstacle of the options' height and depth (each defaulting by kind), checking the rig can make it.
func (a *action) planTraversal(g *gaitPose, o animcore.GaitOptions) error {
	r, err := newTravRig(g)
	if err != nil {
		return err
	}
	S := r.S
	tv := &Traversal{Height: o.ObstacleHeight, Depth: o.ObstacleDepth, Ground: r.ground}
	a.both, a.intensity = true, 1
	froude := math.Sqrt(S / 0.9)
	for i := range 2 {
		tv.reach[i] = handReach * r.armLen[i]
	}
	switch a.kind {
	case GaitVault:
		if tv.Height <= 0 {
			tv.Height = 1.0 * S
		}
		if tv.Depth <= 0 {
			tv.Depth = 0.4 * S
		}
		if tv.Height < 0.3*S || tv.Height > 1.6*S {
			return fmt.Errorf("clip vault: -obstacle-height %.3g m is outside the %.3g to %.3g m this rig vaults (0.3 to 1.6 leg lengths)", tv.Height, 0.3*S, 1.6*S)
		}
		if tv.Depth > 1.5*S {
			return fmt.Errorf("clip vault: -obstacle-depth %.3g m is deeper than the %.3g m this rig clears in one vault (1.5 leg lengths); mantle onto it instead", tv.Depth, 1.5*S)
		}
		tv.planVault(r, a)
		if a.duration = o.Duration; a.duration <= 0 {
			a.duration = (1.45 + 0.3*tv.Depth/S) * froude
		}
	case GaitMantle:
		if tv.Height <= 0 {
			tv.Height = 1.2 * S
		}
		if tv.Depth <= 0 {
			tv.Depth = 1.0 * S
		}
		if tv.Height < 0.4*S {
			return fmt.Errorf("clip mantle: -obstacle-height %.3g m is a step, below the %.3g m (0.4 leg lengths) a mantle starts at", tv.Height, 0.4*S)
		}
		if need := r.heel + r.toe + 2*travClear*S; tv.Depth < need {
			return fmt.Errorf("clip mantle: -obstacle-depth %.3g m is shallower than the %.3g m the feet need to stand on top", tv.Depth, need)
		}
		if err := tv.planMantle(r, a); err != nil {
			return err
		}
		if a.duration = o.Duration; a.duration <= 0 {
			a.duration = 1.9 * froude
			if tv.variant == "high" {
				a.duration = 2.4 * froude
			}
		}
	case GaitLedgeHang, GaitShimmy:
		tv.Front = r.ankleZ + r.toe + 0.15*S
		handZ := tv.Front + travInset*S
		hipsZ := tv.Front - 0.15*S
		// below is how far the hanging hips are below the edge, dangle how far the hanging ankles are below the hips; the feet must hang clear of the ground.
		below := -r.hangY(0, handZ, hipsZ)
		ankleY := float64(r.ankle[0].Y)
		dangle := 0.97 * (float64(r.hips.Y) - ankleY)
		lowest := ankleY + 0.06*S + dangle + below - r.ground
		highest := float64(r.hips.Y) + 0.55*S - 0.06*S + below - r.ground
		if tv.Height <= 0 {
			tv.Height = max(2.3*S, lowest+0.1*S)
		}
		if tv.Depth <= 0 {
			tv.Depth = 0.5 * S
		}
		if tv.Depth < 2*travInset*S {
			return fmt.Errorf("clip %s: -obstacle-depth %.3g m is too thin for the hands to grip (at least %.3g m)", a.kind, tv.Depth, 2*travInset*S)
		}
		if tv.Height < lowest {
			return fmt.Errorf("clip %s: -obstacle-height %.3g m leaves the hanging feet on the ground; the ledge must be at least %.3g m high", a.kind, tv.Height, lowest)
		}
		hang := r.hangY(r.ground+tv.Height, handZ, hipsZ)
		if a.kind == GaitLedgeHang {
			if tv.Height > highest {
				return fmt.Errorf("clip ledge_hang: -obstacle-height %.3g m is out of reach of a standing jump; the ledge must be at most %.3g m high", tv.Height, highest)
			}
			tv.planHang(r, a, hang, hipsZ, handZ)
			if a.duration = o.Duration; a.duration <= 0 {
				a.duration = 1.7 * froude
			}
		} else {
			step := o.Distance
			if step <= 0 {
				step = 0.3 * S
			}
			if step > 0.8*S {
				return fmt.Errorf("clip shimmy: -distance %.3g m is a longer reach than one hand-over-hand move takes (at most %.3g m)", step, 0.8*S)
			}
			a.distance = step
			tv.planShimmy(r, a, hang, hipsZ, handZ, step)
			if a.duration = o.Duration; a.duration <= 0 {
				a.duration = 1.4 * froude
			}
		}
	}
	a.Trav = tv
	return nil
}

// planVault plans a two-handed vault: a dip, both hands planted on the near edge as the feet leave the ground, the legs tucked over the top, the hands pushing off, and a landing on the far side that settles to standing.
func (tv *Traversal) planVault(r travRig, a *action) {
	S, H, D := r.S, tv.Height, tv.Depth
	top := r.ground + H
	m := travClear * S
	tv.Front = r.ankleZ + r.toe + 0.3*S
	zf := tv.Front
	// The ankles clear the near edge with the toes, the far edge with the heels.
	zNear, zFar := zf-r.toe-m, zf+D+r.heel+m
	travel := zf + D + r.heel + 0.35*S - r.ankleZ
	h0 := r.hips
	hh := r.hipHeight()
	apexY := top + m + 0.45*hh
	tTake, tLand := 0.38, 0.68
	for i := range 2 {
		A := r.ankle[i]
		clear := float64(A.Y) + H + m
		land := A.Add(tvec(0, 0, travel))
		f := &tv.feet[i]
		f.plant(0, tTake, A)
		f.pos.Key(0.47, tvec(float64(A.X), clear, zNear))
		f.pos.Key(0.58, tvec(float64(A.X), clear, zFar))
		f.plant(tLand, 1, land)
	}
	take := tvec(float64(h0.X), float64(h0.Y)-0.05*S, zf-0.2*S)
	for i := range 2 {
		take = r.reachHips(take, i, r.ankle[i])
	}
	landHips := tvec(float64(h0.X), float64(h0.Y)-0.08*S, float64(h0.Z)+travel-0.05*S)
	for i := range 2 {
		landHips = r.reachHips(landHips, i, r.ankle[i].Add(tvec(0, 0, travel)))
	}
	tv.hips.Key(0, h0)
	tv.hips.Key(0.16, h0.Add(tvec(0, -0.16*S, 0.06*S)))
	tv.hips.Key(0.30, tvec(float64(h0.X), float64(h0.Y)-0.06*S, min(float64(h0.Z)+0.12*S, zf-0.3*S)))
	tv.hips.Key(tTake, take)
	tv.hips.Key(0.52, tvec(float64(h0.X), apexY, zf+D/2))
	tv.hips.Key(tLand, landHips)
	tv.hips.Key(0.80, tvec(float64(h0.X), float64(h0.Y)-0.2*S, float64(h0.Z)+travel))
	tv.hips.Key(1, h0.Add(tvec(0, 0, travel)))
	for i := range 2 {
		h := &tv.hands[i]
		at := tvec(float64(r.shoulder[i].X), top, zf+travInset*S)
		h.plant(0.30, 0.44, at)
		h.weight.scalar(0.16, 0)
		h.weight.scalar(0.30, 1)
		h.weight.scalar(0.44, 1)
		h.weight.scalar(0.54, 0)
	}
	a.keys = []actionKey{
		{t: 0, elbow: restElbow},
		{t: 0.16, flex: 35, abd: 10, elbow: 30, lean: 18, hipsPitch: 8, headPitch: 10, lookPitch: -8, hand: 0.1},
		{t: 0.30, flex: 70, abd: 14, elbow: 20, lean: 38, hipsPitch: 18, headPitch: 26, lookPitch: -12, hand: -0.3},
		{t: 0.44, flex: 40, abd: 18, elbow: 12, lean: 44, hipsPitch: 26, headPitch: 30, lookPitch: -6, hand: -0.3},
		{t: 0.56, flex: 95, abd: 30, elbow: 35, lean: 20, hipsPitch: 16, headPitch: 14, hand: -0.2, jaw: 3, flow: true},
		{t: 0.68, flex: 55, abd: 22, elbow: 30, lean: 20, hipsPitch: 8, headPitch: 6, lookPitch: 4},
		{t: 0.80, flex: 25, abd: 10, elbow: 28, lean: 24, hipsPitch: 10, headPitch: 8},
		{t: 1, elbow: restElbow},
	}
}

// planMantle plans climbing onto a ledge and standing on it. A low ledge, up to a little above the hips, takes the hands on its edge, bent over it as far as its height needs, while the right foot steps onto the top and the body rises over it; a high one takes a jump to its edge with the feet braced on the wall, a pull up into support on straight arms, and the right foot stepping up beside the hands. Either way the left foot joins the right and the body stands.
func (tv *Traversal) planMantle(r travRig, a *action) error {
	S, H, D := r.S, tv.Height, tv.Depth
	top := r.ground + H
	m := travClear * S
	tv.Front = r.ankleZ + r.toe + 0.12*S
	zf := tv.Front
	zNear := zf - r.toe - m
	h0 := r.hips
	x0 := float64(h0.X)
	hh := r.hipHeight()
	handZ := zf + travInset*S
	inset := min(0.3*S, D-r.heel-r.toe-2*m)
	zEnd := zf + r.heel + m + inset
	travel := zEnd - r.ankleZ
	final := h0.Add(tvec(0, H, travel))
	end := [2]math3d.Vec3{r.ankle[0].Add(tvec(0, H, travel)), r.ankle[1].Add(tvec(0, H, travel))}
	clear := func(i int) math3d.Vec3 {
		return tvec(float64(r.ankle[i].X), float64(r.ankle[i].Y)+H+m, zNear)
	}
	tv.variant = "low"
	if H > 1.15*hh {
		tv.variant = "high"
	}
	tv.hips.Key(0, h0)
	tv.hips.Key(0.12, h0.Add(tvec(0, -0.12*S, 0.03*S)))
	var tPlant, tRelease float64
	if tv.variant == "low" {
		// The lower the edge, the further the body bends over it to keep the hands on it.
		leanDeg := min(60, max(30, 30+40*(1-H/hh)))
		lean := leanDeg * math.Pi / 180
		hold := top + 0.9*r.armLength() - math.Cos(lean)*r.torso
		bentZ := handZ - math.Sin(lean)*r.torso - 0.1*S
		tPlant, tRelease = 0.26, 0.64
		tv.feet[0].plant(0, 0.62, r.ankle[0])
		tv.feet[1].plant(0, 0.30, r.ankle[1])
		tv.feet[1].pos.Key(0.42, clear(1))
		tv.feet[1].plant(0.52, 1, end[1])
		tv.feet[0].pos.Key(0.74, clear(0))
		tv.feet[0].plant(0.88, 1, end[0])
		plant := tvec(x0, min(float64(h0.Y)-0.08*S, hold), bentZ)
		plant = r.reachHips(r.reachHips(plant, 0, r.ankle[0]), 1, r.ankle[1])
		lift := r.reachHips(plant.Add(tvec(0, 0, 0.03*S)), 0, r.ankle[0])
		step := r.reachHips(r.reachHips(tvec(x0, min(float64(h0.Y)-0.06*S, hold), bentZ+0.08*S), 0, r.ankle[0]), 1, end[1])
		// The hips rise behind the edge while the left foot still pushes, cross it as the hands let go, and come up over the right foot.
		push := tvec(x0, min(float64(h0.Y), hold+0.1*S), min(bentZ+0.16*S, zf-0.12*S))
		push = r.reachHips(r.reachHips(push, 0, r.ankle[0]), 1, end[1])
		cross := r.reachHips(tvec(x0, max(float64(push.Y), top+0.3*hh), zf+0.04*S), 1, end[1])
		rise := r.reachHips(tvec(x0, top+0.62*hh, float64(h0.Z)+travel-0.1*S), 1, end[1])
		stand := tvec(x0, top+0.92*hh, float64(h0.Z)+travel-0.02*S)
		stand = r.reachHips(r.reachHips(stand, 0, end[0]), 1, end[1])
		tv.hips.Key(tPlant, plant)
		tv.hips.Key(0.40, lift)
		tv.hips.Key(0.52, step)
		tv.hips.Key(0.62, push)
		tv.hips.Key(0.72, cross)
		tv.hips.Key(0.82, rise)
		tv.hips.Key(0.92, stand)
		tv.hips.Key(1, final)
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.12, flex: 25, abd: 8, elbow: 35, lean: 12, headPitch: 14, lookPitch: 8, hand: 0.1},
			{t: tPlant, flex: 60, abd: 14, elbow: 25, lean: leanDeg, hipsPitch: 0.4 * leanDeg, headPitch: 0.8 * leanDeg, lookPitch: 4, hand: -0.3},
			{t: 0.52, flex: 45, abd: 16, elbow: 20, lean: leanDeg, hipsPitch: 0.5 * leanDeg, headPitch: 0.8 * leanDeg, lookPitch: -4, hand: -0.3, jaw: 4},
			{t: 0.62, flex: 35, abd: 14, elbow: 25, lean: leanDeg + 4, hipsPitch: 0.5 * leanDeg, headPitch: 0.8 * leanDeg, hand: -0.25},
			{t: 0.72, flex: 30, abd: 12, elbow: 30, lean: 38, hipsPitch: 22, headPitch: 28, hand: -0.1, flow: true},
			{t: 0.82, flex: 25, abd: 10, elbow: 35, lean: 28, hipsPitch: 16, headPitch: 20, hand: 0.1, flow: true},
			{t: 0.92, flex: 12, abd: 6, elbow: 22, lean: 10, hipsPitch: 6, headPitch: 6},
			{t: 1, elbow: restElbow},
		}
	} else {
		lean := 30 * math.Pi / 180
		supportY := top + 0.92*r.armLength() - math.Cos(lean)*r.torso
		support := tvec(x0, supportY, zf-0.12*S)
		tPlant, tRelease = 0.32, 0.74
		hipsZ := zf - 0.18*S
		hang := max(r.hangY(top, handZ, hipsZ), float64(h0.Y)-0.05*S)
		if hang > float64(h0.Y)+0.4*S {
			reach := H - (hang - float64(h0.Y) - 0.4*S)
			return fmt.Errorf("clip mantle: -obstacle-height %.3g m is out of reach of a standing jump; this rig mantles at most %.3g m", H, reach)
		}
		take := tvec(x0, float64(h0.Y), zf-0.25*S)
		for i := range 2 {
			take = r.reachHips(take, i, r.ankle[i])
		}
		catch := tvec(x0, hang, hipsZ)
		var wall [2]math3d.Vec3
		pull := tvec(x0, hang+0.35*(supportY-hang), zf-0.2*S)
		push := tvec(x0, hang+0.7*(supportY-hang), zf-0.16*S)
		for i := range 2 {
			A := r.ankle[i]
			wall[i] = tvec(float64(A.X), max(float64(A.Y)+0.12*S, hang-0.6*(float64(h0.Y)-float64(A.Y))), zNear-0.01*S)
			tv.feet[i].plant(0, 0.22, A)
		}
		tv.feet[0].plant(0.38, 0.50, wall[0])
		tv.feet[1].plant(0.38, 0.48, wall[1])
		tv.feet[1].pos.Key(0.58, clear(1))
		tv.feet[0].pos.Key(0.62, clear(0))
		tv.feet[1].plant(0.68, 1, end[1])
		tv.feet[0].plant(0.88, 1, end[0])
		for i := range 2 {
			catch = r.reachHips(catch, i, wall[i])
			pull = r.reachHips(pull, i, wall[i])
		}
		push = r.reachHips(push, 0, wall[0])
		over := r.reachHips(tvec(x0, supportY+0.04*S, zf+0.02*S), 1, end[1])
		squat := r.reachHips(tvec(x0, top+0.5*hh, float64(h0.Z)+travel-0.1*S), 1, end[1])
		tv.hips.Key(0.22, take)
		tv.hips.Key(tPlant, catch)
		tv.hips.Key(0.38, catch.Add(tvec(0, 0.04*S, 0)))
		tv.hips.Key(0.44, pull)
		tv.hips.Key(0.50, push)
		tv.hips.Key(0.58, support)
		tv.hips.Key(0.68, over)
		tv.hips.Key(0.80, squat)
		tv.hips.Key(0.90, tvec(x0, top+0.85*hh, float64(h0.Z)+travel-0.03*S))
		tv.hips.Key(1, final)
		a.keys = []actionKey{
			{t: 0, elbow: restElbow},
			{t: 0.12, flex: 25, abd: 8, elbow: 35, lean: 12, headPitch: 14, lookPitch: 8, hand: 0.1},
			{t: tPlant, flex: 150, abd: 14, elbow: 25, lean: 24, hipsPitch: 6, headPitch: 18, lookPitch: 4, hand: -0.3},
			{t: 0.58, flex: 20, abd: 16, elbow: 15, lean: 32, hipsPitch: 18, headPitch: 30, lookPitch: -4, hand: -0.3, jaw: 4},
			{t: 0.68, flex: 15, abd: 14, elbow: 20, lean: 36, hipsPitch: 24, headPitch: 32, lookPitch: -4, hand: -0.25},
			{t: 0.80, flex: 30, abd: 10, elbow: 35, lean: 34, hipsPitch: 26, headPitch: 28, hand: 0.1, flow: true},
			{t: 0.90, flex: 14, abd: 6, elbow: 22, lean: 14, hipsPitch: 10, headPitch: 10},
			{t: 1, elbow: restElbow},
		}
	}
	for i := range 2 {
		h := &tv.hands[i]
		h.plant(tPlant, tRelease, tvec(float64(r.shoulder[i].X), top, handZ))
		h.weight.scalar(tPlant-0.12, 0)
		h.weight.scalar(tPlant, 1)
		h.weight.scalar(tRelease, 1)
		h.weight.scalar(tRelease+0.1, 0)
	}
	return nil
}

// dangle is where leg i's ankle hangs below hips held at p, clear of a wall at front.
func (tv *Traversal) dangle(r travRig, i int, p math3d.Vec3) math3d.Vec3 {
	A := r.ankle[i]
	z := min(float64(p.Z)-0.05*r.S, tv.Front-r.toe-travClear*r.S-0.01*r.S)
	return tvec(float64(A.X-r.hips.X+p.X), float64(p.Y)-0.97*(float64(r.hips.Y)-float64(A.Y)), z)
}

// planHang plans a jump from standing below a ledge to hang from its edge: a crouch, the arms swinging up, a takeoff, both hands catching the edge at the top of the jump, and the body dropping and swinging to rest in the hang.
func (tv *Traversal) planHang(r travRig, a *action, hang, hipsZ, handZ float64) {
	S := r.S
	top := r.ground + tv.Height
	h0 := r.hips
	hangAt := tvec(float64(h0.X), hang, hipsZ)
	catch := hangAt.Add(tvec(0, 0.06*S, 0.02*S))
	dip := hangAt.Add(tvec(0, -0.03*S, -0.04*S))
	swing := hangAt.Add(tvec(0, 0.01*S, 0.03*S))
	take := tvec(float64(h0.X), float64(h0.Y)+0.02*S, float64(h0.Z)+0.5*(hipsZ-float64(h0.Z)))
	for i := range 2 {
		take = r.reachHips(take, i, r.ankle[i])
	}
	tv.hips.Key(0, h0)
	tv.hips.Key(0.18, h0.Add(tvec(0, -0.18*S, 0)))
	tv.hips.Key(0.30, take)
	tv.hips.Key(0.44, catch)
	tv.hips.Key(0.60, dip)
	tv.hips.Key(0.78, swing)
	tv.hips.Key(1, hangAt)
	for i := range 2 {
		f := &tv.feet[i]
		f.plant(0, 0.30, r.ankle[i])
		f.pos.Key(0.44, tv.dangle(r, i, catch).Add(tvec(0, 0.12*S, 0)))
		f.pos.Key(0.60, tv.dangle(r, i, dip))
		f.pos.Key(0.78, tv.dangle(r, i, swing))
		f.pos.Key(1, tv.dangle(r, i, hangAt))
		h := &tv.hands[i]
		h.plant(0.44, 1, tvec(float64(r.shoulder[i].X), top, handZ))
		h.weight.scalar(0.30, 0)
		h.weight.scalar(0.44, 1)
		h.weight.scalar(1, 1)
	}
	a.keys = []actionKey{
		{t: 0, elbow: restElbow},
		{t: 0.18, flex: -25, abd: 6, elbow: 20, lean: 14, hipsPitch: 6, headPitch: 18, lookPitch: 14, hand: 0.2},
		{t: 0.30, flex: 150, abd: 16, elbow: 20, lean: 2, headPitch: 22, lookPitch: 10, hand: -0.3, easeIn: true},
		{t: 0.44, flex: 170, abd: 18, elbow: 10, lean: -4, headPitch: 18, lookPitch: 6, hand: 0.5},
		{t: 0.60, flex: 170, abd: 18, elbow: 10, lean: -6, hipsPitch: -4, headPitch: 14, hand: 0.5},
		{t: 0.78, flex: 170, abd: 18, elbow: 10, lean: -2, hipsPitch: 3, headPitch: 14, hand: 0.5},
		{t: 1, flex: 170, abd: 18, elbow: 10, lean: -3, headPitch: 14, hand: 0.5},
	}
}

// planShimmy plans one hand-over-hand move along a ledge while hanging, step metres toward a.side: the leading hand lets go, slides along the edge and grips again as the hips follow halfway, then the trailing hand does the same and the hips arrive. It starts and ends in ledge_hang's last pose, moved along, so it loops with the move as root motion.
func (tv *Traversal) planShimmy(r travRig, a *action, hang, hipsZ, handZ, step float64) {
	S := r.S
	top := r.ground + tv.Height
	h0 := r.hips
	dir := a.side
	lead := 0
	if dir < 0 {
		lead = 1
	}
	hangAt := tvec(float64(h0.X), hang, hipsZ)
	along := func(f float64) math3d.Vec3 { return tvec(dir*step*f, 0, 0) }
	for _, k := range []struct{ t, f, y float64 }{{0, 0, 0}, {0.2, 0.05, 0.015}, {0.45, 0.5, 0}, {0.65, 0.55, 0.015}, {0.92, 1, 0}, {1, 1, 0}} {
		tv.hips.Key(k.t, hangAt.Add(along(k.f)).Add(tvec(0, k.y*S, 0)))
	}
	for i := range 2 {
		f := &tv.feet[i]
		for _, k := range []struct{ t, f float64 }{{0, 0}, {0.3, 0.15}, {0.55, 0.45}, {0.8, 0.65}, {1, 1}} {
			f.pos.Key(k.t, tv.dangle(r, i, hangAt).Add(along(k.f)))
		}
	}
	lift := 0.04 * S
	for i := range 2 {
		h := &tv.hands[i]
		at := tvec(float64(r.shoulder[i].X), top, handZ)
		t0, t1 := 0.50, 0.80
		if i == lead {
			t0, t1 = 0.05, 0.35
		}
		h.plant(0, t0, at)
		h.pos.Key((t0+t1)/2, at.Add(along(0.5)).Add(tvec(0, lift, 0)))
		h.plant(t1, 1, at.Add(along(1)))
		h.weight.scalar(0, 1)
		h.weight.scalar(1, 1)
	}
	a.loop = true
	s := dir
	a.keys = []actionKey{
		{t: 0, flex: 170, abd: 18, elbow: 10, lean: -3, headPitch: 14, hand: 0.5},
		{t: 0.2, flex: 170, abd: 18, elbow: 12, lean: -3, roll: 3 * s, sway: 0, headYaw: 8 * s, headPitch: 14, hand: 0.5},
		{t: 0.45, flex: 170, abd: 18, elbow: 10, lean: -3, roll: 1 * s, headYaw: 4 * s, headPitch: 14, hand: 0.5},
		{t: 0.65, flex: 170, abd: 18, elbow: 12, lean: -3, roll: -2 * s, headYaw: -3 * s, headPitch: 14, hand: 0.5},
		{t: 1, flex: 170, abd: 18, elbow: 10, lean: -3, headPitch: 14, hand: 0.5},
	}
}

// scale makes the plan's times seconds of a clip d seconds long and returns its contact events, snapped by snap: each hand and foot's plant and release, but for a plant the clip starts or ends in.
func (tv *Traversal) Scale(d float64, snap func(float64) float64) []animcore.GaitEvent {
	var events []animcore.GaitEvent
	tv.hips.Scale(d)
	limbs := []struct {
		l    *travLimb
		name string
		side string
	}{{&tv.hands[0], "hand", "left"}, {&tv.hands[1], "hand", "right"}, {&tv.feet[0], "foot", "left"}, {&tv.feet[1], "foot", "right"}}
	for _, lb := range limbs {
		lb.l.pos.Scale(d)
		lb.l.weight.Scale(d)
		for i := range lb.l.plants {
			p := &lb.l.plants[i]
			if p.t0 > 0 {
				events = append(events, animcore.GaitEvent{Time: animcore.R6(snap(p.t0 * d)), Name: lb.name + "_plant", Payload: lb.side})
			}
			if p.t1 < 1 {
				events = append(events, animcore.GaitEvent{Time: animcore.R6(snap(p.t1 * d)), Name: lb.name + "_release", Payload: lb.side})
			}
			p.t0, p.t1 = p.t0*d, p.t1*d
		}
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].Time < events[j].Time })
	return events
}

// handAt is where hand i reaches at t and how fully it follows that rather than its keyed swing, 0 to 1.
func (tv *Traversal) handAt(i int, t float64) (math3d.Vec3, float64) {
	h := &tv.hands[i]
	return h.pos.At(t), min(1, max(0, float64(h.weight.At(t).X)))
}

// poseTraversal poses a traversal at t: the upper body and the arms' swing from the keys, the hips and feet along their tracks, and the hips moved toward any hand holding the obstacle so far that its arm reaches it.
func (a *action) poseTraversal(g *gaitPose, t, drop float64) (animcore.BodyPose, [2]animcore.FootPose) {
	tv := a.Trav
	b, _ := a.poseKeyedBody(g, t)
	k := a.At(t)
	b.HipsPos = tv.hips.At(t).Add(tvec(0, -drop, 0))
	b.HipsRot = animcore.RotY(k.hipsYaw).Mul(animcore.RotX(k.hipsPitch)).Mul(animcore.RotZ(k.roll))
	var feet [2]animcore.FootPose
	for i := range g.legs {
		at := tv.feet[i].pos.At(t)
		_, down := tv.feet[i].down(t)
		feet[i] = animcore.FootPose{Ankle: at, Down: down}
		if down {
			feet[i].Contact = at
		}
	}
	held := false
	for i := range 2 {
		_, w := tv.handAt(i, t)
		held = held || w > 0
	}
	if !held {
		return b, feet
	}
	gl := g.rp.Globals(g.Apply(b))
	var shift math3d.Vec3
	for range 3 {
		for _, arm := range g.arms {
			i := animcore.HandIndex(arm)
			target, w := tv.handAt(i, t)
			if w <= 0 || arm.Lower < 0 || arm.Hand < 0 {
				continue
			}
			d := target.Sub(gl[arm.Upper].Pos.Add(shift))
			if over := float64(d.Len()) - tv.reach[i]; over > 0 {
				shift = shift.Add(d.Norm().Scale(float32(over * w)))
			} else if under := float64(d.Len()) - travFold*arm.Length; under < 0 && d.LenSq() > 1e-12 {
				// An arm folded tighter than this cannot hold the hand on its mark.
				shift = shift.Add(d.Norm().Scale(float32(under * w)))
			}
		}
	}
	// A planted foot keeps its leg's reach: the shift goes only as far as it allows.
	reaches := func(s float32) bool {
		for i, l := range g.legs {
			if feet[i].Down && float64(gl[l.Upper].Pos.Add(shift.Scale(s)).Sub(feet[i].Ankle).Len()) > 0.98*l.Length {
				return false
			}
		}
		return true
	}
	if !reaches(1) && reaches(0) {
		lo, hi := float32(0), float32(1)
		for range 16 {
			if mid := (lo + hi) / 2; reaches(mid) {
				lo = mid
			} else {
				hi = mid
			}
		}
		shift = shift.Scale(lo)
	}
	b.HipsPos = b.HipsPos.Add(shift)
	return b, feet
}

// solveHands turns each arm in local so its hand reaches the traversal's target at t, as far as the hand follows it, the elbow bending back and out, and turns a holding hand palm down with its fingers forward over the edge. It returns how far a hand holding a contact is from it.
func (g *gaitPose) solveHands(local []math3d.Transform, t float64) float64 {
	tv := g.Act.Trav
	rp := g.rp
	worst := 0.0
	for _, arm := range g.arms {
		if arm.Lower < 0 || arm.Hand < 0 {
			continue
		}
		i := animcore.HandIndex(arm)
		target, w := tv.handAt(i, t)
		if w <= 0 {
			continue
		}
		gl := rp.Globals(local)
		u, e, h := gl[arm.Upper].Pos, gl[arm.Lower].Pos, gl[arm.Hand].Pos
		goal := h.Lerp(target, float32(w))
		pole := e.Add(tvec(arm.Side*0.6*g.S, 0, -0.8*g.S))
		_, _, rootRot, midRot := anim3d.SolveTwoBoneIK(u, e, h, goal, pole)
		upperRot := rootRot.Mul(gl[arm.Upper].Rot).Norm()
		lowerRot := midRot.Mul(rootRot).Mul(gl[arm.Lower].Rot).Norm()
		local[arm.Upper].Rot = rp.ParentG(gl, arm.Upper).Rot.Inverse().Mul(upperRot).Norm()
		gl = rp.Globals(local)
		local[arm.Lower].Rot = rp.ParentG(gl, arm.Lower).Rot.Inverse().Mul(lowerRot).Norm()
		gl = rp.Globals(local)
		palm := animcore.RotZ(arm.Side * math.Pi / 2).Mul(animcore.RotX(-math.Pi / 2)).Mul(arm.Hang).Mul(rp.RestG[arm.Hand].Rot)
		rot := gl[arm.Hand].Rot.Slerp(palm, float32(w)).Norm()
		local[arm.Hand].Rot = rp.ParentG(gl, arm.Hand).Rot.Inverse().Mul(rot).Norm()
		if at, down := tv.hands[i].down(t); down {
			gl = rp.Globals(local)
			worst = max(worst, float64(gl[arm.Hand].Pos.Sub(at).Len()))
		}
	}
	return worst
}

// report records the traversal's obstacle and motion in rep.
func (tv *Traversal) Report(a *action, rep *animcore.GaitReport) {
	rep.ObstacleHeight, rep.ObstacleDepth, rep.ObstacleFront = animcore.R6(tv.Height), animcore.R6(tv.Depth), animcore.R6(tv.Front)
	rep.Variant, rep.Intensity = tv.variant, 0
	start, end := tv.hips.At(0), tv.hips.At(a.duration)
	d := end.Sub(start)
	rep.Distance = animcore.R6(math.Hypot(float64(d.X), float64(d.Z)))
	rep.Rise = animcore.R6(float64(d.Y))
	if a.kind == GaitShimmy {
		rep.Side = a.sideName
	}
}
