package authormeshchair

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"sort"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

const (
	// DefaultQuadRemeshFaces is Blender's QuadriFlow default target face count.
	DefaultQuadRemeshFaces = 5000
	// MinQuadRemeshFaces and MaxQuadRemeshFaces bound the target face count, and the count an edge length implies.
	MinQuadRemeshFaces = 6
	MaxQuadRemeshFaces = 1_000_000
	// DefaultQuadRemeshSmooth is the number of relaxation passes run after extraction.
	DefaultQuadRemeshSmooth = 2
	// MaxQuadRemeshSmooth bounds the relaxation passes.
	MaxQuadRemeshSmooth = 100
	// DefaultQuadRemeshSharpAngleDeg is the dihedral angle above which an edge counts as sharp.
	DefaultQuadRemeshSharpAngleDeg = 30.0

	// qrmMaxWorkTris caps the refined input the fields are solved on.
	qrmMaxWorkTris = 4_000_000
	// qrmSweeps is the number of Gauss-Seidel sweeps per hierarchy level for each field.
	qrmSweeps = 10
	// qrmMaxLevels bounds the multi-resolution hierarchy.
	qrmMaxLevels = 48
)

// QuadRemeshOptions configures QuadRemeshBuilt and QuadRemeshMesh.
type QuadRemeshOptions struct {
	// Faces is the target number of output faces over all remeshed parts, used when EdgeLength is 0.
	Faces int
	// EdgeLength, when positive, sets the target quad edge length in world units instead of Faces.
	EdgeLength float64
	// PreserveSharp aligns the fields to edges whose dihedral angle exceeds SharpAngleDeg and keeps vertices on them.
	PreserveSharp bool
	// SharpAngleDeg is the dihedral angle in degrees (0, 180) above which an edge is sharp.
	SharpAngleDeg float64
	// PreserveBoundary aligns the fields to open boundary edges and keeps vertices on them.
	PreserveBoundary bool
	// Smooth is the number of relaxation passes, each followed by reprojection onto the input surface.
	Smooth int
	// Seed seeds the random initial fields; the same seed gives the same mesh.
	Seed int64
}

// DefaultQuadRemeshOptions returns Blender's QuadriFlow defaults: 5000 faces, mesh boundary preserved, sharp edges not.
func DefaultQuadRemeshOptions() QuadRemeshOptions {
	return QuadRemeshOptions{
		Faces:            DefaultQuadRemeshFaces,
		SharpAngleDeg:    DefaultQuadRemeshSharpAngleDeg,
		PreserveBoundary: true,
		Smooth:           DefaultQuadRemeshSmooth,
	}
}

// QuadRemeshReport summarizes a quad remesh. Distances are in world units.
type QuadRemeshReport struct {
	Parts            int     `json:"parts"`
	TargetFaces      int     `json:"targetFaces,omitempty"`
	EdgeLength       float64 `json:"edgeLength"`
	Seed             int64   `json:"seed"`
	Smooth           int     `json:"smooth"`
	PreserveSharp    bool    `json:"preserveSharp"`
	PreserveBoundary bool    `json:"preserveBoundary"`
	VerticesBefore   int     `json:"verticesBefore"`
	TrianglesBefore  int     `json:"trianglesBefore"`
	// SharpEdges counts the input edges sharper than SharpAngleDeg, whether or not PreserveSharp is set.
	SharpEdges int `json:"sharpEdges"`
	Vertices   int `json:"vertices"`
	Faces      int `json:"faces"`
	Quads      int `json:"quads"`
	Triangles  int `json:"triangles"`
	// QuadRatio is Quads / Faces.
	QuadRatio float64 `json:"quadRatio"`
	// Valence maps a vertex's edge count to the number of output vertices with it.
	Valence map[int]int `json:"valence"`
	// Irregular counts interior vertices whose valence is not 4.
	Irregular int `json:"irregular"`
	// FeatureVertices counts output vertices kept on preserved sharp or boundary edges.
	FeatureVertices int `json:"featureVertices"`
	// BoundaryEdges counts output edges with one face; 0 means the output is closed.
	BoundaryEdges int `json:"boundaryEdges"`
	// MaxDistanceToInput is the largest distance from an output vertex or face centre to the input surface, MaxDistanceFromInput from an input vertex or triangle centre to the output, and MaxDistance the larger: a Hausdorff estimate.
	MaxDistanceToInput   float64 `json:"maxDistanceToInput"`
	MaxDistanceFromInput float64 `json:"maxDistanceFromInput"`
	MaxDistance          float64 `json:"maxDistance"`
	// UVsDropped is set when an input part had UVs, which a remesh cannot keep.
	UVsDropped bool `json:"uvsDropped,omitempty"`
}

func (o *QuadRemeshOptions) Normalize() error {
	if math.IsNaN(o.EdgeLength) || math.IsInf(o.EdgeLength, 0) || o.EdgeLength < 0 {
		return fmt.Errorf("quadremesh: edge length must be a positive finite number, got %v", o.EdgeLength)
	}
	if o.EdgeLength == 0 {
		if o.Faces == 0 {
			o.Faces = DefaultQuadRemeshFaces
		}
		if o.Faces < MinQuadRemeshFaces || o.Faces > MaxQuadRemeshFaces {
			return fmt.Errorf("quadremesh: faces must be in [%d, %d], got %d", MinQuadRemeshFaces, MaxQuadRemeshFaces, o.Faces)
		}
	}
	if o.SharpAngleDeg == 0 {
		o.SharpAngleDeg = DefaultQuadRemeshSharpAngleDeg
	}
	if math.IsNaN(o.SharpAngleDeg) || o.SharpAngleDeg <= 0 || o.SharpAngleDeg >= 180 {
		return fmt.Errorf("quadremesh: sharp angle must be in (0, 180) degrees, got %v", o.SharpAngleDeg)
	}
	if o.Smooth < 0 || o.Smooth > MaxQuadRemeshSmooth {
		return fmt.Errorf("quadremesh: smooth must be in [0, %d], got %d", MaxQuadRemeshSmooth, o.Smooth)
	}
	return nil
}

// QuadRemeshMesh remeshes one mesh in its own space and returns it with its quad count; its first 2*quads triangles pair into quads as QuadRemeshBuilt describes.
func QuadRemeshMesh(m render3d.Mesh, opts QuadRemeshOptions) (render3d.Mesh, int, QuadRemeshReport, error) {
	b := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{Parts: []scenemodel.Part{{Mesh: m}}}}}
	rep, quads, err := quadRemeshDrawables(b, opts, false)
	if err != nil {
		return render3d.Mesh{}, 0, rep, err
	}
	p := &b.Drawables[0].Parts[0]
	return p.Mesh, quads[p], rep, nil
}

// QuadRemeshBuilt replaces every visible part of b with a quad-dominant retopology after Instant Meshes (Jakob et al. 2015), which Blender's QuadriFlow remesh builds on: a smooth 4-RoSy orientation field and a 4-PoSy position field solved coarse to fine over a multi-resolution hierarchy of the refined input, quads extracted by collapsing the position field's lattice, and the result reprojected onto the input and relaxed.
// It returns per part how many leading triangle pairs form quads: triangle 2k starts with the quad's diagonal and triangle 2k+1 runs it backwards, so (t0[0], t1[2], t0[1], t0[2]) is the quad; the remaining triangles are triangle faces.
// UVs, tangents, LODs and lightmaps are dropped; vertex colours, morph targets and skin weights are carried over from the closest input point.
func QuadRemeshBuilt(b *scenemodel.Built, opts QuadRemeshOptions) (QuadRemeshReport, map[*scenemodel.Part]int, error) {
	if b == nil {
		return QuadRemeshReport{}, nil, errors.New("quadremesh: nil built scene")
	}
	return quadRemeshDrawables(b, opts, true)
}

type qrmPartRef struct {
	d     *scenemodel.Drawable
	pi    int
	wm    math3d.Mat4
	world [][3]float64
	tris  [][3]uint32
}

