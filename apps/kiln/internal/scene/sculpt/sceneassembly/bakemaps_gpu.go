package sceneassembly

import (
	"encoding/binary"
	"errors"
	"fmt"
	"iter"
	"math"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

// NSGo Game's batched ray query, lightbake.BVH.TraceBatch from https://github.com/nsgo-dev/nsgo-game/issues/4453, traces one double-sided float32 BVH in a fragment shader and has no per-ray facing test, tie flags or ray queries, so the bake keeps its own traversal of its float64 BVHs.

const (
	// bakeGPUWidth is how many rays one row of the hit texture answers, and bakeGPURows the rows of the largest one, so one dispatch traces up to bakeGPUCap rays.
	bakeGPUWidth = 256
	bakeGPURows  = 256
	bakeGPUCap   = bakeGPUWidth * bakeGPURows
	// bakeGPURayBytes is one ray record: three vec4s.
	bakeGPURayBytes = 48
	// bakeGPULanes is how many texels one worker keeps in flight, each waiting on its own batch of rays.
	bakeGPULanes = 512
	// bakeGPUSlack widens, relative to a BVH's size, the boxes and ray intervals the shader tests in float32, and bakeGPUBarySlack its barycentric bounds, so it misses almost no hit the CPU finds in float64; every hit it picks is checked again on the CPU. Positions reach the shader relative to the BVH's centre, so their float32 error scales with the BVH's size wherever it sits.
	bakeGPUSlack     = 1e-6
	bakeGPUBarySlack = 1e-4
	// bakeGPUTieSlack is, relative like bakeGPUSlack, how close the shader's float32 distances of two candidate triangles may come before it flags the closest hit as a tie, which the CPU then breaks by traversing in float64.
	bakeGPUTieSlack = 4e-6
	// bakeGPUEdge is how close, in barycentric coordinates, a closest hit the GPU picks may come to an edge of its triangle before the CPU traverses again to break the tie.
	bakeGPUEdge = 1e-6
	// bakeGPUMaxIndex is the largest index the tree stores exactly in a float32.
	bakeGPUMaxIndex = 1 << 24
)

// bakeRayQuery lets tests hold a bake on a GPU with ray queries to the fragment-shader traversal.
var bakeRayQuery = true

// errBakeGPUStopped ends the workers still running after another one failed.
var errBakeGPUStopped = errors.New("bakemaps: GPU bake stopped")

// bakeGPUWGSL traces one ray per fragment through the tree and writes the index of the triangle it picks plus one, 0 for none, into the RGB bytes of the hit texture, and zeroes the alpha byte when another candidate lies within the tie slack of the closest hit. A ray is (origin, tMin), (direction, tMax), (ref, tag): a negative tMin is an empty slot, a tag below zero asks for any hit in the tree at -tag-1 and one at or above zero for the closest hit in the tree at tag, leaving out triangles facing away from a non-zero ref.
var bakeGPUWGSL = `
@group(0) @binding(0) var<storage, read> tree: array<vec4<f32>>;
@group(0) @binding(1) var<storage, read> rays: array<vec4<f32>>;

@vertex
fn vs_main(@builtin(vertex_index) i: u32) -> @builtin(position) vec4<f32> {
 return vec4<f32>(f32((i << 1u) & 2u)*2.0-1.0, f32(i & 2u)*2.0-1.0, 0.0, 1.0);
}

@fragment
fn fs_main(@builtin(position) p: vec4<f32>) -> @location(0) vec4<f32> {
 let idx = (u32(p.y)*` + strconv.Itoa(bakeGPUWidth) + `u + u32(p.x))*3u;
 let r0 = rays[idx];
 if (r0.w < 0.0) { return vec4<f32>(0.0, 0.0, 0.0, 1.0); }
 let r1 = rays[idx+1u];
 let r2 = rays[idx+2u];
 let anyHit = r2.w < 0.0;
 let front = dot(r2.xyz, r2.xyz) > 0.0;
 let root = u32(select(r2.w, -r2.w-1.0, anyHit));
 let head = tree[root];
 let end = u32(head.x);
 let slack = head.y;
 let bary = head.z;
 let tie = head.w;
 let o = r0.xyz;
 let dir = r1.xyz;
 // Three scalar selects, not one over vectors: NSGo lowers an f32 vector select with a bool-vector condition to mix, which turns every lane to 0 or NaN on AMD GPUs (https://github.com/nsgo-dev/nsgo/issues/5629).
 let inv = vec3<f32>(select(1e30, 1.0/dir.x, abs(dir.x) > 1e-30), select(1e30, 1.0/dir.y, abs(dir.y) > 1e-30), select(1e30, 1.0/dir.z, abs(dir.z) > 1e-30));
 let tMin = r0.w - slack;
 var best = r1.w + slack;
 var near = 3.0e38;
 var id = 0u;
 var i = root + 1u;
 loop {
  if (i >= end) { break; }
  let lo = tree[i];
  let hi = tree[i+1u];
  let a = (lo.xyz-o)*inv;
  let b = (hi.xyz-o)*inv;
  let mn = min(a, b);
  let mx = max(a, b);
  // A miss skips the subtree in an if-else, not with a continue: the AMD Metal compiler ends the outer loop the first time the inner one ends when both loops continue and the inner continue sits inside an if (https://github.com/nsgo-dev/nsgo/issues/5650).
  if (max(max(mn.x, mn.y), max(mn.z, tMin)) > min(min(mx.x, mx.y), min(mx.z, best + tie))) {
   i = u32(lo.w);
  } else {
   i = i + 2u;
   let stop = i + u32(hi.w)*3u;
   loop {
    if (i >= stop) { break; }
    let v0 = tree[i];
    let e1 = tree[i+1u].xyz;
    let e2 = tree[i+2u].xyz;
    i = i + 3u;
    if (front) {
     let n = cross(e1, e2);
     if (dot(n, r2.xyz) < -0.0505*length(n)) { continue; }
    }
    let pv = cross(dir, e2);
    let det = dot(e1, pv);
    let tv = o - v0.xyz;
    let u = dot(tv, pv)/det;
    let q = cross(tv, e1);
    let v = dot(dir, q)/det;
    let d = dot(e2, q)/det;
    if (u >= -bary && v >= -bary && u+v <= 1.0+bary && d >= tMin && d <= best + tie) {
     if (d > best) {
      near = min(near, d);
      continue;
     }
     if (id != 0u) { near = min(near, best); }
     best = d;
     id = u32(v0.w) + 1u;
     if (anyHit) { i = end; break; }
    }
   }
  }
 }
 let tied = id != 0u && near - best <= tie;
 return vec4<f32>(f32(id & 255u), f32((id >> 8u) & 255u), f32((id >> 16u) & 255u), select(255.0, 0.0, tied))/255.0;
}
`

// bakeGPU traces a bake's rays on the hardware GPU. A fragment shader traverses each ray's BVH in float32 with a little slack and reports the triangle it picks; the CPU intersects that triangle again in float64 and keeps it when it agrees, and traverses the BVH itself when it does not, and also when the shader flags a tie between candidates closer than its float32 precision, so a hit the GPU reports differs from a -device cpu bake's only when float32 error makes the shader miss the CPU's closest triangle, as at a ray grazing it or its edge, and report one behind it or none.
type bakeGPU struct {
	hw      *gpu.HardwareRenderer
	dev     *gpu.Device
	roots   map[*BakeBVH]bakeGPURoot
	geom    *gpu.Buffer
	rays    *gpu.Buffer
	layout  *gpu.BindGroupLayout
	group   *gpu.BindGroup
	pipe    *gpu.Pipeline
	targets []*gpu.Texture // hit textures 1, 2, 4, ... bakeGPURows rows high
	// rq traces the rays with native ray queries instead of the fragment shader, on a GPU that has them.
	rq *bakeRQ
}

// bakeGPURoot is where a BVH's header sits in the tree, and the centre its positions are stored relative to.
type bakeGPURoot struct {
	index  float32
	center [3]float64
}

// newBakeGPU uploads bvhs to hw and prepares the traversal, with ray queries when rayQuery is set and they work on hw and in the fragment shader otherwise, taking over hw: it is closed on failure and by close.
func newBakeGPU(hw *gpu.HardwareRenderer, bvhs []*BakeBVH, rayQuery bool) (g *bakeGPU, err error) {
	opened := &bakeGPU{hw: hw, dev: hw.Device()}
	g = opened
	defer func() {
		if err != nil {
			// Returning a nil g has cleared it by now.
			opened.close()
			g = nil
		}
	}()
	if !g.dev.Features().StorageBuffers {
		return nil, errors.New("the bake's GPU traversal needs fragment storage buffers")
	}
	if g.rays, err = g.dev.CreateBuffer(nil, gpu.BufferDesc{Size: bakeGPUCap * bakeGPURayBytes, Usage: gpu.UsageStorage | gpu.UsageCopyDst}); err != nil {
		return nil, err
	}
	if rayQuery {
		// A GPU whose ray queries fail to build still traverses in the fragment shader.
		if g.rq, err = newBakeRQ(g, bvhs); err == nil {
			return g, nil
		}
	}
	tree, roots, err := bakeGPUTree(bvhs)
	if err != nil {
		return nil, err
	}
	g.roots = roots
	if lim := g.dev.Limits(); uint64(len(tree)) > lim.MaxStorageBufferBindingSize || uint64(len(tree)) > lim.MaxBufferSize {
		return nil, fmt.Errorf("the high-poly BVH takes %d bytes, more than the GPU binds in one storage buffer", len(tree))
	}
	mod, err := gpu.CompileWGSL(bakeGPUWGSL)
	if err != nil {
		return nil, err
	}
	if g.geom, err = g.dev.CreateBuffer(nil, gpu.BufferDesc{Size: uint64(len(tree)), Usage: gpu.UsageStorage, Data: tree}); err != nil {
		return nil, err
	}
	for rows := 1; rows <= bakeGPURows; rows *= 2 {
		tex, terr := g.dev.CreateTexture(nil, gpu.TextureDesc{Width: bakeGPUWidth, Height: uint32(rows), Format: gpu.FormatRGBA8Unorm, Usage: gpu.TextureRenderAttachment | gpu.TextureCopySrc})
		if terr != nil {
			return nil, terr
		}
		g.targets = append(g.targets, tex)
	}
	if g.layout, err = g.dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageFragment, Type: gpu.BindingStorageRead},
		{Binding: 1, Visibility: gpu.StageFragment, Type: gpu.BindingStorageRead},
	}); err != nil {
		return nil, err
	}
	if g.group, err = g.dev.CreateBindGroup(nil, g.layout, []gpu.BindGroupEntry{{Binding: 0, Buffer: g.geom}, {Binding: 1, Buffer: g.rays}}); err != nil {
		return nil, err
	}
	if g.pipe, err = g.dev.CreatePipeline(nil, gpu.PipelineDesc{
		Vertex:      gpu.ShaderStage{Module: mod, EntryPoint: "vs_main"},
		Fragment:    gpu.ShaderStage{Module: mod, EntryPoint: "fs_main"},
		Layouts:     []*gpu.BindGroupLayout{g.layout},
		Primitive:   gpu.PrimitiveState{Topology: gpu.TopologyTriangleList, CullMode: gpu.CullNone},
		Targets:     []gpu.ColorTargetState{{Format: gpu.FormatRGBA8Unorm, WriteMask: gpu.ColorWriteAll}},
		SampleCount: 1,
	}); err != nil {
		return nil, err
	}
	return g, nil
}

