package renderlookdev

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

// denoiseWGSLCommon declares the parameters every denoise shader reads and the log-luminance helpers. Every pixel's world position carries its object ID (0 for background) in w, exact as a float up to 2^24 objects.
const denoiseWGSLCommon = `
struct Params {
 w: u32,
 h: u32,
 a: u32,
 b: u32,
 y0: u32,
 y1: u32,
 pad0: u32,
 pad1: u32,
 f0: f32,
 f1: f32,
 f2: f32,
 f3: f32,
}

const R: i32 = 7;
const NB: u32 = 22u;

fn logLuma(c: vec3<f32>) -> f32 {
 return log(max(0.2126*c.x + 0.7152*c.y + 0.0722*c.z, 1e-4));
}

fn spatial(dx: i32, dy: i32) -> f32 {
 let s = f32(R)*0.5;
 return exp(-f32(dx*dx + dy*dy)/(2.0*s*s));
}
`

// denoiseAtrousWGSL is one level of AtrousFilterRadiance: a.step, b set on the first level, which reads the 3x3 median guide; f0, f1 and f2 are the position, plane and colour terms' 1/(2σ²).
const denoiseAtrousWGSL = denoiseWGSLCommon + `
@group(0) @binding(0) var<uniform> p: Params;
@group(0) @binding(1) var<storage, read> pos: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> nrm: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> src: array<vec4<f32>>;
@group(0) @binding(4) var<storage, read> guide0: array<f32>;
@group(0) @binding(5) var<storage, read_write> dst: array<vec4<f32>>;

fn b3(k: i32) -> f32 {
 let a = abs(k);
 if (a == 0) { return 0.375; }
 if (a == 1) { return 0.25; }
 return 0.0625;
}

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
 let w = i32(p.w);
 let h = i32(p.h);
 let x = i32(gid.x);
 let y = i32(gid.y);
 if (x >= w || y >= h) { return; }
 let idx = y*w + x;
 let p0 = pos[idx];
 let c0 = src[idx];
 if (p0.w == 0.0) {
  dst[idx] = c0;
  return;
 }
 let n0 = nrm[idx].xyz;
 let first = p.b != 0u;
 var l0 = logLuma(c0.xyz);
 if (first) { l0 = guide0[idx]; }
 let step = i32(p.a);
 var sum = vec3<f32>(0.0);
 var wsum = 0.0;
 for (var ky = -2; ky <= 2; ky = ky + 1) {
  let ny = y + ky*step;
  if (ny < 0 || ny >= h) { continue; }
  for (var kx = -2; kx <= 2; kx = kx + 1) {
   let nx = x + kx*step;
   if (nx < 0 || nx >= w) { continue; }
   let j = ny*w + nx;
   let pj = pos[j];
   if (pj.w != p0.w) { continue; }
   let nd = dot(n0, nrm[j].xyz);
   if (nd <= 0.1) { continue; }
   let dp = pj.xyz - p0.xyz;
   let pd = dot(dp, n0);
   let cq = src[j];
   var lj = 0.0;
   if (first) { lj = guide0[j]; } else { lj = logLuma(cq.xyz); }
   let dl = lj - l0;
   let wt = b3(ky)*b3(kx)*pow(nd, 32.0)*exp(-dot(dp, dp)*p.f0 - pd*pd*p.f1)*exp(-dl*dl*p.f2);
   sum = sum + cq.xyz*wt;
   wsum = wsum + wt;
  }
 }
 if (wsum > 1e-12) {
  dst[idx] = vec4<f32>(sum/wsum, 1.0);
 } else {
  dst[idx] = c0;
 }
}
`

