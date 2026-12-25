package gnmesh

import (
	"fmt"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// meshOp applies fn to the mesh of the node's Geometry input, and of every geometry its instances place, giving the result at its Geometry output; key names both sockets.
func meshOp(x *gn.Exec, key string, fn func(m *gn.Mesh) (*gn.Mesh, error)) error {
	g, err := x.Geometry(key)
	if err != nil {
		return err
	}
	out, err := gn.ModifyAll(g, func(g *gn.Geometry) (*gn.Geometry, error) {
		if g.Mesh == nil || g.Mesh.Verts() == 0 {
			return g, nil
		}
		m, err := fn(g.Mesh)
		if err != nil {
			return nil, err
		}
		return g.Replace(m), nil
	})
	if err != nil {
		return err
	}
	x.Set(key, gn.GeometryValue(out))
	return nil
}

// selected evaluates boolean field f on domain d of m.
func selected(m *gn.Mesh, d gn.Domain, f *gn.Field) ([]bool, error) {
	a, err := gn.NewContext(m, d).EvalFull(f)
	if err != nil {
		return nil, err
	}
	out := make([]bool, m.Size(d))
	for i := range out {
		out[i] = a.Bool(i)
	}
	return out, nil
}

// flipFaces reverses the winding of the selected faces, keeping each one's first corner first; the corners take their attributes with them.
func flipFaces(x *gn.Exec) error {
	sel, err := x.Field("Selection", gn.TBool)
	if err != nil {
		return err
	}
	return meshOp(x, "Mesh", func(m *gn.Mesh) (*gn.Mesh, error) {
		flip, err := selected(m, gn.Face, sel)
		if err != nil {
			return nil, err
		}
		ce := gn.MeshCornerEdges(m)
		order := make([]int, len(m.CornerVerts))
		for c := range order {
			order[c] = c
		}
		for f, on := range flip {
			if !on {
				continue
			}
			s, e := int(m.FaceOffsets[f]), int(m.FaceOffsets[f+1])
			for k := 1; k < e-s; k++ {
				order[s+k] = e - k
			}
		}
		out := remeshed(m, m.Edges, m.FaceOffsets, make([]int32, len(order)), make([]int32, len(order)))
		for f := range m.Faces() {
			s, e := int(m.FaceOffsets[f]), int(m.FaceOffsets[f+1])
			for c := s; c < e; c++ {
				out.CornerVerts[c] = m.CornerVerts[order[c]]
				next := c + 1
				if next == e {
					next = s
				}
				// The side from a corner to the next is, flipped, the side that ended at the next corner.
				if flip[f] {
					out.CornerEdges[c] = ce[order[next]]
				} else {
					out.CornerEdges[c] = ce[c]
				}
			}
		}
		for _, a := range m.List {
			if a.Domain == gn.Corner {
				a = &gn.Attribute{Name: a.Name, Domain: a.Domain, DataType: a.DataType, Data: permuted(a.Data.Expand(len(order)), order)}
			}
			out.Set(a)
		}
		return out, nil
	})
}

// remeshed returns a mesh of m's materials and other .blend data with the given topology and no attributes yet.
func remeshed(m *gn.Mesh, edges [][2]int32, faceOffsets, cornerVerts, cornerEdges []int32) *gn.Mesh {
	return &gn.Mesh{Src: m.Src, Edges: edges, FaceOffsets: faceOffsets, CornerVerts: cornerVerts, CornerEdges: cornerEdges}
}

// permuted returns a with element i taken from element order[i].
func permuted(a *gn.Array, order []int) *gn.Array {
	out := gn.NewArray(a.Type, len(order))
	for i, j := range order {
		out.Copy(i, a, j)
	}
	return out
}

// scaleElements scales the selected faces or edges about their centers. Selected elements sharing a vertex scale together, by the mean of their factors about the mean of their centers, and in Single Axis mode only along the mean of their axes, normalized.
func scaleElements(x *gn.Exec) error {
	d := gn.Domain(x.Prop("custom1"))
	if d != gn.Edge && d != gn.Face {
		return fmt.Errorf("it scales the elements of domain %d, which are neither faces nor edges", d)
	}
	mode, err := x.Single("Scale Mode", gn.TMenu)
	if err != nil {
		return err
	}
	axisMode := mode.Int(0) == 1
	fs, err := fields(x, []string{"Selection", "Scale", "Center", "Axis"}, []gn.Type{gn.TBool, gn.TFloat, gn.TVector, gn.TVector})
	if err != nil {
		return err
	}
	return meshOp(x, "Geometry", func(m *gn.Mesh) (*gn.Mesh, error) {
		ctx := gn.NewContext(m, d)
		vs := make([]*gn.Array, len(fs))
		for k, f := range fs {
			a, err := ctx.EvalFull(f)
			if err != nil {
				return nil, err
			}
			vs[k] = a
		}
		verts := elementVerts(m, d)
		parent := make([]int32, ctx.N)
		for i := range parent {
			parent[i] = int32(i)
		}
		root := func(i int32) int32 {
			for parent[i] != i {
				parent[i] = parent[parent[i]]
				i = parent[i]
			}
			return i
		}
		owner := make([]int32, m.Verts())
		for i := range owner {
			owner[i] = -1
		}
		for i := range ctx.N {
			if !vs[0].Bool(i) {
				continue
			}
			for _, v := range verts[i] {
				if owner[v] < 0 {
					owner[v] = int32(i)
				} else if a, b := root(owner[v]), root(int32(i)); a != b {
					parent[max(a, b)] = min(a, b)
				}
			}
		}
		type group struct {
			n            float64
			scale        float64
			center, axis [3]float64
		}
		groups := map[int32]*group{}
		for i := range ctx.N {
			if !vs[0].Bool(i) {
				continue
			}
			g := groups[root(int32(i))]
			if g == nil {
				g = &group{}
				groups[root(int32(i))] = g
			}
			g.n++
			g.scale += float64(vs[1].Float(i))
			c, a := vs[2].Vec(i), vs[3].Vec(i)
			g.center = add(g.center, [3]float64{float64(c.X), float64(c.Y), float64(c.Z)})
			g.axis = add(g.axis, [3]float64{float64(a.X), float64(a.Y), float64(a.Z)})
		}
		out := m.Copy()
		ps := positions(m)
		pos := m.Positions().Expand(m.Verts())
		np := gn.NewArray(gn.TVector, m.Verts())
		copy(np.F, pos.F)
		for v, o := range owner {
			if o < 0 {
				continue
			}
			g := groups[root(o)]
			s := g.scale / g.n
			c := [3]float64{g.center[0] / g.n, g.center[1] / g.n, g.center[2] / g.n}
			p := ps[v]
			rel := [3]float64{p[0] - c[0], p[1] - c[1], p[2] - c[2]}
			var q [3]float64
			if axisMode {
				ax := unit([3]float64{g.axis[0] / g.n, g.axis[1] / g.n, g.axis[2] / g.n})
				t := dot(rel, ax) * (s - 1)
				q = [3]float64{p[0] + ax[0]*t, p[1] + ax[1]*t, p[2] + ax[2]*t}
			} else {
				q = [3]float64{c[0] + rel[0]*s, c[1] + rel[1]*s, c[2] + rel[2]*s}
			}
			np.SetVec(v, gn.Vec3{X: float32(q[0]), Y: float32(q[1]), Z: float32(q[2])})
		}
		out.Set(&gn.Attribute{Name: "position", Domain: gn.Point, DataType: gn.DFloat3, Data: np})
		return out, nil
	})
}

// elementVerts lists the vertices of each element of domain d, faces or edges, of m.
func elementVerts(m *gn.Mesh, d gn.Domain) [][]int32 {
	if d == gn.Edge {
		out := make([][]int32, len(m.Edges))
		for e, ev := range m.Edges {
			out[e] = []int32{ev[0], ev[1]}
		}
		return out
	}
	out := make([][]int32, m.Faces())
	for f := range out {
		out[f] = m.CornerVerts[m.FaceOffsets[f]:m.FaceOffsets[f+1]]
	}
	return out
}

func add(a, b [3]float64) [3]float64 { return [3]float64{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
