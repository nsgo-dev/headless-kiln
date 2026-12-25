package gnmesh

import (
	"container/heap"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/blendgeo/gn"
)

// The nodes that walk a mesh's connectivity or its elements' positions: Blur Attribute, Face Group Boundaries, Edges to Face Groups, Shortest Edge Paths, Edge Paths to Selection and Index of Nearest.

// neighbours returns each element's neighbours on domain d: vertices across edges, edges sharing a vertex, faces sharing an edge; corners have none.
func neighbours(t *topo, d gn.Domain) [][]int32 {
	m := t.m
	switch d {
	case gn.Point:
		out := make([][]int32, m.Verts())
		for _, e := range m.Edges {
			out[e[0]] = append(out[e[0]], e[1])
			out[e[1]] = append(out[e[1]], e[0])
		}
		return out
	case gn.Edge:
		out := make([][]int32, len(m.Edges))
		for e, ev := range m.Edges {
			for _, v := range ev {
				for _, o := range t.vertEdges[v] {
					if o != int32(e) {
						out[e] = append(out[e], o)
					}
				}
			}
		}
		return out
	case gn.Face:
		out := make([][]int32, m.Faces())
		for c, f := range t.cornerFace {
			for _, o := range t.edgeCorners[t.cornerEdges[c]] {
				if g := t.cornerFace[o]; g != f {
					out[f] = append(out[f], g)
				}
			}
		}
		return out
	}
	return nil
}

// blurAttribute mixes each element's value with its neighbours' as many times as Iterations says, as Blender 5.2 does: the element's value plus its Weight times each neighbour's, over one plus the Weight times the neighbour count, zero where that is not positive, integers rounded after each pass. Corners and other components keep their values.
func blurAttribute(x *gn.Exec) error {
	t := x.Node.Out("Value").Type
	fs, err := fields(x, []string{"Value", "Weight"}, []gn.Type{t, gn.TFloat})
	if err != nil {
		return err
	}
	it, err := x.Single("Iterations", gn.TInt)
	if err != nil {
		return err
	}
	n := int(it.Int(0))
	if err := gn.CheckIterations(it.Int(0)); err != nil {
		return err
	}
	x.SetField("Value", gn.FromInput(t, input{t: t, fn: func(c *gn.Context) (*gn.Array, error) {
		val, err := c.EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		m, ok := c.Comp.(*gn.Mesh)
		if !ok || n <= 0 {
			return val, nil
		}
		nb := neighbours(newTopo(m), c.Domain)
		if nb == nil {
			return val, nil
		}
		w, err := c.EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		comps := t.Comps()
		cur := make([][]float64, c.N)
		for i := range cur {
			cur[i] = numeric(val, i)
		}
		for range n {
			next := make([][]float64, c.N)
			for i := range cur {
				wi := float64(w.Float(i))
				sum := slices.Clone(cur[i])
				for _, j := range nb[i] {
					for k := range comps {
						sum[k] += wi * cur[j][k]
					}
				}
				den := 1 + wi*float64(len(nb[i]))
				if den <= 0 {
					next[i] = make([]float64, comps)
					continue
				}
				for k := range sum {
					sum[k] /= den
					if t == gn.TInt || t == gn.TIntVector {
						sum[k] = math.Round(sum[k])
					}
				}
				next[i] = sum
			}
			cur = next
		}
		out := gn.NewArray(t, c.N)
		for i, v := range cur {
			setNumeric(out, i, v)
		}
		return out, nil
	}}))
	return nil
}

// faceGroupBoundaries is true for the edges between faces of different face groups.
func faceGroupBoundaries(x *gn.Exec) error {
	set, err := x.Field("Face Set", gn.TInt)
	if err != nil {
		return err
	}
	x.SetField("Boundary Edges", gn.FromInput(gn.TBool, meshInput{t: gn.TBool, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		ids, err := c.On(gn.Face).EvalFull(set)
		if err != nil {
			return nil, err
		}
		out := gn.NewArray(gn.TBool, len(t.m.Edges))
		for e, cs := range t.edgeCorners {
			for _, k := range cs[min(1, len(cs)):] {
				if ids.Int(int(t.cornerFace[k])) != ids.Int(int(t.cornerFace[cs[0]])) {
					out.B[e] = true
				}
			}
		}
		return toContext(c, out, gn.Edge)
	}}))
	return nil
}

