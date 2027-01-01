package cadcore

import (
	"slices"
)

// coplanarCos is the cosine above which two faces sharing an edge lie in one
// plane, so the edge between them is not a feature edge.
const coplanarCos = 1 - 1e-9

// coplanarApexEps is how far a triangle's third vertex may sit off its
// neighbour's plane for mergeCoplanarTriangles to join them.
const coplanarApexEps = 1e-9

// mergeCoplanarTriangles rebuilds a triangle mesh as convex polygons: it grows
// each face over neighbouring triangles in the same plane with the same tag, surface,
// origin, material and smoothing while the polygon stays convex, then drops vertices
// that sit on a straight edge between just two faces. Triangle soups from the
// boolean engine come back as the faces a modeller would have drawn, so later
// modifiers see one face per flat region and no slivers. The result is
// deterministic for a given input.
func mergeCoplanarTriangles(m *PolyMesh) *PolyMesh { return mergeCoplanar(m, nil) }

// mergeCoplanar is mergeCoplanarTriangles, except that when thin is not nil it merges no triangles into a polygon that TriangulateFace makes a thin triangle of, as it does of corners almost on one line. A polygon is judged wound both ways, since a mirrored one is cut from its other end.
func mergeCoplanar(m *PolyMesh, thin func(a, b, c Vec3) bool) *PolyMesh {
	thinTri := func(t [3]int) bool { return thin(m.Verts[t[0]], m.Verts[t[1]], m.Verts[t[2]]) }
	sound := func(ring []int) bool {
		if thin == nil {
			return true
		}
		back := slices.Clone(ring)
		slices.Reverse(back)
		return !slices.ContainsFunc(m.TriangulateFace(ring), thinTri) && !slices.ContainsFunc(m.TriangulateFace(back), thinTri)
	}
	edges := newEdgeIndex(len(m.Verts), len(m.Faces)*3/2+16)
	// along has 1 + the face last seen to run along each edge from its lower vertex to its higher one, and the other way.
	along := make([][2]int32, 0, len(m.Faces)*3/2+16)
	for fi, f := range m.Faces {
		n := len(f.Verts)
		for i, a := range f.Verts {
			b := f.Verts[(i+1)%n]
			e := edges.add(a, b)
			if e == len(along) {
				along = append(along, [2]int32{})
			}
			if a < b {
				along[e][0] = int32(fi + 1)
			} else {
				along[e][1] = int32(fi + 1)
			}
		}
	}
	faceAlong := func(a, b int) (int, bool) {
		e := edges.find(a, b)
		if e < 0 {
			return 0, false
		}
		f := along[e][0]
		if a >= b {
			f = along[e][1]
		}
		return int(f - 1), f > 0
	}
	normals := make([]Vec3, len(m.Faces))
	areas := make([]float64, len(m.Faces))
	inChunks(len(m.Faces), func(start, end int) {
		for fi := start; fi < end; fi++ {
			na := m.FaceNormalArea(m.Faces[fi].Verts)
			areas[fi] = na.Len()
			normals[fi] = na.Norm()
		}
	})

	// joinable reports whether triangle g can join a face grown from triangle f across their shared edge.
	joinable := func(f, g int) bool {
		if normals[f].Dot(normals[g]) <= coplanarCos {
			return false
		}
		ff, fg := &m.Faces[f], &m.Faces[g]
		if ff.Tag != fg.Tag || ff.Material != fg.Material || ff.Smooth != fg.Smooth || ff.Twisted != fg.Twisted || ff.Surface != fg.Surface || ff.Origin != fg.Origin {
			return false
		}
		// Measure the smaller triangle's vertices against the larger one's plane, which is the better conditioned of the two.
		big, small := f, g
		if areas[g] > areas[f] {
			big, small = g, f
		}
		n, p0 := normals[big], m.Verts[m.Faces[big].Verts[0]]
		for _, vi := range m.Faces[small].Verts {
			d := m.Verts[vi].Sub(p0).Dot(n)
			if d > coplanarApexEps || d < -coplanarApexEps {
				return false
			}
		}
		return true
	}

	// convexAt reports whether the polygon turns left (or runs straight) at b going a -> b -> c, seen along n.
	convexAt := func(a, b, c int, n Vec3) bool {
		pa, pb, pc := m.Verts[a], m.Verts[b], m.Verts[c]
		e0, e1 := pb.Sub(pa), pc.Sub(pb)
		return e0.Cross(e1).Dot(n) >= -1e-12*e0.Len()*e1.Len()
	}

	used := make([]bool, len(m.Faces))
	type poly struct {
		verts []int
		src   int
	}
	polys := make([]poly, 0, len(m.Faces))
	var from []int
	for seed := range m.Faces {
		if used[seed] {
			continue
		}
		used[seed] = true
		// Growing a ring moves it out of the face it starts as.
		ring := slices.Clip(m.Faces[seed].Verts)
		from = append(from[:0], seed)
		n := normals[seed]
		for grown := true; grown; {
			grown = false
			for i := 0; i < len(ring); i++ {
				x, y := ring[i], ring[(i+1)%len(ring)]
				g, ok := faceAlong(y, x)
				if !ok || used[g] || len(m.Faces[g].Verts) != 3 || !joinable(seed, g) {
					continue
				}
				gv := m.Faces[g].Verts
				z := gv[0] + gv[1] + gv[2] - x - y
				if slices.Contains(ring, z) {
					continue
				}
				prev, next := ring[(i+len(ring)-1)%len(ring)], ring[(i+2)%len(ring)]
				if !convexAt(prev, x, z, n) || !convexAt(x, z, y, n) || !convexAt(z, y, next, n) {
					continue
				}
				ring = slices.Insert(ring, i+1, z)
				used[g] = true
				from = append(from, g)
				grown = true
			}
		}
		if len(from) > 1 && !sound(ring) {
			for _, f := range from {
				polys = append(polys, poly{verts: slices.Clone(m.Faces[f].Verts), src: f})
			}
			continue
		}
		polys = append(polys, poly{verts: ring, src: seed})
	}

	// Drop a vertex lying on a straight edge shared by exactly two faces.
	occ := make([]int32, len(m.Verts))
	at := make([][2]int32, len(m.Verts))
	for pi, p := range polys {
		for _, v := range p.verts {
			if occ[v] < 2 {
				at[v][occ[v]] = int32(pi)
			}
			occ[v]++
		}
	}
	sharp := make(map[EdgeKey]float64, len(m.SharpEdges))
	for k, w := range m.SharpEdges {
		sharp[k] = w
	}
	for v := range m.Verts {
		if occ[v] != 2 || at[v][0] == at[v][1] {
			continue
		}
		p, q := &polys[at[v][0]], &polys[at[v][1]]
		if len(p.verts) < 4 || len(q.verts) < 4 {
			continue
		}
		ip, iq := slices.Index(p.verts, v), slices.Index(q.verts, v)
		u := p.verts[(ip+len(p.verts)-1)%len(p.verts)]
		w := p.verts[(ip+1)%len(p.verts)]
		if q.verts[(iq+1)%len(q.verts)] != u || q.verts[(iq+len(q.verts)-1)%len(q.verts)] != w {
			continue
		}
		pu, pv, pw := m.Verts[u], m.Verts[v], m.Verts[w]
		uw := pw.Sub(pu)
		t := pv.Sub(pu).Dot(uw) / uw.LenSq()
		if t <= 0 || t >= 1 || pu.Add(uw.Scale(t)).Sub(pv).LenSq() > coplanarApexEps*coplanarApexEps {
			continue
		}
		pr, qr := slices.Delete(slices.Clone(p.verts), ip, ip+1), slices.Delete(slices.Clone(q.verts), iq, iq+1)
		if !sound(pr) || !sound(qr) {
			continue
		}
		p.verts, q.verts = pr, qr
		if wt := max(sharp[MakeEdgeKey(u, v)], sharp[MakeEdgeKey(v, w)]); wt > 0 {
			sharp[MakeEdgeKey(u, w)] = wt
		}
	}

	out := NewPolyMesh()
	remap := make([]int, len(m.Verts))
	for i := range remap {
		remap[i] = -1
	}
	vert := func(v int) int {
		if remap[v] < 0 {
			remap[v] = out.AddVert(m.Verts[v])
		}
		return remap[v]
	}
	out.Faces = make([]Face, 0, len(polys))
	var corners cornerPool
	for _, p := range polys {
		vs := corners.take(len(p.verts))
		for i, v := range p.verts {
			vs[i] = vert(v)
		}
		face := m.Faces[p.src]
		face.Verts = vs
		out.Faces = append(out.Faces, face)
	}
	if len(sharp) == 0 {
		return out
	}
	// Only edges that survive keep their crease.
	back := make([]int, len(out.Verts))
	for v, r := range remap {
		if r >= 0 {
			back[r] = v
		}
	}
	for _, f := range out.Faces {
		n := len(f.Verts)
		for i := range n {
			a, b := f.Verts[i], f.Verts[(i+1)%n]
			if wt := sharp[MakeEdgeKey(back[a], back[b])]; wt > 0 {
				out.SetEdgeSharp(a, b, wt)
			}
		}
	}
	return out
}

