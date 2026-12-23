package sceneclothedit2

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

// sculptSampleWGSL evaluates SdfOf, folding the primitives a brick's keep lists, at the corners of the grid's pages (sample) and to place the vertices of the cells that change sign (place). A primitive record is sculptGPUPrimVec4 vec4s: kind, op, mirror axis and group; pos and k; the rotation's three rows with rotated, r1 and r2; radii and round; a and the tube's first sub-segment; b and its sub-segment count; half size and the gather's distance scale. A keep entry is the primitive, its sub-segments' offset and count in ksegs (or, with sculptKeepAllSegs, in segs itself) and flags.
const sculptSampleWGSL = `
struct Params {
 minB: vec3<f32>,
 voxel: f32,
 nx: u32,
 ny: u32,
 nz: u32,
 mirAx: i32,
 half: i32,
 clip: u32,
 clipK: f32,
 count: u32,
 clipLo: vec3<f32>,
 stride: u32,
 clipHi: vec3<f32>,
 pad1: u32,
}

@group(0) @binding(0) var<uniform> P: Params;
@group(0) @binding(1) var<storage, read> prims: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> segs: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> groups: array<vec4<f32>>;
@group(0) @binding(4) var<storage, read> jobs: array<vec4<u32>>;
@group(0) @binding(5) var<storage, read> keeps: array<vec4<u32>>;
@group(0) @binding(6) var<storage, read> ksegs: array<u32>;
@group(0) @binding(7) var<storage, read_write> outv: array<f32>;

const PV: u32 = 9u;
const SV: u32 = 7u;
const FIRST_MEMBER: u32 = 1u;
const GROUP_ENDS: u32 = 2u;
const PRIM_ZERO: u32 = 4u;
const GROUP_STARTS: u32 = 8u;
const CLIP_GROUP: u32 = 16u;
const ALL_SEGS: u32 = 32u;

fn smin(a: f32, b: f32, k: f32) -> f32 {
 if (k <= 1e-6) { return min(a, b); }
 let h = max(k - abs(a - b), 0.0)/k;
 return min(a, b) - h*h*k*0.25;
}

fn combine(d: f32, dp: f32, op: f32, k: f32) -> f32 {
 if (op == 1.0) { return -smin(-d, dp, k); }
 if (op == 2.0) { return -smin(-d, -dp, k); }
 return smin(d, dp, k);
}

fn roundCone(rho2: f32, ax: f32, l2: f32, r1: f32, r2: f32) -> f32 {
 let bz = ax - l2;
 let rr = r1 - r2;
 let a2 = l2 - rr*rr;
 if (a2 <= 0.0) {
  return min(sqrt(rho2 + ax*ax/l2) - r1, sqrt(rho2 + bz*bz/l2) - r2);
 }
 let il2 = 1.0/l2;
 let x2 = rho2*l2*l2;
 let y2 = ax*ax*l2;
 let z2 = bz*bz*l2;
 var k = rr*rr*x2;
 if (rr < 0.0) { k = -k; }
 if (rr == 0.0) { k = 0.0; }
 var cz = a2*z2;
 if (bz < 0.0) { cz = -cz; }
 if (cz > k) { return sqrt(x2 + z2)*il2 - r2; }
 var cy = a2*y2;
 if (ax < 0.0) { cy = -cy; }
 if (cy < k) { return sqrt(x2 + y2)*il2 - r1; }
 return (sqrt(x2*a2*il2) + ax*rr)*il2 - r1;
}

fn segDist(j: u32, p0: vec3<f32>) -> f32 {
 let v0 = segs[j*SV];
 let v1 = segs[j*SV + 1u];
 let v2 = segs[j*SV + 2u];
 let v3 = segs[j*SV + 3u];
 let v4 = segs[j*SV + 4u];
 let ba = v1.xyz;
 let b2 = v0.w;
 var p = p0;
 let g5 = segs[j*SV + 5u];
 if (g5.x != 0.0 && b2 > 1e-12) {
  let g6 = segs[j*SV + 6u];
  let pa = p - v0.xyz;
  let h = clamp(dot(pa, ba)/b2, 0.0, 1.0);
  var s = v2.xyz + v3.xyz*h;
  s = s - ba*(dot(s, ba)/b2);
  let sn = length(s);
  if (sn >= 1e-12) {
   s = s/sn;
   let u = dot(pa, s);
   var w = v4.z + (v4.w - v4.z)*h;
   if (w <= 0.0) { w = v4.x + (v4.y - v4.x)*h; }
   w = max(w, g6.z);
   var f = clamp((u/w + 1.0)/2.0, 0.0, 1.0);
   if (g6.x != 1.0) {
    if (f > 0.0) { f = pow(f, g6.x); } else { f = 0.0; }
   }
   let t = v3.w + (g6.w - v3.w)*h;
   let off = f*(g5.w + g5.z*sin(g5.y*t + g6.y));
   let bl = sqrt(b2);
   let n = vec3<f32>(ba.y*s.z - ba.z*s.y, ba.z*s.x - ba.x*s.z, ba.x*s.y - ba.y*s.x)/bl;
   p = p + n*off;
  }
 }
 let pa = p - v0.xyz;
 if (b2 <= 1e-12) {
  return length(pa) - max(v4.x, v4.y);
 }
 let ax = dot(pa, ba);
 let t = ax/b2;
 let h = clamp(t, 0.0, 1.0);
 var dv = pa - ba*t;
 var rho2 = dot(dv, dv);
 let w = v4.z + (v4.w - v4.z)*h;
 if (w > 0.0) {
  var s = v2.xyz + v3.xyz*h;
  s = s - ba*(dot(s, ba)/b2);
  let n = length(s);
  if (n >= 1e-12) {
   let u = dot(dv, s)/n;
   if (v1.w > 0.0) {
    let c = v1.w*min(u*u, w*w)/w;
    let bl = sqrt(b2)*n;
    let nn = vec3<f32>(ba.y*s.z - ba.z*s.y, ba.z*s.x - ba.x*s.z, ba.x*s.y - ba.y*s.x)/bl;
    dv = dv - nn*c;
    rho2 = dot(dv, dv);
   }
   let e = max(abs(u) - w, 0.0);
   rho2 = max(rho2 - u*u, 0.0) + e*e;
  }
 }
 return roundCone(rho2, ax, b2, v4.x, v4.y)*v2.w;
}

fn local(base: u32, p: vec3<f32>) -> vec3<f32> {
 let q = p - prims[base + 1u].xyz;
 let r0 = prims[base + 2u];
 if (r0.w == 0.0) { return q; }
 return q.x*r0.xyz + q.y*prims[base + 3u].xyz + q.z*prims[base + 4u].xyz;
}

fn shapeDist(base: u32, e: vec4<u32>, p: vec3<f32>) -> f32 {
 let kind = prims[base].x;
 if (kind == 1.0) {
  return length(p - prims[base + 1u].xyz) - prims[base + 3u].w;
 }
 if (kind == 2.0) {
  let q = local(base, p);
  let r = prims[base + 5u].xyz;
  let k0 = length(q/r);
  if (k0 < 1e-9) { return -min(r.x, min(r.y, r.z)); }
  let k1 = length(q/(r*r));
  return k0*(k0 - 1.0)/k1;
 }
 if (kind == 3.0) {
  let a = prims[base + 6u].xyz;
  let pa = p - a;
  let ba = prims[base + 7u].xyz - a;
  let b2 = dot(ba, ba);
  var h = 0.0;
  if (b2 > 1e-12) { h = clamp(dot(pa, ba)/b2, 0.0, 1.0); }
  let r1 = prims[base + 3u].w;
  return length(pa - ba*h) - (r1 + (prims[base + 4u].w - r1)*h);
 }
 if (kind == 4.0) {
  let q = abs(local(base, p)) - prims[base + 8u].xyz;
  return length(max(q, vec3<f32>(0.0))) + min(max(q.x, max(q.y, q.z)), 0.0) - prims[base + 5u].w;
 }
 if (kind == 5.0) {
  let q = local(base, p);
  let qx = length(q.xz) - prims[base + 3u].w;
  return length(vec2<f32>(qx, q.y)) - prims[base + 4u].w;
 }
 var d = 3.0e38;
 if ((e.w & ALL_SEGS) != 0u) {
  for (var j = e.y; j < e.y + e.z; j = j + 1u) {
   d = min(d, segDist(j, p));
  }
 } else {
  for (var j = e.y; j < e.y + e.z; j = j + 1u) {
   d = min(d, segDist(ksegs[j], p));
  }
 }
 return d*prims[base + 8u].w;
}

fn primDist(e: vec4<u32>, p: vec3<f32>) -> f32 {
 let base = e.x*PV;
 let d = shapeDist(base, e, p);
 let ax = i32(prims[base].z);
 if (ax < 0) { return d; }
 var m = p;
 m[ax] = -m[ax];
 return min(d, shapeDist(base, e, m));
}

fn coord(c: i32, i: u32) -> f32 {
 if (c == P.mirAx) { return f32(i32(i) - P.half)*P.voxel; }
 return P.minB[c] + f32(i)*P.voxel;
}

fn sdf(off: u32, cnt: u32, p: vec3<f32>) -> f32 {
 var d = 1e9;
 var gd = 0.0;
 var cd = 1e9;
 for (var n = off; n < off + cnt; n = n + 1u) {
  let e = keeps[n];
  let pr = prims[e.x*PV];
  let dp = primDist(e, p);
  let k = prims[e.x*PV + 1u].w;
  if (pr.w >= 0.0) {
   if ((e.w & FIRST_MEMBER) != 0u) { gd = dp; } else { gd = combine(gd, dp, pr.y, k); }
   if ((e.w & GROUP_ENDS) == 0u) { continue; }
   if ((e.w & CLIP_GROUP) != 0u) { cd = gd; }
   if ((e.w & GROUP_STARTS) != 0u) {
    d = gd;
   } else {
    let g = groups[u32(pr.w)];
    d = combine(d, gd, g.x, g.y);
   }
   continue;
  }
  if ((e.w & PRIM_ZERO) != 0u) {
   d = dp;
   continue;
  }
  d = combine(d, dp, pr.y, k);
 }
 if (P.clip == 0u) { return d; }
 let bd = max(max(max(P.clipLo.x - p.x, p.x - P.clipHi.x), max(P.clipLo.y - p.y, p.y - P.clipHi.y)), max(P.clipLo.z - p.z, p.z - P.clipHi.z));
 return max(d, max(cd - P.clipK, bd));
}

// sample fills the corners of page wid: its job is the brick and the levels it is sampled from and to, then its keep's offset and count.
@compute @workgroup_size(64)
fn sample(@builtin(workgroup_id) wid: vec3<u32>, @builtin(local_invocation_index) li: u32) {
 let pi = wid.y*P.stride + wid.x;
 if (pi >= P.count) { return; }
 let j0 = jobs[2u*pi];
 let j1 = jobs[2u*pi + 1u];
 let nx = min(8u, P.nx + 1u - j0.x*8u);
 let ny = min(8u, P.ny + 1u - j0.y*8u);
 let nz = min(8u, P.nz + 1u - j0.z*8u);
 for (var c = li; c < 512u; c = c + 64u) {
  let lx = c & 7u;
  let ly = (c >> 3u) & 7u;
  let lz = c >> 6u;
  if (lx >= nx || ly >= ny || lz >= nz) { continue; }
  let onFace = lx == 0u || ly == 0u || lz == 0u;
  if ((j1.x == 1u && !onFace) || (j0.w == 1u && onFace)) { continue; }
  let p = vec3<f32>(coord(0, j0.x*8u + lx), coord(1, j0.y*8u + ly), coord(2, j0.z*8u + lz));
  outv[pi*512u + c] = sdf(j1.y, j1.z, p);
 }
}

// place moves the vertex of one cell from its edge crossings' mass point onto the surface by two Newton steps within the cell's inset box, as PlaceCellVertex does for a cell no sharp primitive gates, and writes it and the field's gradient there. Its job is the mass point and its keep's offset, the box's low corner and the keep's count, and the box's high corner.
@compute @workgroup_size(64)
fn place(@builtin(global_invocation_id) gid: vec3<u32>) {
 let ci = gid.y*P.stride*64u + gid.x;
 if (ci >= P.count) { return; }
 let j0 = jobs[3u*ci];
 let j1 = jobs[3u*ci + 1u];
 let lo = bitcast<vec3<f32>>(j1.xyz);
 let hi = bitcast<vec3<f32>>(jobs[3u*ci + 2u].xyz);
 let off = j0.w;
 let cnt = j1.w;
 var p = bitcast<vec3<f32>>(j0.xyz);
 let e = P.voxel*0.25;
 let ex = vec3<f32>(e, 0.0, 0.0);
 let ey = vec3<f32>(0.0, e, 0.0);
 let ez = vec3<f32>(0.0, 0.0, e);
 for (var it = 0; it < 2; it = it + 1) {
  let fv = sdf(off, cnt, p);
  let g = vec3<f32>(sdf(off, cnt, p + ex) - sdf(off, cnt, p - ex), sdf(off, cnt, p + ey) - sdf(off, cnt, p - ey), sdf(off, cnt, p + ez) - sdf(off, cnt, p - ez))/(2.0*e);
  let g2 = dot(g, g);
  if (g2 < 1e-12) { break; }
  p = clamp(p - g*(fv/g2), lo, hi);
 }
 var n = vec3<f32>(sdf(off, cnt, p + ex) - sdf(off, cnt, p - ex), sdf(off, cnt, p + ey) - sdf(off, cnt, p - ey), sdf(off, cnt, p + ez) - sdf(off, cnt, p - ez));
 if (dot(n, n) > 1e-12) { n = normalize(n); } else { n = vec3<f32>(0.0, 1.0, 0.0); }
 outv[6u*ci] = p.x;
 outv[6u*ci + 1u] = p.y;
 outv[6u*ci + 2u] = p.z;
 outv[6u*ci + 3u] = n.x;
 outv[6u*ci + 4u] = n.y;
 outv[6u*ci + 5u] = n.z;
}
`