// denoiseFitWGSL fits the regressions of rows [y0, y1) into betas, row y0 first: 21 coefficients (7 features by 3 channels) and a fitted flag per pixel. f0 is 1/denoisePosScale and f1 the colour weight's 1/(2σ²).
const denoiseFitWGSL = denoiseWGSLCommon + `
@group(0) @binding(0) var<uniform> p: Params;
@group(0) @binding(1) var<storage, read> pos: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> nrm: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> glog: array<f32>;
@group(0) @binding(4) var<storage, read> noisy: array<vec4<f32>>;
@group(0) @binding(5) var<storage, read_write> betas: array<f32>;

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
 let w = i32(p.w);
 let h = i32(p.h);
 let x = i32(gid.x);
 let y = i32(gid.y) + i32(p.y0);
 if (x >= w || y >= i32(p.y1)) { return; }
 let i = y*w + x;
 let base = u32((y - i32(p.y0))*w + x)*NB;
 betas[base + 21u] = 0.0;
 let pi = pos[i];
 if (pi.w == 0.0) { return; }
 let ni = nrm[i].xyz;
 let gi = glog[i];
 var a: array<f32, 28>;
 var rr: array<vec3<f32>, 7>;
 for (var dy = max(-R, -y); dy <= min(R, h - 1 - y); dy = dy + 1) {
  for (var dx = max(-R, -x); dx <= min(R, w - 1 - x); dx = dx + 1) {
   let j = i + dy*w + dx;
   let pj = pos[j];
   if (pj.w != pi.w) { continue; }
   let nj = nrm[j].xyz;
   if (dot(ni, nj) <= 0.1) { continue; }
   let dl = glog[j] - gi;
   let wt = spatial(dx, dy)*exp(-dl*dl*p.f1);
   if (wt < 1e-6) { continue; }
   let dp = (pj.xyz - pi.xyz)*p.f0;
   let dn = nj - ni;
   let f = array<f32, 7>(1.0, dp.x, dp.y, dp.z, dn.x, dn.y, dn.z);
   let c = noisy[j].xyz;
   var t = 0;
   for (var k = 0; k < 7; k = k + 1) {
    let wf = wt*f[k];
    for (var l = k; l < 7; l = l + 1) {
     a[t] = a[t] + wf*f[l];
     t = t + 1;
    }
    rr[k] = rr[k] + c*wf;
   }
  }
 }
 if (a[0] <= 1e-12) { return; }
 var m: array<array<f32, 7>, 7>;
 var t = 0;
 for (var k = 0; k < 7; k = k + 1) {
  for (var l = k; l < 7; l = l + 1) {
   m[k][l] = a[t];
   m[l][k] = a[t];
   t = t + 1;
  }
 }
 for (var k = 1; k < 7; k = k + 1) {
  m[k][k] = m[k][k] + m[k][k]*0.05 + a[0]*1e-4;
 }
 for (var k = 0; k < 7; k = k + 1) {
  var s = m[k][k];
  for (var q = 0; q < k; q = q + 1) { s = s - m[k][q]*m[k][q]; }
  if (s <= 1e-14) { return; }
  let d = sqrt(s);
  m[k][k] = d;
  for (var l = k + 1; l < 7; l = l + 1) {
   var u = m[l][k];
   for (var q = 0; q < k; q = q + 1) { u = u - m[l][q]*m[k][q]; }
   m[l][k] = u/d;
  }
 }
 var z: array<vec3<f32>, 7>;
 for (var k = 0; k < 7; k = k + 1) {
  var u = rr[k];
  for (var q = 0; q < k; q = q + 1) { u = u - z[q]*m[k][q]; }
  z[k] = u/m[k][k];
 }
 var beta: array<vec3<f32>, 7>;
 for (var k = 6; k >= 0; k = k - 1) {
  var u = z[k];
  for (var q = k + 1; q < 7; q = q + 1) { u = u - beta[q]*m[q][k]; }
  beta[k] = u/m[k][k];
 }
 for (var k = 0; k < 7; k = k + 1) {
  let o = base + u32(k)*3u;
  betas[o] = beta[k].x;
  betas[o + 1u] = beta[k].y;
  betas[o + 2u] = beta[k].z;
 }
 betas[base + 21u] = 1.0;
}
`