// close releases the GPU resources and the renderer.
func (g *bakeGPU) close() {
	if g.rq != nil {
		g.rq.close()
	}
	if g.pipe != nil {
		g.pipe.Close()
	}
	if g.group != nil {
		g.group.Close()
	}
	if g.layout != nil {
		g.layout.Close()
	}
	for _, t := range g.targets {
		t.Close()
	}
	if g.rays != nil {
		g.rays.Close()
	}
	if g.geom != nil {
		g.geom.Close()
	}
	g.hw.Close()
}

// bakeGPUTree lays bvhs out as one array of vec4s for bakeGPUWGSL, returning each BVH's header index and the centre its positions are relative to. A header is (end, slack, barycentric slack, tie slack); its nodes follow in preorder as (min - slack, index past the subtree) and (max + slack, triangle count), each leaf followed by its triangles as (v0, index into Tris), (e1, 0) and (e2, 0), so a ray that misses a box jumps past the whole subtree.
func bakeGPUTree(bvhs []*BakeBVH) ([]byte, map[*BakeBVH]bakeGPURoot, error) {
	var buf []byte
	vec4 := func(x, y, z, w float64) {
		for _, f := range [4]float64{x, y, z, w} {
			buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(float32(f)))
		}
	}
	roots := make(map[*BakeBVH]bakeGPURoot, len(bvhs))
	for _, b := range bvhs {
		if _, ok := roots[b]; ok {
			continue
		}
		if len(b.Tris) >= bakeGPUMaxIndex-1 {
			return nil, nil, fmt.Errorf("the high-poly mesh has %d triangles, more than the GPU traversal indexes", len(b.Tris))
		}
		// Storing positions relative to the centre keeps their float32 error to the BVH's size, which far from the origin would otherwise swamp a grazing ray's barycentric slack.
		c := [3]float64{(b.MinB[0] + b.MaxB[0]) / 2, (b.MinB[1] + b.MaxB[1]) / 2, (b.MinB[2] + b.MaxB[2]) / 2}
		reach := max(b.Diag, 1e-4)
		slack := bakeGPUSlack * reach
		root := len(buf) / 16
		vec4(0, slack, bakeGPUBarySlack, bakeGPUTieSlack*reach)
		var visit func(int)
		visit = func(ni int) {
			n := &b.Nodes[ni]
			at := len(buf)
			vec4(n.MinB[0]-c[0]-slack, n.MinB[1]-c[1]-slack, n.MinB[2]-c[2]-slack, 0)
			vec4(n.MaxB[0]-c[0]+slack, n.MaxB[1]-c[1]+slack, n.MaxB[2]-c[2]+slack, float64(n.Count))
			if n.Count > 0 {
				for _, ti := range b.TriIndices[n.Left : n.Left+n.Count] {
					t := &b.Tris[ti]
					vec4(t.V0[0]-c[0], t.V0[1]-c[1], t.V0[2]-c[2], float64(ti))
					vec4(t.E1[0], t.E1[1], t.E1[2], 0)
					vec4(t.E2[0], t.E2[1], t.E2[2], 0)
				}
			} else {
				visit(n.Left)
				visit(n.Right)
			}
			binary.LittleEndian.PutUint32(buf[at+12:], math.Float32bits(float32(len(buf)/16)))
		}
		if len(b.Nodes) > 0 {
			visit(0)
		}
		binary.LittleEndian.PutUint32(buf[root*16:], math.Float32bits(float32(len(buf)/16)))
		if len(buf)/16 >= bakeGPUMaxIndex {
			return nil, nil, errors.New("the high-poly BVH is larger than the GPU traversal indexes")
		}
		roots[b] = bakeGPURoot{index: float32(root), center: c}
	}
	return buf, roots, nil
}

