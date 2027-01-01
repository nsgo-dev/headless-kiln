package animconstraints

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// depenetrateSlack is how far past the margin a correction pushes, so float rounding leaves the corrected frames clear of a check at the margin.
const depenetrateSlack = 1e-4

// depenetrateIterations bounds the pushes that move one limb clear at one frame.
const depenetrateIterations = 64

// Depenetrate sweeps o.Clips of doc as ClipPenetration does and moves each limb that comes within o.Margin of the body out of it: at each such frame it pushes the hand, or for a shin crossing the other thigh the knee, out along the direction that separates them until they clear the margin, and solves the limb with the two-bone IK of clip constrain, the elbow or knee kept in the plane it bends in. The correction eases in and out over o.Blend frames either side. Only the upper, lower and (for a leg) end bones' rotation curves of a corrected clip change, and only over the frames corrected and blended; every other curve, key and event is copied as it is. It returns the corrected clips, leaving out the ones with nothing to correct.
func Depenetrate(doc *gltf.Document, o PenetrationOptions) ([]scenecore4.GLBNodeAnimation, PenetrationReport, error) {
	if err := o.Validate(); err != nil {
		return nil, PenetrationReport{}, fmt.Errorf("clip depenetrate: %w", err)
	}
	r, err := newPenRig(doc, o.Map, o.Margin)
	if err != nil {
		return nil, PenetrationReport{}, fmt.Errorf("clip depenetrate: %w", err)
	}
	clips, err := penetrationClips(doc, o.Clips)
	if err != nil {
		return nil, PenetrationReport{}, fmt.Errorf("clip depenetrate: %w", err)
	}
	player, err := anim3d.NewPlayer(doc)
	if err != nil {
		return nil, PenetrationReport{}, fmt.Errorf("clip depenetrate: %w", err)
	}
	rep := r.Report(o)
	rep.Blend = o.Blend
	var out []scenecore4.GLBNodeAnimation
	for _, ai := range clips {
		name := doc.Animations[ai].Name
		times, frames, err := r.sampleClip(player, ai, o.FPS)
		if err != nil {
			return nil, rep, fmt.Errorf("clip depenetrate: clip %q: %w", name, err)
		}
		pc := PenetrationClip{Name: name, Frames: len(frames), Hits: r.hits(frames)}
		if len(pc.Hits) == 0 {
			rep.Clips = append(rep.Clips, pc)
			continue
		}
		if len(doc.Animations[ai].Pointers) > 0 {
			return nil, rep, fmt.Errorf("clip depenetrate: clip %q animates KHR_animation_pointer properties, which a corrected clip cannot carry over", name)
		}
		fixed := make([][]math3d.Transform, len(frames))
		for k := range frames {
			fixed[k] = slices.Clone(frames[k])
		}
		touched := map[int][]bool{}
		// The legs go first, so the arms are measured against the thighs where the legs end up.
		order := make([]int, 0, len(r.limbs))
		for _, leg := range []bool{true, false} {
			for li, lm := range r.limbs {
				if lm.leg == leg {
					order = append(order, li)
				}
			}
		}
		for _, li := range order {
			changed, offset := r.correctLimb(fixed, li, o.Blend)
			if len(changed) == 0 {
				continue
			}
			lm := r.limbs[li]
			joints := []int{lm.upper, lm.lower}
			if lm.leg || lm.holds {
				joints = append(joints, lm.end)
			}
			for _, j := range joints {
				if touched[j] == nil {
					touched[j] = make([]bool, len(frames))
				}
				for _, k := range changed {
					touched[j][k] = true
				}
			}
			oneBased := make([]int, len(changed))
			for i, k := range changed {
				oneBased[i] = k + 1
			}
			pc.Corrections = append(pc.Corrections, PenetrationCorrection{Limb: r.rp.Rig.BoneName(lm.moved), Frames: diag.Ranges(oneBased), Offset: animcore.R6(float64(offset))})
		}
		pc.Remaining = r.hits(fixed)
		rep.Clips = append(rep.Clips, pc)
		an, err := spliceRotations(doc, ai, times, frames, fixed, touched)
		if err != nil {
			return nil, rep, fmt.Errorf("clip depenetrate: clip %q: %w", name, err)
		}
		out = append(out, an)
	}
	return out, rep, nil
}

