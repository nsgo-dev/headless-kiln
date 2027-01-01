package authormeshdecimate

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshselect"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvabf"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/uv/sceneuvproject"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// dissolveQuadMaxAngleDeg is the largest angle between two triangles' normals for DissolveBuilt to read them as one quad split along a diagonal, as Blender's Tris to Quads defaults to.
const dissolveQuadMaxAngleDeg = 40.0

// dissolveMaxBendDeg is the largest angle between a source or output triangle's normal and the plane normal of the face it merges into. Past it the face bends round a corner (a cube's faces lie 45 degrees from the plane of two of them merged) or wraps a curve, and has no triangulation on the surface: removing a vertex from it later would cut through the solid. So the edge or vertex is kept.
const dissolveMaxBendDeg = 40.0

// DissolveOptions picks what DissolveBuilt and DissolveMesh remove, like Blender's Dissolve Edges and Dissolve Vertices: the faces on both sides of a dissolved edge, or around a dissolved vertex, merge into one face.
type DissolveOptions struct {
	// Edges dissolves the edges each edges file names, an entry's two ends joined along the shortest chain of mesh edges.
	Edges []authormeshselect.EdgeList
	// Loops dissolves the edge loop through each edge each edges file names, running straight on through every vertex with four edges and four quads around it, as Blender's Select Edge Loop does.
	Loops []authormeshselect.EdgeList
	// VGroups dissolves the edges with both ends in a named vertex group: a joint name, joint:<name>, color:r|g|b|a or a _CUSTOM vertex attribute, a vertex belonging from weight 0.5.
	VGroups []string
	// Vertices dissolves the vertices each vertices file names.
	Vertices []authormeshselect.VertexList
	// KeepVertices keeps the vertices that dissolving edges leaves between only two edges; by default they are dissolved too, as Blender's Dissolve Vertices option does.
	KeepVertices bool
}

// DissolveReport summarizes a DissolveBuilt or DissolveMesh run.
type DissolveReport struct {
	Parts           int `json:"parts"`
	VerticesBefore  int `json:"verticesBefore"`
	VerticesAfter   int `json:"verticesAfter"`
	TrianglesBefore int `json:"trianglesBefore"`
	TrianglesAfter  int `json:"trianglesAfter"`
	// Loops counts the edge loops walked from the Loops seeds.
	Loops int `json:"loops,omitempty"`
	// DissolvedEdges counts the selected edges removed.
	DissolvedEdges int `json:"dissolvedEdges"`
	// DissolvedVertices counts the vertices removed, listed ones and those dissolved edges left between two edges.
	DissolvedVertices int `json:"dissolvedVertices"`
	// KeptEdges counts selected edges left in place because removing them would open a hole, pinch a face, fold a face back over itself or touch an open or non-manifold edge.
	KeptEdges int `json:"keptEdges,omitempty"`
	// KeptVertices counts listed vertices left in place for the same reasons.
	KeptVertices int `json:"keptVertices,omitempty"`
}

func (o DissolveOptions) empty() bool {
	return len(o.Edges) == 0 && len(o.Loops) == 0 && len(o.VGroups) == 0 && len(o.Vertices) == 0
}

