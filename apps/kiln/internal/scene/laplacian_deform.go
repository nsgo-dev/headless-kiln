package scene

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"sync"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// MaxLaplacianRepeat caps the rotation-estimation iterations of LaplacianDeform, as Blender caps the modifier's Repeat.
const MaxLaplacianRepeat = 50

// DefaultLaplacianRepeat is Blender's default Repeat for the Laplacian Deform modifier.
const DefaultLaplacianRepeat = 1

// LaplacianDeformOptions configures a Blender-style Laplacian Deform: vertices any Anchor mask touches stay where they are, vertices any Handle mask touches move rigidly by the handle transform about the handles' centroid, and the rest follow while keeping their differential coordinates.
type LaplacianDeformOptions struct {
	Anchor []MaskSpec
	Handle []MaskSpec
	// Translate moves the handles in world units after Scale and Rotate.
	Translate [3]float64
	// RotateAxis is the axis of RotateDeg; it need not be unit length, and a zero axis means no rotation.
	RotateAxis [3]float64
	RotateDeg  float64
	// Scale scales the handles about their centroid per axis; a zero component means 1.
	Scale [3]float64
	// Repeat is the number of rotation-estimation (local/global) iterations after the first solve; 0 solves once with the rest-pose differential coordinates.
	Repeat int
}

// LaplacianDeformReport summarizes a Laplacian Deform. Vertex counts are of welded positions, so a UV or hard-edge seam counts once.
type LaplacianDeformReport struct {
	Parts            int        `json:"parts"`
	Vertices         int        `json:"vertices"`
	WeldedVertices   int        `json:"weldedVertices"`
	AnchorVertices   int        `json:"anchorVertices"`
	HandleVertices   int        `json:"handleVertices"`
	FreeVertices     int        `json:"freeVertices"`
	Repeat           int        `json:"repeat"`
	Pivot            [3]float64 `json:"pivot"`
	MaxDisplacement  float64    `json:"maxDisplacement"`
	MeanDisplacement float64    `json:"meanDisplacement"`
}

// ValidateLaplacianDeformOptions checks masks, transform and repeat count.
func ValidateLaplacianDeformOptions(opts LaplacianDeformOptions) error {
	if len(opts.Anchor) == 0 {
		return errors.New("laplacian deform needs at least one anchor mask")
	}
	if len(opts.Handle) == 0 {
		return errors.New("laplacian deform needs at least one handle mask")
	}
	for i, m := range opts.Anchor {
		if err := ValidateMaskSpec(m); err != nil {
			return fmt.Errorf("anchor %d: %w", i, err)
		}
	}
	for i, m := range opts.Handle {
		if err := ValidateMaskSpec(m); err != nil {
			return fmt.Errorf("handle %d: %w", i, err)
		}
	}
	if !finiteVec3(opts.Translate) || !finiteVec3(opts.RotateAxis) || !finiteVec3(opts.Scale) || !finiteFloat(opts.RotateDeg) {
		return errors.New("laplacian deform transform must be finite")
	}
	if opts.Repeat < 0 || opts.Repeat > MaxLaplacianRepeat {
		return fmt.Errorf("repeat must be in [0, %d], got %d", MaxLaplacianRepeat, opts.Repeat)
	}
	return nil
}

// ApplyLaplacianDeform runs a Laplacian Deform over every visible part of b in world space and regenerates the glTF tangents of parts that had them.
func ApplyLaplacianDeform(ctx context.Context, b *scenemodel.Built, opts LaplacianDeformOptions) (LaplacianDeformReport, error) {
	if b == nil {
		return LaplacianDeformReport{}, errors.New("scene is not built")
	}
	if err := ValidateLaplacianDeformOptions(opts); err != nil {
		return LaplacianDeformReport{}, err
	}
	mm := &meshMutator{next: 1}
	hadTangents := map[*scenemodel.Part]uint32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if p.MeshID >= mm.next {
				mm.next = p.MeshID + 1
			}
			if len(p.Mesh.Tangents) > 0 || p.Material.NormalTexture != nil {
				hadTangents[p] = p.MeshID
			}
		}
	}
	rep, err := applyLaplacianDeform(ctx, b, opts, mm, "laplacian")
	if err != nil {
		return rep, err
	}
	for p, id := range hadTangents {
		n := len(p.Mesh.Positions)
		if id == p.MeshID || n == 0 || len(p.Mesh.UVs) != n {
			continue
		}
		m := p.Mesh
		if err := gltfTangents(&m); err != nil {
			return rep, fmt.Errorf("laplacian tangents: %w", err)
		}
		p.Mesh = m
	}
	return rep, nil
}

