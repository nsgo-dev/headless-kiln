package sceneclothedit2

import (
	"cmp"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"slices"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/gpupace"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
	"github.com/nsgo-dev/nsgo/gpu"
)

// sculptBakeWGSL finds what the maps hold at each texel: surface places it on the detailed surface and measures the normal, occlusion and curvature there, as AtlasBake.Texel, Sampler.Grad, evalSculptAO and evalSculptCurvature do, and blend folds the materials and colours at its point on the mesh, as BlendOf, BlendPBR and BlendColorAt do.
//
// jobs starts with the bake's own record, the cage, the occlusion radius, what to measure (1 occlusion, 2 curvature) and the first texel's place, then three vec4s for each surface: its bricks' origin and side; their counts in blocks of 8 along each axis and the place of the blocks' table in ksegs; and the search's step, the gradient's step and the curvature's two. A texel is its point and its surface, then its direction. A block's entry in the table is the place in ksegs of its 512 bricks' entries or, with BRICK, one entry for all of them; a brick's entry is the place in keeps of its span: a keep's offset and count, a bound and the field's slope. A count of 0 stands for a brick no texel reads closer than its bound, the span's third number, and BRICK for one the GPU does not evaluate.
const sculptBakeWGSL = `
const BRICK: u32 = 0x80000000u;
const HALVINGS: i32 = 20;
const STEEP: f32 = 1.0e30;

var<private> S0: vec4<f32>;
var<private> S1: vec4<u32>;

fn surfaceOf(s: u32) {
 S0 = bitcast<vec4<f32>>(jobs[1u + 3u*s]);
 S1 = jobs[2u + 3u*s];
}

fn spanAt(p: vec3<f32>) -> vec4<u32> {
 let c = vec3<i32>(floor((p - S0.xyz)/S0.w));
 let n = vec3<i32>(S1.xyz)*8;
 if (c.x < 0 || c.y < 0 || c.z < 0 || c.x >= n.x || c.y >= n.y || c.z >= n.z) { return vec4<u32>(0u, BRICK, 0u, 0u); }
 let u = vec3<u32>(c);
 let b = u >> vec3<u32>(3u);
 var e = ksegs[S1.w + (b.z*S1.y + b.y)*S1.x + b.x];
 if ((e & BRICK) == 0u) {
  let l = u & vec3<u32>(7u);
  e = ksegs[e + (l.z*8u + l.y)*8u + l.x];
 }
 return keeps[e & 0x7fffffffu];
}

fn slopeAt(p: vec3<f32>) -> f32 { return bitcast<f32>(spanAt(p).w); }

// covers is searchSample.covers: whether the sample e, its place and its value, fixes the field's sign at t.
fn covers(e: vec2<f32>, t: f32, slack: f32, slope: f32) -> bool {
 return abs(e.y)*0.99999 - slack > slope*abs(t - e.x);
}

const FIRST: u32 = 0u;
const SEARCH: u32 = 1u;
const BISECT: u32 = 2u;
const NEWTON: u32 = 3u;
const GRAD: u32 = 4u;
const AO: u32 = 5u;
const CURVE: u32 = 6u;
const DONE: u32 = 7u;

fn star(n: i32) -> vec3<f32> { return axis((n - 1)/2)*select(-1.0, 1.0, (n & 1) == 1); }

// surface writes nine numbers for each texel: 1 when its search found the surface, 2 when it ended by Newton steps and 0 when it needs the CPU; the field's unit gradient; the occlusion; the curvature; and where the search ended. It takes one sample of the field a turn of its loop, whatever it is doing, since the compiler inlines the field wherever it is called and neighbouring texels do different things at a time.
@compute @workgroup_size(64)
fn surface(@builtin(global_invocation_id) gid: vec3<u32>) {
 let i = gid.y*P.stride*64u + gid.x;
 if (i >= P.count) { return; }
 let head = bitcast<vec4<f32>>(jobs[0]);
 let cage = head.x;
 let radius = head.y;
 let want = jobs[0].z;
 let j0 = jobs[jobs[0].w + 2u*i];
 let p0 = bitcast<vec3<f32>>(j0.xyz);
 let dir = bitcast<vec3<f32>>(jobs[jobs[0].w + 2u*i + 1u].xyz);
 surfaceOf(j0.w);
 let steps = bitcast<vec4<f32>>(jobs[3u + 3u*j0.w]);
 let far = i32(ceil(cage/steps.x));
 let slack = 5e-7*(abs(p0.x) + abs(p0.y) + abs(p0.z) + abs(S0.x) + abs(S0.y) + abs(S0.z) + cage);

 var phase = FIRST;
 var q = p0;
 var t = 0.0;
 // The search: the last samples on the side of dir and on the other, and the steepest the field gets from there on.
 var k = 1;
 var back = false;
 var l0 = vec2<f32>(0.0);
 var l1 = vec2<f32>(0.0);
 var steep = vec2<f32>(0.0);
 // The bracket and its halvings: a and z are the samples nearest the surface on lo's side and on hi's.
 var lo = 0.0;
 var hi = 0.0;
 var a = vec2<f32>(0.0);
 var z = vec2<f32>(0.0);
 var neg = false;
 var slope = 0.0;
 var halved = 0;
 var guess = false;
 // The samples about the surface.
 var state = 1.0;
 var hit = p0;
 var n = 0;
 var turn = 0;
 var v0 = 0.0;
 var sum = vec3<f32>(0.0);
 var nrm = vec3<f32>(0.0);
 var ray = 0;
 var weight = 1.0;
 var occ = 0.0;
 var occSum = 0.0;
 var want0 = 0.0;
 var ao = 1.0;
 var lap = 0.0;
 var curve = 0.0;
 if ((want & 4u) != 0u) {
  phase = GRAD;
  n = 1;
  q = p0 + star(1)*steps.y;
 }

 for (var it = 0; it < 4096; it = it + 1) {
  let b = spanAt(q);
  if (b.y == BRICK) {
   state = 0.0;
   break;
  }
  var v = bitcast<f32>(b.z);
  if (b.y > 0u) {
   v = sdf(b.x, b.y, q);
  } else if (phase == NEWTON || phase == GRAD || phase == CURVE) {
   state = 0.0;
   break;
  }
  // Where float32 cannot tell the sign of a step the CPU tells which side of it the surface is.
  if (phase <= SEARCH && abs(v) < slack) {
   state = 0.0;
   break;
  }
  // next is what the sample leads to: a step of the search, of the halving, or the gradient at hit.
  var next = phase;
  if (phase == FIRST) {
   next = SEARCH;
   l0 = vec2<f32>(0.0, v);
   l1 = l0;
  } else if (phase == SEARCH) {
   let l = select(l0, l1, back);
   if ((v < 0.0) != (l.y < 0.0)) {
    lo = select(1.0, -1.0, back)*min(f32(k - 1)*steps.x, cage);
    hi = t;
    a = l;
    z = vec2<f32>(t, v);
    neg = l.y < 0.0;
    slope = max(slopeAt(p0 + dir*lo), bitcast<f32>(b.w));
    guess = false;
    next = BISECT;
   } else {
    if (back) {
     l1 = vec2<f32>(t, v);
     steep.y = 0.0;
     k = k + 1;
    } else {
     l0 = vec2<f32>(t, v);
     steep.x = 0.0;
    }
    back = !back;
   }
  } else if (phase == BISECT) {
   let e = vec2<f32>(t, v);
   let near = (v < 0.0) == neg;
   if (near && abs(t - hi) < abs(a.x - hi)) { a = e; }
   if (!near && abs(t - lo) < abs(z.x - lo)) { z = e; }
   if (!guess) {
    if (near) { lo = t; } else { hi = t; }
    halved = halved + 1;
   }
  } else if (phase == NEWTON) {
   if (n == 0) { v0 = v; } else { sum = sum + star(n)*v; }
   n = n + 1;
   if (n == 7) {
    let g = sum/(2.0*steps.y);
    let g2 = dot(g, g);
    turn = turn + 1;
    if (g2 >= 1e-24) { hit = hit - g*(v0/g2); }
    if (g2 < 1e-24 || turn == 3) { next = GRAD; }
    n = 0;
    sum = vec3<f32>(0.0);
   }
   q = hit;
   if (n > 0) { q = hit + star(n)*steps.y; }
  } else if (phase == GRAD) {
   sum = sum + star(n)*v;
   n = n + 1;
   q = hit + star(n)*steps.y;
   if (n == 7) {
    let l = length(sum);
    nrm = sum;
    if (l > 0.0) { nrm = sum/l; }
    n = 0;
    next = DONE;
    if ((want & 1u) != 0u) { next = AO; } else if ((want & 2u) != 0u) { next = CURVE; }
   }
  } else if (phase == AO) {
   if (v < want0) { occ = occ + weight*min((want0 - v)/want0, 1.0); }
   weight = weight*0.5;
   n = n + 1;
   if (n == 5) {
    occSum = occSum + select(0.7071067811865476, 1.0, ray == 0)*occ/1.9375;
    occ = 0.0;
    weight = 1.0;
    n = 0;
    ray = ray + 1;
    if (ray == 5) {
     ao = clamp(1.0 - occSum/3.8284271247461903, 0.0, 1.0);
     next = DONE;
     if ((want & 2u) != 0u) { next = CURVE; }
    }
   }
  } else if (phase == CURVE) {
   if (n == 0) { v0 = v; } else { lap = lap + v; }
   n = n + 1;
   if (n == 7) {
    curve = clamp(0.5*(lap - 6.0*v0)/steps.z, -1.0, 1.0);
    lap = 0.0;
    if (steps.w == 0.0) { next = DONE; }
   }
   if (n == 13) {
    curve = 0.5*(curve + clamp(0.5*(lap - 6.0*v0)/steps.w, -1.0, 1.0));
    next = DONE;
   }
   if (n < 7) { q = hit + star(n)*steps.z; } else { q = hit + star(n - 6)*steps.w; }
  }

  if (next == SEARCH) {
   loop {
    if (k > far) {
     state = 2.0;
     next = NEWTON;
     q = p0;
     break;
    }
    let sgn = select(1.0, -1.0, back);
    let l = select(l0, l1, back);
    t = sgn*min(f32(k)*steps.x, cage);
    q = p0 + dir*t;
    if (!covers(l, t, slack, 1.0)) { break; }
    let s = max(select(steep.x, steep.y, back), max(slopeAt(p0 + dir*(sgn*min(f32(k - 1)*steps.x, cage))), slopeAt(q)));
    if (back) { steep.y = s; } else { steep.x = s; }
    if (!covers(l, t, slack, s)) { break; }
    if (back) { k = k + 1; }
    back = !back;
   }
  }
  if (next == BISECT) {
   loop {
    if (halved >= HALVINGS || abs(hi - lo) <= 2.0*slack) {
     hit = p0 + dir*((lo + hi)*0.5);
     next = GRAD;
     break;
    }
    let mid = (lo + hi)*0.5;
    if (covers(a, mid, slack, slope)) {
     lo = mid;
    } else if (covers(z, mid, slack, slope)) {
     hi = mid;
    } else {
     // A sample between the middle and the surface, as close to it as still covers the middle, also covers most halvings to come on that side: see normalBaker.bisect.
     t = mid;
     if (!guess && slope < STEEP) {
      let rise = (z.y - a.y)/(z.x - a.x);
      let root = a.x - a.y/rise;
      let at = root + (mid - root)/(1.0 + 0.96*min(abs(rise)/slope, 1.0));
      if (abs(at - mid) > 4.0*slack && (at - lo)*(at - hi) < 0.0) { t = at; }
     }
     guess = t != mid;
     q = p0 + dir*t;
     break;
    }
    halved = halved + 1;
    guess = false;
   }
  }
  if (next != phase) {
   if (next == DONE) {
    phase = DONE;
    break;
   }
   if (next == GRAD) {
    n = 1;
    sum = vec3<f32>(0.0);
    q = hit + star(1)*steps.y;
   }
   if (next == CURVE) { q = hit; }
   phase = next;
  }
  if (phase == AO) {
   // OrthoBasis's u and v, and the five rays of evalSculptAO.
   var d = nrm;
   var cw = 1.0;
   if (ray > 0) {
    let sg = select(1.0, -1.0, nrm.z < 0.0);
    let aa = -1.0/(sg + nrm.z);
    let bb = nrm.x*nrm.y*aa;
    var side = vec3<f32>(1.0 + sg*nrm.x*nrm.x*aa, sg*bb, -sg*nrm.x);
    if (ray > 2) { side = vec3<f32>(bb, sg + nrm.y*nrm.y*aa, -nrm.y); }
    if ((ray & 1) == 0) { side = -side; }
    cw = 0.7071067811865476;
    d = (side + nrm)*cw;
   }
   var s = 0.08944271909999159;
   if (n == 1) { s = 0.25298221281347033; }
   if (n == 2) { s = 0.46475800154489004; }
   if (n == 3) { s = 0.7155417527999327; }
   if (n == 4) { s = 1.0; }
   let h = max(radius*s, 2.0*steps.y);
   want0 = h*cw;
   q = hit + d*h;
  }
 }
 if (phase != DONE) { state = 0.0; }
 outv[9u*i] = state;
 outv[9u*i + 1u] = nrm.x;
 outv[9u*i + 2u] = nrm.y;
 outv[9u*i + 3u] = nrm.z;
 outv[9u*i + 4u] = ao;
 outv[9u*i + 5u] = curve;
 outv[9u*i + 6u] = hit.x;
 outv[9u*i + 7u] = hit.y;
 outv[9u*i + 8u] = hit.z;
}

const PAINT: u32 = 64u;
const PAINTS: u32 = 128u;

// blendShare is BlendShare.
fn blendShare(a: f32, b: f32, band: f32, isMax: bool) -> f32 {
 if (band <= 1e-6) {
  if (isMax) { return select(0.0, 1.0, b > a); }
  return select(0.0, 1.0, b < a);
 }
 let h = max(band - abs(a - b), 0.0)/band;
 let m = h*h*0.5;
 var solid = a <= b;
 if (isMax) { solid = a >= b; }
 return select(1.0 - m, m, solid);
}

fn paintShare(dp: f32, band: f32) -> f32 {
 let h = band*0.5;
 if (h <= 1e-6) { return select(0.0, 1.0, dp <= 0.0); }
 return blendShare(0.0, dp, h, false);
}

// blend writes eight numbers for each texel: 1, or 0 for one that needs the CPU; the roughness, metalness, crevice darkening and curvature roughness; and the colour. Those are sums over the primitives of BlendOf's weights, and each step of its fold scales all the weights so far by one factor, so the sums are folded instead of the weights. Its primitives' materials lie in recs from the place the bake's record gives instead of what to measure: the roughness, metalness, crevice darkening and curvature roughness, then the colour and the colour band.
@compute @workgroup_size(64)
fn blend(@builtin(global_invocation_id) gid: vec3<u32>) {
 let i = gid.y*P.stride*64u + gid.x;
 if (i >= P.count) { return; }
 let j0 = jobs[jobs[0].w + 2u*i];
 let p = bitcast<vec3<f32>>(j0.xyz);
 surfaceOf(j0.w);
 let b = spanAt(p);
 if (b.y == BRICK) {
  outv[8u*i] = 0.0;
  return;
 }
 let first = jobs[0].z;
 var d = 1e9;
 var gd = 0.0;
 var m = vec4<f32>(0.0);
 var c = vec3<f32>(0.0);
 // A group's own sums, and the share of it its painting members hold.
 var gm = vec4<f32>(0.0);
 var gc = vec3<f32>(0.0);
 var held = 0.0;
 for (var n = b.x; n < b.x + b.y; n = n + 1u) {
  let e = keeps[n];
  let pr = prims[e.x*PV];
  let k = prims[e.x*PV + 1u].w;
  let pm = recf(first + 2u*e.x);
  let pc = recf(first + 2u*e.x + 1u);
  let paints = (e.w & PAINTS) != 0u;
  let grouped = pr.w >= 0.0;
  let starts = (e.w & (FIRST_MEMBER | PRIM_ZERO)) != 0u;
  let isPaint = (e.w & PAINT) != 0u;
  let to = select(d, gd, grouped);
  let band = max(k, pc.w);
  var lose = FAR;
  if (isPaint) { lose = band; } else if (!starts) { lose = losesAbove(to, pr.y, band); }
  let dp = primDist(e, p, lose);
  if (isPaint) {
   if (paints) {
    let own = paintShare(dp, pc.w);
    m = m*(1.0 - own) + pm*own;
    c = c*(1.0 - own) + pc.xyz*own;
   }
   continue;
  }
  let operand = select(dp, -dp, pr.y == 1.0);
  if (!grouped) {
   if (starts) {
    d = dp;
    m = pm;
    c = pc.xyz;
    continue;
   }
   if (paints) {
    let own = blendShare(d, operand, pc.w, pr.y != 0.0);
    m = m*(1.0 - own) + pm*own;
    c = c*(1.0 - own) + pc.xyz*own;
   }
   d = combine(d, dp, pr.y, k);
   continue;
  }
  let hold = select(0.0, 1.0, paints);
  if (starts) {
   gd = dp;
   gm = pm*hold;
   gc = pc.xyz*hold;
   held = hold;
  } else {
   if (paints || pr.y == 0.0) {
    let own = blendShare(gd, operand, pc.w, pr.y != 0.0);
    gm = gm*(1.0 - own) + pm*(own*hold);
    gc = gc*(1.0 - own) + pc.xyz*(own*hold);
    held = held*(1.0 - own) + own*hold;
   }
   gd = combine(gd, dp, pr.y, k);
  }
  if ((e.w & GROUP_ENDS) == 0u) { continue; }
  let g = recs[u32(pr.w)];
  let gop = bitcast<f32>(g.x);
  let gband = bitcast<f32>(g.w);
  if (g.z != 0u) { gd = displace(g.z, gd, FAR, p); }
  if ((e.w & GROUP_STARTS) != 0u) {
   d = gd;
   m = gm;
   c = gc;
   continue;
  }
  if (gband >= 0.0) {
   let own = blendShare(d, select(gd, -gd, gop == 1.0), gband, gop != 0.0);
   m = m*(1.0 - own*held) + gm*own;
   c = c*(1.0 - own*held) + gc*own;
  }
  d = combine(d, gd, gop, bitcast<f32>(g.y));
 }
 outv[8u*i] = 1.0;
 outv[8u*i + 1u] = m.x;
 outv[8u*i + 2u] = m.y;
 outv[8u*i + 3u] = m.z;
 outv[8u*i + 4u] = m.w;
 outv[8u*i + 5u] = c.x;
 outv[8u*i + 6u] = c.y;
 outv[8u*i + 7u] = c.z;
}
`

