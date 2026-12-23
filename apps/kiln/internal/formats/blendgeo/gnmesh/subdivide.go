package gnmesh

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// subdivideMesh splits every face of the meshes, inside instances too, without smoothing. Level 1 is evaluated; Blender numbers higher levels as one finer grid per face rather than as repeated level 1 splits, which is not evaluated yet.
func subdivideMesh(x *gn.Exec) error {
	lv, err := x.Single("Level", gn.TInt)
	if err != nil {
		return err
	}
	switch level := lv.Int(0); {
	case level <= 0:
		g, err := x.Geometry("Mesh")
		if err != nil {
			return err
		}
		x.Set("Mesh", gn.GeometryValue(g))
		return nil
	case level > 1:
		return fmt.Errorf("subdivision level %d is not evaluated yet, only level 1", level)
	}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) { return subdivideOnce(m), nil })
}

// subdivideOnce splits each edge of m at its middle and each face into a quad per corner, about its center, as Blender 5.2's Subdivide Mesh numbers them. The vertices are m's, then the edges' middles in edge order, then the faces' centers in face order. The edges are each edge's two halves, from its first vertex, in edge order, then for each face, corner by corner, the edge from the middle of the corner's side to the center. Each face becomes, corner by corner, the quad of the corner's vertex, its side's middle, the center and the previous side's middle; a quad's quads start from where its corner sat in it. Points and corners take the mean of what they lie between, a boolean being true when any is; edge halves and faces keep their edge's and face's values, and the inner edges are zero.
func subdivideOnce(m *gn.Mesh) *gn.Mesh {
	nv, ne, nf := int32(m.Verts()), int32(len(m.Edges)), int32(m.Faces())
	ce := gn.MeshCornerEdges(m)
	mid := func(e int32) int32 { return nv + e }
	center := func(f int32) int32 { return nv + ne + f }
	pointGroups := make([][]int32, 0, nv+ne+nf)
	for v := range nv {
		pointGroups = append(pointGroups, []int32{v})
	}
	for _, e := range m.Edges {
		pointGroups = append(pointGroups, []int32{e[0], e[1]})
	}
	edges := make([][2]int32, 0, 2*int(ne)+len(m.CornerVerts))
	edgeSrc := make([]int32, 0, cap(edges))
	for i, e := range m.Edges {
		edges = append(edges, [2]int32{e[0], mid(int32(i))}, [2]int32{mid(int32(i)), e[1]})
		edgeSrc = append(edgeSrc, int32(i), int32(i))
	}
	var offsets, cornerVerts []int32
	var faceSrc []int
	var cornerGroups [][]int32
	for f := range nf {
		s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
		n := e - s
		pointGroups = append(pointGroups, m.CornerVerts[s:e])
		all := make([]int32, 0, n)
		for c := s; c < e; c++ {
			all = append(all, c)
			edges = append(edges, [2]int32{mid(ce[c]), center(f)})
			edgeSrc = append(edgeSrc, -1)
		}
		for k := range n {
			c, prev, next := s+k, s+(k+n-1)%n, s+(k+1)%n
			verts := [4]int32{m.CornerVerts[c], mid(ce[c]), center(f), mid(ce[prev])}
			groups := [4][]int32{{c}, {c, next}, all, {prev, c}}
			rot := int32(0)
			if n == 4 {
				rot = k
			}
			offsets = append(offsets, int32(len(cornerVerts)))
			faceSrc = append(faceSrc, int(f))
			for j := range int32(4) {
				q := (j - rot + 4) % 4
				cornerVerts = append(cornerVerts, verts[q])
				cornerGroups = append(cornerGroups, groups[q])
			}
		}
	}
	offsets = append(offsets, int32(len(cornerVerts)))
	byVerts := make(map[[2]int32]int32, len(edges))
	for i, e := range edges {
		byVerts[[2]int32{min(e[0], e[1]), max(e[0], e[1])}] = int32(i)
	}
	cornerEdges := make([]int32, len(cornerVerts))
	for f := range len(offsets) - 1 {
		s, e := offsets[f], offsets[f+1]
		for c := s; c < e; c++ {
			next := c + 1
			if next == e {
				next = s
			}
			a, b := cornerVerts[c], cornerVerts[next]
			cornerEdges[c] = byVerts[[2]int32{min(a, b), max(a, b)}]
		}
	}
	out := remeshed(m, edges, offsets, cornerVerts, cornerEdges)
	for _, a := range m.List {
		switch a.Domain {
		case gn.Point:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: gn.MixGroups(a.Data.Expand(int(nv)), pointGroups, false)}
		case gn.Edge:
			data := gn.NewArray(a.Data.Type, len(edges))
			for i, src := range edgeSrc {
				if src >= 0 {
					data.Copy(i, a.Data, int(src))
				}
			}
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data}
		case gn.Face:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(int(nf)), faceSrc)}
		case gn.Corner:
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: gn.MixGroups(a.Data.Expand(len(m.CornerVerts)), cornerGroups, false)}
		}
		out.Set(a)
	}
	return out
}
