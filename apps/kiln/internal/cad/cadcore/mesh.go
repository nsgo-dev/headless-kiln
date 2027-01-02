package cadcore

import (
	"math"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// EdgeKey uniquely identifies an undirected edge by canonical vertex indices (A < B).
type EdgeKey struct {
	A, B int
}

// MakeEdgeKey returns the canonical undirected edge key for vertices a and b.
func MakeEdgeKey(a, b int) EdgeKey {
	if a < b {
		return EdgeKey{A: a, B: b}
	}
	return EdgeKey{A: b, B: a}
}

// Face is one oriented polygon of a PolyMesh with outward CCW winding.
type Face struct {
	Verts    []int
	Tag      string   // semantic tag: "top", "bottom", "sides", "rim", "cap", "inner", etc.
	Material string   // per-face material name; empty inherits the part default
	Smooth   bool     // whether smooth shading averages across non-sharp edges
	Surface  *Surface // exact analytic surface the face lies on, or nil for a plane or free-form facet
	Twisted  bool     // whether a twist made the face, flat by design and not Smooth, out of a strip of a flat one, so that Finish shades it as part of a curve
	Origin   int      // the caller's number for what the face comes from, or 0: a boolean gives it to every piece of the face and joins no faces of different origins
}

// PolyMesh is a double-precision polygonal B-Rep mesh designed for exact
// hard-surface modeling and downstream polygonal operators (bevel, inset,
// extrude, shell, Catmull-Clark subsurf, and manifold booleans).
type PolyMesh struct {
	Verts      []Vec3
	Faces      []Face
	SharpEdges map[EdgeKey]float64 // crease weight in (0, 1]; 1.0 = hard crease
	Finished   bool                // whether Triangulate shades m as Finish leaves it (finishedNormals) and not by each face's Smooth
	// Marks are points that move with m and belong to none of its faces, such as where a part turns. An operator that makes a new mesh drops them.
	Marks []Vec3
}

// NewPolyMesh creates an empty PolyMesh.
func NewPolyMesh() *PolyMesh {
	return &PolyMesh{
		SharpEdges: make(map[EdgeKey]float64),
	}
}

// AddVert appends a vertex and returns its index.
func (m *PolyMesh) AddVert(v Vec3) int {
	idx := len(m.Verts)
	m.Verts = append(m.Verts, v)
	return idx
}

// AddFace appends a polygon face with the given vertex indices, semantic tag, and smoothness.
func (m *PolyMesh) AddFace(verts []int, tag string, smooth bool) int {
	cp := make([]int, len(verts))
	copy(cp, verts)
	idx := len(m.Faces)
	m.Faces = append(m.Faces, Face{
		Verts:  cp,
		Tag:    tag,
		Smooth: smooth,
	})
	return idx
}

// SetEdgeSharp sets the crease weight (in (0, 1]) on the undirected edge (a, b).
// A weight <= 0 removes the sharp tag.
func (m *PolyMesh) SetEdgeSharp(a, b int, weight float64) {
	if a == b {
		return
	}
	k := MakeEdgeKey(a, b)
	if weight <= 0 {
		delete(m.SharpEdges, k)
		return
	}
	if weight > 1 {
		weight = 1
	}
	if m.SharpEdges == nil {
		m.SharpEdges = make(map[EdgeKey]float64)
	}
	m.SharpEdges[k] = weight
}

// EdgeCrease returns the crease weight of edge (a, b), or 0 if smooth.
func (m *PolyMesh) EdgeCrease(a, b int) float64 {
	if m.SharpEdges == nil {
		return 0
	}
	return m.SharpEdges[MakeEdgeKey(a, b)]
}

// IsEdgeSharp reports whether edge (a, b) carries a non-zero crease weight.
func (m *PolyMesh) IsEdgeSharp(a, b int) bool {
	return m.EdgeCrease(a, b) > 0
}

// MarkSharpLoop marks all edges around the closed vertex ring as sharp with weight.
func (m *PolyMesh) MarkSharpLoop(ring []int, weight float64) {
	n := len(ring)
	for i := range n {
		m.SetEdgeSharp(ring[i], ring[(i+1)%n], weight)
	}
}

// MarkAllEdgesSharp marks every edge of every face with weight.
func (m *PolyMesh) MarkAllEdgesSharp(weight float64) {
	for _, f := range m.Faces {
		n := len(f.Verts)
		for i := range n {
			m.SetEdgeSharp(f.Verts[i], f.Verts[(i+1)%n], weight)
		}
	}
}

// Clone returns a deep copy of m.
func (m *PolyMesh) Clone() *PolyMesh {
	out := &PolyMesh{
		Verts:      slices.Clone(m.Verts),
		Faces:      make([]Face, len(m.Faces)),
		SharpEdges: make(map[EdgeKey]float64, len(m.SharpEdges)),
		Finished:   m.Finished,
		Marks:      slices.Clone(m.Marks),
	}
	var corners cornerPool
	for i, f := range m.Faces {
		out.Faces[i] = Face{
			Verts:    corners.copyOf(f.Verts),
			Tag:      f.Tag,
			Material: f.Material,
			Smooth:   f.Smooth,
			Twisted:  f.Twisted,
			Surface:  f.Surface,
			Origin:   f.Origin,
		}
	}
	for k, w := range m.SharpEdges {
		out.SharpEdges[k] = w
	}
	return out
}

// Bounds returns the axis-aligned bounding box of m.
func (m *PolyMesh) Bounds() BBox {
	b := EmptyBBox()
	for _, v := range m.Verts {
		b.Expand(v)
	}
	return b
}

// Translate shifts every vertex in m by delta.
func (m *PolyMesh) Translate(delta Vec3) {
	for i := range m.Verts {
		m.Verts[i] = m.Verts[i].Add(delta)
	}
	for i := range m.Marks {
		m.Marks[i] = m.Marks[i].Add(delta)
	}
	m.transformSurfaces(Mat4Translate(delta))
}

// Transform applies affine matrix mat to every vertex in m.
// If mat has negative determinant (e.g. a mirror), face winding is reversed
// automatically to preserve outward CCW orientation.
func (m *PolyMesh) Transform(mat Mat4) {
	for i := range m.Verts {
		m.Verts[i] = mat.TransformPoint(m.Verts[i])
	}
	for i := range m.Marks {
		m.Marks[i] = mat.TransformPoint(m.Marks[i])
	}
	m.transformSurfaces(mat)
	if mat.Det3() < 0 {
		m.FlipWinding()
	}
}

// FlipWinding reverses the vertex order of every face in m.
func (m *PolyMesh) FlipWinding() {
	for i := range m.Faces {
		slices.Reverse(m.Faces[i].Verts)
	}
}

// EnsureOutwardWinding flips face winding if m is closed with negative signed volume.
func (m *PolyMesh) EnsureOutwardWinding() {
	rep := m.CheckTopology()
	if rep.Watertight && rep.Volume < 0 {
		m.FlipWinding()
	}
}

// SetDefaultMaterial assigns mat to every face whose Material is currently empty.
func (m *PolyMesh) SetDefaultMaterial(mat string) {
	if mat == "" {
		return
	}
	for i := range m.Faces {
		if m.Faces[i].Material == "" {
			m.Faces[i].Material = mat
		}
	}
}

// Merge appends all geometry and sharp edges from other into m.
func (m *PolyMesh) Merge(other *PolyMesh) {
	if other == nil {
		return
	}
	base := len(m.Verts)
	m.Verts = append(m.Verts, other.Verts...)
	for _, f := range other.Faces {
		vs := make([]int, len(f.Verts))
		for i, vi := range f.Verts {
			vs[i] = base + vi
		}
		m.Faces = append(m.Faces, Face{
			Verts:    vs,
			Tag:      f.Tag,
			Material: f.Material,
			Smooth:   f.Smooth,
			Twisted:  f.Twisted,
			Surface:  f.Surface,
			Origin:   f.Origin,
		})
	}
	for k, w := range other.SharpEdges {
		m.SetEdgeSharp(base+k.A, base+k.B, w)
	}
}

// TopologyReport holds strict watertight/manifold and geometric checks for a PolyMesh.
type TopologyReport struct {
	Vertices          int     `json:"vertices"`
	Faces             int     `json:"faces"`
	Triangles         int     `json:"triangles"`
	Edges             int     `json:"edges"`
	BoundaryEdges     int     `json:"boundaryEdges"`
	NonManifoldEdges  int     `json:"nonManifoldEdges"`
	OrientationErrors int     `json:"orientationErrors,omitempty"`
	Watertight        bool    `json:"watertight"`
	InvertedWinding   bool    `json:"invertedWinding,omitempty"`
	Volume            float64 `json:"volume"`
	SurfaceArea       float64 `json:"surfaceArea"`
	EulerChar         int     `json:"eulerChar"`
	Genus             int     `json:"genus"`
	Shells            int     `json:"shells"`
}

// topoWeldEps is the distance within which CheckTopology treats two vertices as one point, for a mesh at the normalized size of normScale; it scales with the mesh, as the boolean engine's tolerances do.
const topoWeldEps = 1e-7

// weldedVerts maps every vertex of m to the lowest-indexed vertex within topoWeldEps of it, scaled to m's size, so two vertices at one position count as one.
func (m *PolyMesh) weldedVerts() []int {
	w := newPointWelder(topoWeldEps / normScale(m.Bounds()))
	w.reserve(len(m.Verts))
	firstOf := make([]int, 0, len(m.Verts))
	canon := make([]int, len(m.Verts))
	for i, p := range m.Verts {
		wi := w.Add(p)
		if wi == len(firstOf) {
			firstOf = append(firstOf, i)
		}
		canon[i] = firstOf[wi]
	}
	return canon
}

// CheckTopology inspects edge manifoldness, consistent half-edge orientation,
// watertightness, signed volume, surface area, connected shells, Euler
// characteristic (V - E + F), and Euler genus. Vertices are welded by position
// first, so a mesh that only looks closed because two faces end on different
// vertices at one point reports the open or non-manifold edges it really has.
func (m *PolyMesh) CheckTopology() TopologyReport {
	edges := newEdgeIndex(len(m.Verts), len(m.Faces)*3/2+16)
	// ways counts the triangles that run along each edge from its lower vertex to its higher one and the other way.
	ways := make([][2]int32, 0, len(m.Faces)*3/2+16)
	canon := m.weldedVerts()

	usedVerts := make([]bool, len(m.Verts))
	parent := make([]int, len(m.Verts))
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	union := func(a, b int) {
		ra, rb := find(a), find(b)
		if ra != rb {
			if ra < rb {
				parent[rb] = ra
			} else {
				parent[ra] = rb
			}
		}
	}

	var area, vol float64
	triCount, eulerFaces := 0, 0
	var one [1][3]int
	for _, f := range m.Faces {
		if len(f.Verts) < 3 {
			continue
		}
		tris := m.faceTriangles(f.Verts, &one)
		triCount += len(tris)
		for _, t := range tris {
			p0, p1, p2 := m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]
			cr := p1.Sub(p0).Cross(p2.Sub(p0))
			area += 0.5 * cr.Len()
			vol += p0.Dot(p1.Cross(p2)) / 6.0
			// Edges are counted on the triangles a face exports as, so a polygon whose triangulation folds over a neighbour fails here as it does in the exported mesh.
			c := [3]int{canon[t[0]], canon[t[1]], canon[t[2]]}
			if c[0] == c[1] || c[1] == c[2] || c[2] == c[0] {
				continue
			}
			eulerFaces++
			for i := range 3 {
				a, b := c[i], c[(i+1)%3]
				usedVerts[a] = true
				union(a, b)
				e := edges.add(a, b)
				if e == len(ways) {
					ways = append(ways, [2]int32{})
				}
				if a < b {
					ways[e][0]++
				} else {
					ways[e][1]++
				}
			}
		}
	}

	vCount, shells := 0, 0
	for i, u := range usedVerts {
		if u {
			vCount++
			if find(i) == i {
				shells++
			}
		}
	}

	boundary := 0
	nonManifold := 0
	orientErr := 0
	for _, w := range ways {
		switch cnt := w[0] + w[1]; {
		case cnt == 1:
			boundary++
		case cnt > 2:
			nonManifold++
		case cnt == 2:
			// For consistent manifold orientation, each undirected edge must appear once as (A->B) and once as (B->A).
			if w[0] != 1 {
				orientErr++
			}
		}
	}

	eCount := len(ways)
	fCount := len(m.Faces)
	euler := vCount - eCount + eulerFaces
	watertight := eulerFaces >= 4 && boundary == 0 && nonManifold == 0 && orientErr == 0
	genus := 0
	if watertight && shells > 0 {
		// For a closed orientable 2-manifold with S connected components:
		// chi = 2*S - 2*g  =>  g = (2*S - chi) / 2.
		diff := 2*shells - euler
		if diff >= 0 && diff%2 == 0 {
			genus = diff / 2
		}
	}
	inverted := watertight && vol < -1e-9

	return TopologyReport{
		Vertices:          vCount,
		Faces:             fCount,
		Triangles:         triCount,
		Edges:             eCount,
		BoundaryEdges:     boundary,
		NonManifoldEdges:  nonManifold,
		OrientationErrors: orientErr,
		Watertight:        watertight,
		InvertedWinding:   inverted,
		Volume:            vol,
		SurfaceArea:       area,
		EulerChar:         euler,
		Genus:             genus,
		Shells:            shells,
	}
}

