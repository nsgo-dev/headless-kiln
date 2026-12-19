package sceneclothproxy

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultSimBonesBones is the default number of joints SimBones fits.
	DefaultSimBonesBones = 16
	// MaxSimBonesBones caps the joints SimBones fits, the most glTF engines skin in one draw.
	MaxSimBonesBones = 256
	// DefaultSimBonesInfluences is the default number of joints that move one vertex, the four of glTF's JOINTS_0.
	DefaultSimBonesInfluences = 4
	// DefaultSimBonesIterations is the default number of weight and transform refinement passes.
	DefaultSimBonesIterations = 4
	// MaxSimBonesIterations caps the refinement passes.
	MaxSimBonesIterations = 50

	// simBonesClusterPasses bounds the rigid clustering that places the joints before the weights are solved.
	simBonesClusterPasses = 12
	// simBonesMinWeight is the influence below which a weight is dropped and the rest renormalized.
	simBonesMinWeight = 1e-4
)

// SimBonesOptions configures BakeSimBones.
type SimBonesOptions struct {
	// Clip names the embedded clip to convert; empty selects the first.
	Clip string
	// FPS is the sampling rate (default DefaultVATFPS).
	FPS int
	// Frames overrides the sampled frame count; 0 derives it from the clip duration and FPS.
	Frames int
	// Bones is the number of joints to fit (default DefaultSimBonesBones), at most the vertex count.
	Bones int
	// Influences is the most joints that move one vertex, 1 to 4 (default DefaultSimBonesInfluences).
	Influences int
	// Iterations is the number of weight and transform refinement passes (default DefaultSimBonesIterations).
	Iterations int
	// ObjectID optionally restricts the conversion to one object and its descendants.
	ObjectID string
}

// SimBonesReport describes a conversion and how closely the skinned result follows the source frames.
type SimBonesReport struct {
	Clip          string  `json:"clip"`
	Vertices      int     `json:"vertices"`
	Frames        int     `json:"frames"`
	FPS           int     `json:"fps"`
	Duration      float64 `json:"duration"`
	Bones         int     `json:"bones"`
	Influences    int     `json:"influences"`
	MeanInfluence float64 `json:"meanInfluence"`
	Iterations    int     `json:"iterations"`
	// Diagonal is the rest pose's bounding diagonal, the scale the errors read against.
	Diagonal float64 `json:"diagonal"`
	// RMSError and MaxError are the distances between the skinned and the source vertices over every frame, in scene units.
	RMSError   float64 `json:"rmsError"`
	MaxError   float64 `json:"maxError"`
	WorstFrame int     `json:"worstFrame"`
	// BoneVertices counts, per joint, the vertices it weighs most.
	BoneVertices []int `json:"boneVertices"`
}

// SimBonesResult is the skinned GLB and its report.
type SimBonesResult struct {
	Report SimBonesReport
	GLB    []byte
}

// sbXf is a rigid transform: a row-major rotation r and a translation t.
type sbXf struct {
	r [9]float64
	t [3]float64
}

func (x *sbXf) Apply(p [3]float64) [3]float64 {
	return [3]float64{
		x.r[0]*p[0] + x.r[1]*p[1] + x.r[2]*p[2] + x.t[0],
		x.r[3]*p[0] + x.r[4]*p[1] + x.r[5]*p[2] + x.t[1],
		x.r[6]*p[0] + x.r[7]*p[1] + x.r[8]*p[2] + x.t[2],
	}
}