// Keep entry flags of sculptSampleWGSL.
const (
	sculptKeepFirstMember = 1 << iota
	sculptKeepGroupEnds
	sculptKeepPrimZero
	sculptKeepGroupStarts
	sculptKeepClipGroup
	sculptKeepAllSegs
)

// sculptGPUPrimVec4 is the number of vec4s of a primitive record.
const sculptGPUPrimVec4 = 9

// sculptGPUParamsSize is the size of sculptSampleWGSL's Params uniform.
const sculptGPUParamsSize = 80

// sculptGPUBatch is the most pages one sample dispatch fills, and sculptGPUPlaceBatch the most cells one place dispatch moves, which bound their buffers to a few tens of megabytes.
const (
	sculptGPUBatch      = 16384
	sculptGPUPlaceBatch = 1 << 20
)

// sculptGPUMinJobs is the fewest pages or cells worth a dispatch; fewer, such as a checkerboard fix's pages, go to the CPU.
const sculptGPUMinJobs = 64

// sculptGPUStride is the workgroups a dispatch spans along x before it wraps to the next row.
const sculptGPUStride = 4096

// SculptGPU evaluates a sculpt's signed distance field on a hardware GPU in float32 for Polygonize: it samples the corners of the voxel grid's pages, and places the vertex of each cell that changes sign by the two Newton steps PlaceCellVertex takes when no sharp primitive gates the cell. It evaluates spheres, ellipsoids, capsules, boxes, tori and stadium-section tubes, gathered or curled, mirrored, folded in blend groups and cut to a blend shell's group; a brick whose primitives include a panel, a lens or ellipse tube, a surface detail, a deform, a sharpWith seam or an outside field stays on the CPU, as does every brick of a field with a document detail or deform, and every vertex of a draft or of a cell a sharp primitive gates. Its values differ from the CPU's float64 ones by float32 rounding: a corner within about 1e-7 of the surface can change sign, and a vertex move off the surface by about 1e-6 of the sculpt's size, though in a cell where the field's gradient is small, so that the first Newton step overshoots and the cell's box clamps it, the vertex can also slide along the surface by a few hundredths of a voxel.
type SculptGPU struct {
	// mu runs one dispatch at a time: separate shells' grids extract in parallel.
	mu     sync.Mutex
	hw     *gpu.HardwareRenderer
	dev    *gpu.Device
	layout *gpu.BindGroupLayout
	sample *gpu.ComputePipeline
	place  *gpu.ComputePipeline
}

