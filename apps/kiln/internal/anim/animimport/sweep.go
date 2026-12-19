package animimport

import (
	"fmt"
	"math"
	"path"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/cutscene"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// Thresholds of the sweep checks.
const (
	// NearLimitFrac is the ik-near-limit margin: a chain whose goal is within this fraction of its reach from full stretch (or full fold) is about to snap straight.
	NearLimitFrac = 0.02
	// IKErrorTol is the ik-error distance in metres between a chain's end and its goal once every track is evaluated.
	IKErrorTol = 1e-3
	// StraightBend is the |sine of the knee angle| below which a leg counts as straight: it has no knee side, so ik-flip neither starts nor ends a side there.
	StraightBend = 1e-3
	// SeamPosTol, SeamRotTolDeg and SeamScaleTol are the loop-seam and cycle-seam tolerances on a transform.
	SeamPosTol    = 1e-4
	SeamRotTolDeg = 0.01
	SeamScaleTol  = 1e-4
	// PivotOffFrac is the pivot-off-axis threshold, as a fraction of the spun geometry's radius.
	PivotOffFrac = 0.03
	// PivotLevelDeg is how far, in degrees, the off-axis offset of a spun object may turn in world space over the clip and still count as held level: a spin its ancestors cancel, such as a pedal counter-rotating against its crank, carries its geometry round without turning it, so it does not wobble.
	PivotLevelDeg = 45.0
)

// Analysis is what Sweep measured over every frame of the clip. Its JSON form is the "animation" object of kiln inspect; Tracks are emitted separately as "tracks".
type Analysis struct {
	FPS    int     `json:"fps"`
	Frames int     `json:"frames"`
	Loop   bool    `json:"loop"`
	Length float64 `json:"length"` // the cutscene's length in seconds
	// IK has one entry per clip of every ik track, in file order.
	IK []IKStats `json:"ik"`
	// Seam is the jump from the last frame back to frame 1, measured in world space over every object between the pose at t = length and the pose at t = 0. It is nil when the clip does not loop.
	Seam *SeamStats `json:"seam,omitempty"`
	// Tracks holds, for each id Sweep was asked to track, its world position at every frame: Tracks[id][n-1] is frame n.
	Tracks map[string][][3]float32 `json:"-"`
}

// IKStats summarises one clip of an ik track over the frames in which it holds at full weight. Frame lists are 1-based and ascending. Lengths are measured where NSGo Game solves the chain, in the space of the upper joint's parent, and are metres when that parent and its ancestors scale every axis alike (see chain.space).
type IKStats struct {
	Track           string  `json:"track"` // the track's id, else its name, else tracks[i]
	Field           string  `json:"field"` // the clip's path in the cutscene, tracks[i].clips[j]
	Frames          int     `json:"frames"`
	Reach           float32 `json:"reach"` // upper plus lower bone length
	Dist            Span    `json:"dist"`  // distance from the upper joint to the goal
	MaxError        float32 `json:"maxError"`
	ClampedFrames   []int   `json:"clampedFrames"`
	NearLimitFrames []int   `json:"nearLimitFrames"`
	FlipFrames      []int   `json:"flipFrames"`
	ErrorFrames     []int   `json:"errorFrames"`
}

// Span is a closed range of values.
type Span struct {
	Min float32 `json:"min"`
	Max float32 `json:"max"`
}

// SeamStats is the largest change of any object's world transform across the loop seam.
type SeamStats struct {
	MaxPosDelta   float32 `json:"maxPosDelta"` // metres
	MaxRotDeg     float32 `json:"maxRotDeg"`
	MaxScaleDelta float32 `json:"maxScaleDelta"`
}

// Sweep poses every frame of the clip with the timeline player and reports what would look wrong in the rendered animation, as warnings located in the cutscene or the animation file:
//   - pivot-off-axis: an object an animation spins (one rotation property keyed over at least a full turn) is not centred on its spin axis, so it wobbles; it carries a suggest.posDelta for the object. A spin its ancestors cancel, so that the object stays level in world space, does not wobble and is not reported.
//   - ik-unreachable, ik-near-limit, ik-flip and ik-error: per ik clip, with the frames they happen in.
//   - cycle-seam: an animation that loops inside its clip does not end where it starts, so it jumps each time it repeats.
//   - extrapolate-held: a track with a non-constant extrapolate mode in an animation a clip plays past its length without looping, so the track stops at length.
//   - loop-seam, when the clip loops: an object whose pose at t = length differs from t = 0, or a camera the pose at t = length is rendered through that is not where frame 1's is, the cutscene camera or the scene's.
//
// track lists object ids whose world position is recorded at every frame into Analysis.Tracks; an id the scene does not have is an error diagnostic. Sweep leaves the scene in the pose Load found it in. It returns nil, nil when c is nil.
func Sweep(c *Clip, track []string) (*Analysis, []diag.Diagnostic) {
	if c == nil {
		return nil, nil
	}
	w := &sweeper{c: c}
	a := &Analysis{FPS: c.FPS, Frames: c.Frames, Loop: c.Loop, Length: c.Length().Seconds()}
	tracked := w.trackNodes(track)
	if len(tracked) > 0 {
		a.Tracks = map[string][][3]float32{}
	}

	c.Reset()
	defer c.Reset()
	pivots := w.pivots()
	chains := w.chains()

	for n := 1; n <= c.Frames; n++ {
		t := c.Time(n)
		c.Pose(t)
		for i := range chains {
			chains[i].frame(n, t, c.Length())
		}
		for i := range pivots {
			pivots[i].frame()
		}
		for _, tn := range tracked {
			p := tn.node.WorldMatrix().TransformPoint(math3d.Vec3{}) // where it is drawn; see pos
			a.Tracks[tn.id] = append(a.Tracks[tn.id], [3]float32{p.X, p.Y, p.Z})
		}
	}
	a.IK = make([]IKStats, len(chains))
	for i := range chains {
		k := &chains[i]
		if c.Loop && k.wholeClip {
			k.wrap()
		}
		a.IK[i] = k.stats()
		w.ikDiags(k)
	}
	for i := range pivots {
		w.pivotDiag(&pivots[i])
	}
	w.cycleSeams()
	w.extrapolateHeld()
	if c.Loop {
		a.Seam = w.seam()
	}
	diag.Sort(w.ds)
	return a, w.ds
}

type sweeper struct {
	c  *Clip
	ds []diag.Diagnostic
}

// warn adds a warning located on field of the cutscene.
func (w *sweeper) warn(code, field, object, msg, fix string, frames []int) *diag.Diagnostic {
	return w.warnIn(w.c.File, w.c.Data, code, field, object, msg, fix, frames)
}

// warnIn adds a warning located on field of file, whose bytes are data.
func (w *sweeper) warnIn(file string, data []byte, code, field, object, msg, fix string, frames []int) *diag.Diagnostic {
	w.ds = append(w.ds, newDiag(diag.Warning, code, diag.StageSweep, file, data, field, object, msg, fix, frames))
	return &w.ds[len(w.ds)-1]
}

type trackedNode struct {
	id   string
	node *scene3d.Node
}

// trackNodes resolves the ids to track, in the order given and without repeats, reporting each unknown id.
func (w *sweeper) trackNodes(ids []string) []trackedNode {
	sc := w.c.sc
	var out []trackedNode
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		r := sc.LookupNode(id)
		if r.Node != nil {
			out = append(out, trackedNode{id, r.Node})
			continue
		}
		msg := fmt.Sprintf("cannot track %q: no object with that id in the scene", id)
		fix := "track an object id from the scene file, or a glTF model node as <object>/<node name>"
		switch {
		case r.Model != "":
			msg, fix = fmt.Sprintf("cannot track %q: %s", id, r.Problem), r.Fix
		case slices.Contains(sc.Skipped, id):
			msg = fmt.Sprintf("cannot track %q: it was left out of the build because it failed", id)
		}
		if r.Model == "" {
			if r.Fix != "" {
				fix = r.Fix
			} else if near := nearest(id, sc.Order); near != "" {
				fix = fmt.Sprintf("the nearest id is %q", near)
			}
		}
		w.ds = append(w.ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeAnimNodeMissing, Stage: diag.StageSweep, Object: id, Message: msg, Fix: fix})
	}
	return out
}