// bakeLane is one texel in flight on a GPU worker: a coroutine baking texels, suspended while the GPU answers its rays.
type bakeLane struct {
	next    func() (struct{}, bool)
	stop    func()
	yield   func(struct{}) bool
	stopped bool
	waiting bool
	b       *BakeBVH
	rays    []bakeRay
}

// trace hands rays to the worker and waits until they are answered. After the worker stops the lane, rays stay unanswered: misses whose texel is thrown away.
func (l *bakeLane) trace(b *BakeBVH, rays []bakeRay) {
	if len(rays) == 0 || l.stopped {
		return
	}
	l.b, l.rays = b, rays
	if !l.yield(struct{}{}) {
		l.stopped = true
	}
}

// bakeDispatch is one batch of rays a worker sends the goroutine that owns the GPU.
type bakeDispatch struct {
	input []byte
	n     int
	lanes []int
	out   []byte
	err   error
	done  chan struct{}
}

// bakeWorkerResult is what one GPU worker's texels add up to.
type bakeWorkerResult struct {
	misses, hits int
	mats         []bool
	err          error
}

// bake runs bakeTexel over every covered texel of the size x size atlas owner covers, on one worker per core that keeps bakeGPULanes texels in flight, while the calling goroutine runs their ray batches on the GPU one at a time. It returns how many texels missed and hit and, with wantMats, which of the nMats high-poly materials they sampled.
func (g *bakeGPU) bake(size int, owner []int32, bakeTexel func(x, y int, tr *bakeTracer, mats []bool) bool, nMats int, wantMats bool) (misses, hits int, mats []bool, err error) {
	var texels []int32
	for o, own := range owner {
		if own != scenesculpt.AtlasUncovered {
			texels = append(texels, int32(o))
		}
	}
	if wantMats {
		mats = make([]bool, nMats)
	}
	workers := max(1, min(runtime.GOMAXPROCS(0), (len(texels)+bakeGPULanes-1)/bakeGPULanes))
	var (
		next    atomic.Int64
		failed  atomic.Bool
		wg      sync.WaitGroup
		reqs    = make(chan *bakeDispatch)
		results = make([]bakeWorkerResult, workers)
	)
	for w := range workers {
		wg.Go(func() {
			results[w] = g.work(texels, size, &next, &failed, reqs, bakeTexel, nMats, wantMats)
		})
	}
	go func() {
		wg.Wait()
		close(reqs)
	}()
	for d := range reqs {
		d.err = g.dispatch(d)
		d.done <- struct{}{}
	}
	for _, r := range results {
		if r.err != nil && (err == nil || errors.Is(err, errBakeGPUStopped)) {
			err = r.err
		}
		misses += r.misses
		hits += r.hits
		for i, m := range r.mats {
			mats[i] = mats[i] || m
		}
	}
	if err != nil {
		return 0, 0, nil, fmt.Errorf("bakemaps: GPU: %w", err)
	}
	return misses, hits, mats, nil
}