// edgesToFaceGroups numbers the groups of faces joined across edges that are not boundary edges, in the order of each group's lowest face.
func edgesToFaceGroups(x *gn.Exec) error {
	bound, err := x.Field("Boundary Edges", gn.TBool)
	if err != nil {
		return err
	}
	x.SetField("Face Group ID", gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		b, err := c.On(gn.Edge).EvalFull(bound)
		if err != nil {
			return nil, err
		}
		nf := t.m.Faces()
		u := newUnion(nf)
		for e, cs := range t.edgeCorners {
			if len(cs) < 2 || b.Bool(e) {
				continue
			}
			for _, k := range cs[1:] {
				u.join(t.cornerFace[cs[0]], t.cornerFace[k])
			}
		}
		return toContext(c, ints(u.ids()), gn.Face)
	}}))
	return nil
}

// union is a union-find whose roots are each set's lowest element.
type union []int32

func newUnion(n int) union {
	u := make(union, n)
	for i := range u {
		u[i] = int32(i)
	}
	return u
}

func (u union) find(v int32) int32 {
	for u[v] != v {
		u[v] = u[u[v]]
		v = u[v]
	}
	return v
}

func (u union) join(a, b int32) {
	a, b = u.find(a), u.find(b)
	if a != b {
		u[max(a, b)] = min(a, b)
	}
}

// ids numbers the sets in the order of their lowest element.
func (u union) ids() []int32 {
	id := make([]int32, len(u))
	next := int32(0)
	for v := range u {
		if r := u.find(int32(v)); r == int32(v) {
			id[v] = next
			next++
		} else {
			id[v] = id[r]
		}
	}
	return id
}

// shortestEdgePaths finds, for each vertex, the cheapest path along edges to an end vertex: the next vertex on it and its total cost. An end vertex, or one no end vertex reaches, is its own next vertex at cost 0. Among equally cheap paths the one through the lower vertex index wins.
func shortestEdgePaths(x *gn.Exec) error {
	fs, err := fields(x, []string{"End Vertex", "Edge Cost"}, []gn.Type{gn.TBool, gn.TFloat})
	if err != nil {
		return err
	}
	paths := func(c *gn.Context, t *topo) ([]int32, []float64, error) {
		end, err := c.On(gn.Point).EvalFull(fs[0])
		if err != nil {
			return nil, nil, err
		}
		cost, err := c.On(gn.Edge).EvalFull(fs[1])
		if err != nil {
			return nil, nil, err
		}
		n := t.m.Verts()
		next, dist := make([]int32, n), make([]float64, n)
		q := &vertexQueue{}
		for v := range n {
			next[v] = int32(v)
			dist[v] = math.Inf(1)
			if end.Bool(v) {
				dist[v] = 0
				heap.Push(q, queued{v: int32(v)})
			}
		}
		done := make([]bool, n)
		for q.Len() > 0 {
			it := heap.Pop(q).(queued)
			if done[it.v] {
				continue
			}
			done[it.v] = true
			for _, e := range t.vertEdges[it.v] {
				ev := t.m.Edges[e]
				o := ev[0]
				if o == it.v {
					o = ev[1]
				}
				if d := dist[it.v] + float64(cost.Float(int(e))); d < dist[o] {
					dist[o], next[o] = d, it.v
					heap.Push(q, queued{v: o, d: d})
				}
			}
		}
		for v := range dist {
			if math.IsInf(dist[v], 1) {
				dist[v] = 0
			}
		}
		return next, dist, nil
	}
	x.SetField("Next Vertex Index", gn.FromInput(gn.TInt, meshInput{t: gn.TInt, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		next, _, err := paths(c, t)
		if err != nil {
			return nil, err
		}
		return toContext(c, ints(next), gn.Point)
	}}))
	x.SetField("Total Cost", gn.FromInput(gn.TFloat, meshInput{t: gn.TFloat, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		_, dist, err := paths(c, t)
		if err != nil {
			return nil, err
		}
		a := gn.NewArray(gn.TFloat, len(dist))
		for v, d := range dist {
			a.F[v] = float32(d)
		}
		return toContext(c, a, gn.Point)
	}}))
	return nil
}

