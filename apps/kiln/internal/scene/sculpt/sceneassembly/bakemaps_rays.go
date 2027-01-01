package sceneassembly

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// bakeRay is one ray query of a bake and its answer: the closest hit along orig + t*dir in [tMin, tMax], or with any only whether there is one. front leaves out the triangles facing away from ref, as intersectRay's frontOnly does.
type bakeRay struct {
	orig, dir  [3]float64
	tMin, tMax float64
	any        bool
	front      bool
	ref        [3]float64

	hit scenecore1.BakeHit
	ok  bool
}

// bakeSample is one sample of a texel: where it lies on the low-poly, and the ray that projects it onto b, the high-poly it is baked from. b is nil past the last sample of a texel that takes fewer than the others.
type bakeSample struct {
	bakeRay
	b                *BakeBVH
	pos, normal, tan [3]float64
	tanSign          float64
	cageDist         float64 // from the ray's origin to the low-poly surface
	queued           bool    // for the GPU to answer
}

// bakeWork is what a bake runs for each of its items. item bakes item i with its ray queries answered by tr, marks the high-poly materials it samples in mats unless that is nil, and reports whether every ray it cast missed. aim, unless it is nil, prepares the rays rays each item starts with, which are answered together before item gets them.
type bakeWork struct {
	rays int
	aim  func(i int, s []bakeSample)
	item func(i int, s []bakeSample, tr *bakeTracer, mats []bool) bool
}

// bakeTracer answers the ray queries of the texels one goroutine bakes. Without a lane it traverses the BVH on the CPU; with one it hands each batch of rays to the GPU and waits for the answers.
type bakeTracer struct {
	buf  []bakeRay
	one  [1]bakeRay
	lane *bakeLane
	hemi bakeGather
	path pathScratch
}

// rays returns n zeroed rays to fill and trace, reusing the tracer's buffer, so the answers of an earlier batch must be read first.
func (t *bakeTracer) rays(n int) []bakeRay {
	if cap(t.buf) < n {
		t.buf = make([]bakeRay, n)
	}
	t.buf = t.buf[:n]
	clear(t.buf)
	return t.buf
}

// trace answers every ray of rays against b in place.
func (t *bakeTracer) trace(b *BakeBVH, rays []bakeRay) {
	if t.lane != nil {
		t.lane.trace(b, rays)
		return
	}
	for i := range rays {
		traceBakeRayCPU(b, &rays[i])
	}
}

// closest is intersectRay through the tracer.
func (t *bakeTracer) closest(b *BakeBVH, orig, dir [3]float64, tMin, tMax float64, front bool, ref [3]float64) (scenecore1.BakeHit, bool) {
	t.one[0] = bakeRay{orig: orig, dir: dir, tMin: tMin, tMax: tMax, front: front, ref: ref}
	t.trace(b, t.one[:])
	return t.one[0].hit, t.one[0].ok
}

// anyHit is AnyHit through the tracer.
func (t *bakeTracer) anyHit(b *BakeBVH, orig, dir [3]float64, tMin, tMax float64) bool {
	t.one[0] = bakeRay{orig: orig, dir: dir, tMin: tMin, tMax: tMax, any: true}
	t.trace(b, t.one[:])
	return t.one[0].ok
}

// traceBakeRayCPU answers r against b on the CPU, as the bake always did.
func traceBakeRayCPU(b *BakeBVH, r *bakeRay) {
	if r.any {
		r.ok = b.AnyHit(r.orig, r.dir, r.tMin, r.tMax)
		return
	}
	r.hit, r.ok = b.intersectRay(r.orig, r.dir, r.tMin, r.tMax, r.front, r.ref)
}

// fillHemisphereRays sets rays to the len(rays) directions of the hemisphere about the unit normal n, turned by rot and lifted off the geometric normal g, from orig, each spanning [tMin, tMax] and asking for its closest hit.
func fillHemisphereRays(rays []bakeRay, orig, n, g [3]float64, rot, tMin, tMax float64) {
	h := newBakeHemisphere(n, g, rot, hemisphereTable(len(rays)))
	for i := range rays {
		rays[i] = bakeRay{orig: orig, dir: h.dir(i), tMin: tMin, tMax: tMax}
	}
}