// work is one GPU worker: it resumes every lane whose rays are answered, packs the batches the lanes then wait on into one dispatch, sends it to the GPU and answers the rays from the triangles the GPU picked.
func (g *bakeGPU) work(texels []int32, size int, next *atomic.Int64, failed *atomic.Bool, reqs chan<- *bakeDispatch, bakeTexel func(x, y int, tr *bakeTracer, mats []bool) bool, nMats int, wantMats bool) (r bakeWorkerResult) {
	if wantMats {
		r.mats = make([]bool, nMats)
	}
	lanes := make([]bakeLane, bakeGPULanes)
	for i := range lanes {
		l := &lanes[i]
		l.next, l.stop = iter.Pull(func(yield func(struct{}) bool) {
			l.yield = yield
			tr := &bakeTracer{lane: l}
			for !l.stopped {
				k := next.Add(1) - 1
				if k >= int64(len(texels)) {
					return
				}
				o := int(texels[k])
				if bakeTexel(o%size, o/size, tr, r.mats) {
					r.misses++
				} else {
					r.hits++
				}
			}
		})
	}
	defer func() {
		for i := range lanes {
			lanes[i].stop()
		}
	}()
	d := &bakeDispatch{done: make(chan struct{}, 1)}
	for {
		for i := range lanes {
			l := &lanes[i]
			for l.next != nil && !l.waiting {
				if _, ok := l.next(); !ok {
					l.next = nil
					break
				}
				if _, ok := g.roots[l.b]; ok && len(l.rays) <= bakeGPUCap {
					l.waiting = true
					break
				}
				// A batch the GPU cannot take is answered on the CPU at once.
				for j := range l.rays {
					traceBakeRayCPU(l.b, &l.rays[j])
				}
			}
		}
		d.input, d.lanes, d.n = d.input[:0], d.lanes[:0], 0
		for i := range lanes {
			l := &lanes[i]
			if !l.waiting || d.n+len(l.rays) > bakeGPUCap {
				continue
			}
			d.input = g.pack(d.input, l.b, l.rays)
			d.lanes = append(d.lanes, i)
			d.n += len(l.rays)
		}
		if len(d.lanes) == 0 {
			return r
		}
		if failed.Load() {
			r.err = errBakeGPUStopped
			return r
		}
		d.input = padBakeDispatch(d.input)
		reqs <- d
		<-d.done
		if d.err != nil {
			failed.Store(true)
			r.err = d.err
			return r
		}
		k := 0
		for _, i := range d.lanes {
			l := &lanes[i]
			for j := range l.rays {
				id, tied := bakeGPUPick(d.out, k)
				resolveBakeRay(l.b, &l.rays[j], id, tied)
				k++
			}
			l.waiting = false
		}
	}
}

