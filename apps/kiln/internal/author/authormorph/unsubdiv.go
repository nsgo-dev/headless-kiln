package authormorph

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authoruv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

const (
	// DefaultUnsubdivIterations is the default number of subdivision levels to reverse.
	DefaultUnsubdivIterations = 1
	// MaxUnsubdivIterations bounds the number of subdivision levels reversed in one call.
	MaxUnsubdivIterations = 10

	// unsubdivPairCos is the minimum normal dot product (~40 degrees, Blender's Tris to Quads default) for two triangles to be read as one quad.
	unsubdivPairCos = 0.766
)

// UnsubdivOptions configures UnsubdivMesh and UnsubdivBuilt.
type UnsubdivOptions struct {
	// Iterations is the number of subdivision levels to reverse (1..MaxUnsubdivIterations); one iteration equals two of Blender's Un-Subdivide iterations.
	Iterations int
}

// UnsubdivReport summarizes an un-subdivide pass; faces count quads read from triangle pairs plus the remaining triangles.
type UnsubdivReport struct {
	Parts             int     `json:"parts"`
	Iterations        int     `json:"iterations"`
	IterationsApplied int     `json:"iterationsApplied"`
	VerticesBefore    int     `json:"verticesBefore"`
	VerticesAfter     int     `json:"verticesAfter"`
	TrianglesBefore   int     `json:"trianglesBefore"`
	TrianglesAfter    int     `json:"trianglesAfter"`
	FacesBefore       int     `json:"facesBefore"`
	FacesAfter        int     `json:"facesAfter"`
	DissolvedVertices int     `json:"dissolvedVertices"`
	ReductionPct      float64 `json:"reductionPct"`
}

func (o *UnsubdivOptions) Normalize() error {
	if o.Iterations == 0 {
		o.Iterations = DefaultUnsubdivIterations
	}
	if o.Iterations < 1 || o.Iterations > MaxUnsubdivIterations {
		return fmt.Errorf("unsubdiv: iterations must be in [1, %d], got %d", MaxUnsubdivIterations, o.Iterations)
	}
	return nil
}

// UnsubdivMesh reverses grid-like subdivision on a single mesh.
func UnsubdivMesh(m render3d.Mesh, opts UnsubdivOptions) (render3d.Mesh, UnsubdivReport, error) {
	if err := opts.Normalize(); err != nil {
		return render3d.Mesh{}, UnsubdivReport{}, err
	}
	sm := authorseamrepair.NewSeamMesh(m, nil, nil)
	rep := unsubdivSeamMesh(&sm, opts.Iterations, nil)
	rep.Parts = 1
	out, _, _ := sm.ToMesh()
	return out, rep, nil
}

// UnsubdivBuilt reverses grid-like subdivision on every visible drawable part of b in place.
func UnsubdivBuilt(b *scenemodel.Built, opts UnsubdivOptions) (UnsubdivReport, error) {
	if b == nil {
		return UnsubdivReport{}, errors.New("unsubdiv: nil built scene")
	}
	if err := opts.Normalize(); err != nil {
		return UnsubdivReport{}, err
	}
	total := UnsubdivReport{Iterations: opts.Iterations}
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !authoruv.UvNodeChainVisible(d.Node) {
			continue
		}
		pinned := unsubdivSharedBorders(d.Parts)
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if len(p.Mesh.Positions) == 0 {
				continue
			}
			sm := authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
			rep := unsubdivSeamMesh(&sm, opts.Iterations, pinned)
			if rep.IterationsApplied > 0 {
				p.Mesh, p.VertexColors, p.Skin = sm.ToMesh()
			}
			total.Parts++
			total.IterationsApplied = max(total.IterationsApplied, rep.IterationsApplied)
			total.VerticesBefore += rep.VerticesBefore
			total.VerticesAfter += rep.VerticesAfter
			total.TrianglesBefore += rep.TrianglesBefore
			total.TrianglesAfter += rep.TrianglesAfter
			total.FacesBefore += rep.FacesBefore
			total.FacesAfter += rep.FacesAfter
			total.DissolvedVertices += rep.DissolvedVertices
		}
	}
	if total.TrianglesBefore > 0 {
		total.ReductionPct = float64(total.TrianglesBefore-total.TrianglesAfter) / float64(total.TrianglesBefore) * 100.0
	}
	return total, nil
}

