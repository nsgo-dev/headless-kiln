package gnmesh

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The Extrude Mesh node's modes as Blender saves them.
const (
	extrudeVertices = iota
	extrudeEdges
	extrudeFaces
)

// extrusion is an extruded mesh being built: its topology, the source elements each element's attributes mix (the mean, a boolean true when any is; none gives zero), its vertices' positions, and which elements are the extrusion's top and side.
type extrusion struct {
	m                       *gn.Mesh
	pos                     []gn.Vec3
	edges                   [][2]int32
	offsets, cverts, cedges []int32
	pointSrc, edgeSrc       [][]int32
	faceSrc, cornerSrc      [][]int32
	top, side               []bool
	topDomain, sideDomain   gn.Domain
}

// newExtrusion starts an extrusion of m with all its elements, each its own source.
func newExtrusion(m *gn.Mesh, topDomain, sideDomain gn.Domain) *extrusion {
	e := &extrusion{m: m, topDomain: topDomain, sideDomain: sideDomain}
	p := m.Positions()
	for i := range m.Verts() {
		e.pos = append(e.pos, p.Vec(i))
		e.pointSrc = append(e.pointSrc, []int32{int32(i)})
	}
	for i, ed := range m.Edges {
		e.edges = append(e.edges, ed)
		e.edgeSrc = append(e.edgeSrc, []int32{int32(i)})
	}
	e.offsets = append(e.offsets, m.FaceOffsets[:m.Faces()]...)
	e.cverts = append(e.cverts, m.CornerVerts...)
	e.cedges = append(e.cedges, gn.MeshCornerEdges(m)...)
	for f := range m.Faces() {
		e.faceSrc = append(e.faceSrc, []int32{int32(f)})
	}
	for c := range m.CornerVerts {
		e.cornerSrc = append(e.cornerSrc, []int32{int32(c)})
	}
	return e
}

func (e *extrusion) addVert(p gn.Vec3, src int32) int32 {
	e.pos = append(e.pos, p)
	e.pointSrc = append(e.pointSrc, []int32{src})
	return int32(len(e.pos) - 1)
}

func (e *extrusion) addEdge(a, b int32, src []int32) int32 {
	e.edges = append(e.edges, [2]int32{a, b})
	e.edgeSrc = append(e.edgeSrc, src)
	return int32(len(e.edges) - 1)
}

// addFace adds a face of corners at verts, the corner from each to the next along edges, mixing faceSrc and, corner by corner, cornerSrc.
func (e *extrusion) addFace(verts, edges []int32, faceSrc []int32, cornerSrc [][]int32) {
	e.offsets = append(e.offsets, int32(len(e.cverts)))
	e.cverts = append(e.cverts, verts...)
	e.cedges = append(e.cedges, edges...)
	e.faceSrc = append(e.faceSrc, faceSrc)
	e.cornerSrc = append(e.cornerSrc, cornerSrc...)
}

// mesh is the extruded mesh, its attributes mixed from their sources and its top and side selections stored as attributes top and side.
func (e *extrusion) mesh(top, side string) *gn.Mesh {
	offsets := append(e.offsets, int32(len(e.cverts)))
	out := remeshed(e.m, e.edges, offsets, e.cverts, e.cedges)
	groups := map[gn.Domain][][]int32{gn.Point: e.pointSrc, gn.Edge: e.edgeSrc, gn.Face: e.faceSrc, gn.Corner: e.cornerSrc}
	for _, a := range e.m.List {
		g, ok := groups[a.Domain]
		if !ok {
			continue
		}
		data := gn.MixGroups(a.Data.Expand(e.m.Size(a.Domain)), g, false)
		if a.Name == "position" {
			for i, p := range e.pos {
				data.SetVec(i, p)
			}
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data})
	}
	for _, s := range []struct {
		name string
		d    gn.Domain
		on   []bool
	}{{top, e.topDomain, e.top}, {side, e.sideDomain, e.side}} {
		data := gn.NewArray(gn.TBool, out.Size(s.d))
		copy(data.B, s.on)
		out.Set(&gn.Attribute{Name: s.name, Domain: s.d, DataType: gn.DBool, Data: data})
	}
	return out
}

// mark sets elements from, up to the domain's size n, of on.
func mark(on []bool, from, n int) []bool {
	for len(on) < n {
		on = append(on, len(on) >= from)
	}
	return on
}