// keyed is one numeric track of an animation file the cutscene plays, with where it is.
type keyed struct {
	af     *animcore.AnimFile
	k      int    // index in af.Anim.Tracks
	object string // the object it moves
	track  int    // the cutscene track that plays it
	clip   int    // the clip of that track
}

// keyedTracks returns every numeric transform track of the animation files the cutscene plays, in cutscene order.
func (w *sweeper) keyedTracks() []keyed {
	var out []keyed
	for ti, tr := range w.c.Cutscene.Tracks {
		if tr.Kind != cutscene.TrackAnimation {
			continue
		}
		for ci, cl := range tr.Clips {
			af := w.c.anims[path.Clean(cl.Animation)]
			if af == nil {
				continue
			}
			for k := range af.Anim.Tracks {
				at := &af.Anim.Tracks[k]
				if len(at.Keys) == 0 || !slices.Contains(TransformProps, at.Property) {
					continue
				}
				out = append(out, keyed{af: af, k: k, object: cmpOr(at.Target, tr.Target), track: ti, clip: ci})
			}
		}
	}
	return out
}

// offAxis is an object an animation spins whose geometry is centred off its spin axis, and how far that offset turns in world space over the clip.
type offAxis struct {
	first  keyed
	id     string
	prop   string
	n      *scene3d.Node
	off    math3d.Vec3 // from the axis to the geometry's centre, in the object's own space
	delta  math3d.Vec3 // off in the parent's space at rest, the move that centres the geometry
	radius float64
	// dir is the offset's world direction at the first frame; minCos is the smallest cosine between it and the offset's world direction at any frame.
	dir    math3d.Vec3
	minCos float64
	posed  bool
}

// frame measures the offset's world direction in the current pose.
func (p *offAxis) frame() {
	d := p.n.WorldMatrix().TransformDir(p.off).Norm()
	if !p.posed {
		p.dir, p.minCos, p.posed = d, 1, true
		return
	}
	p.minCos = min(p.minCos, float64(d.Dot(p.dir)))
}

