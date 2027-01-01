package denoisenet

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// Every plane buffer holds four planes to a vec4, the planes of one vec4 after another; in and out below count vec4s.
const wgslParams = `
struct Params {
 w: u32, h: u32, // of what the pass writes
 a: u32, b: u32, // vec4s of the planes it reads
 half_a: u32,    // 1 where a is at half the size
 first: u32,     // 1 at the full size, whose outputs are at half the size with 2x2 pixels to a vec4
 pad0: u32, pad1: u32,
}
@group(0) @binding(0) var<uniform> p: Params;
@group(0) @binding(1) var<storage, read> k: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> a: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> b: array<vec4<f32>>;
@group(0) @binding(4) var<storage, read_write> dst: array<vec4<f32>>;
`

// convolveWGSL is layer.apply: k has for each vec4 it writes the biases, then for each it reads and each tap the four weights of each of its four planes.
const convolveWGSL = wgslParams + `
const REACH: i32 = %d;
const TAPS: u32 = %du;
const RELU: bool = %t;

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
 if (id.x >= p.w || id.y >= p.h) { return; }
 let base = id.z*(1u + (p.a + p.b)*TAPS*4u);
 var sum = k[base];
 var tap = 0u;
 let wa = p.w >> p.half_a;
 let ha = p.h >> p.half_a;
 for (var dy = -REACH; dy <= REACH; dy = dy + 1) {
  for (var dx = -REACH; dx <= REACH; dx = dx + 1) {
   let x = i32(id.x) + dx;
   let y = i32(id.y) + dy;
   if (x >= 0 && y >= 0 && x < i32(p.w) && y < i32(p.h)) {
    var o = base + 1u + tap*4u;
    var at = (u32(y) >> p.half_a)*wa + (u32(x) >> p.half_a);
    for (var c = 0u; c < p.a; c = c + 1u) {
     let v = a[at];
     sum = sum + k[o]*v.x + k[o + 1u]*v.y + k[o + 2u]*v.z + k[o + 3u]*v.w;
     o = o + TAPS*4u;
     at = at + wa*ha;
    }
    at = u32(y)*p.w + u32(x);
    for (var c = 0u; c < p.b; c = c + 1u) {
     let v = b[at];
     sum = sum + k[o]*v.x + k[o + 1u]*v.y + k[o + 2u]*v.z + k[o + 3u]*v.w;
     o = o + TAPS*4u;
     at = at + p.w*p.h;
    }
   }
   tap = tap + 1u;
  }
 }
 if (RELU) { sum = max(sum, vec4<f32>(0.0)); }
 dst[(id.z*p.h + id.y)*p.w + id.x] = sum;
}
`

// halveWGSL is tensor.halved.
const halveWGSL = wgslParams + `
@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
 if (id.x >= p.w || id.y >= p.h) { return; }
 let i = (id.z*p.h*2u + id.y*2u)*p.w*2u + id.x*2u;
 dst[(id.z*p.h + id.y)*p.w + id.x] = max(max(a[i], a[i + 1u]), max(a[i + p.w*2u], a[i + p.w*2u + 1u]));
}
`

// wgslLight reads the network's outputs b for a pixel of a picture of the given size, and the light of the lobes, two vec4s to a pixel.
const wgslLight = wgslParams + `
fn output(c: u32, x: u32, y: u32, size: vec2<u32>) -> f32 {
 if (p.first != 0u) {
  return b[(c*(size.y/2u) + y/2u)*(size.x/2u) + x/2u][(y & 1u)*2u + (x & 1u)];
 }
 return b[(c/4u*size.y + y)*size.x + x][c & 3u];
}
fn sigmoid(x: f32) -> f32 {
 return 1.0/(1.0 + exp(-x));
}
`