// weldCollapsed merges vertices CheckTopology would weld and drops the faces
// that collapse, such as slivers the boolean engine leaves where a cut grazes
// an edge, so later modifiers never see a face that is not there. It returns m
// itself when there is nothing to do.
func weldCollapsed(m *PolyMesh) *PolyMesh {
	canon := m.weldedVerts()
	if m.compact(canon) {
		return m
	}
	out := NewPolyMesh()
	remap := make([]int, len(m.Verts))
	for i := range remap {
		remap[i] = -1
	}
	vert := func(v int) int {
		c := canon[v]
		if remap[c] < 0 {
			remap[c] = out.AddVert(m.Verts[c])
		}
		return remap[c]
	}
	for _, f := range m.Faces {
		vs := make([]int, 0, len(f.Verts))
		for _, v := range f.Verts {
			vs = append(vs, vert(v))
		}
		vs = dedupRing(vs)
		if len(vs) < 3 {
			continue
		}
		fi := out.AddFace(vs, f.Tag, f.Smooth)
		out.Faces[fi].Material = f.Material
		out.Faces[fi].Surface = f.Surface
		out.Faces[fi].Twisted = f.Twisted
		out.Faces[fi].Origin = f.Origin
	}
	for k, w := range m.SharpEdges {
		if a, b := remap[canon[k.A]], remap[canon[k.B]]; a >= 0 && b >= 0 {
			out.SetEdgeSharp(a, b, w)
		}
	}
	return out
}

// compact reports whether m has no vertices canon, from weldedVerts, would merge, none out of the order its faces first use them in or unused, and no face that has too few corners or one twice in a row.
func (m *PolyMesh) compact(canon []int) bool {
	for v, c := range canon {
		if v != c {
			return false
		}
	}
	used := 0
	for i := range m.Faces {
		vs := m.Faces[i].Verts
		if len(vs) < 3 {
			return false
		}
		last := vs[len(vs)-1]
		for _, v := range vs {
			if v == last || v > used {
				return false
			}
			if v == used {
				used++
			}
			last = v
		}
	}
	return used == len(m.Verts)
}