// NewSculptGPU compiles the sampler on hw, which must support compute shaders. hw stays the caller's to close, after the SculptGPU.
func NewSculptGPU(hw *gpu.HardwareRenderer) (*SculptGPU, error) {
	if hw == nil {
		return nil, errors.New("sculpt: no hardware GPU")
	}
	dev := hw.Device()
	if !dev.SupportsCompute() {
		return nil, errors.New("sculpt: the hardware GPU has no compute shaders")
	}
	s := &SculptGPU{hw: hw, dev: dev}
	entries := []gpu.BindGroupLayoutEntry{{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingUniform}}
	for b := uint32(1); b <= 6; b++ {
		entries = append(entries, gpu.BindGroupLayoutEntry{Binding: b, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead})
	}
	entries = append(entries, gpu.BindGroupLayoutEntry{Binding: 7, Visibility: gpu.StageCompute, Type: gpu.BindingStorage})
	var err error
	if s.layout, err = dev.CreateBindGroupLayout(nil, entries); err != nil {
		return nil, err
	}
	for _, e := range []struct {
		name string
		pipe **gpu.ComputePipeline
	}{{"sample", &s.sample}, {"place", &s.place}} {
		mod, err := gpu.CompileWGSL(sculptSampleWGSL)
		if err != nil {
			s.Close()
			return nil, fmt.Errorf("sculpt %s: %w", e.name, err)
		}
		if *e.pipe, err = dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
			Label:   "kiln.sculpt." + e.name,
			Compute: gpu.ShaderStage{Module: mod, EntryPoint: e.name},
			Layouts: []*gpu.BindGroupLayout{s.layout},
		}); err != nil {
			s.Close()
			return nil, fmt.Errorf("sculpt %s: %w", e.name, err)
		}
	}
	return s, nil
}

