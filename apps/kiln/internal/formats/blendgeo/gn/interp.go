package gn

import "fmt"

// Domain interpolation on meshes, as Blender adapts an attribute read on another domain than its own: a corner takes its vertex's or its face's value, and every other element mixes the values of the elements around it (MixGroups). Written from the Blender manual (Geometry Nodes > Fields and Attributes) and from the values Blender evaluates for testdata/func/core_b52.blend, without reference to Blender's source.

// meshTopo is the adjacency domain interpolation reads, built once per mesh.
type meshTopo struct {
	cornerFace []int32
	// vertEdges, vertFaces and vertCorners list each vertex's edges, faces and corners; edgeFaces each edge's faces and edgeCorners the corners at the two ends of the edge in each of its faces.
	vertEdges, vertFaces, vertCorners [][]int32
	edgeFaces, edgeCorners            [][]int32
	// faceVerts, faceEdges and faceCorners list each face's vertices, edges and corners in order, cornerEdges each corner's edge and the edge before it.
	faceVerts, faceEdges, faceCorners [][]int32
	cornerEdges                       [][]int32
}

// EnsureCornerEdges fills CornerEdges from the edges when the mesh has none: each corner's edge runs from its vertex to the next corner's.
func (m *Mesh) EnsureCornerEdges() error {
	if len(m.CornerEdges) == len(m.CornerVerts) {
		return nil
	}
	index := make(map[[2]int32]int32, len(m.Edges))
	for e, ev := range m.Edges {
		index[edgeKey(ev[0], ev[1])] = int32(e)
	}
	ce := make([]int32, len(m.CornerVerts))
	for f := range m.Faces() {
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for c := a; c < b; c++ {
			next := c + 1
			if next == b {
				next = a
			}
			e, ok := index[edgeKey(m.CornerVerts[c], m.CornerVerts[next])]
			if !ok {
				return fmt.Errorf("face %d has no edge from vertex %d to %d", f, m.CornerVerts[c], m.CornerVerts[next])
			}
			ce[c] = e
		}
	}
	m.CornerEdges = ce
	return nil
}

func edgeKey(a, b int32) [2]int32 {
	if a > b {
		a, b = b, a
	}
	return [2]int32{a, b}
}

func (m *Mesh) topology() (*meshTopo, error) {
	if m.topo != nil {
		return m.topo, nil
	}
	if err := m.EnsureCornerEdges(); err != nil {
		return nil, err
	}
	nv, ne, nf := m.Verts(), len(m.Edges), m.Faces()
	t := &meshTopo{
		cornerFace: make([]int32, len(m.CornerVerts)),
		vertEdges:  make([][]int32, nv), vertFaces: make([][]int32, nv), vertCorners: make([][]int32, nv),
		edgeFaces: make([][]int32, ne), edgeCorners: make([][]int32, ne),
		faceVerts: make([][]int32, nf), faceEdges: make([][]int32, nf), faceCorners: make([][]int32, nf),
		cornerEdges: make([][]int32, len(m.CornerVerts)),
	}
	for e, ev := range m.Edges {
		t.vertEdges[ev[0]] = append(t.vertEdges[ev[0]], int32(e))
		t.vertEdges[ev[1]] = append(t.vertEdges[ev[1]], int32(e))
	}
	for f := range nf {
		a, b := m.FaceOffsets[f], m.FaceOffsets[f+1]
		for c := a; c < b; c++ {
			v, e := m.CornerVerts[c], m.CornerEdges[c]
			prev := c - 1
			if c == a {
				prev = b - 1
			}
			next := c + 1
			if next == b {
				next = a
			}
			t.cornerFace[c] = int32(f)
			t.vertFaces[v] = append(t.vertFaces[v], int32(f))
			t.vertCorners[v] = append(t.vertCorners[v], c)
			t.edgeFaces[e] = append(t.edgeFaces[e], int32(f))
			t.edgeCorners[e] = append(t.edgeCorners[e], c, next)
			t.faceVerts[f] = append(t.faceVerts[f], v)
			t.faceEdges[f] = append(t.faceEdges[f], e)
			t.faceCorners[f] = append(t.faceCorners[f], c)
			t.cornerEdges[c] = []int32{e, m.CornerEdges[prev]}
		}
	}
	m.topo = t
	return t, nil
}

