// Package templatewrap fits a rigged template mesh onto a target mesh without changing the template's topology, the template wrap of R3DS Wrap and Faceform: the output keeps the template's triangles, UVs, skin weights, skeleton and morph targets and takes the target's shape. It aligns the template by landmark pairs (Umeyama) or by principal axes and iterated closest points, fits it with optimal-step non-rigid ICP (Amberg et al. 2007) from stiff to loose, projects it onto the target with smoothing, then moves the joints with the surface around them and recomputes the inverse bind matrices.
package templatewrap

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// The ways Options.Align takes.
const (
	AlignAuto      = "auto"
	AlignLandmarks = "landmarks"
	AlignPCA       = "pca"
	AlignNone      = "none"
)

// Defaults of Options.
const (
	DefaultStiffnessStart = 40.0
	DefaultStiffnessEnd   = 0.5
	DefaultSteps          = 8
	DefaultMaxAngle       = 60.0
	DefaultSmooth         = 3
	DefaultAutoWeight     = 0.05
)

// Options steer Wrap.
type Options struct {
	// Landmarks are pairs the fit must meet, nil for none.
	Landmarks *Landmarks
	// Auto, when AutoHumanoid, adds the pairs autorig's humanoid fit detects on both meshes, as Landmarks.Auto does.
	Auto string
	// Align picks the rigid and scale alignment: AlignAuto (landmarks when three or more pairs fix a rotation, else principal axes), AlignLandmarks, AlignPCA or AlignNone.
	Align string
	// StiffnessStart and StiffnessEnd bound the stiffness schedule, Steps the number of steps between them, geometric.
	StiffnessStart, StiffnessEnd float64
	Steps                        int
	// MaxAngle rejects a correspondence whose target normal turns more than this many degrees from the template's.
	MaxAngle float64
	// MaxDist rejects a correspondence farther than this many metres, 0 for a distance from the fit's own spread.
	MaxDist float64
	// Project is how far, up to 1, the final pass moves the fitted surface onto the target: 0 means 1, a negative value skips the pass. Smooth is how many smoothing passes it spreads that move over, 0 meaning DefaultSmooth and a negative value none.
	Project float64
	Smooth  int
}

// CheckOptions reports what Wrap would refuse in o.
func CheckOptions(o Options) error { return o.normalize() }

func (o *Options) normalize() error {
	if o.Align == "" {
		o.Align = AlignAuto
	}
	if !slices.Contains([]string{AlignAuto, AlignLandmarks, AlignPCA, AlignNone}, o.Align) {
		return fmt.Errorf("align must be auto, landmarks, pca or none, got %q", o.Align)
	}
	if o.Auto == "" {
		o.Auto = AutoNone
	}
	if o.Auto != AutoNone && o.Auto != AutoHumanoid {
		return fmt.Errorf("auto landmarks must be none or humanoid, got %q", o.Auto)
	}
	if o.StiffnessStart == 0 {
		o.StiffnessStart = DefaultStiffnessStart
	}
	if o.StiffnessEnd == 0 {
		o.StiffnessEnd = DefaultStiffnessEnd
	}
	if !(o.StiffnessStart > 0) || !(o.StiffnessEnd > 0) || o.StiffnessEnd > o.StiffnessStart || math.IsInf(o.StiffnessStart, 0) {
		return fmt.Errorf("stiffness must run from a finite start down to an end above 0, got %v to %v", o.StiffnessStart, o.StiffnessEnd)
	}
	if o.Steps == 0 {
		o.Steps = DefaultSteps
	}
	if o.Steps < 1 || o.Steps > 64 {
		return fmt.Errorf("steps must be 1 to 64, got %d", o.Steps)
	}
	if o.MaxAngle == 0 {
		o.MaxAngle = DefaultMaxAngle
	}
	if !(o.MaxAngle > 0 && o.MaxAngle <= 180) {
		return fmt.Errorf("max angle must be in (0, 180] degrees, got %v", o.MaxAngle)
	}
	if o.MaxDist < 0 || math.IsNaN(o.MaxDist) || math.IsInf(o.MaxDist, 0) {
		return fmt.Errorf("max dist must be finite and >= 0, got %v", o.MaxDist)
	}
	switch {
	case math.IsNaN(o.Project) || o.Project > 1:
		return fmt.Errorf("project must be in [0, 1], got %v", o.Project)
	case o.Project == 0:
		o.Project = 1
	case o.Project < 0:
		o.Project = 0
	}
	switch {
	case o.Smooth > 100:
		return fmt.Errorf("smooth must be 0 to 100, got %d", o.Smooth)
	case o.Smooth == 0:
		o.Smooth = DefaultSmooth
	case o.Smooth < 0:
		o.Smooth = 0
	}
	return nil
}

