package gnmesh

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The mesh measure inputs, each computed on its own domain and interpolated to the one it is evaluated on, except Vertex Neighbors, which reads 0 off the points.

// edgeAngle sets the angle between the normals of the two faces of each edge with two faces, 0 for other edges; the signed angle is positive only where the faces fold out.
func edgeAngle(x *gn.Exec) error {
	angles := func(signed bool) func(t *topo) *gn.Array {
		return func(t *topo) *gn.Array {
			m := t.m
			ps := positions(m)
			out := gn.NewArray(gn.TFloat, len(m.Edges))
			for e, cs := range t.edgeCorners {
				if len(cs) != 2 {
					continue
				}
				f1, f2 := t.cornerFace[cs[0]], t.cornerFace[cs[1]]
				n1, n2 := unit(newell(m, ps, int(f1))), unit(newell(m, ps, int(f2)))
				a := math.Acos(max(-1, min(1, dot(n1, n2))))
				if signed {
					// The second face's centre below the first face's plane folds out; level with it, as across a saddle's quads, or above it folds in.
					to := sub(centroid(m, ps, f2), centroid(m, ps, f1))
					if dot(n1, to) >= -1e-6*length(to) {
						a = -a
					}
				}
				out.F[e] = float32(a)
			}
			return out
		}
	}
	x.SetField("Unsigned Angle", onDomain(gn.TFloat, gn.Edge, angles(false)))
	x.SetField("Signed Angle", onDomain(gn.TFloat, gn.Edge, angles(true)))
	return nil
}

func centroid(m *gn.Mesh, ps [][3]float64, f int32) [3]float64 {
	var c [3]float64
	s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
	for k := s; k < e; k++ {
		p := ps[m.CornerVerts[k]]
		c[0], c[1], c[2] = c[0]+p[0], c[1]+p[1], c[2]+p[2]
	}
	n := float64(e - s)
	return [3]float64{c[0] / n, c[1] / n, c[2] / n}
}

func sub(a, b [3]float64) [3]float64 { return [3]float64{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }

func edgeNeighbors(x *gn.Exec) error {
	x.SetField("Face Count", onDomain(gn.TInt, gn.Edge, func(t *topo) *gn.Array { return ints(t.edgeFaces()) }))
	return nil
}

func edgeVertices(x *gn.Exec) error {
	for k, out := range []string{"Vertex Index 1", "Vertex Index 2"} {
		x.SetField(out, onDomain(gn.TInt, gn.Edge, func(t *topo) *gn.Array {
			a := gn.NewArray(gn.TInt, len(t.m.Edges))
			for e, ev := range t.m.Edges {
				a.I[e] = ev[k]
			}
			return a
		}))
	}
	for k, out := range []string{"Position 1", "Position 2"} {
		x.SetField(out, onDomain(gn.TVector, gn.Edge, func(t *topo) *gn.Array {
			p := t.m.Positions()
			a := gn.NewArray(gn.TVector, len(t.m.Edges))
			for e, ev := range t.m.Edges {
				a.SetVec(e, p.Vec(int(ev[k])))
			}
			return a
		}))
	}
	return nil
}

func faceArea(x *gn.Exec) error {
	x.SetField("Area", onDomain(gn.TFloat, gn.Face, func(t *topo) *gn.Array {
		ps := positions(t.m)
		a := gn.NewArray(gn.TFloat, t.m.Faces())
		for f := range a.F {
			a.F[f] = float32(length(newell(t.m, ps, f)) / 2)
		}
		return a
	}))
	return nil
}

// faceIsPlanar is true for triangles and for faces whose vertices' heights along the face normal span at most half the threshold, as Blender 5.2 tells planar faces.
func faceIsPlanar(x *gn.Exec) error {
	th, err := x.Field("Threshold", gn.TFloat)
	if err != nil {
		return err
	}
	x.SetField("Planar", gn.FromInput(gn.TBool, meshInput{t: gn.TBool, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		ths, err := c.On(gn.Face).Eval(th)
		if err != nil {
			return nil, err
		}
		m := t.m
		ps := positions(m)
		a := gn.NewArray(gn.TBool, m.Faces())
		for f := range a.B {
			s, e := m.FaceOffsets[f], m.FaceOffsets[f+1]
			if e-s <= 3 {
				a.B[f] = true
				continue
			}
			n := unit(newell(m, ps, f))
			lo, hi := math.Inf(1), math.Inf(-1)
			for k := s; k < e; k++ {
				d := dot(ps[m.CornerVerts[k]], n)
				lo, hi = min(lo, d), max(hi, d)
			}
			a.B[f] = 2*(hi-lo) <= float64(ths.Float(f))
		}
		if c.Domain == gn.Face {
			return a, nil
		}
		return m.Adapt(a, gn.Face, c.Domain)
	}}))
	return nil
}

// faceNeighbors sets each face's corner count and the number of other faces across its edges.
func faceNeighbors(x *gn.Exec) error {
	x.SetField("Vertex Count", onDomain(gn.TInt, gn.Face, func(t *topo) *gn.Array {
		a := gn.NewArray(gn.TInt, t.m.Faces())
		for f := range a.I {
			_, a.I[f] = t.faceCorners(int32(f))
		}
		return a
	}))
	x.SetField("Face Count", onDomain(gn.TInt, gn.Face, func(t *topo) *gn.Array {
		a := gn.NewArray(gn.TInt, t.m.Faces())
		for c, f := range t.cornerFace {
			a.I[f] += int32(len(t.edgeCorners[t.cornerEdges[c]]) - 1)
		}
		return a
	}))
	return nil
}

// vertexNeighbors sets each vertex's edge and face counts; other domains read 0.
func vertexNeighbors(x *gn.Exec) error {
	count := func(lists func(t *topo) [][]int32) *gn.Field {
		return gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
			if c.Domain != gn.Point {
				return gn.Zero(gn.TInt), nil
			}
			ls := lists(t)
			a := gn.NewArray(gn.TInt, len(ls))
			for v, l := range ls {
				a.I[v] = int32(len(l))
			}
			return a, nil
		}})
	}
	x.SetField("Vertex Count", count(func(t *topo) [][]int32 { return t.vertEdges }))
	x.SetField("Face Count", count(func(t *topo) [][]int32 { return t.vertCorners }))
	return nil
}

// islands numbers each vertex's island, the vertices its edges connect, in the order of each island's lowest vertex, and returns the island count.
func islands(t *topo) ([]int32, int32) {
	n := t.m.Verts()
	parent := make([]int32, n)
	for i := range parent {
		parent[i] = int32(i)
	}
	var find func(int32) int32
	find = func(v int32) int32 {
		for parent[v] != v {
			parent[v] = parent[parent[v]]
			v = parent[v]
		}
		return v
	}
	for _, e := range t.m.Edges {
		a, b := find(e[0]), find(e[1])
		if a != b {
			parent[max(a, b)] = min(a, b)
		}
	}
	id := make([]int32, n)
	next := int32(0)
	for v := range n {
		r := find(int32(v))
		if r == int32(v) {
			id[v] = next
			next++
		} else {
			id[v] = id[r]
		}
	}
	return id, next
}

func meshIsland(x *gn.Exec) error {
	x.SetField("Island Index", onDomain(gn.TInt, gn.Point, func(t *topo) *gn.Array {
		id, _ := islands(t)
		return ints(id)
	}))
	x.SetField("Island Count", gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(_ *gn.Context, t *topo) (*gn.Array, error) {
		_, n := islands(t)
		return gn.IntValue(n), nil
	}}))
	return nil
}