type laplacianPart struct {
	d       *scenemodel.Drawable
	pi      int
	weld    []int
	rest    [][3]float64
	anchor  []bool
	handle  []bool
	touched bool
}

func applyLaplacianDeform(ctx context.Context, b *scenemodel.Built, opts LaplacianDeformOptions, mm *meshMutator, label string) (LaplacianDeformReport, error) {
	rep := LaplacianDeformReport{Repeat: opts.Repeat}
	ws, err := enterWorldSpace(b, mm, label)
	if err != nil {
		return rep, err
	}
	bounds, ok := workingBounds(b)
	if !ok {
		return rep, errors.New("laplacian deform: no visible geometry")
	}

	var parts []laplacianPart
	var centroid [3]float64
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !nodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			m := d.Parts[pi].Mesh
			if len(m.Positions) == 0 {
				continue
			}
			anchorW, err := unionMaskWeights(m, bounds, opts.Anchor)
			if err != nil {
				return rep, fmt.Errorf("anchor: %w", err)
			}
			handleW, err := unionMaskWeights(m, bounds, opts.Handle)
			if err != nil {
				return rep, fmt.Errorf("handle: %w", err)
			}
			weld, rest := laplacianWeld(m)
			lp := laplacianPart{d: d, pi: pi, weld: weld, rest: rest, anchor: make([]bool, len(rest)), handle: make([]bool, len(rest))}
			for v, w := range weld {
				if anchorW[v] > 0 {
					lp.anchor[w] = true
				}
				if handleW[v] > 0 {
					lp.handle[w] = true
				}
			}
			for w := range rest {
				if lp.anchor[w] {
					lp.handle[w] = false
					rep.AnchorVertices++
					lp.touched = true
				} else if lp.handle[w] {
					rep.HandleVertices++
					lp.touched = true
					for k := range 3 {
						centroid[k] += rest[w][k]
					}
				}
			}
			rep.Vertices += len(m.Positions)
			rep.WeldedVertices += len(rest)
			parts = append(parts, lp)
		}
	}
	if rep.AnchorVertices == 0 {
		return rep, errors.New("laplacian deform: the anchor selects no vertices")
	}
	if rep.HandleVertices == 0 {
		return rep, errors.New("laplacian deform: the handle selects no vertices outside the anchor")
	}
	for k := range 3 {
		centroid[k] /= float64(rep.HandleVertices)
	}
	rep.Pivot = centroid
	xf := newHandleTransform(centroid, opts)

	totalDisp := 0.0
	for _, lp := range parts {
		if err := ctx.Err(); err != nil {
			return rep, err
		}
		if !lp.touched {
			continue
		}
		p := &lp.d.Parts[lp.pi]
		groups, nG := smoothGroups(p.Mesh)
		solved, free := laplacianSolvePart(lp, xf, opts.Repeat)
		rep.FreeVertices += free
		out := cloneMesh(p.Mesh)
		for v, orig := range p.Mesh.Positions {
			w := lp.weld[v]
			switch {
			case lp.anchor[w]:
				continue
			case lp.handle[w]:
				out.Positions[v] = vec3From64(xf.apply(vec64(orig)))
			default:
				o := vec64(orig)
				out.Positions[v] = vec3From64([3]float64{o[0] + solved[w][0] - lp.rest[w][0], o[1] + solved[w][1] - lp.rest[w][1], o[2] + solved[w][2] - lp.rest[w][2]})
			}
			disp := float64(out.Positions[v].Sub(orig).Len())
			totalDisp += disp
			rep.MaxDisplacement = max(rep.MaxDisplacement, disp)
		}
		recomputeSmoothNormals(&out, groups, nG)
		if err := mm.set(lp.d, lp.pi, out, p.VertexColors, p.Skin, label); err != nil {
			return rep, err
		}
		rep.Parts++
	}
	if rep.Vertices > 0 {
		rep.MeanDisplacement = totalDisp / float64(rep.Vertices)
	}
	return rep, ws.leave(b, mm, label)
}

func unionMaskWeights(m render3d.Mesh, bounds math3d.AABB, specs []MaskSpec) ([]float64, error) {
	out := make([]float64, len(m.Positions))
	for _, s := range specs {
		w, err := EvaluateVertexMask(m, bounds, s)
		if err != nil {
			return nil, err
		}
		for i := range out {
			out[i] = max(out[i], w[i])
		}
	}
	return out, nil
}