// denoiseGatherWGSL averages, for rows [y0, y1), the predictions of the fits whose windows hold each pixel, the fits stored from row a on; w of the result is 0 where no fit holds the pixel. f0 and f1 are as in denoiseFitWGSL.
const denoiseGatherWGSL = denoiseWGSLCommon + `
@group(0) @binding(0) var<uniform> p: Params;
@group(0) @binding(1) var<storage, read> pos: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> nrm: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> glog: array<f32>;
@group(0) @binding(4) var<storage, read> betas: array<f32>;
@group(0) @binding(5) var<storage, read_write> dst: array<vec4<f32>>;

@compute @workgroup_size(8, 8)
fn main(@builtin(global_invocation_id) gid: vec3<u32>) {
 let w = i32(p.w);
 let h = i32(p.h);
 let x = i32(gid.x);
 let y = i32(gid.y) + i32(p.y0);
 if (x >= w || y >= i32(p.y1)) { return; }
 let j = y*w + x;
 let pj = pos[j];
 if (pj.w == 0.0) {
  dst[j] = vec4<f32>(0.0);
  return;
 }
 let nj = nrm[j].xyz;
 let gj = glog[j];
 let f0 = i32(p.a);
 var s = vec3<f32>(0.0);
 var sw = 0.0;
 for (var dy = max(-R, -y); dy <= min(R, h - 1 - y); dy = dy + 1) {
  for (var dx = max(-R, -x); dx <= min(R, w - 1 - x); dx = dx + 1) {
   let bi = u32((y + dy - f0)*w + x + dx)*NB;
   if (betas[bi + 21u] == 0.0) { continue; }
   let i = j + dy*w + dx;
   let pi = pos[i];
   if (pi.w != pj.w) { continue; }
   let ni = nrm[i].xyz;
   if (dot(ni, nj) <= 0.1) { continue; }
   let dl = gj - glog[i];
   let wt = spatial(dx, dy)*exp(-dl*dl*p.f1);
   if (wt < 1e-6) { continue; }
   let dp = (pj.xyz - pi.xyz)*p.f0;
   let dn = nj - ni;
   let pr = betas[bi] + betas[bi + 3u]*dp.x + betas[bi + 6u]*dp.y + betas[bi + 9u]*dp.z + betas[bi + 12u]*dn.x + betas[bi + 15u]*dn.y + betas[bi + 18u]*dn.z;
   let pg = betas[bi + 1u] + betas[bi + 4u]*dp.x + betas[bi + 7u]*dp.y + betas[bi + 10u]*dp.z + betas[bi + 13u]*dn.x + betas[bi + 16u]*dn.y + betas[bi + 19u]*dn.z;
   let pb = betas[bi + 2u] + betas[bi + 5u]*dp.x + betas[bi + 8u]*dp.y + betas[bi + 11u]*dp.z + betas[bi + 14u]*dn.x + betas[bi + 17u]*dn.y + betas[bi + 20u]*dn.z;
   s = s + vec3<f32>(pr, pg, pb)*wt;
   sw = sw + wt;
  }
 }
 if (sw <= 1e-12) {
  dst[j] = vec4<f32>(0.0);
  return;
 }
 dst[j] = vec4<f32>(max(s/sw, vec3<f32>(0.0)), 1.0);
}
`

// ErrDenoiseGPULimit means an image or scene is too large for the GPU's buffers; FilterRadianceOn filters it on the CPU instead.
var ErrDenoiseGPULimit = errors.New("denoise: over the GPU's limits")

// denoiseBetaFloats is the number of floats each fit stores: 7 features by 3 channels and the fitted flag.
const denoiseBetaFloats = 22

// denoiseParamsSize is the size of the shaders' Params uniform.
const denoiseParamsSize = 48

// denoiseGPUMaxObjects bounds the object IDs the shaders compare, which they read as floats.
const denoiseGPUMaxObjects = 1 << 24

// denoiseGPUWorkgroup is the shaders' workgroup width and height.
const denoiseGPUWorkgroup = 8

// DenoiseGPU runs the denoise filters' per-pixel passes, the À-Trous levels and the regression's fits and averages, as compute shaders on a hardware GPU in float32. Firefly clamping, the noise estimates and the 3x3 median guide stay on the CPU, so the result follows the CPU filter within float32 rounding rather than bit for bit.
type DenoiseGPU struct {
	// mu runs one filter at a time, since every run waits for the whole device.
	mu     sync.Mutex
	hw     *gpu.HardwareRenderer
	dev    *gpu.Device
	layout *gpu.BindGroupLayout
	atrous *gpu.ComputePipeline
	fit    *gpu.ComputePipeline
	gather *gpu.ComputePipeline
	// maxBinding is the largest storage buffer a pass binds: the device's limit, which bounds the image and the rows of fits held at once.
	maxBinding uint64
}