// Close releases the sampler; the hardware renderer stays open.
func (s *SculptGPU) Close() {
	if s == nil {
		return
	}
	for _, p := range []*gpu.ComputePipeline{s.sample, s.place} {
		if p != nil {
			p.Close()
		}
	}
	if s.layout != nil {
		s.layout.Close()
	}
}

// SetGPU makes Polygonize evaluate f, and every separate shell's field, on s; nil keeps them on the CPU.
func (f *SculptField) SetGPU(s *SculptGPU) {
	f.sampler = s
	for k := range f.Shells {
		f.Shells[k].Field.SetGPU(s)
	}
}

// sculptGPUField is a field packed for the GPU: its primitive, sub-segment and group records, which primitives the GPU evaluates (ok), and each tube's first sub-segment and count.
type sculptGPUField struct {
	prims, segs, groups []float32
	ok                  []bool
	segBase, segCount   []uint32
}

// packGPUField packs f, or reports false when no brick of it can go to the GPU.
func packGPUField(f *SculptField) (*sculptGPUField, bool) {
	if f.deform != nil || (f.Detail != nil && !f.noDetail) {
		return nil, false
	}
	p := &sculptGPUField{ok: make([]bool, len(f.Prims)), segBase: make([]uint32, len(f.Prims)), segCount: make([]uint32, len(f.Prims))}
	ops := map[string]float32{"union": 0, "subtract": 1, "intersect": 2}
	kinds := map[string]float32{"sphere": 1, "ellipsoid": 2, "capsule": 3, "box": 4, "torus": 5}
	anyOK := false
	for i := range f.Prims {
		cp := &f.Prims[i]
		kind, ok := kinds[cp.Shape]
		gatherScale := float32(1)
		if cp.Tube != nil {
			kind = 6
			base := len(p.segs) / scenesculpt.TubeGPUFloats
			var segs []float32
			if segs, gatherScale, ok = cp.Tube.PackGPU(p.segs); ok {
				p.segs = segs
				p.segBase[i], p.segCount[i] = uint32(base), uint32(len(cp.Tube.Segs))
			}
		}
		op, opOK := ops[cp.Op]
		ok = ok && opOK && cp.Sdf == nil && cp.Panel == nil && (cp.Detail == nil || f.noDetail) && (len(cp.Pairs) == 0 || cp.K == 0)
		if cp.Group >= 0 {
			g := &f.Groups[cp.Group]
			ok = ok && g.Deform == nil && (g.Detail == nil || f.noDetail)
		}
		mir := float32(-1)
		if cp.MirrorAxis != "" {
			mir = float32(scenesculpt.AxisIdx(cp.MirrorAxis))
		}
		rot := float32(0)
		if cp.Rotated {
			rot = 1
		}
		r := &cp.Rot
		p.prims = append(p.prims,
			kind, op, mir, float32(cp.Group),
			float32(cp.Pos[0]), float32(cp.Pos[1]), float32(cp.Pos[2]), float32(cp.K),
			float32(r[0][0]), float32(r[0][1]), float32(r[0][2]), rot,
			float32(r[1][0]), float32(r[1][1]), float32(r[1][2]), float32(cp.R1),
			float32(r[2][0]), float32(r[2][1]), float32(r[2][2]), float32(cp.R2),
			float32(cp.Radii[0]), float32(cp.Radii[1]), float32(cp.Radii[2]), float32(cp.Round),
			float32(cp.A[0]), float32(cp.A[1]), float32(cp.A[2]), 0,
			float32(cp.B[0]), float32(cp.B[1]), float32(cp.B[2]), 0,
			float32(cp.HalfSize[0]), float32(cp.HalfSize[1]), float32(cp.HalfSize[2]), gatherScale,
		)
		p.ok[i] = ok
		anyOK = anyOK || ok
	}
	if !anyOK {
		return nil, false
	}
	for gi := range f.Groups {
		p.groups = append(p.groups, ops[f.Groups[gi].Op], float32(f.Groups[gi].K), 0, 0)
	}
	if len(p.groups) == 0 {
		p.groups = make([]float32, 4)
	}
	if len(p.segs) == 0 {
		p.segs = make([]float32, scenesculpt.TubeGPUFloats)
	}
	return p, true
}