// extrudeMesh extrudes the selected vertices, edges or faces of the meshes, inside instances too, by Offset times Offset Scale, evaluated on the selection's domain (faces for faces), as the Blender manual describes Extrude Mesh and its attribute propagation, its elements in the order Blender 5.2 gives them.
func extrudeMesh(x *gn.Exec) error {
	mode := x.Storage().Int("mode")
	fs, err := fields(x, []string{"Selection", "Offset", "Offset Scale"}, []gn.Type{gn.TBool, gn.TVector, gn.TFloat})
	if err != nil {
		return err
	}
	indiv, err := x.Single("Individual", gn.TBool)
	if err != nil {
		return err
	}
	individual := indiv.Bool(0)
	topName, sideName := gn.NewAnonymous("Top"), gn.NewAnonymous("Side")
	err = meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		var d gn.Domain
		switch mode {
		case extrudeVertices:
			d = gn.Point
		case extrudeEdges:
			d = gn.Edge
		case extrudeFaces:
			d = gn.Face
		default:
			return nil, fmt.Errorf("extrude mode %d is not evaluated", mode)
		}
		sel, err := selected(m, d, fs[0])
		if err != nil {
			return nil, err
		}
		od := d
		if mode == extrudeFaces {
			od = gn.Face
		}
		off, err := offsets(m, od, fs[1], fs[2])
		if err != nil {
			return nil, err
		}
		var e *extrusion
		switch {
		case mode == extrudeVertices:
			e = extrudeVerts(m, sel, off)
		case mode == extrudeEdges:
			e = extrudeEdgeSel(m, sel, off)
		case individual:
			e = extrudeFacesIndividual(m, sel, off)
		default:
			e = extrudeFaceRegions(m, sel, off)
		}
		return e.mesh(topName, sideName), nil
	})
	if err != nil {
		return err
	}
	x.SetField("Top", gn.FromInput(gn.TBool, gn.NamedInput{Name: topName, Type: gn.TBool}))
	x.SetField("Side", gn.FromInput(gn.TBool, gn.NamedInput{Name: sideName, Type: gn.TBool}))
	return nil
}

// offsets is offset times scale evaluated on domain d of m.
func offsets(m *gn.Mesh, d gn.Domain, offset, scale *gn.Field) ([]gn.Vec3, error) {
	ctx := gn.NewContext(m, d)
	o, err := ctx.EvalFull(offset)
	if err != nil {
		return nil, err
	}
	s, err := ctx.EvalFull(scale)
	if err != nil {
		return nil, err
	}
	out := make([]gn.Vec3, m.Size(d))
	for i := range out {
		v, k := o.Vec(i), s.Float(i)
		out[i] = gn.Vec3{X: v.X * k, Y: v.Y * k, Z: v.Z * k}
	}
	return out, nil
}

func addv(a, b gn.Vec3) gn.Vec3 { return gn.Vec3{X: a.X + b.X, Y: a.Y + b.Y, Z: a.Z + b.Z} }

// vertEdges lists each vertex's edges in edge order.
func vertEdges(m *gn.Mesh) [][]int32 {
	out := make([][]int32, m.Verts())
	for i, e := range m.Edges {
		out[e[0]] = append(out[e[0]], int32(i))
		out[e[1]] = append(out[e[1]], int32(i))
	}
	return out
}

// edgeCorners lists, for each edge, the corners whose side it is, in corner order.
func edgeCorners(m *gn.Mesh) [][]int32 {
	out := make([][]int32, len(m.Edges))
	for c, e := range gn.MeshCornerEdges(m) {
		out[e] = append(out[e], int32(c))
	}
	return out
}

// nextCorner is the corner after c in its face.
func nextCorner(m *gn.Mesh, c int32) int32 {
	f := faceOf(m, c)
	if c+1 == m.FaceOffsets[f+1] {
		return m.FaceOffsets[f]
	}
	return c + 1
}

// prevCorner is the corner before c in its face.
func prevCorner(m *gn.Mesh, c int32) int32 {
	f := faceOf(m, c)
	if c == m.FaceOffsets[f] {
		return m.FaceOffsets[f+1] - 1
	}
	return c - 1
}

// extrudeVerts adds, for each selected vertex in order, a vertex moved by its offset and the edge to it, which mixes the vertex's edges.
func extrudeVerts(m *gn.Mesh, sel []bool, off []gn.Vec3) *extrusion {
	e := newExtrusion(m, gn.Point, gn.Edge)
	ve := vertEdges(m)
	nv, ne := len(e.pos), len(e.edges)
	for v, on := range sel {
		if on {
			n := e.addVert(addv(e.pos[v], off[v]), int32(v))
			e.addEdge(int32(v), n, ve[v])
		}
	}
	e.top, e.side = mark(nil, nv, len(e.pos)), mark(nil, ne, len(e.edges))
	return e
}

