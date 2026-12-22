package blendshader

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend/blendfunc"
)

// Geometry input nodes, ported from Cycles' svm/geometry.h, svm/tex_coord.h (the Tangent node), svm/wireframe.h and the tangent geom/primitive.h makes from Generated coordinates, with the mesh attributes Blender's Cycles sync computes for them (intern/cycles/blender/mesh.cpp: pointiness and random per island) and the object data it passes (intern/cycles/blender/object.cpp). A bake looks at each point along its normal from outside, so the incoming direction is the shading normal and no point is backfacing.

func init() {
	register(geometryNode, "ShaderNodeNewGeometry")
	register(objectInfo, "ShaderNodeObjectInfo")
	register(tangentNode, "ShaderNodeTangent")
	register(wireframeNode, "ShaderNodeWireframe")
}

func geometryNode(x *nc) {
	x.varies()
	p := x.c.p
	p.needs.mesh = true
	used := x.c.used(x.n)
	if used["Pointiness"] {
		p.needs.pointiness = true
	}
	if used["Random Per Island"] {
		p.needs.islands = true
	}
	pos, nrm, tan, tn, inc, par, back, point, island := x.out("Position"), x.out("Normal"), x.out("Tangent"), x.out("True Normal"), x.out("Incoming"), x.out("Parametric"), x.out("Backfacing"), x.out("Pointiness"), x.out("Random Per Island")
	x.run(func(e *ectx) {
		q := e.p
		e.vals[pos], e.vals[nrm], e.vals[tn], e.vals[inc] = q.P, q.N, q.Ng, q.N
		e.vals[tan] = radialTangent(q, 2)
		e.vals[par] = vec{X: q.bary[0], Y: q.bary[1]}
		e.vals[back] = vec{}
		e.vals[point], e.vals[island] = vec{X: q.pointiness()}, vec{X: q.island()}
	})
}

// radialTangent is the tangent around the axis (0 X, 1 Y, 2 Z) through the centre of the mesh's texture space, as Cycles makes it from the Generated coordinate, at right angles to the shading normal.
func radialTangent(p *point, axis int) vec {
	g := p.gen
	var t vec
	switch axis {
	case 0:
		t = vec{Y: -(g.Z - 0.5), Z: g.Y - 0.5}
	case 1:
		t = vec{X: -(g.Z - 0.5), Z: g.X - 0.5}
	default:
		t = vec{X: -(g.Y - 0.5), Y: g.X - 0.5}
	}
	if p.s != nil {
		t = p.s.mulNormal(t)
	}
	return p.N.Cross(t.Cross(p.N).Normalize())
}

// objectInfo reads the object the surface belongs to: its world location, its colour and alpha, its pass index, the material's pass index and the random number Cycles derives from its name.
func objectInfo(x *nc) {
	x.varies()
	x.c.p.needs.mesh = true
	p := x.c.p
	loc, col, alpha, obIdx, matIdx, rnd := x.out("Location"), x.out("Color"), x.out("Alpha"), x.out("Object Index"), x.out("Material Index"), x.out("Random")
	x.run(func(e *ectx) {
		s := e.p.s
		e.vals[col], e.vals[alpha], e.vals[matIdx] = vec{X: 1, Y: 1, Z: 1}, vec{X: 1}, vec{X: p.matIndex}
		e.vals[loc], e.vals[obIdx], e.vals[rnd] = vec{}, vec{}, vec{}
		if s == nil {
			return
		}
		w := s.world
		e.vals[loc] = vec{X: float32(w[12]), Y: float32(w[13]), Z: float32(w[14])}
		e.vals[obIdx] = vec{X: s.obIndex}
		e.vals[rnd] = vec{X: s.obRandom}
		e.vals[col], e.vals[alpha] = vec{X: s.obColor[0], Y: s.obColor[1], Z: s.obColor[2]}, vec{X: s.obColor[3]}
	})
}

// objectRandom is Cycles' random number of an object that is not an instance: its random_id, the hash of its name, scaled to [0, 1].
func objectRandom(name string) float32 {
	var h uint32
	for i := 0; i < len(name); i++ {
		h = h*37 + uint32(name[i])
	}
	id := blendfunc.HashUint2(h, 0)
	return float32(id) * float32(1.0/4294967296.0)
}

// Tangent node direction types and axes (NodeShaderTangent).
const (
	tangentRadial = 0
	tangentUVMap  = 1
)

func tangentNode(x *nc) {
	x.varies()
	x.c.p.needs.mesh = true
	st := x.n.v.Get("storage")
	dir, axis := int(st.Int("direction_type")), int(st.Int("axis"))
	r := x.out("Tangent")
	if dir != tangentUVMap {
		x.run(func(e *ectx) { e.vals[r] = radialTangent(e.p, axis) })
		return
	}
	ti := x.c.uvIndex(st.String("uv_map"))
	p := x.c.p
	p.needs.tangent = true
	p.needUV[ti] = true
	p.tangentMaps[ti] = true
	x.run(func(e *ectx) {
		q := e.p
		if ti >= len(q.tan) || q.s == nil || q.s.ctan[ti] == nil {
			e.vals[r] = vec{}
			return
		}
		// Cycles carries the interpolated tangent to world space as it does a normal.
		t := q.s.mulNormal(q.tan[ti])
		e.vals[r] = q.N.Cross(t.Cross(q.N).Normalize())
	})
}