const (
	// sculptKeepPaint and sculptKeepPaints are keep entry flags of blend: a paint, which moves no surface, and a primitive that takes a share of the colour.
	sculptKeepPaint  = 64
	sculptKeepPaints = 128
	// sculptGPUBrick marks a table entry that stands for a whole block, and a span the GPU does not evaluate.
	sculptGPUBrick = 1 << 31
	// sculptGPUBlock is the side in bricks of a block of the brick table.
	sculptGPUBlock = 8
	// sculptGPUBakeTexels is the texels of a bake's first dispatch; gpupace.Pace sizes the next ones, from sculptGPUBakeLeast to sculptGPUBakeMost.
	sculptGPUBakeTexels = 1 << 13
	sculptGPUBakeLeast  = 1 << 10
	sculptGPUBakeMost   = 1 << 18
)

// SculptGPUTexel is a texel to bake: its point on the mesh and the unit direction to search in, both in sculpt space, and the tag of its surface.
type SculptGPUTexel struct {
	P, Dir [3]float32
	Tag    int32
}

// SculptGPUSurface is what SurfaceTexelsGPU measures at a texel: where its search ended, and the field's unit gradient there, with the occlusion and the curvature when asked for. Without OK the texel is the CPU's to bake; Found is false where the search met no surface and ended by Newton steps.
type SculptGPUSurface struct {
	OK, Found            bool
	Hit, Normal          [3]float32
	Occlusion, Curvature float32
}

