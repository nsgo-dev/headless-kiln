package gnmesh

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// splitEdges splits the mesh along its selected edges.
func splitEdges(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		split, err := selected(m, gn.Edge, sel)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(split, true) {
			return m, nil
		}
		return splitMesh(m, split), nil
	})
}

// splitMesh splits m along the edges split marks, as Blender 5.2 does.
//
// Around each vertex with a split edge, the corners joined through edges that are not split form fans, in order of their first corner, and each split edge without faces stands alone. The last fan keeps the vertex, with the unsplit loose edges; with no fan those edges keep it, or with none of them either the last split loose edge does. Every other fan, then every other split loose edge, gets a new copy of the vertex, the copies numbered after the old vertices in vertex order.
//
// A split edge keeps its index for its first face and is copied, after the old edges in edge order, for each other face along it. Every edge of a face is then rewritten as its lower vertex first; loose edges keep their direction.
func splitMesh(m *gn.Mesh, split []bool) *gn.Mesh {
	t := newTopo(m)
	nv := int32(m.Verts())
	cornerVert := slices.Clone(m.CornerVerts)
	edgeVerts := slices.Clone(m.Edges)
	var vertSrc []int32
	prev := func(c int32) int32 {
		f := t.cornerFace[c]
		if c == m.FaceOffsets[f] {
			return m.FaceOffsets[f+1] - 1
		}
		return c - 1
	}
	for v := range nv {
		touched := false
		for _, e := range t.vertEdges[v] {
			touched = touched || split[e]
		}
		if !touched {
			continue
		}
		corners := t.vertCorners[v]
		parent := make([]int, len(corners))
		for i := range parent {
			parent[i] = i
		}
		root := func(i int) int {
			for parent[i] != i {
				i = parent[i]
			}
			return i
		}
		through := map[int32]int{}
		for i, c := range corners {
			for _, e := range [2]int32{t.cornerEdges[c], t.cornerEdges[prev(c)]} {
				if split[e] {
					continue
				}
				if j, ok := through[e]; ok {
					if a, b := root(i), root(j); a != b {
						parent[max(a, b)] = min(a, b)
					}
				} else {
					through[e] = i
				}
			}
		}
		var fans [][]int32
		fanOf := map[int]int{}
		for i, c := range corners {
			r := root(i)
			k, ok := fanOf[r]
			if !ok {
				k = len(fans)
				fanOf[r] = k
				fans = append(fans, nil)
			}
			fans[k] = append(fans[k], c)
		}
		var loose []int32
		keptLoose := false
		for _, e := range t.vertEdges[v] {
			if len(t.edgeCorners[e]) > 0 {
				continue
			}
			if split[e] {
				loose = append(loose, e)
			} else {
				keptLoose = true
			}
		}
		switch {
		case len(fans) > 0:
			fans = fans[:len(fans)-1]
		case !keptLoose && len(loose) > 0:
			loose = loose[:len(loose)-1]
		}
		for _, fan := range fans {
			nw := nv + int32(len(vertSrc))
			vertSrc = append(vertSrc, v)
			for _, c := range fan {
				cornerVert[c] = nw
			}
		}
		for _, e := range loose {
			nw := nv + int32(len(vertSrc))
			vertSrc = append(vertSrc, v)
			for k := range 2 {
				if edgeVerts[e][k] == v {
					edgeVerts[e][k] = nw
				}
			}
		}
	}
	cornerEdge := slices.Clone(t.cornerEdges)
	var edgeSrc []int32
	for e := range edgeVerts {
		if !split[e] {
			continue
		}
		for _, c := range t.edgeCorners[e][min(1, len(t.edgeCorners[e])):] {
			cornerEdge[c] = int32(len(edgeVerts) + len(edgeSrc))
			edgeSrc = append(edgeSrc, int32(e))
		}
	}
	edges := append(edgeVerts, make([][2]int32, len(edgeSrc))...)
	for f := range m.Faces() {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for c := s; c < e; c++ {
			next := c + 1
			if next == e {
				next = s
			}
			a, b := cornerVert[c], cornerVert[next]
			edges[cornerEdge[c]] = [2]int32{min(a, b), max(a, b)}
		}
	}
	out := remeshed(m, edges, m.FaceOffsets, cornerVert, cornerEdge)
	vs, es := identity(int(nv), vertSrc), identity(len(m.Edges), edgeSrc)
	for _, a := range m.List {
		switch a.Domain {
		case gn.Point:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(int(nv)), vs)}
		case gn.Edge:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(len(m.Edges)), es)}
		}
		out.Set(a)
	}
	return out
}

// identity lists 0 to n-1 and then extra.
func identity(n int, extra []int32) []int {
	out := make([]int, n, n+len(extra))
	for i := range out {
		out[i] = i
	}
	for _, j := range extra {
		out = append(out, int(j))
	}
	return out
}
