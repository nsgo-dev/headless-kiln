// Package features recognises deterministic geometric facts on built triangle meshes: planar regions, cylindrical bores and bosses, mirror symmetry, Euler characteristic and genus, and bounds. Kiln's CAD kernel, sculpts, imported models and scene objects all reach it as triangle soup in the source file's units.
package features

import (
	"cmp"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
	"math"
	"slices"
)

// Mesh is a welded, indexed triangle mesh with per-triangle unit normals and edge adjacency.
type Mesh struct {
	Pos    []cadcore.Vec3
	Tris   [][3]int
	Normal []cadcore.Vec3
	Area   []float64
	// Edges lists every undirected edge once, sorted by vertex indices, with the triangles that use it.
	Edges []Edge
	// Bounds and Diag are the bounding box of the used vertices and its diagonal length.
	Bounds cadcore.BBox
	Diag   float64
}

// Edge is one undirected edge of a Mesh and the triangles on it, in triangle order.
type Edge struct {
	A, B int
	Tris []int
}

// Weld merges vertices of tris that coincide to within 1e-9 of the bounding diagonal and drops degenerate triangles.
func Weld(tris [][3]cadcore.Vec3) *Mesh {
	m := &Mesh{Bounds: cadcore.EmptyBBox()}
	for _, t := range tris {
		for _, p := range t {
			m.Bounds.Expand(p)
		}
	}
	if len(tris) == 0 {
		return m
	}
	m.Diag = m.Bounds.Size().Len()
	q := max(m.Diag*1e-9, 1e-12)
	type key struct{ x, y, z int64 }
	index := make(map[key]int, len(tris))
	intern := func(p cadcore.Vec3) int {
		k := key{int64(math.Round(p.X / q)), int64(math.Round(p.Y / q)), int64(math.Round(p.Z / q))}
		if i, ok := index[k]; ok {
			return i
		}
		i := len(m.Pos)
		index[k] = i
		m.Pos = append(m.Pos, p)
		return i
	}
	edgeTris := make(map[cadcore.EdgeKey][]int, len(tris)*3/2)
	for _, t := range tris {
		a, b, c := intern(t[0]), intern(t[1]), intern(t[2])
		if a == b || b == c || a == c {
			continue
		}
		cr := m.Pos[b].Sub(m.Pos[a]).Cross(m.Pos[c].Sub(m.Pos[a]))
		l := cr.Len()
		if l <= q*q {
			continue
		}
		ti := len(m.Tris)
		m.Tris = append(m.Tris, [3]int{a, b, c})
		m.Normal = append(m.Normal, cr.Scale(1/l))
		m.Area = append(m.Area, 0.5*l)
		for k := range 3 {
			ek := cadcore.MakeEdgeKey(m.Tris[ti][k], m.Tris[ti][(k+1)%3])
			edgeTris[ek] = append(edgeTris[ek], ti)
		}
	}
	m.Edges = make([]Edge, 0, len(edgeTris))
	for k, ts := range edgeTris {
		m.Edges = append(m.Edges, Edge{A: k.A, B: k.B, Tris: ts})
	}
	slices.SortFunc(m.Edges, func(x, y Edge) int {
		return cmp.Or(cmp.Compare(x.A, y.A), cmp.Compare(x.B, y.B))
	})
	return m
}

// Dihedral returns the angle in radians between the normals of e's two triangles: 0 where they are coplanar. It is NaN unless exactly two triangles share e.
func (m *Mesh) Dihedral(e Edge) float64 {
	if len(e.Tris) != 2 {
		return math.NaN()
	}
	d := m.Normal[e.Tris[0]].Dot(m.Normal[e.Tris[1]])
	return math.Acos(math.Max(-1, math.Min(1, d)))
}

// BVH builds a ray and box query hierarchy over m's triangles, indexed as m.Tris.
func (m *Mesh) BVH() *cadcore.TriBVH {
	tris := make([]cadcore.BVHTri, len(m.Tris))
	for i, t := range m.Tris {
		bb := cadcore.EmptyBBox()
		v := [3]cadcore.Vec3{m.Pos[t[0]], m.Pos[t[1]], m.Pos[t[2]]}
		for _, p := range v {
			bb.Expand(p)
		}
		tris[i] = cadcore.BVHTri{V: v, Normal: m.Normal[i], Bounds: bb, Index: i}
	}
	return cadcore.NewTriBVH(tris)
}

// topology reuses the CAD kernel's Euler characteristic and genus on the welded triangles.
func (m *Mesh) topology() cadcore.TopologyReport {
	pm := cadcore.NewPolyMesh()
	pm.Verts = m.Pos
	for _, t := range m.Tris {
		pm.Faces = append(pm.Faces, cadcore.Face{Verts: []int{t[0], t[1], t[2]}})
	}
	return pm.CheckTopology()
}

// closestOnTriangle returns the point of triangle abc nearest p (Ericson, Real-Time Collision Detection 5.1.5).
func closestOnTriangle(p, a, b, c cadcore.Vec3) cadcore.Vec3 {
	ab, ac, ap := b.Sub(a), c.Sub(a), p.Sub(a)
	d1, d2 := ab.Dot(ap), ac.Dot(ap)
	if d1 <= 0 && d2 <= 0 {
		return a
	}
	bp := p.Sub(b)
	d3, d4 := ab.Dot(bp), ac.Dot(bp)
	if d3 >= 0 && d4 <= d3 {
		return b
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		return a.Add(ab.Scale(d1 / (d1 - d3)))
	}
	cp := p.Sub(c)
	d5, d6 := ab.Dot(cp), ac.Dot(cp)
	if d6 >= 0 && d5 <= d6 {
		return c
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		return a.Add(ac.Scale(d2 / (d2 - d6)))
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4-d3 >= 0 && d5-d6 >= 0 {
		return b.Add(c.Sub(b).Scale((d4 - d3) / ((d4 - d3) + (d5 - d6))))
	}
	denom := 1 / (va + vb + vc)
	return a.Add(ab.Scale(vb * denom)).Add(ac.Scale(vc * denom))
}

// unionFind is a deterministic disjoint-set over n items whose roots are the smallest member.
type unionFind []int

func newUnionFind(n int) unionFind {
	u := make(unionFind, n)
	for i := range u {
		u[i] = i
	}
	return u
}

func (u unionFind) find(x int) int {
	for u[x] != x {
		u[x] = u[u[x]]
		x = u[x]
	}
	return x
}

func (u unionFind) union(a, b int) {
	ra, rb := u.find(a), u.find(b)
	switch {
	case ra < rb:
		u[rb] = ra
	case rb < ra:
		u[ra] = rb
	}
}

// groups returns the members of each set whose members satisfy keep, ordered by smallest member.
func (u unionFind) groups(keep func(int) bool) [][]int {
	byRoot := map[int]int{}
	var out [][]int
	for i := range u {
		if !keep(i) {
			continue
		}
		r := u.find(i)
		gi, ok := byRoot[r]
		if !ok {
			gi = len(out)
			byRoot[r] = gi
			out = append(out, nil)
		}
		out[gi] = append(out[gi], i)
	}
	return out
}