func quadRemeshDrawables(b *scenemodel.Built, opts QuadRemeshOptions, visibleOnly bool) (QuadRemeshReport, map[*scenemodel.Part]int, error) {
	if err := opts.Normalize(); err != nil {
		return QuadRemeshReport{}, nil, err
	}
	rep := QuadRemeshReport{
		Seed:             opts.Seed,
		Smooth:           opts.Smooth,
		PreserveSharp:    opts.PreserveSharp,
		PreserveBoundary: opts.PreserveBoundary,
		Valence:          map[int]int{},
	}
	var parts []qrmPartRef
	area := 0.0
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		if visibleOnly && (d.Node == nil || !authoruv.UvNodeChainVisible(d.Node)) {
			continue
		}
		wm := math3d.Mat4Identity()
		if d.Node != nil {
			wm = d.Node.WorldMatrix()
		}
		for pi := range d.Parts {
			m := &d.Parts[pi].Mesh
			tris := mrmshExtractTriangles(m)
			if len(tris) == 0 {
				continue
			}
			world := make([][3]float64, len(m.Positions))
			for i, p := range m.Positions {
				w := wm.TransformPoint(p)
				world[i] = [3]float64{float64(w.X), float64(w.Y), float64(w.Z)}
				if !mrmshIsFiniteVec3(w) {
					return rep, nil, fmt.Errorf("quadremesh: object %q part %d has a non-finite position", d.Object, pi)
				}
			}
			for _, t := range tris {
				area += qrmTriArea(world[t[0]], world[t[1]], world[t[2]])
			}
			parts = append(parts, qrmPartRef{d: d, pi: pi, wm: wm, world: world, tris: tris})
		}
	}
	if len(parts) == 0 || area <= 0 {
		return rep, nil, errors.New("quadremesh: no visible triangles to remesh")
	}
	h := opts.EdgeLength
	if h == 0 {
		rep.TargetFaces = opts.Faces
		h = math.Sqrt(area / float64(opts.Faces))
	}
	if est := area / (h * h); est > MaxQuadRemeshFaces {
		return rep, nil, fmt.Errorf("quadremesh: edge length %g would make about %.0f faces, over the %d limit", h, est, MaxQuadRemeshFaces)
	}
	rep.EdgeLength = mrmshCleanZero64(h)

	quads := make(map[*scenemodel.Part]int, len(parts))
	for idx, pr := range parts {
		part := &pr.d.Parts[pr.pi]
		inv, ok := pr.wm.Inverse()
		if !ok {
			return rep, nil, fmt.Errorf("quadremesh: object %q part %d has a singular world transform", pr.d.Object, pr.pi)
		}
		rng := rand.New(rand.NewPCG(uint64(opts.Seed), uint64(idx)*0x9e3779b97f4a7c15+1))
		res, err := qrmRemeshPart(pr.world, pr.tris, h, opts, rng)
		if err != nil {
			return rep, nil, fmt.Errorf("quadremesh: object %q part %d: %w", pr.d.Object, pr.pi, err)
		}
		rep.Parts++
		rep.VerticesBefore += len(part.Mesh.Positions)
		rep.TrianglesBefore += len(pr.tris)
		rep.SharpEdges += res.sharpEdges
		rep.Vertices += len(res.pos)
		rep.Quads += len(res.quads)
		rep.Triangles += len(res.tris)
		rep.FeatureVertices += res.featureVerts
		rep.BoundaryEdges += res.boundaryEdges
		rep.Irregular += res.irregular
		for k, v := range res.valence {
			rep.Valence[k] += v
		}
		rep.MaxDistanceToInput = max(rep.MaxDistanceToInput, res.distTo)
		rep.MaxDistanceFromInput = max(rep.MaxDistanceFromInput, res.distFrom)
		if len(part.Mesh.UVs) > 0 || len(part.Mesh.UV2s) > 0 {
			rep.UVsDropped = true
		}
		if err := qrmWriteBack(pr, part, res, inv); err != nil {
			return rep, nil, fmt.Errorf("quadremesh: object %q part %d: %w", pr.d.Object, pr.pi, err)
		}
		quads[part] = len(res.quads)
	}
	rep.Faces = rep.Quads + rep.Triangles
	if rep.Faces > 0 {
		rep.QuadRatio = float64(rep.Quads) / float64(rep.Faces)
	}
	rep.MaxDistance = max(rep.MaxDistanceToInput, rep.MaxDistanceFromInput)
	return rep, quads, nil
}

// qrmWriteBack replaces part's mesh with res in the part's own space, carrying vertex colours, skin weights and morph deltas from the closest input point.
func qrmWriteBack(pr qrmPartRef, part *scenemodel.Part, res *qrmResult, inv math3d.Mat4) error {
	old := part.Mesh
	n := len(res.pos)
	pos := make([]math3d.Vec3, n)
	for i, p := range res.pos {
		l := inv.TransformPoint(math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])})
		pos[i] = math3d.Vec3{X: mrmshCleanZero32(l.X), Y: mrmshCleanZero32(l.Y), Z: mrmshCleanZero32(l.Z)}
	}
	idx := make([]uint32, 0, 6*len(res.quads)+3*len(res.tris))
	for _, q := range res.quads {
		idx = append(idx, uint32(q[0]), uint32(q[2]), uint32(q[3]), uint32(q[2]), uint32(q[0]), uint32(q[1]))
	}
	for _, t := range res.tris {
		idx = append(idx, uint32(t[0]), uint32(t[1]), uint32(t[2]))
	}
	m := render3d.Mesh{Positions: pos, Indices: idx}
	mrmshRecalcSmoothNormals(&m)

	ov := len(old.Positions)
	lerp4 := func(src []math3d.Vec4, s qrmSample) math3d.Vec4 {
		t := pr.tris[s.tri]
		a, b, c := src[t[0]], src[t[1]], src[t[2]]
		u, v, w := float32(s.bary[0]), float32(s.bary[1]), float32(s.bary[2])
		return math3d.Vec4{X: a.X*u + b.X*v + c.X*w, Y: a.Y*u + b.Y*v + c.Y*w, Z: a.Z*u + b.Z*v + c.Z*w, W: a.W*u + b.W*v + c.W*w}
	}
	if len(old.LinearColors) == ov {
		m.LinearColors = make([]math3d.Vec4, n)
		for i, s := range res.samples {
			m.LinearColors[i] = lerp4(old.LinearColors, s)
		}
	}
	if len(old.Colors) == ov {
		m.Colors = make([]core.Color, n)
		for i, s := range res.samples {
			m.Colors[i] = old.Colors[s.Nearest(pr.tris)]
		}
	}
	var vcols []math3d.Vec4
	if len(part.VertexColors) == ov {
		vcols = make([]math3d.Vec4, n)
		for i, s := range res.samples {
			vcols[i] = lerp4(part.VertexColors, s)
		}
	}
	var skin *scenemodel.PartSkin
	if part.Skin != nil && len(part.Skin.Joints) == ov && len(part.Skin.Weights) == ov {
		skin = &scenemodel.PartSkin{Joints: make([][4]uint16, n), Weights: make([]math3d.Vec4, n)}
		for i, s := range res.samples {
			k := s.Nearest(pr.tris)
			skin.Joints[i], skin.Weights[i] = part.Skin.Joints[k], part.Skin.Weights[k]
		}
	}
	targets := pr.d.MorphTargets(pr.pi)
	for ti := range targets {
		targets[ti].Positions = qrmLerpDeltas(targets[ti].Positions, ov, pr.tris, res.samples)
		targets[ti].Normals = qrmLerpDeltas(targets[ti].Normals, ov, pr.tris, res.samples)
	}

	part.Mesh = m
	part.VertexColors = vcols
	if part.Skin != nil {
		part.Skin = skin
	}
	part.LODs = nil
	part.Lightmap = nil
	if len(targets) > 0 {
		if err := pr.d.SetMorphTargets(pr.pi, targets); err != nil {
			return fmt.Errorf("morph targets: %w", err)
		}
	}
	return nil
}