// wireframeNode marks the points within half its size of an edge of their triangle, in world units, or, with Use Pixel Size, in texels of the bake, which stand for the pixels of a render.
func wireframeNode(x *nc) {
	x.varies()
	x.c.p.needs.mesh = true
	pixel := x.n.v.Int("custom1") != 0
	if pixel {
		x.approx("pixel", "a size in pixels is measured in texels of the bake, as Cycles bakes it, not in pixels of a render")
	}
	size := x.get("Size")
	r := x.out("Fac")
	x.run(func(e *ectx) {
		q := e.p
		e.vals[r] = vec{}
		if q.s == nil {
			return
		}
		width := float32(1)
		if pixel {
			a, b := makeOrthonormals(q.Ng)
			dx, dy := a.Scale(q.dP), b.Scale(q.dP)
			wi := q.N
			width = (dx.Sub(wi.Scale(dx.Dot(wi))).Len() + dy.Sub(wi.Scale(dy.Dot(wi))).Len()) * 0.5
		}
		width *= 0.5 * e.f(size)
		width *= width
		t := q.s.tris[q.tri]
		var co [3]vec
		for k, c := range t.c {
			co[k] = vec64(q.s.world.Point(arr64(q.s.pos(c))))
		}
		for i := range 3 {
			i2 := i - 1
			if i == 0 {
				i2 = 2
			}
			edge := co[i].Sub(co[i2])
			crs := edge.Cross(q.P.Sub(co[i]))
			if crs.Dot(crs) < edge.Dot(edge)*width {
				e.vals[r] = vec{X: 1}
				return
			}
		}
	})
}

// pointiness is the mesh's pointiness at the point, interpolated from its vertices.
func (p *point) pointiness() float32 {
	if p.s == nil || p.s.pointy == nil {
		return 0
	}
	var v float32
	for k, c := range p.s.tris[p.tri].c {
		v += p.s.pointy[p.s.Mesh.CornerVerts[c]] * p.bary[k]
	}
	return v
}

// island is the random number of the connected part of the mesh the point lies on.
func (p *point) island() float32 {
	if p.s == nil || p.s.islands == nil {
		return 0
	}
	return p.s.islands[p.s.Mesh.CornerVerts[p.s.tris[p.tri].c[0]]]
}

// meshPointiness is Cycles' pointiness attribute (attr_create_pointiness): vertices at the same position welded, each vertex's angle between its normal and the mean direction of its edges, over pi, then averaged with its neighbours'.
func meshPointiness(m *meshData) []float32 {
	n := len(m.pos)
	if n == 0 {
		return nil
	}
	pos := m.pos
	sum := func(v [3]float32) float32 { return v[0] + v[1] + v[2] }
	// Step 1: point duplicate vertices at one original, found among the vertices sorted by the sum of their coordinates.
	sorted := make([]int, n)
	for i := range sorted {
		sorted[i] = i
	}
	sortVerts(sorted, pos)
	orig := make([]int, n)
	for si, vi := range sorted {
		co := pos[vi]
		found := false
		for _, oi := range sorted[si+1:] {
			oc := pos[oi]
			if sum(oc)-sum(co) > 3*fltEpsilon {
				break
			}
			d := [3]float32{oc[0] - co[0], oc[1] - co[1], oc[2] - co[2]}
			if d[0]*d[0]+d[1]*d[1]+d[2]*d[2] < fltEpsilon {
				orig[vi] = oi
				found = true
				break
			}
		}
		if !found {
			orig[vi] = vi
		}
	}
	for vi := range orig {
		o := orig[vi]
		for o != orig[o] {
			o = orig[o]
		}
		orig[vi] = o
	}
	// Step 2: the welded vertices' normals.
	acc := make([]vec, n)
	for vi := range n {
		nv := m.vnorm[vi]
		acc[orig[vi]] = acc[orig[vi]].Add(vec{X: nv[0], Y: nv[1], Z: nv[2]})
	}
	vn := make([]vec, n)
	for vi := range n {
		vn[vi] = acc[orig[vi]].Normalize()
	}
	// Step 3: the angle at each vertex over its one-ring.
	type edge struct{ a, b int }
	visited := map[edge]bool{}
	key := func(a, b int) edge {
		if a > b {
			a, b = b, a
		}
		return edge{a, b}
	}
	counter := make([]int, n)
	edgeAcc := make([]vec, n)
	raw := make([]float32, n)
	for _, ed := range m.edges {
		v0, v1 := orig[ed[0]], orig[ed[1]]
		k := key(v0, v1)
		if visited[k] {
			continue
		}
		visited[k] = true
		d := safeNormalize(vec3(pos[v1]).Sub(vec3(pos[v0])))
		edgeAcc[v0] = edgeAcc[v0].Add(d)
		edgeAcc[v1] = edgeAcc[v1].Sub(d)
		counter[v0]++
		counter[v1]++
	}
	for vi := range n {
		if orig[vi] != vi || counter[vi] == 0 {
			continue
		}
		mean := edgeAcc[vi].Scale(1 / float32(counter[vi]))
		raw[vi] = safeAcos(vn[vi].Dot(mean)) * float32(1/math.Pi)
	}
	// Step 4: blur over the one-ring, approximating a two-ring neighbourhood, and copy to the duplicates.
	data := make([]float32, n)
	copy(data, raw)
	clear(counter)
	clear(visited)
	for _, ed := range m.edges {
		v0, v1 := orig[ed[0]], orig[ed[1]]
		k := key(v0, v1)
		if visited[k] {
			continue
		}
		visited[k] = true
		data[v0] += raw[v1]
		data[v1] += raw[v0]
		counter[v0]++
		counter[v1]++
	}
	for vi := range n {
		data[vi] /= float32(counter[vi] + 1)
	}
	for vi := range n {
		data[vi] = data[orig[vi]]
	}
	return data
}