// filterWGSL is applyKernels for both lobes.
const filterWGSL = `
@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
 if (id.x >= p.w || id.y >= p.h) { return; }
 for (var lobe = 0u; lobe < 2u; lobe = lobe + 1u) {
  var l: array<f32, 25>;
  var best = -1e30;
  for (var t = 0u; t < 25u; t = t + 1u) {
   let x = i32(id.x) + i32(t%5u) - 2;
   let y = i32(id.y) + i32(t/5u) - 2;
   if (x < 0 || y < 0 || x >= i32(p.w) || y >= i32(p.h)) { continue; }
   l[t] = output(lobe*27u + t, id.x, id.y, vec2<u32>(p.w, p.h));
   best = max(best, l[t]);
  }
  var sum = vec4<f32>(0.0);
  var total = 0.0;
  for (var t = 0u; t < 25u; t = t + 1u) {
   let x = i32(id.x) + i32(t%5u) - 2;
   let y = i32(id.y) + i32(t/5u) - 2;
   if (x < 0 || y < 0 || x >= i32(p.w) || y >= i32(p.h)) { continue; }
   let e = exp(l[t] - best);
   sum = sum + a[(u32(y)*p.w + u32(x))*2u + lobe]*e;
   total = total + e;
  }
  dst[(id.y*p.w + id.x)*2u + lobe] = sum/total;
 }
}
`

// poolWGSL is pooled for both lobes.
const poolWGSL = `
@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
 if (id.x >= p.w || id.y >= p.h) { return; }
 for (var lobe = 0u; lobe < 2u; lobe = lobe + 1u) {
  var sum = vec4<f32>(0.0);
  var total = 0.0;
  for (var t = 0u; t < 4u; t = t + 1u) {
   let x = id.x*2u + (t & 1u);
   let y = id.y*2u + t/2u;
   let e = sigmoid(output(lobe*27u + 26u, x, y, vec2<u32>(p.w, p.h)*2u)) + 1e-4;
   sum = sum + a[(y*p.w*2u + x)*2u + lobe]*e;
   total = total + e;
  }
  dst[(id.y*p.w + id.x)*2u + lobe] = sum/total;
 }
}
`

// joinWGSL is joined for both lobes, the coarser light in k.
const joinWGSL = `
fn diff(x: u32, y: u32, lobe: u32) -> vec4<f32> {
 let i = (y*2u*p.w + x*2u)*2u + lobe;
 let j = i + p.w*2u;
 return k[(y*(p.w/2u) + x)*2u + lobe] - (a[i] + a[i + 2u] + a[j] + a[j + 2u])*0.25;
}
fn away(i: u32, n: u32) -> u32 {
 return u32(clamp(i32(i/2u) - 1 + i32(i & 1u)*2, 0, i32(n/2u) - 1));
}
@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) id: vec3<u32>) {
 if (id.x >= p.w || id.y >= p.h) { return; }
 let n = id.xy/2u;
 let f = vec2<u32>(away(id.x, p.w), away(id.y, p.h));
 for (var lobe = 0u; lobe < 2u; lobe = lobe + 1u) {
  let d = (diff(n.x, n.y, lobe)*0.75 + diff(f.x, n.y, lobe)*0.25)*0.75 + (diff(n.x, f.y, lobe)*0.75 + diff(f.x, f.y, lobe)*0.25)*0.25;
  let i = (id.y*p.w + id.x)*2u + lobe;
  dst[i] = a[i] + sigmoid(output(lobe*27u + 25u, id.x, id.y, vec2<u32>(p.w, p.h)))*d;
 }
}
`

// ErrGPULimit means that the picture is too large for the GPU's buffers.
var ErrGPULimit = errors.New("denoise: over the GPU's limits")

// GPU runs the network as compute shaders. Its pictures follow the CPU's within rounding, not bit for bit.
type GPU struct {
	mu     sync.Mutex
	hw     *gpu.HardwareRenderer
	dev    *gpu.Device
	layout *gpu.BindGroupLayout

	convolve, head, halve, filter, pool, join *gpu.ComputePipeline

	// The weights of each layer, packed.
	encode [levels - 1][2]*gpu.Buffer
	decode [levels - 2][2]*gpu.Buffer
	heads  [levels]*gpu.Buffer
}