// DissolveMesh dissolves the selection of opts on a single mesh; vertex groups need a scene's parts and DissolveBuilt.
func DissolveMesh(m render3d.Mesh, opts DissolveOptions) (render3d.Mesh, DissolveReport, error) {
	if opts.empty() {
		return render3d.Mesh{}, DissolveReport{}, errors.New("dissolve: nothing selected (want edges, loops, vertex groups or vertices)")
	}
	if len(opts.VGroups) > 0 {
		return render3d.Mesh{}, DissolveReport{}, errors.New("dissolve: vertex groups need a scene's parts; use DissolveBuilt")
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	tally := authormeshselect.NewTally(nil, append(slices.Clone(opts.Edges), opts.Loops...), opts.Vertices)
	rep, _ := dissolvePart(&sm, opts, nil, tally)
	if err := tally.Err(); err != nil {
		return render3d.Mesh{}, DissolveReport{}, fmt.Errorf("dissolve: %w", err)
	}
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// DissolveBuilt dissolves the selection of opts on every visible drawable part of b in place, reporting a vertex group no part has or a file entry that matches nothing.
func DissolveBuilt(b *scenemodel.Built, opts DissolveOptions) (DissolveReport, error) {
	if b == nil {
		return DissolveReport{}, errors.New("dissolve: nil built scene")
	}
	if opts.empty() {
		return DissolveReport{}, errors.New("dissolve: nothing selected (want edges, loops, vertex groups or vertices)")
	}
	tally := authormeshselect.NewTally(opts.VGroups, append(slices.Clone(opts.Edges), opts.Loops...), opts.Vertices)
	var total DissolveReport
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			groups := make([][]float64, len(opts.VGroups))
			for i, name := range opts.VGroups {
				if w := sceneuvabf.VertexGroupWeights(d, p, name); w != nil {
					groups[i] = w
					tally.Group(i)
				}
			}
			n := len(p.Mesh.Positions)
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep, keep := dissolvePart(&sm, opts, groups, tally)
			p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
			if targets := d.MorphTargets(pi); len(targets) > 0 && len(keep) != n {
				src := make([]int, len(keep))
				for i, k := range keep {
					src[i] = int(k)
				}
				if err := d.SetMorphTargets(pi, sceneuvproject.ExpandMorphTargets(targets, src, n)); err != nil {
					return DissolveReport{}, fmt.Errorf("dissolve: %s part %d morph targets: %w", d.Object, pi, err)
				}
			}
			total.Parts++
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.Loops += rep.Loops
			total.DissolvedEdges += rep.DissolvedEdges
			total.DissolvedVertices += rep.DissolvedVertices
			total.KeptEdges += rep.KeptEdges
			total.KeptVertices += rep.KeptVertices
		}
	}
	if err := tally.Err(); err != nil {
		return DissolveReport{}, fmt.Errorf("dissolve: %w", err)
	}
	return total, nil
}