// pivots returns every object an animation spins whose geometry is centred off its spin axis. A spin is one of rotX, rotY and rotZ keyed over at least a full turn, with the object's other two rotation properties not keyed. It runs in the rest pose; the geometry's bounds are taken in the object's own space (spunBounds), so they do not depend on the pose. Whether the offset turns in world space is measured as the clip plays (offAxis.frame), and pivotDiag reports the ones that do.
func (w *sweeper) pivots() []offAxis {
	type spin struct {
		first    keyed
		props    []string
		min, max float64
	}
	spins := map[string]*spin{}
	var order []string
	for _, kt := range w.keyedTracks() {
		at := &kt.af.Anim.Tracks[kt.k]
		if !strings.HasPrefix(at.Property, "rot") {
			continue
		}
		s := spins[kt.object]
		if s == nil {
			s = &spin{first: kt, min: math.Inf(1), max: math.Inf(-1)}
			spins[kt.object] = s
			order = append(order, kt.object)
		}
		if !slices.Contains(s.props, at.Property) {
			s.props = append(s.props, at.Property)
		}
		for _, key := range at.Keys {
			s.min, s.max = min(s.min, float64(key.Value)), max(s.max, float64(key.Value))
		}
	}
	// spun maps every spun object to the property that spins it.
	spun := map[*scene3d.Node]string{}
	var ids []string
	for _, id := range order {
		s := spins[id]
		if len(s.props) != 1 || s.max-s.min < 2*math.Pi-1e-3 {
			continue
		}
		if n := w.c.node(id); n != nil {
			spun[n] = s.props[0]
			ids = append(ids, id)
		}
	}
	var out []offAxis
	for _, id := range ids {
		s, n := spins[id], w.c.node(id)
		b, ok := spunBounds(n, spun)
		if !ok || b.Empty() {
			continue
		}
		radius := float64(b.Size().Len()) / 2
		off := offAxisOf(b, spinAxis(n, s.props[0]))
		if radius == 0 || float64(off.Len()) <= PivotOffFrac*radius {
			continue
		}
		out = append(out, offAxis{first: s.first, id: id, prop: s.props[0], n: n, off: off, delta: n.Local.TransformDir(off), radius: radius})
	}
	return out
}

// spunBounds returns the bounds of the geometry under n in n's own space. A spun descendant turns on its own, as a pedal counter-rotates against its crank, so its geometry is not fixed to n: it counts with its bounds centred on its own spin axis, about the pivot that n carries round, and whether it is centred there is that descendant's own check. ok is false when n's world matrix is singular.
func spunBounds(n *scene3d.Node, spun map[*scene3d.Node]string) (b math3d.AABB, ok bool) {
	inv, ok := n.WorldMatrix().Inverse()
	if !ok {
		return b, false
	}
	b = math3d.AABBEmpty()
	var add func(d *scene3d.Node)
	add = func(d *scene3d.Node) {
		m := inv.Mul(d.WorldMatrix())
		if prop, isSpun := spun[d]; isSpun && d != n {
			if db, ok := spunBounds(d, spun); ok && !db.Empty() {
				off := offAxisOf(db, spinAxis(d, prop))
				b = b.Union(math3d.AABB{Min: db.Min.Sub(off), Max: db.Max.Sub(off)}.Transform(m))
			}
			return
		}
		if !d.LocalBounds.Empty() {
			b = b.Union(d.LocalBounds.Transform(m))
		}
		for _, c := range d.Children() {
			add(c)
		}
	}
	add(n)
	return b, true
}

// offAxisOf returns the part of b's centre off the unit axis through the origin.
func offAxisOf(b math3d.AABB, axis math3d.Vec3) math3d.Vec3 {
	c := b.Center()
	return c.Sub(axis.Scale(c.Dot(axis)))
}

// pivotDiag reports pivot-off-axis for p unless its offset stayed within PivotLevelDeg of its first direction in world space, which means its ancestors cancel the spin.
func (w *sweeper) pivotDiag(p *offAxis) {
	if p.posed && p.minCos >= math.Cos(PivotLevelDeg*math.Pi/180) {
		return
	}
	id, dist, radius := p.id, float64(p.off.Len()), p.radius
	delta, off := snap(p.delta), snap(p.off)
	af := p.first.af
	d := w.warnIn(af.File, af.Data, diag.CodePivotOffAxis, loaderr.Join(loaderr.Path("tracks", p.first.k), "property"), id,
		fmt.Sprintf("the geometry under %q is centred %.3g m off the axis its %s spins about (%.0f%% of its %.3g m radius), so it wobbles as it turns", id, dist, p.prop, 100*dist/radius, radius),
		fmt.Sprintf("move %q by %s in its parent's space and each of its children by %s, so the axis runs through the geometry's centre and the geometry stays where it is", id, fmtVec(delta), fmtVec(snap(off.Neg()))),
		nil)
	d.Stage = diag.StageAnim
	d.Suggest = &diag.Suggest{Object: id, PosDelta: [3]float32{delta.X, delta.Y, delta.Z}}
}

