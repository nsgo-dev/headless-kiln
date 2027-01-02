package scenecore8

import (
	"cmp"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
)

// A ray parallel to a slab of a box and starting exactly on that face lies in the slab for every t, so the box must not be rejected: the hit triangles below have an edge on the face, which is where a vertex projected onto a mesh it came from lands.
func TestSurfaceBVHRayOnAParallelBoxFace(t *testing.T) {
	negZero := math.Copysign(0, -1)
	cases := []struct {
		name  string
		tri   [3][3]float64
		o, d  [3]float64
		tmin  float64
		wantT float64
	}{
		{"on the high face", [3][3]float64{{1, 1, -1}, {1, 1, 1}, {1, 0, 0}}, [3]float64{0, 1, 0.5}, [3]float64{1, 0, 0}, 0, 1},
		{"on the low face, negative zero", [3][3]float64{{1, 0, -1}, {1, 0, 1}, {1, 1, 0}}, [3]float64{0, 0, 0.5}, [3]float64{1, negZero, 0}, 0, 1},
		{"behind the origin", [3][3]float64{{1, 1, -1}, {1, 1, 1}, {1, 0, 0}}, [3]float64{2, 1, 0.5}, [3]float64{1, 0, 0}, math.Inf(-1), -1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			b := NewSurfaceBVH([][3][3]float64{c.tri})
			if got, ok := scenecore6.RayTri(c.o, c.d, &b.Tris[0]); !ok || got != c.wantT {
				t.Fatalf("rayTri = %v, %v, want %v, true", got, ok, c.wantT)
			}
			hits := 0
			b.Walk(c.o, c.d, c.tmin, math.Inf(1), func(int32) bool { hits++; return true })
			if hits != 1 {
				t.Fatalf("walk visited %d triangles, want 1", hits)
			}
			if c.tmin < 0 {
				return
			}
			if !b.AnyHit(c.o, c.d, 0, math.Inf(1), -1) {
				t.Error("anyHit missed the triangle")
			}
			if ti, got, ok := b.ClosestHit(c.o, c.d, 0, math.Inf(1), -1); !ok || ti != 0 || got != c.wantT {
				t.Errorf("closestHit = %d, %v, %v, want 0, %v, true", ti, got, ok, c.wantT)
			}
		})
	}
}

// AnyHit and ClosestWithin find what trying every triangle finds.
func TestSurfaceBVHAgainstEveryTriangle(t *testing.T) {
	rnd := rand.New(rand.NewPCG(7, 8))
	at := func(wide float64) [3]float64 {
		return [3]float64{wide * (rnd.Float64() - .5), wide * (rnd.Float64() - .5), wide * (rnd.Float64() - .5)}
	}
	tris := make([][3][3]float64, 400)
	for i := range tris {
		c := at(4)
		for k := range 3 {
			tris[i][k] = scenecore1.Add3(c, at(.6))
		}
	}
	b := NewSurfaceBVH(tris)
	met := 0
	for range 2000 {
		o, d, skip, far := at(5), at(2), int32(rnd.IntN(len(tris))), 3*rnd.Float64()
		any, near, nearest := false, far*far, int32(-1)
		for i := range tris {
			if s, ok := scenecore6.RayTri(o, d, &tris[i]); ok && int32(i) != skip && s > 0 && s <= far {
				any = true
			}
			if i%3 == 0 {
				continue
			}
			q, _, _ := scenecore4.ClosestPointOnTri(o, tris[i][0], tris[i][1], tris[i][2])
			if v := scenecore3.Sub3(o, q); scenecore3.Dot3(v, v) < near {
				near, nearest = scenecore3.Dot3(v, v), int32(i)
			}
		}
		if got := b.AnyHit(o, d, 0, far, skip); got != any {
			t.Fatalf("AnyHit from %v along %v is %v, want %v", o, d, got, any)
		}
		got, dist := b.ClosestWithin(o, func(ti int32) bool { return ti%3 != 0 }, far)
		if got != nearest || dist != math.Sqrt(near) {
			t.Fatalf("ClosestWithin %v of %v is %d at %v, want %d at %v", far, o, got, dist, nearest, math.Sqrt(near))
		}
		if any && nearest >= 0 {
			met++
		}
	}
	if met < 100 {
		t.Errorf("only %d of 2000 rays met a triangle near them", met)
	}
}

// The build, which finds medians and shares the work out, makes the tree that sorting every node's triangles one after the other makes.
func TestSurfaceBVHIsTheSortedTree(t *testing.T) {
	rnd := rand.New(rand.NewPCG(3, 9))
	for _, n := range []int{1, 4, 5, 37, 900, 40000} {
		tris := make([][3][3]float64, n)
		for i := range tris {
			// On a coarse grid, so that many centres tie, with a heap of copies at one place.
			c := [3]float64{float64(rnd.IntN(40)) / 8, float64(rnd.IntN(60)) / 8, -float64(rnd.IntN(3)) / 8}
			if i%7 == 0 {
				c = [3]float64{1, 2, -.125}
			}
			tris[i] = [3][3]float64{c, scenecore1.Add3(c, [3]float64{.25}), scenecore1.Add3(c, [3]float64{0, .5})}
		}
		var order []int32
		var nodes []scenecore3.SurfaceNode
		cent := make([][3]float64, n)
		for i, t := range tris {
			order = append(order, int32(i))
			for a := range 3 {
				cent[i][a] = (t[0][a] + t[1][a] + t[2][a]) / 3
			}
		}
		var grow func(start, end int) int32
		grow = func(start, end int) int32 {
			lo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
			hi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
			from, to := lo, hi
			for _, ti := range order[start:end] {
				for a := range 3 {
					for _, v := range tris[ti] {
						lo[a], hi[a] = min(lo[a], v[a]), max(hi[a], v[a])
					}
					from[a], to[a] = min(from[a], cent[ti][a]), max(to[a], cent[ti][a])
				}
			}
			at := int32(len(nodes))
			nodes = append(nodes, scenecore3.SurfaceNode{Lo: lo, Hi: hi, Left: -1, Right: -1, Start: int32(start), Count: int32(end - start)})
			axis := 0
			for a := 1; a < 3; a++ {
				if to[a]-from[a] > to[axis]-from[axis] {
					axis = a
				}
			}
			if end-start <= scenecore3.SurfaceLeafSize || to[axis]-from[axis] <= 0 {
				return at
			}
			slices.SortFunc(order[start:end], func(x, y int32) int {
				return cmp.Or(cmp.Compare(cent[x][axis], cent[y][axis]), cmp.Compare(x, y))
			})
			mid := (start + end) / 2
			l := grow(start, mid)
			r := grow(mid, end)
			nodes[at].Left, nodes[at].Right, nodes[at].Count = l, r, 0
			return at
		}
		grow(0, n)
		b := NewSurfaceBVH(tris)
		if !slices.Equal(b.Order, order) {
			t.Errorf("%d triangles are in another order than sorted", n)
		}
		if !slices.Equal(b.Nodes, nodes) {
			t.Errorf("%d triangles make other nodes than sorted", n)
		}
	}
}
