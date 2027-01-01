package sceneassembly

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/nsgo/gpu"
)

// bakeRQWGSL traces the ray records bakeGPUWGSL takes with native ray queries, one BLAS per BVH, and answers them in the same 32-bit form as bakeGPUWGSL's hit texture: the index of the triangle it picks plus one in the low 24 bits, 0 for none, and a top byte of zero when another candidate lies within the tie slack of the closest hit. Every candidate reaches the shader, which keeps the closest itself, so it can leave out triangles facing away from the ray's ref and flag ties as bakeGPUWGSL does; a ray's tag picks its BVH's instance, whose root holds where its triangles start in tris, its slack, its tie slack and its instance mask. A triangle there is its face normal, as long as the triangle's smallest height, and its index into the BVH's Tris.
const bakeRQWGSL = `enable wgpu_ray_query;

struct BakeParams {
 count: u32,
 stride: u32,
 pad0: u32,
 pad1: u32,
}

@group(0) @binding(0) var scene: acceleration_structure;
@group(0) @binding(1) var<uniform> params: BakeParams;
@group(0) @binding(2) var<storage, read> rays: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> roots: array<vec4<f32>>;
@group(0) @binding(4) var<storage, read> tris: array<vec4<f32>>;
@group(0) @binding(5) var<storage, read_write> hits: array<u32>;

@compute @workgroup_size(64)
fn trace(@builtin(global_invocation_id) gid: vec3<u32>) {
 let k = gid.y*params.stride + gid.x;
 if (k >= params.count) { return; }
 let r0 = rays[k*3u];
 if (r0.w < 0.0) {
  hits[k] = 0xFF000000u;
  return;
 }
 let r1 = rays[k*3u+1u];
 let r2 = rays[k*3u+2u];
 let anyHit = r2.w < 0.0;
 let front = dot(r2.xyz, r2.xyz) > 0.0;
 let inst = u32(select(r2.w, -r2.w-1.0, anyHit));
 let root = roots[inst];
 let base = u32(root.x);
 let slack = root.y;
 let tie = root.z;
 var best = r1.w + slack;
 var near = 3.0e38;
 var id = 0u;
 var q: ray_query;
 rayQueryInitialize(&q, scene, RayDesc(select(RAY_FLAG_NONE, RAY_FLAG_TERMINATE_ON_FIRST_HIT, anyHit), u32(root.w), max(r0.w - slack, 0.0), best + tie, r0.xyz, r1.xyz));
 while (rayQueryProceed(&q)) {
  let c = rayQueryGetCandidateIntersection(&q);
  if (c.kind != RAY_QUERY_INTERSECTION_TRIANGLE || c.instance_custom_data != inst) { continue; }
  let tri = tris[base + c.primitive_index];
  if (front && dot(tri.xyz, r2.xyz) < -0.0505*length(tri.xyz)) { continue; }
  let d = c.t;
  if (d > best + tie) { continue; }
  if (d > best) {
   near = min(near, d);
   continue;
  }
  if (id != 0u) { near = min(near, best); }
  best = d;
  id = u32(tri.w) + 1u;
  if (anyHit) { rayQueryConfirmIntersection(&q); }
 }
 let tied = id != 0u && near - best <= tie;
 hits[k] = id | select(0xFF000000u, 0u, tied);
}
`

// bakeRQWorkgroup is bakeRQWGSL's workgroup size.
const bakeRQWorkgroup = 64

// bakeRQ is the ray-query traversal of a bake: one BLAS per BVH, relative to the BVH's centre as bakeGPUTree stores it, in a TLAS of identity instances.
type bakeRQ struct {
	verts   []*gpu.Buffer
	blases  []*gpu.BLAS
	tlas    *gpu.TLAS
	params  *gpu.Buffer
	rootBuf *gpu.Buffer
	tris    *gpu.Buffer
	hits    *gpu.Buffer
	layout  *gpu.BindGroupLayout
	group   *gpu.BindGroup
	pipe    *gpu.ComputePipeline
	gather  *bakeGatherer
}