// spinAxis returns, in the object's own space, the axis that keying prop (rotX, rotY or rotZ) turns n about. The scene's rotation is Rz·Ry·Rx of rotX, rotY and rotZ, so rotX turns about the object's own X, rotY about Rx⁻¹·Y and rotZ about Rx⁻¹·Ry⁻¹·Z.
func spinAxis(n *scene3d.Node, prop string) math3d.Vec3 {
	var rx, ry float32
	if o, ok := n.UserData.(*sceneformat.ObjectDoc); ok && o != nil {
		rx, ry = o.RotX, o.RotY
	} else {
		// A glTF model node has no ObjectDoc; the player keys it through one built from its local rotation (the negated XYZ angles of the conjugate), so take the same angles.
		x, y, _ := n.Local.Rot.Conj().ToEulerXYZ()
		rx, ry = -x, -y
	}
	qx := math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, rx)
	qy := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, ry)
	switch prop {
	case "rotX":
		return math3d.Vec3{X: 1}
	case "rotY":
		return qx.Inverse().RotateVec3(math3d.Vec3{Y: 1}).Norm()
	}
	return qx.Inverse().Mul(qy.Inverse()).RotateVec3(math3d.Vec3{Z: 1}).Norm()
}

// chain is one clip of an ik track and what the sweep measured of it.
type chain struct {
	label, field       string
	clip               cutscene.Clip
	wholeClip          bool // the clip covers the whole cutscene, so a loop wraps it
	upper, lower, ee   *scene3d.Node
	target             *scene3d.Node // nil for a targetPos goal
	point, pole        animbvh.Vec
	targetField, endID string
	upperID            string
	// hinge is the rest-pose knee hinge axis in the space of upper's parent, the reference the knee side is signed against.
	hinge animbvh.Vec

	reach               float64
	dist                Span
	maxErr              float64
	clamped, near       []int
	flips, errs         []int
	overshoot, margin   float64 // the worst clamped overshoot and the smallest unclamped margin, metres
	firstSide, lastSide int     // the sign of the bend at the first and at the latest frame with a knee side, 0 before one
	frames              int
	// upperStart is the upper joint's world position at the first measured frame; travel is the farthest it moves from there and poleDist how far the pole is from it, both in world metres, because the pole is a world-space point that stays behind when the character walks.
	upperStart       animbvh.Vec
	travel, poleDist float64
}

// chains returns one chain per clip of every ik track, in file order, with its hinge taken from the rest pose the scene is in.
func (w *sweeper) chains() []chain {
	var out []chain
	length := w.c.Length()
	for ti, tr := range w.c.Cutscene.Tracks {
		if tr.Kind != cutscene.TrackIK || len(tr.Chain) > 0 {
			continue
		}
		for ci, cl := range tr.Clips {
			start := time.Duration(cl.Start)
			dur := time.Duration(cl.Duration)
			k := chain{
				label: trackLabel(tr, ti), field: loaderr.Path("tracks", ti, "clips", ci),
				clip:      cl,
				wholeClip: start == 0 && start+dur == length,
				upper:     w.c.node(tr.Upper), lower: w.c.node(tr.Lower), ee: w.c.node(tr.End),
				pole:    animbvh.VecOf(math3d.Vec3{X: cl.Pole[0], Y: cl.Pole[1], Z: cl.Pole[2]}),
				endID:   tr.End,
				upperID: tr.Upper,
			}
			k.targetField = loaderr.Join(k.field, "target")
			if cl.TargetPos != nil {
				k.point = animbvh.Vec{float64(cl.TargetPos[0]), float64(cl.TargetPos[1]), float64(cl.TargetPos[2])}
				k.targetField = loaderr.Join(k.field, "targetPos")
			} else {
				k.target = w.c.node(cl.Target)
			}
			k.bindRest()
			out = append(out, k)
		}
	}
	return out
}

// goal returns the chain's goal in world space.
func (k *chain) goal() animbvh.Vec {
	if k.target != nil {
		return animbvh.Pos(k.target)
	}
	return k.point
}

// space measures the chain where NSGo Game's ik track solves it: in the space of upper's parent, whose world matrix the solver inverts because a non-uniformly scaled ancestor shears what WorldTransform reports. It returns the upper, lower and end joints, taken from their local transforms as the solver takes them, and the goal and pole mapped into that space, all scaled by the cube root of the space's volume scale so lengths read in metres (exactly so when every ancestor scales its axes alike). ok is false when the parent's matrix cannot be inverted, which the solver skips too.
func (k *chain) space() (a, b, c, goal, pole animbvh.Vec, ok bool) {
	m := k.upper.Parent().WorldMatrix() // a nil parent gives the identity
	inv, ok := m.Inverse()
	if !ok {
		return a, b, c, goal, pole, false
	}
	s := math.Cbrt(math.Abs(float64(m.Det())))
	toParent := func(w animbvh.Vec) animbvh.Vec {
		return animbvh.VecOf(inv.TransformPoint(math3d.Vec3{X: float32(w[0]), Y: float32(w[1]), Z: float32(w[2])})).Scale(s)
	}
	um := k.upper.Local.ToMat4()
	a = animbvh.VecOf(k.upper.Local.Pos).Scale(s)
	b = animbvh.VecOf(um.TransformPoint(k.lower.Local.Pos)).Scale(s)
	c = animbvh.VecOf(um.Mul(k.lower.Local.ToMat4()).TransformPoint(k.ee.Local.Pos)).Scale(s)
	return a, b, c, toParent(k.goal()), toParent(k.pole), true
}

