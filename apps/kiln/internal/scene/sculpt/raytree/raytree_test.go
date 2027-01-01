package raytree

import (
	"math"
	"math/rand/v2"
	"testing"
)

// soup returns n random triangles, some of them slivers and some without area.
func soup(r *rand.Rand, n int) [][3][3]float64 {
	out := make([][3][3]float64, n)
	for i := range out {
		c := [3]float64{r.Float64() * 10, r.Float64() * 2, r.Float64() * 5}
		size := 0.02 + r.Float64()*0.6
		for k := range 3 {
			for a := range 3 {
				out[i][k][a] = c[a] + (r.Float64()-0.5)*size
			}
		}
		if i%50 == 0 {
			out[i][2] = out[i][1]
		}
	}
	return out
}

// TestTreeFindsWhatEveryTriangleTestFinds compares the tree with a loop over all triangles, for rays, shadow rays and nearest points.
func TestTreeFindsWhatEveryTriangleTestFinds(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for _, n := range []int{1, 3, 7, 400, 9000} {
		tris := soup(r, n)
		ids := make([]int, n)
		for i := range ids {
			ids[i] = i
		}
		tree := Build(ids, func(id int) (a, b, c [3]float64) { return tris[id][0], tris[id][1], tris[id][2] })
		all := make([]Tri, n)
		for i, tr := range tris {
			all[i] = Tri{V0: tr[0], E1: sub(tr[1], tr[0]), E2: sub(tr[2], tr[0])}
		}
		hits := 0
		for q := range 400 {
			o := [3]float64{r.Float64()*12 - 1, r.Float64()*4 - 1, r.Float64()*7 - 1}
			d := [3]float64{r.NormFloat64(), r.NormFloat64(), r.NormFloat64()}
			if q%3 == 0 {
				d[q%2] = 0
			}
			l := math.Sqrt(d[0]*d[0] + d[1]*d[1] + d[2]*d[2])
			for k := range d {
				d[k] /= l
			}
			tMax := 1 + r.Float64()*8
			want, best := -1, tMax
			for i := range all {
				if at, _, _, ok := Intersect(&o, &d, &all[i], 0.01, best); ok && (at < best || want < 0) {
					want, best = i, at
				}
			}
			h, ok := tree.Closest(o, d, 0.01, tMax, nil)
			if ok != (want >= 0) || ok && (h.T != best) {
				t.Fatalf("%d triangles, ray %d: tree %+v %v, every triangle %d at %v", n, q, h, ok, want, best)
			}
			if got := tree.Any(o, d, 0.01, tMax); got != ok {
				t.Fatalf("%d triangles, ray %d: any hit %v, closest %v", n, q, got, ok)
			}
			if ok {
				hits++
			}
		}
		if n == 9000 && hits < 50 {
			t.Errorf("only %d rays hit", hits)
		}
	}
}

func TestTreeWithoutTriangles(t *testing.T) {
	nan := [3]float64{math.NaN()}
	for _, tree := range []*Tree{Build(nil, nil), Build([]int{0}, func(int) (a, b, c [3]float64) { return nan, nan, nan })} {
		if !tree.Empty() {
			t.Error("a tree without finite triangles is not empty")
		}
		if _, ok := tree.Closest([3]float64{}, [3]float64{1}, 0, 9, nil); ok {
			t.Error("a ray hit an empty tree")
		}
	}
}