// dissolvePart resolves the selection of opts on sm, with groups holding each vertex group's weights (nil where sm lacks it), dissolves it and returns the report with the source vertex each output vertex keeps.
func dissolvePart(sm *authormeshchair.SeamMesh, opts DissolveOptions, groups [][]float64, tally *authormeshselect.Tally) (DissolveReport, []uint32) {
	rep := DissolveReport{VerticesBefore: len(sm.Positions), TrianglesBefore: len(sm.Tris)}
	posID := authormeshchair.BuildPositionIDs(sm.Positions)
	g := authormeshselect.NewGraph(sm.Positions, sm.Tris, posID)

	edges := make(map[[2]uint32]bool)
	for i, l := range opts.Edges {
		found, ok := g.MatchEdges(l.Edges, nil)
		tally.Edges(i, ok)
		for e := range found {
			edges[e] = true
		}
	}
	for _, w := range groups {
		if w != nil {
			for e := range g.GroupEdges(g.GroupNodes(w)) {
				edges[e] = true
			}
		}
	}
	seeds := make(map[[2]uint32]bool)
	for i, l := range opts.Loops {
		found, ok := g.MatchEdges(l.Edges, nil)
		tally.Edges(len(opts.Edges)+i, ok)
		for e := range found {
			seeds[e] = true
		}
	}
	verts := make(map[uint32]bool)
	for i, l := range opts.Vertices {
		found, ok := g.MatchVertices(l.Vertices, nil)
		tally.Vertices(i, ok)
		for v := range found {
			verts[v] = true
		}
	}

	keep := make([]uint32, len(sm.Positions))
	for i := range keep {
		keep[i] = uint32(i)
	}
	if len(edges) == 0 && len(seeds) == 0 && len(verts) == 0 {
		rep.VerticesAfter, rep.TrianglesAfter = rep.VerticesBefore, rep.TrianglesBefore
		return rep, keep
	}

	creases := make(map[[2]uint32]bool, len(edges)+len(seeds))
	for e := range edges {
		creases[e] = true
	}
	for e := range seeds {
		creases[e] = true
	}
	pm := newPolyMesh(sm, posID, creases)
	before := len(pm.vfaces)

	// walked holds the edges of loops already walked, so a seed on one of them adds no second loop; seeds also listed in Edges or inside a vertex group still walk their loop.
	walked := make(map[[2]uint32]bool)
	for _, s := range sortedEdgeKeys(seeds) {
		if walked[s] {
			continue
		}
		loop := pm.edgeLoop(s)
		if len(loop) == 0 {
			edges[s] = true
			continue
		}
		rep.Loops++
		for _, e := range loop {
			walked[e] = true
			edges[e] = true
		}
	}

	// inner marks the selected edges with a face on each side before any merge; one of them later missing both half-edges went with a dead end an earlier merge stripped, so it is dissolved rather than kept.
	order := sortedEdgeKeys(edges)
	inner := make(map[[2]uint32]bool, len(order))
	for _, e := range order {
		inner[e] = pm.hasEdge(e[0], e[1])
	}
	var ends []uint32
	for _, e := range order {
		gone := inner[e] && !pm.hasHalfEdge(e[0], e[1]) && !pm.hasHalfEdge(e[1], e[0])
		if gone || pm.dissolveEdge(e[0], e[1]) {
			rep.DissolvedEdges++
			ends = append(ends, e[0], e[1])
		} else {
			rep.KeptEdges++
		}
	}
	vlist := make([]uint32, 0, len(verts))
	for v := range verts {
		vlist = append(vlist, v)
	}
	slices.Sort(vlist)
	for _, v := range vlist {
		if len(pm.vfaces[v]) == 0 {
			continue
		}
		for _, w := range pm.neighbors(v) {
			pm.dissolveEdge(v, w)
		}
		if len(pm.vfaces[v]) > 0 {
			pm.removeTwoEdgeVertex(v)
		}
		if len(pm.vfaces[v]) > 0 {
			rep.KeptVertices++
		}
	}
	if !opts.KeepVertices {
		slices.Sort(ends)
		for _, v := range slices.Compact(ends) {
			if len(pm.vfaces[v]) > 0 {
				pm.removeTwoEdgeVertex(v)
			}
		}
	}
	// Every welded position no face uses any more is dissolved: listed vertices, those left between two edges and the ends of stripped dead ends alike.
	rep.DissolvedVertices = before - len(pm.vfaces)

	sm.Tris, sm.Faces = pm.triangles()
	used := make([]bool, len(sm.Positions))
	for _, t := range sm.Tris {
		used[t[0]], used[t[1]], used[t[2]] = true, true, true
	}
	keep = keep[:0]
	remap := make([]uint32, len(sm.Positions))
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keep))
			keep = append(keep, uint32(i))
		}
	}
	if len(keep) != len(sm.Positions) {
		sm.RemapVertices(keep)
		for i, t := range sm.Tris {
			sm.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
		}
	}
	rep.VerticesAfter, rep.TrianglesAfter = len(sm.Positions), len(sm.Tris)
	return rep, keep
}

func sortedEdgeKeys(m map[[2]uint32]bool) [][2]uint32 {
	keys := make([][2]uint32, 0, len(m))
	for e := range m {
		keys = append(keys, e)
	}
	slices.SortFunc(keys, func(a, b [2]uint32) int {
		if c := cmp.Compare(a[0], b[0]); c != 0 {
			return c
		}
		return cmp.Compare(a[1], b[1])
	})
	return keys
}

// polyFace is one face of a polyMesh: its corners' welded positions and source vertices in winding order, and the source triangles it covers.
type polyFace struct {
	p    []uint32
	v    []uint32
	tris []int
	// clip is the triangulation of a changed face, worked out when its loop was accepted.
	clip  [][3]uint32
	dirty bool
	dead  bool
	// frozen marks a face with a repeated corner, left out of the topology and written back unchanged.
	frozen bool
}

