package anim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/loaderr"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/resource"
	"github.com/nsgo-dev/game/pkg/scene3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// Thresholds of the sweep checks.
const (
	// NearLimitFrac is the ik-near-limit margin: a chain whose target is within this fraction of its reach from full stretch (or full fold) is about to snap straight.
	NearLimitFrac = 0.02
	// IKErrorTol is the ik-error distance in metres between a chain's end and its goal once every chain is solved.
	IKErrorTol = 1e-3
	// StraightBend is the |IKResult.Bend| below which a leg counts as straight: it has no knee side, so ik-flip neither starts nor ends a side there.
	StraightBend = 1e-3
	// SeamPosTol, SeamRotTolDeg and SeamScaleTol are the loop-seam tolerances on an animated node's local transform.
	SeamPosTol    = 1e-4
	SeamRotTolDeg = 0.01
	SeamScaleTol  = 1e-4
	// SpinSeamTolDeg is the spin-fractional-loop tolerance in degrees.
	SpinSeamTolDeg = 1e-6
	// PivotOffFrac is the pivot-off-axis threshold, as a fraction of the spun geometry's radius.
	PivotOffFrac = 0.03
)

// Analysis is what Sweep measured over every frame of the clip. Its JSON form is the "animation" object of kiln inspect; Tracks are emitted separately as "tracks".
type Analysis struct {
	FPS    int       `json:"fps"`
	Frames int       `json:"frames"`
	Loop   bool      `json:"loop"`
	IK     []IKStats `json:"ik"` // one per compiled chain, in file order
	// Seam is the jump from the last frame back to frame 1, measured in world space over every object between the pose at t=Duration (each spin reduced modulo its symmetry) and the pose at t=0. It is nil when the clip does not loop.
	Seam *SeamStats `json:"seam,omitempty"`
	// Tracks holds, for each id Sweep was asked to track, its world position at every frame: Tracks[id][n-1] is frame n.
	Tracks map[string][][3]float32 `json:"-"`
}

// IKStats summarises one IK chain over the clip. Frame lists are 1-based and ascending.
type IKStats struct {
	Name            string  `json:"name"`
	Reach           float32 `json:"reach"` // upper plus lower bone length
	Dist            Span    `json:"dist"`  // distance from the upper joint to the target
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

// Sweep poses every frame of the clip on the CPU and reports what would look wrong in the rendered animation, as warnings located in the animation file:
//   - pivot-off-axis: a spun node's geometry is not centred on its spin axis, so it wobbles; it carries a suggest.posDelta for the node.
//   - ik-unreachable, ik-near-limit, ik-flip, ik-error: per IK chain, with the frames they happen in.
//   - spin-fractional-loop and loop-seam, when the clip loops: a spin that does not end on a multiple of 360/symmetry degrees, and any other animated node whose local transform at t=Duration differs from t=0.
//
// track lists object ids whose world position is recorded at every frame into Analysis.Tracks; an id the scene does not have is an error diagnostic. sc must be the scene r was compiled against. Sweep leaves the scene in its rest pose. It returns nil, nil when r is nil.
func Sweep(r *Rig, sc *scene.Scene, track []string) (*Analysis, []diag.Diagnostic) {
	if r == nil {
		return nil, nil
	}
	s := r.spec
	w := &sweeper{r: r, sc: sc, spec: s}
	a := &Analysis{FPS: s.FPS, Frames: s.Frames, Loop: s.Loop, IK: make([]IKStats, len(r.ik))}
	tracked := w.trackNodes(track)
	if len(tracked) > 0 {
		a.Tracks = map[string][][3]float32{}
	}

	r.Reset()
	defer r.Reset()
	w.pivots()

	chains := make([]chainSweep, len(r.ik))
	for n := 1; n <= s.Frames; n++ {
		res := r.Pose(s.Time(n))
		for i := range r.ik {
			chains[i].frame(n, res[i], r.ik[i])
		}
		for _, tn := range tracked {
			p := tn.node.WorldTransform().Pos
			a.Tracks[tn.id] = append(a.Tracks[tn.id], [3]float32{p.X, p.Y, p.Z})
		}
	}
	for i := range r.ik {
		if s.Loop {
			chains[i].wrap()
		}
		a.IK[i] = chains[i].stats(r.ik[i].spec.Name)
		w.ikDiags(i, &chains[i], a.IK[i])
	}
	w.cycleSeams()
	if s.Loop {
		w.spinSeams()
		a.Seam = w.seam()
	}
	diag.Sort(w.ds)
	return a, w.ds
}

type sweeper struct {
	r    *Rig
	sc   *scene.Scene
	spec *Spec
	ds   []diag.Diagnostic
}

// warn adds a warning located on field of the animation file.
func (w *sweeper) warn(code, stage, field, object, msg, fix string, frames []int) *diag.Diagnostic {
	line, col := loaderr.FindField(w.spec.Data, field)
	w.ds = append(w.ds, diag.Diagnostic{
		Severity: diag.Warning,
		Code:     code,
		Stage:    stage,
		File:     w.spec.File,
		Line:     line,
		Column:   col,
		Field:    field,
		Object:   object,
		Frames:   diag.Ranges(frames),
		Message:  msg,
		Fix:      fix,
	})
	return &w.ds[len(w.ds)-1]
}

type trackedNode struct {
	id   string
	node *scene3d.Node
}

// trackNodes resolves the ids to track, in the order given and without repeats, reporting each unknown id.
func (w *sweeper) trackNodes(ids []string) []trackedNode {
	var out []trackedNode
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if n, ok := w.sc.Built.Objects[id]; ok && n != nil {
			out = append(out, trackedNode{id, n})
			continue
		}
		msg := fmt.Sprintf("cannot track %q: no object with that id in the scene", id)
		if slices.Contains(w.sc.Skipped, id) {
			msg = fmt.Sprintf("cannot track %q: it was left out of the build because it failed", id)
		}
		fix := "track an object id from the scene file"
		if near := nearest(id, w.sc.Order); near != "" {
			fix = fmt.Sprintf("the nearest id is %q", near)
		}
		w.ds = append(w.ds, diag.Diagnostic{Severity: diag.Error, Code: diag.CodeAnimNodeMissing, Stage: diag.StageSweep, Object: id, Message: msg, Fix: fix})
	}
	return out
}