// newBakeRQ builds g's BVHs into acceleration structures on g's device and replaces g.roots with their instances, so g.pack tags each ray with its BVH's instance.
func newBakeRQ(g *bakeGPU, bvhs []*BakeBVH) (rq *bakeRQ, err error) {
	dev := g.dev
	opened := &bakeRQ{}
	rq = opened
	defer func() {
		if err != nil {
			// Returning a nil rq has cleared it by now.
			opened.close()
			rq = nil
		}
	}()
	mod, err := gpu.CompileWGSL(bakeRQWGSL)
	if err != nil {
		return nil, err
	}
	var (
		roots     = make(map[*BakeBVH]bakeGPURoot, len(bvhs))
		rootBytes []byte
		triBytes  []byte
		instances []gpu.TLASInstance
	)
	f32 := func(dst []byte, fs ...float64) []byte {
		for _, f := range fs {
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(float32(f)))
		}
		return dst
	}
	for _, b := range bvhs {
		if _, ok := roots[b]; ok || len(b.TriIndices) == 0 {
			continue
		}
		if len(b.Tris) >= bakeGPUMaxIndex-1 {
			return nil, fmt.Errorf("the high-poly mesh has %d triangles, more than the GPU traversal indexes", len(b.Tris))
		}
		inst := len(instances)
		c := [3]float64{(b.MinB[0] + b.MaxB[0]) / 2, (b.MinB[1] + b.MaxB[1]) / 2, (b.MinB[2] + b.MaxB[2]) / 2}
		reach := max(b.Diag, 1e-4)
		mask := uint8(1) << (inst % 8)
		rootBytes = f32(rootBytes, float64(len(triBytes)/16), bakeGPUSlack*reach, bakeGPUTieSlack*reach, float64(mask))
		// A BVH holds the triangles TriIndices lists, a part's BVH a few of the Tris it shares with the whole.
		verts := make([]byte, 0, len(b.TriIndices)*36)
		for _, ti := range b.TriIndices {
			t := &b.Tris[ti]
			verts = f32(verts, t.V0[0]-c[0], t.V0[1]-c[1], t.V0[2]-c[2], t.V1[0]-c[0], t.V1[1]-c[1], t.V1[2]-c[2], t.V2[0]-c[0], t.V2[1]-c[1], t.V2[2]-c[2])
			e1, e2, e3 := scenecore3.Sub3(t.V1, t.V0), scenecore3.Sub3(t.V2, t.V0), scenecore3.Sub3(t.V2, t.V1)
			n := scenecore3.Cross3(e1, e2)
			longest := math.Sqrt(max(scenecore3.Dot3(e1, e1), scenecore3.Dot3(e2, e2), scenecore3.Dot3(e3, e3)))
			triBytes = f32(triBytes, n[0]/longest, n[1]/longest, n[2]/longest, float64(ti))
		}
		vb, verr := dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.rq.verts", Usage: gpu.UsageVertex, Data: verts})
		if verr != nil {
			return nil, verr
		}
		rq.verts = append(rq.verts, vb)
		blas, berr := dev.CreateBLAS(nil, gpu.BLASDesc{
			Label: "kiln.bake.rq.blas",
			Flags: gpu.AccelBuildPreferFastTrace,
			Geometries: []gpu.BLASTriangleGeometry{{
				VertexBuffer: vb,
				VertexCount:  uint32(len(b.TriIndices) * 3),
				VertexFormat: gpu.VertexFloat32x3,
				Flags:        gpu.AccelGeometryNoDuplicateAnyHit,
			}},
		})
		if berr != nil {
			return nil, berr
		}
		rq.blases = append(rq.blases, blas)
		instances = append(instances, gpu.TLASInstance{
			BLAS:        blas,
			Transform:   gpu.IdentityTransform(),
			CustomIndex: uint32(inst),
			Mask:        mask,
			Flags:       gpu.AccelInstanceTriangleCullDisable | gpu.AccelInstanceForceNonOpaque,
		})
		roots[b] = bakeGPURoot{index: float32(inst), center: c}
	}
	if len(instances) == 0 {
		return nil, fmt.Errorf("the high-poly mesh has no triangles")
	}
	if rq.tlas, err = dev.CreateTLAS(nil, gpu.TLASDesc{Label: "kiln.bake.rq.tlas", Flags: gpu.AccelBuildPreferFastTrace, MaxInstances: uint32(len(instances))}); err != nil {
		return nil, err
	}
	enc := dev.BeginEncoder()
	for _, b := range rq.blases {
		if err := enc.BuildBLAS(b); err != nil {
			return nil, err
		}
	}
	if err := enc.BuildTLAS(rq.tlas, instances); err != nil {
		return nil, err
	}
	dev.Submit(enc.Finish())
	g.hw.WaitIdle()
	if err := g.hw.LastError(); err != nil {
		return nil, err
	}
	if rq.params, err = dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.rq.params", Size: 16, Usage: gpu.UsageUniform | gpu.UsageCopyDst}); err != nil {
		return nil, err
	}
	if rq.rootBuf, err = dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.rq.roots", Usage: gpu.UsageStorage, Data: rootBytes}); err != nil {
		return nil, err
	}
	if rq.tris, err = dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.rq.tris", Usage: gpu.UsageStorage, Data: triBytes}); err != nil {
		return nil, err
	}
	if rq.hits, err = dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.rq.hits", Size: bakeGPUCap * 4, Usage: gpu.UsageStorage | gpu.UsageCopySrc}); err != nil {
		return nil, err
	}
	if rq.layout, err = dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingAccelerationStructure},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingUniform},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 3, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 4, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 5, Visibility: gpu.StageCompute, Type: gpu.BindingStorage},
	}); err != nil {
		return nil, err
	}
	if rq.group, err = dev.CreateBindGroup(nil, rq.layout, []gpu.BindGroupEntry{
		{Binding: 0, TLAS: rq.tlas},
		{Binding: 1, Buffer: rq.params},
		{Binding: 2, Buffer: g.rays},
		{Binding: 3, Buffer: rq.rootBuf},
		{Binding: 4, Buffer: rq.tris},
		{Binding: 5, Buffer: rq.hits},
	}); err != nil {
		return nil, err
	}
	if rq.pipe, err = dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
		Label:   "kiln.bake.rq",
		Compute: gpu.ShaderStage{Module: mod, EntryPoint: "trace"},
		Layouts: []*gpu.BindGroupLayout{rq.layout},
	}); err != nil {
		return nil, err
	}
	if rq.gather, err = newBakeGatherer(dev, rq); err != nil {
		return nil, err
	}
	g.roots = roots
	return rq, nil
}