// gpuKeep reports whether the GPU evaluates every primitive of keep but its paints, which never move the surface.
func (p *sculptGPUField) gpuKeep(f *SculptField, keep *scenesculpt.SculptKeep) bool {
	for _, i := range keep.Prims {
		if f.Prims[i].Op != "paint" && !p.ok[i] {
			return false
		}
	}
	return true
}

// sculptGPUKeeps packs keep lists into the shader's keep entries and the sub-segments they list.
type sculptGPUKeeps struct {
	entries, ksegs []uint32
}

// add packs keep, leaving out its paints, and returns its entries' offset and count.
func (kp *sculptGPUKeeps) add(f *SculptField, pf *sculptGPUField, keep *scenesculpt.SculptKeep) (uint32, uint32) {
	off := len(kp.entries) / 4
	for kn := range keep.Prims {
		i := int(keep.Prims[kn])
		cp := &f.Prims[i]
		if cp.Op == "paint" {
			continue
		}
		var flags uint32
		if cp.Group >= 0 {
			grp := &f.Groups[cp.Group]
			if int32(i) == grp.Members[0] {
				flags |= sculptKeepFirstMember
			}
			if f.groupEnds(keep, kn) {
				flags |= sculptKeepGroupEnds
			}
			if grp.Members[0] == 0 {
				flags |= sculptKeepGroupStarts
			}
			if int(cp.Group) == f.Clip-1 {
				flags |= sculptKeepClipGroup
			}
		} else if i == 0 {
			flags |= sculptKeepPrimZero
		}
		segOff, segCnt := uint32(0), uint32(0)
		if cp.Tube != nil {
			if sub := keep.TubeSegs(kn); sub != nil {
				segOff, segCnt = uint32(len(kp.ksegs)), uint32(len(sub))
				for _, j := range sub {
					kp.ksegs = append(kp.ksegs, pf.segBase[i]+uint32(j))
				}
			} else {
				segOff, segCnt = pf.segBase[i], pf.segCount[i]
				flags |= sculptKeepAllSegs
			}
		}
		kp.entries = append(kp.entries, uint32(i), segOff, segCnt, flags)
	}
	return uint32(off), uint32(len(kp.entries)/4 - off)
}