// BakeSimBones converts the vertex animation of an embedded clip, such as a cloth, soft body or mesh cache bake stored as morph targets, into a skinned mesh driven by Bones rigid joints, the skinning decomposition of Houdini's Skinning Converter and Dem Bones, so an engine that plays skeletons but not vertex animation can play it. It clusters the vertices by how they move, fits each cluster's rigid transform per frame, then alternates solving each vertex's convex weights over its best Influences joints and refitting each joint's transforms against those weights. The output keeps the rest-pose mesh in world space with one clip of joint rotations and translations and no morph targets.
func BakeSimBones(b *scenemodel.Built, opts SimBonesOptions) (*SimBonesResult, error) {
	if b == nil {
		return nil, errors.New("simbones: nil built scene")
	}
	fps := sbDefault(opts.FPS, DefaultVATFPS)
	if fps < 1 || fps > 240 {
		return nil, fmt.Errorf("simbones: fps must be between 1 and 240, got %d", fps)
	}
	if opts.Frames < 0 {
		return nil, fmt.Errorf("simbones: frames must be >= 0, got %d", opts.Frames)
	}
	nBones := sbDefault(opts.Bones, DefaultSimBonesBones)
	if nBones < 1 || nBones > MaxSimBonesBones {
		return nil, fmt.Errorf("simbones: bones must be between 1 and %d, got %d", MaxSimBonesBones, nBones)
	}
	infl := sbDefault(opts.Influences, DefaultSimBonesInfluences)
	if infl < 1 || infl > 4 {
		return nil, fmt.Errorf("simbones: influences must be between 1 and 4, got %d", infl)
	}
	iters := opts.Iterations
	if iters == 0 {
		iters = DefaultSimBonesIterations
	}
	if iters < 0 || iters > MaxSimBonesIterations {
		return nil, fmt.Errorf("simbones: iterations must be between 0 and %d, got %d", MaxSimBonesIterations, iters)
	}

	s, err := sampleSimBonesClip(b, opts.Clip, fps, opts.Frames, opts.ObjectID)
	if err != nil {
		return nil, err
	}
	nV, nF := len(s.rest), len(s.frames)
	nBones = min(nBones, nV)
	infl = min(infl, nBones)

	fit := simBonesFit(s.rest, s.frames, nBones, infl, iters)

	rep := SimBonesReport{
		Clip: s.clip, Vertices: nV, Frames: nF, FPS: fps, Duration: s.duration,
		Bones: nBones, Influences: infl, Iterations: iters,
		BoneVertices: make([]int, nBones),
	}
	lo, hi := s.rest[0], s.rest[0]
	for _, p := range s.rest {
		for c := range 3 {
			lo[c], hi[c] = math.Min(lo[c], p[c]), math.Max(hi[c], p[c])
		}
	}
	rep.Diagonal = sbRound(math.Sqrt(sbSq(scenecore3.Sub3(hi, lo))))
	var sum float64
	for f := range nF {
		for v := range nV {
			e := sbSq(scenecore3.Sub3(fit.Skin(v, f, s.rest[v]), s.frames[f][v]))
			sum += e
			if d := math.Sqrt(e); d > rep.MaxError {
				rep.MaxError, rep.WorstFrame = d, f
			}
		}
	}
	rep.RMSError = sbRound(math.Sqrt(sum / float64(nV*nF)))
	rep.MaxError = sbRound(rep.MaxError)
	nInfl := 0
	for v := range nV {
		nInfl += len(fit.joints[v])
		rep.BoneVertices[fit.joints[v][0]]++
	}
	rep.MeanInfluence = sbRound(float64(nInfl) / float64(nV))

	glb, err := buildSimBonesGLB(s, fit)
	if err != nil {
		return nil, fmt.Errorf("simbones: export: %w", err)
	}
	return &SimBonesResult{Report: rep, GLB: glb}, nil
}

func sbDefault(v, d int) int {
	if v == 0 {
		return d
	}
	return v
}

func sbSq(a [3]float64) float64 { return a[0]*a[0] + a[1]*a[1] + a[2]*a[2] }