// laplacianWeld merges vertices that share a quantised position, ignoring normals and UVs, so the Laplacian sees one surface across seams.
func laplacianWeld(m render3d.Mesh) ([]int, [][3]float64) {
	weld := make([]int, len(m.Positions))
	index := make(map[quantVert]int, len(m.Positions))
	var rest [][3]float64
	for i, p := range m.Positions {
		k := quantizeWorld(p)
		w, ok := index[k]
		if !ok {
			w = len(rest)
			index[k] = w
			rest = append(rest, vec64(p))
		}
		weld[i] = w
	}
	return weld, rest
}

type handleTransform struct {
	pivot, translate, scale [3]float64
	rot                     [3][3]float64
}

func newHandleTransform(pivot [3]float64, opts LaplacianDeformOptions) handleTransform {
	xf := handleTransform{pivot: pivot, translate: opts.Translate, rot: identity3}
	for k := range 3 {
		xf.scale[k] = opts.Scale[k]
		if xf.scale[k] == 0 {
			xf.scale[k] = 1
		}
	}
	ax := opts.RotateAxis
	if l := math.Sqrt(ax[0]*ax[0] + ax[1]*ax[1] + ax[2]*ax[2]); l > 1e-12 && opts.RotateDeg != 0 {
		x, y, z := ax[0]/l, ax[1]/l, ax[2]/l
		s, c := math.Sincos(opts.RotateDeg * math.Pi / 180)
		t := 1 - c
		xf.rot = [3][3]float64{
			{t*x*x + c, t*x*y - s*z, t*x*z + s*y},
			{t*x*y + s*z, t*y*y + c, t*y*z - s*x},
			{t*x*z - s*y, t*y*z + s*x, t*z*z + c},
		}
	}
	return xf
}

func (xf handleTransform) apply(p [3]float64) [3]float64 {
	var q [3]float64
	for k := range 3 {
		q[k] = (p[k] - xf.pivot[k]) * xf.scale[k]
	}
	q = mul3(xf.rot, q)
	for k := range 3 {
		q[k] += xf.pivot[k] + xf.translate[k]
	}
	return q
}

type laplacianEdge struct {
	j int
	w float64
}

// laplacianSolvePart solves one part's welded surface for the free vertices with the anchors and handles as hard constraints, then refines it with repeat ARAP-style local rotation fits and global solves. It returns every welded position and the number of free vertices solved.
func laplacianSolvePart(lp laplacianPart, xf handleTransform, repeat int) ([][3]float64, int) {
	n := len(lp.rest)
	adj := laplacianCotangentAdjacency(lp.d.Parts[lp.pi].Mesh, lp.weld, lp.rest)

	cur := make([][3]float64, n)
	constrained := make([]bool, n)
	for w := range n {
		switch {
		case lp.anchor[w]:
			cur[w] = lp.rest[w]
			constrained[w] = true
		case lp.handle[w]:
			cur[w] = xf.apply(lp.rest[w])
			constrained[w] = true
		default:
			cur[w] = lp.rest[w]
		}
	}
	// A free island that no constraint reaches has no defined position; it keeps its rest pose.
	reach := make([]bool, n)
	queue := make([]int, 0, n)
	for w := range n {
		if constrained[w] {
			reach[w] = true
			queue = append(queue, w)
		}
	}
	for len(queue) > 0 {
		w := queue[0]
		queue = queue[1:]
		for _, e := range adj[w] {
			if !reach[e.j] {
				reach[e.j] = true
				queue = append(queue, e.j)
			}
		}
	}
	freeIdx := make([]int, n)
	var free []int
	for w := range n {
		freeIdx[w] = -1
		if !constrained[w] && reach[w] {
			freeIdx[w] = len(free)
			free = append(free, w)
		}
	}
	if len(free) == 0 {
		return cur, 0
	}

	rows := make([]map[int]float64, len(free))
	for fi, w := range free {
		row := map[int]float64{}
		for _, e := range adj[w] {
			row[fi] += e.w
			if fj := freeIdx[e.j]; fj >= 0 {
				row[fj] -= e.w
			}
		}
		rows[fi] = row
	}
	a := buildCSR(rows)

	rots := make([][3][3]float64, n)
	for w := range rots {
		rots[w] = identity3
	}
	for it := 0; it <= repeat; it++ {
		if it > 0 {
			for w := range n {
				rots[w] = arapRotation(lp.rest, cur, w, adj[w])
			}
		}
		var rhs [3][]float64
		for k := range 3 {
			rhs[k] = make([]float64, len(free))
		}
		for fi, w := range free {
			for _, e := range adj[w] {
				d := [3]float64{lp.rest[w][0] - lp.rest[e.j][0], lp.rest[w][1] - lp.rest[e.j][1], lp.rest[w][2] - lp.rest[e.j][2]}
				ri, rj := mul3(rots[w], d), mul3(rots[e.j], d)
				for k := range 3 {
					rhs[k][fi] += 0.5 * e.w * (ri[k] + rj[k])
					if freeIdx[e.j] < 0 {
						rhs[k][fi] += e.w * cur[e.j][k]
					}
				}
			}
		}
		var wg sync.WaitGroup
		var sol [3][]float64
		for k := range 3 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				x0 := make([]float64, len(free))
				for fi, w := range free {
					x0[fi] = cur[w][k]
				}
				// Solve for the correction from the current pose, so an unchanged pose has a zero right-hand side and comes back exactly.
				ax := make([]float64, len(free))
				a.mulVec(x0, ax)
				for fi := range ax {
					ax[fi] = rhs[k][fi] - ax[fi]
				}
				dx := solvePCG(a, ax, 1e-10, 20*len(free)+100)
				for fi := range x0 {
					x0[fi] += dx[fi]
				}
				sol[k] = x0
			}()
		}
		wg.Wait()
		for fi, w := range free {
			cur[w] = [3]float64{sol[0][fi], sol[1][fi], sol[2][fi]}
		}
	}
	return cur, len(free)
}