// correctLimb moves limb li clear of the body in every frame of frames that has it within the margin, eases the correction over blend frames either side, and writes the result into frames. It returns the 0-based frames it changed, in order, and the farthest the limb's moved joint went.
func (r *penRig) correctLimb(frames [][]math3d.Transform, li, blend int) ([]int, float32) {
	n := len(frames)
	offending := make([]bool, n)
	for k := range frames {
		if w, ok := r.worst(r.rp.Globals(frames[k]), li); ok && w.clearance < r.margin {
			offending[k] = true
		}
	}
	deltas := make([]penFix, n)
	solved := make([]bool, n)
	var result [][]math3d.Transform
	var weights []float32
	// A blended frame can fall inside the margin where the source did not; it is then solved too, and the blend laid again.
	for range 4 {
		for k := range n {
			if offending[k] && !solved[k] {
				deltas[k] = r.solveLimb(frames[k], li)
				solved[k] = true
			}
		}
		weights = make([]float32, n)
		eased := make([]penFix, n)
		for k := range n {
			if offending[k] {
				weights[k], eased[k] = 1, deltas[k]
				continue
			}
			// The nearest corrected frame, the earlier on a tie, sets the direction.
			for d := 1; d <= blend; d++ {
				src := -1
				if k-d >= 0 && offending[k-d] {
					src = k - d
				} else if k+d < n && offending[k+d] {
					src = k + d
				}
				if src < 0 {
					continue
				}
				x := 1 - float32(d)/float32(blend+1)
				weights[k] = x * x * (3 - 2*x)
				eased[k] = penFix{deltas[src].move.Scale(weights[k]), deltas[src].turn.Scale(weights[k])}
				break
			}
		}
		result = make([][]math3d.Transform, n)
		grew := false
		for k := range n {
			if weights[k] == 0 {
				continue
			}
			result[k] = r.applyLimb(frames[k], li, eased[k])
			if !offending[k] {
				if w, ok := r.worst(r.rp.Globals(result[k]), li); ok && w.clearance < r.margin {
					offending[k], grew = true, true
				}
			}
		}
		if !grew {
			break
		}
	}
	var changed []int
	var offset float32
	for k := range n {
		if weights[k] == 0 {
			continue
		}
		moved := r.limbs[li].moved
		offset = max(offset, r.rp.Globals(result[k])[moved].Pos.Sub(r.rp.Globals(frames[k])[moved].Pos).Len())
		frames[k] = result[k]
		changed = append(changed, k)
	}
	return changed, offset
}

// penFix corrects a limb: its hand, or a leg's knee, moved by move, and a hand that holds a prop turned by the rotation vector turn, both in model space.
type penFix struct {
	move, turn math3d.Vec3
}

// maxPropTurn is the most in radians a correction turns a hand to swing its prop clear.
const maxPropTurn = 1.0

