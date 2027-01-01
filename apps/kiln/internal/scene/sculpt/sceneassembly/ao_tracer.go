package sceneassembly

import (
	"context"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// AOTracer traces the ambient-occlusion rays of a texel or vertex bake against one BakeBVH, on the CPU or through the bakemaps GPU traversal. On the CPU it gives TraceHitAO's and BakeBVH.AnyHit's answers bit for bit; on the GPU every hit the shader picks is checked again in float64, as bakemaps -device gpu does, so the two differ only at rays grazing an edge.
type AOTracer struct {
	bvh *BakeBVH
	g   *bakeGPU
	// Device is the device the tracer traces on, to report as -json's device fields.
	Device rendercore.DeviceInfo
}

// AOTrace answers the rays of one item of AOTracer.Each on the tracer's device.
type AOTrace struct {
	bvh *BakeBVH
	tr  *bakeTracer
}

// HitAO is TraceHitAO on the tracer's device.
func (a AOTrace) HitAO(hitPos, nh, geomN [3]float64, aoDist, eps float64, samples, x, y, sub int) float64 {
	return traceHitAO(a.tr, a.bvh, hitPos, nh, geomN, aoDist, eps, samples, x, y, sub)
}

// Occluded counts the rays from orig along dirs that meet a triangle within [tMin, tMax], as BakeBVH.AnyHit finds them.
func (a AOTrace) Occluded(orig [3]float64, dirs [][3]float64, tMin, tMax float64) int {
	rays := a.tr.rays(len(dirs))
	for i, d := range dirs {
		rays[i] = bakeRay{orig: orig, dir: d, tMin: tMin, tMax: tMax, any: true}
	}
	a.tr.trace(a.bvh, rays)
	n := 0
	for i := range rays {
		if rays[i].ok {
			n++
		}
	}
	return n
}

// CPUAOTracer traces against bvh on the CPU.
func CPUAOTracer(bvh *BakeBVH) *AOTracer {
	return &AOTracer{bvh: bvh, Device: rendercore.CPUDeviceInfo(rendercore.DeviceCPU, "")}
}

// OpenAOTracer opens the device request (cpu, gpu or auto) names for rays against bvh, as bakemaps -device does: without a GPU that can run the traversal, auto traces on the CPU and records why, and gpu fails with rendercore.ErrNoHardwareGPU. A bvh without triangles traces on the CPU, where every ray misses at once. Close releases the GPU.
func OpenAOTracer(request string, bvh *BakeBVH) (*AOTracer, error) {
	if len(bvh.Tris) == 0 && request != rendercore.DeviceCPU {
		return &AOTracer{bvh: bvh, Device: rendercore.CPUDeviceInfo(request, "no occluding triangles to trace against")}, nil
	}
	g, info, err := openBakeGPU(request, []*BakeBVH{bvh})
	if err != nil {
		return nil, err
	}
	return &AOTracer{bvh: bvh, g: g, Device: info}, nil
}

// Diag is the diagonal of the bounds of the triangles the tracer traces against.
func (t *AOTracer) Diag() float64 {
	return t.bvh.Diag
}

// Close releases the tracer's GPU, if it has one.
func (t *AOTracer) Close() {
	if t.g != nil {
		t.g.close()
		t.g = nil
	}
}

// Each calls item for every i in [0, n), in parallel, with an AOTrace that traces on the tracer's device; items must not depend on one another. On the CPU it splits the range across the cores; on the GPU each core keeps a batch of items in flight while the calling goroutine runs their rays, so an item waits on the GPU each time it traces.
func (t *AOTracer) Each(ctx context.Context, n int, item func(i int, tr AOTrace)) error {
	if n <= 0 {
		return ctx.Err()
	}
	if t.g == nil {
		return scenesculpt.ParallelCtx(ctx, n, func(i int) {
			item(i, AOTrace{bvh: t.bvh, tr: &bakeTracer{}})
		})
	}
	_, _, _, err := t.g.each(n, bakeWork{item: func(i int, _ []bakeSample, tr *bakeTracer, _ []bool) bool {
		if ctx.Err() == nil {
			item(i, AOTrace{bvh: t.bvh, tr: tr})
		}
		return false
	}}, 0)
	if err != nil {
		return err
	}
	return ctx.Err()
}

// NewTriangleBVH builds an occlusion BakeBVH over world-space triangles, leaving out degenerate ones, which no ray can hit.
func NewTriangleBVH(tris [][3][3]float64) *BakeBVH {
	inf := math.Inf(1)
	bvh := &BakeBVH{MinB: [3]float64{inf, inf, inf}, MaxB: [3]float64{-inf, -inf, -inf}}
	for _, v := range tris {
		tri := BakeTri{V0: v[0], V1: v[1], V2: v[2], Extra: -1, second: -1}
		fn := scenecore3.Cross3(scenecore3.Sub3(v[1], v[0]), scenecore3.Sub3(v[2], v[0]))
		if scenesculpt.Norm3(fn) < 1e-20 {
			continue
		}
		tri.Fn = scenesculpt.Unit3(fn)
		for k := range 3 {
			bvh.MinB[k] = min(bvh.MinB[k], v[0][k], v[1][k], v[2][k])
			bvh.MaxB[k] = max(bvh.MaxB[k], v[0][k], v[1][k], v[2][k])
		}
		bvh.Tris = append(bvh.Tris, tri)
	}
	if len(bvh.Tris) == 0 {
		bvh.MinB, bvh.MaxB = [3]float64{}, [3]float64{}
		return bvh
	}
	bvh.Diag = scenesculpt.Norm3(scenecore3.Sub3(bvh.MaxB, bvh.MinB))
	bvh.TriIndices = upTo(len(bvh.Tris))
	return bvh
}
