package sceneclothedit2

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/gpupace"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenelay"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

// sculptSampleWGSL evaluates SdfOf, folding the primitives a brick's keep lists, at the corners of the grid's pages (sample), at any points (points) and to place the vertices of the cells that change sign (place). A primitive record is sculptGPUPrimVec4 vec4s: kind, op, mirror axis and group; pos and k; the rotation's three rows with rotated, r1 and r2; radii and round; a and the primitive's detail record; b and its panel record; half size and the gather's distance scale. A sphere, an ellipsoid or a tube with lobes keeps them where a shape of two points has b and a box its half size: the panels to a radian, 0 for none, the phase and the sharpness; the depth, the factor on the distance and a tube's largest radius. recs holds the records of other lengths, floats and integers mixed: first a vec4 for each group, its op, k and detail record, then the detail and panel records of sculpt_gpu_wgsl.go, which a record number of 0 leaves out. segs holds the tubes' sub-segments, SV vec4s each (compiledTube.PackGPU). A keep entry is the primitive, its sub-segments' offset and count in ksegs (or, with sculptKeepAllSegs, in segs itself) and flags; a band has the entries of the solid it lies on (sculptLayWGSL) for sub-segments.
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
 detail: u32,
 clipAx: u32,
}

@group(0) @binding(0) var<uniform> P: Params;
@group(0) @binding(1) var<storage, read> prims: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read> segs: array<vec4<f32>>;
@group(0) @binding(3) var<storage, read> recs: array<vec4<u32>>;
@group(0) @binding(4) var<storage, read> jobs: array<vec4<u32>>;
@group(0) @binding(5) var<storage, read> keeps: array<vec4<u32>>;
@group(0) @binding(6) var<storage, read> ksegs: array<u32>;
@group(0) @binding(7) var<storage, read_write> outv: array<f32>;

const PV: u32 = 9u;
const SV: u32 = 10u;
const FIRST_MEMBER: u32 = 1u;
const GROUP_ENDS: u32 = 2u;
const PRIM_ZERO: u32 = 4u;
const GROUP_STARTS: u32 = 8u;
const CLIP_GROUP: u32 = 16u;
const ALL_SEGS: u32 = 32u;
const LAID: f32 = 8.0;

fn recf(i: u32) -> vec4<f32> { return bitcast<vec4<f32>>(recs[i]); }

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

// roundCone is the CPU's, in the units of the distances themselves: its products of six lengths would underflow for the sub-segments of a sculpt a centimetre large. x is the place along the segment, l its length.
fn roundCone(rho2: f32, x: f32, l: f32, r1: f32, r2: f32) -> f32 {
 let z = x - l;
 let s = (r1 - r2)/l;
 let c2 = 1.0 - s*s;
 let d1 = sqrt(rho2 + x*x) - r1;
 let d2 = sqrt(rho2 + z*z) - r2;
 if (c2 <= 0.0) { return min(d1, d2); }
 let k = s*abs(s)*rho2;
 if (c2*z*abs(z) > k) { return d2; }
 if (c2*x*abs(x) < k) { return d1; }
 return sqrt(rho2*c2) + x*s - r1;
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
 if (v1.w < 0.0) { return sectionDist(j, u32(-v1.w) - 1u, p); }
 let pa = p - v0.xyz;
 if (b2 <= 1e-12) {
  return length(pa) - max(v4.x, v4.y);
 }
 let l = sqrt(b2);
 let x = dot(pa, ba)/l;
 let t = x/l;
 let h = clamp(t, 0.0, 1.0);
 var dv = pa - ba*t;
 var rho2 = dot(dv, dv);
 let w = v4.z + (v4.w - v4.z)*h;
 if (w > 0.0) {
  var s = v2.xyz + v3.xyz*h;
  s = s - ba*(dot(s, ba)/b2);
  let n = length(s);
  if (n >= 1e-12) {
   s = s/n;
   let u = dot(dv, s);
   if (v1.w > 0.0) {
    let r = v4.x + (v4.y - v4.x)*h;
    let o = abs(u) - w;
    var c = v1.w*(w + r);
    if (o <= 0.0) { c = v1.w*u*u/w; } else if (o < r) { c = v1.w*(w + o*(2.0 - o/r)); }
    dv = dv - cross(ba, s)*(c/l);
   }
   let e = max(abs(u) - w, 0.0);
   let off = dv - s*u;
   rho2 = dot(off, off) + e*e;
  }
 }
 return roundCone(rho2, x, l, v4.x, v4.y)*v2.w;
}

fn local(base: u32, p: vec3<f32>) -> vec3<f32> {
 let q = p - prims[base + 1u].xyz;
 let r0 = prims[base + 2u];
 if (r0.w == 0.0) { return q; }
 return q.x*r0.xyz + q.y*prims[base + 3u].xyz + q.z*prims[base + 4u].xyz;
}

// axis is the unit vector along axis a, 0 for any other a. Reflections and steps along an axis multiply by it rather than assign to a component picked by a variable, which Direct3D's compiler takes in no loop it cannot unroll.
fn axis(a: i32) -> vec3<f32> {
 return vec3<f32>(select(0.0, 1.0, a == 0), select(0.0, 1.0, a == 1), select(0.0, 1.0, a == 2));
}