func sbRound(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// simBonesSamples is a clip sampled in world space: the parts it covers, their rest positions and normals, and every frame's positions.
type simBonesSamples struct {
	clip        string
	duration    float64
	times       []float64
	events      []anim3d.ClipEvent // the clip's events, which the skinned clip keeps
	targets     []vatPartTarget
	rest, norms [][3]float64
	frames      [][][3]float64
}

// sampleSimBonesClip poses b at each sampled time of the clip as BakeVAT does and records the world positions of every visible part.
func sampleSimBonesClip(b *scenemodel.Built, clipName string, fps, frames int, objectID string) (*simBonesSamples, error) {
	var root *scene3d.Node
	if objectID != "" {
		if root = b.Objects[objectID]; root == nil {
			return nil, fmt.Errorf("simbones: unknown object id %q", objectID)
		}
	}
	model, anim, name, err := findVATClip(b, clipName)
	if err != nil {
		return nil, errors.New("simbones: " + strings.TrimPrefix(err.Error(), "vat bake: "))
	}
	s := &simBonesSamples{clip: name, duration: vatClipDuration(anim), events: scenefbx.ModelClipEvents(anim.Extras)}
	s.times = vatSampleTimes(s.duration, fps, frames)
	// Key the clip's end too, so the skinned clip keeps the source's length and loop point.
	if last := s.times[len(s.times)-1]; s.duration > last+1e-6 {
		s.times = append(s.times, s.duration)
	}
	if len(s.times) < 2 || s.times[len(s.times)-1] <= s.times[0] {
		return nil, fmt.Errorf("simbones: clip %q has no duration to sample", name)
	}
	n := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || (root != nil && !scenecore4.IsDescendantOrSelf(d.Node, root)) {
			continue
		}
		for pi := range d.Parts {
			if c := len(d.Parts[pi].Mesh.Positions); c > 0 {
				s.targets = append(s.targets, vatPartTarget{drawable: d, partIndex: pi, baseVert: n, vertCount: c})
				n += c
			}
		}
	}
	if n == 0 {
		return nil, errors.New("simbones: no visible mesh vertices to convert")
	}

	locals := make([]math3d.Transform, len(model.Nodes))
	for i, nd := range model.Nodes {
		if nd != nil {
			locals[i] = nd.Local
		}
	}
	byNode := map[*scene3d.Node][]*scenemodel.Drawable{}
	var morphs []vatMorphRest
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if d.Node != nil {
			byNode[d.Node] = append(byNode[d.Node], d)
		}
		if w := d.MorphWeights(); len(w) > 0 {
			morphs = append(morphs, vatMorphRest{drawable: d, weights: slices.Clone(w)})
		}
	}
	restore := func() {
		for i, nd := range model.Nodes {
			if nd != nil {
				nd.SetLocal(locals[i])
			}
		}
		for _, m := range morphs {
			_ = m.drawable.SetMorphWeights(m.weights)
		}
	}
	defer restore()
	sample := func(withNormals bool) ([][3]float64, [][3]float64) {
		pos := make([][3]float64, n)
		var nrm [][3]float64
		if withNormals {
			nrm = make([][3]float64, n)
		}
		for _, t := range s.targets {
			p, nm := sampleVATPartPose(t.drawable, t.partIndex)
			copy(pos[t.baseVert:], p)
			if withNormals {
				copy(nrm[t.baseVert:], nm)
			}
		}
		return pos, nrm
	}
	s.rest, s.norms = sample(true)
	s.frames = make([][][3]float64, len(s.times))
	for fi, t := range s.times {
		restore()
		applyVATClipAt(model, anim, byNode, float32(t))
		s.frames[fi], _ = sample(false)
	}
	return s, nil
}

// simBonesResultFit holds the fitted joints: per joint and frame a rigid transform from the rest pose, and per vertex its joints and convex weights, the heaviest first.
type simBonesResultFit struct {
	xf      [][]sbXf
	joints  [][]int
	weights [][]float64
}

func (r *simBonesResultFit) Skin(v, f int, p [3]float64) [3]float64 {
	var out [3]float64
	for k, j := range r.joints[v] {
		q := r.xf[j][f].Apply(p)
		w := r.weights[v][k]
		out[0] += w * q[0]
		out[1] += w * q[1]
		out[2] += w * q[2]
	}
	return out
}

