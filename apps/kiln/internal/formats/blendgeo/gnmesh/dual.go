package gnmesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// dualMesh makes the dual of the meshes, inside instances too.
func dualMesh(x *gn.Exec) error {
	kv, err := x.Single("Keep Boundaries", gn.TBool)
	if err != nil {
		return err
	}
	keep := kv.Bool(0)
	g, err := x.Geometry("Mesh")
	if err != nil {
		return err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		if g.Mesh == nil || g.Mesh.Verts() == 0 {
			return g, nil
		}
		c := *g
		c.Mesh = dual(g.Mesh, keep)
		return &c, nil
	})
	if err != nil {
		return err
	}
	x.Set("Dual Mesh", gn.GeometryValue(out))
	return nil
}

// fan is the faces around a vertex, each given by its corner at the vertex, in the order walking across each corner's previous side reaches them; in and out are, for a vertex on the boundary, the boundary edges the walk ends on and starts from, else -1.
type fan struct {
	corners []int32
	in, out int32
}

// vertexFans walks the faces around each vertex of m whose faces make one fan with at most two boundary edges between them; ok is false for the others: loose vertices, those with only loose edges, and non-manifold ones. An inner vertex's walk starts at its lowest face, a boundary vertex's at the face whose next side is on the boundary.
func vertexFans(m *gn.Mesh) ([]fan, []bool) {
	ce := gn.MeshCornerEdges(m)
	ec := edgeCorners(m)
	vc := make([][]int32, m.Verts())
	for c, v := range m.CornerVerts {
		vc[v] = append(vc[v], int32(c))
	}
	ve := vertEdges(m)
	fans := make([]fan, m.Verts())
	ok := make([]bool, m.Verts())
	for v, cs := range vc {
		if len(cs) == 0 {
			continue
		}
		var boundary []int32
		manifold := true
		for _, e := range ve[v] {
			switch len(ec[e]) {
			case 0:
			case 1:
				boundary = append(boundary, e)
			case 2:
			default:
				manifold = false
			}
		}
		if !manifold || len(boundary) != 0 && len(boundary) != 2 {
			continue
		}
		start := cs[0]
		f := fan{in: -1, out: -1}
		if len(boundary) == 2 {
			found := false
			for _, c := range cs {
				if len(ec[ce[c]]) == 1 {
					start, found = c, true
					break
				}
			}
			if !found {
				continue
			}
			f.out = ce[start]
		}
		c := start
		for {
			f.corners = append(f.corners, c)
			side := ce[prevCorner(m, c)]
			if len(ec[side]) == 1 {
				f.in = side
				break
			}
			var next int32 = -1
			for _, o := range ec[side] {
				if faceOf(m, o) != faceOf(m, c) {
					// o is the corner whose side runs along the shared edge; the corner at v is o itself when it sits at v, else the one after.
					if m.CornerVerts[o] == int32(v) {
						next = o
					} else {
						next = nextCorner(m, o)
					}
				}
			}
			if next < 0 || next == start {
				break
			}
			c = next
		}
		if len(f.corners) != len(cs) || (len(boundary) == 2) != (f.in >= 0) {
			continue
		}
		fans[v], ok[v] = f, true
	}
	return fans, ok
}