// rigidDist is the distance to a sphere, ellipsoid, capsule, box or torus.
fn rigidDist(base: u32, p: vec3<f32>) -> f32 {
 let kind = prims[base].x;
 if (kind == 1.0) {
  return length(p - prims[base + 1u].xyz) - prims[base + 3u].w;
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
 let q = local(base, p);
 if (kind == 2.0) {
  let r = prims[base + 5u].xyz;
  let k0 = length(q/r);
  if (k0 < 1e-9) { return -min(r.x, min(r.y, r.z)); }
  let k1 = length(q/(r*r));
  return k0*(k0 - 1.0)/k1;
 }
 if (kind == 4.0) {
  let e = abs(q) - prims[base + 8u].xyz;
  return length(max(e, vec3<f32>(0.0))) + min(max(e.x, max(e.y, e.z)), 0.0) - prims[base + 5u].w;
 }
 let qx = length(q.xz) - prims[base + 3u].w;
 return length(vec2<f32>(qx, q.y)) - prims[base + 4u].w;
}

// grooves is the distance d of the plain body of the record at base with its lobes, as Lobes.At and Lobes.Inv give it. uv is the point's place across the body's axis, each way as a fraction of its half-width, towards a quarter turn and towards angle 0, and narrow how wide the body is there as a fraction of its widest.
fn grooves(base: u32, d: f32, uv: vec2<f32>, narrow: f32) -> f32 {
 let l = prims[base + 7u].xyz;
 let s = prims[base + 8u].xyz;
 let wide = length(uv);
 var g = 0.0;
 if (wide > 0.0) {
  let t = atan2(uv.x, uv.y)*l.x - l.y;
  let u = 2.0*abs(t - floor(t + 0.5));
  g = (1.0 - l.z)*(0.5 - 0.5*cos(3.141592653589793*u)) + l.z*u*u;
  if (s.x < 0.0) { g = g - 1.0; }
 }
 return (d + s.x*g*min(wide, 1.0)*narrow)*s.y;
}

// tubeGrooves is grooves for a tube whose sub-segment j is the nearest, its angle taken as compiledTube.around does.
fn tubeGrooves(base: u32, d: f32, j: u32, p: vec3<f32>) -> f32 {
 let v0 = segs[j*SV];
 let v4 = segs[j*SV + 4u];
 let ba = segs[j*SV + 1u].xyz;
 let pa = p - v0.xyz;
 var h = 0.0;
 var t = vec3<f32>(0.0);
 if (v0.w > 1e-12) { h = clamp(dot(pa, ba)/v0.w, 0.0, 1.0); }
 if (v0.w > 0.0) { t = ba/sqrt(v0.w); }
 var side = segs[j*SV + 2u].xyz + segs[j*SV + 3u].xyz*h;
 side = side - t*dot(side, t);
 let n = length(side);
 if (n > 0.0) { side = side/n; }
 let r = v4.x + (v4.y - v4.x)*h;
 let w = v4.z + (v4.w - v4.z)*h;
 if (r <= 1e-9) { return grooves(base, d, vec2<f32>(0.0, 1.0), 0.0); }
 return grooves(base, d, vec2<f32>(dot(pa, side)/(r + w), dot(pa, cross(side, t))/r), r/prims[base + 8u].z);
}

fn shapeDist(base: u32, e: vec4<u32>, p: vec3<f32>) -> f32 {
 let kind = prims[base].x;
 let lobed = prims[base + 7u].x != 0.0;
 if (kind < 6.0) {
  let d = rigidDist(base, p);
  if (kind > 2.0 || !lobed) { return d; }
  let q = local(base, p);
  var r = prims[base + 3u].ww;
  if (kind == 2.0) { r = prims[base + 5u].xz; }
  return grooves(base, d, q.xz/r, 1.0);
 }
 if (kind == 7.0) { return panelDist(base, p); }
 var d = FAR;
 var near = 0u;
 for (var n = e.y; n < e.y + e.z; n = n + 1u) {
  var j = n;
  if ((e.w & ALL_SEGS) == 0u) { j = ksegs[n]; }
  let s = segDist(j, p);
  if (s < d) { near = j; }
  d = min(d, s);
 }
 if (lobed) {
  if (e.z == 0u) { return d; }
  return tubeGrooves(base, d, near, p);
 }
 return d*prims[base + 8u].w;
}

// primDist is primDistanceSegs: the primitive joined with its reflection, moved by its detail at the point folded onto the primitive's own side of the plane.
fn primDist(e: vec4<u32>, p: vec3<f32>, lose: f32) -> f32 {
 let base = e.x*PV;
 let ax = i32(prims[base].z);
 let rec = u32(prims[base + 6u].w);
 let along = axis(ax);
 let mirror = vec3<f32>(1.0) - 2.0*along;
 var above = lose;
 if (rec != 0u) { above = above + recf(rec + 2u).w; }
 var q = p;
 var d = FAR;
 for (var side = 0u; side < 2u; side = side + 1u) {
  if (prims[base].x == LAID) { d = min(d, laidDist(base, e, side, q, min(above, d))); } else { d = min(d, shapeDist(base, e, q)); }
  if (ax < 0) { break; }
  q = q*mirror;
 }
 if (rec == 0u) { return d; }
 if ((dot(bitcast<vec3<f32>>(recs[rec].xyz), along) >= 0.0) != (dot(p, along) >= 0.0)) { q = q*mirror; }
 return displace(rec, d, lose, q);
}

fn coord(c: i32, i: u32) -> f32 {
 if (c == P.mirAx) { return f32(i32(i) - P.half)*P.voxel; }
 return P.minB[c] + f32(i)*P.voxel;
}

// sdf is SdfOf folding the cnt keep entries at off.
fn sdf(off: u32, cnt: u32, p: vec3<f32>) -> f32 {
 var d = 1e9;
 var gd = 0.0;
 var cd = 1e9;
 for (var n = off; n < off + cnt; n = n + 1u) {
  let e = keeps[n];
  let pr = prims[e.x*PV];
  let k = prims[e.x*PV + 1u].w;
  let grouped = pr.w >= 0.0;
  // The first member starts its group and the first primitive the solid, whatever they held.
  let starts = (e.w & (FIRST_MEMBER | PRIM_ZERO)) != 0u;
  var to = d;
  if (grouped) { to = gd; }
  var lose = FAR;
  if (!starts) { lose = losesAbove(to, pr.y, k); }
  let dp = primDist(e, p, lose);
  if (starts) { to = dp; } else { to = combine(to, dp, pr.y, k); }
  if (!grouped) {
   d = to;
  } else {
   gd = to;
   if ((e.w & GROUP_ENDS) != 0u) {
    let g = recs[u32(pr.w)];
    let gop = bitcast<f32>(g.x);
    let gk = bitcast<f32>(g.y);
    if (g.z != 0u) {
     var glose = FAR;
     if ((e.w & (GROUP_STARTS | CLIP_GROUP)) == 0u) { glose = losesAbove(d, gop, gk); }
     gd = displace(g.z, gd, glose, p);
    }
    if ((e.w & CLIP_GROUP) != 0u) { cd = gd; }
    if ((e.w & GROUP_STARTS) != 0u) { d = gd; } else { d = combine(d, gd, gop, gk); }
   }
  }
 }
 if (P.detail != 0u) { d = displace(P.detail, d, FAR, p); }
 if (P.clip == 0u) { return d; }
 var q = p;
 if (P.clipAx != 0u && (p[P.clipAx - 1u] < 0.0) != (P.clipLo[P.clipAx - 1u] < 0.0)) { q[P.clipAx - 1u] = -p[P.clipAx - 1u]; }
 let bd = max(max(max(P.clipLo.x - q.x, q.x - P.clipHi.x), max(P.clipLo.y - q.y, q.y - P.clipHi.y)), max(P.clipLo.z - q.z, q.z - P.clipHi.z));
 return max(d, max(cd - P.clipK, bd));
}

// points evaluates the field at point gid of the jobs, each its position and the index of its keep, whose offset and count follow the points.
@compute @workgroup_size(64)
fn points(@builtin(global_invocation_id) gid: vec3<u32>) {
 let i = gid.y*P.stride*64u + gid.x;
 if (i >= P.count) { return; }
 let j = jobs[i];
 let k = jobs[P.count + j.w];
 outv[i] = sdf(k.x, k.y, bitcast<vec3<f32>>(j.xyz));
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
 var n = vec3<f32>(0.0);
 // The field is called in one place, since the compiler inlines it: twice for a Newton step, the point's own value and its gradient, then for the normal.
 for (var it = 0; it < 3; it = it + 1) {
  var fv = 0.0;
  var g = vec3<f32>(0.0);
  for (var s = select(0, 1, it == 2); s < 7; s = s + 1) {
   var step = vec3<f32>(0.0);
   if (s > 0) { step = axis((s - 1)/2)*select(-1.0, 1.0, (s & 1) == 1); }
   let v = sdf(off, cnt, p + step*e);
   if (s == 0) { fv = v; } else { g = g + step*v; }
  }
  if (it == 2) {
   n = g;
  } else {
   g = g/(2.0*e);
   let g2 = dot(g, g);
   if (g2 >= 1e-12) { p = clamp(p - g*(fv/g2), lo, hi); }
  }
 }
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

// Keep entry flags of sculptLayWGSL and of a band's own entry, above those of blend: an entry that ends a term of a solid's fold, and one whose offset is into the keep entries.
const (
	sculptKeepTerm = 256
	sculptKeepLaid = 512
)

// sculptGPUPrimVec4 is the number of vec4s of a primitive record.
const sculptGPUPrimVec4 = 9

// sculptGPUParamsSize is the size of sculptSampleWGSL's Params uniform.
const sculptGPUParamsSize = 96

// The field evaluations of one dispatch start at sculptGPUEvals and go up to sculptGPUMaxEvals, as gpupace.Pace sizes them.
const (
	sculptGPUEvals    = 1 << 19
	sculptGPUMaxEvals = 1 << 24
)

// sculptGPUMinJobs is the fewest pages or cells worth a dispatch; fewer, such as a checkerboard fix's pages, go to the CPU.
const sculptGPUMinJobs = 64

// sculptGPUMaxVoxels is the farthest from the origin the GPU reads a field, in voxels: farther out, float32 would round a corner's place by more than a few ten-thousandths of a voxel.
const sculptGPUMaxVoxels = 1 << 13

// sculptGPUStride is the workgroups a dispatch spans along x before it wraps to the next row.
const sculptGPUStride = 4096

// SculptGPU evaluates a sculpt's signed distance field on a hardware GPU in float32 for Polygonize: it samples the corners of the voxel grid's pages, and places the vertex of each cell that changes sign by the two Newton steps PlaceCellVertex takes when no sharp primitive gates the cell. It evaluates every shape and its lobes, mirrored, folded in blend groups and cut to a blend shell's group, with the surface detail of primitives, groups and the document. A brick stays on the CPU when it folds a part laid over a solid other than a band, a band over such a part, a panel that conforms to the solid, a primitive with a sharpWith seam or an outside field, a member of a group with a deform, or noise too fine for float32 (sculptGPUMaxCells), as do every brick of a field whose document has a deform or such noise or whose grid lies too far from the origin for float32 (sculptGPUMaxVoxels), and every vertex of a draft or of a cell a sharp primitive gates.
//
// Its values differ from the CPU's float64 ones by float32 rounding, detail included, since its lattice hashes are the CPU's 64-bit ones: a corner within about 1e-7 of the surface can change sign, and a vertex move off the surface by about 1e-6 of the sculpt's size, though in a cell where the field's gradient is small, so that the first Newton step overshoots and the cell's box clamps it, the vertex can also slide along the surface by a few hundredths of a voxel. Where the CPU's own field jumps or rises steeply, as where the planes between the sub-segments of a tightly turning lens or ellipse tube meet, a point can read the value of one a rounding away. Everywhere on the outside of a turn of a tube its detail flows along, two sub-segments are equally near and turn the pattern differently: the GPU takes the first, as the CPU does but for the points where float64 rounding puts the second nearer.
type SculptGPU struct {
	// mu runs one dispatch at a time: separate shells' grids extract in parallel.
	mu     sync.Mutex
	hw     *gpu.HardwareRenderer
	dev    *gpu.Device
	layout *gpu.BindGroupLayout
	// bare evaluates the sculpts without bands and laid those with some, whose shader is about twice as large.
	bare, laid sculptGPUEntries
	// evals is how many field evaluations the next dispatch may take.
	evals gpupace.Pace
	// bakeRoom is the most bytes of bricks a bake puts in one buffer: what the device takes, up to sculptGPUBakeRoom.
	bakeRoom uint64
}

// sculptGPUEntries are the entry points of one of the shaders, each compiled when it is first needed: sample, place and points, and surface and blend, which bake textures (sculpt_gpu_bake.go).
type sculptGPUEntries struct {
	sample, place, points, surface, blend sculptGPUEntry
}

// sculptGPUEntry is one of a shader's entry points: its name and the shader's source; the field evaluations and the floats it writes for each job, how many jobs a workgroup takes, and the most jobs of a dispatch, which bounds its buffers to a few tens of megabytes.
type sculptGPUEntry struct {
	name, src                         string
	pipe                              *gpu.ComputePipeline
	evals, floats, perGroup, mostJobs int
	// err is why the device refused it.
	err error
}

// batch is how many jobs the next dispatch of e may take.
func (s *SculptGPU) batch(e *sculptGPUEntry) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return min(max(s.evals.Size/e.evals, sculptGPUMinJobs), e.mostJobs)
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
	s := &SculptGPU{
		hw: hw, dev: dev, evals: gpupace.Pace{Size: sculptGPUEvals, Least: 1, Most: sculptGPUMaxEvals},
		bare: newSculptGPUEntries(sculptGPUWGSL(false)), laid: newSculptGPUEntries(sculptGPUWGSL(true)), bakeRoom: sculptGPUBakeRoom,
	}
	for _, most := range [2]uint64{dev.Limits().MaxBufferSize, dev.Limits().MaxStorageBufferBindingSize} {
		if most > 0 {
			s.bakeRoom = min(s.bakeRoom, most)
		}
	}
	entries := []gpu.BindGroupLayoutEntry{{Binding: 0, Visibility: gpu.StageCompute, Type: gpu.BindingUniform}}
	for b := uint32(1); b <= 6; b++ {
		entries = append(entries, gpu.BindGroupLayoutEntry{Binding: b, Visibility: gpu.StageCompute, Type: gpu.BindingStorageRead})
	}
	entries = append(entries, gpu.BindGroupLayoutEntry{Binding: 7, Visibility: gpu.StageCompute, Type: gpu.BindingStorage})
	var err error
	if s.layout, err = dev.CreateBindGroupLayout(nil, entries); err != nil {
		return nil, err
	}
	if !s.ready(&s.bare.sample) {
		s.Close()
		return nil, s.bare.sample.err
	}
	return s, nil
}

// newSculptGPUEntries are the entry points of the shader src.
func newSculptGPUEntries(src string) sculptGPUEntries {
	return sculptGPUEntries{
		sample:  sculptGPUEntry{name: "sample", src: src, evals: scenesculpt.SculptBrickCells, floats: scenesculpt.SculptBrickCells, perGroup: 1, mostJobs: 1 << 14},
		place:   sculptGPUEntry{name: "place", src: src, evals: 20, floats: 6, perGroup: 64, mostJobs: 1 << 20},
		points:  sculptGPUEntry{name: "points", src: src, evals: 1, floats: 1, perGroup: 64, mostJobs: 1 << 20},
		surface: sculptGPUEntry{name: "surface", src: src + sculptBakeWGSL, floats: 9, perGroup: 64},
		blend:   sculptGPUEntry{name: "blend", src: src + sculptBakeWGSL, floats: 8, perGroup: 64},
	}
}

// entries are those of the shader that evaluates the field packed in pf.
func (s *SculptGPU) entries(pf *sculptGPUField) *sculptGPUEntries {
	if pf.lays {
		return &s.laid
	}
	return &s.bare
}

// ready compiles e on its first use and reports whether the device took it; the work of one it refuses is the CPU's.
func (s *SculptGPU) ready(e *sculptGPUEntry) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e.pipe == nil && e.err == nil {
		e.pipe, e.err = s.compile(e.src, e.name)
	}
	return e.err == nil
}