// NewDenoiseGPU compiles the denoise shaders on hw, which must support compute shaders. hw stays the caller's to close, after the DenoiseGPU.
func NewDenoiseGPU(hw *gpu.HardwareRenderer) (*DenoiseGPU, error) {
	if hw == nil {
		return nil, errors.New("denoise: no hardware GPU")
	}
	dev := hw.Device()
	if !dev.SupportsCompute() {
		return nil, errors.New("denoise: the hardware GPU has no compute shaders")
	}
	lim := dev.Limits()
	g := &DenoiseGPU{hw: hw, dev: dev, maxBinding: min(lim.MaxStorageBufferBindingSize, lim.MaxBufferSize)}
	var err error
	if g.layout, err = dev.CreateBindGroupLayout(nil, []gpu.BindGroupLayoutEntry{
		{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingUniform},
		{Binding: 1, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 2, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 3, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 4, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead},
		{Binding: 5, Visibility: gpu.StageCompute, Type: gpu.BindingStorage},
	}); err != nil {
		g.Close()
		return nil, err
	}
	for _, s := range []struct {
		label string
		src   string
		pipe  **gpu.ComputePipeline
	}{
		{"kiln.denoise.atrous", denoiseAtrousWGSL, &g.atrous},
		{"kiln.denoise.fit", denoiseFitWGSL, &g.fit},
		{"kiln.denoise.gather", denoiseGatherWGSL, &g.gather},
	} {
		mod, cerr := gpu.CompileWGSL(s.src)
		if cerr != nil {
			g.Close()
			return nil, fmt.Errorf("denoise: %s: %w", s.label, cerr)
		}
		if *s.pipe, err = dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
			Label:   s.label,
			Compute: gpu.ShaderStage{Module: mod, EntryPoint: "main"},
			Layouts: []*gpu.BindGroupLayout{g.layout},
		}); err != nil {
			g.Close()
			return nil, fmt.Errorf("denoise: %s: %w", s.label, err)
		}
	}
	return g, nil
}

// Close releases the shaders; the hardware renderer stays open.
func (g *DenoiseGPU) Close() {
	if g == nil {
		return
	}
	for _, p := range []*gpu.ComputePipeline{g.atrous, g.fit, g.gather} {
		if p != nil {
			p.Close()
		}
	}
	if g.layout != nil {
		g.layout.Close()
	}
}

// denoiseGPURun holds the buffers and bind groups of one filter run, released together.
type denoiseGPURun struct {
	g       *DenoiseGPU
	buffers []*gpu.Buffer
	groups  []*gpu.BindGroup
}

func (r *denoiseGPURun) buffer(label string, data []byte, size uint64, usage gpu.BufferUsage) (*gpu.Buffer, error) {
	desc := gpu.BufferDesc{Label: label, Usage: usage}
	if data != nil {
		desc.Data = data
	} else {
		desc.Size = size
	}
	b, err := r.g.dev.CreateBuffer(nil, desc)
	if err != nil {
		return nil, fmt.Errorf("denoise: %s: %w", label, err)
	}
	r.buffers = append(r.buffers, b)
	return b, nil
}

// dispatch records one pass of pipe over a w x rows grid with params and the five storage buffers of bindings 1 to 5.
func (r *denoiseGPURun) dispatch(enc *gpu.Encoder, pipe *gpu.ComputePipeline, params []byte, w, rows int, bufs [5]*gpu.Buffer) error {
	pb, err := r.buffer("kiln.denoise.params", params, 0, gpu.UsageUniform)
	if err != nil {
		return err
	}
	entries := []gpu.BindGroupEntry{{Binding: 0, Buffer: pb}}
	for k, b := range bufs {
		entries = append(entries, gpu.BindGroupEntry{Binding: uint32(k + 1), Buffer: b})
	}
	group, err := r.g.dev.CreateBindGroup(nil, r.g.layout, entries)
	if err != nil {
		return fmt.Errorf("denoise: bind group: %w", err)
	}
	r.groups = append(r.groups, group)
	pass := enc.BeginComputePass()
	pass.SetPipeline(pipe)
	pass.SetBindGroup(0, group)
	err = pass.Dispatch(uint32((w+denoiseGPUWorkgroup-1)/denoiseGPUWorkgroup), uint32((rows+denoiseGPUWorkgroup-1)/denoiseGPUWorkgroup), 1)
	pass.End()
	return err
}

// submit runs the passes recorded in enc and reads back size bytes of out.
func (r *denoiseGPURun) submit(enc *gpu.Encoder, out *gpu.Buffer, size uint64) ([]byte, error) {
	r.g.dev.Submit(enc.Finish())
	var data []byte
	var readErr error
	got := false
	r.g.dev.ReadBuffer(out, 0, size, func(d []byte, e error) {
		data, readErr, got = append([]byte(nil), d...), e, true
	})
	r.g.hw.WaitIdle()
	if err := r.g.hw.LastError(); err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	if !got || uint64(len(data)) != size {
		return nil, fmt.Errorf("denoise: read back %d bytes, want %d", len(data), size)
	}
	return data, nil
}