// Triangles returns m's faces as double-precision triangles in face order, triangulated as CheckTopology and Triangulate triangulate them.
func (m *PolyMesh) Triangles() [][3]Vec3 {
	out := make([][3]Vec3, 0, len(m.Faces)*2)
	for _, f := range m.Faces {
		for _, t := range m.TriangulateFace(f.Verts) {
			out = append(out, [3]Vec3{m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]})
		}
	}
	return out
}

// faceNormalArea computes the unnormalized Newell normal (magnitude = 2 * area) of a polygon face.
func (m *PolyMesh) FaceNormalArea(verts []int) Vec3 {
	n := len(verts)
	if n < 3 {
		return Vec3{}
	}
	if n == 3 {
		p0, p1, p2 := m.Verts[verts[0]], m.Verts[verts[1]], m.Verts[verts[2]]
		return p1.Sub(p0).Cross(p2.Sub(p0))
	}
	var nx, ny, nz float64
	for i := range n {
		c := m.Verts[verts[i]]
		nxp := m.Verts[verts[(i+1)%n]]
		nx += (c.Y - nxp.Y) * (c.Z + nxp.Z)
		ny += (c.Z - nxp.Z) * (c.X + nxp.X)
		nz += (c.X - nxp.X) * (c.Y + nxp.Y)
	}
	return Vec3{nx, ny, nz}
}