// Result is what Wrap did to the template: its report and, for each joint node it moved, how far its local translation moved, which AdjustClips adds to the clips' translation keys.
type Result struct {
	Report
	offsets map[*scene3d.Node]math3d.Vec3
}

// Wrap fits template onto target in place. The target is read as drawn in its current pose; the template's parts are moved in their bind space, and its joints, inverse bind matrices, normals, tangents and morph targets follow.
func Wrap(template, target *scenemodel.Built, o Options) (*Result, error) {
	if template == nil || target == nil {
		return nil, errors.New("templatewrap: both a template and a target are needed")
	}
	if err := o.normalize(); err != nil {
		return nil, err
	}
	tpl := newSurface(template)
	if len(tpl.tris) == 0 {
		return nil, errors.New("templatewrap: the template has no triangles")
	}
	tgtW := targetFromBuilt(target)
	if len(tgtW.tris) == 0 {
		return nil, errors.New("templatewrap: the target has no triangles")
	}
	res := &Result{offsets: map[*scene3d.Node]math3d.Vec3{}}
	rep := &res.Report
	rep.Vertices, rep.Triangles, rep.TargetTriangles = len(tpl.pos), len(tpl.tris), len(tgtW.tris)

	// Landmarks, in world space.
	var pairs []pair
	auto := o.Auto
	if o.Landmarks != nil {
		ps, err := resolveLandmarks(o.Landmarks, tpl, tgtW, func(i int) (v3, bool) {
			if i < 0 || i >= len(tgtW.first) || tgtW.first[i] < 0 {
				return v3{}, false
			}
			return tgtW.pos[tgtW.first[i]], true
		})
		if err != nil {
			return nil, err
		}
		pairs = ps
		if o.Landmarks.Auto == AutoHumanoid {
			auto = AutoHumanoid
		}
	}
	if auto == AutoHumanoid {
		w := DefaultAutoWeight
		if o.Landmarks != nil && o.Landmarks.Weight > 0 {
			w *= o.Landmarks.Weight
		}
		ap, skipped, err := autoPairs(tpl, tgtW, w)
		if err != nil {
			return nil, err
		}
		pairs = append(pairs, ap...)
		rep.Landmarks.AutoSkipped = skipped
	}

	// Rigid and scale alignment.
	sim := identitySim()
	method := AlignNone
	if o.Align != AlignNone {
		var ok bool
		if o.Align != AlignPCA && len(pairs) >= 3 {
			a, b := make([]v3, len(pairs)), make([]v3, len(pairs))
			w := make([]float64, len(pairs))
			for i := range pairs {
				a[i], b[i], w[i] = pairs[i].eval(tpl.pos), pairs[i].target, pairs[i].weight
			}
			sim, ok = fitSimilarity(a, b, w, true)
			if ok {
				method = AlignLandmarks
			}
		}
		if !ok {
			if o.Align == AlignLandmarks {
				return nil, errors.New("templatewrap: aligning by landmarks needs three or more pairs that are not all on one line")
			}
			sim = pcaAlign(tpl, tgtW)
			method = AlignPCA
		}
	}
	rep.Alignment = Alignment{Method: method, Scale: sim.S, RotationDeg: rotationAngle(sim.R), Translation: sim.T}

	aligned := make([]v3, len(tpl.pos))
	for i, p := range tpl.pos {
		aligned[i] = sim.apply(p)
	}
	lo, hi := bounds(aligned)
	center := scale(add(lo, hi), 0.5)
	size := dist(lo, hi)
	if size <= 0 {
		return nil, errors.New("templatewrap: the template has no extent")
	}
	toN := func(p v3) v3 { return scale(sub(p, center), 1/size) }
	fromN := func(p v3) v3 { return add(center, scale(p, size)) }
	vn := make([]v3, len(aligned))
	for i, p := range aligned {
		vn[i] = toN(p)
	}
	tpos := make([]v3, len(tgtW.pos))
	for i, p := range tgtW.pos {
		tpos[i] = toN(p)
	}
	tgt := newTargetSurface(tpos, tgtW.tris)

	lms := make([]lmPair, len(pairs))
	for i, p := range pairs {
		lms[i] = lmPair{idx: p.idx, w: p.w, target: toN(p.target)}
	}

	// Non-rigid fit, stiff to loose.
	solver := newNICP(vn, tpl.adj)
	cosMax := math.Cos(o.MaxAngle * math.Pi / 180)
	maxDistN := o.MaxDist / size
	cur := make([]v3, len(vn))
	w := make([]float64, len(vn))
	u := make([]v3, len(vn))
	positions := func() {
		parallelFor(len(vn), func(lo, hi int) {
			for i := lo; i < hi; i++ {
				cur[i] = solver.at(i)
			}
		})
	}
	positions()
	for step := range o.Steps {
		alpha := o.StiffnessStart
		if o.Steps > 1 {
			alpha = o.StiffnessStart * math.Pow(o.StiffnessEnd/o.StiffnessStart, float64(step)/float64(o.Steps-1))
		}
		beta2 := 10 * max(alpha*alpha, 1)
		frac := 0.0
		if o.Steps > 1 {
			frac = float64(step) / float64(o.Steps-1)
		}
		for i := range lms {
			lms[i].beta2 = beta2 * pairs[i].weight * pairs[i].weight
			// A joint guessed from each mesh's shape places the limbs, then lets go over the first half of the schedule so the surface decides the detail.
			if pairs[i].auto {
				lms[i].beta2 *= max(0, 1-2*frac)
			}
		}
		st := Step{Stiffness: alpha}
		for inner := range 4 {
			// The distance limit loosens the stiff steps, which must reach a limb posed far from the template's, and tightens toward the loose ones, which fit detail.
			floor := 0.25 * math.Pow(0.03/0.25, frac)
			matched, mean := correspond(tpl, tgt, cur, cosMax, maxDistN, 3, floor, 0.3, w, u)
			back := reverseCorrespond(tpl, tgt, cur, cosMax, maxDistN, floor, float64(len(vn)))
			sys := &nicpSystem{s: solver, alpha2: alpha * alpha, eps: 1e-6 * max(alpha*alpha, 1), w: w, u: u, lms: append(slices.Clone(lms), back...)}
			st.CGIterations += sys.solve(250, 1e-5)
			prev := slices.Clone(cur)
			positions()
			move := 0.0
			for i := range cur {
				move = max(move, dist(cur[i], prev[i]))
			}
			st.Matched, st.MeanDistance = float64(matched)/float64(len(vn)), mean*size
			st.Iterations = inner + 1
			if move < 1e-4 {
				break
			}
		}
		rep.Steps = append(rep.Steps, st)
	}

	// The affine transforms' linear parts give the orientation each triangle should keep, which the projection and the report check flips against.
	lin := make([]m3, len(vn))
	for i := range vn {
		lin[i] = solver.linear(i)
	}
	refNormal := func(t [3]int32) v3 {
		var m m3
		for _, k := range t {
			for r := range 3 {
				for c := range 3 {
					m[r][c] += lin[k][r][c] / 3
				}
			}
		}
		n := cross(sub(vn[t[1]], vn[t[0]]), sub(vn[t[2]], vn[t[0]]))
		return m.cofactor().mul(n)
	}

	// Final projection, the move spread by screened smoothing so the template's triangles keep their shape, and undone on any triangle it would turn over.
	if o.Project > 0 {
		project(tpl, tgt, cur, o, cosMax, maxDistN, refNormal)
	}

	final := make([]v3, len(cur))
	for i, p := range cur {
		final[i] = fromN(p)
	}
	measure(rep, tpl, tgtW, aligned, final, refNormal, cur, pairs)

	restNrm := tpl.vertexNormals(tpl.pos)
	newNrm := tpl.vertexNormals(final)
	jac := jacobians(tpl, final, restNrm, newNrm)
	if err := applyToTemplate(template, tpl, final, restNrm, newNrm, jac, res); err != nil {
		return nil, err
	}
	return res, nil
}