// pack appends the records of rays against b to dst.
func (g *bakeGPU) pack(dst []byte, b *BakeBVH, rays []bakeRay) []byte {
	root := g.roots[b]
	c := root.center
	for i := range rays {
		r := &rays[i]
		var ref [3]float64
		if r.front && !r.any {
			ref = r.ref
		}
		tag := root.index
		if r.any {
			tag = -root.index - 1
		}
		for _, f := range [12]float32{
			float32(r.orig[0] - c[0]), float32(r.orig[1] - c[1]), float32(r.orig[2] - c[2]), float32(r.tMin),
			float32(r.dir[0]), float32(r.dir[1]), float32(r.dir[2]), float32(r.tMax),
			float32(ref[0]), float32(ref[1]), float32(ref[2]), tag,
		} {
			dst = binary.LittleEndian.AppendUint32(dst, math.Float32bits(f))
		}
	}
	return dst
}

// padBakeDispatch appends empty slots to the ray records of input up to the slots of the smallest hit texture that holds them.
func padBakeDispatch(input []byte) []byte {
	var empty [bakeGPURayBytes]byte
	binary.LittleEndian.PutUint32(empty[12:], math.Float32bits(-1))
	slots := bakeGPUWidth
	for slots*bakeGPURayBytes < len(input) {
		slots *= 2
	}
	for len(input) < slots*bakeGPURayBytes {
		input = append(input, empty[:]...)
	}
	return input
}