// simBonesFit is the decomposition: farthest-point seeds on the vertex trajectories, rigid clustering (each vertex to the joint whose transforms predict it best), then iters passes of convex weight solving and per-joint weighted refitting, ending on a weight solve.
func simBonesFit(rest [][3]float64, frames [][][3]float64, nBones, infl, iters int) *simBonesResultFit {
	nV, nF := len(rest), len(frames)
	traj := func(a, b int) float64 {
		var d float64
		for f := range nF {
			d += sbSq(scenecore3.Sub3(frames[f][a], frames[f][b]))
		}
		return d + sbSq(scenecore3.Sub3(rest[a], rest[b]))
	}

	// Seeds: the vertex farthest from vertex 0's trajectory, then each next the one farthest from every seed.
	seeds := make([]int, 0, nBones)
	near := make([]float64, nV)
	first, best := 0, -1.0
	for v := range nV {
		if d := traj(v, 0); d > best {
			first, best = v, d
		}
	}
	seeds = append(seeds, first)
	assign := make([]int, nV)
	for v := range nV {
		near[v] = traj(v, first)
	}
	for len(seeds) < nBones {
		next, far := -1, -1.0
		for v := range nV {
			if near[v] > far {
				next, far = v, near[v]
			}
		}
		j := len(seeds)
		seeds = append(seeds, next)
		for v := range nV {
			if d := traj(v, next); d < near[v] {
				near[v], assign[v] = d, j
			}
		}
	}

	fit := &simBonesResultFit{xf: make([][]sbXf, nBones)}
	for j := range fit.xf {
		fit.xf[j] = make([]sbXf, nF)
	}
	errOf := func(v, j int) float64 {
		var e float64
		for f := range nF {
			e += sbSq(scenecore3.Sub3(fit.xf[j][f].Apply(rest[v]), frames[f][v]))
		}
		return e
	}
	members := make([][]int, nBones)
	refitRigid := func() {
		for j := range members {
			members[j] = members[j][:0]
		}
		for v, j := range assign {
			members[j] = append(members[j], v)
		}
		for j, m := range members {
			for f := range nF {
				prev := identityQuat
				if f > 0 {
					prev = fit.xf[j][f-1].quat()
				}
				fit.xf[j][f] = sbKabsch(len(m), func(i int) ([3]float64, [3]float64, float64) { return rest[m[i]], frames[f][m[i]], 1 }, prev)
			}
		}
	}
	for pass := range simBonesClusterPasses {
		refitRigid()
		changed := false
		errs := make([]float64, nV)
		for v := range nV {
			bj, be := assign[v], errOf(v, assign[v])
			for j := range nBones {
				if e := errOf(v, j); e < be {
					bj, be = j, e
				}
			}
			if bj != assign[v] {
				assign[v], changed = bj, true
			}
			errs[v] = be
		}
		// A joint left without vertices restarts at the worst predicted vertex of a joint that has more than one.
		counts := make([]int, nBones)
		for _, j := range assign {
			counts[j]++
		}
		for j := range nBones {
			if counts[j] > 0 {
				continue
			}
			worst, we := -1, -1.0
			for v := range nV {
				if counts[assign[v]] > 1 && errs[v] > we {
					worst, we = v, errs[v]
				}
			}
			counts[assign[worst]]--
			assign[worst], errs[worst], counts[j], changed = j, 0, 1, true
		}
		if !changed && pass > 0 {
			break
		}
	}
	refitRigid()

	fit.joints = make([][]int, nV)
	fit.weights = make([][]float64, nV)
	for v, j := range assign {
		fit.joints[v], fit.weights[v] = []int{j}, []float64{1}
	}
	for range iters {
		simBonesSolveWeights(fit, rest, frames, infl, errOf)
		simBonesRefit(fit, rest, frames)
	}
	if iters > 0 {
		simBonesSolveWeights(fit, rest, frames, infl, errOf)
	}
	return fit
}