func qrmLerpDeltas(d []math3d.Vec3, n int, tris [][3]uint32, samples []qrmSample) []math3d.Vec3 {
	if len(d) != n {
		return nil
	}
	out := make([]math3d.Vec3, len(samples))
	for i, s := range samples {
		t := tris[s.tri]
		a, b, c := d[t[0]], d[t[1]], d[t[2]]
		u, v, w := float32(s.bary[0]), float32(s.bary[1]), float32(s.bary[2])
		out[i] = math3d.Vec3{X: a.X*u + b.X*v + c.X*w, Y: a.Y*u + b.Y*v + c.Y*w, Z: a.Z*u + b.Z*v + c.Z*w}
	}
	return out
}

// qrmSample is the closest input point to an output vertex: an input triangle and barycentric weights.
type qrmSample struct {
	tri  int
	bary [3]float64
}

func (s qrmSample) Nearest(tris [][3]uint32) uint32 {
	k := 0
	for j := 1; j < 3; j++ {
		if s.bary[j] > s.bary[k] {
			k = j
		}
	}
	return tris[s.tri][k]
}

// qrmResult is one remeshed part in world space.
type qrmResult struct {
	pos           [][3]float64
	quads         [][4]int
	tris          [][3]int
	samples       []qrmSample
	sharpEdges    int
	featureVerts  int
	boundaryEdges int
	irregular     int
	valence       map[int]int
	distTo        float64
	distFrom      float64
}

// Edge flags of the working mesh.
const (
	qrmEdgeSharp    = 1
	qrmEdgeBoundary = 2
)

// Constraint kinds of a hierarchy vertex.
const (
	qrmFree   = 0
	qrmOnEdge = 1
	qrmCorner = 2
)

// qrmWork is the welded, refined input the fields are solved on.
type qrmWork struct {
	v     [][3]float64
	tris  [][3]int
	flags map[[2]int]uint8
}

func qrmKey(a, b int) [2]int {
	if a < b {
		return [2]int{a, b}
	}
	return [2]int{b, a}
}

// qrmWeld merges coincident positions, drops degenerate and repeated triangles, and flags boundary and sharp edges.
func qrmWeld(world [][3]float64, tris [][3]uint32, sharpCos float64) (*qrmWork, int) {
	pv := make([]math3d.Vec3, len(world))
	for i, p := range world {
		pv[i] = math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
	}
	ids := BuildPositionIDs(pv)
	remap := map[uint32]int{}
	w := &qrmWork{flags: map[[2]int]uint8{}}
	seen := map[[3]int]bool{}
	for _, t := range tris {
		var c [3]int
		for k := range 3 {
			id := ids[t[k]]
			vi, ok := remap[id]
			if !ok {
				vi = len(w.v)
				remap[id] = vi
				w.v = append(w.v, world[t[k]])
			}
			c[k] = vi
		}
		if c[0] == c[1] || c[1] == c[2] || c[2] == c[0] {
			continue
		}
		s := c
		slices.Sort(s[:])
		if seen[s] {
			continue
		}
		seen[s] = true
		w.tris = append(w.tris, c)
	}
	edgeTris := map[[2]int][]int{}
	for ti, t := range w.tris {
		for k := range 3 {
			e := qrmKey(t[k], t[(k+1)%3])
			edgeTris[e] = append(edgeTris[e], ti)
		}
	}
	sharp := 0
	for e, ts := range edgeTris {
		switch len(ts) {
		case 1:
			w.flags[e] |= qrmEdgeBoundary
		case 2:
			a, b := w.tris[ts[0]], w.tris[ts[1]]
			na := qrmTriNormal(w.v[a[0]], w.v[a[1]], w.v[a[2]])
			nb := qrmTriNormal(w.v[b[0]], w.v[b[1]], w.v[b[2]])
			if qrmDot(na, nb) < sharpCos {
				w.flags[e] |= qrmEdgeSharp
				sharp++
			}
		}
	}
	return w, sharp
}

// refine splits edges longer than maxLen at their midpoints until none is left or the triangle budget is spent, so the fields have several samples per output edge.
func (w *qrmWork) refine(maxLen float64) {
	maxSq := maxLen * maxLen
	for range 64 {
		mids := map[[2]int]int{}
		var order [][2]int
		for _, t := range w.tris {
			for k := range 3 {
				e := qrmKey(t[k], t[(k+1)%3])
				if _, ok := mids[e]; ok {
					continue
				}
				if qrmDistSq(w.v[e[0]], w.v[e[1]]) > maxSq {
					mids[e] = -1
					order = append(order, e)
				}
			}
		}
		if len(order) == 0 || len(w.tris)+2*len(order) > qrmMaxWorkTris {
			return
		}
		for _, e := range order {
			mi := len(w.v)
			a, b := w.v[e[0]], w.v[e[1]]
			w.v = append(w.v, [3]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2, (a[2] + b[2]) / 2})
			mids[e] = mi
			if f := w.flags[e]; f != 0 {
				delete(w.flags, e)
				w.flags[qrmKey(e[0], mi)] = f
				w.flags[qrmKey(mi, e[1])] = f
			}
		}
		out := make([][3]int, 0, len(w.tris)+2*len(order))
		for _, t := range w.tris {
			var m [3]int
			n := 0
			for k := range 3 {
				m[k] = -1
				if mi, ok := mids[qrmKey(t[k], t[(k+1)%3])]; ok {
					m[k] = mi
					n++
				}
			}
			switch n {
			case 0:
				out = append(out, t)
			case 1:
				k := 0
				for m[k] < 0 {
					k++
				}
				a, b, c := t[k], t[(k+1)%3], t[(k+2)%3]
				out = append(out, [3]int{a, m[k], c}, [3]int{m[k], b, c})
			case 2:
				// Rotate so the unsplit edge runs from c to a.
				k := 0
				for m[(k+2)%3] >= 0 {
					k++
				}
				a, b, c := t[k], t[(k+1)%3], t[(k+2)%3]
				m1, m2 := m[k], m[(k+1)%3]
				out = append(out, [3]int{m1, b, m2})
				if qrmDistSq(w.v[a], w.v[m2]) <= qrmDistSq(w.v[m1], w.v[c]) {
					out = append(out, [3]int{a, m1, m2}, [3]int{a, m2, c})
				} else {
					out = append(out, [3]int{a, m1, c}, [3]int{m1, m2, c})
				}
			default:
				a, b, c := t[0], t[1], t[2]
				out = append(out, [3]int{a, m[0], m[2]}, [3]int{m[0], b, m[1]}, [3]int{m[2], m[1], c}, [3]int{m[0], m[1], m[2]})
			}
		}
		w.tris = out
	}
}

// qrmLevel is one level of the multi-resolution hierarchy with its orientation (q) and position (o) fields.
type qrmLevel struct {
	v, n     [][3]float64
	area     []float64
	adj      [][]int32
	kind     []uint8
	cdir     [][3]float64
	cpos     [][3]float64
	parent   []int32    // into the next coarser level
	children [][2]int32 // into the next finer level; -1 marks a single child
	q, o     [][3]float64
}