// bakeGPUPick decodes the triangle the GPU picked for slot k of a hit texture read back as out, -1 for none, and whether it flagged the pick as a tie.
func bakeGPUPick(out []byte, k int) (id int, tied bool) {
	px := out[4*k:]
	return int(px[0]) | int(px[1])<<8 | int(px[2])<<16 - 1, px[3] == 0
}

// dispatch traces d's rays on the GPU into d.out, four bytes per slot: an RGBA8 texel of the fragment shader's hit texture, or a word of the ray queries' hit buffer in the same layout.
func (g *bakeGPU) dispatch(d *bakeDispatch) error {
	slots := len(d.input) / bakeGPURayBytes
	g.dev.WriteBuffer(g.rays, 0, d.input)
	if g.rq != nil {
		var err error
		d.out, err = g.rq.dispatch(g, slots, d.out)
		return err
	}
	ti := 0
	for bakeGPUWidth<<ti < slots {
		ti++
	}
	tex := g.targets[ti]
	enc := g.dev.BeginEncoder()
	pass := enc.BeginRenderPass(gpu.RenderPassDesc{ColorAttachments: []gpu.ColorAttachment{{Texture: tex, LoadOp: gpu.LoadClear, StoreOp: gpu.StoreStore}}})
	pass.SetPipeline(g.pipe)
	pass.SetBindGroup(0, g.group)
	pass.Draw(3, 0)
	pass.End()
	g.dev.Submit(enc.Finish())
	var readErr error
	got := false
	g.dev.ReadTexture(tex, gpu.TextureRegion{}, func(data []byte, e error) {
		readErr, got = e, true
		d.out = append(d.out[:0], data...)
	})
	g.hw.WaitIdle()
	if err := g.hw.LastError(); err != nil {
		return err
	}
	if readErr != nil {
		return readErr
	}
	if !got || len(d.out) != 4*slots {
		return fmt.Errorf("GPU hit texture read back %d bytes, want %d", len(d.out), 4*slots)
	}
	return nil
}