// SculptGPUBlend is what BlendTexelsGPU folds at a texel: BlendPBR's values and BlendColorAt's colour. Without OK the texel is the CPU's to bake.
type SculptGPUBlend struct {
	OK                                     bool
	Rough, Metal, AODarken, CurvatureRough float32
	Color                                  [3]float32
}

// SculptGPUSearch is how SurfaceTexelsGPU bakes: how far a texel searches, the radius of the occlusion, and whether to measure occlusion and curvature.
type SculptGPUSearch struct {
	Cage, Radius  float64
	AO, Curvature bool
	// Normal takes the texels' points as lying on the surface and measures the gradient there alone, without a search.
	Normal bool
}

// OnGPU reports whether SetGPU gave the field a GPU.
func (f *SculptField) OnGPU() bool { return f.sampler != nil }

// SurfaceTexelsGPU bakes the surface at the texels on the field's GPU into out, in the texels' order; f is the detailed field, SculptField.ForMap. The texels it leaves without OK, which are all of them for a field the GPU evaluates no part of, are the CPU's.
func (f *SculptField) SurfaceTexelsGPU(ctx context.Context, how SculptGPUSearch, texels []SculptGPUTexel, out []SculptGPUSurface) error {
	want := uint32(0)
	if how.AO {
		want |= 1
	}
	if how.Curvature {
		want |= 2
	}
	if how.Normal {
		want = 4
	}
	b := &sculptGPUBake{f: f, search: &how, head: [4]uint32{math.Float32bits(float32(how.Cage)), math.Float32bits(float32(how.Radius)), want}}
	return b.run(ctx, texels, func(n int, v []float32) {
		out[n] = SculptGPUSurface{OK: v[0] != 0, Found: v[0] == 1, Normal: [3]float32{v[1], v[2], v[3]}, Occlusion: v[4], Curvature: v[5], Hit: [3]float32{v[6], v[7], v[8]}}
	})
}