// simBonesSolveWeights gives each vertex the convex weights over its infl best-predicting joints that best reproduce its frames: the least-squares solution over every subset of those joints that stays non-negative.
func simBonesSolveWeights(fit *simBonesResultFit, rest [][3]float64, frames [][][3]float64, infl int, errOf func(v, j int) float64) {
	nB, nF := len(fit.xf), len(frames)
	type cand struct {
		j int
		e float64
	}
	cands := make([]cand, nB)
	for v := range rest {
		for j := range nB {
			cands[j] = cand{j, errOf(v, j)}
		}
		slices.SortStableFunc(cands, func(a, b cand) int {
			switch {
			case a.e < b.e:
				return -1
			case a.e > b.e:
				return 1
			}
			return a.j - b.j
		})
		k := infl
		var G [4][4]float64
		var h [4]float64
		for f := range nF {
			var col [4][3]float64
			for a := range k {
				col[a] = fit.xf[cands[a].j][f].Apply(rest[v])
			}
			x := frames[f][v]
			for a := range k {
				h[a] += col[a][0]*x[0] + col[a][1]*x[1] + col[a][2]*x[2]
				for c := a; c < k; c++ {
					G[a][c] += col[a][0]*col[c][0] + col[a][1]*col[c][1] + col[a][2]*col[c][2]
				}
			}
		}
		for a := range k {
			for c := range a {
				G[a][c] = G[c][a]
			}
		}
		w, _ := sbConvexLS(G, h, k)
		joints, weights := fit.joints[v][:0], fit.weights[v][:0]
		var sum float64
		for a := range k {
			if w[a] >= simBonesMinWeight {
				joints, weights = append(joints, cands[a].j), append(weights, w[a])
				sum += w[a]
			}
		}
		if len(joints) == 0 {
			joints, weights, sum = append(joints, cands[0].j), append(weights, 1), 1
		}
		for i := range weights {
			weights[i] /= sum
		}
		// Heaviest first, ties by joint index, so the primary joint is stable.
		idx := make([]int, len(joints))
		for i := range idx {
			idx[i] = i
		}
		slices.SortStableFunc(idx, func(a, b int) int {
			switch {
			case weights[a] > weights[b]:
				return -1
			case weights[a] < weights[b]:
				return 1
			}
			return joints[a] - joints[b]
		})
		sj, sw := make([]int, len(idx)), make([]float64, len(idx))
		for i, o := range idx {
			sj[i], sw[i] = joints[o], weights[o]
		}
		fit.joints[v], fit.weights[v] = sj, sw
	}
}

// sbConvexLS minimizes wᵀGw − 2hᵀw over the first k weights with w ≥ 0 and Σw = 1 by solving the equality-constrained problem on every non-empty subset and keeping the cheapest feasible one. Singletons are always feasible.
func sbConvexLS(G [4][4]float64, h [4]float64, k int) ([4]float64, float64) {
	var best [4]float64
	bestCost := math.Inf(1)
	for mask := 1; mask < 1<<k; mask++ {
		var idx []int
		for a := range k {
			if mask&(1<<a) != 0 {
				idx = append(idx, a)
			}
		}
		n := len(idx)
		// KKT system [G_S 1; 1ᵀ 0][w; μ] = [h_S; 1], ridged so a joint repeated by another solves.
		var trace float64
		for _, a := range idx {
			trace += G[a][a]
		}
		ridge := 1e-12*trace/float64(n) + 1e-300
		var m [5][6]float64
		for r, a := range idx {
			for c, b := range idx {
				m[r][c] = G[a][b]
			}
			m[r][r] += ridge
			m[r][n] = 1
			m[r][n+1] = h[a]
			m[n][r] = 1
		}
		m[n][n+1] = 1
		sol, ok := sbSolve(&m, n+1)
		if !ok {
			continue
		}
		var w [4]float64
		feasible := true
		for r, a := range idx {
			if sol[r] < -1e-9 {
				feasible = false
				break
			}
			w[a] = math.Max(0, sol[r])
		}
		if !feasible {
			continue
		}
		var cost float64
		for a := range k {
			for b := range k {
				cost += w[a] * G[a][b] * w[b]
			}
			cost -= 2 * h[a] * w[a]
		}
		if math.IsInf(bestCost, 1) || cost < bestCost-1e-15*math.Abs(bestCost) {
			best, bestCost = w, cost
		}
	}
	return best, bestCost
}

// sbSolve solves the n×n system in the first n columns of m with right-hand side column n by Gaussian elimination with partial pivoting.
func sbSolve(m *[5][6]float64, n int) ([5]float64, bool) {
	var x [5]float64
	for c := range n {
		p := c
		for r := c + 1; r < n; r++ {
			if math.Abs(m[r][c]) > math.Abs(m[p][c]) {
				p = r
			}
		}
		if math.Abs(m[p][c]) < 1e-300 {
			return x, false
		}
		m[c], m[p] = m[p], m[c]
		for r := c + 1; r < n; r++ {
			f := m[r][c] / m[c][c]
			for k := c; k <= n; k++ {
				m[r][k] -= f * m[c][k]
			}
		}
	}
	for r := n - 1; r >= 0; r-- {
		s := m[r][n]
		for k := r + 1; k < n; k++ {
			s -= m[r][k] * x[k]
		}
		x[r] = s / m[r][r]
	}
	return x, true
}