const fltEpsilon = float32(1.1920928955078125e-07)

func safeAcos(a float32) float32 {
	if a <= -1 {
		return math.Pi
	}
	if a >= 1 {
		return 0
	}
	return float32(math.Acos(float64(a)))
}

// sortVerts orders vertex indices as Cycles' VertexAverageComparator does: by the sum of their coordinates, and vertices at the same position by decreasing index. The sort is stable, so vertices the comparator holds equal keep their order.
func sortVerts(idx []int, pos [][3]float32) {
	slices.SortStableFunc(idx, func(a, b int) int {
		pa, pb := pos[a], pos[b]
		if pa == pb {
			return cmp.Compare(b, a)
		}
		return cmp.Compare(pa[0]+pa[1]+pa[2], pb[0]+pb[1]+pb[2])
	})
}

// meshIslands is Cycles' random per island attribute (attr_create_random_per_island) per vertex: the hash of the root each vertex's connected part has in a disjoint set joined edge by edge, with union by rank as Cycles' DisjointSet joins.
func meshIslands(m *meshData) []float32 {
	n := len(m.pos)
	parent, rank := make([]int, n), make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	find := func(x int) int {
		root := x
		for parent[root] != root {
			root = parent[root]
		}
		for parent[x] != root {
			x, parent[x] = parent[x], root
		}
		return root
	}
	for _, ed := range m.edges {
		a, b := find(ed[0]), find(ed[1])
		if a == b {
			continue
		}
		if rank[a] < rank[b] {
			a, b = b, a
		}
		parent[b] = a
		if rank[a] == rank[b] {
			rank[a]++
		}
	}
	out := make([]float32, n)
	for vi := range out {
		out[vi] = float32(blendfunc.HashUint(uint32(find(vi)))) / float32(0xFFFFFFFF)
	}
	return out
}

// meshData is what the pointiness and island attributes read of a mesh: its positions, Blender's vertex normals and its edges in Blender's order.
type meshData struct {
	pos   [][3]float32
	vnorm [][3]float32
	edges [][2]int
}

func newMeshData(m *blend.Mesh) *meshData {
	d := &meshData{pos: m.Positions, vnorm: m.VertexNormals()}
	if m.Edges != nil {
		d.edges = make([][2]int, len(m.Edges))
		for i, e := range m.Edges {
			d.edges[i] = [2]int{int(e[0]), int(e[1])}
		}
		return d
	}
	// A mesh without stored edges takes its faces' edges in order of first use.
	seen := map[[2]int]bool{}
	for f := range m.Faces() {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			n := c + 1
			if n == b {
				n = a
			}
			v0, v1 := int(m.CornerVerts[c]), int(m.CornerVerts[n])
			k := [2]int{min(v0, v1), max(v0, v1)}
			if !seen[k] {
				seen[k] = true
				d.edges = append(d.edges, [2]int{v0, v1})
			}
		}
	}
	return d
}

// prepareObject reads what the program's geometry nodes need of the object: its Object Info data, the mesh attributes Cycles computes and the triangles its rays meet.
func (s *surface) prepareObject(p *program) {
	s.obColor = [4]float32{1, 1, 1, 1}
	name := s.Name
	if o := s.Object; o != nil {
		name = o.Name
		if c := o.Value.Floats("col"); len(c) == 4 {
			s.obColor = [4]float32{float32(c[0]), float32(c[1]), float32(c[2]), float32(c[3])}
		}
		s.obIndex = float32(o.Value.Int("index"))
	}
	s.obRandom = objectRandom(name)
	if p.needs.pointiness || p.needs.islands {
		d := newMeshData(s.Mesh)
		if p.needs.pointiness {
			s.pointy = meshPointiness(d)
		}
		if p.needs.islands {
			s.islands = meshIslands(d)
		}
	}
	if p.needs.rays && s.Rays != nil {
		s.prepareRays()
	}
}