// faceTriangles is TriangulateFace, but returns the one triangle of a triangular face in buf instead of allocating it.
func (m *PolyMesh) faceTriangles(verts []int, buf *[1][3]int) [][3]int {
	if len(verts) == 3 {
		buf[0] = [3]int(verts)
		return buf[:]
	}
	return m.TriangulateFace(verts)
}

// cornerPool hands out the vertex lists of faces from blocks that grow with the mesh, for meshes of so many faces that allocating each list would take longer than making the mesh.
type cornerPool struct {
	free  []int
	block int
}

// take returns a list of n vertices with no room to grow, so that a face that does moves out of the block.
func (p *cornerPool) take(n int) []int {
	if len(p.free) < n {
		p.block = min(max(24, 2*p.block), 12<<10)
		p.free = make([]int, max(n, p.block))
	}
	vs := p.free[:n:n]
	p.free = p.free[n:]
	return vs
}

// copyOf returns a copy of vs from the pool.
func (p *cornerPool) copyOf(vs []int) []int {
	c := p.take(len(vs))
	copy(c, vs)
	return c
}

// triangulateFace deterministically triangulates a polygon face into vertex index triples.
func (m *PolyMesh) TriangulateFace(verts []int) [][3]int {
	n := len(verts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{verts[0], verts[1], verts[2]}}
	}
	if n == 4 {
		// Choose diagonal that avoids folded quad if non-convex, else deterministic (0,1,2)+(0,2,3).
		p0, p1, p2, p3 := m.Verts[verts[0]], m.Verts[verts[1]], m.Verts[verts[2]], m.Verts[verts[3]]
		fn := m.FaceNormalArea(verts)
		nA1 := p1.Sub(p0).Cross(p2.Sub(p0)).Dot(fn)
		nA2 := p2.Sub(p0).Cross(p3.Sub(p0)).Dot(fn)
		if nA1 >= 0 && nA2 >= 0 {
			return [][3]int{
				{verts[0], verts[1], verts[2]},
				{verts[0], verts[2], verts[3]},
			}
		}
		return [][3]int{
			{verts[0], verts[1], verts[3]},
			{verts[1], verts[2], verts[3]},
		}
	}

	// Project polygon onto best 2D coordinate plane perpendicular to face normal and ear-clip.
	fn := m.FaceNormalArea(verts)
	ax, ay, az := math.Abs(fn.X), math.Abs(fn.Y), math.Abs(fn.Z)
	pts2 := make([]Vec2, n)
	for i, vi := range verts {
		p := m.Verts[vi]
		switch {
		case ax >= ay && ax >= az:
			if fn.X >= 0 {
				pts2[i] = Vec2{p.Y, p.Z}
			} else {
				pts2[i] = Vec2{p.Z, p.Y}
			}
		case ay >= ax && ay >= az:
			if fn.Y >= 0 {
				pts2[i] = Vec2{p.Z, p.X}
			} else {
				pts2[i] = Vec2{p.X, p.Z}
			}
		default:
			if fn.Z >= 0 {
				pts2[i] = Vec2{p.X, p.Y}
			} else {
				pts2[i] = Vec2{p.Y, p.X}
			}
		}
	}
	localTris := earClip2D(pts2)
	if len(localTris) == 0 {
		// Fallback to fan triangulation if polygon is degenerate.
		out := make([][3]int, 0, n-2)
		for i := 1; i+1 < n; i++ {
			out = append(out, [3]int{verts[0], verts[i], verts[i+1]})
		}
		return out
	}
	out := make([][3]int, len(localTris))
	for i, t := range localTris {
		out[i] = [3]int{verts[t[0]], verts[t[1]], verts[t[2]]}
	}
	return out
}

