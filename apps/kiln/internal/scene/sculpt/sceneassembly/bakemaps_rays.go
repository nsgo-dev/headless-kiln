package sceneassembly

import (
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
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

// bakeTracer answers the ray queries of the texels one goroutine bakes. Without a lane it traverses the BVH on the CPU; with one it hands each batch of rays to the GPU and waits for the answers.
type bakeTracer struct {
	buf  []bakeRay
	one  [1]bakeRay
	lane *bakeLane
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

// fillHemisphereRays sets rays to len(rays) deterministic cosine-weighted directions about the unit normal n from orig (Malley's method), rotated by rot, each spanning [tMin, tMax]. A direction grazing below the geometric normal g is lifted toward it instead of hitting its own face.
func fillHemisphereRays(rays []bakeRay, orig, n, g [3]float64, rot, tMin, tMax float64, any bool) {
	uAxis, vAxis := scenesculpt.OrthoBasis(n)
	invN := 1.0 / float64(len(rays))
	for i := range rays {
		u1 := (float64(i) + 0.5) * invN
		u2 := radicalInverseBase2(uint32(i))
		r := math.Sqrt(u1)
		phi := 2.0*math.Pi*u2 + rot
		lx := r * math.Cos(phi)
		ly := r * math.Sin(phi)
		lz := math.Sqrt(max(0.0, 1.0-u1))
		dir := [3]float64{
			lx*uAxis[0] + ly*vAxis[0] + lz*n[0],
			lx*uAxis[1] + ly*vAxis[1] + lz*n[1],
			lx*uAxis[2] + ly*vAxis[2] + lz*n[2],
		}
		if scenecore3.Dot3(dir, g) <= 1e-4 {
			dir = scenesculpt.Unit3([3]float64{dir[0] + 0.1*g[0], dir[1] + 0.1*g[1], dir[2] + 0.1*g[2]})
		}
		rays[i] = bakeRay{orig: orig, dir: dir, tMin: tMin, tMax: tMax, any: any}
	}
}