// bindRest records the chain's rest-pose hinge axis.
func (k *chain) bindRest() {
	a, b, c, _, pole, ok := k.space()
	if !ok {
		return
	}
	h := b.Sub(a).Cross(c.Sub(b))
	if h.Len() < 1e-9 {
		// A straight leg has no hinge yet; use the one the pole gives.
		h = c.Sub(a).Cross(pole.Sub(a))
	}
	if h.Len() < 1e-9 {
		h = animbvh.Perpendicular(c.Sub(a))
	}
	k.hinge = h.Norm()
}

// frame measures the chain at frame n, posed at t, when the clip holds at full weight there: it covers t and t is outside its easeIn and easeOut ramps.
func (k *chain) frame(n int, t, length time.Duration) {
	start := time.Duration(k.clip.Start)
	end := start + time.Duration(k.clip.Duration)
	if !covers(k.clip, t, length) || t-start < time.Duration(k.clip.EaseIn) || end-t < time.Duration(k.clip.EaseOut) {
		return
	}
	a, b, c, g, _, ok := k.space()
	if !ok {
		return
	}
	l1, l2 := b.Sub(a).Len(), c.Sub(b).Len()
	reach, lo := l1+l2, math.Abs(l1-l2)
	d := g.Sub(a).Len()
	aim := g
	if d > 1e-12 {
		aim = a.Add(g.Sub(a).Scale(min(max(d, lo), reach) / d))
	}
	errAfter := c.Sub(aim).Len()
	if k.frames == 0 {
		k.dist = Span{float32(d), float32(d)}
		k.margin = math.Inf(1)
		k.upperStart = animbvh.Pos(k.upper)
		k.poleDist = k.pole.Sub(k.upperStart).Len()
	}
	k.travel = max(k.travel, animbvh.Pos(k.upper).Sub(k.upperStart).Len())
	k.frames++
	k.reach = reach
	k.dist.Min, k.dist.Max = min(k.dist.Min, float32(d)), max(k.dist.Max, float32(d))
	if d > reach || d < lo {
		k.clamped = append(k.clamped, n)
		k.overshoot = max(k.overshoot, d-reach, lo-d)
	} else if m := min(reach-d, d-lo); m < NearLimitFrac*reach {
		k.near = append(k.near, n)
		k.margin = min(k.margin, m)
	}
	k.maxErr = max(k.maxErr, errAfter)
	if errAfter > IKErrorTol {
		k.errs = append(k.errs, n)
	}
	bend := 0.0
	if u, l := b.Sub(a), c.Sub(b); u.Len() > 0 && l.Len() > 0 {
		bend = u.Norm().Cross(l.Norm()).Dot(k.hinge)
	}
	if side := sideOf(bend); side != 0 {
		if k.lastSide != 0 && side != k.lastSide {
			k.flips = append(k.flips, n)
		}
		if k.firstSide == 0 {
			k.firstSide = side
		}
		k.lastSide = side
	}
}

// wrap checks the knee side across the loop seam: frame 1 follows the last frame.
func (k *chain) wrap() {
	if k.firstSide != 0 && k.lastSide != 0 && k.firstSide != k.lastSide {
		k.flips = append([]int{1}, k.flips...)
	}
}

func (k *chain) stats() IKStats {
	nz := func(v []int) []int {
		if v == nil {
			return []int{}
		}
		return v
	}
	return IKStats{
		Track: k.label, Field: k.field, Frames: k.frames,
		Reach: float32(k.reach), Dist: k.dist, MaxError: float32(k.maxErr),
		ClampedFrames: nz(k.clamped), NearLimitFrames: nz(k.near), FlipFrames: nz(k.flips), ErrorFrames: nz(k.errs),
	}
}

func sideOf(bend float64) int {
	switch {
	case bend > StraightBend:
		return 1
	case bend < -StraightBend:
		return -1
	}
	return 0
}