// BlendTexelsGPU folds the materials and colours at the texels' points on the field's GPU into out, in the texels' order; the texels it leaves without OK are the CPU's.
func (f *SculptField) BlendTexelsGPU(ctx context.Context, texels []SculptGPUTexel, out []SculptGPUBlend) error {
	b := &sculptGPUBake{f: f}
	return b.run(ctx, texels, func(n int, v []float32) {
		out[n] = SculptGPUBlend{OK: v[0] != 0, Rough: v[1], Metal: v[2], AODarken: v[3], CurvatureRough: v[4], Color: [3]float32{v[5], v[6], v[7]}}
	})
}

// sculptGPUBake is one bake of texels: of the detailed surface when search is set, else of the materials. head is the bake's record but for the first texel's place.
type sculptGPUBake struct {
	f      *SculptField
	search *SculptGPUSearch
	head   [4]uint32
	pf     *sculptGPUField
	surf   []*sculptGPUBakeSurface
}

// sculptGPUBakeSurface is one surface's bricks as a bake reads them: their origin, side and blocks along each axis, over the box of everything the surface's texels can read; where its table starts; and the steps of the search, the gradient and the curvature. Outside the band of the field from -near to far no texel needs more than a bound, and the field's slope is worth knowing from -slope to slope.
type sculptGPUBakeSurface struct {
	f                *SculptField
	lo, hi           [3]float64
	side             float64
	n                [3]int
	table            int
	steps            [4]float64
	near, far, slope float64
	// skip leaves the surface to the CPU, whose float64 places the gradient's samples where float32 cannot.
	skip bool
	// whole bounds each brick by all the primitives rather than by those its larger brick kept, as a group's own deform needs.
	whole bool
	// used marks, for blend, the bricks that hold a texel.
	used []atomic.Uint64
}