// unsubdivSharedBorders returns the open-boundary positions that two or more parts of one drawable share, such as
// material borders, so each part keeps the vertices its neighbour still uses.
func unsubdivSharedBorders(parts []scenemodel.Part) map[authormeshdecimate.PdecPosKey]bool {
	if len(parts) < 2 {
		return nil
	}
	seen := map[authormeshdecimate.PdecPosKey]int{}
	for pi := range parts {
		m := parts[pi].Mesh
		// Unindexed parts (a reloaded .glb without normals is unrolled to one vertex per corner) still share borders.
		idx := ClothBakeTriIndices(&m)
		if len(idx) < 3 {
			continue
		}
		uses := map[[2]authormeshdecimate.PdecPosKey]int{}
		for i := 0; i+2 < len(idx); i += 3 {
			for k := range 3 {
				a, b := idx[i+k], idx[i+(k+1)%3]
				if int(a) >= len(m.Positions) || int(b) >= len(m.Positions) {
					continue
				}
				ka, kb := authormeshdecimate.PdecQuantizePos(m.Positions[a]), authormeshdecimate.PdecQuantizePos(m.Positions[b])
				if unsubdivKeyLess(kb, ka) {
					ka, kb = kb, ka
				}
				uses[[2]authormeshdecimate.PdecPosKey{ka, kb}]++
			}
		}
		border := map[authormeshdecimate.PdecPosKey]bool{}
		for e, n := range uses {
			if n == 1 {
				border[e[0]], border[e[1]] = true, true
			}
		}
		for k := range border {
			seen[k]++
		}
	}
	var pinned map[authormeshdecimate.PdecPosKey]bool
	for k, n := range seen {
		if n > 1 {
			if pinned == nil {
				pinned = map[authormeshdecimate.PdecPosKey]bool{}
			}
			pinned[k] = true
		}
	}
	return pinned
}

func unsubdivKeyLess(a, b authormeshdecimate.PdecPosKey) bool {
	if a.X != b.X {
		return a.X < b.X
	}
	if a.Y != b.Y {
		return a.Y < b.Y
	}
	return a.Z < b.Z
}

func unsubdivSeamMesh(sm *authormeshchair.SeamMesh, iterations int, pinned map[authormeshdecimate.PdecPosKey]bool) UnsubdivReport {
	rep := UnsubdivReport{
		Iterations:      iterations,
		VerticesBefore:  len(sm.Positions),
		TrianglesBefore: len(sm.Tris),
		FacesBefore:     unsubdivFaceCount(sm),
	}
	for range iterations {
		dissolved := unsubdivStep(sm, pinned)
		if dissolved == 0 {
			break
		}
		rep.IterationsApplied++
		rep.DissolvedVertices += dissolved
		authormeshchair.CompactLooseVertices(sm)
	}
	if rep.IterationsApplied > 0 {
		authormeshdecimate.PdecRefreshTangents(sm)
		rep.FacesAfter = unsubdivFaceCount(sm)
	} else {
		rep.FacesAfter = rep.FacesBefore
	}
	rep.VerticesAfter = len(sm.Positions)
	rep.TrianglesAfter = len(sm.Tris)
	if rep.TrianglesBefore > 0 {
		rep.ReductionPct = float64(rep.TrianglesBefore-rep.TrianglesAfter) / float64(rep.TrianglesBefore) * 100.0
	}
	return rep
}

func unsubdivFaceCount(sm *authormeshchair.SeamMesh) int {
	if len(sm.Tris) == 0 {
		return 0
	}
	quads, _ := unsubdivPairQuads(sm, unsubdivPosIDs(sm))
	return len(sm.Tris) - len(quads)
}

// usQuad is a quad read from two triangles: attribute vertices and position IDs in winding order.
type usQuad struct {
	v      [4]uint32
	p      [4]int
	t0, t1 int
}

type usCorner struct {
	face, corner int
}

// usFan is the closed ring of four quads around a vertex: face k winds (center, spokes[k], diags[k], spokes[k-1]).
type usFan struct {
	faces   [4]int
	corners [4]int
	spokes  [4]int
	diags   [4]int
}

const (
	usRoleNone int8 = iota
	usRoleCenter
	usRoleMid
	usRoleCorner
)

