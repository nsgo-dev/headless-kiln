package sceneassembly

import (
	"encoding/binary"
	"fmt"
	"math"
	"math/bits"
	"strconv"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

const (
	// bakeGatherSamples is the most rays one gather record makes on the GPU, and bakeGatherWords the 32-bit words their answers take.
	bakeGatherSamples = 256
	bakeGatherWords   = bakeGatherSamples / 32
	// bakeGatherCap is how many gather records one dispatch answers.
	bakeGatherCap = 8192
	// bakeGatherBytes is one gather record: four vec4s.
	bakeGatherBytes = 64
)

// bakeGatherWGSL makes the occlusion rays of a hemisphere in the shader, from one record per texel sample: (origin, tMin), (normal, tMax), (geometric normal, instance) and (first tangent, 0). An invocation traces 32 of a record's rays along the directions of bakeGather.dir and writes two words: the rays that meet a triangle, and the rays its float32 arithmetic cannot decide, which the CPU traces again. A hit counts as met only when it lies further inside its triangle and the ray's interval than the position error of slack can move it, which grows as the ray grazes the triangle; tris holds each triangle's normal at the length of its smallest height, so slack over its dot product with the direction is that error in barycentric coordinates.
var bakeGatherWGSL = `enable wgpu_ray_query;

struct GatherParams {
 count: u32,
 samples: u32,
 words: u32,
 pad: u32,
}

@group(0) @binding(0) var scene: acceleration_structure;
@group(0) @binding(1) var<uniform> params: GatherParams;
@group(0) @binding(2) var<storage, read> recs: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> roots: array<vec4<f32>>;
@group(0) @binding(4) var<storage, read> tris: array<vec4<f32>>;
@group(0) @binding(5) var<storage, read> table: array<vec4<f32>>;
@group(0) @binding(6) var<storage, read_write> found: array<u32>;

@compute @workgroup_size(` + strconv.Itoa(bakeRQWorkgroup) + `)
fn gather(@builtin(global_invocation_id) gid: vec3<u32>) {
 let k = gid.x;
 if (k >= params.count*params.words) { return; }
 let rec = (k/params.words)*4u;
 let r0 = recs[rec];
 let r1 = recs[rec+1u];
 let r2 = recs[rec+2u];
 let u = recs[rec+3u].xyz;
 let n = r1.xyz;
 let v = cross(n, u);
 let inst = u32(r2.w);
 let root = roots[inst];
 let base = u32(root.x);
 let slack = root.y;
 let mask = u32(root.w);
 let first = (k%params.words)*32u;
 let last = min(first+32u, params.samples);
 var met = 0u;
 var unsure = 0u;
 for (var i = first; i < last; i = i + 1u) {
  let bit = 1u << (i-first);
  let s = table[i];
  var dir = s.x*u + s.y*v + s.z*n;
  let side = dot(dir, r2.xyz);
  if (side <= 1.0e-4) { dir = normalize(dir + 0.1*r2.xyz); }
  var hit = false;
  var maybe = abs(side-1.0e-4) < 1.0e-6;
  var q: ray_query;
  rayQueryInitialize(&q, scene, RayDesc(RAY_FLAG_TERMINATE_ON_FIRST_HIT, mask, max(r0.w-slack, 0.0), r1.w+slack, r0.xyz, dir));
  while (rayQueryProceed(&q)) {
   let c = rayQueryGetCandidateIntersection(&q);
   if (c.kind == RAY_QUERY_INTERSECTION_TRIANGLE && c.instance_custom_data == inst) {
    let tri = tris[base + c.primitive_index].xyz;
    let facing = max(abs(dot(dir, tri)), 1.0e-30);
    let reach = slack*length(tri)/facing;
    let inside = min(min(c.barycentrics.x, c.barycentrics.y), 1.0-c.barycentrics.x-c.barycentrics.y);
    if (inside > slack/facing && c.t > r0.w+reach && c.t < r1.w-reach) {
     hit = true;
     rayQueryConfirmIntersection(&q);
    } else {
     maybe = true;
    }
   }
  }
  if (hit && abs(side-1.0e-4) >= 1.0e-6) {
   met = met | bit;
  } else if (maybe) {
   unsure = unsure | bit;
  }
 }
 found[2u*k] = met;
 found[2u*k+1u] = unsure;
}
`

// hemisphereTable returns n cosine-weighted directions about +Z by Malley's method, a stratified radius and a base-2 radical inverse angle.
func hemisphereTable(n int) [][3]float64 {
	if t, ok := hemisphereTables.Load(n); ok {
		return t.([][3]float64)
	}
	t := make([][3]float64, n)
	for i := range t {
		u := (float64(i) + 0.5) / float64(n)
		r := math.Sqrt(u)
		sin, cos := math.Sincos(2 * math.Pi * radicalInverseBase2(uint32(i)))
		t[i] = [3]float64{r * cos, r * sin, math.Sqrt(max(0, 1-u))}
	}
	got, _ := hemisphereTables.LoadOrStore(n, t)
	return got.([][3]float64)
}

var hemisphereTables sync.Map // int to [][3]float64

// bakeHemisphere is a fan of deterministic cosine-weighted directions about the unit normal n, turned about it by a texel's angle. A direction grazing below the geometric normal g is lifted toward it instead of hitting its own face.
type bakeHemisphere struct {
	n, g, u, v [3]float64
	table      [][3]float64
}

func newBakeHemisphere(n, g [3]float64, rot float64, table [][3]float64) bakeHemisphere {
	u, v := scenesculpt.OrthoBasis(n)
	sin, cos := math.Sincos(rot)
	h := bakeHemisphere{n: n, g: g, table: table}
	for k := range 3 {
		h.u[k] = cos*u[k] + sin*v[k]
		h.v[k] = cos*v[k] - sin*u[k]
	}
	return h
}

// dir returns direction i of the fan.
func (h *bakeHemisphere) dir(i int) [3]float64 {
	s := &h.table[i]
	d := [3]float64{
		s[0]*h.u[0] + s[1]*h.v[0] + s[2]*h.n[0],
		s[0]*h.u[1] + s[1]*h.v[1] + s[2]*h.n[1],
		s[0]*h.u[2] + s[1]*h.v[2] + s[2]*h.n[2],
	}
	if scenecore3.Dot3(d, h.g) <= 1e-4 {
		d = scenesculpt.Unit3([3]float64{d[0] + 0.1*h.g[0], d[1] + 0.1*h.g[1], d[2] + 0.1*h.g[2]})
	}
	return d
}

// bakeGather asks which directions of a hemisphere meet a triangle within [tMin, tMax] of orig.
type bakeGather struct {
	bakeHemisphere
	orig       [3]float64
	tMin, tMax float64
	met        []uint32 // the answer, a bit per direction
	words      [bakeGatherWords]uint32
}

// occluded reports whether direction i meets a triangle.
func (g *bakeGather) occluded(i int) bool {
	return g.met[i/32]>>(i%32)&1 != 0
}

// count returns how many directions meet a triangle.
func (g *bakeGather) count() int {
	n := 0
	for _, w := range g.met {
		n += bits.OnesCount32(w)
	}
	return n
}

// openness is the share of the directions that meet nothing.
func (g *bakeGather) openness() float64 {
	return scenesculpt.ClampF64(1-float64(g.count())*(1/float64(len(g.table))), 0, 1)
}

// traceCPU answers direction i on the CPU.
func (g *bakeGather) traceCPU(b *BakeBVH, i int) {
	if b.AnyHit(g.orig, g.dir(i), g.tMin, g.tMax) {
		g.met[i/32] |= 1 << (i % 32)
	}
}

// gather traces samples directions about the unit normal n, turned by rot, from orig against b within [tMin, tMax]. The answer is the tracer's own and lasts until its next gather.
func (t *bakeTracer) gather(b *BakeBVH, orig, n, g [3]float64, rot, tMin, tMax float64, samples int) *bakeGather {
	q := &t.hemi
	table := q.table
	if len(table) != samples {
		table = hemisphereTable(samples)
	}
	q.bakeHemisphere = newBakeHemisphere(n, g, rot, table)
	q.orig, q.tMin, q.tMax = orig, tMin, tMax
	words := (samples + 31) / 32
	if words <= len(q.words) {
		q.met = q.words[:words]
	} else {
		q.met = make([]uint32, words)
	}
	clear(q.met)
	switch {
	case t.lane == nil:
		for i := range samples {
			q.traceCPU(b, i)
		}
	case t.lane.gathers(b, samples):
		t.lane.gather(b, q)
	default:
		rays := t.rays(samples)
		for i := range rays {
			rays[i] = bakeRay{orig: orig, dir: q.dir(i), tMin: tMin, tMax: tMax, any: true}
		}
		t.trace(b, rays)
		for i := range rays {
			if rays[i].ok {
				q.met[i/32] |= 1 << (i % 32)
			}
		}
	}
	return q
}

// bakeLate is an ambient occlusion gather whose texel does not wait for it: the answer, scaled by occl, goes to place at of out.
type bakeLate struct {
	bakeGather
	b    *BakeBVH
	occl float64
	out  *bakeTexels
	at   int
}

// gatherLater asks for the gather of traceHitAO at hitPos and leaves writing the occlusion to the GPU worker. It reports false, and does nothing, when the rays are not ones the GPU makes.
func (t *bakeTracer) gatherLater(b *BakeBVH, hitPos, n, g [3]float64, rot, eps, tMax float64, samples int, occl float64, out *bakeTexels, at int) bool {
	l := t.lane
	if l == nil || samples <= 0 || len(*l.late) == cap(*l.late) || !l.gathers(b, samples) {
		return false
	}
	if len(t.hemi.table) != samples {
		t.hemi.table = hemisphereTable(samples)
	}
	*l.late = append(*l.late, bakeLate{b: b, occl: occl, out: out, at: at})
	q := &(*l.late)[len(*l.late)-1].bakeGather
	q.bakeHemisphere = newBakeHemisphere(n, g, rot, t.hemi.table)
	q.orig = [3]float64{hitPos[0] + eps*g[0], hitPos[1] + eps*g[1], hitPos[2] + eps*g[2]}
	q.tMin, q.tMax = eps, tMax
	q.met = q.words[:(samples+31)/32]
	return true
}

// bakeGatherer is the gather pass of a bakeRQ, which shares its acceleration structures, roots and triangles.
type bakeGatherer struct {
	params *gpu.Buffer
	recs   *gpu.Buffer
	table  *gpu.Buffer
	found  *gpu.Buffer
	layout *gpu.BindGroupLayout
	group  *gpu.BindGroup
	pipe   *gpu.ComputePipeline
	// samples is the count whose directions table holds.
	samples int
}

func newBakeGatherer(dev *gpu.Device, rq *bakeRQ) (gt *bakeGatherer, err error) {
	opened := &bakeGatherer{}
	gt = opened
	defer func() {
		if err != nil {
			opened.close()
			gt = nil
		}
	}()
	mod, err := gpu.CompileWGSL(bakeGatherWGSL)
	if err != nil {
		return nil, err
	}
	for _, b := range []struct {
		buf   **gpu.Buffer
		label string
		size  uint64
		usage gpu.BufferUsage
	}{
		{&gt.params, "params", 16, gpu.UsageUniform | gpu.UsageCopyDst},
		{&gt.recs, "recs", bakeGatherCap * bakeGatherBytes, gpu.UsageStorage | gpu.UsageCopyDst},
		{&gt.table, "table", bakeGatherSamples * 16, gpu.UsageStorage | gpu.UsageCopyDst},
		{&gt.found, "found", bakeGatherCap * bakeGatherWords * 8, gpu.UsageStorage | gpu.UsageCopySrc},
	} {
		if *b.buf, err = dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.bake.gather." + b.label, Size: b.size, Usage: b.usage}); err != nil {
			return nil, err
		}
	}
	if gt.layout, err = dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingAccelerationStructure},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingUniform},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 3, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 4, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 5, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 6, Visibility: gpu.StageCompute, Type: gpu.BindingStorage},
	}); err != nil {
		return nil, err
	}
	if gt.group, err = dev.CreateBindGroup(nil, gt.layout, []gpu.BindGroupEntry{
		{Binding: 0, TLAS: rq.tlas},
		{Binding: 1, Buffer: gt.params},
		{Binding: 2, Buffer: gt.recs},
		{Binding: 3, Buffer: rq.rootBuf},
		{Binding: 4, Buffer: rq.tris},
		{Binding: 5, Buffer: gt.table},
		{Binding: 6, Buffer: gt.found},
	}); err != nil {
		return nil, err
	}
	if gt.pipe, err = dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
		Label:   "kiln.bake.gather",
		Compute: gpu.ShaderStage{Module: mod, EntryPoint: "gather"},
		Layouts: []*gpu.BindGroupLayout{gt.layout},
	}); err != nil {
		return nil, err
	}
	return gt, nil
}