// sculptGPUBlockKeeps is what one block of a surface's bricks folds: its keeps, its spans, four numbers each with the offsets counted within the block, and its 512 bricks' spans or the one that stands for all.
type sculptGPUBlockKeeps struct {
	kp     sculptGPUKeeps
	spans  []uint32
	bricks []uint32
}

// run bakes texels, calling put with each one's index and numbers, from several goroutines at a time. Where the bricks about them all take more room than one buffer has it bakes them in parts, one after another.
func (b *sculptGPUBake) run(ctx context.Context, texels []SculptGPUTexel, put func(n int, v []float32)) error {
	err := b.runWhole(ctx, texels, put)
	var over *sculptGPUBakeOver
	if !errors.As(err, &over) {
		return err
	}
	for _, at := range sliceTexels(texels, over.parts) {
		part := make([]SculptGPUTexel, len(at))
		for n, k := range at {
			part[n] = texels[k]
		}
		own := &sculptGPUBake{f: b.f, search: b.search, head: b.head}
		if err := own.run(ctx, part, func(n int, v []float32) { put(at[n], v) }); err != nil {
			return err
		}
	}
	return nil
}

// sculptGPUBakeOver is the error of a bake whose bricks do not fit in a buffer: into how many parts to cut its texels.
type sculptGPUBakeOver struct{ parts int }

func (e *sculptGPUBakeOver) Error() string {
	return fmt.Sprintf("sculpt GPU: the bricks of a bake need about %d buffers", e.parts)
}

// sliceTexels cuts texels into slabs of as many each across the longest side of their box, so that each has fewer bricks about it, and returns their indices.
func sliceTexels(texels []SculptGPUTexel, parts int) [][]int {
	lo, hi := texels[0].P, texels[0].P
	for n := range texels {
		for c, v := range texels[n].P {
			lo[c], hi[c] = min(lo[c], v), max(hi[c], v)
		}
	}
	axis := 0
	for c := range 3 {
		if hi[c]-lo[c] > hi[axis]-lo[axis] {
			axis = c
		}
	}
	at := make([]int, len(texels))
	for n := range at {
		at[n] = n
	}
	slices.SortFunc(at, func(a, b int) int {
		return cmp.Or(cmp.Compare(texels[a].P[axis], texels[b].P[axis]), cmp.Compare(a, b))
	})
	var out [][]int
	for k := range parts {
		out = append(out, at[k*len(at)/parts:(k+1)*len(at)/parts])
	}
	return out
}

// runWhole is run for texels whose bricks fit in one buffer, and fails with a sculptGPUBakeOver for others before it puts any.
func (b *sculptGPUBake) runWhole(ctx context.Context, texels []SculptGPUTexel, put func(n int, v []float32)) error {
	s := b.f.sampler
	if s == nil || len(texels) < sculptGPUMinJobs {
		return nil
	}
	if !b.pack(texels) {
		return nil
	}
	e := &s.entries(b.pf).surface
	if b.search == nil {
		e = &s.entries(b.pf).blend
	}
	if !s.ready(e) {
		return nil
	}
	entries, ksegs, err := b.bricks(ctx, texels)
	if err != nil {
		return err
	}
	fixed, err := s.inputs([][]byte{f32Bytes(b.pf.prims), f32Bytes(b.pf.segs), u32Bytes(b.pf.recs), u32Bytes(entries), u32Bytes(ksegs)})
	defer closeBuffers(fixed)
	if err != nil {
		return err
	}
	bk := &sculptGPUBaker{s: s, e: e, pf: b.pf, fixed: fixed, head: b.header(), pace: gpupace.Pace{Size: sculptGPUBakeTexels, Least: sculptGPUBakeLeast, Most: sculptGPUBakeMost}}
	// A surface cut to its group needs its own box in the shader's parameters, so it is baked apart from the others.
	clipped := slices.ContainsFunc(b.surf, func(sf *sculptGPUBakeSurface) bool { return sf != nil && sf.f.Clip != 0 })
	if !clipped {
		return bk.bake(ctx, b.f, texels, put)
	}
	for tag := -1; tag < len(b.surf); tag++ {
		if tag >= 0 && (b.surf[tag] == nil || b.surf[tag].f.Clip == 0) {
			continue
		}
		f, at, part := b.f, []int(nil), []SculptGPUTexel(nil)
		if tag >= 0 {
			f = b.surf[tag].f
		}
		for n, t := range texels {
			if int(t.Tag) == tag || (tag < 0 && b.surf[t.Tag].f.Clip == 0) {
				at, part = append(at, n), append(part, t)
			}
		}
		if err := bk.bake(ctx, f, part, func(n int, v []float32) { put(at[n], v) }); err != nil {
			return err
		}
	}
	return nil
}

// sculptGPUBaker dispatches a packed bake, as many texels at a time as pace says.
type sculptGPUBaker struct {
	s     *SculptGPU
	e     *sculptGPUEntry
	pf    *sculptGPUField
	fixed []*gpu.Buffer
	head  []uint32
	pace  gpupace.Pace
}