// Adapt interpolates values a of domain from to domain to.
func (m *Mesh) Adapt(a *Array, from, to Domain) (*Array, error) {
	if from == to {
		return a, nil
	}
	if from > Corner || to > Corner {
		return nil, fmt.Errorf("a mesh has no %s domain", max(from, to))
	}
	if a.Len() == 1 && m.Size(from) != 1 {
		return a, nil
	}
	t, err := m.topology()
	if err != nil {
		return nil, err
	}
	switch from<<4 | to {
	case Point<<4 | Corner:
		return pick(a, m.CornerVerts), nil
	case Face<<4 | Corner:
		return pick(a, t.cornerFace), nil
	case Point<<4 | Edge:
		if a.Type == TRotation || a.Type == TMatrix {
			return halfway(a, m.Edges), nil
		}
		groups := make([][]int32, len(m.Edges))
		for e, ev := range m.Edges {
			groups[e] = ev[:]
		}
		return MixGroups(a, groups, true), nil
	case Point<<4 | Face:
		return MixGroups(a, t.faceVerts, true), nil
	case Edge<<4 | Point:
		return MixGroups(a, t.vertEdges, false), nil
	case Edge<<4 | Face:
		return MixGroups(a, t.faceEdges, true), nil
	case Edge<<4 | Corner:
		return MixGroups(a, t.cornerEdges, true), nil
	case Face<<4 | Point:
		return MixGroups(a, t.vertFaces, false), nil
	case Face<<4 | Edge:
		return MixGroups(a, t.edgeFaces, false), nil
	case Corner<<4 | Point:
		out := MixGroups(a, t.vertCorners, true)
		if out.Type == TBool {
			// A vertex no edge uses is false, as Blender gives it.
			for v, es := range t.vertEdges {
				if len(es) == 0 {
					out.B[v] = false
				}
			}
		}
		return out, nil
	case Corner<<4 | Edge:
		out := MixGroups(a, t.edgeCorners, true)
		if out.Type == TBool {
			// An edge no face uses is false.
			for e, cs := range t.edgeCorners {
				if len(cs) == 0 {
					out.B[e] = false
				}
			}
		}
		return out, nil
	case Corner<<4 | Face:
		return MixGroups(a, t.faceCorners, true), nil
	}
	return nil, fmt.Errorf("a mesh has no %s or %s domain", from, to)
}

// pick returns the values of a at the indices.
func pick(a *Array, idx []int32) *Array {
	out := NewArray(a.Type, len(idx))
	for i, j := range idx {
		out.Copy(i, a, int(j))
	}
	return out
}

// MixGroups returns, for each group of elements of a's domain, the mix of their values (mix); all says a boolean group is true when all its values are, rather than any.
func MixGroups(a *Array, groups [][]int32, all bool) *Array {
	out := NewArray(a.Type, len(groups))
	for i, g := range groups {
		mix(out, i, a, g, all)
	}
	return out
}

// mix sets out[i] to the mix of a's values at g: the mean of numbers, vectors and colours; the rounded mean of integers; for booleans, whether all are true or whether any is (all); for rotations the mean of their exponential maps (axis times angle); and for matrices the mean of their translations and scales with their rotations, as Euler angles turned into rotations, mixed as rotations are. An empty group gets zero, or an opaque black for a colour and true for a boolean that needs all.
func mix(out *Array, i int, a *Array, g []int32, all bool) {
	if len(g) == 0 {
		switch out.Type {
		case TColor:
			out.F[i*4+3] = 1
		case TBool:
			out.B[i] = all
		case TMatrix:
			out.SetMat(i, Identity)
		}
		return
	}
	n := float32(len(g))
	switch a.Type {
	case TFloat, TVector, TColor:
		c := a.Type.Comps()
		for k := range c {
			var s float32
			for _, j := range g {
				s += a.F[a.at(int(j))*c+k]
			}
			out.F[i*c+k] = s / n
		}
	case TInt, TIntVector:
		c := a.Type.Comps()
		for k := range c {
			var s int64
			for _, j := range g {
				s += int64(a.I[a.at(int(j))*c+k])
			}
			out.I[i*c+k] = int32(roundHalfAway(float64(s) / float64(len(g))))
		}
	case TBool:
		v := all
		for _, j := range g {
			if a.Bool(int(j)) != all {
				v = !all
				break
			}
		}
		out.B[i] = v
	case TRotation:
		var s [3]float64
		for _, j := range g {
			e := quatToExpMap(a.Quat(int(j)))
			for k := range s {
				s[k] += e[k]
			}
		}
		for k := range s {
			s[k] /= float64(len(g))
		}
		out.SetQuat(i, expMapToQuat(s))
	case TMatrix:
		var loc, scale, rot [3]float64
		for _, j := range g {
			l, r, sc := Decompose(a.Mat(int(j)))
			e := quatToExpMap(EulerToQuat(Mat3ToEuler(r)))
			for k := range 3 {
				loc[k] += l[k]
				scale[k] += sc[k]
				rot[k] += e[k]
			}
		}
		for k := range 3 {
			loc[k] /= float64(len(g))
			scale[k] /= float64(len(g))
			rot[k] /= float64(len(g))
		}
		out.SetMat(i, Recompose(loc, expMapToQuat(rot), scale))
	default:
		out.Copy(i, a, int(g[0]))
	}
}

