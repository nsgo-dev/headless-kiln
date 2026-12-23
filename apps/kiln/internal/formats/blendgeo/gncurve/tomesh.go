package gncurve

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// curveToMesh turns the curves into a mesh: without a profile, a wire through each curve's evaluated points, closed for a cyclic curve, its point attributes interpolated to the vertices and its curve attributes given to its vertices.
func curveToMesh(x *gn.Exec) error {
	g, err := x.Geometry("Curve")
	if err != nil {
		return err
	}
	if x.Linked("Profile Curve") {
		return fmt.Errorf("a profile curve: %w", &gn.UnsupportedError{Node: x.Node})
	}
	out := &gn.Geometry{}
	if g.Curves != nil && g.Curves.Size(gn.Curve) > 0 {
		out.Mesh = wire(g.Curves)
	}
	x.Set("Mesh", gn.GeometryValue(out))
	return nil
}

// wire returns the mesh of the curves' evaluated points joined in order.
func wire(c *gn.Curves) *gn.Mesh {
	e := evaluate(c)
	v := newView(c)
	m := &gn.Mesh{Edges: [][2]int32{}, FaceOffsets: []int32{0}}
	for k := range v.curves() {
		lo, hi := e.offsets[k], e.offsets[k+1]
		for i := lo; i+1 < hi; i++ {
			m.Edges = append(m.Edges, [2]int32{i, i + 1})
		}
		if v.isCyclic(k) && hi-lo > 2 {
			m.Edges = append(m.Edges, [2]int32{hi - 1, lo})
		}
	}
	pos := gn.NewArray(gn.TVector, len(e.pos))
	for i, p := range e.pos {
		pos.SetVec(i, p.vec())
	}
	m.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: pos})
	points := c.Size(gn.Point)
	for _, a := range c.List {
		if _, builtin := gn.Builtin(c, a.Name); builtin {
			continue
		}
		switch a.Domain {
		case gn.Point:
			m.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: e.interpolate(a.Data, points)})
		case gn.Curve:
			data := gn.NewArray(a.Data.Type, len(e.pos))
			full := a.Data.Expand(v.curves())
			for k := range v.curves() {
				for i := e.offsets[k]; i < e.offsets[k+1]; i++ {
					data.Copy(int(i), full, k)
				}
			}
			m.Set(&gn.Attribute{Name: a.Name, Domain: gn.Point, DataType: a.DataType, Data: data})
		}
	}
	return m
}