// bake bakes texels, whose surfaces share the box of f, calling put with each one's index and numbers, from several goroutines at a time.
func (b *sculptGPUBaker) bake(ctx context.Context, f *SculptField, texels []SculptGPUTexel, put func(n int, v []float32)) error {
	head, floats := b.head, b.e.floats
	for at := 0; at < len(texels); {
		if err := ctx.Err(); err != nil {
			return err
		}
		end := min(at+b.pace.Size, len(texels))
		part := texels[at:end]
		jobs := make([]uint32, len(head)+8*len(part))
		copy(jobs, head)
		if err := scenesculpt.ParallelChunksCtx(ctx, len(part), func(lo, hi int) {
			for n := lo; n < hi; n++ {
				t := &part[n]
				copy(jobs[len(head)+8*n:], []uint32{
					math.Float32bits(t.P[0]), math.Float32bits(t.P[1]), math.Float32bits(t.P[2]), uint32(t.Tag),
					math.Float32bits(t.Dir[0]), math.Float32bits(t.Dir[1]), math.Float32bits(t.Dir[2]), 0,
				})
			}
		}); err != nil {
			return err
		}
		data, took, err := b.s.bake(b.e, sculptGPUParams(f, b.pf, len(part)), b.fixed, u32Bytes(jobs), len(part))
		if err != nil {
			return err
		}
		if err := scenesculpt.ParallelChunksCtx(ctx, len(part), func(lo, hi int) {
			var v [9]float32
			for n := lo; n < hi; n++ {
				for k := range floats {
					v[k] = math.Float32frombits(binary.LittleEndian.Uint32(data[4*(floats*n+k):]))
				}
				put(at+n, v[:floats])
			}
		}); err != nil {
			return err
		}
		at = end
		b.pace.Took(len(part), took)
	}
	return nil
}

// pack packs the field and sizes every surface's bricks for its texels, or reports false for a field the GPU evaluates no part of.
func (b *sculptGPUBake) pack(texels []SculptGPUTexel) bool {
	b.surf = make([]*sculptGPUBakeSurface, 1+len(b.f.Shells))
	lo, hi := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}, [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
	for n := range texels {
		t := &texels[n]
		sf := b.surf[t.Tag]
		if sf == nil {
			sf = &sculptGPUBakeSurface{f: b.f.SurfaceField(t.Tag), lo: lo, hi: hi}
			b.surf[t.Tag] = sf
		}
		for c, v := range t.P {
			sf.lo[c], sf.hi[c] = min(sf.lo[c], float64(v)), max(sf.hi[c], float64(v))
		}
	}
	finest := b.f.FinestDetail()
	whole := slices.ContainsFunc(b.f.Groups, func(g scenesculpt.CompiledGroup) bool { return g.Deform != nil })
	for _, sf := range b.surf {
		if sf == nil {
			continue
		}
		sf.whole = whole
		voxel := sf.f.InternalVoxel
		bricks, pad := float64(scenesculpt.SculptBrick), 0.01*voxel
		if b.search != nil {
			// The steps of scenepagoda's bakeSurface and of evalSculptCurvature.
			eps := min(voxel, finest) / 8
			sf.steps = [4]float64{voxel / 2, eps, max(2*eps, voxel), 0}
			if finest > 0 && finest < 0.75*sf.steps[2] {
				sf.steps[3] = max(2*eps, finest*0.5)
			}
			bricks = sculptGPUBakeBrick
			sf.near = 4 * sf.steps[2]
			sf.far = max(sf.near, b.search.Radius, 2*eps)
			sf.slope = b.search.Cage
			pad = b.search.Cage + 1.01*sf.far
			reach := 0.0
			for c := range 3 {
				reach = max(reach, math.Abs(sf.lo[c])+pad, math.Abs(sf.hi[c])+pad)
			}
			// The two samples of a gradient lie 2 eps apart, and float32 rounds each one's place and value by about reach/2^24.
			sf.skip = reach/(1<<24) > eps*sculptGPUBakeRound
		}
		blocks := 1.0
		sf.side = bricks * voxel
		for c := range 3 {
			sf.lo[c] -= pad
			sf.hi[c] += pad
		}
		for {
			blocks = 1
			for c := range 3 {
				sf.n[c] = int((sf.hi[c]-sf.lo[c])/(sf.side*sculptGPUBlock)) + 1
				blocks *= float64(sf.n[c])
			}
			if blocks <= sculptGPUBakeBlocks {
				break
			}
			sf.side *= 2
		}
		for c := range 3 {
			lo[c], hi[c] = min(lo[c], sf.lo[c]), max(hi[c], sf.hi[c])
		}
	}
	var ok bool
	if b.pf, ok = packGPUFieldIn(b.f, lo, hi); !ok {
		return false
	}
	if b.search == nil {
		b.head[2] = uint32(len(b.pf.recs) / 4)
		for i := range b.f.Prims {
			cp := &b.f.Prims[i]
			m := &b.f.Materials[cp.Mat]
			for _, v := range [8]float64{float64(m.Mat.Roughness), float64(m.Mat.Metallic), m.AoDarken, m.CurvRough, float64(cp.Color.X), float64(cp.Color.Y), float64(cp.Color.Z), cp.Cb} {
				b.pf.recs = append(b.pf.recs, math.Float32bits(float32(v)))
			}
		}
	}
	return true
}

const (
	// sculptGPUBakeBrick is the side in voxels of the bricks about the surface, as small as scenepagoda's bakeBrick.
	sculptGPUBakeBrick = 3
	// sculptGPUBakeBlocks is the most blocks of a surface's table; a wider one takes larger bricks.
	sculptGPUBakeBlocks = 1 << 18
	// sculptGPUBakeRound is the largest part of a gradient's step that float32 may round its samples by.
	sculptGPUBakeRound = 1e-3
	// sculptGPUBakeRoom is the most bytes of bricks in one buffer, which a bake also holds twice in memory while it lays them out. A body with a few hundred locks of hair has several times as many.
	sculptGPUBakeRoom = 1 << 30
	// sculptGPUBakeParts is the most parts to cut the texels of a bake into at once.
	sculptGPUBakeParts = 16
)

// header is the bake's record and its surfaces', which start every dispatch's jobs.
func (b *sculptGPUBake) header() []uint32 {
	head := append(make([]uint32, 0, 4+12*len(b.surf)), b.head[:]...)
	head[3] = uint32(1 + 3*len(b.surf))
	for _, sf := range b.surf {
		if sf == nil {
			head = append(head, make([]uint32, 12)...)
			continue
		}
		for _, v := range [4]float64{sf.lo[0], sf.lo[1], sf.lo[2], sf.side} {
			head = append(head, math.Float32bits(float32(v)))
		}
		head = append(head, uint32(sf.n[0]), uint32(sf.n[1]), uint32(sf.n[2]), uint32(sf.table))
		for _, v := range sf.steps {
			head = append(head, math.Float32bits(float32(v)))
		}
	}
	return head
}