// correspond finds, for each current template point, the closest target point, keeping it when it is within the distance limit, its normal within the angle limit and it is not on a hole's border; it fills w and u and returns how many it kept and their mean distance. With no fixed limit, the limit is k times the median distance, clamped to [lo, hi].
func correspond(tpl *surface, tgt *targetSurface, cur []v3, cosMax, maxDist, k, lo, hi float64, w []float64, u []v3) (int, float64) {
	nrm := tpl.vertexNormals(cur)
	hits := make([]hit, len(cur))
	parallelFor(len(cur), func(a, b int) {
		for i := a; i < b; i++ {
			hits[i] = tgt.closest(cur[i])
		}
	})
	limit := maxDist
	if limit <= 0 {
		ds := make([]float64, 0, len(hits))
		for _, h := range hits {
			if h.tri >= 0 {
				ds = append(ds, math.Sqrt(h.d2))
			}
		}
		slices.Sort(ds)
		med := 0.0
		if len(ds) > 0 {
			med = ds[len(ds)/2]
		}
		limit = min(hi, max(lo, k*med))
	}
	n, sum := 0, 0.0
	for i, h := range hits {
		w[i] = 0
		if h.tri < 0 || h.border {
			continue
		}
		d := math.Sqrt(h.d2)
		if d > limit {
			continue
		}
		if dot(nrm[i], h.n) < cosMax {
			continue
		}
		w[i], u[i] = 1, h.p
		n++
		sum += d
	}
	if n == 0 {
		return 0, 0
	}
	return n, sum / float64(n)
}