// qrmBaseLevel builds the finest level from the working mesh, constraining vertices on preserved feature edges.
func qrmBaseLevel(w *qrmWork, opts QuadRemeshOptions) (*qrmLevel, [][2]int) {
	nv := len(w.v)
	l := &qrmLevel{
		v:    w.v,
		n:    make([][3]float64, nv),
		area: make([]float64, nv),
		adj:  make([][]int32, nv),
		kind: make([]uint8, nv),
		cdir: make([][3]float64, nv),
		cpos: make([][3]float64, nv),
	}
	for _, t := range w.tris {
		p := [3][3]float64{w.v[t[0]], w.v[t[1]], w.v[t[2]]}
		fn := qrmTriNormal(p[0], p[1], p[2])
		a := qrmTriArea(p[0], p[1], p[2])
		for k := range 3 {
			ang := mrmshCornerAngle(p[k], p[(k+1)%3], p[(k+2)%3])
			l.n[t[k]] = qrmAdd(l.n[t[k]], qrmScale(fn, ang))
			l.area[t[k]] += a / 3
			l.adj[t[k]] = append(l.adj[t[k]], int32(t[(k+1)%3]), int32(t[(k+2)%3]))
		}
	}
	for i := range nv {
		l.n[i] = qrmNormalizeOr(l.n[i], [3]float64{0, 0, 1})
		slices.Sort(l.adj[i])
		l.adj[i] = slices.Compact(l.adj[i])
	}
	featNb := make([][]int, nv)
	var feats [][2]int
	keys := make([][2]int, 0, len(w.flags))
	for e := range w.flags {
		keys = append(keys, e)
	}
	slices.SortFunc(keys, func(a, b [2]int) int {
		if a[0] != b[0] {
			return a[0] - b[0]
		}
		return a[1] - b[1]
	})
	for _, e := range keys {
		f := w.flags[e]
		if (f&qrmEdgeSharp != 0 && opts.PreserveSharp) || (f&qrmEdgeBoundary != 0 && opts.PreserveBoundary) {
			featNb[e[0]] = append(featNb[e[0]], e[1])
			featNb[e[1]] = append(featNb[e[1]], e[0])
			feats = append(feats, e)
		}
	}
	straight := -math.Cos(30 * math.Pi / 180)
	for i, nb := range featNb {
		if len(nb) == 0 {
			continue
		}
		l.cpos[i] = l.v[i]
		d0 := qrmNormalizeOr(qrmSub(l.v[nb[0]], l.v[i]), [3]float64{})
		dir := d0
		kind := uint8(qrmOnEdge)
		switch len(nb) {
		case 1:
		case 2:
			d1 := qrmNormalizeOr(qrmSub(l.v[nb[1]], l.v[i]), [3]float64{})
			if qrmDot(d0, d1) > straight {
				kind = qrmCorner
			} else {
				dir = qrmSub(d0, d1)
			}
		default:
			kind = qrmCorner
		}
		dir = qrmNormalizeOr(qrmSub(dir, qrmScale(l.n[i], qrmDot(l.n[i], dir))), [3]float64{})
		if dir == ([3]float64{}) {
			kind, dir = qrmCorner, qrmAnyTangent(l.n[i])
		}
		l.kind[i], l.cdir[i] = kind, dir
	}
	return l, feats
}

// coarsen merges a greedy matching of neighbours with similar normals and areas into the next level, or returns nil when nothing merges.
func (f *qrmLevel) coarsen() *qrmLevel {
	type cand struct {
		i, j  int32
		score float64
	}
	var cands []cand
	for i, nb := range f.adj {
		for _, j := range nb {
			if j <= int32(i) {
				continue
			}
			ai, aj := f.area[i], f.area[j]
			ratio := 1.0
			if hi := max(ai, aj); hi > 0 {
				ratio = min(ai, aj) / hi
			}
			cands = append(cands, cand{int32(i), j, qrmDot(f.n[i], f.n[j]) * ratio})
		}
	}
	sort.Slice(cands, func(a, b int) bool {
		if cands[a].score != cands[b].score {
			return cands[a].score > cands[b].score
		}
		if cands[a].i != cands[b].i {
			return cands[a].i < cands[b].i
		}
		return cands[a].j < cands[b].j
	})
	nf := len(f.v)
	f.parent = make([]int32, nf)
	for i := range f.parent {
		f.parent[i] = -1
	}
	var children [][2]int32
	for _, c := range cands {
		if f.parent[c.i] >= 0 || f.parent[c.j] >= 0 {
			continue
		}
		f.parent[c.i], f.parent[c.j] = int32(len(children)), int32(len(children))
		children = append(children, [2]int32{c.i, c.j})
	}
	if len(children) == 0 {
		f.parent = nil
		return nil
	}
	for i := range nf {
		if f.parent[i] < 0 {
			f.parent[i] = int32(len(children))
			children = append(children, [2]int32{int32(i), -1})
		}
	}
	nc := len(children)
	c := &qrmLevel{
		v:        make([][3]float64, nc),
		n:        make([][3]float64, nc),
		area:     make([]float64, nc),
		adj:      make([][]int32, nc),
		kind:     make([]uint8, nc),
		cdir:     make([][3]float64, nc),
		cpos:     make([][3]float64, nc),
		children: children,
	}
	for ci, ch := range children {
		var p, n [3]float64
		a := 0.0
		best := int32(-1)
		for _, k := range ch {
			if k < 0 {
				continue
			}
			w := max(f.area[k], 1e-30)
			p = qrmAdd(p, qrmScale(f.v[k], w))
			n = qrmAdd(n, qrmScale(f.n[k], w))
			a += w
			if best < 0 || f.kind[k] > f.kind[best] {
				best = k
			}
		}
		c.v[ci] = qrmScale(p, 1/a)
		c.n[ci] = qrmNormalizeOr(n, f.n[ch[0]])
		c.area[ci] = a
		if f.kind[best] != qrmFree {
			dir := f.cdir[best]
			dir = qrmNormalizeOr(qrmSub(dir, qrmScale(c.n[ci], qrmDot(c.n[ci], dir))), qrmAnyTangent(c.n[ci]))
			c.kind[ci], c.cdir[ci], c.cpos[ci] = f.kind[best], dir, f.cpos[best]
		}
	}
	for i, nb := range f.adj {
		pi := f.parent[i]
		for _, j := range nb {
			if pj := f.parent[j]; pj != pi {
				c.adj[pi] = append(c.adj[pi], pj)
			}
		}
	}
	for i := range c.adj {
		slices.Sort(c.adj[i])
		c.adj[i] = slices.Compact(c.adj[i])
	}
	return c
}

// qrmRotate90 rotates q by k quarter turns about n.
func qrmRotate90(q, n [3]float64, k int) [3]float64 {
	switch k & 3 {
	case 1:
		return qrmCross(n, q)
	case 2:
		return qrmScale(q, -1)
	case 3:
		return qrmScale(qrmCross(n, q), -1)
	}
	return q
}

// qrmCompatOrientIndex returns the quarter turns of q0 and q1 that best align them (compat_orientation_extrinsic_index_4).
func qrmCompatOrientIndex(q0, n0, q1, n1 [3]float64) (int, int) {
	a := [2][3]float64{q0, qrmCross(n0, q0)}
	b := [2][3]float64{q1, qrmCross(n1, q1)}
	best, bi, bj := -1.0, 0, 0
	for i := range 2 {
		for j := range 2 {
			if s := math.Abs(qrmDot(a[i], b[j])); s > best {
				best, bi, bj = s, i, j
			}
		}
	}
	if qrmDot(a[bi], b[bj]) < 0 {
		bj += 2
	}
	return bi, bj
}

// qrmCompatOrient returns the best-aligned representatives of two 4-RoSy directions.
func qrmCompatOrient(q0, n0, q1, n1 [3]float64) ([3]float64, [3]float64) {
	i, j := qrmCompatOrientIndex(q0, n0, q1, n1)
	return qrmRotate90(q0, n0, i), qrmRotate90(q1, n1, j)
}

// qrmMiddle is the point closest to p0 and p1 on both tangent planes (middle_point).
func qrmMiddle(p0, n0, p1, n1 [3]float64) [3]float64 {
	n0p0, n0p1 := qrmDot(n0, p0), qrmDot(n0, p1)
	n1p0, n1p1 := qrmDot(n1, p0), qrmDot(n1, p1)
	n0n1 := qrmDot(n0, n1)
	denom := 1 / (1 - n0n1*n0n1 + 1e-4)
	l0 := 2 * (n0p1 - n0p0 - n0n1*(n1p0-n1p1)) * denom
	l1 := 2 * (n1p0 - n1p1 - n0n1*(n0p1-n0p0)) * denom
	mid := qrmScale(qrmAdd(p0, p1), 0.5)
	return qrmSub(mid, qrmScale(qrmAdd(qrmScale(n0, l0), qrmScale(n1, l1)), 0.25))
}