// polyMesh is a triangle mesh read back into polygons (those it keeps, or quads where two triangles share a diagonal) with its half-edges indexed by welded position, the structure Blender's dissolve operators work on.
type polyMesh struct {
	sm      *authormeshchair.SeamMesh
	faces   []polyFace
	triFace []int
	dir     map[[2]uint32]int
	bad     map[[2]uint32]bool
	vfaces  map[uint32][]int
}

func newPolyMesh(sm *authormeshchair.SeamMesh, posID []uint32, creases map[[2]uint32]bool) *polyMesh {
	pm := &polyMesh{sm: sm, triFace: make([]int, len(sm.Tris)), dir: make(map[[2]uint32]int), bad: make(map[[2]uint32]bool), vfaces: make(map[uint32][]int)}
	if kept := sm.Polygons(posID); kept != nil {
		for _, f := range kept {
			tris := make([]int, f.Tris)
			for i := range tris {
				tris[i] = f.Tri + i
				pm.triFace[f.Tri+i] = len(pm.faces)
			}
			pm.faces = append(pm.faces, polyFace{p: f.Pids, v: f.Verts, tris: tris})
		}
		return pm.link()
	}
	pairs, paired := PairTrianglesIntoQuads(sm.Positions, sm.Tris, posID, creases, math.Cos(dissolveQuadMaxAngleDeg*math.Pi/180))
	slices.SortFunc(pairs, func(a, b TriQuadPair) int { return cmp.Compare(a.T0, b.T0) })
	for _, q := range pairs {
		pm.triFace[q.T0], pm.triFace[q.T1] = len(pm.faces), len(pm.faces)
		pm.faces = append(pm.faces, polyFace{p: q.Pids[:], v: q.Verts[:], tris: []int{q.T0, q.T1}})
	}
	for ti, t := range sm.Tris {
		if paired[ti] {
			continue
		}
		pm.triFace[ti] = len(pm.faces)
		pm.faces = append(pm.faces, polyFace{p: []uint32{posID[t[0]], posID[t[1]], posID[t[2]]}, v: []uint32{t[0], t[1], t[2]}, tris: []int{ti}})
	}
	return pm.link()
}

// link indexes the half-edges and corners of the faces.
func (pm *polyMesh) link() *polyMesh {
	for fi := range pm.faces {
		f := &pm.faces[fi]
		f.p, f.v = slices.Clone(f.p), slices.Clone(f.v)
		if hasRepeat(f.p) {
			f.frozen = true
			continue
		}
		for k := range f.p {
			e := [2]uint32{f.p[k], f.p[(k+1)%len(f.p)]}
			if _, dup := pm.dir[e]; dup {
				pm.bad[[2]uint32{min(e[0], e[1]), max(e[0], e[1])}] = true
				continue
			}
			pm.dir[e] = fi
		}
		for _, p := range f.p {
			pm.vfaces[p] = append(pm.vfaces[p], fi)
		}
	}
	return pm
}

func hasRepeat(p []uint32) bool {
	s := slices.Clone(p)
	slices.Sort(s)
	for i := 1; i < len(s); i++ {
		if s[i] == s[i-1] {
			return true
		}
	}
	return false
}