// reverseCorrespond pulls the template toward what it does not yet cover: for each sampled target vertex, the nearest point of the current template, kept under the same limits as the forward correspondences, becomes a pull on its triangle's corners toward the target vertex. Without it a limb the target holds farther out, or longer, keeps its end short of the target's, since a vertex only ever looks for the surface nearest itself. The pulls together weigh half the forward ones.
func reverseCorrespond(tpl *surface, tgt *targetSurface, cur []v3, cosMax, maxDist, floor, nTemplate float64) []lmPair {
	surf := newTargetSurface(cur, tpl.tris)
	idx := sample(len(tgt.pos), 3000)
	hits := make([]hit, len(idx))
	parallelFor(len(idx), func(a, b int) {
		for k := a; k < b; k++ {
			hits[k] = surf.closest(tgt.pos[idx[k]])
		}
	})
	limit := maxDist
	if limit <= 0 {
		ds := make([]float64, 0, len(hits))
		for _, h := range hits {
			if h.tri >= 0 {
				ds = append(ds, math.Sqrt(h.d2))
			}
		}
		slices.Sort(ds)
		med := 0.0
		if len(ds) > 0 {
			med = ds[len(ds)/2]
		}
		limit = min(0.3, max(floor, 3*med))
	}
	beta2 := 0.5 * nTemplate / float64(max(1, len(idx)))
	var out []lmPair
	for k, h := range hits {
		if h.tri < 0 || math.Sqrt(h.d2) > limit {
			continue
		}
		vi := idx[k]
		if dot(tgt.vnorm[vi], h.n) < cosMax {
			continue
		}
		tr := surf.tris[h.tri]
		out = append(out, lmPair{idx: []int32{tr[0], tr[1], tr[2]}, w: []float64{h.w[0], h.w[1], h.w[2]}, target: tgt.pos[vi], beta2: beta2})
	}
	return out
}