// unsubdivPosIDs welds attribute-split vertices by quantized position so topology crosses UV seams.
func unsubdivPosIDs(sm *authormeshchair.SeamMesh) []int {
	posID := make([]int, len(sm.Positions))
	ids := make(map[authormeshdecimate.PdecPosKey]int, len(sm.Positions))
	for i, p := range sm.Positions {
		k := authormeshdecimate.PdecQuantizePos(p)
		id, ok := ids[k]
		if !ok {
			id = len(ids)
			ids[k] = id
		}
		posID[i] = id
	}
	return posID
}

// unsubdivPairQuads returns the quads sm keeps, or where it keeps no polygons greedily pairs triangles sharing a seam-free manifold edge into convex quads, preferring
// pairs whose shared edge is the longest of both triangles (the diagonal of a split quad) and regular corners.
func unsubdivPairQuads(sm *authormeshchair.SeamMesh, posID []int) ([]usQuad, []int) {
	nt := len(sm.Tris)
	triQuad := make([]int, nt)
	for i := range triQuad {
		triQuad[i] = -1
	}
	ids := make([]uint32, len(posID))
	for i, id := range posID {
		ids[i] = uint32(id)
	}
	if kept := sm.Polygons(ids); kept != nil {
		var quads []usQuad
		for _, f := range kept {
			if len(f.Verts) != 4 || f.Tris != 2 {
				continue
			}
			triQuad[f.Tri], triQuad[f.Tri+1] = len(quads), len(quads)
			q := usQuad{v: [4]uint32(f.Verts), t0: f.Tri, t1: f.Tri + 1}
			for k, id := range f.Pids {
				q.p[k] = int(id)
			}
			quads = append(quads, q)
		}
		return quads, triQuad
	}
	normals := make([][3]float64, nt)
	valid := make([]bool, nt)
	type ref struct{ tri, k int }
	refs := make(map[authormeshdecimate.PdecUndirectedEdge][]ref, nt*2)
	order := make([]authormeshdecimate.PdecUndirectedEdge, 0, nt*2)
	for ti, t := range sm.Tris {
		p0, p1, p2 := posID[t[0]], posID[t[1]], posID[t[2]]
		if p0 == p1 || p1 == p2 || p0 == p2 {
			continue
		}
		n, area := authormeshchair.TriNormal64(sm.Positions[t[0]], sm.Positions[t[1]], sm.Positions[t[2]])
		if area <= authormeshdecimate.PdecMinArea {
			continue
		}
		normals[ti] = n
		valid[ti] = true
		for k := range 3 {
			e := authormeshdecimate.PdecMakeUndirected(posID[t[k]], posID[t[(k+1)%3]])
			if _, ok := refs[e]; !ok {
				order = append(order, e)
			}
			refs[e] = append(refs[e], ref{tri: ti, k: k})
		}
	}

	edgeLenSq := func(a, b uint32) float64 {
		d := authormeshdecimate.PdecSub3(sm.Positions[a], sm.Positions[b])
		return authormeshdecimate.PdecDot3(d, d)
	}
	isLongest := func(t [3]uint32, k int) bool {
		l := edgeLenSq(t[k], t[(k+1)%3])
		return l >= edgeLenSq(t[(k+1)%3], t[(k+2)%3])*(1-1e-6) && l >= edgeLenSq(t[(k+2)%3], t[k])*(1-1e-6)
	}

	type cand struct {
		q     usQuad
		score float64
	}
	var cands []cand
	for _, e := range order {
		rs := refs[e]
		if len(rs) != 2 || rs[0].tri == rs[1].tri {
			continue
		}
		r0, r1 := rs[0], rs[1]
		t0, t1 := sm.Tris[r0.tri], sm.Tris[r1.tri]
		a0, b0, c0 := t0[r0.k], t0[(r0.k+1)%3], t0[(r0.k+2)%3]
		a1, b1, c1 := t1[r1.k], t1[(r1.k+1)%3], t1[(r1.k+2)%3]
		// Opposite winding with identical attribute vertices keeps UV seams out of quad interiors.
		if a0 != b1 || b0 != a1 || posID[c0] == posID[c1] {
			continue
		}
		cosN := authormeshdecimate.PdecDot3(normals[r0.tri], normals[r1.tri])
		if cosN < unsubdivPairCos {
			continue
		}
		verts := [4]uint32{a0, c1, b0, c0}
		avgN := [3]float64{
			normals[r0.tri][0] + normals[r1.tri][0],
			normals[r0.tri][1] + normals[r1.tri][1],
			normals[r0.tri][2] + normals[r1.tri][2],
		}
		if !authormeshdecimate.IsConvexQuad(sm.Positions, verts, avgN) {
			continue
		}
		score := cosN + authormeshdecimate.QuadRegularityScore(sm.Positions, verts)
		if isLongest(t0, r0.k) && isLongest(t1, r1.k) {
			score += 2
		}
		lo, hi := min(r0.tri, r1.tri), max(r0.tri, r1.tri)
		cands = append(cands, cand{
			q: usQuad{
				v:  verts,
				p:  [4]int{posID[a0], posID[c1], posID[b0], posID[c0]},
				t0: lo,
				t1: hi,
			},
			score: score,
		})
	}
	slices.SortStableFunc(cands, func(a, b cand) int {
		if math.Abs(a.score-b.score) > 1e-9 {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		if a.q.t0 != b.q.t0 {
			return a.q.t0 - b.q.t0
		}
		return a.q.t1 - b.q.t1
	})

	var quads []usQuad
	for _, c := range cands {
		if triQuad[c.q.t0] >= 0 || triQuad[c.q.t1] >= 0 {
			continue
		}
		triQuad[c.q.t0] = len(quads)
		triQuad[c.q.t1] = len(quads)
		quads = append(quads, c.q)
	}
	return quads, triQuad
}

// usTopo is the position-level quad connectivity of one step.
type usTopo struct {
	quads    []usQuad
	vfaces   [][]usCorner
	bad      []bool
	dirEdge  map[[2]int]usCorner
	edgeUses map[authormeshdecimate.PdecUndirectedEdge]int

	closedFans  []usFan
	closedState []int8 // 0 unknown, 1 ok, -1 not a closed four-quad fan
	centerState []int8 // 0 unknown, 1 can be a center, -1 cannot
	midState    []int8
}

func newUsTopo(sm *authormeshchair.SeamMesh, posID []int, quads []usQuad, triQuad []int) *usTopo {
	nPos := 0
	for _, id := range posID {
		nPos = max(nPos, id+1)
	}
	t := &usTopo{
		quads:       quads,
		vfaces:      make([][]usCorner, nPos),
		bad:         make([]bool, nPos),
		dirEdge:     make(map[[2]int]usCorner, len(quads)*4),
		edgeUses:    make(map[authormeshdecimate.PdecUndirectedEdge]int, len(quads)*4),
		closedFans:  make([]usFan, nPos),
		closedState: make([]int8, nPos),
		centerState: make([]int8, nPos),
		midState:    make([]int8, nPos),
	}
	for fi, q := range quads {
		for i := range 4 {
			from, to := q.p[i], q.p[(i+1)%4]
			t.vfaces[from] = append(t.vfaces[from], usCorner{face: fi, corner: i})
			key := [2]int{from, to}
			if _, dup := t.dirEdge[key]; dup {
				t.bad[from], t.bad[to] = true, true
			}
			t.dirEdge[key] = usCorner{face: fi, corner: i}
			t.edgeUses[authormeshdecimate.PdecMakeUndirected(from, to)]++
		}
	}
	// Vertices touching a triangle that is not part of a quad, or a non-manifold edge, take no role.
	for ti, tri := range sm.Tris {
		if triQuad[ti] >= 0 {
			continue
		}
		for k := range 3 {
			a, b := posID[tri[k]], posID[tri[(k+1)%3]]
			t.bad[a] = true
			if a != b {
				t.edgeUses[authormeshdecimate.PdecMakeUndirected(a, b)]++
			}
		}
	}
	for e, n := range t.edgeUses {
		if n > 2 {
			t.bad[e.A], t.bad[e.B] = true, true
		}
	}
	return t
}

// closedFan walks the four quads around p in winding order.
func (t *usTopo) closedFan(p int) (usFan, bool) {
	switch t.closedState[p] {
	case 1:
		return t.closedFans[p], true
	case -1:
		return usFan{}, false
	}
	fan, ok := t.walkClosedFan(p)
	if ok {
		t.closedState[p] = 1
		t.closedFans[p] = fan
	} else {
		t.closedState[p] = -1
	}
	return fan, ok
}

func (t *usTopo) walkClosedFan(p int) (usFan, bool) {
	var fan usFan
	if t.bad[p] || len(t.vfaces[p]) != 4 {
		return fan, false
	}
	start := t.vfaces[p][0]
	f, i := start.face, start.corner
	for k := range 4 {
		q := t.quads[f]
		fan.faces[k] = f
		fan.corners[k] = i
		fan.spokes[k] = q.p[(i+1)%4]
		fan.diags[k] = q.p[(i+2)%4]
		if t.edgeUses[authormeshdecimate.PdecMakeUndirected(p, fan.spokes[k])] != 2 {
			return fan, false
		}
		next, ok := t.dirEdge[[2]int{fan.spokes[k], p}]
		if !ok {
			return fan, false
		}
		f, i = next.face, (next.corner+1)%4
		if k < 3 && f == start.face {
			return fan, false
		}
	}
	if f != start.face || i != start.corner {
		return fan, false
	}
	seen := map[int]bool{p: true}
	for k := range 4 {
		if fan.faces[k] == fan.faces[(k+1)%4] {
			return fan, false
		}
		for _, v := range [2]int{fan.spokes[k], fan.diags[k]} {
			if seen[v] {
				return fan, false
			}
			seen[v] = true
		}
	}
	if fan.faces[0] == fan.faces[2] || fan.faces[1] == fan.faces[3] {
		return fan, false
	}
	return fan, true
}

// canCenter reports whether p is an interior valence-4 vertex whose four quads share its attributes and spoke attributes (no UV seam inside the block).
func (t *usTopo) canCenter(p int) (usFan, bool) {
	fan, ok := t.closedFan(p)
	if !ok {
		return fan, false
	}
	switch t.centerState[p] {
	case 1:
		return fan, true
	case -1:
		return fan, false
	}
	ok = true
	v0 := t.quads[fan.faces[0]].v[fan.corners[0]]
	for k := range 4 {
		q := t.quads[fan.faces[k]]
		qn := t.quads[fan.faces[(k+1)%4]]
		ci, cn := fan.corners[k], fan.corners[(k+1)%4]
		if q.v[ci] != v0 || q.v[(ci+1)%4] != qn.v[(cn+3)%4] {
			ok = false
			break
		}
	}
	if ok {
		t.centerState[p] = 1
	} else {
		t.centerState[p] = -1
	}
	return fan, ok
}

// canMid reports whether p is an edge midpoint: an interior valence-4 quad vertex or a boundary vertex between two quads.
func (t *usTopo) canMid(p int) bool {
	switch t.midState[p] {
	case 1:
		return true
	case -1:
		return false
	}
	ok := false
	if _, closed := t.closedFan(p); closed {
		ok = true
	} else if !t.bad[p] && len(t.vfaces[p]) == 2 {
		for _, pair := range [2][2]usCorner{{t.vfaces[p][0], t.vfaces[p][1]}, {t.vfaces[p][1], t.vfaces[p][0]}} {
			qa, qb := t.quads[pair[0].face], t.quads[pair[1].face]
			ia, ib := pair[0].corner, pair[1].corner
			shared := qa.p[(ia+1)%4]
			if qb.p[(ib+3)%4] != shared || t.edgeUses[authormeshdecimate.PdecMakeUndirected(p, shared)] != 2 {
				continue
			}
			if t.edgeUses[authormeshdecimate.PdecMakeUndirected(p, qa.p[(ia+3)%4])] == 1 && t.edgeUses[authormeshdecimate.PdecMakeUndirected(p, qb.p[(ib+1)%4])] == 1 {
				ok = true
				break
			}
		}
	}
	if ok {
		t.midState[p] = 1
	} else {
		t.midState[p] = -1
	}
	return ok
}

// flood tags a checkerboard of centers reachable from seed straight across midpoints, as Blender's
// bmo_unsubdivide seeks across edge pairs, and returns the accepted centers and their role assignments.
func (t *usTopo) flood(seed int, base []int8) ([]int, map[int]int8) {
	over := map[int]int8{}
	role := func(p int) int8 {
		if r, ok := over[p]; ok {
			return r
		}
		return base[p]
	}
	accept := func(c int) bool {
		if role(c) != usRoleNone {
			return false
		}
		fan, ok := t.canCenter(c)
		if !ok {
			return false
		}
		for k := range 4 {
			if r := role(fan.spokes[k]); (r != usRoleNone && r != usRoleMid) || !t.canMid(fan.spokes[k]) {
				return false
			}
			if r := role(fan.diags[k]); r != usRoleNone && r != usRoleCorner {
				return false
			}
		}
		over[c] = usRoleCenter
		for k := range 4 {
			over[fan.spokes[k]] = usRoleMid
			over[fan.diags[k]] = usRoleCorner
		}
		return true
	}
	if !accept(seed) {
		return nil, nil
	}
	centers := []int{seed}
	for head := 0; head < len(centers); head++ {
		c := centers[head]
		fan, _ := t.closedFan(c)
		for _, n := range fan.spokes {
			nf, ok := t.closedFan(n)
			if !ok {
				continue
			}
			k := slices.Index(nf.spokes[:], c)
			if k < 0 {
				continue
			}
			if next := nf.spokes[(k+2)%4]; accept(next) {
				centers = append(centers, next)
			}
		}
	}
	return centers, over
}

// label assigns center, midpoint and corner roles, trying the four lattice parities around each new seed
// and keeping the one that merges the most blocks, so a subdivided grid is cut on its original lines.
func (t *usTopo) label() []int {
	nPos := len(t.vfaces)
	roles := make([]int8, nPos)
	var centers []int
	for p := range nPos {
		if roles[p] != usRoleNone {
			continue
		}
		fan, ok := t.canCenter(p)
		if !ok {
			continue
		}
		var best []int
		var bestOver map[int]int8
		for _, s := range [4]int{p, fan.spokes[0], fan.spokes[1], fan.diags[0]} {
			if roles[s] != usRoleNone {
				continue
			}
			cs, over := t.flood(s, roles)
			if len(cs) > len(best) {
				best, bestOver = cs, over
			}
		}
		for v, r := range bestOver {
			roles[v] = r
		}
		centers = append(centers, best...)
	}
	slices.Sort(centers)
	return centers
}

// unsubdivStep reverses one subdivision level on sm, never dropping a pinned position, and returns the number of dissolved position vertices.
func unsubdivStep(sm *authormeshchair.SeamMesh, pinned map[authormeshdecimate.PdecPosKey]bool) int {
	if len(sm.Tris) < 8 {
		return 0
	}
	posID := unsubdivPosIDs(sm)
	quads, triQuad := unsubdivPairQuads(sm, posID)
	if len(quads) < 4 {
		return 0
	}
	topo := newUsTopo(sm, posID, quads, triQuad)
	centers := topo.label()
	if len(centers) == 0 {
		return 0
	}

	faceBlock := make([]int, len(quads))
	for i := range faceBlock {
		faceBlock[i] = -1
	}
	fans := make([]usFan, len(centers))
	for b, c := range centers {
		fans[b], _ = topo.closedFan(c)
		for _, f := range fans[b].faces {
			faceBlock[f] = b
		}
	}
	rejected := make([]bool, len(centers))
	blockTris := make([][][3]uint32, len(centers))
	pinnedPos := make([]bool, len(topo.vfaces))
	if len(pinned) > 0 {
		for v, p := range posID {
			if pinned[authormeshdecimate.PdecQuantizePos(sm.Positions[v])] {
				pinnedPos[p] = true
			}
		}
	}

	// A midpoint is dropped only when every face around it merges, so neighbours never see a T-junction.
	dropped := func(p int) bool {
		if pinnedPos[p] {
			return false
		}
		for _, c := range topo.vfaces[p] {
			if b := faceBlock[c.face]; b < 0 || rejected[b] {
				return false
			}
		}
		return true
	}
	for {
		changed := false
		for b := range centers {
			if rejected[b] {
				continue
			}
			fan := fans[b]
			var outline []uint32
			for _, k := range [4]int{0, 3, 2, 1} {
				q := topo.quads[fan.faces[k]]
				ci := fan.corners[k]
				if !dropped(fan.spokes[k]) {
					outline = append(outline, q.v[(ci+1)%4])
				}
				outline = append(outline, q.v[(ci+2)%4])
			}
			tris, ok := unsubdivTriangulate(sm, outline)
			if !ok {
				rejected[b] = true
				changed = true
				continue
			}
			blockTris[b] = tris
		}
		if !changed {
			break
		}
	}

	dissolved := 0
	seenMid := map[int]bool{}
	for b := range centers {
		if rejected[b] {
			continue
		}
		dissolved++
		for _, n := range fans[b].spokes {
			if seenMid[n] {
				continue
			}
			seenMid[n] = true
			if dropped(n) {
				dissolved++
			}
		}
	}
	if dissolved == 0 {
		return 0
	}

	out := make([][3]uint32, 0, len(sm.Tris))
	of := meshfaces.Of(sm.Faces, len(sm.Tris))
	last := int32(-1)
	var faces []uint32
	emitted := make([]bool, len(centers))
	for ti, tri := range sm.Tris {
		if q := triQuad[ti]; q >= 0 {
			if b := faceBlock[q]; b >= 0 && !rejected[b] {
				if !emitted[b] {
					emitted[b] = true
					out = append(out, blockTris[b]...)
					faces, last = append(faces, uint32(len(blockTris[b])+2)), -1
				}
				continue
			}
		}
		out = append(out, tri)
		if of != nil && of[ti] == last {
			faces[len(faces)-1]++
			continue
		}
		faces = append(faces, 3)
		if of != nil {
			last = of[ti]
		}
	}
	if of == nil {
		faces = nil
	}
	sm.Tris, sm.Faces = out, faces
	return dissolved
}

// unsubdivTriangulate splits a merged block outline: a quad along its shorter diagonal, a polygon that kept midpoints by ear clipping on its Newell plane.
func unsubdivTriangulate(sm *authormeshchair.SeamMesh, outline []uint32) ([][3]uint32, bool) {
	triOK := func(a, b, c uint32) bool {
		_, area := authormeshchair.TriNormal64(sm.Positions[a], sm.Positions[b], sm.Positions[c])
		return area > authormeshdecimate.PdecMinArea
	}
	if len(outline) == 4 {
		d02 := authormeshdecimate.PdecSub3(sm.Positions[outline[0]], sm.Positions[outline[2]])
		d13 := authormeshdecimate.PdecSub3(sm.Positions[outline[1]], sm.Positions[outline[3]])
		l02, l13 := authormeshdecimate.PdecDot3(d02, d02), authormeshdecimate.PdecDot3(d13, d13)
		splits := [2][2][3]int{{{0, 1, 2}, {0, 2, 3}}, {{1, 2, 3}, {1, 3, 0}}}
		if l13 < l02*(1-1e-6) {
			splits[0], splits[1] = splits[1], splits[0]
		}
		for _, s := range splits {
			t0 := [3]uint32{outline[s[0][0]], outline[s[0][1]], outline[s[0][2]]}
			t1 := [3]uint32{outline[s[1][0]], outline[s[1][1]], outline[s[1][2]]}
			if triOK(t0[0], t0[1], t0[2]) && triOK(t1[0], t1[1], t1[2]) {
				return [][3]uint32{t0, t1}, true
			}
		}
		return nil, false
	}

	var normal [3]float64
	for i, v := range outline {
		a := sm.Positions[v]
		b := sm.Positions[outline[(i+1)%len(outline)]]
		normal[0] += (float64(a.Y) - float64(b.Y)) * (float64(a.Z) + float64(b.Z))
		normal[1] += (float64(a.Z) - float64(b.Z)) * (float64(a.X) + float64(b.X))
		normal[2] += (float64(a.X) - float64(b.X)) * (float64(a.Y) + float64(b.Y))
	}
	n, ok := authormeshdecimate.PdecNormalize3(normal)
	if !ok {
		return nil, false
	}
	u, w := authormeshdecimate.PdecPlaneBasis(n)
	origin := sm.Positions[outline[0]]
	pts := make([][2]float64, len(outline))
	for i, v := range outline {
		d := authormeshdecimate.PdecSub3(sm.Positions[v], origin)
		pts[i] = [2]float64{authormeshdecimate.PdecDot3(d, u), authormeshdecimate.PdecDot3(d, w)}
	}
	area := authormeshdecimate.PdecSignedArea2D(pts)
	if area <= authormeshdecimate.PdecMinArea {
		return nil, false
	}
	local, ok := authormeshdecimate.PdecEarClip(pts, area)
	if !ok {
		return nil, false
	}
	tris := make([][3]uint32, 0, len(local))
	for _, l := range local {
		t := [3]uint32{outline[l[0]], outline[l[1]], outline[l[2]]}
		if !triOK(t[0], t[1], t[2]) {
			return nil, false
		}
		tris = append(tris, t)
	}
	return tris, true
}