func (w *sweeper) ikDiags(k *chain) {
	if len(k.clamped) > 0 {
		w.warn(diag.CodeIKUnreachable, k.targetField, k.endID,
			fmt.Sprintf("ik %q cannot reach its goal in %d of %d frames; the goal is up to %.3g m out of reach (reach %.3g m, goal distance %.3g-%.3g m)", k.label, len(k.clamped), k.frames, k.overshoot, k.reach, k.dist.Min, k.dist.Max),
			fmt.Sprintf("move the goal or the %q joint so the distance stays within the reach, or lengthen the bones by at least %.3g m", k.upperID, k.overshoot),
			k.clamped)
	}
	if len(k.near) > 0 {
		w.warn(diag.CodeIKNearLimit, k.targetField, k.endID,
			fmt.Sprintf("ik %q is within %.0f%% of its limit in %d of %d frames (smallest margin %.3g m of %.3g m reach), so the knee snaps almost straight", k.label, 100*NearLimitFrac, len(k.near), k.frames, k.margin, k.reach),
			fmt.Sprintf("bring the %q joint and the goal closer together, or lengthen the bones by about %.3g m, so the leg stays bent", k.upperID, NearLimitFrac*k.reach-k.margin),
			k.near)
	}
	if len(k.flips) > 0 {
		fix := "move the pole farther out on the side the knee should bend to, so it never crosses the line from the upper joint to the goal"
		if k.travel > k.poleDist {
			// The pole is a world-space point (NSGo Game has no parent-space pole), so a character that walks past it bends its knee the other way however far out it is moved along the walk.
			fix = fmt.Sprintf("the pole is a point in world space and the %q joint travels %.3g m during the clip, farther than the pole is from it (%.3g m), so the leg passes the pole; split the clip where the joint passes it and give each clip a pole ahead of the joint, or place the pole beyond the whole path on the side the knee bends to", k.upperID, k.travel, k.poleDist)
		}
		w.warn(diag.CodeIKFlip, loaderr.Join(k.field, "pole"), k.endID,
			fmt.Sprintf("ik %q: the knee flips to the other side of the leg %d times", k.label, len(k.flips)),
			fix, k.flips)
	}
	if len(k.errs) > 0 {
		w.warn(diag.CodeIKError, k.field, k.endID,
			fmt.Sprintf("ik %q: once every track is evaluated its end %q is up to %.3g m from its goal in %d of %d frames", k.label, k.endID, k.maxErr, len(k.errs), k.frames),
			"a later ik track moves this chain's joints or goal after it is solved, or the upper joint is scaled unevenly during playback; give each chain its own joints and goal",
			k.errs)
	}
}

// cycleSeams reports cycle-seam for each track of an animation that repeats inside its clip while it does not end where it starts: the value jumps at every repeat. The animation repeats when the clip or the animation loops, at the timeline times where the clip's animation time, clipOffset + (t - start) * speed, crosses a multiple of the animation's length, as NSGo Game's animationClipTime (cutscene/timeline_tracks.go) plays it (https://github.com/nsgo-dev/headless-kiln/issues/230). The seam at the end of a looping cutscene is loop-seam's.
func (w *sweeper) cycleSeams() {
	length := w.c.Length()
	for _, kt := range w.keyedTracks() {
		anim := kt.af.Anim
		cl := w.c.Cutscene.Tracks[kt.track].Clips[kt.clip]
		if !(anim.Loop || cl.Loop) || anim.Length <= 0 {
			continue
		}
		start, offset, animLen := time.Duration(cl.Start), time.Duration(cl.ClipOffset).Seconds(), float64(anim.Length)
		speed := 1.0
		if cl.Speed != nil {
			speed = float64(*cl.Speed)
		}
		// repeat counts the whole lengths the animation time has passed at t; a seam lies between two frames whose counts differ.
		repeat := func(t time.Duration) float64 {
			return math.Floor((offset+(t-start).Seconds()*speed)/animLen + 1e-9)
		}
		var frames []int
		for f := 1; f < w.c.Frames; f++ {
			t0, t1 := w.c.Time(f), w.c.Time(f+1)
			if !covers(cl, t0, length) || !covers(cl, t1, length) {
				continue
			}
			if repeat(t0) != repeat(t1) {
				frames = append(frames, f, f+1)
			}
		}
		if len(frames) == 0 {
			continue
		}
		at := &anim.Tracks[kt.k]
		first, last := at.Eval(0), at.Eval(anim.Length)
		if seamClose(at.Property, float64(last-first)) {
			continue
		}
		fix := fmt.Sprintf("make the track end where it starts: the value at time %.6g equal to the value at time 0 (%.6g)", anim.Length, first)
		if strings.HasPrefix(at.Property, "rot") {
			fix += ", or a whole number of turns (2π = 6.28319) from it"
		}
		w.warnIn(kt.af.File, kt.af.Data, diag.CodeCycleSeam, loaderr.Join(loaderr.Path("tracks", kt.k), "keys"), kt.object,
			fmt.Sprintf("%s of %q is %.6g at the end of the %.6g s loop of %s and %.6g at its start, so it jumps by %.3g each time the animation repeats", at.Property, kt.object, last, anim.Length, kt.af.Path, first, last-first),
			fix, frames)
	}
}

