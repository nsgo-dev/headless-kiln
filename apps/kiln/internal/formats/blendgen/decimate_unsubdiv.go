package blendgen

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blend"
)

// Un-Subdivide decimation, written from the Blender manual (Modeling > Modifiers > Generate > Decimate) and from the meshes Blender evaluates for the fixtures, without reference to Blender's source code.

// unsubdivide runs iterations passes of Un-Subdivide, stopping early when a pass removes nothing.
func unsubdivide(m *blend.Mesh, iterations int) *blend.Mesh {
	for range iterations {
		next, ok := unsubdivideOnce(m)
		if !ok {
			break
		}
		m = next
	}
	return m
}

// unsubdivideOnce removes every other vertex of the mesh's grids of quads. The vertices are split in two by their place in the quads, the corners of a quad's diagonal alike and those of its sides different, starting in each part from its first vertex on three or four edges and at least two quads, whose half stays; a vertex of the other half goes when it is on four edges inside the mesh, or three on its boundary, no face of it has more than four corners and no neighbour goes. The faces around a vertex that goes become one face through its neighbours, and a quad around it whose opposite corner stays leaves the triangle across it.
func unsubdivideOnce(m *blend.Mesh) (*blend.Mesh, bool) {
	nv := len(m.Positions)
	nf := m.Faces()
	adj := make([][]int32, nv)
	vertFaces := make([][]int32, nv)
	edgeUse := map[[2]int32]int{}
	addAdj := func(a, b int32) {
		if !slices.Contains(adj[a], b) {
			adj[a] = append(adj[a], b)
		}
	}
	for f := range nf {
		a, b := m.Face(f)
		for c := a; c < b; c++ {
			u, w := m.CornerVerts[c], m.CornerVerts[a+(c-a+1)%(b-a)]
			addAdj(u, w)
			addAdj(w, u)
			vertFaces[u] = append(vertFaces[u], int32(f))
			edgeUse[blend.EdgeKey(u, w)]++
		}
	}
	face := func(f int32) []int32 {
		a, b := m.Face(int(f))
		return m.CornerVerts[a:b]
	}
	quads := make([][]int32, nv)
	for v := range nv {
		for _, f := range vertFaces[v] {
			if len(face(f)) == 4 {
				quads[v] = append(quads[v], f)
			}
		}
	}
	// Two halves from the seed, spread across quads only.
	half := make([]int8, nv)
	for v := range half {
		half[v] = -1
	}
	for s := range nv {
		if half[s] >= 0 || len(adj[s]) != 3 && len(adj[s]) != 4 || len(quads[s]) < 2 {
			continue
		}
		half[s] = 0
		queue := []int32{int32(s)}
		for len(queue) > 0 {
			u := queue[0]
			queue = queue[1:]
			for _, f := range quads[u] {
				q := face(f)
				i := slices.Index(q, u)
				for k, flip := range [3]int8{1, 0, 1} {
					w := q[(i+k+1)%4]
					if half[w] < 0 {
						half[w] = half[u] ^ flip
						queue = append(queue, w)
					}
				}
			}
		}
	}
	boundary := func(v int) bool {
		for _, w := range adj[v] {
			if edgeUse[blend.EdgeKey(int32(v), w)] == 1 {
				return true
			}
		}
		return false
	}
	gone := make([]bool, nv)
	var removed []int32
	for v := range nv {
		if half[v] != 1 {
			continue
		}
		big := false
		for _, f := range vertFaces[v] {
			big = big || len(face(f)) > 4
		}
		val, b := len(adj[v]), boundary(v)
		if big || !(val == 4 && !b || val == 3 && b) {
			continue
		}
		free := true
		for _, w := range adj[v] {
			free = free && !gone[w]
		}
		if free {
			gone[v] = true
			removed = append(removed, int32(v))
		}
	}
	if len(removed) == 0 {
		return m, false
	}
	remap := make([]int32, nv)
	var verts []int32
	for v := range nv {
		remap[v] = -1
		if !gone[v] {
			remap[v] = int32(len(verts))
			verts = append(verts, int32(v))
		}
	}
	out := blend.Derived{Verts: verts, FaceOffsets: []int32{0}}
	emit := func(vs, cs []int32, src int32) {
		for i, v := range vs {
			out.CornerVerts = append(out.CornerVerts, remap[v])
			out.CornerSource = append(out.CornerSource, cs[i])
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(out.CornerVerts)))
		out.FaceSource = append(out.FaceSource, src)
	}
	touched := make([]bool, nf)
	for _, v := range removed {
		// Each face around v gives the corner after v, leading to the corner before it.
		next := map[int32]int32{}
		corner := map[int32]int32{}
		var firsts []int32
		for _, f := range vertFaces[v] {
			touched[f] = true
			a, b := m.Face(int(f))
			n := int32(b - a)
			i := int32(slices.Index(m.CornerVerts[a:b], v))
			after, before := int32(a)+(i+1)%n, int32(a)+(i+n-1)%n
			next[m.CornerVerts[after]] = m.CornerVerts[before]
			corner[m.CornerVerts[after]] = after
			if _, ok := corner[m.CornerVerts[before]]; !ok {
				corner[m.CornerVerts[before]] = before
			}
			firsts = append(firsts, m.CornerVerts[after])
		}
		start := firsts[0]
		for _, u := range firsts {
			inner := false
			for _, w := range next {
				inner = inner || w == u
			}
			if !inner {
				start = u
				break
			}
		}
		ring, cs := []int32{start}, []int32{corner[start]}
		for c := start; ; {
			w, ok := next[c]
			if !ok || w == start {
				break
			}
			ring, cs = append(ring, w), append(cs, corner[w])
			c = w
		}
		emit(ring, cs, vertFaces[v][0])
	}
	for f := range nf {
		if !touched[f] {
			a, b := m.Face(f)
			cs := make([]int32, b-a)
			for i := range cs {
				cs[i] = int32(a + i)
			}
			emit(m.CornerVerts[a:b], cs, int32(f))
		}
	}
	for f := range nf {
		a, b := m.Face(f)
		if !touched[f] || b-a != 4 {
			continue
		}
		n := 0
		at := 0
		for i := range 4 {
			if gone[m.CornerVerts[a+i]] {
				n++
				at = i
			}
		}
		if n == 1 {
			vs := make([]int32, 3)
			cs := make([]int32, 3)
			for k := range 3 {
				c := a + (at+k+1)%4
				vs[k], cs[k] = m.CornerVerts[c], int32(c)
			}
			emit(vs, cs, int32(f))
		}
	}
	// The edges left are those between vertices that stay, in the mesh's order, and the new ones across the quads.
	seen := map[[2]int32]bool{}
	for i, e := range meshEdges(m.CornerVerts, m.FaceOffsets, m.Edges) {
		if !gone[e[0]] && !gone[e[1]] {
			seen[blend.EdgeKey(e[0], e[1])] = true
			out.Edges = append(out.Edges, [2]int32{remap[e[0]], remap[e[1]]})
			out.EdgeSource = append(out.EdgeSource, int32(i))
		}
	}
	for f := range len(out.FaceOffsets) - 1 {
		a, b := out.FaceOffsets[f], out.FaceOffsets[f+1]
		for c := a; c < b; c++ {
			u, w := verts[out.CornerVerts[c]], verts[out.CornerVerts[a+(c-a+1)%(b-a)]]
			if k := blend.EdgeKey(u, w); !seen[k] {
				seen[k] = true
				out.Edges = append(out.Edges, [2]int32{remap[u], remap[w]})
				out.EdgeSource = append(out.EdgeSource, -1)
			}
		}
	}
	return m.Derive(out), true
}