// spinIndex returns the index in the spec of the spin sp, which points into spec.Spin.
func (w *sweeper) spinIndex(sp *Spin) int {
	for i := range w.spec.Spin {
		if &w.spec.Spin[i] == sp {
			return i
		}
	}
	return -1
}

// pivots reports pivot-off-axis for every spun node whose geometry is centred off its spin axis. It runs in the rest pose; the geometry's bounds are taken in the node's own space, so they do not depend on the pose.
func (w *sweeper) pivots() {
	for i := range w.r.nodes {
		n := &w.r.nodes[i]
		if n.spin == nil {
			continue
		}
		inv, ok := n.node.WorldMatrix().Inverse()
		if !ok {
			continue
		}
		b := math3d.AABBEmpty()
		n.node.Walk(func(d *scene3d.Node) bool {
			if !d.LocalBounds.Empty() {
				b = b.Union(d.LocalBounds.Transform(inv.Mul(d.WorldMatrix())))
			}
			return true
		})
		if b.Empty() {
			continue
		}
		radius := float64(b.Size().Len()) / 2
		axis := math3d.Vec3{X: n.spin.Axis[0], Y: n.spin.Axis[1], Z: n.spin.Axis[2]}.Norm()
		c := b.Center()
		off := c.Sub(axis.Scale(c.Dot(axis)))
		dist := float64(off.Len())
		if radius == 0 || dist <= PivotOffFrac*radius {
			continue
		}
		delta, off := snap(n.rest.TransformDir(off)), snap(off)
		field := loaderr.Join(loaderr.Path("spin", w.spinIndex(n.spin)), "node")
		d := w.warn(diag.CodePivotOffAxis, diag.StageAnim, field, n.id,
			fmt.Sprintf("the geometry under %q is centred %.3g m off its spin axis (%.0f%% of its %.3g m radius), so it wobbles as it turns", n.id, dist, 100*dist/radius, radius),
			fmt.Sprintf("move %q by %s in its parent's space and each of its children by %s, so the axis runs through the geometry's centre and the geometry stays where it is", n.id, fmtVec(delta), fmtVec(snap(off.Neg()))),
			nil)
		d.Suggest = &diag.Suggest{Object: n.id, PosDelta: [3]float32{delta.X, delta.Y, delta.Z}}
	}
}

// chainSweep accumulates one IK chain's per-frame results.
type chainSweep struct {
	reach               float64
	dist                Span
	maxErr              float64
	clamped, near       []int
	flips, errs         []int
	overshoot, margin   float64 // the worst clamped overshoot and the smallest unclamped margin, metres
	firstSide, lastSide int     // the sign of Bend at the first and at the latest frame with a knee side, 0 before one
	frames              int
}