// signedArea2D returns the signed area of a 2D polygon (>0 for CCW, <0 for CW).
func signedArea2D(pts []Vec2) float64 {
	n := len(pts)
	if n < 3 {
		return 0
	}
	var sum float64
	for i := range n {
		a, b := pts[i], pts[(i+1)%n]
		sum += a.X*b.Y - b.X*a.Y
	}
	return 0.5 * sum
}

func pointInTri2D(p, a, b, c Vec2) bool {
	const eps = 1e-12
	c1 := b.Sub(a).Cross(p.Sub(a))
	c2 := c.Sub(b).Cross(p.Sub(b))
	c3 := a.Sub(c).Cross(p.Sub(c))
	return c1 >= -eps && c2 >= -eps && c3 >= -eps
}

// earClip2D triangulates a simple CCW 2D polygon using deterministic ear clipping.
func earClip2D(pts []Vec2) [][3]int {
	n := len(pts)
	if n < 3 {
		return nil
	}
	if n == 3 {
		return [][3]int{{0, 1, 2}}
	}
	idx := make([]int, n)
	for i := range n {
		idx[i] = i
	}
	// Ensure CCW ordering for ear clipping; track if reversed so we preserve input winding.
	reversed := false
	if signedArea2D(pts) < 0 {
		slices.Reverse(idx)
		reversed = true
	}

	tris := make([][3]int, 0, n-2)
	for len(idx) > 3 {
		m := len(idx)
		clipped := false
		for i := range m {
			prev := idx[(i+m-1)%m]
			curr := idx[i]
			next := idx[(i+1)%m]
			a, b, c := pts[prev], pts[curr], pts[next]
			cross := b.Sub(a).Cross(c.Sub(a))
			if cross <= 1e-12 {
				continue
			}
			// Verify no other reflex/polygon vertex lies strictly inside or on the ear triangle.
			inside := false
			for j := range m {
				v := idx[j]
				if v == prev || v == curr || v == next {
					continue
				}
				// Skip vertices coincident with the ear corners (e.g. from bridge edges).
				pv := pts[v]
				if pv.Sub(a).LenSq() < 1e-20 || pv.Sub(b).LenSq() < 1e-20 || pv.Sub(c).LenSq() < 1e-20 {
					continue
				}
				if pointInTri2D(pv, a, b, c) {
					inside = true
					break
				}
			}
			if !inside {
				if reversed {
					tris = append(tris, [3]int{prev, next, curr})
				} else {
					tris = append(tris, [3]int{prev, curr, next})
				}
				idx = slices.Delete(idx, i, i+1)
				clipped = true
				break
			}
		}
		if !clipped {
			// Fallback for nearly collinear corners: relax convexity epsilon.
			bestI := -1
			bestCross := -math.Inf(1)
			for i := range m {
				prev := idx[(i+m-1)%m]
				curr := idx[i]
				next := idx[(i+1)%m]
				cr := pts[curr].Sub(pts[prev]).Cross(pts[next].Sub(pts[prev]))
				if cr > bestCross {
					bestCross = cr
					bestI = i
				}
			}
			if bestI < 0 {
				break
			}
			prev := idx[(bestI+m-1)%m]
			curr := idx[bestI]
			next := idx[(bestI+1)%m]
			if reversed {
				tris = append(tris, [3]int{prev, next, curr})
			} else {
				tris = append(tris, [3]int{prev, curr, next})
			}
			idx = slices.Delete(idx, bestI, bestI+1)
		}
	}
	if len(idx) == 3 {
		if reversed {
			tris = append(tris, [3]int{idx[0], idx[2], idx[1]})
		} else {
			tris = append(tris, [3]int{idx[0], idx[1], idx[2]})
		}
	}
	return tris
}