func (r *denoiseGPURun) close() {
	for _, g := range r.groups {
		g.Close()
	}
	for _, b := range r.buffers {
		b.Close()
	}
}

// denoiseParams packs the shaders' Params uniform.
func denoiseParams(w, h, a, b, y0, y1 int, f ...float64) []byte {
	out := make([]byte, denoiseParamsSize)
	for k, v := range []int{w, h, a, b, y0, y1} {
		binary.LittleEndian.PutUint32(out[4*k:], uint32(v))
	}
	for k, v := range f {
		binary.LittleEndian.PutUint32(out[32+4*k:], math.Float32bits(float32(v)))
	}
	return out
}

// vec4Bytes packs v as vec4<f32>s with w set to ws[i], or 0 when ws is nil.
func vec4Bytes(v []math3d.Vec3, ws []uint32) []byte {
	out := make([]byte, 16*len(v))
	parallelRows(len(v), func(i0, i1 int) {
		for i := i0; i < i1; i++ {
			o := out[16*i:]
			binary.LittleEndian.PutUint32(o, math.Float32bits(v[i].X))
			binary.LittleEndian.PutUint32(o[4:], math.Float32bits(v[i].Y))
			binary.LittleEndian.PutUint32(o[8:], math.Float32bits(v[i].Z))
			if ws != nil {
				binary.LittleEndian.PutUint32(o[12:], math.Float32bits(float32(ws[i])))
			}
		}
	})
	return out
}

// f32Bytes packs v as f32s.
func f32Bytes(v []float64) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(float32(x)))
	}
	return out
}

// readVec4 unpacks the xyz of vec4<f32>s and whether each w is set.
func readVec4(data []byte, i int) (math3d.Vec3, bool) {
	o := data[16*i:]
	return math3d.Vec3{
		X: math.Float32frombits(binary.LittleEndian.Uint32(o)),
		Y: math.Float32frombits(binary.LittleEndian.Uint32(o[4:])),
		Z: math.Float32frombits(binary.LittleEndian.Uint32(o[8:])),
	}, math.Float32frombits(binary.LittleEndian.Uint32(o[12:])) != 0
}