// compile makes the pipeline of entry point name of the shader src.
func (s *SculptGPU) compile(src, name string) (*gpu.ComputePipeline, error) {
	mod, err := gpu.CompileWGSL(src)
	if err != nil {
		return nil, fmt.Errorf("sculpt %s: %w", name, err)
	}
	pipe, err := s.dev.CreateComputePipeline(nil, gpu.ComputePipelineDesc{
		Label:   "kiln.sculpt." + name,
		Compute: gpu.ShaderStage{Module: mod, EntryPoint: name},
		Layouts: []*gpu.BindGroupLayout{s.layout},
	})
	if err != nil {
		return nil, fmt.Errorf("sculpt %s: %w", name, err)
	}
	return pipe, nil
}

// Close releases the sampler; the hardware renderer stays open.
func (s *SculptGPU) Close() {
	if s == nil {
		return
	}
	for _, es := range []*sculptGPUEntries{&s.bare, &s.laid} {
		for _, e := range []*sculptGPUEntry{&es.sample, &es.place, &es.points, &es.surface, &es.blend} {
			if e.pipe != nil {
				e.pipe.Close()
			}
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

// sculptGPUField is a field packed for the GPU: its primitives' records, followed by those of its detail layers' regions; its tubes' sub-segments; and in recs its groups' records, then its details' and panels'. detail is the document's detail record, 0 for none, ok which primitives the GPU evaluates and shape which it would but for their op, a paint's, and segBase and segCount each tube's first sub-segment and count.
type sculptGPUField struct {
	prims, segs       []float32
	recs              []uint32
	detail            uint32
	ok, shape         []bool
	segBase, segCount []uint32
	// laid is what the bands lie on, by their primitives, lays whether any has something, and tubes the tubes packed so far.
	laid  []*sculptGPUBody
	lays  bool
	tubes map[any]sculptGPUForm
}

// sculptGPUBody is the solid a band lies on: how far from a point the band reads it, and its primitives' records and sub-segments by their numbers in the sculpt.
type sculptGPUBody struct {
	solid *coverSolid
	reach float64
	at    map[int32]sculptGPUForm
}

// form packs what the shape of cp keeps outside its own record, and reports false for a shape the GPU does not evaluate.
func (p *sculptGPUField) form(cp *scenesculpt.CompiledPrim) (sculptGPUForm, bool) {
	form := sculptGPUForm{kind: sculptGPUKinds[cp.Shape], scale: 1}
	ok := form.kind != 0
	if cp.Tube != nil {
		if form, ok = p.tubes[cp.Tube]; !ok {
			form = sculptGPUForm{kind: 6, segBase: uint32(len(p.segs) / scenesculpt.TubeGPUFloats), segCount: uint32(len(cp.Tube.Segs))}
			p.segs, form.scale = cp.Tube.PackGPU(p.segs)
			p.tubes[cp.Tube], ok = form, true
		}
	}
	if cp.Panel != nil {
		form.kind = 7
		p.recs, form.rec, ok = cp.Panel.PackGPU(p.recs)
	}
	return form, ok && cp.Sdf == nil
}

// packBody packs the primitives of the solid band lies on into extra, which follows the records of the sculpt's prims primitives, and reports false for a solid the GPU does not evaluate. The records leave out what coverSolid does: the detail and, of one of a mirrored pair, the reflection.
func (p *sculptGPUField) packBody(band *scenelay.Band, extra *[]float32, prims int) (*sculptGPUBody, bool) {
	solid, ok := band.On.(*coverSolid)
	if !ok {
		return nil, false
	}
	// A point over the solid by up to four times the band's reach is measured again at its foot, which the slope of .5 or more that a height is divided by puts within twice that of it.
	b := &sculptGPUBody{solid: solid, reach: 8 * band.Reach(), at: map[int32]sculptGPUForm{}}
	for _, t := range solid.terms {
		if _, ok := sculptGPUOps[t.op]; !ok && t.op != "" {
			return nil, false
		}
		for _, m := range t.members {
			cp := solid.f.Prims[m]
			op, ok := sculptGPUOps[cp.Op]
			if !ok {
				return nil, false
			}
			form, ok := p.form(&cp)
			if !ok {
				return nil, false
			}
			if solid.half {
				cp.MirrorAxis = ""
			}
			*extra = append(*extra, sculptGPUPrim(&cp, form, op, 0)...)
			form.rec = uint32(prims + len(*extra)/(4*sculptGPUPrimVec4) - 1)
			b.at[m] = form
		}
	}
	return b, true
}

// sculptGPUOps and sculptGPUKinds are the shader's numbers of the ops and of the rigid shapes; a tube is 6, a panel 7 and a band sculptGPULaid.
var (
	sculptGPUOps   = map[string]float32{"union": 0, "subtract": 1, "intersect": 2}
	sculptGPUKinds = map[string]float32{"sphere": 1, "ellipsoid": 2, "capsule": 3, "box": 4, "torus": 5}
)

const sculptGPULaid = 8

// sculptGPUForm is the shape of a primitive as the shader reads it: its kind, its gather's distance scale, its panel's or band's record in recs, and its tube's first sub-segment and their count.
type sculptGPUForm struct {
	kind, scale            float32
	rec, segBase, segCount uint32
}

// sculptGPUPrim is the primitive record of cp, whose shape is form, detail being its detail's record in recs.
func sculptGPUPrim(cp *scenesculpt.CompiledPrim, form sculptGPUForm, op float32, detail uint32) []float32 {
	mir := float32(-1)
	if cp.MirrorAxis != "" {
		mir = float32(scenesculpt.AxisIdx(cp.MirrorAxis))
	}
	rot := float32(0)
	if cp.Rotated {
		rot = 1
	}
	r := &cp.Rot
	rec := []float32{
		form.kind, op, mir, float32(cp.Group),
		float32(cp.Pos[0]), float32(cp.Pos[1]), float32(cp.Pos[2]), float32(cp.K),
		float32(r[0][0]), float32(r[0][1]), float32(r[0][2]), rot,
		float32(r[1][0]), float32(r[1][1]), float32(r[1][2]), float32(cp.R1),
		float32(r[2][0]), float32(r[2][1]), float32(r[2][2]), float32(cp.R2),
		float32(cp.Radii[0]), float32(cp.Radii[1]), float32(cp.Radii[2]), float32(cp.Round),
		float32(cp.A[0]), float32(cp.A[1]), float32(cp.A[2]), float32(detail),
		float32(cp.B[0]), float32(cp.B[1]), float32(cp.B[2]), float32(form.rec),
		float32(cp.HalfSize[0]), float32(cp.HalfSize[1]), float32(cp.HalfSize[2]), form.scale,
	}
	switch form.kind {
	case 1, 2, 6:
		packGPULobes(rec, cp)
	}
	return rec
}

// packGPULobes writes the lobes of cp, a sphere, an ellipsoid or a tube, into its record rec, whose b and half size it does not use.
func packGPULobes(rec []float32, cp *scenesculpt.CompiledPrim) {
	clear(rec[28:31])
	clear(rec[32:35])
	l := cp.Panels()
	if l == nil {
		return
	}
	rec[28], rec[29], rec[30] = float32(float64(l.Count)/(2*math.Pi)), float32(l.Phase), float32(l.Sharp)
	rec[32], rec[33] = float32(l.Depth), float32(l.Inv())
	if cp.Tube != nil {
		rec[34] = float32(cp.Tube.Rmax)
	}
}

// packGPUField packs f for its grid, or reports false when no brick of it can go to the GPU.
func packGPUField(f *SculptField) (*sculptGPUField, bool) {
	var lo, hi [3]float64
	for c, n := range [3]int{f.Nx, f.Ny, f.Nz} {
		lo[c], hi[c] = f.GridCoord(c, 0), f.GridCoord(c, n)
		if max(-lo[c], hi[c]) > sculptGPUMaxVoxels*f.InternalVoxel {
			return nil, false
		}
	}
	return packGPUFieldIn(f, lo, hi)
}

// packGPUFieldIn packs f to be read in the box from lo to hi, or reports false when the GPU evaluates none of it there.
func packGPUFieldIn(f *SculptField, lo, hi [3]float64) (*sculptGPUField, bool) {
	if f.deform != nil {
		return nil, false
	}
	p := &sculptGPUField{ok: make([]bool, len(f.Prims)), shape: make([]bool, len(f.Prims)), segBase: make([]uint32, len(f.Prims)), segCount: make([]uint32, len(f.Prims)), laid: make([]*sculptGPUBody, len(f.Prims)), tubes: map[any]sculptGPUForm{}, recs: make([]uint32, 4*max(len(f.Groups), 1))}
	// extra are the records of detail layers' regions and of the primitives bands lie on.
	var extra []float32
	region := func(cp *scenesculpt.CompiledPrim) uint32 {
		extra = append(extra, sculptGPUPrim(cp, sculptGPUForm{kind: sculptGPUKinds[cp.Shape], scale: 1}, 0, 0)...)
		return uint32(len(f.Prims) + len(extra)/(4*sculptGPUPrimVec4) - 1)
	}
	detail := func(c *scenesculpt.CompiledDetail, segBase, segCount uint32) (at uint32, ok bool) {
		if c == nil || f.noDetail {
			return 0, true
		}
		p.recs, at, ok = c.PackGPU(p.recs, f.NormalLayers, region, segBase, segCount, lo, hi)
		return at, ok
	}
	groupOK := make([]bool, len(f.Groups))
	for gi := range f.Groups {
		g := &f.Groups[gi]
		at, ok := detail(g.Detail, 0, 0)
		groupOK[gi] = ok && g.Deform == nil && f.holdGroup(gi) == 0
		// The band the group's colours join over, -1 for a group that takes no share of the colour.
		band := float32(-1)
		if g.Paints {
			band = float32(g.Cb)
		}
		copy(p.recs[4*gi:], []uint32{math.Float32bits(sculptGPUOps[g.Op]), math.Float32bits(float32(g.K)), at, math.Float32bits(band)})
	}
	anyOK := false
	for i := range f.Prims {
		cp := &f.Prims[i]
		form, ok := p.form(cp)
		if band, on := cp.Lay.(*scenelay.Band); on {
			if p.laid[i], ok = p.packBody(band, &extra, len(f.Prims)); ok {
				form.kind, p.lays = sculptGPULaid, true
				p.recs, form.rec = band.PackGPU(p.recs)
			}
		}
		p.segBase[i], p.segCount[i] = form.segBase, form.segCount
		op, opOK := sculptGPUOps[cp.Op]
		at, detailOK := detail(cp.Detail, p.segBase[i], p.segCount[i])
		p.shape[i] = ok && detailOK && (len(cp.Pairs) == 0 || cp.K == 0) && (cp.Group < 0 || groupOK[cp.Group]) && f.holdPrim(i) == 0
		p.ok[i] = p.shape[i] && opOK
		p.prims = append(p.prims, sculptGPUPrim(cp, form, op, at)...)
		anyOK = anyOK || p.ok[i]
	}
	var ok bool
	if p.detail, ok = detail(f.Detail, 0, 0); !ok || !anyOK {
		return nil, false
	}
	p.prims = append(p.prims, extra...)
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

// sculptGPUKeeps packs keep lists into the shader's keep entries and the sub-segments they list, with the paints and which primitives take a share of the colour when color is set.
type sculptGPUKeeps struct {
	entries, ksegs []uint32
	color          bool
	// bodies are the entries of the solids bands lie on, one list for each cube of space near them.
	bodies map[sculptGPUBodyKey][2]uint32
	// laid are the lists of the keep being added, by its primitives' places in it.
	laid [][2]uint32
}

// sculptGPUBodyKey is band prim's solid within its reach of cube cell, and of what lies within r of that.
type sculptGPUBodyKey struct {
	prim int32
	cell [3]int32
	r    float32
}

// addBody lists the entries of the solid band i lies on that can decide its distance where the band reads it for a point within r of q, and for a mirrored band those for the point's reflection after them. It returns their offset and their counts, the second in the high half.
func (kp *sculptGPUKeeps) addBody(f *SculptField, pf *sculptGPUField, i int32, q [3]float64, r float64) [2]uint32 {
	b := pf.laid[i]
	side := b.reach / 2
	key := sculptGPUBodyKey{prim: i, r: float32(r)}
	for k := range 3 {
		key.cell[k] = int32(math.Floor(q[k] / side))
		q[k] = (float64(key.cell[k]) + .5) * side
	}
	if at, ok := kp.bodies[key]; ok {
		return at
	}
	r += side*(math.Sqrt(3)/2+1e-6) + 1.01*b.reach
	at := [2]uint32{uint32(len(kp.entries) / 4), kp.addSolid(b, q, r)}
	if axis := f.Prims[i].MirrorAxis; axis != "" {
		ax := scenesculpt.AxisIdx(axis)
		q[ax] = -q[ax]
		at[1] |= kp.addSolid(b, q, r) << 16
	}
	if kp.bodies == nil {
		kp.bodies = map[sculptGPUBodyKey][2]uint32{}
	}
	kp.bodies[key] = at
	return at
}

// addSolid appends the entries of b's solid within r of q, each term's ended by an entry of its op, -1 for the first, and its k, and returns their count.
func (kp *sculptGPUKeeps) addSolid(b *sculptGPUBody, q [3]float64, r float64) uint32 {
	from := len(kp.entries)
	for n, keep := range b.solid.nearIn(q, r) {
		if len(keep.Prims) == 0 {
			continue
		}
		for k, m := range keep.Prims {
			form := b.at[m]
			off, cnt, flags := form.segBase, form.segCount, uint32(sculptKeepAllSegs)
			if sub := keep.TubeSegs(k); sub != nil {
				off, cnt, flags = uint32(len(kp.ksegs)), uint32(len(sub)), 0
				for _, j := range sub {
					kp.ksegs = append(kp.ksegs, form.segBase+uint32(j))
				}
			}
			kp.entries = append(kp.entries, form.rec, off, cnt, flags)
		}
		t, op := &b.solid.terms[n], float32(-1)
		if n > 0 {
			op = sculptGPUOps[t.op]
		}
		kp.entries = append(kp.entries, math.Float32bits(op), 0, math.Float32bits(float32(t.k)), sculptKeepTerm|sculptKeepAllSegs)
	}
	return uint32(len(kp.entries)-from) / 4
}

// add packs keep, leaving out its paints unless kp.color is set, and returns its entries' offset and count.
func (kp *sculptGPUKeeps) add(f *SculptField, pf *sculptGPUField, keep *scenesculpt.SculptKeep) (uint32, uint32) {
	kp.laid = kp.laid[:0]
	for _, i := range keep.Prims {
		var at [2]uint32
		if pf.laid[i] != nil && (kp.color || f.Prims[i].Op != "paint") {
			at = kp.addBody(f, pf, i, [3]float64(keep.Ball[:3]), keep.Ball[3])
		}
		kp.laid = append(kp.laid, at)
	}
	off := len(kp.entries) / 4
	for kn := range keep.Prims {
		i := int(keep.Prims[kn])
		cp := &f.Prims[i]
		var flags uint32
		if cp.Op == "paint" {
			if !kp.color {
				continue
			}
			flags |= sculptKeepPaint
		}
		if kp.color && cp.Paints {
			flags |= sculptKeepPaints
		}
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
		if pf.laid[i] != nil {
			segOff, segCnt = kp.laid[kn][0], kp.laid[kn][1]
			flags |= sculptKeepLaid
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
	e := &s.entries(pf).sample
	if !s.ready(e) {
		return reqs, nil
	}
	for b0 := 0; b0 < len(onGPU); {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b1 := min(b0+s.batch(e), len(onGPU))
		if err := g.sampleBatch(pf, e, onGPU[b0:b1], gpuKeeps[b0:b1]); err != nil {
			return nil, err
		}
		b0 = b1
	}
	return cpu, nil
}

// sampleBatch samples one batch of pages on the GPU and stores the corners they request.
func (g *SculptGrid) sampleBatch(pf *sculptGPUField, e *sculptGPUEntry, reqs []scenesculpt.PageRequest, keeps []*scenesculpt.SculptKeep) error {
	var kp sculptGPUKeeps
	jobs := make([]uint32, 0, 8*len(reqs))
	for n, r := range reqs {
		off, cnt := kp.add(g.f, pf, keeps[n])
		bx, by, bz := r.Brick%g.pbx, (r.Brick/g.pbx)%g.pby, r.Brick/(g.pbx*g.pby)
		jobs = append(jobs, uint32(bx), uint32(by), uint32(bz), uint32(r.From), uint32(r.To), off, cnt, 0)
	}
	data, err := g.f.sampler.run(g.f, pf, &kp, e, jobs, len(reqs))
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
	e := &f.sampler.entries(pf).place
	if !f.sampler.ready(e) {
		return nil, nil, nil
	}
	index := make([]int32, len(g.Actives)*scenesculpt.SculptBrickCells)
	verts := make([]sculptGPUVertex, len(cells))
	for c0 := 0; c0 < len(cells); {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		batch := cells[c0:min(c0+f.sampler.batch(e), len(cells))]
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
		data, err := f.sampler.run(f, pf, &kp, e, jobs, len(batch))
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
		c0 += len(batch)
	}
	return index, verts, nil
}

// sculptGPUPoint is a point to evaluate the field at and the index of the keep it folds.
type sculptGPUPoint struct {
	p    [3]float64
	keep uint32
}

// evalPoints evaluates f, packed in pf, at pts on the GPU, each folding its keep of keeps, all of which gpuKeep must accept.
func (s *SculptGPU) evalPoints(f *SculptField, pf *sculptGPUField, keeps []*scenesculpt.SculptKeep, pts []sculptGPUPoint) ([]float32, error) {
	e := &s.entries(pf).points
	if !s.ready(e) {
		return nil, e.err
	}
	var kp sculptGPUKeeps
	spans := make([]uint32, 0, 4*len(keeps))
	for _, keep := range keeps {
		off, cnt := kp.add(f, pf, keep)
		spans = append(spans, off, cnt, 0, 0)
	}
	vals := make([]float32, 0, len(pts))
	for len(vals) < len(pts) {
		batch := pts[len(vals):min(len(vals)+s.batch(e), len(pts))]
		jobs := make([]uint32, 0, 4*len(batch)+len(spans))
		for _, p := range batch {
			jobs = append(jobs, math.Float32bits(float32(p.p[0])), math.Float32bits(float32(p.p[1])), math.Float32bits(float32(p.p[2])), p.keep)
		}
		data, err := s.run(f, pf, &kp, e, append(jobs, spans...), len(batch))
		if err != nil {
			return nil, err
		}
		for n := range batch {
			vals = append(vals, math.Float32frombits(binary.LittleEndian.Uint32(data[4*n:])))
		}
	}
	return vals, nil
}

// run dispatches e with f's records, kp's keep entries and jobs, which hold n jobs, and reads the results back.
func (s *SculptGPU) run(f *SculptField, pf *sculptGPUField, kp *sculptGPUKeeps, e *sculptGPUEntry, jobs []uint32, n int) ([]byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	entries, ksegs := kp.entries, kp.ksegs
	if len(entries) == 0 {
		entries = make([]uint32, 4)
	}
	if len(ksegs) == 0 {
		ksegs = make([]uint32, 1)
	}
	in, err := s.inputs([][]byte{f32Bytes(pf.prims), f32Bytes(pf.segs), u32Bytes(pf.recs), u32Bytes(entries), u32Bytes(ksegs)})
	defer closeBuffers(in)
	if err != nil {
		return nil, err
	}
	data, err := s.dispatch(e, sculptGPUParams(f, pf, n), in, u32Bytes(jobs), n)
	if err != nil {
		return nil, err
	}
	s.evals.Took(n*e.evals, time.Since(start))
	return data, nil
}

// sculptGPUParams is the shader's Params for n jobs of f, packed in pf.
func sculptGPUParams(f *SculptField, pf *sculptGPUField, n int) []byte {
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
	put(76, pf.detail)
	put(80, uint32(f.clipAx))
	return params
}

// inputs uploads the buffers that stay the same from one dispatch to the next: a packed field's three, the keep entries and the sub-segments. The caller closes what it returns, which on an error is what it made before it.
func (s *SculptGPU) inputs(data [][]byte) ([]*gpu.Buffer, error) {
	var bufs []*gpu.Buffer
	for _, d := range data {
		b, err := s.dev.CreateBuffer(nil, gpu.BufferDesc{Label: "kiln.sculpt.in", Data: d, Usage: gpu.UsageStorage})
		if err != nil {
			return bufs, fmt.Errorf("sculpt GPU: input: %w", err)
		}
		bufs = append(bufs, b)
	}
	return bufs, nil
}

func closeBuffers(bufs []*gpu.Buffer) {
	for _, b := range bufs {
		b.Close()
	}
}

// dispatch runs e over the n jobs in jobs with the inputs in, and reads the results back.
func (s *SculptGPU) dispatch(e *sculptGPUEntry, params []byte, in []*gpu.Buffer, jobs []byte, n int) ([]byte, error) {
	var bufs []*gpu.Buffer
	var group *gpu.BindGroup
	defer func() {
		if group != nil {
			group.Close()
		}
		closeBuffers(bufs)
	}()
	outSize := uint64(4 * e.floats * n)
	for _, desc := range []gpu.BufferDesc{
		{Label: "kiln.sculpt.params", Data: params, Usage: gpu.UsageUniform},
		{Label: "kiln.sculpt.jobs", Data: jobs, Usage: gpu.UsageStorage},
		{Label: "kiln.sculpt.out", Size: outSize, Usage: gpu.UsageStorage | gpu.UsageCopySrc},
	} {
		b, err := s.dev.CreateBuffer(nil, desc)
		if err != nil {
			return nil, fmt.Errorf("sculpt GPU: %s: %w", desc.Label, err)
		}
		bufs = append(bufs, b)
	}
	out := bufs[2]
	var gentries []gpu.BindGroupEntry
	for k, b := range []*gpu.Buffer{bufs[0], in[0], in[1], in[2], bufs[1], in[3], in[4], out} {
		gentries = append(gentries, gpu.BindGroupEntry{Binding: uint32(k), Buffer: b})
	}
	var err error
	if group, err = s.dev.CreateBindGroup(nil, s.layout, gentries); err != nil {
		return nil, fmt.Errorf("sculpt GPU: bind group: %w", err)
	}
	enc := s.dev.BeginEncoder()
	pass := enc.BeginComputePass()
	pass.SetPipeline(e.pipe)
	pass.SetBindGroup(0, group)
	groups := (n + e.perGroup - 1) / e.perGroup
	err = pass.Dispatch(uint32(min(groups, sculptGPUStride)), uint32((groups+sculptGPUStride-1)/sculptGPUStride), 1)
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