// extrudeEdgeSel adds a vertex for each vertex of a selected edge, in vertex order, moved by the mean offset of its selected edges, then the edges to them, each mixing the selected edges at its vertex, then a copy of each selected edge between them, then a quad joining each selected edge to its copy, which mixes the edge's faces and whose corners mix their corners at its vertices. The quad runs from the edge's first vertex up to its copy, unless the edge's one face runs along it that way, when it runs along the edge first.
func extrudeEdgeSel(m *gn.Mesh, sel []bool, off []gn.Vec3) *extrusion {
	e := newExtrusion(m, gn.Edge, gn.Face)
	ve, ec := vertEdges(m), edgeCorners(m)
	nf := len(e.offsets)
	used := make([]bool, len(e.pos))
	for i, on := range sel {
		if on {
			used[m.Edges[i][0]], used[m.Edges[i][1]] = true, true
		}
	}
	dup := map[int32]int32{}
	vertical := map[int32]int32{}
	for v, on := range used {
		if !on {
			continue
		}
		var sum gn.Vec3
		k := float32(0)
		for _, i := range ve[v] {
			if sel[i] {
				sum = addv(sum, off[i])
				k++
			}
		}
		dup[int32(v)] = e.addVert(addv(e.pos[v], gn.Vec3{X: sum.X / k, Y: sum.Y / k, Z: sum.Z / k}), int32(v))
	}
	for v, on := range used {
		if !on {
			continue
		}
		var src []int32
		for _, i := range ve[v] {
			if sel[i] {
				src = append(src, i)
			}
		}
		vertical[int32(v)] = e.addEdge(int32(v), dup[int32(v)], src)
	}
	ne := len(e.edges)
	tops := map[int]int32{}
	for i, on := range sel {
		if on {
			a, b := m.Edges[i][0], m.Edges[i][1]
			tops[i] = e.addEdge(dup[a], dup[b], []int32{int32(i)})
		}
	}
	for i, on := range sel {
		if !on {
			continue
		}
		a, b := m.Edges[i][0], m.Edges[i][1]
		var faces []int32
		cornersAt := func(v int32) []int32 {
			var out []int32
			for _, c := range ec[i] {
				if m.CornerVerts[c] == v {
					out = append(out, c)
				} else {
					out = append(out, nextCorner(m, c))
				}
			}
			return out
		}
		for _, c := range ec[i] {
			faces = append(faces, int32(faceOf(m, c)))
		}
		ca, cb := cornersAt(a), cornersAt(b)
		if len(ec[i]) == 1 && m.CornerVerts[ec[i][0]] == b {
			// The face runs from b to a: the quad runs a, b, b', a'.
			e.addFace([]int32{a, b, dup[b], dup[a]}, []int32{int32(i), vertical[b], tops[i], vertical[a]}, faces, [][]int32{ca, cb, cb, ca})
		} else {
			e.addFace([]int32{a, dup[a], dup[b], b}, []int32{vertical[a], tops[i], vertical[b], int32(i)}, faces, [][]int32{ca, ca, cb, cb})
		}
	}
	e.top, e.side = mark(nil, ne, len(e.edges)), mark(nil, nf, len(e.offsets))
	return e
}

// extrudeFacesIndividual moves each selected face, in order, onto vertices of its own moved by its offset; then adds an edge from each of its corners' vertices up to the new one, mixing the face's two edges at the corner, then the moved face's edges, then a quad on each of its sides, which copies the face and the face's corners at the side's ends.
func extrudeFacesIndividual(m *gn.Mesh, sel []bool, off []gn.Vec3) *extrusion {
	e := newExtrusion(m, gn.Face, gn.Face)
	ce := gn.MeshCornerEdges(m)
	nf := len(e.offsets)
	dup := make([]int32, len(m.CornerVerts))
	for f, on := range sel {
		if !on {
			continue
		}
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			v := m.CornerVerts[c]
			dup[c] = e.addVert(addv(e.pos[v], off[f]), v)
		}
	}
	vertical := make([]int32, len(m.CornerVerts))
	for f, on := range sel {
		if !on {
			continue
		}
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			vertical[c] = e.addEdge(m.CornerVerts[c], dup[c], []int32{ce[prevCorner(m, c)], ce[c]})
		}
	}
	for f, on := range sel {
		if !on {
			continue
		}
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			n := nextCorner(m, c)
			e.cedges[c] = e.addEdge(dup[c], dup[n], []int32{ce[c]})
			e.cverts[c] = dup[c]
		}
	}
	for f, on := range sel {
		if !on {
			continue
		}
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			n := nextCorner(m, c)
			a, b := m.CornerVerts[c], m.CornerVerts[n]
			e.addFace([]int32{dup[n], dup[c], a, b}, []int32{e.cedges[c], vertical[c], ce[c], vertical[n]}, []int32{int32(f)}, [][]int32{{n}, {c}, {c}, {n}})
		}
	}
	e.top, e.side = append(sel[:len(sel):len(sel)], make([]bool, len(e.offsets)-nf)...), mark(nil, nf, len(e.offsets))
	return e
}