// simBonesRefit updates each joint's transforms in turn with the others held: a vertex weighted w toward joint j must reach (x − Σ others)/w, which a rigid fit weighted w² minimizes, the bone update of smooth skinning decomposition.
func simBonesRefit(fit *simBonesResultFit, rest [][3]float64, frames [][][3]float64) {
	nB, nF := len(fit.xf), len(frames)
	type inf struct {
		v int
		k int
	}
	byJoint := make([][]inf, nB)
	for v, js := range fit.joints {
		for k, j := range js {
			byJoint[j] = append(byJoint[j], inf{v, k})
		}
	}
	for j := range nB {
		list := byJoint[j]
		if len(list) == 0 {
			continue
		}
		for f := range nF {
			targets := make([][3]float64, len(list))
			for i, it := range list {
				y := frames[f][it.v]
				for k, o := range fit.joints[it.v] {
					if k == it.k {
						continue
					}
					q := fit.xf[o][f].Apply(rest[it.v])
					w := fit.weights[it.v][k]
					y = [3]float64{y[0] - w*q[0], y[1] - w*q[1], y[2] - w*q[2]}
				}
				w := fit.weights[it.v][it.k]
				targets[i] = [3]float64{y[0] / w, y[1] / w, y[2] / w}
			}
			prev := fit.xf[j][f].quat()
			fit.xf[j][f] = sbKabsch(len(list), func(i int) ([3]float64, [3]float64, float64) {
				w := fit.weights[list[i].v][list[i].k]
				return rest[list[i].v], targets[i], w * w
			}, prev)
		}
	}
}

// identityQuat is (w, x, y, z) = (1, 0, 0, 0).
var identityQuat = [4]float64{1, 0, 0, 0}

// sbKabsch is the weighted rigid transform taking the points to their targets, by Horn's quaternion method. When the points leave the rotation undetermined (one point, or a line), it stays nearest prev.
func sbKabsch(n int, at func(i int) (p, q [3]float64, w float64), prev [4]float64) sbXf {
	var cp, cq [3]float64
	var ws float64
	for i := range n {
		p, q, w := at(i)
		ws += w
		for c := range 3 {
			cp[c] += w * p[c]
			cq[c] += w * q[c]
		}
	}
	if ws <= 0 {
		return sbFromQuat(identityQuat, [3]float64{})
	}
	for c := range 3 {
		cp[c] /= ws
		cq[c] /= ws
	}
	var S [3][3]float64
	for i := range n {
		p, q, w := at(i)
		a, b := scenecore3.Sub3(p, cp), scenecore3.Sub3(q, cq)
		for r := range 3 {
			for c := range 3 {
				S[r][c] += w * a[r] * b[c]
			}
		}
	}
	N := [4][4]float64{
		{S[0][0] + S[1][1] + S[2][2], S[1][2] - S[2][1], S[2][0] - S[0][2], S[0][1] - S[1][0]},
		{S[1][2] - S[2][1], S[0][0] - S[1][1] - S[2][2], S[0][1] + S[1][0], S[2][0] + S[0][2]},
		{S[2][0] - S[0][2], S[0][1] + S[1][0], -S[0][0] + S[1][1] - S[2][2], S[1][2] + S[2][1]},
		{S[0][1] - S[1][0], S[2][0] + S[0][2], S[1][2] + S[2][1], -S[0][0] - S[1][1] + S[2][2]},
	}
	// A small pull toward prev resolves rotations the points leave free without moving determined ones measurably.
	var scale float64
	for r := range 4 {
		for c := range 4 {
			scale = math.Max(scale, math.Abs(N[r][c]))
		}
	}
	lam := 1e-7*scale + 1e-12
	for r := range 4 {
		for c := range 4 {
			N[r][c] += lam * prev[r] * prev[c]
		}
	}
	q := sbTopEigen(N)
	if q[0]*prev[0]+q[1]*prev[1]+q[2]*prev[2]+q[3]*prev[3] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	x := sbFromQuat(q, [3]float64{})
	rc := x.Apply(cp)
	x.t = scenecore3.Sub3(cq, rc)
	return x
}