// neighbors is the positions sharing a face edge with a, in ascending order.
func (pm *polyMesh) neighbors(a uint32) []uint32 {
	var out []uint32
	for _, fi := range pm.vfaces[a] {
		f := &pm.faces[fi]
		n := len(f.p)
		for k, p := range f.p {
			if p == a {
				out = append(out, f.p[(k+n-1)%n], f.p[(k+1)%n])
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// edgeLoop is the edge loop through seed, walking both ways through vertices where four quads meet along four edges until it closes or reaches another vertex; nil when seed is not an edge between two faces.
func (pm *polyMesh) edgeLoop(seed [2]uint32) [][2]uint32 {
	if _, ok := pm.dir[seed]; !ok {
		return nil
	}
	if _, ok := pm.dir[[2]uint32{seed[1], seed[0]}]; !ok {
		return nil
	}
	in := map[[2]uint32]bool{seed: true}
	out := [][2]uint32{seed}
	for _, start := range [][2]uint32{{seed[0], seed[1]}, {seed[1], seed[0]}} {
		a, b := start[0], start[1]
		for range len(pm.dir) {
			c, ok := pm.loopNext(a, b)
			if !ok {
				break
			}
			k := [2]uint32{min(b, c), max(b, c)}
			if in[k] {
				break
			}
			in[k] = true
			out = append(out, k)
			a, b = b, c
		}
	}
	return out
}

// loopNext is the edge leaving b straight across from the edge a-b: at a vertex with four quads and four edges, the one edge sharing no face with a-b.
func (pm *polyMesh) loopNext(a, b uint32) (uint32, bool) {
	fs := pm.vfaces[b]
	if len(fs) != 4 {
		return 0, false
	}
	for _, fi := range fs {
		if len(pm.faces[fi].p) != 4 {
			return 0, false
		}
	}
	nbrs := pm.neighbors(b)
	if len(nbrs) != 4 {
		return 0, false
	}
	f1, ok1 := pm.dir[[2]uint32{a, b}]
	f2, ok2 := pm.dir[[2]uint32{b, a}]
	if !ok1 || !ok2 {
		return 0, false
	}
	side := map[uint32]bool{a: true}
	for _, fi := range []int{f1, f2} {
		f := &pm.faces[fi]
		n := len(f.p)
		for k, p := range f.p {
			if p == b {
				side[f.p[(k+n-1)%n]] = true
				side[f.p[(k+1)%n]] = true
			}
		}
	}
	var next []uint32
	for _, w := range nbrs {
		if !side[w] {
			next = append(next, w)
		}
	}
	if len(next) != 1 {
		return 0, false
	}
	return next[0], true
}

// hasHalfEdge reports whether a face runs from a to b.
func (pm *polyMesh) hasHalfEdge(a, b uint32) bool {
	_, ok := pm.dir[[2]uint32{a, b}]
	return ok
}

// hasEdge reports whether a-b is an edge between two faces.
func (pm *polyMesh) hasEdge(a, b uint32) bool {
	return pm.hasHalfEdge(a, b) && pm.hasHalfEdge(b, a)
}

// clip triangulates loop v (welded positions p), which replaces faces fa and fb and their source triangles tris, by ear clipping on its Newell plane. It reports false when the loop does not ear-clip, when any source or output triangle bends more than dissolveMaxBendDeg away from that plane, or when a diagonal joins two corners another face also has: a loop folding round a corner or a curve has no triangulation on the surface, and its ear clip would cut through the solid or reuse an edge the mesh already has.
func (pm *polyMesh) clip(p, v []uint32, tris []int, fa, fb int) ([][3]uint32, bool) {
	pos := pm.sm.Positions
	n := authormeshchair.LoopNewellNormal(pos, v)
	if n == ([3]float64{}) {
		return nil, false
	}
	for _, ti := range tris {
		if !pm.flatEnough(pm.sm.Tris[ti], n) {
			return nil, false
		}
	}
	out, ok := authormeshchair.EarClipLoop(pos, v, map[[3]uint32]struct{}{})
	if !ok {
		return nil, false
	}
	at := make(map[uint32]int, len(v))
	for k, x := range v {
		at[x] = k
	}
	for _, t := range out {
		if !pm.flatEnough(t, n) {
			return nil, false
		}
		for k := range 3 {
			i, j := at[t[k]], at[t[(k+1)%3]]
			if d := (j - i + len(p)) % len(p); d == 1 || d == len(p)-1 {
				continue
			}
			for _, fi := range pm.vfaces[p[i]] {
				if fi != fa && fi != fb && slices.Contains(pm.faces[fi].p, p[j]) {
					return nil, false
				}
			}
		}
	}
	return out, true
}

// flatEnough reports whether triangle t faces within dissolveMaxBendDeg of the unit normal n; a degenerate triangle has no direction and passes.
func (pm *polyMesh) flatEnough(t [3]uint32, n [3]float64) bool {
	pos := pm.sm.Positions
	a, b, c := pos[t[0]], pos[t[1]], pos[t[2]]
	u := [3]float64{float64(b.X - a.X), float64(b.Y - a.Y), float64(b.Z - a.Z)}
	w := [3]float64{float64(c.X - a.X), float64(c.Y - a.Y), float64(c.Z - a.Z)}
	tn := authormeshchair.Cross64(u, w)
	l := math.Sqrt(authormeshchair.Dot64(tn, tn))
	if l <= 1e-9*(authormeshchair.Dot64(u, u)+authormeshchair.Dot64(w, w)) {
		return true
	}
	return authormeshchair.Dot64(tn, n)/l >= math.Cos(dissolveMaxBendDeg*math.Pi/180)
}

// setLoop replaces face fi's loop with p, v and their triangulation clip, keeping the half-edge and vertex indexes current.
func (pm *polyMesh) setLoop(fi int, p, v []uint32, clip [][3]uint32) {
	pm.unlink(fi)
	f := &pm.faces[fi]
	f.p, f.v, f.clip, f.dirty = p, v, clip, true
	for k := range p {
		pm.dir[[2]uint32{p[k], p[(k+1)%len(p)]}] = fi
	}
	for _, q := range p {
		if !slices.Contains(pm.vfaces[q], fi) {
			pm.vfaces[q] = append(pm.vfaces[q], fi)
		}
	}
}

// unlink drops face fi from the half-edge and vertex indexes.
func (pm *polyMesh) unlink(fi int) {
	f := &pm.faces[fi]
	for k := range f.p {
		e := [2]uint32{f.p[k], f.p[(k+1)%len(f.p)]}
		if pm.dir[e] == fi {
			delete(pm.dir, e)
		}
	}
	for _, q := range f.p {
		pm.vfaces[q] = slices.DeleteFunc(pm.vfaces[q], func(x int) bool { return x == fi })
		if len(pm.vfaces[q]) == 0 {
			delete(pm.vfaces, q)
		}
	}
}

// fits reports whether loop p can replace faces fa and fb: no repeated corner and no half-edge another face already has.
func (pm *polyMesh) fits(p []uint32, fa, fb int) bool {
	if len(p) < 3 || hasRepeat(p) {
		return false
	}
	for k := range p {
		if o, ok := pm.dir[[2]uint32{p[k], p[(k+1)%len(p)]}]; ok && o != fa && o != fb {
			return false
		}
	}
	return true
}

// dissolveEdge removes the edge a-b, merging the faces on its two sides, or the spur it leaves inside one face; it reports false and changes nothing when that would break the surface.
func (pm *polyMesh) dissolveEdge(a, b uint32) bool {
	key := [2]uint32{min(a, b), max(a, b)}
	if pm.bad[key] {
		return false
	}
	f1, ok1 := pm.dir[[2]uint32{a, b}]
	f2, ok2 := pm.dir[[2]uint32{b, a}]
	if !ok1 || !ok2 {
		return false
	}
	if f1 == f2 {
		f := &pm.faces[f1]
		p, v := removeSpurs(f.p, f.v)
		if len(p) == len(f.p) || !pm.fits(p, f1, f1) {
			return false
		}
		clip, ok := pm.clip(p, v, f.tris, f1, f1)
		if !ok {
			return false
		}
		pm.setLoop(f1, p, v, clip)
		return true
	}
	A, B := &pm.faces[f1], &pm.faces[f2]
	i := loopEdgeIndex(A.p, a, b)
	j := loopEdgeIndex(B.p, b, a)
	na, nb := len(A.p), len(B.p)
	// A runs a, b, x...; B runs b, a, y...; their union runs b, x..., a, y....
	var p, v []uint32
	for s := 1; s < na; s++ {
		p = append(p, A.p[(i+s)%na])
		v = append(v, A.v[(i+s)%na])
	}
	for s := 1; s < nb; s++ {
		p = append(p, B.p[(j+s)%nb])
		v = append(v, B.v[(j+s)%nb])
	}
	p, v = removeSpurs(p, v)
	if !pm.fits(p, f1, f2) {
		return false
	}
	tris := append(slices.Clone(A.tris), B.tris...)
	clip, ok := pm.clip(p, v, tris, f1, f2)
	if !ok {
		return false
	}
	pm.unlink(f2)
	B.dead = true
	A.tris = tris
	for _, t := range B.tris {
		pm.triFace[t] = f1
	}
	B.tris = nil
	pm.setLoop(f1, p, v, clip)
	return true
}

func loopEdgeIndex(p []uint32, a, b uint32) int {
	for k := range p {
		if p[k] == a && p[(k+1)%len(p)] == b {
			return k
		}
	}
	return -1
}

// removeSpurs drops every dead end x, y, x from a loop, keeping the first x's vertex.
func removeSpurs(p, v []uint32) ([]uint32, []uint32) {
	p, v = slices.Clone(p), slices.Clone(v)
	for changed := true; changed && len(p) >= 3; {
		changed = false
		n := len(p)
		for i := range n {
			prev, next := (i+n-1)%n, (i+1)%n
			if p[prev] != p[next] {
				continue
			}
			lo, hi := min(i, next), max(i, next)
			p = slices.Delete(p, hi, hi+1)
			v = slices.Delete(v, hi, hi+1)
			p = slices.Delete(p, lo, lo+1)
			v = slices.Delete(v, lo, lo+1)
			changed = true
			break
		}
	}
	return p, v
}

// removeTwoEdgeVertex drops vertex a from its faces when only two edges remain at it and every face keeps at least three corners.
func (pm *polyMesh) removeTwoEdgeVertex(a uint32) bool {
	if len(pm.neighbors(a)) != 2 {
		return false
	}
	fs := slices.Clone(pm.vfaces[a])
	loops := make([][2][]uint32, len(fs))
	clips := make([][][3]uint32, len(fs))
	for i, fi := range fs {
		f := &pm.faces[fi]
		k := slices.Index(f.p, a)
		if len(f.p) < 4 || k < 0 || slices.Contains(f.p[k+1:], a) {
			return false
		}
		n := len(f.p)
		e := [2]uint32{f.p[(k+n-1)%n], f.p[(k+1)%n]}
		if o, ok := pm.dir[e]; ok && o != fi {
			return false
		}
		loops[i] = [2][]uint32{slices.Delete(slices.Clone(f.p), k, k+1), slices.Delete(slices.Clone(f.v), k, k+1)}
		clip, ok := pm.clip(loops[i][0], loops[i][1], f.tris, fi, fi)
		if !ok {
			return false
		}
		clips[i] = clip
	}
	for i, fi := range fs {
		pm.setLoop(fi, loops[i][0], loops[i][1], clips[i])
	}
	return true
}

// triangles writes the mesh back as triangles in source order: untouched faces keep their source triangles and each changed face writes the triangulation clip accepted for it where its first source triangle was. The corner counts of the faces are nil for a mesh that kept no polygons.
func (pm *polyMesh) triangles() ([][3]uint32, []uint32) {
	var faces []uint32
	last := -1
	out := make([][3]uint32, 0, len(pm.sm.Tris))
	done := make([]bool, len(pm.faces))
	for ti, t := range pm.sm.Tris {
		fi := pm.triFace[ti]
		f := &pm.faces[fi]
		if !f.dirty {
			out = append(out, t)
			if fi == last {
				faces[len(faces)-1]++
			} else {
				faces = append(faces, 3)
			}
			last = fi
			continue
		}
		last = -1
		if done[fi] {
			continue
		}
		done[fi] = true
		out = append(out, f.clip...)
		faces = append(faces, uint32(len(f.clip)+2))
	}
	if len(pm.sm.Faces) == 0 {
		faces = nil
	}
	return out, faces
}
