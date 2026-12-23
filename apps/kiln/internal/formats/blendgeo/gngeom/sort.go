package gngeom

import (
	"cmp"
	"errors"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// sortElements reorders the elements of one domain, as Blender 5.2 does: the selected elements, in their places, are refilled with themselves ordered by Group ID, then Sort Weight, then index, and the others keep their indices. Points, edges and faces are sorted in every mesh and point cloud, inside instances too; instances only at the top level.
func sortElements(x *gn.Exec) error {
	g, err := x.Geometry("Geometry")
	if err != nil {
		return err
	}
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	group, err := x.Field("Group ID", gn.TInt)
	if err != nil {
		return err
	}
	weight, err := x.Field("Sort Weight", gn.TFloat)
	if err != nil {
		return err
	}
	d := gn.Domain(x.Prop("custom1"))
	// order lists, for each element of domain d of c, the element it takes.
	order := func(c gn.Component) ([]int, error) {
		ctx := gn.NewContext(c, d)
		vs, err := evalAll(ctx, sel, group, weight)
		if err != nil {
			return nil, err
		}
		slots := chosen(vs[0], ctx.N)
		sorted := slices.Clone(slots)
		slices.SortStableFunc(sorted, func(a, b int) int {
			return cmp.Or(cmp.Compare(vs[1].Int(a), vs[1].Int(b)), cmp.Compare(vs[2].Float(a), vs[2].Float(b)))
		})
		out := make([]int, ctx.N)
		for i := range out {
			out[i] = i
		}
		for k, s := range slots {
			out[s] = sorted[k]
		}
		return out, nil
	}
	var out *gn.Geometry
	switch d {
	case gn.Instance:
		out = g
		if in := g.Instances; in != nil && len(in.Refs) > 0 {
			o, err := order(in)
			if err != nil {
				return err
			}
			ni := &gn.Instances{References: in.References, Refs: make([]int32, len(o))}
			for i, k := range o {
				ni.Refs[i] = in.Refs[k]
			}
			reorder(&ni.Attributes, in.Attributes, gn.Instance, o)
			out = g.Copy()
			out.Instances = ni
		}
	case gn.Point, gn.Edge, gn.Face:
		out, err = gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
			if g.Curves != nil && d == gn.Point {
				return nil, errors.New("sorting curve points is not evaluated yet")
			}
			if g.Mesh != nil && g.Mesh.Size(d) > 0 {
				o, err := order(g.Mesh)
				if err != nil {
					return nil, err
				}
				g = g.Replace(sortMesh(g.Mesh, d, o))
			}
			if g.Points != nil && d == gn.Point && g.Points.Size(gn.Point) > 0 {
				o, err := order(g.Points)
				if err != nil {
					return nil, err
				}
				pc := &gn.PointCloud{}
				reorder(&pc.Attributes, g.Points.Attributes, gn.Point, o)
				g = g.Copy()
				g.Points = pc
			}
			return g, nil
		})
		if err != nil {
			return err
		}
	default:
		return errors.New("sorting curves is not evaluated yet")
	}
	x.Set("Geometry", gn.GeometryValue(out))
	return nil
}

// sortMesh returns m with the elements of domain d in order o, each element i taking element o[i]; sorted faces take their corners with them.
func sortMesh(m *gn.Mesh, d gn.Domain, o []int) *gn.Mesh {
	out := &gn.Mesh{Src: m.Src, Edges: m.Edges, FaceOffsets: m.FaceOffsets, CornerVerts: m.CornerVerts, CornerEdges: gn.MeshCornerEdges(m)}
	moved := make([]int32, len(o))
	for i, k := range o {
		moved[k] = int32(i)
	}
	switch d {
	case gn.Point:
		out.Edges = make([][2]int32, len(m.Edges))
		for i, e := range m.Edges {
			out.Edges[i] = [2]int32{moved[e[0]], moved[e[1]]}
		}
		out.CornerVerts = make([]int32, len(m.CornerVerts))
		for c, v := range m.CornerVerts {
			out.CornerVerts[c] = moved[v]
		}
		reorder(&out.Attributes, m.Attributes, gn.Point, o)
	case gn.Edge:
		out.Edges = make([][2]int32, len(m.Edges))
		for i, k := range o {
			out.Edges[i] = m.Edges[k]
		}
		ce := out.CornerEdges
		out.CornerEdges = make([]int32, len(ce))
		for c, e := range ce {
			out.CornerEdges[c] = moved[e]
		}
		reorder(&out.Attributes, m.Attributes, gn.Edge, o)
	case gn.Face:
		ce := out.CornerEdges
		out.FaceOffsets = make([]int32, 0, len(m.FaceOffsets))
		out.CornerVerts = make([]int32, 0, len(m.CornerVerts))
		out.CornerEdges = make([]int32, 0, len(ce))
		corners := make([]int, 0, len(m.CornerVerts))
		for _, f := range o {
			out.FaceOffsets = append(out.FaceOffsets, int32(len(corners)))
			for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
				corners = append(corners, int(c))
				out.CornerVerts = append(out.CornerVerts, m.CornerVerts[c])
				out.CornerEdges = append(out.CornerEdges, ce[c])
			}
		}
		out.FaceOffsets = append(out.FaceOffsets, int32(len(corners)))
		var faces gn.Attributes
		reorder(&faces, m.Attributes, gn.Face, o)
		reorder(&out.Attributes, faces, gn.Corner, corners)
	}
	return out
}

// reorder sets dst to the attributes of src, those on domain d with element i taken from element o[i].
func reorder(dst *gn.Attributes, src gn.Attributes, d gn.Domain, o []int) {
	for _, a := range src.List {
		if a.Domain == d {
			data := gn.NewArray(a.Data.Type, len(o))
			for i, k := range o {
				data.Copy(i, a.Data, k)
			}
			a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: data}
		}
		dst.Set(a)
	}
}