// sbTopEigen returns the unit eigenvector of the largest eigenvalue of a symmetric 4×4 matrix by cyclic Jacobi rotations.
func sbTopEigen(a [4][4]float64) [4]float64 {
	v := [4][4]float64{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	for range 64 {
		var off float64
		for p := range 4 {
			for q := p + 1; q < 4; q++ {
				off += a[p][q] * a[p][q]
			}
		}
		if off < 1e-30 {
			break
		}
		for p := range 4 {
			for q := p + 1; q < 4; q++ {
				if math.Abs(a[p][q]) < 1e-300 {
					continue
				}
				theta := (a[q][q] - a[p][p]) / (2 * a[p][q])
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range 4 {
					akp, akq := a[k][p], a[k][q]
					a[k][p], a[k][q] = c*akp-s*akq, s*akp+c*akq
				}
				for k := range 4 {
					apk, aqk := a[p][k], a[q][k]
					a[p][k], a[q][k] = c*apk-s*aqk, s*apk+c*aqk
				}
				for k := range 4 {
					vkp, vkq := v[k][p], v[k][q]
					v[k][p], v[k][q] = c*vkp-s*vkq, s*vkp+c*vkq
				}
			}
		}
	}
	best := 0
	for i := 1; i < 4; i++ {
		if a[i][i] > a[best][best] {
			best = i
		}
	}
	q := [4]float64{v[0][best], v[1][best], v[2][best], v[3][best]}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// sbFromQuat builds a transform from a unit quaternion (w, x, y, z) and a translation.
func sbFromQuat(q [4]float64, t [3]float64) sbXf {
	w, x, y, z := q[0], q[1], q[2], q[3]
	return sbXf{r: [9]float64{
		1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y),
		2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x),
		2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y),
	}, t: t}
}

// quat returns the rotation as a unit quaternion (w, x, y, z) with w ≥ 0.
func (x *sbXf) quat() [4]float64 {
	r := x.r
	var q [4]float64
	tr := r[0] + r[4] + r[8]
	switch {
	case tr > 0:
		s := math.Sqrt(tr+1) * 2
		q = [4]float64{0.25 * s, (r[7] - r[5]) / s, (r[2] - r[6]) / s, (r[3] - r[1]) / s}
	case r[0] > r[4] && r[0] > r[8]:
		s := math.Sqrt(1+r[0]-r[4]-r[8]) * 2
		q = [4]float64{(r[7] - r[5]) / s, 0.25 * s, (r[1] + r[3]) / s, (r[2] + r[6]) / s}
	case r[4] > r[8]:
		s := math.Sqrt(1+r[4]-r[0]-r[8]) * 2
		q = [4]float64{(r[2] - r[6]) / s, (r[1] + r[3]) / s, 0.25 * s, (r[5] + r[7]) / s}
	default:
		s := math.Sqrt(1+r[8]-r[0]-r[4]) * 2
		q = [4]float64{(r[3] - r[1]) / s, (r[2] + r[6]) / s, (r[5] + r[7]) / s, 0.25 * s}
	}
	if q[0] < 0 {
		q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
	}
	n := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	return [4]float64{q[0] / n, q[1] / n, q[2] / n, q[3] / n}
}