// laplacianCotangentAdjacency returns each welded vertex's neighbours with clamped cotangent weights (cot a + cot b) / 2, sorted by neighbour for a deterministic solve.
func laplacianCotangentAdjacency(m render3d.Mesh, weld []int, rest [][3]float64) [][]laplacianEdge {
	n := len(rest)
	weights := make([]map[int]float64, n)
	for i := range weights {
		weights[i] = map[int]float64{}
	}
	addEdge := func(i, j int, w float64) {
		weights[i][j] += w
		weights[j][i] += w
	}
	nV := len(m.Positions)
	indexed := len(m.Indices) >= 3
	triCount := nV / 3
	if indexed {
		triCount = len(m.Indices) / 3
	}
	for t := range triCount {
		var v [3]int
		if indexed {
			v = [3]int{int(m.Indices[t*3]), int(m.Indices[t*3+1]), int(m.Indices[t*3+2])}
		} else {
			v = [3]int{t * 3, t*3 + 1, t*3 + 2}
		}
		if v[0] >= nV || v[1] >= nV || v[2] >= nV {
			continue
		}
		a, b, c := weld[v[0]], weld[v[1]], weld[v[2]]
		if a == b || b == c || a == c {
			continue
		}
		pa, pb, pc := rest[a], rest[b], rest[c]
		addEdge(b, c, 0.5*laplacianCot(pa, pb, pc))
		addEdge(c, a, 0.5*laplacianCot(pb, pc, pa))
		addEdge(a, b, 0.5*laplacianCot(pc, pa, pb))
	}
	adj := make([][]laplacianEdge, n)
	for i, row := range weights {
		for j, w := range row {
			adj[i] = append(adj[i], laplacianEdge{j: j, w: min(max(w, 1e-4), 1e4)})
		}
		slices.SortFunc(adj[i], func(a, b laplacianEdge) int { return a.j - b.j })
	}
	return adj
}

// laplacianCot returns the cotangent of the angle at apex in the triangle (apex, p, q).
func laplacianCot(apex, p, q [3]float64) float64 {
	u := [3]float64{p[0] - apex[0], p[1] - apex[1], p[2] - apex[2]}
	v := [3]float64{q[0] - apex[0], q[1] - apex[1], q[2] - apex[2]}
	dot := u[0]*v[0] + u[1]*v[1] + u[2]*v[2]
	cx := u[1]*v[2] - u[2]*v[1]
	cy := u[2]*v[0] - u[0]*v[2]
	cz := u[0]*v[1] - u[1]*v[0]
	cross := math.Sqrt(cx*cx + cy*cy + cz*cz)
	if cross < 1e-20 {
		return 0
	}
	return dot / cross
}

