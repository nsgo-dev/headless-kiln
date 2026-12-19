package authormeshcolorbake

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshbook"
)

// The triangle has the edge y = 1 of its box's y = 1 face; the ray starts on that face, runs parallel to it and meets the edge at t = 1.
var (
	parallelFaceA, parallelFaceB, parallelFaceC = [3]float64{1, 1, -1}, [3]float64{1, 1, 1}, [3]float64{1, 0, 0}
	parallelFaceMin, parallelFaceMax            = [3]float64{1, 0, -1}, [3]float64{1, 1, 1}
	parallelFaceCent                            = [3]float64{1, 2.0 / 3, 0}
	parallelFaceOrig, parallelFaceDir           = [3]float64{0, 1, 0.5}, [3]float64{1, 0, 0}
)

// The occlusion BVHs of the bakers find a triangle on the face of its box that the ray starts on and runs parallel to.
func TestBakeBVHRayOnAParallelFace(t *testing.T) {
	o, d := parallelFaceOrig, parallelFaceDir
	vbak := vbakBuildBVH([]vbakTriangle{{a: parallelFaceA, b: parallelFaceB, c: parallelFaceC, bMin: parallelFaceMin, bMax: parallelFaceMax, cent: parallelFaceCent}})
	if !vbak.vbakAnyHit(o, d, 1e-6, 10) {
		t.Error("vbakAnyHit missed the triangle")
	}
	mcbk := mcbkBuildBVH([]mcbkTriangle{{a: parallelFaceA, b: parallelFaceB, c: parallelFaceC, bMin: parallelFaceMin, bMax: parallelFaceMax, cent: parallelFaceCent}})
	if !mcbk.AnyHit(o, d, 1e-6, 10) {
		t.Error("mcbkBVH.anyHit missed the triangle")
	}
	vcol := vcolBuildBVH([]vcolTriangle{{a: parallelFaceA, b: parallelFaceB, c: parallelFaceC, bMin: parallelFaceMin, bMax: parallelFaceMax, cent: parallelFaceCent}})
	if !vcol.vcolOccluded(o, d, 1e-6, 10) {
		t.Error("vcolOccluded missed the triangle")
	}
	lb := authormeshbook.BuildLBBVH([]authormeshbook.LbTri{{
		P0: parallelFaceA, P1: parallelFaceB, P2: parallelFaceC,
		E1:   [3]float64{0, 0, 2},
		E2:   [3]float64{0, -1, 1},
		Bmin: parallelFaceMin, Bmax: parallelFaceMax, Centroid: parallelFaceCent,
		Id: 1,
	}})
	if !lb.AnyHit(o, d, 1e-6, 10, -1) {
		t.Error("lbBVH.anyHit missed the triangle")
	}
}

// A ray parallel to a slab and beside it still misses every baker's box test.
func TestBakeRayAABBBesideAParallelSlab(t *testing.T) {
	o := [3]float64{0, 1.5, 0.5}
	inv := [3]float64{1, vbakSafeInv(0), vbakSafeInv(0)}
	if vbakRayAABB(o, inv, parallelFaceMin, parallelFaceMax, 0, 10) {
		t.Error("vbakRayAABB hit a box beside the ray")
	}
	if vcolRayIntersectsAABB(o, [3]float64{1, vcolSafeInv(0), vcolSafeInv(0)}, parallelFaceMin, parallelFaceMax, 0, 10) {
		t.Error("vcolRayIntersectsAABB hit a box beside the ray")
	}
}