func (gt *bakeGatherer) close() {
	if gt.pipe != nil {
		gt.pipe.Close()
	}
	if gt.group != nil {
		gt.group.Close()
	}
	if gt.layout != nil {
		gt.layout.Close()
	}
	for _, b := range []*gpu.Buffer{gt.found, gt.table, gt.recs, gt.params} {
		if b != nil {
			b.Close()
		}
	}
}

// pack appends q's record against the BVH at root to dst.
func (q *bakeGather) pack(dst []byte, root bakeGPURoot) []byte {
	c := root.center
	for _, f := range [16]float32{
		float32(q.orig[0] - c[0]), float32(q.orig[1] - c[1]), float32(q.orig[2] - c[2]), float32(q.tMin),
		float32(q.n[0]), float32(q.n[1]), float32(q.n[2]), float32(q.tMax),
		float32(q.g[0]), float32(q.g[1]), float32(q.g[2]), root.index,
		float32(q.u[0]), float32(q.u[1]), float32(q.u[2]), 0,
	} {
		dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(f))
	}
	return dst
}

// resolve reads q's answer for record k of the words read back as found and traces what the GPU left undecided.
func (q *bakeGather) resolve(b *BakeBVH, found []byte, k int) {
	for w := range q.met {
		at := 8 * (k*len(q.met) + w)
		q.met[w] = binary.LittleEndian.Uint32(found[at:])
		for left := binary.LittleEndian.Uint32(found[at+4:]); left != 0; left &= left - 1 {
			q.traceCPU(b, 32*w+bits.TrailingZeros32(left))
		}
	}
}

