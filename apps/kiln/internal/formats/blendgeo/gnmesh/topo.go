package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// topo is a mesh's adjacency: the corners and edges at each vertex, the corners along each edge and the face of each corner, each list in index order.
type topo struct {
	m           *gn.Mesh
	vertCorners [][]int32
	vertEdges   [][]int32
	edgeCorners [][]int32
	cornerFace  []int32
	cornerEdges []int32
}

func newTopo(m *gn.Mesh) *topo {
	t := &topo{m: m, vertCorners: make([][]int32, m.Verts()), vertEdges: make([][]int32, m.Verts()), edgeCorners: make([][]int32, len(m.Edges)), cornerFace: make([]int32, len(m.CornerVerts)), cornerEdges: gn.MeshCornerEdges(m)}
	for e, ev := range m.Edges {
		t.vertEdges[ev[0]] = append(t.vertEdges[ev[0]], int32(e))
		t.vertEdges[ev[1]] = append(t.vertEdges[ev[1]], int32(e))
	}
	for c, v := range m.CornerVerts {
		t.vertCorners[v] = append(t.vertCorners[v], int32(c))
		e := t.cornerEdges[c]
		t.edgeCorners[e] = append(t.edgeCorners[e], int32(c))
	}
	for f := range m.Faces() {
		for c := m.FaceOffsets[f]; c < m.FaceOffsets[f+1]; c++ {
			t.cornerFace[c] = int32(f)
		}
	}
	return t
}

// faceCorners returns the first corner and the corner count of face f.
func (t *topo) faceCorners(f int32) (int32, int32) {
	return t.m.FaceOffsets[f], t.m.FaceOffsets[f+1] - t.m.FaceOffsets[f]
}

// edgeFaces is the number of faces each edge borders.
func (t *topo) edgeFaces() []int32 {
	out := make([]int32, len(t.edgeCorners))
	for e, cs := range t.edgeCorners {
		out[e] = int32(len(cs))
	}
	return out
}

// positions returns the vertex positions in float64.
func positions(m *gn.Mesh) [][3]float64 {
	p := m.Positions()
	out := make([][3]float64, p.Len())
	for i := range out {
		v := p.Vec(i)
		out[i] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
	}
	return out
}

// newell returns face f's normal by Newell's method, twice the area long.
func newell(m *gn.Mesh, ps [][3]float64, f int) [3]float64 {
	var n [3]float64
	s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
	for c := s; c < e; c++ {
		d := c + 1
		if d == e {
			d = s
		}
		a, b := ps[m.CornerVerts[c]], ps[m.CornerVerts[d]]
		n[0] += (a[1] - b[1]) * (a[2] + b[2])
		n[1] += (a[2] - b[2]) * (a[0] + b[0])
		n[2] += (a[0] - b[0]) * (a[1] + b[1])
	}
	return n
}

func dot(a, b [3]float64) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func length(a [3]float64) float64 { return math.Sqrt(dot(a, a)) }

func unit(a [3]float64) [3]float64 {
	l := length(a)
	if l == 0 {
		return a
	}
	return [3]float64{a[0] / l, a[1] / l, a[2] / l}
}

// meshInput is a field input computed from the mesh it is evaluated on; elements of other components read the type's zero value.
type meshInput struct {
	t  gn.Type
	fn func(c *gn.Context, t *topo) (*gn.Array, error)
}

func (in meshInput) Eval(c *gn.Context) (*gn.Array, error) {
	m, ok := c.Comp.(*gn.Mesh)
	if !ok {
		return gn.Zero(in.t), nil
	}
	return in.fn(c, newTopo(m))
}

// onDomain is a meshInput whose values fn computes on domain d, interpolated to the context's domain.
func onDomain(t gn.Type, d gn.Domain, fn func(t *topo) *gn.Array) *gn.Field {
	return gn.FromInput(t, meshInput{t: t, fn: func(c *gn.Context, tp *topo) (*gn.Array, error) {
		a := fn(tp)
		if c.Domain == d {
			return a, nil
		}
		return tp.m.Adapt(a, d, c.Domain)
	}})
}

// ints returns an int array of vs.
func ints(vs []int32) *gn.Array {
	a := gn.NewArray(gn.TInt, len(vs))
	copy(a.I, vs)
	return a
}

// wrap is i modulo n, in [0, n).
func wrap(i, n int32) int32 {
	i %= n
	if i < 0 {
		i += n
	}
	return i
}