// samplePagesGPU samples on the field's GPU the requests whose pages fold only primitives it evaluates, in batches, and returns the requests left for the CPU. keepOf gives each request's keep, computing it when needed.
func (g *SculptGrid) samplePagesGPU(ctx context.Context, reqs []scenesculpt.PageRequest, keepOf func(n int) *scenesculpt.SculptKeep) ([]scenesculpt.PageRequest, error) {
	s := g.f.sampler
	if s == nil || len(reqs) < sculptGPUMinJobs {
		return reqs, nil
	}
	pf, ok := packGPUField(g.f)
	if !ok {
		return reqs, nil
	}
	keeps := make([]*scenesculpt.SculptKeep, len(reqs))
	if err := scenesculpt.ParallelCtx(ctx, len(reqs), func(n int) { keeps[n] = keepOf(n) }); err != nil {
		return nil, err
	}
	var cpu, onGPU []scenesculpt.PageRequest
	var gpuKeeps []*scenesculpt.SculptKeep
	for n, r := range reqs {
		if pf.gpuKeep(g.f, keeps[n]) {
			onGPU, gpuKeeps = append(onGPU, r), append(gpuKeeps, keeps[n])
		} else {
			cpu = append(cpu, r)
		}
	}
	if len(onGPU) < sculptGPUMinJobs {
		return reqs, nil
	}
	for b0 := 0; b0 < len(onGPU); b0 += sculptGPUBatch {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b1 := min(b0+sculptGPUBatch, len(onGPU))
		if err := g.sampleBatch(pf, onGPU[b0:b1], gpuKeeps[b0:b1]); err != nil {
			return nil, err
		}
	}
	return cpu, nil
}

// sampleBatch samples one batch of pages on the GPU and stores the corners they request.
func (g *SculptGrid) sampleBatch(pf *sculptGPUField, reqs []scenesculpt.PageRequest, keeps []*scenesculpt.SculptKeep) error {
	var kp sculptGPUKeeps
	jobs := make([]uint32, 0, 8*len(reqs))
	for n, r := range reqs {
		off, cnt := kp.add(g.f, pf, keeps[n])
		bx, by, bz := r.Brick%g.pbx, (r.Brick/g.pbx)%g.pby, r.Brick/(g.pbx*g.pby)
		jobs = append(jobs, uint32(bx), uint32(by), uint32(bz), uint32(r.From), uint32(r.To), off, cnt, 0)
	}
	data, err := g.f.sampler.run(g.f, pf, &kp, g.f.sampler.sample, jobs, len(reqs), [3]uint32{uint32(min(len(reqs), sculptGPUStride)), uint32((len(reqs) + sculptGPUStride - 1) / sculptGPUStride), 1}, scenesculpt.SculptBrickCells)
	if err != nil {
		return err
	}
	for n, r := range reqs {
		bx, by, bz := r.Brick%g.pbx, (r.Brick/g.pbx)%g.pby, r.Brick/(g.pbx*g.pby)
		vals := g.vals[g.Page[r.Brick]]
		src := data[4*scenesculpt.SculptBrickCells*n:]
		for lz := range min(scenesculpt.SculptBrick, g.nz+1-bz*scenesculpt.SculptBrick) {
			for ly := range min(scenesculpt.SculptBrick, g.ny+1-by*scenesculpt.SculptBrick) {
				for lx := range min(scenesculpt.SculptBrick, g.nx+1-bx*scenesculpt.SculptBrick) {
					onFace := lx == 0 || ly == 0 || lz == 0
					if (r.To == scenesculpt.PageFaces && !onFace) || (r.From == scenesculpt.PageFaces && onFace) {
						continue
					}
					c := (lz*scenesculpt.SculptBrick+ly)*scenesculpt.SculptBrick + lx
					vals[c] = float64(math.Float32frombits(binary.LittleEndian.Uint32(src[4*c:])))
				}
			}
		}
	}
	return nil
}

// sculptGPUCell is a cell whose vertex the GPU places: its active brick's slot s and index li there, its edge crossings' mass point and its inset box.
type sculptGPUCell struct {
	s, li     int
	p, lo, hi [3]float64
}

// sculptGPUVertex is a vertex the GPU placed and its normal.
type sculptGPUVertex struct {
	pos, nrm [3]float32
}