func (c *chainSweep) frame(n int, res IKResult, k ikChain) {
	errAfter, lo := k.residual()
	d := float64(res.Dist)
	if c.frames == 0 {
		c.dist = Span{res.Dist, res.Dist}
		c.margin = math.Inf(1)
	}
	c.frames++
	c.reach = float64(res.Reach)
	c.dist.Min, c.dist.Max = min(c.dist.Min, res.Dist), max(c.dist.Max, res.Dist)
	if res.Clamped {
		c.clamped = append(c.clamped, n)
		c.overshoot = max(c.overshoot, d-c.reach, lo-d)
	} else if m := min(c.reach-d, d-lo); m < NearLimitFrac*c.reach {
		c.near = append(c.near, n)
		c.margin = min(c.margin, m)
	}
	c.maxErr = max(c.maxErr, errAfter)
	if errAfter > IKErrorTol {
		c.errs = append(c.errs, n)
	}
	if side := sideOf(res.Bend); side != 0 {
		if c.lastSide != 0 && side != c.lastSide {
			c.flips = append(c.flips, n)
		}
		if c.firstSide == 0 {
			c.firstSide = side
		}
		c.lastSide = side
	}
}

// wrap checks the knee side across the loop seam: frame 1 follows the last frame.
func (c *chainSweep) wrap() {
	if c.firstSide != 0 && c.lastSide != 0 && c.firstSide != c.lastSide {
		c.flips = append([]int{1}, c.flips...)
	}
}

func (c *chainSweep) stats(name string) IKStats {
	nz := func(v []int) []int {
		if v == nil {
			return []int{}
		}
		return v
	}
	return IKStats{
		Name:            name,
		Reach:           float32(c.reach),
		Dist:            c.dist,
		MaxError:        float32(c.maxErr),
		ClampedFrames:   nz(c.clamped),
		NearLimitFrames: nz(c.near),
		FlipFrames:      nz(c.flips),
		ErrorFrames:     nz(c.errs),
	}
}

func sideOf(bend float32) int {
	switch {
	case bend > StraightBend:
		return 1
	case bend < -StraightBend:
		return -1
	}
	return 0
}

// residual measures the chain as it stands after every chain is solved: the distance from its end to the point the solve aims at (the target, or the nearest reachable point), and the shortest distance the chain can fold to, |upper bone − lower bone|.
func (k *ikChain) residual() (errAfter, lo float64) {
	a, b, c := pos(k.upper), pos(k.lower), pos(k.end)
	l1, l2 := b.sub(a).len(), c.sub(b).len()
	lo = math.Abs(l1 - l2)
	t := k.goal()
	aim := t
	if d := t.sub(a); d.len() > 1e-12 {
		aim = a.add(d.scale(min(max(d.len(), lo), l1+l2) / d.len()))
	}
	return c.sub(aim).len(), lo
}

func (w *sweeper) ikDiags(i int, c *chainSweep, st IKStats) {
	ik := w.r.ik[i].spec
	field := loaderr.Path("ik", i)
	obj := ik.End
	if len(c.clamped) > 0 {
		w.warn(diag.CodeIKUnreachable, diag.StageSweep, loaderr.Join(field, "target"), obj,
			fmt.Sprintf("ik %q cannot reach its target in %d of %d frames; the target is up to %.3g m out of reach (reach %.3g m, target distance %.3g-%.3g m)", ik.Name, len(c.clamped), c.frames, c.overshoot, c.reach, st.Dist.Min, st.Dist.Max),
			fmt.Sprintf("move the target or the %q joint so the distance stays within the reach, or lengthen the bones by at least %.3g m", ik.Upper, c.overshoot),
			c.clamped)
	}
	if len(c.near) > 0 {
		w.warn(diag.CodeIKNearLimit, diag.StageSweep, loaderr.Join(field, "target"), obj,
			fmt.Sprintf("ik %q is within %.0f%% of its limit in %d of %d frames (smallest margin %.3g m of %.3g m reach), so the knee snaps almost straight", ik.Name, 100*NearLimitFrac, len(c.near), c.frames, c.margin, c.reach),
			fmt.Sprintf("bring the %q joint and the target closer together, or lengthen the bones by about %.3g m, so the leg stays bent", ik.Upper, NearLimitFrac*c.reach-c.margin),
			c.near)
	}
	if len(c.flips) > 0 {
		w.warn(diag.CodeIKFlip, diag.StageSweep, loaderr.Join(field, "pole"), obj,
			fmt.Sprintf("ik %q: the knee flips to the other side of the leg %d times", ik.Name, len(c.flips)),
			"move the pole farther out on the side the knee should bend to, so it never crosses the line from the upper joint to the target",
			c.flips)
	}
	if len(c.errs) > 0 {
		w.warn(diag.CodeIKError, diag.StageSweep, field, obj,
			fmt.Sprintf("ik %q: once every chain is solved its end %q is up to %.3g m from its goal in %d of %d frames", ik.Name, ik.End, c.maxErr, len(c.errs), c.frames),
			"a later ik chain or a keyed channel moves this chain's joints or target after it is solved; give each chain its own joints and target",
			c.errs)
	}
}