// solveLimb returns the correction that, given to applyLimb, moves limb li clear of every body capsule by the margin in the pose local, pushing again from wherever the last push left it; a prop in the way is swung clear about the hand more than the hand is moved. A limb that cannot reach clear gets the correction of its last push.
func (r *penRig) solveLimb(local []math3d.Transform, li int) penFix {
	target := r.margin + depenetrateSlack
	var fix penFix
	for range depenetrateIterations {
		g := r.rp.Globals(r.applyLimb(local, li, fix))
		w, ok := r.worst(g, li)
		if !ok || w.clearance >= target {
			break
		}
		short := target - w.clearance
		if !w.prop {
			fix.move = fix.move.Add(w.n.Scale(short))
			continue
		}
		lever := w.at.Sub(g[r.limbs[li].end].Pos)
		axis := lever.Cross(w.n)
		if axis.Len() < 0.2*lever.Len() || lever.Len() < 1e-3 {
			fix.move = fix.move.Add(w.n.Scale(short))
			continue
		}
		fix.turn = fix.turn.Add(axis.Norm().Scale(0.75 * short / lever.Len()))
		if l := fix.turn.Len(); l > maxPropTurn {
			fix.turn = fix.turn.Scale(maxPropTurn / l)
		}
		fix.move = fix.move.Add(w.n.Scale(0.3 * short))
	}
	return fix
}

// applyLimb returns local with limb li solved by the two-bone IK of clip constrain: an arm's hand moved by fix and turned by it, its elbow kept in the plane the arm bends in; a leg's knee pulled toward its place moved by fix, the foot kept where it is and turned as it was. A zero delta still solves, so it is only called on frames being changed.
func (r *penRig) applyLimb(local []math3d.Transform, li int, fix penFix) []math3d.Transform {
	out := slices.Clone(local)
	lm := r.limbs[li]
	g := r.rp.Globals(out)
	rc := resolvedConstraint{typ: ConstraintTwoBoneIK, upper: lm.upper, lower: lm.lower, end: lm.end, target: -1, pole: -1, influence: 1}
	if !lm.leg {
		t := g[lm.end].Pos.Add(fix.move)
		rc.targetPos = &t
		evaluateConstraint(r.rp, out, rc)
		if a := fix.turn.Len(); a > 1e-7 {
			g = r.rp.Globals(out)
			q := math3d.QuatFromAxisAngle(fix.turn.Scale(1/a), a).Mul(g[lm.end].Rot)
			out[lm.end].Rot = r.rp.ParentG(g, lm.end).Rot.Inverse().Mul(q).Norm()
		}
		return out
	}
	t, pole := g[lm.end].Pos, g[lm.lower].Pos.Add(fix.move)
	rc.targetPos, rc.polePos = &t, &pole
	foot := g[lm.end].Rot
	evaluateConstraint(r.rp, out, rc)
	g = r.rp.Globals(out)
	out[lm.end].Rot = r.rp.ParentG(g, lm.end).Rot.Inverse().Mul(foot).Norm()
	return out
}

// spliceRotations returns the clip ai of doc with the rotation curves of the joints in touched rewritten from fixed over the frames touched marks, keyed at times, and every other curve and event copied. A linear curve keeps its keys outside each changed run and the frames either side of it, which are keyed at the source's value there, so it plays as before up to the run; a stepped, cubic or missing curve is keyed at every frame.
func spliceRotations(doc *gltf.Document, ai int, times []float64, src, fixed [][]math3d.Transform, touched map[int][]bool) (scenecore4.GLBNodeAnimation, error) {
	a := &doc.Animations[ai]
	an := scenecore4.GLBNodeAnimation{Name: a.Name}
	for _, t := range times {
		an.Times = append(an.Times, float32(t))
	}
	for _, ch := range a.Channels {
		if ch.Path == gltf.PathRotation && touched[ch.TargetNode] != nil {
			continue
		}
		an.Channels = append(an.Channels, scenecore2.GLBNodeChannel{Node: ch.TargetNode, Path: string(ch.Path), Values: slices.Clone(ch.Values), Times: slices.Clone(ch.Times), Interpolation: string(ch.Interpolation)})
	}
	joints := make([]int, 0, len(touched))
	for j := range touched {
		joints = append(joints, j)
	}
	slices.Sort(joints)
	for _, j := range joints {
		var srcCh *gltf.AnimationChannel
		for i := range a.Channels {
			if a.Channels[i].TargetNode == j && a.Channels[i].Path == gltf.PathRotation {
				srcCh = &a.Channels[i]
				break
			}
		}
		an.Channels = append(an.Channels, spliceRotation(j, srcCh, an.Times, src, fixed, touched[j]))
	}
	clip, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		return an, err
	}
	for _, ev := range clip.Events {
		an.Events = append(an.Events, scenecore2.GLBClipEvent{Time: ev.Time, Name: ev.Name, Payload: ev.Payload, Data: ev.Data})
	}
	return an, nil
}