// placeVerticesGPU places on the field's GPU the vertices of the cells whose bricks fold only primitives it evaluates and that no sharp primitive gates, returning them by active brick slot and cell (index+1 into the vertices, 0 for a cell left to the CPU); nil when the field has no GPU or nothing to place there.
func (g *SculptGrid) placeVerticesGPU(ctx context.Context) ([]int32, []sculptGPUVertex, error) {
	f := g.f
	if f.sampler == nil || f.Draft {
		return nil, nil, nil
	}
	pf, ok := packGPUField(f)
	if !ok {
		return nil, nil, nil
	}
	nx, ny, nz := f.Nx, f.Ny, f.Nz
	perBrick := make([][]sculptGPUCell, len(g.Actives))
	if err := scenesculpt.ParallelCtx(ctx, len(g.Actives), func(s int) {
		b := int(g.Actives[s])
		if !g.IsLive(b) || !pf.gpuKeep(f, g.keeps[g.Page[b]]) {
			return
		}
		bx, by, bz := b%g.pbx, (b/g.pbx)%g.pby, b/(g.pbx*g.pby)
		var hits []int32
		var cells []sculptGPUCell
		for li := range scenesculpt.SculptBrickCells {
			x, y, z := bx*scenesculpt.SculptBrick+li%scenesculpt.SculptBrick, by*scenesculpt.SculptBrick+li/scenesculpt.SculptBrick%scenesculpt.SculptBrick, bz*scenesculpt.SculptBrick+li/(scenesculpt.SculptBrick*scenesculpt.SculptBrick)
			if x >= nx || y >= ny || z >= nz {
				continue
			}
			var cval [2][2][2]float64
			for dz := range 2 {
				for dy := range 2 {
					for dx := range 2 {
						cval[dx][dy][dz] = *g.At(x+dx, y+dy, z+dz)
					}
				}
			}
			if !scenesculpt.CellCrosses(&cval) {
				continue
			}
			if hits = f.SharpGate(x, y, z, hits[:0]); len(hits) > 0 {
				continue
			}
			p, lo, hi, ok := f.cellMassPoint(&cval, x, y, z)
			if ok {
				cells = append(cells, sculptGPUCell{s: s, li: li, p: p, lo: lo, hi: hi})
			}
		}
		perBrick[s] = cells
	}); err != nil {
		return nil, nil, err
	}
	var cells []sculptGPUCell
	for _, c := range perBrick {
		cells = append(cells, c...)
	}
	if len(cells) < sculptGPUMinJobs {
		return nil, nil, nil
	}
	index := make([]int32, len(g.Actives)*scenesculpt.SculptBrickCells)
	verts := make([]sculptGPUVertex, len(cells))
	for c0 := 0; c0 < len(cells); c0 += sculptGPUPlaceBatch {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		batch := cells[c0:min(c0+sculptGPUPlaceBatch, len(cells))]
		var kp sculptGPUKeeps
		keepAt := map[int][2]uint32{}
		jobs := make([]uint32, 0, 12*len(batch))
		f32 := func(v float64) uint32 { return math.Float32bits(float32(v)) }
		for _, c := range batch {
			k, seen := keepAt[c.s]
			if !seen {
				off, cnt := kp.add(f, pf, g.keeps[g.Page[g.Actives[c.s]]])
				k = [2]uint32{off, cnt}
				keepAt[c.s] = k
			}
			jobs = append(jobs, f32(c.p[0]), f32(c.p[1]), f32(c.p[2]), k[0], f32(c.lo[0]), f32(c.lo[1]), f32(c.lo[2]), k[1], f32(c.hi[0]), f32(c.hi[1]), f32(c.hi[2]), 0)
		}
		groups := (len(batch) + 63) / 64
		data, err := f.sampler.run(f, pf, &kp, f.sampler.place, jobs, len(batch), [3]uint32{uint32(min(groups, sculptGPUStride)), uint32((groups + sculptGPUStride - 1) / sculptGPUStride), 1}, 6)
		if err != nil {
			return nil, nil, err
		}
		for n, c := range batch {
			var v sculptGPUVertex
			for k := range 3 {
				v.pos[k] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*(6*n+k):]))
				v.nrm[k] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*(6*n+3+k):]))
			}
			verts[c0+n] = v
			index[c.s*scenesculpt.SculptBrickCells+c.li] = int32(c0 + n + 1)
		}
	}
	return index, verts, nil
}