// Filter runs filter over linear radiance src on the GPU, as FilterRadiance does on the CPU. It does not modify src.
func (g *DenoiseGPU) Filter(filter DenoiseFilter, b *scenemodel.Built, src, posBuf, normBuf []math3d.Vec3, objBuf []uint32, w, h int) ([]math3d.Vec3, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	nPix := w * h
	if nPix == 0 {
		return nil, nil
	}
	if b != nil && len(b.Drawables) >= denoiseGPUMaxObjects {
		return nil, fmt.Errorf("%w: %d objects, over %d", ErrDenoiseGPULimit, len(b.Drawables), denoiseGPUMaxObjects)
	}
	lim := g.dev.Limits()
	maxBind := g.maxBinding
	if uint64(16*nPix) > maxBind {
		return nil, fmt.Errorf("%w: a %dx%d image needs %d-byte storage buffers, over the device's %d", ErrDenoiseGPULimit, w, h, 16*nPix, maxBind)
	}
	if max(w, h) > int(lim.MaxComputeWorkgroupsPerDim)*denoiseGPUWorkgroup {
		return nil, fmt.Errorf("%w: a %dx%d image exceeds the device's %d workgroups per dimension", ErrDenoiseGPULimit, w, h, lim.MaxComputeWorkgroupsPerDim)
	}

	noisy := clampFireflies(src, objBuf, w, h)
	posScale := denoisePosScale(b)
	sigmaColor := math.Min(math.Max(logLumaNoise(noisy, objBuf, normBuf, w, h)*3, 0.08), 1.5)
	median := logLumaGuide(noisy, objBuf, normBuf, w, h, true)

	r := &denoiseGPURun{g: g}
	defer r.close()
	const read = gpu.UsageStorage
	const write = gpu.UsageStorage | gpu.UsageCopySrc
	pos, err := r.buffer("kiln.denoise.pos", vec4Bytes(posBuf, objBuf), 0, read)
	if err != nil {
		return nil, err
	}
	nrm, err := r.buffer("kiln.denoise.nrm", vec4Bytes(normBuf, nil), 0, read)
	if err != nil {
		return nil, err
	}
	noisyBuf, err := r.buffer("kiln.denoise.noisy", vec4Bytes(noisy, nil), 0, read)
	if err != nil {
		return nil, err
	}
	medBuf, err := r.buffer("kiln.denoise.median", f32Bytes(median), 0, read)
	if err != nil {
		return nil, err
	}
	var ping [2]*gpu.Buffer
	for k := range ping {
		if ping[k], err = r.buffer("kiln.denoise.atrous", nil, uint64(16*nPix), write); err != nil {
			return nil, err
		}
	}

	// The À-Trous levels, as AtrousFilterRadiance runs them.
	enc := g.dev.BeginEncoder()
	in := noisyBuf
	invTwoSigPlane := 1.0 / (2.0 * (posScale * 0.15) * (posScale * 0.15))
	for level := range 5 {
		step := 1 << level
		first := 0
		if level == 0 {
			first = 1
		}
		params := denoiseParams(w, h, step, first, 0, h, 1.0/(2.0*posScale*posScale*float64(step)), invTwoSigPlane, 1.0/(2.0*sigmaColor*sigmaColor))
		out := ping[level%2]
		if err := r.dispatch(enc, g.atrous, params, w, h, [5]*gpu.Buffer{pos, nrm, in, medBuf, out}); err != nil {
			return nil, err
		}
		in = out
		sigmaColor *= 0.72
	}
	data, err := r.submit(enc, in, uint64(16*nPix))
	if err != nil {
		return nil, err
	}
	guide := make([]math3d.Vec3, nPix)
	for i := range guide {
		guide[i], _ = readVec4(data, i)
	}
	if filter == DenoiseFilterATrous {
		return guide, nil
	}

	// The regression, as RegressionFilterRadiance runs it, in strips of rows whose fits fit in one storage buffer.
	guideLog := make([]float64, nPix)
	parallelRows(h, func(y0, y1 int) {
		for i := y0 * w; i < y1*w; i++ {
			guideLog[i] = logLuma(guide[i])
		}
	})
	sigma := math.Max(logLumaNoise(guide, objBuf, normBuf, w, h)*4, regressionColorSigmaFloor)
	invTwoSigC := 1 / (2 * sigma * sigma)
	invPos := 1 / posScale
	const r7 = regressionRadius
	fitRows := min(int(maxBind/uint64(4*denoiseBetaFloats*w)), h+2*r7)
	strip := fitRows - 2*r7
	if strip < 1 {
		return nil, fmt.Errorf("%w: a %d-pixel-wide image's regression fits exceed the device's %d-byte storage buffers", ErrDenoiseGPULimit, w, maxBind)
	}
	glog, err := r.buffer("kiln.denoise.guidelog", f32Bytes(guideLog), 0, read)
	if err != nil {
		return nil, err
	}
	betas, err := r.buffer("kiln.denoise.betas", nil, uint64(4*denoiseBetaFloats*w*fitRows), gpu.UsageStorage)
	if err != nil {
		return nil, err
	}
	outBuf, err := r.buffer("kiln.denoise.out", nil, uint64(16*nPix), write)
	if err != nil {
		return nil, err
	}
	enc = g.dev.BeginEncoder()
	for s0 := 0; s0 < h; s0 += strip {
		s1 := min(s0+strip, h)
		f0, f1 := max(s0-r7, 0), min(s1+r7, h)
		if err := r.dispatch(enc, g.fit, denoiseParams(w, h, 0, 0, f0, f1, invPos, invTwoSigC), w, f1-f0, [5]*gpu.Buffer{pos, nrm, glog, noisyBuf, betas}); err != nil {
			return nil, err
		}
		if err := r.dispatch(enc, g.gather, denoiseParams(w, h, f0, 0, s0, s1, invPos, invTwoSigC), w, s1-s0, [5]*gpu.Buffer{pos, nrm, glog, betas, outBuf}); err != nil {
			return nil, err
		}
	}
	if data, err = r.submit(enc, outBuf, uint64(16*nPix)); err != nil {
		return nil, err
	}
	dst := make([]math3d.Vec3, nPix)
	for j := range dst {
		c, ok := readVec4(data, j)
		switch {
		case objBuf[j] == 0:
			dst[j] = src[j]
		case !ok:
			dst[j] = guide[j]
		default:
			dst[j] = c
		}
	}
	return dst, nil
}