// bricks finds what every surface's bricks keep and lays it out for the shader: the keeps' entries followed by the bricks' spans, and the keeps' sub-segments followed by the tables and the blocks. It fails with a sculptGPUBakeOver, without finding them all, when either takes more bytes than the sampler's bakeRoom.
func (b *sculptGPUBake) bricks(ctx context.Context, texels []SculptGPUTexel) (entries, ksegs []uint32, err error) {
	if b.search == nil {
		if err := b.markUsed(ctx, texels); err != nil {
			return nil, nil, err
		}
	}
	type task struct{ surface, block int }
	var tasks []task
	for t, sf := range b.surf {
		if sf == nil {
			continue
		}
		sf.table = len(tasks)
		for k := range sf.n[0] * sf.n[1] * sf.n[2] {
			tasks = append(tasks, task{t, k})
		}
	}
	blocks := make([]*sculptGPUBlockKeeps, len(tasks))
	room := b.f.sampler.bakeRoom / 4
	var done, inEntries, inSegs atomic.Uint64
	inSegs.Store(uint64(len(tasks)))
	if err := scenesculpt.ParallelCtx(ctx, len(tasks), func(n int) {
		if max(inEntries.Load(), inSegs.Load()) > room {
			return
		}
		sf := b.surf[tasks[n].surface]
		k := tasks[n].block
		at := [3]int{k % sf.n[0], k / sf.n[0] % sf.n[1], k / (sf.n[0] * sf.n[1])}
		if b.search == nil {
			blocks[n] = b.blendBlock(sf, k, at)
		} else {
			blocks[n] = b.searchBlock(sf, at)
		}
		bl := blocks[n]
		inEntries.Add(uint64(len(bl.kp.entries) + len(bl.spans)))
		inSegs.Add(uint64(len(bl.kp.ksegs) + len(bl.bricks)))
		done.Add(1)
	}); err != nil {
		return nil, nil, err
	}
	if need := max(inEntries.Load(), inSegs.Load()); need > room {
		share := float64(need) / float64(room) * float64(len(tasks)) / float64(done.Load())
		return nil, nil, &sculptGPUBakeOver{parts: min(int(1.3*share)+1, sculptGPUBakeParts)}
	}
	ne, ns, nb := 0, 0, len(tasks)
	for _, bl := range blocks {
		ne += len(bl.kp.entries)
		ns += len(bl.kp.ksegs)
		if len(bl.bricks) > 1 {
			nb += len(bl.bricks)
		}
	}
	tables := ns
	ns += nb
	spans, blockAt := ne/4, tables+len(tasks)
	entries, ksegs = make([]uint32, 0, ne+4*len(blocks)), make([]uint32, tables, ns)
	segAt := uint32(0)
	for _, bl := range blocks {
		copy(ksegs[segAt:], bl.kp.ksegs)
		at := uint32(len(entries) / 4)
		for e := 0; e < len(bl.kp.entries); e += 4 {
			switch flags := bl.kp.entries[e+3]; {
			case flags&sculptKeepLaid != 0:
				bl.kp.entries[e+1] += at
			case flags&sculptKeepAllSegs == 0:
				bl.kp.entries[e+1] += segAt
			}
		}
		for e := 0; e < len(bl.spans); e += 4 {
			bl.spans[e] += at
		}
		entries = append(entries, bl.kp.entries...)
		segAt += uint32(len(bl.kp.ksegs))
	}
	for _, bl := range blocks {
		at := uint32(spans)
		spans += len(bl.spans) / 4
		entries = append(entries, bl.spans...)
		for k := range bl.bricks {
			bl.bricks[k] += at
		}
		if len(bl.bricks) == 1 {
			ksegs = append(ksegs, bl.bricks[0]|sculptGPUBrick)
		} else {
			ksegs = append(ksegs, uint32(blockAt))
			blockAt += len(bl.bricks)
		}
	}
	for _, bl := range blocks {
		if len(bl.bricks) > 1 {
			ksegs = append(ksegs, bl.bricks...)
		}
	}
	for _, sf := range b.surf {
		if sf != nil {
			sf.table += tables
		}
	}
	return entries, ksegs, nil
}

// addSpan appends a span to the block and returns its number.
func (bl *sculptGPUBlockKeeps) addSpan(off, cnt uint32, bound, slope float64) uint32 {
	bl.spans = append(bl.spans, off, cnt, math.Float32bits(float32(bound)), math.Float32bits(float32(min(slope, sculptGPUSteep))))
	return uint32(len(bl.spans)/4 - 1)
}

// sculptGPUSteep is the slope of a brick whose field has no bound, STEEP in the shader.
const sculptGPUSteep = 1e30