// seamPeriod returns the angle after which the spin looks the same: 360/Symmetry degrees, or 360 without symmetry.
func seamPeriod(sp *Spin) float64 {
	if sp.Symmetry > 0 {
		return 360 / float64(sp.Symmetry)
	}
	return 360
}

// spinResidual returns how far, in degrees, the spin ends the clip from a whole number of periods: the signed remainder of degPerSec × duration by seamPeriod, in [-period/2, period/2].
func spinResidual(sp *Spin, duration float64) float64 {
	return math.Remainder(sp.DegPerSec*duration, seamPeriod(sp))
}

// spinSeams reports spin-fractional-loop for every compiled spin that does not end the clip on a whole number of periods.
func (w *sweeper) spinSeams() {
	dur := w.spec.Duration()
	for i := range w.r.nodes {
		n := &w.r.nodes[i]
		sp := n.spin
		if sp == nil {
			continue
		}
		res := spinResidual(sp, dur)
		if math.Abs(res) <= SpinSeamTolDeg {
			continue
		}
		period := seamPeriod(sp)
		total := sp.DegPerSec * dur
		turns := math.Round(total / period)
		if turns == 0 {
			turns = math.Copysign(1, total)
		}
		what := "360°"
		if sp.Symmetry > 0 {
			what = fmt.Sprintf("%.6g° (360/symmetry %d)", period, sp.Symmetry)
		}
		w.warn(diag.CodeSpinFractionalLoop, diag.StageSweep, loaderr.Join(loaderr.Path("spin", w.spinIndex(sp)), "degPerSec"), n.id,
			fmt.Sprintf("%q turns %.6g° over the %.6g s loop, %.4g° off a multiple of %s, so it jumps at the loop seam", n.id, total, dur, math.Abs(res), what),
			fmt.Sprintf("set degPerSec to %.6g, which turns %.6g × %.6g° over the loop", turns*period/dur, math.Abs(turns), period),
			[]int{1, w.spec.Frames})
	}
}

// cycleSeams reports cycle-seam for each keyed track with a cycle that wraps between two frames of the clip while its curve does not end the cycle where it starts: the value jumps at every wrap. The seam at the end of a looping clip is loop-seam's, which compares t=frames/fps with t=0 and cannot see these, since the cycle makes both read the same point of the curve.
func (w *sweeper) cycleSeams() {
	for i := range w.r.nodes {
		n := &w.r.nodes[i]
		for p, tr := range n.tracks {
			if tr == nil || tr.Cycle <= 0 {
				continue
			}
			var frames []int
			for f := 1; f < w.spec.Frames; f++ {
				if math.Floor(w.spec.Time(f)/tr.Cycle) != math.Floor(w.spec.Time(f+1)/tr.Cycle) {
					frames = append(frames, f, f+1)
				}
			}
			if len(frames) == 0 {
				continue
			}
			c := resource.Curve{Keys: tr.Keys}
			start, end := c.Eval(0), c.Eval(float32(tr.Cycle))
			tol := SeamPosTol
			switch Props[p][:strings.IndexByte(Props[p], '.')] {
			case "rot":
				tol = SeamRotTolDeg
			case "scale":
				tol = SeamScaleTol
			}
			if math.Abs(float64(end-start)) <= tol {
				continue
			}
			k := w.trackIndex(tr)
			w.warn(diag.CodeCycleSeam, diag.StageSweep, loaderr.Join(loaderr.Path("keys", k), "cycle"), n.id,
				fmt.Sprintf("%s of %q is %.6g at the end of its %.6g s cycle and %.6g at its start, so it jumps by %.6g each time the cycle repeats", tr.Prop, n.id, end, tr.Cycle, start, end-start),
				fmt.Sprintf("make the curve end the cycle where it starts: the value at t=%.6g equal to the value at t=0 (%.6g)", tr.Cycle, start),
				frames)
		}
	}
}