// buildSimBonesGLB writes the rest-pose mesh in world space, skinned to one joint per fitted bone under a "simbones" root, each joint at rest at the centroid of the vertices it weighs most, and one clip keying every joint at every sampled frame.
func buildSimBonesGLB(s *simBonesSamples, fit *simBonesResultFit) ([]byte, error) {
	nB, nF := len(fit.xf), len(s.times)
	layer := scene3d.NewNode("main")
	built := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": layer}, Objects: map[string]*scene3d.Node{}}

	skel := scene3d.NewNode("simbones")
	if err := layer.AddChild(skel); err != nil {
		return nil, err
	}
	centers := make([][3]float64, nB)
	counts := make([]float64, nB)
	for v, js := range fit.joints {
		j := js[0]
		for c := range 3 {
			centers[j][c] += s.rest[v][c]
		}
		counts[j]++
	}
	joints := make([]*scene3d.Node, nB)
	ibm := make([]math3d.Mat4, nB)
	for j := range nB {
		if counts[j] > 0 {
			for c := range 3 {
				centers[j][c] /= counts[j]
			}
		}
		n := scene3d.NewNode(fmt.Sprintf("bone_%03d", j))
		n.SetPosition(scenesculpt.Vec3f(centers[j]))
		if err := skel.AddChild(n); err != nil {
			return nil, err
		}
		joints[j] = n
		ibm[j] = math3d.Translate(scenesculpt.Vec3f([3]float64{-centers[j][0], -centers[j][1], -centers[j][2]}))
	}
	skin := &scenemodel.Skin{Name: "simbones", Joints: joints, InverseBind: ibm}
	built.Skins = []*scenemodel.Skin{skin}

	used := map[string]int{}
	var id uint32 = 1
	var cur, curSrc *scenemodel.Drawable
	for _, t := range s.targets {
		if t.drawable != curSrc {
			curSrc = t.drawable
			name := t.drawable.Node.Name
			if name == "" {
				name = t.drawable.Object
			}
			if name == "" {
				name = "mesh"
			}
			if c := used[name]; c > 0 {
				name = fmt.Sprintf("%s_%d", name, c)
			}
			used[name]++
			node := scene3d.NewNode(name)
			if err := layer.AddChild(node); err != nil {
				return nil, err
			}
			built.Objects[name] = node
			cur = &scenemodel.Drawable{Node: node, Object: name, Skin: skin}
			built.Drawables = append(built.Drawables, cur)
		}
		src := &t.drawable.Parts[t.partIndex]
		n := t.vertCount
		mesh := src.Mesh
		mesh.Positions = make([]math3d.Vec3, n)
		mesh.Normals = make([]math3d.Vec3, n)
		mesh.Tangents = nil
		mesh.Indices = slices.Clone(src.Mesh.Indices)
		if len(src.Mesh.UVs) == n {
			mesh.UVs = slices.Clone(src.Mesh.UVs)
		} else {
			mesh.UVs = nil
		}
		if len(src.Mesh.Colors) != n {
			mesh.Colors = nil
		}
		if len(src.Mesh.LinearColors) != n {
			mesh.LinearColors = nil
		}
		ps := &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
		for i := range n {
			v := t.baseVert + i
			mesh.Positions[i] = scenesculpt.Vec3f(s.rest[v])
			mesh.Normals[i] = scenesculpt.Vec3f(s.norms[v])
			var w [4]float32
			for k, j := range fit.joints[v] {
				ps.Joints[i][k] = uint16(j)
				w[k] = float32(fit.weights[v][k])
			}
			ps.Weights[i] = math3d.Vec4{X: w[0], Y: w[1], Z: w[2], W: w[3]}
		}
		part := scenemodel.Part{Mesh: mesh, MeshID: id, MaterialID: id, Material: src.Material, Skin: ps}
		if len(src.VertexColors) == n {
			part.VertexColors = slices.Clone(src.VertexColors)
		}
		id++
		cur.Parts = append(cur.Parts, part)
	}
	built.Meshes, built.Materials = int(id-1), int(id-1)

	times := make([]float32, nF)
	for f, t := range s.times {
		times[f] = float32(t)
	}
	anim := scenemodel.GLBAnimation{Name: s.clip, Times: times, Events: s.events}
	for j := range nB {
		tr := make([]math3d.Vec3, nF)
		rot := make([]math3d.Quat, nF)
		prev := identityQuat
		for f := range nF {
			x := fit.xf[j][f]
			q := x.quat()
			if q[0]*prev[0]+q[1]*prev[1]+q[2]*prev[2]+q[3]*prev[3] < 0 {
				q = [4]float64{-q[0], -q[1], -q[2], -q[3]}
			}
			prev = q
			// The joint's world matrix is the fitted transform times its rest translation to the centroid, so skinning by it and the inverse bind reproduces the fit.
			tr[f] = scenesculpt.Vec3f(x.Apply(centers[j]))
			rot[f] = math3d.Quat{X: float32(q[1]), Y: float32(q[2]), Z: float32(q[3]), W: float32(q[0])}
		}
		anim.Channels = append(anim.Channels,
			scenemodel.GLBChannel{Node: joints[j], NodeName: joints[j].Name, Path: scenemodel.GLBPathTranslation, Translations: tr},
			scenemodel.GLBChannel{Node: joints[j], NodeName: joints[j].Name, Path: scenemodel.GLBPathRotation, Rotations: rot})
	}
	return sceneexportglb.EncodeGLBFull(built, []scenemodel.GLBAnimation{anim})
}