// TriangulatedPart holds a material-grouped render3d.Mesh produced from a PolyMesh.
type TriangulatedPart struct {
	Material string
	Mesh     render3d.Mesh
	// Surfaces holds the analytic surface of the face each triangle of Mesh came from, nil for none; it is nil when no face has one.
	Surfaces []*Surface
}

// Triangulate converts m into deterministic material-grouped render3d.Meshes
// with sharp/crease-aware split vertex normals.
func (m *PolyMesh) Triangulate(defaultMaterial string) []TriangulatedPart {
	if len(m.Faces) == 0 {
		return nil
	}

	// Precompute face normals (area-weighted) and vertex->face adjacency.
	faceNorms := make([]Vec3, len(m.Faces))
	vertFaces := make([][]int, len(m.Verts))
	edgeFaces := make(map[EdgeKey][]int, len(m.Faces)*3)

	for fi, f := range m.Faces {
		faceNorms[fi] = m.FaceNormalArea(f.Verts)
		n := len(f.Verts)
		for i := range n {
			vi := f.Verts[i]
			vertFaces[vi] = append(vertFaces[vi], fi)
			ek := MakeEdgeKey(vi, f.Verts[(i+1)%n])
			edgeFaces[ek] = append(edgeFaces[ek], fi)
		}
	}

	// Compute smooth group normals per (face, vertex) corner by flood-filling
	// incident smooth faces around each vertex across non-sharp edges.
	cornerNormal := make([]map[int]Vec3, len(m.Faces))
	for fi := range m.Faces {
		cornerNormal[fi] = make(map[int]Vec3, len(m.Faces[fi].Verts))
	}

	if m.Finished {
		cornerNormal = m.finishedNormals(faceNorms, vertFaces, edgeFaces)
		vertFaces = nil
	}
	for vi, inc := range vertFaces {
		if len(inc) == 0 {
			continue
		}
		visited := make(map[int]bool, len(inc))
		for _, startF := range inc {
			if visited[startF] {
				continue
			}
			if !m.Faces[startF].Smooth {
				visited[startF] = true
				n := faceNorms[startF].Norm()
				if n.LenSq() == 0 {
					n = Vec3{0, 1, 0}
				}
				cornerNormal[startF][vi] = n
				continue
			}
			// BFS across non-sharp edges incident to vi connecting smooth faces.
			queue := []int{startF}
			visited[startF] = true
			group := []int{startF}
			for len(queue) > 0 {
				cf := queue[0]
				queue = queue[1:]
				fv := m.Faces[cf].Verts
				fn := len(fv)
				for idx := range fn {
					if fv[idx] != vi {
						continue
					}
					neighbors := [2]int{fv[(idx+fn-1)%fn], fv[(idx+1)%fn]}
					for _, nb := range neighbors {
						if m.IsEdgeSharp(vi, nb) {
							continue
						}
						for _, adjF := range edgeFaces[MakeEdgeKey(vi, nb)] {
							if visited[adjF] || !m.Faces[adjF].Smooth {
								continue
							}
							visited[adjF] = true
							queue = append(queue, adjF)
							group = append(group, adjF)
						}
					}
				}
			}
			var sum Vec3
			for _, gf := range group {
				sum = sum.Add(faceNorms[gf])
			}
			avg := sum.Norm()
			if avg.LenSq() == 0 {
				avg = Vec3{0, 1, 0}
			}
			for _, gf := range group {
				cornerNormal[gf][vi] = avg
				if s := m.Faces[gf].Surface; s != nil && s.Kind == SurfaceWorked {
					cornerNormal[gf][vi] = s.known(m.Verts[vi])
				}
			}
		}
	}

	// Group faces by material in deterministic first-seen order.
	type matBucket struct {
		name      string
		positions []math3d.Vec3
		normals   []math3d.Vec3
		indices   []uint32
		faces     []uint32
		polygon   bool
		surfaces  []*Surface
		curved    bool
		dedup     map[cornerKey]uint32
	}
	var buckets []*matBucket
	byMat := make(map[string]*matBucket)

	for fi, f := range m.Faces {
		matName := f.Material
		if matName == "" {
			matName = defaultMaterial
		}
		b := byMat[matName]
		if b == nil {
			b = &matBucket{
				name:  matName,
				dedup: make(map[cornerKey]uint32),
			}
			byMat[matName] = b
			buckets = append(buckets, b)
		}
		tris := m.TriangulateFace(f.Verts)
		if len(tris) > 0 {
			b.faces = append(b.faces, uint32(len(tris)+2))
			b.polygon = b.polygon || len(tris) > 1
		}
		for _, t := range tris {
			surface := f.Surface
			if surface != nil && surface.Kind == SurfaceWorked {
				surface = nil
			}
			b.surfaces = append(b.surfaces, surface)
			b.curved = b.curved || surface != nil
			for k := range 3 {
				vi := t[k]
				n := cornerNormal[fi][vi]
				if n.LenSq() == 0 {
					n = faceNorms[fi].Norm()
				}
				ck := makeCornerKey(vi, n)
				outIdx, ok := b.dedup[ck]
				if !ok {
					outIdx = uint32(len(b.positions))
					b.dedup[ck] = outIdx
					p := m.Verts[vi]
					b.positions = append(b.positions, math3d.Vec3{X: float32(p.X), Y: float32(p.Y), Z: float32(p.Z)})
					b.normals = append(b.normals, math3d.Vec3{X: float32(n.X), Y: float32(n.Y), Z: float32(n.Z)})
				}
				b.indices = append(b.indices, outIdx)
			}
		}
	}

	out := make([]TriangulatedPart, 0, len(buckets))
	for _, b := range buckets {
		if len(b.indices) == 0 {
			continue
		}
		tp := TriangulatedPart{
			Material: b.name,
			Mesh: render3d.Mesh{
				Positions: b.positions,
				Normals:   b.normals,
				Indices:   b.indices,
			},
		}
		if b.polygon {
			tp.Mesh.Faces = b.faces
		}
		if b.curved {
			tp.Surfaces = b.surfaces
		}
		out = append(out, tp)
	}
	return out
}