// NewGPU compiles the network's shaders on hw, which must support compute shaders. hw stays the caller's to close, after the GPU.
func NewGPU(hw *gpu.HardwareRenderer) (*GPU, error) {
	if hw == nil {
		return nil, errors.New("denoise: no hardware GPU")
	}
	dev := hw.Device()
	if !dev.SupportsCompute() {
		return nil, errors.New("denoise: the hardware GPU has no compute shaders")
	}
	g := &GPU{hw: hw, dev: dev}
	if err := g.open(); err != nil {
		g.Close()
		return nil, err
	}
	return g, nil
}

func (g *GPU) open() error {
	var err error
	if g.layout, err = g.dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingUniform},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 3, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 4, Visibility: gpu.StageCompute, Type: gpu.BindingStorage},
	}); err != nil {
		return err
	}
	for _, s := range []struct {
		name, src string
		pipe      **gpu.ComputePipeline
	}{
		{"convolve", fmt.Sprintf(convolveWGSL, 1, 9, true), &g.convolve},
		{"head", fmt.Sprintf(convolveWGSL, 0, 1, false), &g.head},
		{"halve", halveWGSL, &g.halve},
		{"filter", wgslLight + filterWGSL, &g.filter},
		{"pool", wgslLight + poolWGSL, &g.pool},
		{"join", wgslLight + joinWGSL, &g.join},
	} {
		mod, err := gpu.CompileWGSL(s.src)
		if err != nil {
			return fmt.Errorf("denoise: %s: %w", s.name, err)
		}
		if *s.pipe, err = g.dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
			Label:   "kiln.denoisenet." + s.name,
			Compute: gpu.ShaderStage{Module: mod, EntryPoint: "main"},
			Layouts: []*gpu.BindGroupLayout{g.layout},
		}); err != nil {
			return fmt.Errorf("denoise: %s: %w", s.name, err)
		}
	}
	n := weights()
	upload := func(l *layer) *gpu.Buffer {
		if err != nil {
			return nil
		}
		var b *gpu.Buffer
		b, err = g.dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.denoisenet.weights", Usage: gpu.UsageStorage, Data: floatBytes(l.packed())})
		return b
	}
	for i := range n.encode {
		g.encode[i] = [2]*gpu.Buffer{upload(&n.encode[i][0]), upload(&n.encode[i][1])}
	}
	for i := range n.decode {
		g.decode[i] = [2]*gpu.Buffer{upload(&n.decode[i][0]), upload(&n.decode[i][1])}
	}
	for i := range n.heads {
		g.heads[i] = upload(&n.heads[i])
	}
	return err
}

// packed returns the weights of l as convolveWGSL reads them, with planes of zeros to fill the last vec4.
func (l *layer) packed() []float32 {
	in, out, t := (l.in+3)/4, (l.out+3)/4, l.size*l.size
	stride := 4 * (1 + in*t*4)
	p := make([]float32, out*stride)
	for o := range l.out {
		at := p[o/4*stride+o%4:]
		at[0] = l.bias[o]
		for i := range l.in {
			for k := range t {
				at[4*(1+(i/4*t+k)*4+i%4)] = l.weights[(o*l.in+i)*t+k]
			}
		}
	}
	return p
}

func floatBytes(v []float32) []byte {
	out := make([]byte, 4*len(v))
	const block = 1 << 16
	parallel((len(v)+block-1)/block, func(b int) {
		for i := b * block; i < min((b+1)*block, len(v)); i++ {
			binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(v[i]))
		}
	})
	return out
}

// Close releases the shaders and weights; the hardware renderer stays open.
func (g *GPU) Close() {
	if g == nil {
		return
	}
	for _, p := range []*gpu.ComputePipeline{g.convolve, g.head, g.halve, g.filter, g.pool, g.join} {
		if p != nil {
			p.Close()
		}
	}
	buffers := append([]*gpu.Buffer(nil), g.heads[:]...)
	for _, b := range g.encode {
		buffers = append(buffers, b[:]...)
	}
	for _, b := range g.decode {
		buffers = append(buffers, b[:]...)
	}
	for _, b := range buffers {
		if b != nil {
			b.Close()
		}
	}
	if g.layout != nil {
		g.layout.Close()
	}
}