// run dispatches pipe over groups with f's records, kp's keep entries and jobs, n jobs of outPerJob floats each, and reads the results back.
func (s *SculptGPU) run(f *SculptField, pf *sculptGPUField, kp *sculptGPUKeeps, pipe *gpu.ComputePipeline, jobs []uint32, n int, groups [3]uint32, outPerJob int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entries, ksegs := kp.entries, kp.ksegs
	if len(entries) == 0 {
		entries = make([]uint32, 4)
	}
	if len(ksegs) == 0 {
		ksegs = make([]uint32, 1)
	}
	params := make([]byte, sculptGPUParamsSize)
	put := func(o int, v uint32) { binary.LittleEndian.PutUint32(params[o:], v) }
	putF := func(o int, v float64) { put(o, math.Float32bits(float32(v))) }
	for c := range 3 {
		putF(4*c, f.MinB[c])
	}
	putF(12, f.InternalVoxel)
	put(16, uint32(f.Nx))
	put(20, uint32(f.Ny))
	put(24, uint32(f.Nz))
	put(28, uint32(int32(f.MirAx)))
	put(32, uint32(int32(f.Half)))
	put(36, uint32(f.Clip))
	if f.Clip > 0 {
		putF(40, f.Groups[f.Clip-1].K)
	}
	put(44, uint32(n))
	dims := [3]int{f.Nx, f.Ny, f.Nz}
	m := 1.5 * f.InternalVoxel
	for c := range 3 {
		putF(48+4*c, f.GridCoord(c, 0)+m)
		putF(64+4*c, f.GridCoord(c, dims[c])-m)
	}
	put(60, sculptGPUStride)

	var bufs []*gpu.Buffer
	var group *gpu.BindGroup
	defer func() {
		if group != nil {
			group.Close()
		}
		for _, b := range bufs {
			b.Close()
		}
	}()
	buffer := func(label string, data []byte, size uint64, usage gpu.BufferUsage) (*gpu.Buffer, error) {
		desc := gpu.BufferDesc{Label: label, Usage: usage}
		if data != nil {
			desc.Data = data
		} else {
			desc.Size = size
		}
		b, err := s.dev.CreateBuffer(nil, desc)
		if err != nil {
			return nil, fmt.Errorf("sculpt GPU: %s: %w", label, err)
		}
		bufs = append(bufs, b)
		return b, nil
	}
	var gentries []gpu.BindGroupEntry
	for k, in := range [][]byte{params, f32Bytes(pf.prims), f32Bytes(pf.segs), f32Bytes(pf.groups), u32Bytes(jobs), u32Bytes(entries), u32Bytes(ksegs)} {
		usage := gpu.UsageStorage
		if k == 0 {
			usage = gpu.UsageUniform
		}
		b, err := buffer("kiln.sculpt.in", in, 0, usage)
		if err != nil {
			return nil, err
		}
		gentries = append(gentries, gpu.BindGroupEntry{Binding: uint32(k), Buffer: b})
	}
	outSize := uint64(4 * outPerJob * n)
	out, err := buffer("kiln.sculpt.out", nil, outSize, gpu.UsageStorage|gpu.UsageCopySrc)
	if err != nil {
		return nil, err
	}
	gentries = append(gentries, gpu.BindGroupEntry{Binding: 7, Buffer: out})
	if group, err = s.dev.CreateBindGroup(nil, s.layout, gentries); err != nil {
		return nil, fmt.Errorf("sculpt GPU: bind group: %w", err)
	}
	enc := s.dev.BeginEncoder()
	pass := enc.BeginComputePass()
	pass.SetPipeline(pipe)
	pass.SetBindGroup(0, group)
	err = pass.Dispatch(groups[0], groups[1], groups[2])
	pass.End()
	if err != nil {
		return nil, err
	}
	s.dev.Submit(enc.Finish())
	var data []byte
	var readErr error
	s.dev.ReadBuffer(out, 0, outSize, func(d []byte, e error) {
		data, readErr = append([]byte(nil), d...), e
	})
	s.hw.WaitIdle()
	if err := s.hw.LastError(); err != nil {
		return nil, err
	}
	if readErr != nil {
		return nil, readErr
	}
	if uint64(len(data)) != outSize {
		return nil, fmt.Errorf("sculpt GPU: read back %d bytes, want %d", len(data), outSize)
	}
	return data, nil
}

func f32Bytes(v []float32) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], math.Float32bits(x))
	}
	return out
}

func u32Bytes(v []uint32) []byte {
	out := make([]byte, 4*len(v))
	for i, x := range v {
		binary.LittleEndian.PutUint32(out[4*i:], x)
	}
	return out
}

// cellMassPoint is the mass point of the edge crossings of cell (x, y, z), whose corner values are cval, and the cell's box inset by 0.05 voxel, as PlaceCellVertex starts from them; ok is false for a cell with no crossing.
func (f *SculptField) cellMassPoint(cval *[2][2][2]float64, x, y, z int) (p, lo, hi [3]float64, ok bool) {
	var sum [3]float64
	crossings := 0
	for _, e := range scenesculpt.SculptCubeEdges {
		a, b := e[0], e[1]
		va, vb := cval[a[0]][a[1]][a[2]], cval[b[0]][b[1]][b[2]]
		if (va < 0) == (vb < 0) {
			continue
		}
		t := va / (va - vb)
		for c := range 3 {
			sum[c] += float64(a[c]) + t*float64(b[c]-a[c])
		}
		crossings++
	}
	if crossings == 0 {
		return p, lo, hi, false
	}
	inv := 1.0 / float64(crossings)
	inset := f.InternalVoxel * 0.05
	cell := [3]int{x, y, z}
	for c := range 3 {
		p[c] = f.MinB[c] + (float64(cell[c])+sum[c]*inv)*f.InternalVoxel
		lo[c], hi[c] = f.GridCoord(c, cell[c])+inset, f.GridCoord(c, cell[c]+1)-inset
	}
	return p, lo, hi, true
}