// searchBlock finds the keeps of block at of sf, halving it into smaller bricks only where the surface is near or many primitives are.
func (b *sculptGPUBake) searchBlock(sf *sculptGPUBakeSurface, at [3]int) *sculptGPUBlockKeeps {
	bl := &sculptGPUBlockKeeps{}
	if sf.skip {
		bl.bricks = []uint32{bl.addSpan(0, sculptGPUBrick, 0, 0)}
		return bl
	}
	bricks := make([]uint32, sculptGPUBlock*sculptGPUBlock*sculptGPUBlock)
	var keeps [4]scenesculpt.SculptKeep
	whole := false
	var visit func(o [3]int, size, depth int)
	visit = func(o [3]int, size, depth int) {
		var c [3]float64
		for a := range 3 {
			c[a] = sf.lo[a] + (float64(at[a]*sculptGPUBlock+o[a])+float64(size)/2)*sf.side
		}
		r := float64(size)/2*math.Sqrt(3)*sf.side + 0.02*sf.f.InternalVoxel
		keep := &keeps[depth]
		var lo, hi float64
		if depth == 0 || sf.whole {
			keep.Reset()
			lo, hi = sf.f.Bound(c[0], c[1], c[2], r, keep)
		} else {
			lo, hi = sf.f.boundIn(&keeps[depth-1], c[0], c[1], c[2], r, keep)
		}
		var span uint32
		switch {
		case lo >= sf.far:
			span = bl.addSpan(0, 0, lo*(1-1e-6), sculptGPUSteep)
		case hi <= -sf.near:
			span = bl.addSpan(0, 0, hi*(1-1e-6), sculptGPUSteep)
		case size == 1 || float64(size)*sf.side <= lo/2 || len(keep.Prims)+len(keep.Segs) <= 2:
			if !b.pf.gpuKeep(sf.f, keep) {
				span = bl.addSpan(0, sculptGPUBrick, 0, 0)
				break
			}
			slope := math.Inf(1)
			if lo < sf.slope && hi > -sf.slope {
				slope = max(sf.f.SlopeIn(keep, c[0], c[1], c[2], r), 1e-9)
			}
			off, cnt := bl.kp.add(sf.f, b.pf, keep)
			span = bl.addSpan(off, cnt, 0, slope)
		default:
			half := size / 2
			for k := range 8 {
				visit([3]int{o[0] + k&1*half, o[1] + k>>1&1*half, o[2] + k>>2*half}, half, depth+1)
			}
			return
		}
		whole = size == sculptGPUBlock
		for z := o[2]; z < o[2]+size; z++ {
			for y := o[1]; y < o[1]+size; y++ {
				for x := o[0]; x < o[0]+size; x++ {
					bricks[(z*sculptGPUBlock+y)*sculptGPUBlock+x] = span
				}
			}
		}
	}
	visit([3]int{}, sculptGPUBlock, 0)
	if whole {
		bricks = bricks[:1]
	}
	bl.bricks = bricks
	return bl
}

// markUsed marks the bricks that hold a texel, a texel within a thousandth of a brick of its side marking the next one too, since the shader's division can round it there.
func (b *sculptGPUBake) markUsed(ctx context.Context, texels []SculptGPUTexel) error {
	for _, sf := range b.surf {
		if sf != nil {
			sf.used = make([]atomic.Uint64, sf.n[0]*sf.n[1]*sf.n[2]*sculptGPUBlock)
		}
	}
	return scenesculpt.ParallelChunksCtx(ctx, len(texels), func(lo, hi int) {
		for n := lo; n < hi; n++ {
			t := &texels[n]
			sf := b.surf[t.Tag]
			var at [2][3]int
			for c, v := range t.P {
				u := (float64(v) - sf.lo[c]) / sf.side
				last := sf.n[c]*sculptGPUBlock - 1
				at[0][c], at[1][c] = min(max(int(u-1e-3), 0), last), min(max(int(u+1e-3), 0), last)
			}
			for k := range 8 {
				x, y, z := at[k&1][0], at[k>>1&1][1], at[k>>2][2]
				block := (z/sculptGPUBlock*sf.n[1]+y/sculptGPUBlock)*sf.n[0] + x/sculptGPUBlock
				w := &sf.used[block*sculptGPUBlock+z%sculptGPUBlock]
				if bit := uint64(1) << (y%sculptGPUBlock*sculptGPUBlock + x%sculptGPUBlock); w.Load()&bit == 0 {
					w.Or(bit)
				}
				if at[0] == at[1] {
					break
				}
			}
		}
	})
}

// blendBlock finds the keeps of the bricks of block k of sf, which lies at at, that hold a texel.
func (b *sculptGPUBake) blendBlock(sf *sculptGPUBakeSurface, k int, at [3]int) *sculptGPUBlockKeeps {
	bl := &sculptGPUBlockKeeps{}
	bl.kp.color = true
	cpu := bl.addSpan(0, sculptGPUBrick, 0, 0)
	r := math.Sqrt(3)/2*sf.side + 0.02*sf.f.InternalVoxel
	var keep scenesculpt.SculptKeep
	for z := range sculptGPUBlock {
		for used := sf.used[k*sculptGPUBlock+z].Load(); used != 0; used &= used - 1 {
			yx := bits.TrailingZeros64(used)
			o := [3]int{yx % sculptGPUBlock, yx / sculptGPUBlock, z}
			if bl.bricks == nil {
				bl.bricks = make([]uint32, sculptGPUBlock*sculptGPUBlock*sculptGPUBlock)
			}
			var c [3]float64
			for a := range 3 {
				c[a] = sf.lo[a] + (float64(at[a]*sculptGPUBlock+o[a])+0.5)*sf.side
			}
			keep.Reset()
			sf.f.ColorBound(c[0], c[1], c[2], r, &keep)
			span := cpu
			if b.pf.gpuBlend(sf.f, &keep) {
				off, cnt := bl.kp.add(sf.f, b.pf, &keep)
				span = bl.addSpan(off, cnt, 0, 0)
			}
			bl.bricks[z*sculptGPUBlock*sculptGPUBlock+yx] = span
		}
	}
	if bl.bricks == nil {
		bl.bricks = []uint32{cpu}
	}
	return bl
}

// gpuBlend reports whether the GPU folds the colours of every primitive of keep: it evaluates the shapes gpuKeep takes and the paints of the same shapes, and leaves colours that change along a tube or at a trimmed edge to the CPU.
func (p *sculptGPUField) gpuBlend(f *SculptField, keep *scenesculpt.SculptKeep) bool {
	for _, i := range keep.Prims {
		cp := &f.Prims[i]
		if !p.shape[i] || (cp.Paints && (cp.Trim != nil || cp.Tint != nil || cp.Inlay() != nil || len(cp.Coats) > 0 || (cp.Tube != nil && cp.Tube.Colors != nil))) {
			return false
		}
	}
	return true
}

// bake is dispatch, one at a time, with how long it took.
func (s *SculptGPU) bake(e *sculptGPUEntry, params []byte, in []*gpu.Buffer, jobs []byte, n int) ([]byte, time.Duration, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	start := time.Now()
	data, err := s.dispatch(e, params, in, jobs, n)
	return data, time.Since(start), err
}