// MixWeighted sets out[i] to the values of a at elements idx mixed by weights w, which sum to one, as Blender 5.2 interpolates attributes inside a triangle: numbers, vectors and colours mixed linearly; integers mixed and rounded; a boolean true when the weights of its true values add up to more than one half; rotations by the mix of their exponential maps; and matrices by the mix of their translations and scales, their rotations mixed as rotations are. Values of other types are the first element's.
func MixWeighted(out *Array, i int, a *Array, idx []int, w []float64) {
	switch a.Type {
	case TFloat, TVector, TColor:
		c := a.Type.Comps()
		for k := range c {
			var s float64
			for q, j := range idx {
				s += w[q] * float64(a.F[a.at(j)*c+k])
			}
			out.F[i*c+k] = float32(s)
		}
	case TInt, TIntVector:
		c := a.Type.Comps()
		for k := range c {
			var s float64
			for q, j := range idx {
				s += w[q] * float64(a.I[a.at(j)*c+k])
			}
			out.I[i*c+k] = int32(roundHalfAway(s))
		}
	case TBool:
		var s float64
		for q, j := range idx {
			if a.Bool(j) {
				s += w[q]
			}
		}
		out.B[i] = s > 0.5
	case TRotation:
		var s [3]float64
		for q, j := range idx {
			e := quatToExpMap(a.Quat(j))
			for k := range s {
				s[k] += w[q] * e[k]
			}
		}
		out.SetQuat(i, expMapToQuat(s))
	case TMatrix:
		var loc, scale, rot [3]float64
		for q, j := range idx {
			l, r, sc := Decompose(a.Mat(j))
			e := quatToExpMap(EulerToQuat(Mat3ToEuler(r)))
			for k := range 3 {
				loc[k] += w[q] * l[k]
				scale[k] += w[q] * sc[k]
				rot[k] += w[q] * e[k]
			}
		}
		out.SetMat(i, Recompose(loc, expMapToQuat(rot), scale))
	default:
		out.Copy(i, a, idx[0])
	}
}

// halfway gives each edge the rotation or transform halfway between its two vertices' values, as Blender interpolates them from points to edges: a rotation halfway along the shorter way, and a transform with the mean of their translations and scales and its rotation so.
func halfway(a *Array, edges [][2]int32) *Array {
	out := NewArray(a.Type, len(edges))
	for e, ev := range edges {
		if a.Type == TRotation {
			out.SetQuat(e, slerpHalf(a.Quat(int(ev[0])), a.Quat(int(ev[1])), false))
			continue
		}
		l0, r0, s0 := Decompose(a.Mat(int(ev[0])))
		l1, r1, s1 := Decompose(a.Mat(int(ev[1])))
		var loc, scale [3]float64
		for k := range 3 {
			loc[k], scale[k] = (l0[k]+l1[k])/2, (s0[k]+s1[k])/2
		}
		out.SetMat(e, Recompose(loc, slerpHalf(Mat3ToQuat(r0), Mat3ToQuat(r1), true), scale))
	}
	return out
}

func roundHalfAway(x float64) float64 {
	if x < 0 {
		return -roundHalfAway(-x)
	}
	return float64(int64(x + 0.5))
}