func spliceRotation(j int, ch *gltf.AnimationChannel, grid []float32, src, fixed [][]math3d.Transform, touched []bool) scenecore2.GLBNodeChannel {
	n := len(grid)
	type key struct {
		t     float32
		q     [4]float32
		fresh bool
	}
	value := func(k int) key {
		if touched[k] {
			q := fixed[k][j].Rot.Norm()
			return key{t: grid[k], q: [4]float32{q.X, q.Y, q.Z, q.W}, fresh: true}
		}
		// An unchanged frame keeps the source key there, its time and value bit for bit, when it has one within a microsecond.
		if ch != nil && ch.Interpolation == gltf.InterpolationLinear && ch.Stride == 4 {
			i, _ := slices.BinarySearch(ch.Times, grid[k])
			for _, c := range []int{i, i - 1} {
				if c >= 0 && c < len(ch.Times) && math.Abs(float64(ch.Times[c]-grid[k])) <= 1e-6 {
					v := ch.Values[4*c : 4*c+4]
					return key{t: ch.Times[c], q: [4]float32{v[0], v[1], v[2], v[3]}}
				}
			}
		}
		q := src[k][j].Rot
		return key{t: grid[k], q: [4]float32{q.X, q.Y, q.Z, q.W}, fresh: true}
	}
	var keys []key
	if ch == nil || ch.Interpolation != gltf.InterpolationLinear || ch.Stride != 4 || len(ch.Times) == 0 {
		for k := range n {
			keys = append(keys, value(k))
		}
	} else {
		// window marks the frames keyed from the grid: each changed run and the frame either side.
		window := make([]bool, n)
		for k := range n {
			if touched[k] {
				for d := -1; d <= 1; d++ {
					if k+d >= 0 && k+d < n {
						window[k+d] = true
					}
				}
			}
		}
		inside := func(t float32) bool {
			for k := 0; k < n; k++ {
				if !window[k] {
					continue
				}
				e := k
				for e+1 < n && window[e+1] {
					e++
				}
				if t >= grid[k]-1e-6 && t <= grid[e]+1e-6 {
					return true
				}
				k = e
			}
			return false
		}
		for i, t := range ch.Times {
			if !inside(t) {
				v := ch.Values[4*i : 4*i+4]
				keys = append(keys, key{t: t, q: [4]float32{v[0], v[1], v[2], v[3]}})
			}
		}
		for k := range n {
			if window[k] {
				keys = append(keys, value(k))
			}
		}
		slices.SortStableFunc(keys, func(a, b key) int {
			switch {
			case a.t < b.t:
				return -1
			case a.t > b.t:
				return 1
			}
			return 0
		})
	}
	out := scenecore2.GLBNodeChannel{Node: j, Path: string(gltf.PathRotation), Interpolation: string(gltf.InterpolationLinear)}
	for i, k := range keys {
		q := k.q
		// A key made here takes the hemisphere of the key before it, so the curve turns the short way into it.
		if k.fresh && i > 0 {
			p := keys[i-1].q
			if p[0]*q[0]+p[1]*q[1]+p[2]*q[2]+p[3]*q[3] < 0 {
				q = [4]float32{-q[0], -q[1], -q[2], -q[3]}
				keys[i].q = q
			}
		}
		out.Times = append(out.Times, k.t)
		out.Values = append(out.Values, q[0], q[1], q[2], q[3])
	}
	return out
}