// dual is m's dual, as Blender 5.2's Dual Mesh makes it: a vertex at each face's centre, in face order, and a face around each inner vertex, in vertex order, its corners at the faces around it in the order vertexFans walks them. With keep set, the boundary is kept: a vertex at the middle of each boundary edge, in edge order, then a vertex at each boundary vertex that has a fan, in vertex order, which close the boundary vertices' faces. The edges are the faces' sides, in the order the faces first name them. Attributes swap the point and face domains: a face's centre takes its face's values and a vertex's face its vertex's; an edge middle takes its edge's face's, and a boundary vertex the last face of its fan's; edges take the edge they cross or lie on, and corners the corner of the face they sit in at the vertex, the boundary ones the fan's first face's but the one at the middle the walk ends on, which takes the last face's. The material indices are dropped, and every face is flat shaded whatever the input's sharp_face.
func dual(m *gn.Mesh, keep bool) *gn.Mesh {
	ps := m.Positions()
	ec := edgeCorners(m)
	fans, ok := vertexFans(m)
	nf := m.Faces()
	var pos []gn.Vec3
	var pointSrc [][]int32
	for f := range nf {
		var s gn.Vec3
		vs := m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
		for _, v := range vs {
			s = addv(s, ps.Vec(int(v)))
		}
		k := float32(len(vs))
		pos = append(pos, gn.Vec3{X: s.X / k, Y: s.Y / k, Z: s.Z / k})
		pointSrc = append(pointSrc, []int32{int32(f)})
	}
	mid := map[int32]int32{}
	at := map[int32]int32{}
	if keep {
		for e, cs := range ec {
			if len(cs) == 1 {
				a, b := ps.Vec(int(m.Edges[e][0])), ps.Vec(int(m.Edges[e][1]))
				mid[int32(e)] = int32(len(pos))
				pos = append(pos, gn.Vec3{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2, Z: (a.Z + b.Z) / 2})
				pointSrc = append(pointSrc, []int32{int32(faceOf(m, cs[0]))})
			}
		}
		for v, f := range fans {
			if ok[v] && f.in >= 0 {
				at[int32(v)] = int32(len(pos))
				pos = append(pos, ps.Vec(v))
				last := f.corners[len(f.corners)-1]
				pointSrc = append(pointSrc, []int32{int32(faceOf(m, last))})
			}
		}
	}
	var edges [][2]int32
	var edgeSrc [][]int32
	edgeOf := map[[2]int32]int32{}
	var offsets, cverts, cedges []int32
	var faceSrc, cornerSrc [][]int32
	for v, f := range fans {
		if !ok[v] || f.in >= 0 && !keep {
			continue
		}
		var verts, corner, side []int32
		for i, c := range f.corners {
			verts = append(verts, int32(faceOf(m, c)))
			corner = append(corner, c)
			if i+1 < len(f.corners) || f.in < 0 {
				side = append(side, gn.MeshCornerEdges(m)[prevCorner(m, c)])
			}
		}
		if f.in >= 0 {
			first, last := f.corners[0], f.corners[len(f.corners)-1]
			verts = append(verts, mid[f.in], at[int32(v)], mid[f.out])
			corner = append(corner, last, first, first)
			side = append(side, f.in, f.in, f.out, f.out)
		}
		offsets = append(offsets, int32(len(cverts)))
		faceSrc = append(faceSrc, []int32{int32(v)})
		for i, a := range verts {
			b := verts[(i+1)%len(verts)]
			key := [2]int32{min(a, b), max(a, b)}
			e, seen := edgeOf[key]
			if !seen {
				e = int32(len(edges))
				edgeOf[key] = e
				edges = append(edges, [2]int32{a, b})
				edgeSrc = append(edgeSrc, []int32{side[i]})
			}
			cverts = append(cverts, a)
			cedges = append(cedges, e)
			cornerSrc = append(cornerSrc, []int32{corner[i]})
		}
	}
	offsets = append(offsets, int32(len(cverts)))
	out := remeshed(m, edges, offsets, cverts, cedges)
	swap := map[gn.Domain]struct {
		d      gn.Domain
		groups [][]int32
	}{gn.Face: {gn.Point, pointSrc}, gn.Point: {gn.Face, faceSrc}, gn.Edge: {gn.Edge, edgeSrc}, gn.Corner: {gn.Corner, cornerSrc}}
	for _, a := range m.List {
		s, found := swap[a.Domain]
		if !found || a.Name == "sharp_face" || a.Name == "material_index" {
			continue
		}
		var data *gn.Array
		if a.Name == "position" {
			data = gn.NewArray(a.Data.Type, len(pos))
			for i, p := range pos {
				data.SetVec(i, p)
			}
			s.d = gn.Point
		} else {
			data = gn.MixGroups(a.Data.Expand(m.Size(a.Domain)), s.groups, false)
		}
		out.Set(&gn.Attribute{Name: a.Name, Domain: s.d, DataType: a.DataType, Data: data})
	}
	sharp := gn.NewArray(gn.TBool, out.Faces())
	for f := range out.Faces() {
		sharp.SetBool(f, true)
	}
	out.Set(&gn.Attribute{Name: "sharp_face", Domain: gn.Face, DataType: gn.DBool, Data: sharp})
	return out
}