// close releases the acceleration structures and buffers; the renderer stays with the bakeGPU.
func (rq *bakeRQ) close() {
	if rq.gather != nil {
		rq.gather.close()
	}
	if rq.pipe != nil {
		rq.pipe.Close()
	}
	if rq.group != nil {
		rq.group.Close()
	}
	if rq.layout != nil {
		rq.layout.Close()
	}
	for _, b := range []*gpu.Buffer{rq.hits, rq.tris, rq.rootBuf, rq.params} {
		if b != nil {
			b.Close()
		}
	}
	if rq.tlas != nil {
		rq.tlas.Close()
	}
	for _, b := range rq.blases {
		b.Close()
	}
	for _, b := range rq.verts {
		b.Close()
	}
}

// dispatch traces the rays of d.input, already in g.rays, into d.out, four bytes per slot as bakeGPUPick reads them, and answers the gather records of d into d.found.
func (rq *bakeRQ) dispatch(g *bakeGPU, d *bakeDispatch) error {
	enc := g.dev.BeginEncoder()
	slots := len(d.input) / bakeGPURayBytes
	if slots > 0 {
		groups := uint32((slots + bakeRQWorkgroup - 1) / bakeRQWorkgroup)
		var params [16]byte
		binary.LittleEndian.PutUint32(params[0:], uint32(slots))
		binary.LittleEndian.PutUint32(params[4:], groups*bakeRQWorkgroup)
		g.dev.WriteBuffer(rq.params, 0, params[:])
		pass := enc.BeginComputePass()
		pass.SetPipeline(rq.pipe)
		pass.SetBindGroup(0, rq.group)
		err := pass.Dispatch(groups, 1, 1)
		pass.End()
		if err != nil {
			return err
		}
	}
	if len(d.records) > 0 {
		if err := rq.gather.encode(g.dev, enc, d); err != nil {
			return err
		}
	}
	g.dev.Submit(enc.Finish())
	var hitErr, foundErr error
	if slots > 0 {
		readBakeWords(g.dev, rq.hits, 4*slots, &d.out, &hitErr)
	}
	if records := len(d.records) / bakeGatherBytes; records > 0 {
		readBakeWords(g.dev, rq.gather.found, 8*records*((d.samples+31)/32), &d.found, &foundErr)
	}
	g.hw.WaitIdle()
	return errors.Join(g.hw.LastError(), hitErr, foundErr)
}