// extrudeFaceRegions moves the regions of connected selected faces by the mean offset of each vertex's selected faces. The vertices on the regions' boundary edges, those of one selected face, stay and get moved copies, in the order the boundary edges, in edge order, first name them; the vertices inside move. Then come an edge from each copied vertex up to its copy, mixing the boundary edges there, a copy of each boundary edge on top, and a quad on each boundary edge, which copies its selected face and that face's corners at the edge's ends.
func extrudeFaceRegions(m *gn.Mesh, sel []bool, off []gn.Vec3) *extrusion {
	e := newExtrusion(m, gn.Face, gn.Face)
	ec := edgeCorners(m)
	nf := len(e.offsets)
	count := make([]int, len(m.Edges))
	selCorner := make([]int32, len(m.Edges))
	for i, cs := range ec {
		for _, c := range cs {
			if sel[faceOf(m, c)] {
				count[i]++
				selCorner[i] = c
			}
		}
	}
	// Each vertex's offset is the mean of its selected faces'.
	sum := make([]gn.Vec3, len(e.pos))
	n := make([]int, len(e.pos))
	for f, on := range sel {
		if !on {
			continue
		}
		for _, v := range m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]] {
			sum[v] = addv(sum[v], off[f])
			n[v]++
		}
	}
	moved := func(v int32) gn.Vec3 {
		k := float32(n[v])
		return addv(e.pos[v], gn.Vec3{X: sum[v].X / k, Y: sum[v].Y / k, Z: sum[v].Z / k})
	}
	dup := map[int32]int32{}
	var order []int32
	boundaryAt := map[int32][]int32{}
	for i, k := range count {
		if k != 1 {
			continue
		}
		for _, v := range m.Edges[i] {
			boundaryAt[v] = append(boundaryAt[v], int32(i))
			if _, ok := dup[v]; !ok {
				dup[v] = e.addVert(moved(v), v)
				order = append(order, v)
			}
		}
	}
	for v := range n {
		if _, ok := dup[int32(v)]; !ok && n[v] > 0 {
			e.pos[v] = moved(int32(v))
		}
	}
	to := func(v int32) int32 {
		if d, ok := dup[v]; ok {
			return d
		}
		return v
	}
	for i, k := range count {
		if k >= 2 {
			e.edges[i] = [2]int32{to(m.Edges[i][0]), to(m.Edges[i][1])}
		}
	}
	vertical := map[int32]int32{}
	for _, v := range order {
		vertical[v] = e.addEdge(v, dup[v], boundaryAt[v])
	}
	tops := map[int32]int32{}
	for i, k := range count {
		if k == 1 {
			tops[int32(i)] = e.addEdge(dup[m.Edges[i][0]], dup[m.Edges[i][1]], []int32{int32(i)})
		}
	}
	for f, on := range sel {
		if !on {
			continue
		}
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			e.cverts[c] = to(m.CornerVerts[c])
			if t, ok := tops[e.cedges[c]]; ok {
				e.cedges[c] = t
			}
		}
	}
	for i, k := range count {
		if k != 1 {
			continue
		}
		a, b := m.Edges[i][0], m.Edges[i][1]
		c := selCorner[i]
		cn := nextCorner(m, c)
		f := []int32{int32(faceOf(m, c))}
		t := tops[int32(i)]
		if m.CornerVerts[c] == a {
			e.addFace([]int32{dup[a], a, b, dup[b]}, []int32{vertical[a], int32(i), vertical[b], t}, f, [][]int32{{c}, {c}, {cn}, {cn}})
		} else {
			e.addFace([]int32{dup[a], dup[b], b, a}, []int32{t, vertical[b], int32(i), vertical[a]}, f, [][]int32{{cn}, {c}, {c}, {cn}})
		}
	}
	e.top, e.side = append(sel[:len(sel):len(sel)], make([]bool, len(e.offsets)-nf)...), mark(nil, nf, len(e.offsets))
	return e
}