// arapRotation fits the rotation that best maps vertex w's rest one-ring edges onto its current ones (Horn's closed-form quaternion), the local step of as-rigid-as-possible editing.
func arapRotation(rest, cur [][3]float64, w int, edges []laplacianEdge) [3][3]float64 {
	var s [3][3]float64
	for _, e := range edges {
		p := [3]float64{rest[w][0] - rest[e.j][0], rest[w][1] - rest[e.j][1], rest[w][2] - rest[e.j][2]}
		q := [3]float64{cur[w][0] - cur[e.j][0], cur[w][1] - cur[e.j][1], cur[w][2] - cur[e.j][2]}
		for a := range 3 {
			for b := range 3 {
				s[a][b] += e.w * p[a] * q[b]
			}
		}
	}
	tr := s[0][0] + s[1][1] + s[2][2]
	norm := 0.0
	for a := range 3 {
		for b := range 3 {
			norm += s[a][b] * s[a][b]
		}
	}
	if norm < 1e-30 {
		return identity3
	}
	nm := [4][4]float64{
		{tr, s[1][2] - s[2][1], s[2][0] - s[0][2], s[0][1] - s[1][0]},
		{s[1][2] - s[2][1], s[0][0] - s[1][1] - s[2][2], s[0][1] + s[1][0], s[2][0] + s[0][2]},
		{s[2][0] - s[0][2], s[0][1] + s[1][0], -s[0][0] + s[1][1] - s[2][2], s[1][2] + s[2][1]},
		{s[0][1] - s[1][0], s[2][0] + s[0][2], s[1][2] + s[2][1], -s[0][0] - s[1][1] + s[2][2]},
	}
	q := maxEigenvector4(nm)
	return quatMat3(q)
}

// maxEigenvector4 returns the unit eigenvector of the largest eigenvalue of symmetric m by cyclic Jacobi rotations.
func maxEigenvector4(m [4][4]float64) [4]float64 {
	v := [4][4]float64{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
	for range 50 {
		off := 0.0
		for p := range 4 {
			for q := p + 1; q < 4; q++ {
				off += m[p][q] * m[p][q]
			}
		}
		if off < 1e-30 {
			break
		}
		for p := range 4 {
			for q := p + 1; q < 4; q++ {
				if math.Abs(m[p][q]) < 1e-300 {
					continue
				}
				theta := (m[q][q] - m[p][p]) / (2 * m[p][q])
				t := 1 / (math.Abs(theta) + math.Sqrt(theta*theta+1))
				if theta < 0 {
					t = -t
				}
				c := 1 / math.Sqrt(t*t+1)
				s := t * c
				for k := range 4 {
					mkp, mkq := m[k][p], m[k][q]
					m[k][p] = c*mkp - s*mkq
					m[k][q] = s*mkp + c*mkq
				}
				for k := range 4 {
					mpk, mqk := m[p][k], m[q][k]
					m[p][k] = c*mpk - s*mqk
					m[q][k] = s*mpk + c*mqk
				}
				for k := range 4 {
					vkp, vkq := v[k][p], v[k][q]
					v[k][p] = c*vkp - s*vkq
					v[k][q] = s*vkp + c*vkq
				}
			}
		}
	}
	best := 0
	for k := 1; k < 4; k++ {
		if m[k][k] > m[best][best] {
			best = k
		}
	}
	return [4]float64{v[0][best], v[1][best], v[2][best], v[3][best]}
}

// quatMat3 converts quaternion (w, x, y, z) to a rotation matrix, normalising it first.
func quatMat3(q [4]float64) [3][3]float64 {
	l := math.Sqrt(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3])
	if l < 1e-30 {
		return identity3
	}
	w, x, y, z := q[0]/l, q[1]/l, q[2]/l, q[3]/l
	return [3][3]float64{
		{1 - 2*(y*y+z*z), 2 * (x*y - w*z), 2 * (x*z + w*y)},
		{2 * (x*y + w*z), 1 - 2*(x*x+z*z), 2 * (y*z - w*x)},
		{2 * (x*z - w*y), 2 * (y*z + w*x), 1 - 2*(x*x+y*y)},
	}
}

func mul3(m [3][3]float64, v [3]float64) [3]float64 {
	return [3]float64{
		m[0][0]*v[0] + m[0][1]*v[1] + m[0][2]*v[2],
		m[1][0]*v[0] + m[1][1]*v[1] + m[1][2]*v[2],
		m[2][0]*v[0] + m[2][1]*v[1] + m[2][2]*v[2],
	}
}

func vec3From64(p [3]float64) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}