// resolveBakeRay answers r against b from the triangle the GPU picked, -1 for none, and tied when the GPU found another candidate about as close. The CPU intersects the picked triangle again and keeps it when it accepts it and no tie needs breaking, and traverses b itself otherwise, so a hit reported here is the hit the CPU's traversal finds, including its lower-index rule for triangles at the same distance.
func resolveBakeRay(b *BakeBVH, r *bakeRay, id int, tied bool) {
	if id < 0 {
		r.hit, r.ok = scenecore1.BakeHit{}, false
		return
	}
	if id < len(b.Tris) && (r.any || !tied) {
		tri := &b.Tris[id]
		if !r.front || r.any || scenecore3.Dot3(tri.Fn, r.ref) >= -0.05 {
			// A closest hit on an edge may belong as well to the triangle across it, which the CPU picks by its order, so it traverses again.
			if t, u, v, ok := rayTriIntersect(r.orig, r.dir, tri, r.tMin, r.tMax); ok && (r.any || min(u, v, 1-u-v) > bakeGPUEdge) {
				r.ok = true
				if !r.any {
					r.hit = scenecore1.BakeHit{TriIdx: id, T: t, U: u, V: v, Pos: [3]float64{r.orig[0] + t*r.dir[0], r.orig[1] + t*r.dir[1], r.orig[2] + t*r.dir[2]}}
				}
				return
			}
		}
	}
	traceBakeRayCPU(b, r)
}

// openBakeGPU opens the device a bake of request traces its rays on and uploads bvhs to it, returning nil for the CPU along with the DeviceInfo to report. Without a GPU that can run the traversal, auto falls back to the CPU and records why, and gpu fails with rendercore.ErrNoHardwareGPU.
func openBakeGPU(request string, bvhs []*BakeBVH) (*bakeGPU, rendercore.DeviceInfo, error) {
	request, err := rendercore.ParseDevice(request)
	if err != nil {
		return nil, rendercore.DeviceInfo{}, err
	}
	if bakeRayQuery {
		// The device with ray queries may not draw, so the fragment shader's traversal opens its own below.
		if hw, info, err := rendercore.OpenRayQueryDevice(request); err == nil && hw != nil {
			if g, err := newBakeGPU(hw, bvhs, true); err == nil {
				return g, info, nil
			}
		}
	}
	hw, info, err := rendercore.OpenPathDevice(request)
	if err != nil || hw == nil {
		return nil, info, err
	}
	g, err := newBakeGPU(hw, bvhs, false)
	if err != nil {
		if request == rendercore.DeviceGPU {
			return nil, rendercore.DeviceInfo{}, fmt.Errorf("%w: %v", rendercore.ErrNoHardwareGPU, err)
		}
		return nil, rendercore.CPUDeviceInfo(request, err.Error()), nil
	}
	return g, info, nil
}

// bakeGPUBVHs lists the BVHs a bake traces: the high-poly BVH and the per-part BVHs of -match-by-name, in name order.
func bakeGPUBVHs(bvh *BakeBVH, parts map[string]*BakeBVH) []*BakeBVH {
	out := []*BakeBVH{bvh}
	names := make([]string, 0, len(parts))
	for name := range parts {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		out = append(out, parts[name])
	}
	return out
}