type queued struct {
	v int32
	d float64
}

// vertexQueue pops the cheapest vertex first, the lower index among equally cheap ones.
type vertexQueue []queued

func (q vertexQueue) Len() int { return len(q) }
func (q vertexQueue) Less(i, j int) bool {
	if q[i].d != q[j].d {
		return q[i].d < q[j].d
	}
	return q[i].v < q[j].v
}
func (q vertexQueue) Swap(i, j int) { q[i], q[j] = q[j], q[i] }
func (q *vertexQueue) Push(x any)   { *q = append(*q, x.(queued)) }
func (q *vertexQueue) Pop() any {
	old := *q
	it := old[len(old)-1]
	*q = old[:len(old)-1]
	return it
}

// edgePathsToSelection selects the edges walked from each start vertex to the next vertex index, and on, until a vertex leads to itself, out of range, or back onto the walk.
func edgePathsToSelection(x *gn.Exec) error {
	fs, err := fields(x, []string{"Start Vertices", "Next Vertex Index"}, []gn.Type{gn.TBool, gn.TInt})
	if err != nil {
		return err
	}
	x.SetField("Selection", gn.FromInput(gn.TBool, meshInput{t: gn.TBool, fn: func(c *gn.Context, t *topo) (*gn.Array, error) {
		pc := c.On(gn.Point)
		start, err := pc.EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		next, err := pc.EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		edge := map[[2]int32]int32{}
		for e, ev := range t.m.Edges {
			edge[[2]int32{min(ev[0], ev[1]), max(ev[0], ev[1])}] = int32(e)
		}
		n := int32(t.m.Verts())
		out := gn.NewArray(gn.TBool, len(t.m.Edges))
		walked := make([]bool, n)
		for s := range n {
			if !start.Bool(int(s)) {
				continue
			}
			for v := s; ; {
				o := next.Int(int(v))
				if o < 0 || o >= n || o == v {
					break
				}
				if e, ok := edge[[2]int32{min(v, o), max(v, o)}]; ok {
					out.B[e] = true
				}
				if walked[o] {
					break
				}
				walked[o] = true
				v = o
			}
		}
		return toContext(c, out, gn.Edge)
	}}))
	return nil
}

// indexOfNearest gives each element the index of the nearest other element of its group, -1 when it is alone; among equally near elements the lowest index wins.
func indexOfNearest(x *gn.Exec) error {
	fs, err := fields(x, []string{"Position", "Group ID"}, []gn.Type{gn.TVector, gn.TInt})
	if err != nil {
		return err
	}
	nearest := func(c *gn.Context) ([]int32, error) {
		p, err := c.EvalFull(fs[0])
		if err != nil {
			return nil, err
		}
		ids, err := c.EvalFull(fs[1])
		if err != nil {
			return nil, err
		}
		out := make([]int32, c.N)
		groups, _ := groupsOf(ids, c.N)
		for _, g := range groups {
			pts := make([][3]float64, len(g))
			for k, i := range g {
				v := p.Vec(i)
				pts[k] = [3]float64{float64(v.X), float64(v.Y), float64(v.Z)}
			}
			tree := newKDTree(pts)
			for k, i := range g {
				j := tree.nearest(pts[k], k)
				if j < 0 {
					out[i] = -1
				} else {
					out[i] = int32(g[j])
				}
			}
		}
		return out, nil
	}
	x.SetField("Index", gn.FromInput(gn.TInt, input{t: gn.TInt, fn: func(c *gn.Context) (*gn.Array, error) {
		n, err := nearest(c)
		if err != nil {
			return nil, err
		}
		return ints(n), nil
	}}))
	x.SetField("Has Neighbor", gn.FromInput(gn.TBool, input{t: gn.TBool, fn: func(c *gn.Context) (*gn.Array, error) {
		n, err := nearest(c)
		if err != nil {
			return nil, err
		}
		a := gn.NewArray(gn.TBool, len(n))
		for i, j := range n {
			a.B[i] = j >= 0
		}
		return a, nil
	}}))
	return nil
}