func project(tpl *surface, tgt *targetSurface, cur []v3, o Options, cosMax, maxDistN float64, refNormal func([3]int32) v3) {
	n := len(cur)
	w := make([]float64, n)
	u := make([]v3, n)
	for range 3 {
		correspond(tpl, tgt, cur, cosMax, maxDistN, 2, 0.01, 0.05, w, u)
		d := make([]v3, n)
		for i := range cur {
			if w[i] > 0 {
				d[i] = sub(u[i], cur[i])
			}
		}
		disp := slices.Clone(d)
		for range o.Smooth {
			next := make([]v3, n)
			for i := range disp {
				var avg v3
				if len(tpl.adj[i]) > 0 {
					for _, j := range tpl.adj[i] {
						avg = add(avg, disp[j])
					}
					avg = scale(avg, 1/float64(len(tpl.adj[i])))
				} else {
					avg = disp[i]
				}
				next[i] = scale(add(scale(d[i], w[i]), avg), 1/(w[i]+1))
			}
			disp = next
		}
		f := make([]float64, n)
		for i := range f {
			f[i] = o.Project
		}
		moved := func() []v3 {
			out := make([]v3, n)
			for i := range cur {
				out[i] = add(cur[i], scale(disp[i], f[i]))
			}
			return out
		}
		next := moved()
		for range 6 {
			bad := false
			for _, t := range tpl.tris {
				ref := refNormal(t)
				nn := cross(sub(next[t[1]], next[t[0]]), sub(next[t[2]], next[t[0]]))
				on := cross(sub(cur[t[1]], cur[t[0]]), sub(cur[t[2]], cur[t[0]]))
				if dot(nn, ref) <= 0 && dot(on, ref) > 0 {
					for _, k := range t {
						f[k] *= 0.5
					}
					bad = true
				}
			}
			if !bad {
				break
			}
			next = moved()
		}
		for _, t := range tpl.tris {
			ref := refNormal(t)
			nn := cross(sub(next[t[1]], next[t[0]]), sub(next[t[2]], next[t[0]]))
			on := cross(sub(cur[t[1]], cur[t[0]]), sub(cur[t[2]], cur[t[0]]))
			if dot(nn, ref) <= 0 && dot(on, ref) > 0 {
				for _, k := range t {
					f[k] = 0
				}
			}
		}
		copy(cur, moved())
	}
}

// jacobians estimates each welded vertex's deformation gradient from its ring of edges and its normal, rest to final, which carries morph target deltas through the fit.
func jacobians(tpl *surface, final, restN, newN []v3) []m3 {
	out := make([]m3, len(final))
	parallelFor(len(final), func(lo, hi int) {
		for i := lo; i < hi; i++ {
			var ee, fe m3
			lr, lf := 0.0, 0.0
			for _, j := range tpl.adj[i] {
				e := sub(tpl.pos[j], tpl.pos[i])
				f := sub(final[j], final[i])
				lr += norm(e)
				lf += norm(f)
				for r := range 3 {
					for c := range 3 {
						ee[r][c] += e[r] * e[c]
						fe[r][c] += f[r] * e[c]
					}
				}
			}
			k := float64(len(tpl.adj[i]))
			if k == 0 || lr == 0 {
				out[i] = ident3()
				continue
			}
			lr, lf = lr/k, lf/k
			e, f := scale(restN[i], lr), scale(newN[i], lf)
			for r := range 3 {
				for c := range 3 {
					ee[r][c] += e[r] * e[c]
					fe[r][c] += f[r] * e[c]
				}
			}
			inv, ok := ee.inverse()
			if !ok {
				out[i] = ident3().scaled(lf / lr)
				continue
			}
			out[i] = fe.mulM(inv)
		}
	})
	return out
}