// planes is a stack of planes on the GPU, vecs vec4s to a pixel.
type planes struct {
	buf        *gpu.Buffer
	vecs, w, h int
}

// run holds what one tile keeps on the GPU, released together, and the first error.
type run struct {
	g       *GPU
	enc     *gpu.Encoder
	buffers []*gpu.Buffer
	groups  []*gpu.BindGroup
	none    *gpu.Buffer
	err     error
}

func (r *run) buffer(desc gpu.BufferDesc) *gpu.Buffer {
	if r.err != nil {
		return nil
	}
	lim := r.g.dev.Limits()
	if size := max(desc.Size, uint64(len(desc.Data))); size > min(lim.MaxStorageBufferBindingSize, lim.MaxBufferSize) {
		r.err = fmt.Errorf("%w: a buffer of %d bytes", ErrGPULimit, size)
		return nil
	}
	desc.Label = "kiln.denoisenet"
	b, err := r.g.dev.CreateBuffer(nil, desc)
	if err != nil {
		r.err = err
		return nil
	}
	r.buffers = append(r.buffers, b)
	return b
}

func (r *run) planes(vecs, w, h int) planes {
	return planes{r.buffer(gpu.BufferDesc{Size: uint64(16 * vecs * w * h), Usage: gpu.UsageStorage | gpu.UsageCopySrc}), vecs, w, h}
}

// do records one pass of pipe that writes out from the buffers k, a and b, any of which may be missing.
func (r *run) do(pipe *gpu.ComputePipeline, out planes, depth int, k *gpu.Buffer, a, b planes, half, first bool) {
	if r.err != nil {
		return
	}
	params := make([]byte, 32)
	flag := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	for i, v := range []int{out.w, out.h, a.vecs, b.vecs, flag(half), flag(first)} {
		binary.LittleEndian.PutUint32(params[4*i:], uint32(v))
	}
	entries := []gpu.BindGroupEntry{{Binding: 0, Buffer: r.buffer(gpu.BufferDesc{Data: params, Usage: gpu.UsageUniform})}}
	for i, buf := range []*gpu.Buffer{k, a.buf, b.buf, out.buf} {
		if buf == nil {
			buf = r.none
		}
		entries = append(entries, gpu.BindGroupEntry{Binding: uint32(i + 1), Buffer: buf})
	}
	if r.err != nil {
		return
	}
	group, err := r.g.dev.CreateBindGroup(nil, r.g.layout, entries)
	if err != nil {
		r.err = err
		return
	}
	r.groups = append(r.groups, group)
	pass := r.enc.BeginComputePass()
	pass.SetPipeline(pipe)
	pass.SetBindGroup(0, group)
	r.err = pass.Dispatch(uint32((out.w+7)/8), uint32((out.h+7)/8), uint32(depth))
	pass.End()
}

// layers records both convolutions of a level on a, with b's planes after its own where there are any.
func (r *run) layers(k [2]*gpu.Buffer, width int, a, b planes, half bool) planes {
	w, h := a.w, a.h
	if half {
		w, h = 2*w, 2*h
	}
	mid, out := r.planes(width/4, w, h), r.planes(width/4, w, h)
	r.do(r.g.convolve, mid, mid.vecs, k[0], a, b, half, false)
	r.do(r.g.convolve, out, out.vecs, k[1], mid, planes{}, false, false)
	return out
}

// Denoise is the function Denoise on the GPU.
func (g *GPU) Denoise(guides *Guides) ([]math3d.Vec3, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	// The outputs at the full size take the largest buffer, 4 bytes for each of a pixel.
	lim := g.dev.Limits()
	return guides.denoise(int(min(lim.MaxStorageBufferBindingSize/(4*outputs), lim.MaxBufferSize/(4*outputs), tilePixels)), g.tile)
}

