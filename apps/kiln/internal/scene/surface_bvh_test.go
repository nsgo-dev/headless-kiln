package scene

import (
	"math"
	"testing"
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
			b := newSurfaceBVH([][3][3]float64{c.tri})
			if got, ok := rayTri(c.o, c.d, &b.tris[0]); !ok || got != c.wantT {
				t.Fatalf("rayTri = %v, %v, want %v, true", got, ok, c.wantT)
			}
			hits := 0
			b.walk(c.o, c.d, c.tmin, math.Inf(1), func(int32) bool { hits++; return true })
			if hits != 1 {
				t.Fatalf("walk visited %d triangles, want 1", hits)
			}
			if c.tmin < 0 {
				return
			}
			if !b.anyHit(c.o, c.d, 0, math.Inf(1), -1) {
				t.Error("anyHit missed the triangle")
			}
			if ti, got, ok := b.closestHit(c.o, c.d, 0, math.Inf(1), -1); !ok || ti != 0 || got != c.wantT {
				t.Errorf("closestHit = %d, %v, %v, want 0, %v, true", ti, got, ok, c.wantT)
			}
		})
	}
}

// A ray parallel to a slab and outside it never meets the box, however far it reaches.
func TestSurfaceBVHRayBesideAParallelSlab(t *testing.T) {
	inv := reciprocal([3]float64{1, 0, 0})
	if surfaceRayBox([3]float64{0, 1.5, 0.5}, inv, [3]float64{1, 0, 0}, [3]float64{2, 1, 1}, math.Inf(-1), math.Inf(1)) {
		t.Error("surfaceRayBox met a box whose slab the ray runs beside")
	}
}

// The bake BVH's slab test must hold a ray on a parallel box face as the surface BVH's does.
func TestBakeBVHRayOnAParallelBoxFace(t *testing.T) {
	negZero := math.Copysign(0, -1)
	cases := []struct {
		name  string
		tri   [3][3]float64
		o, d  [3]float64
		wantT float64
	}{
		{"on the high face", [3][3]float64{{1, 1, -1}, {1, 1, 1}, {1, 0, 0}}, [3]float64{0, 1, 0.5}, [3]float64{1, 0, 0}, 1},
		{"on the low face, negative zero", [3][3]float64{{1, 0, -1}, {1, 0, 1}, {1, 1, 0}}, [3]float64{0, 0, 0.5}, [3]float64{1, negZero, 0}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tr := bakeTri{v0: c.tri[0], v1: c.tri[1], v2: c.tri[2], e1: sub3(c.tri[1], c.tri[0]), e2: sub3(c.tri[2], c.tri[0]), extra: -1}
			for k := range 3 {
				tr.minB[k] = min(c.tri[0][k], c.tri[1][k], c.tri[2][k])
				tr.maxB[k] = max(c.tri[0][k], c.tri[1][k], c.tri[2][k])
				tr.centroid[k] = (c.tri[0][k] + c.tri[1][k] + c.tri[2][k]) / 3
			}
			b := &bakeBVH{tris: []bakeTri{tr}, triIndices: []int{0}}
			b.buildNode(0, 1)
			if !b.anyHit(c.o, c.d, 0, math.Inf(1)) {
				t.Error("anyHit missed the triangle")
			}
			if h, ok := b.intersectRay(c.o, c.d, 0, math.Inf(1), false, [3]float64{}); !ok || h.triIdx != 0 || h.t != c.wantT {
				t.Errorf("intersectRay = %+v, %v, want triangle 0 at %v", h, ok, c.wantT)
			}
		})
	}
	if _, ok := rayAABB([3]float64{0, 1.5, 0.5}, safeInvDir([3]float64{1, 0, 0}), [3]float64{1, 0, 0}, [3]float64{2, 1, 1}, math.Inf(-1), math.Inf(1)); ok {
		t.Error("rayAABB met a box whose slab the ray runs beside")
	}
}