func qrmLatticePoint(o, q, n [3]float64, i, j int, s float64) [3]float64 {
	t := qrmCross(n, q)
	return qrmAdd(o, qrmAdd(qrmScale(q, float64(i)*s), qrmScale(t, float64(j)*s)))
}

// qrmCompatPosIndex finds the closest pair of lattice points of two neighbouring vertices near their middle point and returns their integer coordinates (compat_position_extrinsic_index_4).
func qrmCompatPosIndex(p0, n0, q0, o0, p1, n1, q1, o1 [3]float64, s float64) ([2]int, [2]int) {
	mid := qrmMiddle(p0, n0, p1, n1)
	t0, t1 := qrmCross(n0, q0), qrmCross(n1, q1)
	d0, d1 := qrmSub(mid, o0), qrmSub(mid, o1)
	i0, j0 := int(math.Floor(qrmDot(q0, d0)/s)), int(math.Floor(qrmDot(t0, d0)/s))
	i1, j1 := int(math.Floor(qrmDot(q1, d1)/s)), int(math.Floor(qrmDot(t1, d1)/s))
	// Corner a of each cell is base + (a&1) q s + (a>>1) t s; compare the 16 pairs through their difference.
	base := qrmSub(qrmAdd(o0, qrmAdd(qrmScale(q0, float64(i0)*s), qrmScale(t0, float64(j0)*s))),
		qrmAdd(o1, qrmAdd(qrmScale(q1, float64(i1)*s), qrmScale(t1, float64(j1)*s))))
	qs0, ts0, qs1, ts1 := qrmScale(q0, s), qrmScale(t0, s), qrmScale(q1, s), qrmScale(t1, s)
	var c0, c1 [4][3]float64
	for a := range 4 {
		c0[a] = qrmAdd(qrmScale(qs0, float64(a&1)), qrmScale(ts0, float64(a>>1)))
		c1[a] = qrmAdd(qrmScale(qs1, float64(a&1)), qrmScale(ts1, float64(a>>1)))
	}
	best, ba, bb := math.Inf(1), 0, 0
	for a := range 4 {
		da := qrmAdd(base, c0[a])
		for b := range 4 {
			if c := qrmDistSq(da, c1[b]); c < best {
				best, ba, bb = c, a, b
			}
		}
	}
	return [2]int{i0 + ba&1, j0 + ba>>1}, [2]int{i1 + bb&1, j1 + bb>>1}
}

// qrmLatticeRound moves o by whole lattice steps to the lattice point closest to p (position_round_4).
func qrmLatticeRound(o, q, n, p [3]float64, s float64) [3]float64 {
	t := qrmCross(n, q)
	d := qrmSub(p, o)
	return qrmAdd(o, qrmAdd(qrmScale(q, math.Round(qrmDot(q, d)/s)*s), qrmScale(t, math.Round(qrmDot(t, d)/s)*s)))
}

func (l *qrmLevel) constrainPos(i int) {
	switch l.kind[i] {
	case qrmOnEdge:
		d := l.cdir[i]
		l.o[i] = qrmAdd(l.cpos[i], qrmScale(d, qrmDot(qrmSub(l.o[i], l.cpos[i]), d)))
	case qrmCorner:
		l.o[i] = l.cpos[i]
	}
}

// smoothOrient runs Gauss-Seidel sweeps of the extrinsic 4-RoSy smoothing, which also aligns the field with principal curvature directions; constrained vertices keep their feature direction.
func (l *qrmLevel) smoothOrient() {
	for range qrmSweeps {
		for i := range l.v {
			if l.kind[i] != qrmFree {
				l.q[i] = l.cdir[i]
				continue
			}
			ni := l.n[i]
			sum := l.q[i]
			wsum := 0.0
			for _, j := range l.adj[i] {
				a, b := qrmCompatOrient(sum, ni, l.q[j], l.n[j])
				sum = qrmAdd(qrmScale(a, wsum), b)
				sum = qrmSub(sum, qrmScale(ni, qrmDot(ni, sum)))
				wsum++
				if nrm := qrmLen(sum); nrm > 1e-30 {
					sum = qrmScale(sum, 1/nrm)
				}
			}
			if qrmLen(sum) > 1e-30 {
				l.q[i] = qrmNormalizeOr(sum, l.q[i])
			}
		}
	}
}

// smoothPos runs Gauss-Seidel sweeps of the extrinsic 4-PoSy smoothing with lattice spacing s, keeping constrained vertices' lattices on their features.
func (l *qrmLevel) smoothPos(s float64) {
	for range qrmSweeps {
		for i := range l.v {
			vi, ni, qi := l.v[i], l.n[i], l.q[i]
			sum := l.o[i]
			wsum := 0.0
			for _, j := range l.adj[i] {
				a, b := qrmCompatPosIndex(vi, ni, qi, sum, l.v[j], l.n[j], l.q[j], l.o[j], s)
				pa := qrmLatticePoint(sum, qi, ni, a[0], a[1], s)
				pb := qrmLatticePoint(l.o[j], l.q[j], l.n[j], b[0], b[1], s)
				sum = qrmAdd(qrmScale(pa, wsum), pb)
				wsum++
				sum = qrmScale(sum, 1/wsum)
				sum = qrmSub(sum, qrmScale(ni, qrmDot(ni, qrmSub(sum, vi))))
			}
			l.o[i] = sum
			l.constrainPos(i)
			l.o[i] = qrmLatticeRound(l.o[i], qi, ni, vi, s)
			l.constrainPos(i)
		}
	}
}