func (g *GPU) tile(t *tile, s scales) (func(x, y int) (d, r math3d.Vec3), error) {
	r := &run{g: g, enc: g.dev.BeginEncoder()}
	defer func() {
		for _, b := range r.groups {
			b.Close()
		}
		for _, b := range r.buffers {
			b.Close()
		}
	}()
	r.none = r.buffer(gpu.BufferDesc{Size: 64, Usage: gpu.UsageStorage})

	// The input at half the size with 2x2 pixels to a vec4, and the light.
	w, h := t.w/2, t.h/2
	in, light := make([]float32, 4*guideChannels*w*h), make([]float32, 8*t.w*t.h)
	parallel(t.h, func(y int) {
		for x := range t.w {
			i := t.at(x, y)
			d, q, da, ra := t.g.light(i, s.exposure)
			copy(light[8*(y*t.w+x):], []float32{d.X, d.Y, d.Z, 0, q.X, q.Y, q.Z, 0})
			for c, v := range t.g.features(i, s, d, q, da, ra) {
				in[4*((c*h+y/2)*w+x/2)+y%2*2+x%2] = v
			}
		}
	})
	n := weights()
	x := planes{r.buffer(gpu.BufferDesc{Data: floatBytes(in), Usage: gpu.UsageStorage}), guideChannels, w, h}
	var skips [levels - 1]planes
	for i := range skips {
		if i > 0 {
			small := r.planes(x.vecs, x.w/2, x.h/2)
			r.do(g.halve, small, small.vecs, nil, x, planes{}, false, false)
			x = small
		}
		x = r.layers(g.encode[i], n.widths[i], x, planes{}, false)
		skips[i] = x
	}
	var outs [levels]planes
	head := func(level, vecs int) {
		outs[level] = r.planes(vecs, x.w, x.h)
		r.do(g.head, outs[level], vecs, g.heads[level], x, planes{}, false, false)
	}
	head(levels-1, (outputs+3)/4)
	for i := range g.decode {
		at := len(skips) - 2 - i
		x = r.layers(g.decode[i], n.widths[at], x, skips[at], true)
		head(at+1, (outputs+3)/4)
	}
	head(0, outputs)

	var filtered [levels]planes
	l := planes{r.buffer(gpu.BufferDesc{Data: floatBytes(light), Usage: gpu.UsageStorage}), 2, t.w, t.h}
	for i, o := range outs {
		filtered[i] = r.planes(2, l.w, l.h)
		r.do(g.filter, filtered[i], 1, nil, l, o, false, i == 0)
		if i+1 < levels {
			small := r.planes(2, l.w/2, l.h/2)
			r.do(g.pool, small, 1, nil, l, o, false, i == 0)
			l = small
		}
	}
	y := filtered[levels-1]
	for i := levels - 2; i >= 0; i-- {
		out := r.planes(2, filtered[i].w, filtered[i].h)
		r.do(g.join, out, 1, y.buf, filtered[i], outs[i], false, i == 0)
		y = out
	}
	if r.err != nil {
		return nil, r.err
	}

	g.dev.Submit(r.enc.Finish())
	size := uint64(32 * t.w * t.h)
	var data []byte
	var err error
	g.dev.ReadBuffer(y.buf, 0, size, func(d []byte, e error) { data, err = append([]byte(nil), d...), e })
	g.hw.WaitIdle()
	if e := g.hw.LastError(); e != nil {
		return nil, e
	}
	if err != nil {
		return nil, err
	}
	if uint64(len(data)) != size {
		return nil, fmt.Errorf("denoise: read back %d bytes, want %d", len(data), size)
	}
	vec := func(i int) math3d.Vec3 {
		f := func(o int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(data[16*i+o:])) }
		return math3d.Vec3{X: f(0), Y: f(4), Z: f(8)}
	}
	return func(x, y int) (d, q math3d.Vec3) {
		i := 2 * (y*t.w + x)
		return vec(i), vec(i + 1)
	}, nil
}