// trackIndex returns the index in the spec's keys of tr, a pointer into them.
func (w *sweeper) trackIndex(tr *Track) int {
	for i := range w.spec.Keys {
		if &w.spec.Keys[i] == tr {
			return i
		}
	}
	return -1
}

// seam measures the jump at the loop seam and reports loop-seam for each animated node whose local transform at the end of the clip differs from frame 1. Spins are left out of the blame, since spinSeams reports them: the end pose for the blame turns each spin to its start angle. The returned world-space stats keep each spin's residual modulo its symmetry, which is what the viewer sees.
func (w *sweeper) seam() *SeamStats {
	r, dur := w.r, w.spec.Duration()
	r.Pose(0)
	start := w.worlds()
	locals := make([]math3d.Transform, len(r.nodes))
	for i := range r.nodes {
		locals[i] = r.nodes[i].node.Local
	}

	r.pose(dur, func(sp *Spin) float64 { return sp.DegreesAt(0) + spinResidual(sp, dur) })
	st := &SeamStats{}
	for i, end := range w.worlds() {
		dp, dr, ds := transformDelta(start[i], end)
		st.MaxPosDelta = max(st.MaxPosDelta, float32(dp))
		st.MaxRotDeg = max(st.MaxRotDeg, float32(dr))
		st.MaxScaleDelta = max(st.MaxScaleDelta, float32(ds))
	}

	r.pose(dur, func(sp *Spin) float64 { return sp.DegreesAt(0) })
	for i := range r.nodes {
		n := &r.nodes[i]
		dp, dr, ds := transformDelta(locals[i], n.node.Local)
		if dp <= SeamPosTol && dr <= SeamRotTolDeg && ds <= SeamScaleTol {
			continue
		}
		field, fix := w.seamChannel(n)
		w.warn(diag.CodeLoopSeam, diag.StageSweep, field, n.id,
			fmt.Sprintf("%q does not end the loop where frame 1 starts: at t=%.6g s it is %s from t=0", n.id, dur, seamChange(dp, dr, ds)),
			fix,
			[]int{1, w.spec.Frames})
	}
	return st
}

// seamChannel returns the spec field a loop-seam finding on n is placed on, and its fix: n's first keyed track, else the IK chain that turns it, else its spin.
func (w *sweeper) seamChannel(n *animNode) (field, fix string) {
	dur := w.spec.Duration()
	for i, tr := range w.spec.Keys {
		if tr.Node == n.id && slices.Contains(n.tracks[:], &w.spec.Keys[i]) {
			return loaderr.Path("keys", i), fmt.Sprintf("make each curve on %q end where it starts (the value at t=%.6g equal to the value at t=0), or set cycle to a period that divides %.6g s", n.id, dur, dur)
		}
	}
	for i, ik := range w.spec.IK {
		if ik.Upper == n.id || ik.Lower == n.id {
			return loaderr.Path("ik", i), fmt.Sprintf("ik %q follows its target and its upper joint; loop the channels that move them so they return to their frame-1 pose at t=%.6g", ik.Name, dur)
		}
	}
	return loaderr.Join(loaderr.Path("spin", w.spinIndex(n.spin)), "degPerSec"), "make the spin end on a whole number of turns"
}

// worlds returns the world transform of every built object, in document order.
func (w *sweeper) worlds() []math3d.Transform {
	out := make([]math3d.Transform, 0, len(w.sc.Order))
	for _, id := range w.sc.Order {
		if n := w.sc.Built.Objects[id]; n != nil {
			out = append(out, n.WorldTransform())
		}
	}
	return out
}

// transformDelta returns how far b is from a: the position distance, the rotation angle in degrees and the largest scale component difference. The angle is 2·atan2(|v|, |w|) of a⁻¹·b in float64, which stays accurate near zero where acos does not.
func transformDelta(a, b math3d.Transform) (pos, rotDeg, scale float64) {
	pos = float64(b.Pos.Sub(a.Pos).Len())
	d := quat(a.Rot).conj().mul(quat(b.Rot))
	rotDeg = 2 * math.Atan2(math.Sqrt(d.x*d.x+d.y*d.y+d.z*d.z), math.Abs(d.w)) * 180 / math.Pi
	s := b.Scale.Sub(a.Scale)
	scale = float64(max(abs32(s.X), abs32(s.Y), abs32(s.Z)))
	return pos, rotDeg, scale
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