// qrmSolveFields builds the hierarchy over base and solves the orientation then the position field coarse to fine.
func qrmSolveFields(base *qrmLevel, h float64, rng *rand.Rand) {
	levels := []*qrmLevel{base}
	for len(levels) < qrmMaxLevels && len(levels[len(levels)-1].v) > 1 {
		c := levels[len(levels)-1].coarsen()
		if c == nil {
			break
		}
		levels = append(levels, c)
	}
	top := levels[len(levels)-1]
	top.q = make([][3]float64, len(top.v))
	for i := range top.v {
		r := [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
		n := top.n[i]
		top.q[i] = qrmNormalizeOr(qrmSub(r, qrmScale(n, qrmDot(n, r))), qrmAnyTangent(n))
	}
	for li := len(levels) - 1; li >= 0; li-- {
		l := levels[li]
		if li < len(levels)-1 {
			c := levels[li+1]
			l.q = make([][3]float64, len(l.v))
			for i := range l.v {
				q, n := c.q[l.parent[i]], l.n[i]
				l.q[i] = qrmNormalizeOr(qrmSub(q, qrmScale(n, qrmDot(n, q))), qrmAnyTangent(n))
			}
		}
		l.smoothOrient()
	}
	// Restrict the converged fine orientations back up so the position solve sees them at every level.
	for li := 1; li < len(levels); li++ {
		f, c := levels[li-1], levels[li]
		for ci, ch := range c.children {
			n := c.n[ci]
			q := f.q[ch[0]]
			if ch[1] >= 0 {
				a, b := qrmCompatOrient(f.q[ch[0]], f.n[ch[0]], f.q[ch[1]], f.n[ch[1]])
				q = qrmAdd(qrmScale(a, f.area[ch[0]]), qrmScale(b, f.area[ch[1]]))
			}
			if c.kind[ci] != qrmFree {
				q = c.cdir[ci]
			}
			c.q[ci] = qrmNormalizeOr(qrmSub(q, qrmScale(n, qrmDot(n, q))), c.q[ci])
		}
	}
	top.o = make([][3]float64, len(top.v))
	for i := range top.v {
		t := qrmCross(top.n[i], top.q[i])
		top.o[i] = qrmAdd(top.v[i], qrmAdd(qrmScale(top.q[i], (rng.Float64()-0.5)*h), qrmScale(t, (rng.Float64()-0.5)*h)))
		top.constrainPos(i)
	}
	for li := len(levels) - 1; li >= 0; li-- {
		l := levels[li]
		if li < len(levels)-1 {
			c := levels[li+1]
			l.o = make([][3]float64, len(l.v))
			for i := range l.v {
				o, n := c.o[l.parent[i]], l.n[i]
				l.o[i] = qrmSub(o, qrmScale(n, qrmDot(n, qrmSub(o, l.v[i]))))
				l.constrainPos(i)
			}
		}
		l.smoothPos(h)
	}
}

// qrmGraph is the extracted output graph: lattice clusters and their lattice-neighbour links.
type qrmGraph struct {
	pos      [][3]float64
	n        [][3]float64
	adj      [][]int
	alive    []bool
	corner   []bool
	onEdge   []bool
	boundary []bool
}

func (g *qrmGraph) connected(a, b int) bool { return slices.Contains(g.adj[a], b) }

func (g *qrmGraph) link(a, b int) {
	if a == b || g.connected(a, b) {
		return
	}
	g.adj[a] = append(g.adj[a], b)
	g.adj[b] = append(g.adj[b], a)
}

func (g *qrmGraph) unlink(a, b int) {
	if i := slices.Index(g.adj[a], b); i >= 0 {
		g.adj[a] = slices.Delete(g.adj[a], i, i+1)
	}
	if i := slices.Index(g.adj[b], a); i >= 0 {
		g.adj[b] = slices.Delete(g.adj[b], i, i+1)
	}
}

// qrmExtract collapses level-0 vertices that round to the same lattice point into clusters and links clusters one lattice step apart.
func qrmExtract(l *qrmLevel, boundary []bool, s float64) *qrmGraph {
	nv := len(l.v)
	uf := make([]int, nv)
	for i := range uf {
		uf[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for uf[x] != x {
			uf[x] = uf[uf[x]]
			x = uf[x]
		}
		return x
	}
	var links [][2]int
	for i := range nv {
		for _, j32 := range l.adj[i] {
			j := int(j32)
			if j <= i {
				continue
			}
			ri, rj := qrmCompatOrientIndex(l.q[i], l.n[i], l.q[j], l.n[j])
			qi, qj := qrmRotate90(l.q[i], l.n[i], ri), qrmRotate90(l.q[j], l.n[j], rj)
			a, b := qrmCompatPosIndex(l.v[i], l.n[i], qi, l.o[i], l.v[j], l.n[j], qj, l.o[j], s)
			dx, dy := a[0]-b[0], a[1]-b[1]
			switch {
			case dx == 0 && dy == 0:
				x, y := find(i), find(j)
				if x != y {
					uf[max(x, y)] = min(x, y)
				}
			case mrmshAbsInt(dx)+mrmshAbsInt(dy) == 1:
				links = append(links, [2]int{i, j})
			}
		}
	}
	cid := make([]int, nv)
	for i := range cid {
		cid[i] = -1
	}
	g := &qrmGraph{}
	var wsum []float64
	for i := range nv {
		r := find(i)
		if cid[r] < 0 {
			cid[r] = len(g.pos)
			g.pos = append(g.pos, [3]float64{})
			g.n = append(g.n, [3]float64{})
			g.corner = append(g.corner, false)
			g.onEdge = append(g.onEdge, false)
			g.boundary = append(g.boundary, false)
			wsum = append(wsum, 0)
		}
		c := cid[r]
		cid[i] = c
		w := max(l.area[i], 1e-30)
		g.pos[c] = qrmAdd(g.pos[c], qrmScale(l.o[i], w))
		g.n[c] = qrmAdd(g.n[c], qrmScale(l.n[i], w))
		wsum[c] += w
		g.corner[c] = g.corner[c] || l.kind[i] == qrmCorner
		g.onEdge[c] = g.onEdge[c] || l.kind[i] != qrmFree
		g.boundary[c] = g.boundary[c] || boundary[i]
	}
	nc := len(g.pos)
	g.adj = make([][]int, nc)
	g.alive = make([]bool, nc)
	for c := range nc {
		g.pos[c] = qrmScale(g.pos[c], 1/wsum[c])
		g.n[c] = qrmNormalizeOr(g.n[c], [3]float64{0, 0, 1})
		g.alive[c] = true
	}
	for _, e := range links {
		g.link(cid[e[0]], cid[e[1]])
	}
	for c := range g.adj {
		slices.Sort(g.adj[c])
	}
	return g
}

// cleanup removes dangling vertices and dissolves interior vertices of valence two, which lattice noise leaves on what should be straight edges.
func (g *qrmGraph) cleanup() {
	for changed := true; changed; {
		changed = false
		for c := range g.adj {
			if !g.alive[c] {
				continue
			}
			switch nb := g.adj[c]; {
			case len(nb) <= 1:
				for _, o := range slices.Clone(nb) {
					g.unlink(c, o)
				}
				g.alive[c] = false
				changed = true
			case len(nb) == 2 && !g.boundary[c]:
				a, b := nb[0], nb[1]
				g.unlink(c, a)
				g.unlink(c, b)
				g.link(a, b)
				g.alive[c] = false
				changed = true
			}
		}
	}
}

// faces traces the faces of the rotation system that orders each vertex's neighbours counter-clockwise about its normal, splitting walks that revisit a vertex into simple polygons.
func (g *qrmGraph) faces() [][]int {
	for c := range g.adj {
		if !g.alive[c] || len(g.adj[c]) == 0 {
			continue
		}
		n := g.n[c]
		e1 := qrmAnyTangent(n)
		e2 := qrmCross(n, e1)
		ang := make(map[int]float64, len(g.adj[c]))
		for _, o := range g.adj[c] {
			d := qrmSub(g.pos[o], g.pos[c])
			ang[o] = math.Atan2(qrmDot(d, e2), qrmDot(d, e1))
		}
		slices.SortFunc(g.adj[c], func(a, b int) int {
			if ang[a] != ang[b] {
				if ang[a] < ang[b] {
					return -1
				}
				return 1
			}
			return a - b
		})
	}
	visited := make([][]bool, len(g.adj))
	for c := range g.adj {
		visited[c] = make([]bool, len(g.adj[c]))
	}
	var out [][]int
	for a := range g.adj {
		for k := range g.adj[a] {
			if visited[a][k] {
				continue
			}
			var walk []int
			u, ku := a, k
			for !visited[u][ku] {
				visited[u][ku] = true
				walk = append(walk, u)
				w := g.adj[u][ku]
				back := slices.Index(g.adj[w], u)
				deg := len(g.adj[w])
				u, ku = w, (back-1+deg)%deg
			}
			out = append(out, qrmSimplePolygons(walk)...)
		}
	}
	return out
}

// qrmSimplePolygons splits a closed walk at repeated vertices into simple cycles of at least three vertices.
func qrmSimplePolygons(walk []int) [][]int {
	var out [][]int
	var stack []int
	at := map[int]int{}
	for _, v := range walk {
		if p, ok := at[v]; ok {
			if cyc := stack[p:]; len(cyc) >= 3 {
				out = append(out, slices.Clone(cyc))
			}
			for _, x := range stack[p+1:] {
				delete(at, x)
			}
			stack = stack[:p+1]
			continue
		}
		at[v] = len(stack)
		stack = append(stack, v)
	}
	if len(stack) >= 3 {
		out = append(out, stack)
	}
	return out
}

// qrmPairTriangles joins neighbouring triangles, left by field singularities and odd polygons, into convex quads with the most nearly right corners first.
func qrmPairTriangles(pos [][3]float64, quads [][4]int, tris [][3]int) ([][4]int, [][3]int) {
	type cand struct {
		a, b  int
		quad  [4]int
		score float64
	}
	byEdge := make(map[[2]int]int, 3*len(tris))
	for ti, t := range tris {
		for k := range 3 {
			byEdge[[2]int{t[k], t[(k+1)%3]}] = ti
		}
	}
	// Joining drops the shared edge, so its ends need valence 4 or more to stay at least 3.
	nbs := map[[2]int]bool{}
	valence := make([]int, len(pos))
	edge := func(a, b int) {
		if k := qrmKey(a, b); !nbs[k] {
			nbs[k] = true
			valence[a]++
			valence[b]++
		}
	}
	for _, q := range quads {
		for k := range 4 {
			edge(q[k], q[(k+1)%4])
		}
	}
	for _, t := range tris {
		for k := range 3 {
			edge(t[k], t[(k+1)%3])
		}
	}
	var cands []cand
	for ti, t := range tris {
		for k := range 3 {
			a, b, c := t[k], t[(k+1)%3], t[(k+2)%3]
			oi, ok := byEdge[[2]int{b, a}]
			if !ok || oi <= ti || valence[a] < 4 || valence[b] < 4 {
				continue
			}
			o := tris[oi]
			d := o[0] + o[1] + o[2] - a - b
			if d == c {
				continue
			}
			na, nb := qrmTriNormal(pos[a], pos[b], pos[c]), qrmTriNormal(pos[b], pos[a], pos[d])
			if qrmDot(na, nb) < 0.5 {
				continue
			}
			q := [4]int{a, d, b, c}
			score, convex := 0.0, true
			nq := qrmAdd(na, nb)
			for i := range 4 {
				p0, p1, p2 := pos[q[(i+3)%4]], pos[q[i]], pos[q[(i+1)%4]]
				if qrmDot(qrmCross(qrmSub(p1, p0), qrmSub(p2, p1)), nq) <= 0 {
					convex = false
				}
				ang := mrmshCornerAngle(pos[q[i]], pos[q[(i+1)%4]], pos[q[(i+3)%4]]) * 180 / math.Pi
				if ang > 170 || ang < 10 {
					convex = false
				}
				score += math.Abs(ang - 90)
			}
			if convex {
				cands = append(cands, cand{ti, oi, q, score})
			}
		}
	}
	sort.SliceStable(cands, func(i, j int) bool { return cands[i].score < cands[j].score })
	used := make([]bool, len(tris))
	for _, c := range cands {
		e := qrmKey(c.quad[0], c.quad[2])
		if used[c.a] || used[c.b] || valence[e[0]] < 4 || valence[e[1]] < 4 {
			continue
		}
		used[c.a], used[c.b] = true, true
		valence[e[0]]--
		valence[e[1]]--
		quads = append(quads, c.quad)
	}
	kept := tris[:0]
	for ti, t := range tris {
		if !used[ti] {
			kept = append(kept, t)
		}
	}
	return quads, kept
}

// qrmSnapper finds the closest preserved feature segment or corner to a point.
type qrmSnapper struct {
	cell    float64
	segs    [][2][3]float64
	corners [][3]float64
	segGrid map[[3]int64][]int
	cGrid   map[[3]int64][]int
}

func (s *qrmSnapper) key(p [3]float64) [3]int64 {
	return [3]int64{int64(math.Floor(p[0] / s.cell)), int64(math.Floor(p[1] / s.cell)), int64(math.Floor(p[2] / s.cell))}
}

func newQRMSnapper(base *qrmLevel, feats [][2]int, cell float64) *qrmSnapper {
	s := &qrmSnapper{cell: cell, segGrid: map[[3]int64][]int{}, cGrid: map[[3]int64][]int{}}
	for _, e := range feats {
		a, b := base.v[e[0]], base.v[e[1]]
		si := len(s.segs)
		s.segs = append(s.segs, [2][3]float64{a, b})
		lo, hi := s.key([3]float64{min(a[0], b[0]), min(a[1], b[1]), min(a[2], b[2])}), s.key([3]float64{max(a[0], b[0]), max(a[1], b[1]), max(a[2], b[2])})
		for x := lo[0]; x <= hi[0]; x++ {
			for y := lo[1]; y <= hi[1]; y++ {
				for z := lo[2]; z <= hi[2]; z++ {
					k := [3]int64{x, y, z}
					s.segGrid[k] = append(s.segGrid[k], si)
				}
			}
		}
	}
	for i, k := range base.kind {
		if k == qrmCorner {
			ci := len(s.corners)
			s.corners = append(s.corners, base.v[i])
			key := s.key(base.v[i])
			s.cGrid[key] = append(s.cGrid[key], ci)
		}
	}
	return s
}

// nearest returns the closest feature point to p within radius s.cell, from corners when corner is set and from segments otherwise.
func (s *qrmSnapper) Nearest(p [3]float64, corner bool) ([3]float64, bool) {
	k := s.key(p)
	best, bestD := [3]float64{}, s.cell*s.cell
	found := false
	for dx := int64(-1); dx <= 1; dx++ {
		for dy := int64(-1); dy <= 1; dy++ {
			for dz := int64(-1); dz <= 1; dz++ {
				c := [3]int64{k[0] + dx, k[1] + dy, k[2] + dz}
				if corner {
					for _, ci := range s.cGrid[c] {
						if d := qrmDistSq(p, s.corners[ci]); d < bestD {
							best, bestD, found = s.corners[ci], d, true
						}
					}
					continue
				}
				for _, si := range s.segGrid[c] {
					q := qrmClosestOnSegment(p, s.segs[si][0], s.segs[si][1])
					if d := qrmDistSq(p, q); d < bestD {
						best, bestD, found = q, d, true
					}
				}
			}
		}
	}
	return best, found
}

func qrmClosestOnSegment(p, a, b [3]float64) [3]float64 {
	d := qrmSub(b, a)
	dd := qrmDot(d, d)
	t := 0.0
	if dd > 0 {
		t = math.Max(0, math.Min(1, qrmDot(qrmSub(p, a), d)/dd))
	}
	return qrmAdd(a, qrmScale(d, t))
}

// qrmRemeshPart remeshes one part's triangles given in world space with target edge length h.
func qrmRemeshPart(world [][3]float64, tris [][3]uint32, h float64, opts QuadRemeshOptions, rng *rand.Rand) (*qrmResult, error) {
	res := &qrmResult{valence: map[int]int{}}
	w, sharp := qrmWeld(world, tris, math.Cos(opts.SharpAngleDeg*math.Pi/180))
	res.sharpEdges = sharp
	if len(w.tris) == 0 {
		return nil, errors.New("no non-degenerate triangles")
	}
	hasBoundary := false
	for _, f := range w.flags {
		if f&qrmEdgeBoundary != 0 {
			hasBoundary = true
			break
		}
	}
	w.refine(h / 2)
	base, feats := qrmBaseLevel(w, opts)
	boundary := make([]bool, len(w.v))
	for e, f := range w.flags {
		if f&qrmEdgeBoundary != 0 {
			boundary[e[0]], boundary[e[1]] = true, true
		}
	}
	qrmSolveFields(base, h, rng)

	g := qrmExtract(base, boundary, h)
	g.cleanup()
	polys := g.faces()

	// The input surface, for reprojection and distances.
	surfTris := make([]meshDiffTri, len(tris))
	for i, t := range tris {
		surfTris[i] = qrmDiffTri(world[t[0]], world[t[1]], world[t[2]])
	}
	surf := buildMeshDiffBVH(surfTris)
	dist := func(p [3]float64) float64 { return math.Sqrt(max(0, surf.ClosestPoint(p, nil).distSq)) }

	if hasBoundary {
		// The walk closes each open boundary loop with a face; drop faces that run only through boundary clusters and are large or off the surface.
		kept := polys[:0]
		for _, f := range polys {
			all := true
			var c [3]float64
			for _, v := range f {
				all = all && g.boundary[v]
				c = qrmAdd(c, g.pos[v])
			}
			c = qrmScale(c, 1/float64(len(f)))
			if all && (len(f) >= 5 || dist(c) > 0.3*h) {
				continue
			}
			kept = append(kept, f)
		}
		polys = kept
	}
	if len(polys) == 0 {
		return nil, fmt.Errorf("extracted no faces at edge length %g; raise the face count or lower the edge length", h)
	}

	// Number the used clusters in order of first use and split polygons into quads and triangles, fanning larger ones from an added centre vertex.
	remap := make([]int, len(g.pos))
	for i := range remap {
		remap[i] = -1
	}
	var pos [][3]float64
	var kind []uint8
	vid := func(c int) int {
		if remap[c] < 0 {
			remap[c] = len(pos)
			pos = append(pos, g.pos[c])
			k := uint8(qrmFree)
			if g.onEdge[c] {
				k = qrmOnEdge
			}
			if g.corner[c] {
				k = qrmCorner
			}
			kind = append(kind, k)
		}
		return remap[c]
	}
	for _, f := range polys {
		vs := make([]int, len(f))
		for i, c := range f {
			vs[i] = vid(c)
		}
		switch len(vs) {
		case 3:
			res.tris = append(res.tris, [3]int{vs[0], vs[1], vs[2]})
		case 4:
			res.quads = append(res.quads, [4]int{vs[0], vs[1], vs[2], vs[3]})
		default:
			var c [3]float64
			for _, v := range vs {
				c = qrmAdd(c, pos[v])
			}
			ci := len(pos)
			pos = append(pos, qrmScale(c, 1/float64(len(vs))))
			kind = append(kind, qrmFree)
			n := len(vs)
			for k := 0; k+2 <= n; k += 2 {
				res.quads = append(res.quads, [4]int{ci, vs[k], vs[k+1], vs[(k+2)%n]})
			}
			if n%2 == 1 {
				res.tris = append(res.tris, [3]int{ci, vs[n-1], vs[0]})
			}
		}
	}

	res.quads, res.tris = qrmPairTriangles(pos, res.quads, res.tris)

	// Output adjacency for relaxation and valence.
	nv := len(pos)
	nbs := make([][]int, nv)
	edgeUse := map[[2]int]int{}
	addPoly := func(f []int) {
		for i := range f {
			a, b := f[i], f[(i+1)%len(f)]
			edgeUse[qrmKey(a, b)]++
			if !slices.Contains(nbs[a], b) {
				nbs[a] = append(nbs[a], b)
				nbs[b] = append(nbs[b], a)
			}
		}
	}
	for _, q := range res.quads {
		addPoly(q[:])
	}
	for _, t := range res.tris {
		addPoly(t[:])
	}
	onBoundary := make([]bool, nv)
	for e, c := range edgeUse {
		if c == 1 {
			res.boundaryEdges++
			onBoundary[e[0]], onBoundary[e[1]] = true, true
		}
	}

	// Reproject: corners and feature vertices onto the preserved features, the rest onto the surface, then relax.
	snap := newQRMSnapper(base, feats, h)
	project := func(i int, p [3]float64) [3]float64 {
		switch kind[i] {
		case qrmCorner:
			if q, ok := snap.Nearest(p, true); ok {
				return q
			}
			kind[i] = qrmOnEdge
			fallthrough
		case qrmOnEdge:
			if q, ok := snap.Nearest(p, false); ok {
				return q
			}
			kind[i] = qrmFree
		}
		hit := surf.ClosestPoint(p, nil)
		return qrmBaryPoint(&surf.tris[hit.triIdx], hit)
	}
	for i := range pos {
		pos[i] = project(i, pos[i])
	}
	for range opts.Smooth {
		next := slices.Clone(pos)
		for i := range pos {
			if kind[i] == qrmCorner || len(nbs[i]) == 0 {
				continue
			}
			var sum [3]float64
			cnt := 0
			for _, j := range nbs[i] {
				if kind[i] == qrmOnEdge && kind[j] == qrmFree {
					continue
				}
				sum = qrmAdd(sum, pos[j])
				cnt++
			}
			if cnt < 2 {
				continue
			}
			next[i] = project(i, qrmScale(sum, 1/float64(cnt)))
		}
		pos = next
	}
	res.pos = pos
	for i := range pos {
		if kind[i] != qrmFree {
			res.featureVerts++
		}
		res.valence[len(nbs[i])]++
		if !onBoundary[i] && len(nbs[i]) != 4 {
			res.irregular++
		}
	}

	// Attribute samples and distances both ways.
	res.samples = make([]qrmSample, nv)
	for i, p := range pos {
		hit := surf.ClosestPoint(p, nil)
		res.samples[i] = qrmSample{tri: hit.triIdx, bary: [3]float64{hit.u, hit.v, hit.w}}
		res.distTo = max(res.distTo, math.Sqrt(max(0, hit.distSq)))
	}
	var outTris []meshDiffTri
	centre := func(f []int) {
		var c [3]float64
		for _, v := range f {
			c = qrmAdd(c, pos[v])
		}
		res.distTo = max(res.distTo, dist(qrmScale(c, 1/float64(len(f)))))
	}
	for _, q := range res.quads {
		outTris = append(outTris, qrmDiffTri(pos[q[0]], pos[q[2]], pos[q[3]]), qrmDiffTri(pos[q[2]], pos[q[0]], pos[q[1]]))
		centre(q[:])
	}
	for _, t := range res.tris {
		outTris = append(outTris, qrmDiffTri(pos[t[0]], pos[t[1]], pos[t[2]]))
		centre(t[:])
	}
	out := buildMeshDiffBVH(outTris)
	from := func(p [3]float64) {
		res.distFrom = max(res.distFrom, math.Sqrt(max(0, out.ClosestPoint(p, nil).distSq)))
	}
	for _, t := range tris {
		a, b, c := world[t[0]], world[t[1]], world[t[2]]
		from(a)
		from(qrmScale(qrmAdd(qrmAdd(a, b), c), 1.0/3))
	}
	return res, nil
}

func qrmDiffTri(a, b, c [3]float64) meshDiffTri {
	fn := qrmTriNormal(a, b, c)
	return meshDiffTri{
		v0: a, v1: b, v2: c,
		n0: fn, n1: fn, n2: fn, fn: fn,
		bMin:     [3]float64{min(a[0], b[0], c[0]), min(a[1], b[1], c[1]), min(a[2], b[2], c[2])},
		bMax:     [3]float64{max(a[0], b[0], c[0]), max(a[1], b[1], c[1]), max(a[2], b[2], c[2])},
		centroid: qrmScale(qrmAdd(qrmAdd(a, b), c), 1.0/3),
		area:     qrmTriArea(a, b, c),
	}
}

func qrmBaryPoint(t *meshDiffTri, h meshDiffHit) [3]float64 {
	return qrmAdd(qrmAdd(qrmScale(t.v0, h.u), qrmScale(t.v1, h.v)), qrmScale(t.v2, h.w))
}

func qrmAdd(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }

func qrmSub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func qrmScale(a [3]float64, s float64) [3]float64 {
	return [3]float64{a[0] * s, a[1] * s, a[2] * s}
}

func qrmDot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func qrmCross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

func qrmLen(a [3]float64) float64 { return math.Sqrt(qrmDot(a, a)) }

func qrmDistSq(a, b [3]float64) float64 {
	d := qrmSub(a, b)
	return qrmDot(d, d)
}

func qrmNormalizeOr(a, fallback [3]float64) [3]float64 {
	l := qrmLen(a)
	if l < 1e-30 || math.IsNaN(l) || math.IsInf(l, 0) {
		return fallback
	}
	return qrmScale(a, 1/l)
}

// qrmAnyTangent returns a unit vector perpendicular to n.
func qrmAnyTangent(n [3]float64) [3]float64 {
	axis := [3]float64{1, 0, 0}
	switch {
	case math.Abs(n[1]) <= math.Abs(n[0]) && math.Abs(n[1]) <= math.Abs(n[2]):
		axis = [3]float64{0, 1, 0}
	case math.Abs(n[2]) <= math.Abs(n[0]) && math.Abs(n[2]) <= math.Abs(n[1]):
		axis = [3]float64{0, 0, 1}
	}
	return qrmNormalizeOr(qrmCross(n, axis), [3]float64{1, 0, 0})
}

func qrmTriNormal(a, b, c [3]float64) [3]float64 {
	return qrmNormalizeOr(qrmCross(qrmSub(b, a), qrmSub(c, a)), [3]float64{})
}

func qrmTriArea(a, b, c [3]float64) float64 {
	return 0.5 * qrmLen(qrmCross(qrmSub(b, a), qrmSub(c, a)))
}