type cornerKey struct {
	vi         int
	nx, ny, nz int32
}

func makeCornerKey(vi int, n Vec3) cornerKey {
	return cornerKey{
		vi: vi,
		nx: int32(math.Round(n.X * 1e4)),
		ny: int32(math.Round(n.Y * 1e4)),
		nz: int32(math.Round(n.Z * 1e4)),
	}
}

// SingleShell reports whether all of m's faces hang together across edges, by vertex index. Faces that only meet at a vertex do not, where CheckTopology's Shells counts them as one.
func (m *PolyMesh) SingleShell() bool {
	parent := make([]int32, len(m.Faces))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(x int32) int32 {
		for parent[x] != x {
			parent[x] = parent[parent[x]]
			x = parent[x]
		}
		return x
	}
	edges := newEdgeIndex(len(m.Verts), len(m.Faces)*3/2+16)
	first := make([]int32, 0, len(m.Faces)*3/2+16)
	shells := len(m.Faces)
	for fi, f := range m.Faces {
		for i, a := range f.Verts {
			e := edges.add(a, f.Verts[(i+1)%len(f.Verts)])
			if e == len(first) {
				first = append(first, int32(fi))
				continue
			}
			if p, q := find(int32(fi)), find(first[e]); p != q {
				parent[max(p, q)] = min(p, q)
				shells--
			}
		}
	}
	return shells <= 1
}