// extrapolateHeld reports extrapolate-held for each track whose extrapolate mode is not constant in an animation that a clip plays past its length without looping: NSGo Game clamps the animation time to length before it extrapolates (animationClipTime in cutscene/timeline_tracks.go), so the track holds its value at length for the rest of the clip.
func (w *sweeper) extrapolateHeld() {
	length := w.c.Length()
	for ti, tr := range w.c.Cutscene.Tracks {
		if tr.Kind != cutscene.TrackAnimation {
			continue
		}
		for ci, cl := range tr.Clips {
			af := w.c.anims[path.Clean(cl.Animation)]
			if af == nil || cl.Loop || af.Anim.Loop || af.Anim.Length <= 0 {
				continue
			}
			speed := 1.0
			if cl.Speed != nil {
				speed = float64(*cl.Speed)
			}
			start, offset, animLen := time.Duration(cl.Start), time.Duration(cl.ClipOffset).Seconds(), float64(af.Anim.Length)
			played := offset + time.Duration(cl.Duration).Seconds()*speed
			if played <= animLen+1e-6 {
				continue
			}
			var frames []int
			for f := 1; f <= w.c.Frames; f++ {
				t := w.c.Time(f)
				if covers(cl, t, length) && offset+(t-start).Seconds()*speed > animLen+1e-6 {
					frames = append(frames, f)
				}
			}
			if len(frames) == 0 {
				continue
			}
			for k := range af.Anim.Tracks {
				at := &af.Anim.Tracks[k]
				if at.Extrapolate == "" || at.Extrapolate == resource.ExtrapolateConstant {
					continue
				}
				w.warnIn(af.File, af.Data, diag.CodeExtrapolateHeld, loaderr.Join(loaderr.Path("tracks", k), "extrapolate"), cmpOr(at.Target, tr.Target),
					fmt.Sprintf("%s of %q extrapolates (%s) only up to the %.6g s length of %s, but clip %d of track %q plays it up to %.6g s, so the value holds from %.6g s on", at.Property, cmpOr(at.Target, tr.Target), at.Extrapolate, animLen, af.Path, ci, trackLabel(tr, ti), played, animLen),
					fmt.Sprintf("raise length in %s to at least %.6g; the keys can still cover one cycle", af.Path, played),
					frames)
			}
		}
	}
}

// seamClose reports whether a change of a property's value is within the seam tolerance: rotations are radians, held to SeamRotTolDeg after whole turns are removed, since a part that spins a whole number of turns ends where it starts.
func seamClose(prop string, d float64) bool {
	switch {
	case strings.HasPrefix(prop, "rot"):
		return math.Abs(math.Remainder(d, 2*math.Pi))*180/math.Pi <= SeamRotTolDeg
	case strings.HasPrefix(prop, "scale"):
		return math.Abs(d) <= SeamScaleTol
	}
	return math.Abs(d) <= SeamPosTol
}

// seam measures the jump at the loop seam and reports loop-seam for each object whose local transform at t = length differs from t = 0, and for the camera each end is rendered through (see cameraSeam).
func (w *sweeper) seam() *SeamStats {
	c := w.c
	sc := c.sc
	length := c.Length()
	type pose struct{ local, world math3d.Transform }
	ids := append(slices.Clone(sc.Order), c.modelNodes...)
	capture := func() map[string]pose {
		out := map[string]pose{}
		for _, id := range ids {
			if n := c.node(id); n != nil {
				out[id] = pose{n.Local, n.WorldTransform()}
			}
		}
		return out
	}
	c.Pose(0)
	start := capture()
	cam0, track0, ok0 := w.renderedCamera(0)
	c.Pose(length)
	end := capture()
	cam1, track1, ok1 := w.renderedCamera(length)

	st := &SeamStats{}
	for _, id := range ids {
		s, ok1 := start[id]
		e, ok2 := end[id]
		if !ok1 || !ok2 {
			continue
		}
		dp, dr, ds := animbvh.TransformDelta(s.world, e.world)
		st.MaxPosDelta = max(st.MaxPosDelta, float32(dp))
		st.MaxRotDeg = max(st.MaxRotDeg, float32(dr))
		st.MaxScaleDelta = max(st.MaxScaleDelta, float32(ds))
		dp, dr, ds = animbvh.TransformDelta(s.local, e.local)
		if dp <= SeamPosTol && dr <= SeamRotTolDeg && ds <= SeamScaleTol {
			continue
		}
		field, fix := w.seamTrack(id)
		w.warn(diag.CodeLoopSeam, field, id,
			fmt.Sprintf("%q does not end the loop where frame 1 starts: at t=%.6g s it is %s from t=0", id, length.Seconds(), seamChange(dp, dr, ds)),
			fix, []int{1, c.Frames})
	}
	if ok0 && ok1 {
		w.cameraSeam(cam0, cam1, track0, track1)
	}
	return st
}

// renderedCamera returns the camera the pose at t is rendered through, after Pose(t): the cutscene camera when one holds the view, with the index of its track, else the scene's current camera, with track -1. ok is false when there is neither.
func (w *sweeper) renderedCamera(t time.Duration) (cam scene3d.Camera, track int, ok bool) {
	if cc, ok := w.c.Camera(t); ok {
		return *cc, w.c.cameraTrack(t), true
	}
	sc, ok := w.c.sc.Built.ActiveCamera(w.c.aspect)
	if !ok {
		return cam, -1, false
	}
	return *sc, -1, true
}