// encode writes d's gather records to the GPU and appends their pass to enc.
func (gt *bakeGatherer) encode(dev *gpu.Device, enc *gpu.Encoder, d *bakeDispatch) error {
	words := (d.samples + 31) / 32
	if gt.samples != d.samples {
		table := make([]byte, 0, 16*d.samples)
		for _, s := range hemisphereTable(d.samples) {
			for _, f := range [4]float64{s[0], s[1], s[2], 0} {
				table = binary.LittleEndian.AppendUint32(table, math.Float32bits(float32(f)))
			}
		}
		dev.WriteBuffer(gt.table, 0, table)
		gt.samples = d.samples
	}
	records := len(d.records) / bakeGatherBytes
	var params [16]byte
	binary.LittleEndian.PutUint32(params[0:], uint32(records))
	binary.LittleEndian.PutUint32(params[4:], uint32(d.samples))
	binary.LittleEndian.PutUint32(params[8:], uint32(words))
	dev.WriteBuffer(gt.params, 0, params[:])
	dev.WriteBuffer(gt.recs, 0, d.records)
	pass := enc.BeginComputePass()
	defer pass.End()
	pass.SetPipeline(gt.pipe)
	pass.SetBindGroup(0, gt.group)
	return pass.Dispatch(uint32((records*words+bakeRQWorkgroup-1)/bakeRQWorkgroup), 1, 1)
}

// readBakeWords reads size bytes of buf into *out after the work submitted so far; the error is there once the device is idle.
func readBakeWords(dev *gpu.Device, buf *gpu.Buffer, size int, out *[]byte, err *error) {
	*err = fmt.Errorf("GPU buffer of %d bytes was not read back", size)
	dev.ReadBuffer(buf, 0, uint64(size), func(data []byte, e error) {
		if e == nil && len(data) != size {
			e = fmt.Errorf("GPU buffer read back %d bytes, want %d", len(data), size)
		}
		*err = e
		*out = append((*out)[:0], data...)
	})
}
