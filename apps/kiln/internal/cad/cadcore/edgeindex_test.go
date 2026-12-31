package cadcore

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

// TestEdgeIndexMatchesMap numbers the edges of random triangles and of a fan far wider than edgeListLen and holds them to a map.
func TestEdgeIndexMatchesMap(t *testing.T) {
	r := rand.New(rand.NewPCG(7, 7))
	const verts = 500
	x, want := newEdgeIndex(verts, 0), map[EdgeKey]int{}
	for i := range 6000 {
		a, b := r.IntN(verts), r.IntN(verts)
		if i%3 == 0 {
			a = 3
		}
		if a == b {
			continue
		}
		k := MakeEdgeKey(a, b)
		n, ok := want[k]
		if !ok {
			n = -1
		}
		if got := x.find(a, b); got != n {
			t.Fatalf("find(%d, %d) = %d, want %d", a, b, got, n)
		}
		if !ok {
			n = len(want)
			want[k] = n
		}
		if got := x.add(a, b); got != n {
			t.Fatalf("add(%d, %d) = %d, want %d", a, b, got, n)
		}
	}
	if x.len() != len(want) || len(x.far) == 0 {
		t.Errorf("%d edges, %d of them beyond the lists; want %d and some", x.len(), len(x.far), len(want))
	}
}

// TestPointWelderTakesNearest welds points that crowd within a few eps of each other, across cell borders and around zero, and holds each to a search of all points before it.
func TestPointWelderTakesNearest(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 9))
	const eps = 1e-7
	w := newPointWelder(eps)
	var pts []Vec3
	for i := range 4000 {
		p := Vec3{X: float64(r.IntN(5)-2) * 8 * eps, Y: float64(r.IntN(5)-2) * 8 * eps, Z: float64(r.IntN(3)) * 40}
		p = p.Add(Vec3{X: (r.Float64() - 0.5) * 3 * eps, Y: (r.Float64() - 0.5) * 3 * eps, Z: (r.Float64() - 0.5) * 3 * eps})
		want, near := len(pts), eps*eps
		for j, q := range pts {
			if d := q.Sub(p).LenSq(); d <= near && (d < near || want == len(pts)) {
				want, near = j, d
			}
		}
		if want == len(pts) {
			pts = append(pts, p)
		}
		if got := w.Add(p); got != want {
			t.Fatalf("point %d went to %d, want %d", i, got, want)
		}
	}
}

// TestTriBVHMatchesSorting holds the tree, whose halves are split off without sorting and built at once, to one built by sorting every node's triangles by centroid and index: the same nodes, bounds and order, on which the answers of its queries depend.
func TestTriBVHMatchesSorting(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	for _, n := range []int{1, 4, 5, 6, 9, 17, 100, 1023, 40000} {
		for _, grid := range []bool{false, true} {
			tris := make([]BVHTri, n)
			for i := range tris {
				at := func() float64 {
					if grid {
						return float64(r.IntN(12))
					}
					return r.Float64() * 20
				}
				c := Vec3{at(), at(), at() * 0.3}
				bb := EmptyBBox()
				for k := range 3 {
					tris[i].V[k] = c.Add(Vec3{r.Float64(), r.Float64(), r.Float64()})
					if grid {
						tris[i].V[k] = c
					}
					bb.Expand(tris[i].V[k])
				}
				tris[i].Bounds = bb
			}
			var nodes []bvhNode
			order := make([]int, n)
			for i := range order {
				order[i] = i
			}
			var build func(start, end int) int
			build = func(start, end int) int {
				idx := len(nodes)
				nodes = append(nodes, bvhNode{left: -1, right: -1})
				bb, cents := EmptyBBox(), EmptyBBox()
				for _, ti := range order[start:end] {
					bb.ExpandBox(tris[ti].Bounds)
					v := &tris[ti].V
					cents.Expand(v[0].Add(v[1]).Add(v[2]).Scale(1.0 / 3.0))
				}
				nodes[idx].bounds = bb
				if end-start <= 4 {
					nodes[idx].start, nodes[idx].count = start, end-start
					return idx
				}
				sz, axis := cents.Size(), 0
				if sz.Y > sz.X && sz.Y >= sz.Z {
					axis = 1
				} else if sz.Z > sz.X && sz.Z > sz.Y {
					axis = 2
				}
				at := func(i int) float64 {
					v := &tris[i].V
					return (v[0].Axis(axis) + v[1].Axis(axis) + v[2].Axis(axis)) / 3.0
				}
				slices.SortFunc(order[start:end], func(i, j int) int { return cmp.Or(cmp.Compare(at(i), at(j)), cmp.Compare(i, j)) })
				mid := start + (end-start)/2
				left := build(start, mid)
				right := build(mid, end)
				nodes[idx].left, nodes[idx].right = left, right
				return idx
			}
			build(0, n)
			b := NewTriBVH(tris)
			if !slices.Equal(b.order, order) || !slices.Equal(b.nodes, nodes) {
				t.Errorf("%d triangles, on a grid %v: the tree differs from the sorted one", n, grid)
			}
		}
	}
}

// TestSingleShell tells one shell from two, also where they meet at a vertex or an edge of their own vertices.
func TestSingleShell(t *testing.T) {
	a, _ := Box(1, 1, 1)
	if !a.SingleShell() {
		t.Error("a box is not one shell")
	}
	b, _ := Box(1, 1, 1)
	b.Transform(Mat4Translate(Vec3{X: 1, Y: 1, Z: 1}))
	a.Merge(b)
	if a.SingleShell() {
		t.Error("two boxes that meet at a corner are one shell")
	}
	// The second box's corner becomes the first's.
	for _, f := range a.Faces {
		for i, v := range f.Verts {
			if v == 8 {
				f.Verts[i] = 6
			}
		}
	}
	if a.SingleShell() || a.CheckTopology().Shells != 1 {
		t.Errorf("two boxes that share a vertex: one shell %v, and %d by vertices", a.SingleShell(), a.CheckTopology().Shells)
	}
	if math.Abs(a.CheckTopology().Volume-2) > 1e-12 {
		t.Error("the boxes changed")
	}
}