// cameraSeam reports loop-seam when the camera frame 1 is rendered through, cam0, is not where the one at t = length, cam1, is: the loop cuts between them. track0 and track1 are the cutscene camera tracks holding the view at each end, -1 for the scene's camera, so a loop that hands the view between a cutscene camera and the scene's is caught too.
func (w *sweeper) cameraSeam(cam0, cam1 scene3d.Camera, track0, track1 int) {
	c := w.c
	dp := float64(cam1.Pos.Sub(cam0.Pos).Len())
	dr := animbvh.AngleDeg(cam0.Rot, cam1.Rot)
	if dp <= SeamPosTol && dr <= SeamRotTolDeg {
		return
	}
	label := func(i int) string {
		if i < 0 {
			return "the scene's camera"
		}
		return fmt.Sprintf("camera track %q", trackLabel(c.Cutscene.Tracks[i], i))
	}
	at := track1
	if at < 0 {
		at = track0
	}
	field := loaderr.Path("tracks", at)
	sec := c.Length().Seconds()
	switch {
	case track0 >= 0 && track1 >= 0:
		w.warn(diag.CodeLoopSeam, field, "",
			fmt.Sprintf("the cutscene camera does not end the loop where frame 1 starts: at t=%.6g s it is %s from t=0", sec, seamChange(dp, dr, 0)),
			"end the last camera clip on the shot the first one starts with", []int{1, c.Frames})
	default:
		w.warn(diag.CodeLoopSeam, field, "",
			fmt.Sprintf("the loop cuts between cameras: frame 1 is framed through %s and t=%.6g s through %s, %s from it", label(track0), sec, label(track1), seamChange(dp, dr, 0)),
			"start a camera clip at 0s on the shot the loop ends on, or set blendOut so the view is back on the scene's camera at the end", []int{1, c.Frames})
	}
}

// seamTrack returns the cutscene field a loop-seam finding on object id is placed on, and its fix: the first animation clip that keys it, else the actor track that moves it, else the ik track that turns it, else length.
func (w *sweeper) seamTrack(id string) (field, fix string) {
	cs := &w.c.Cutscene
	sec := w.c.Length().Seconds()
	for _, kt := range w.keyedTracks() {
		if kt.object == id {
			return loaderr.Path("tracks", kt.track, "clips", kt.clip, "animation"), fmt.Sprintf("make each track of %s that keys %q end where it starts (its value at t=%.6g s of the cutscene equal to its value at t=0), or loop the animation with a length that divides %.6g s", kt.af.Path, id, sec, sec)
		}
	}
	for i, tr := range cs.Tracks {
		if tr.Kind == cutscene.TrackActor && tr.Target == id {
			return loaderr.Path("tracks", i), fmt.Sprintf("end the track's last clip with %q where its first clip starts it", id)
		}
	}
	for i, tr := range cs.Tracks {
		if tr.Kind == cutscene.TrackIK && (tr.Upper == id || tr.Lower == id) {
			return loaderr.Path("tracks", i), fmt.Sprintf("ik %q follows its goal and its upper joint; loop the tracks that move them so they return to their frame-1 pose at t=%.6g s", trackLabel(tr, i), sec)
		}
	}
	return "length", "make every track end the loop where it starts"
}

// Warning returns a sweep warning about object id over frames, placed in the cutscene as a loop-seam finding on id is (see seamTrack), on the track that moves id or else the nearest ancestor a track moves. kiln check's per-frame spatial checks, which need the CAD kernel anim may not import, report through it.
func (c *Clip) Warning(code, id, msg, fix string, frames []int) diag.Diagnostic {
	w := &sweeper{c: c}
	field := "length"
	ids := []string{id}
	for n := c.node(id); n != nil; n = n.Parent() {
		if o, ok := n.UserData.(*sceneformat.ObjectDoc); ok && o != nil && o.ID != id {
			ids = append(ids, o.ID)
		}
	}
	for _, a := range ids {
		if f, _ := w.seamTrack(a); f != "length" {
			field = f
			break
		}
	}
	return newDiag(diag.Warning, code, diag.StageSweep, c.File, c.Data, field, id, msg, fix, frames)
}

// seamChange describes the parts of a seam jump that exceed their tolerance.
func seamChange(pos, rotDeg, scale float64) string {
	var parts []string
	if pos > SeamPosTol {
		parts = append(parts, fmt.Sprintf("moved %.3g m", pos))
	}
	if rotDeg > SeamRotTolDeg {
		parts = append(parts, fmt.Sprintf("turned %.3g°", rotDeg))
	}
	if scale > SeamScaleTol {
		parts = append(parts, fmt.Sprintf("scaled by up to %.3g", scale))
	}
	return strings.Join(parts, ", ")
}

// snap rounds v to the micrometre, so float32 noise such as 1.5e-8 does not show in a suggestion.
func snap(v math3d.Vec3) math3d.Vec3 {
	r := func(x float32) float32 { return float32(math.Round(float64(x)*1e6)/1e6) + 0 }
	return math3d.Vec3{X: r(v.X), Y: r(v.Y), Z: r(v.Z)}
}

func fmtVec(v math3d.Vec3) string {
	return fmt.Sprintf("[%.4g, %.4g, %.4g]", v.X, v.Y, v.Z)
}

// node returns the built node of id, a scene object or a glTF model node named by node-path id (see scene.ResolveNode), or nil.
func (c *Clip) node(id string) *scene3d.Node {
	n, _, _ := c.sc.ResolveNode(id)
	return n
}
