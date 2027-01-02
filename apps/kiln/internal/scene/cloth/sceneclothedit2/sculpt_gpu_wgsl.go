package sceneclothedit2

// sculptGPUWGSL is the whole compute shader of SculptGPU: the entry points and the fold, the detail layers, the shapes cut from a section and, with lays, the bands.
func sculptGPUWGSL(lays bool) string {
	band := sculptBareWGSL
	if lays {
		band = sculptLayWGSL
	}
	return sculptSampleWGSL + sculptDetailWGSL + sculptSectionWGSL + band
}

// sculptBareWGSL stands for sculptLayWGSL where no band is folded, so that the compiler has half as much to do.
const sculptBareWGSL = `
fn laidDist(base: u32, e: vec4<u32>, side: u32, p: vec3<f32>, lose: f32) -> f32 { return FAR; }
`

// sculptLayWGSL measures a band over the solid it lies on, as scenelay.Band.Under does, from the record scenelay.Band.PackGPU writes. The band's keep entry has the offset of the solid's own entries, which lie in keeps too, and their counts, the low half for the point and the high half, after them, for its reflection. They fold as coverSolid.dist does: after the entries of each term's primitives comes one with TERM, its op, -1 for the first, and its k.
const sculptLayWGSL = `
const TERM: u32 = 256u;

fn bodyDist(off: u32, cnt: u32, p: vec3<f32>) -> f32 {
 var d = 0.0;
 var t = 0.0;
 var starts = true;
 for (var n = off; n < off + cnt; n = n + 1u) {
  let e = keeps[n];
  if ((e.w & TERM) != 0u) {
   let op = bitcast<f32>(e.x);
   if (op < 0.0) { d = t; } else { d = combine(d, t, op, bitcast<f32>(e.z)); }
   starts = true;
   continue;
  }
  let base = e.x*PV;
  let ax = i32(prims[base].z);
  let mirror = vec3<f32>(1.0) - 2.0*axis(ax);
  var q = p;
  var dp = FAR;
  for (var side = 0; side < 2; side = side + 1) {
   dp = min(dp, shapeDist(base, e, q));
   if (ax < 0) { break; }
   q = q*mirror;
  }
  if (starts) { t = dp; } else { t = combine(t, dp, prims[base].y, prims[base + 1u].w); }
  starts = false;
 }
 return d;
}

// bodyHeight is skin.over: the height of p over the solid, whose slope it takes over a step large enough for float32. It measures the solid in one place, since the compiler inlines it: at p, at the corners of a small tetrahedron and at p's foot.
fn bodyHeight(off: u32, cnt: u32, p: vec3<f32>, reach: f32) -> f32 {
 let far = 4.0*reach;
 let step = 0.001*reach;
 var q = p;
 var d = 0.0;
 var g = vec3<f32>(0.0);
 var l = 1.0;
 for (var n = 0; n < 6; n = n + 1) {
  let corner = vec3<f32>(select(-1.0, 1.0, n == 1 || n == 4), select(-1.0, 1.0, n > 2), select(-1.0, 1.0, (n & 1) == 0));
  if (n > 0 && n < 5) { q = p + (vec3<f32>(3.1, 2.3, 4.7) + corner)*step; }
  let v = bodyDist(off, cnt, q);
  if (n == 0) {
   d = v;
   if (abs(d) >= far) { break; }
  } else if (n < 5) {
   g = g + corner*v;
   if (n == 4) {
    g = g/(4.0*step);
    l = max(length(g), 0.5);
    q = p - g*(d/(l*l));
   }
  } else {
   return d + ((d + v)/l - d)*clamp((far - abs(d))/reach, 0.0, 1.0);
  }
 }
 return d;
}

fn smax(a: f32, b: f32, k: f32) -> f32 { return -smin(-a, -b, k); }

fn laidDist(base: u32, e: vec4<u32>, side: u32, p: vec3<f32>, lose: f32) -> f32 {
 let rec = u32(prims[base + 7u].w);
 let r0 = recf(rec);
 let r1 = recf(rec + 1u);
 let r2 = recf(rec + 2u);
 let r3 = recf(rec + 3u);
 let thick = r1.w;
 let roll = r2.w;
 let q = p - r0.xyz;
 var o = abs(dot(q, r1.xyz)) - r0.w;
 if (r3.w != 0.0) {
  // Band.ends: u runs along the middle of the wedge and v across it, folded onto one side.
  let a = recf(rec + 6u);
  let x = dot(q, r2.xyz);
  let z = dot(q, r3.xyz);
  let u = z*a.y + x*a.x;
  let v = abs(x*a.y - z*a.x);
  var out = v*a.w - u*a.z;
  if (u*a.w + v*a.z < 0.0) { out = select(1.0, -1.0, out < 0.0)*length(vec2<f32>(u, v)); }
  o = smax(o, out, thick);
 }
 let box = length(max(max(recf(rec + 4u).xyz - p, p - recf(rec + 5u).xyz), vec3<f32>(0.0)));
 var least = o - roll*0.25;
 if (box > 0.0) { least = max(least, box); }
 if (least > lose) { return least; }
 var off = e.y;
 var cnt = e.z & 0xffffu;
 if (side == 1u) {
  off = off + cnt;
  cnt = e.z >> 16u;
 }
 let n = bodyHeight(off, cnt, p, thick);
 var d = smax(n - thick, o, thick);
 if (roll > 0.0) { d = smin(d, length(vec2<f32>(o + roll, n - thick + roll*0.5)) - roll, roll); }
 if (box > 0.0) { d = max(d, box); }
 return d;
}
`

// sculptDetailWGSL moves a distance by the detail record at rec, as CompiledDetail.Displace does, leaving it alone where it stays above lose however far the detail moves it. CompiledDetail.PackGPU writes the record: a header of four vec4s, the frame's origin with one integer holding the fold axis (3 for none), whether the frame is rotated and the number of layers, then the rotation's rows, the first with the frame's scale and the second with the detail's reach; and LV vec4s for each layer, its flags, amplitude, inverse scale and lacunarity, then its gain, squash, reference radius and falloff, then the stripes' or the flow's direction, or a tube flow's first sub-segment, count and 1 for a closed tube, with the region's primitive record, 0 for none, and three pairs of 64-bit lattice seeds.
//
// The lattice hashes are the CPU's, 64-bit SplitMix64 on pairs of u32s, low half first, so the noise has the same gradients and feature points in every cell and differs only by float32 rounding. A point that rounds into the neighbouring cell reads the same value there, since both noises are continuous across cells.
const sculptDetailWGSL = `
const LV: u32 = 6u;
const FAR: f32 = 3.0e38;

fn mul64(a: vec2<u32>, b: vec2<u32>) -> vec2<u32> {
 let a0 = a.x & 0xffffu;
 let a1 = a.x >> 16u;
 let b0 = b.x & 0xffffu;
 let b1 = b.x >> 16u;
 let t1 = a1*b0 + ((a0*b0) >> 16u);
 let t2 = a0*b1 + (t1 & 0xffffu);
 return vec2<u32>(a.x*b.x, a1*b1 + (t1 >> 16u) + (t2 >> 16u) + a.x*b.y + a.y*b.x);
}

fn splitmix(v: vec2<u32>) -> vec2<u32> {
 let lo = v.x + 0x7f4a7c15u;
 var x = vec2<u32>(lo, v.y + 0x9e3779b9u + select(0u, 1u, lo < 0x7f4a7c15u));
 x = mul64(vec2<u32>(x.x ^ ((x.x >> 30u) | (x.y << 2u)), x.y ^ (x.y >> 30u)), vec2<u32>(0x1ce4e5b9u, 0xbf58476du));
 x = mul64(vec2<u32>(x.x ^ ((x.x >> 27u) | (x.y << 5u)), x.y ^ (x.y >> 27u)), vec2<u32>(0x133111ebu, 0x94d049bbu));
 return vec2<u32>(x.x ^ ((x.x >> 31u) | (x.y << 1u)), x.y ^ (x.y >> 31u));
}

// hashCell mixes the lattice coordinate c, sign-extended to 64 bits, into h.
fn hashCell(h: vec2<u32>, c: i32) -> vec2<u32> {
 return splitmix(vec2<u32>(h.x ^ bitcast<u32>(c), h.y ^ select(0u, 0xffffffffu, c < 0)));
}

// perlin is InternalPerlin3, its eight corners weighed by the fades instead of lerped in turn.
fn perlin(p: vec3<f32>, seed: vec2<u32>) -> f32 {
 let ip = floor(p);
 let c = vec3<i32>(ip);
 let f = p - ip;
 let u = f*f*f*(f*(f*6.0 - 15.0) + 10.0);
 var sum = 0.0;
 for (var i = 0; i < 2; i = i + 1) {
  let hx = hashCell(seed, c.x + i);
  let x = f.x - f32(i);
  let wx = select(1.0 - u.x, u.x, i == 1);
  for (var j = 0; j < 2; j = j + 1) {
   let hy = hashCell(hx, c.y + j);
   let y = f.y - f32(j);
   let wy = wx*select(1.0 - u.y, u.y, j == 1);
   for (var k = 0; k < 2; k = k + 1) {
    let h = hashCell(hy, c.z + k);
    let z = f.z - f32(k);
    // The hash modulo 12, which 2^32 leaves 4 of.
    let g = ((h.y % 12u)*4u + h.x % 12u) % 12u;
    let a = select(y, x, g < 8u);
    let b = select(z, y, g < 4u);
    sum = sum + wy*select(1.0 - u.z, u.z, k == 1)*(select(a, -a, (g & 1u) != 0u) + select(b, -b, (g & 2u) != 0u));
   }
  }
 }
 return sum;
}

// nearCell is the n-th nearest of the three cells along an axis to a point f into the middle one, as an offset from that one, and a lower bound of the squared distance to it.
fn nearCell(n: i32, f: f32) -> vec2<f32> {
 if (n == 0) { return vec2<f32>(0.0, 0.0); }
 let below = f*f;
 let above = (1.0 - f)*(1.0 - f);
 if ((n == 1) == (below <= above)) { return vec2<f32>(-1.0, below*0.999999); }
 return vec2<f32>(1.0, above*0.999999);
}

// voronoi is InternalVoronoi3: the distances to the nearest and the second nearest feature point.
fn voronoi(p: vec3<f32>, seed: vec2<u32>) -> vec2<f32> {
 let ip = floor(p);
 let c = vec3<i32>(ip);
 let f = p - ip;
 let salt = vec2<u32>(0x7f4a7c15u, 0x9e3779b9u);
 var d1 = 1.0e30;
 var d2 = 1.0e30;
 for (var i = 0; i < 3; i = i + 1) {
  let gx = nearCell(i, f.x);
  if (gx.y > d2) { break; }
  let hx = hashCell(seed, c.x + i32(gx.x));
  for (var j = 0; j < 3; j = j + 1) {
   let gy = nearCell(j, f.y);
   if (gx.y + gy.y > d2) { break; }
   let hy = hashCell(hx, c.y + i32(gy.x));
   for (var k = 0; k < 3; k = k + 1) {
    let gz = nearCell(k, f.z);
    if (gx.y + gy.y + gz.y > d2) { break; }
    let h0 = hashCell(hy, c.z + i32(gz.x));
    let h1 = splitmix(h0 ^ salt);
    let h2 = splitmix(h1 ^ salt);
    let q = vec3<f32>(gx.x, gy.x, gz.x) + vec3<f32>(f32(h0.y), f32(h1.y), f32(h2.y))*2.3283064365386963e-10 - f;
    let d = dot(q, q);
    if (d < d1) {
     d2 = d1;
     d1 = d;
    } else if (d < d2) {
     d2 = d;
    }
   }
  }
 }
 return vec2<f32>(sqrt(d1), sqrt(d2));
}

// tubeUp is defaultTubeUp.
fn tubeUp(t: vec3<f32>) -> vec3<f32> {
 let a = abs(t);
 var up = vec3<f32>(0.0, 1.0, 0.0);
 var best = a.y;
 if (a.z < best) {
  up = vec3<f32>(0.0, 0.0, 1.0);
  best = a.z;
 }
 if (a.x < best) { up = vec3<f32>(1.0, 0.0, 0.0); }
 return up;
}

// gains is how much nearer to a point a segment l long comes than its start does and than its end does, in squared distances, x being the point's place along it and c that place kept on it.
//
// They pick the nearer of two segments that share a point: near that point the distances themselves differ by less than float32 rounding, and everywhere on the outside of the turn there they are equal and the first segment counts, which no gain over 0 leaves it.
fn gains(x: f32, c: f32, l: f32) -> vec2<f32> {
 return vec2<f32>(c*(2.0*x - c), (l - c)*(l + c - 2.0*x));
}

// flowMap is detailLayer.flowMap: the layer's noise point and, last, the position along its flow, for the frame point q, which is p in sculpt space.
fn flowMap(b: u32, flow: u32, q: vec3<f32>, p: vec3<f32>, s: f32) -> vec4<f32> {
 let l1 = recf(b + 1u);
 let l2 = recs[b + 2u];
 let dir = bitcast<vec3<f32>>(l2.xyz);
 if (flow == 1u) {
  let u = dot(q, dir);
  return vec4<f32>(q + dir*((l1.y - 1.0)*u), u);
 }
 if (flow == 2u) {
  let v = q - dir;
  let r = length(v);
  if (r < 1e-12) { return vec4<f32>(dir, 0.0); }
  return vec4<f32>(dir + v*(min(l1.z + (r - l1.z)*l1.y, 4.0*r)/r), r);
 }
 let last = l2.x + l2.y - 1u;
 var near = l2.x;
 var best = FAR;
 var ends = vec2<f32>(0.0);
 for (var j = l2.x; j <= last; j = j + 1u) {
  let s0 = segs[j*SV];
  let sb = segs[j*SV + 1u].xyz;
  let l = sqrt(s0.w);
  var x = 0.0;
  if (s0.w > 1e-12) { x = dot(p - s0.xyz, sb)/l; }
  let c = clamp(x, 0.0, l);
  let d = length(p - s0.xyz - sb*(c/max(l, 1e-6)));
  let g = gains(x, c, l);
  var nearer = d < best;
  if (j == last && near == l2.x && l2.z != 0u) { nearer = g.y > ends.x; }
  if (j > l2.x && j == near + 1u) { nearer = g.x > ends.y; }
  if (nearer) {
   best = d;
   near = j;
   ends = g;
  }
 }
 let v0 = segs[near*SV];
 let ba = segs[near*SV + 1u].xyz;
 let pa = p - v0.xyz;
 let len = sqrt(v0.w);
 var h = 0.0;
 var t = vec3<f32>(1.0, 0.0, 0.0);
 if (len > 1e-12) {
  t = ba/len;
  h = clamp(dot(pa, t)/len, 0.0, 1.0);
 }
 let o = pa - ba*h;
 var side = segs[near*SV + 2u].xyz + segs[near*SV + 3u].xyz*h;
 side = side - t*dot(side, t);
 let n = length(side);
 if (n > 1e-12) { side = side/n; } else { side = tubeUp(t); }
 let u = (segs[near*SV + 9u].x + h*len)/s;
 return vec4<f32>(dot(o, side)/s, dot(o, cross(t, side))/s, u*l1.y, u);
}

// layerAt is detailLayer.At: the pattern of the layer at b, in [-1, 1].
fn layerAt(b: u32, q: vec3<f32>, p: vec3<f32>, s: f32) -> f32 {
 let l0 = recs[b];
 let flags = l0.x;
 let kind = flags & 3u;
 let inv = bitcast<f32>(l0.z);
 let flow = (flags >> 4u) & 3u;
 var c = vec4<f32>(q, 0.0);
 if (flow != 0u) {
  c = flowMap(b, flow, q, p, s);
 } else {
  c.w = dot(q, bitcast<vec3<f32>>(recs[b + 2u].xyz));
 }
 var n = 0.0;
 if (kind == 1u) {
  // The sine's argument is first brought within half a period of 0, where float32 holds it best.
  let t = c.w*inv;
  n = sin(6.283185307179586*(t - floor(t + 0.5)));
 } else {
  let lac = bitcast<f32>(l0.w);
  let gain = bitcast<f32>(recs[b + 1u].x);
  let octaves = flags >> 6u;
  var x = c.xyz*inv;
  var norm = 0.0;
  var w = 1.0;
  for (var o = 0u; o < octaves; o = o + 1u) {
   let pair = recs[b + 3u + (o >> 1u)];
   var seed = pair.xy;
   if ((o & 1u) != 0u) { seed = pair.zw; }
   var v = 0.0;
   if (kind == 0u) {
    v = perlin(x, seed);
   } else {
    let near = voronoi(x, seed);
    if (kind == 2u) { v = 1.0 - 2.0*min(1.0, near.x); } else { v = 2.0*min(1.0, 2.0*(near.y - near.x)) - 1.0; }
   }
   n = n + w*v;
   norm = norm + w;
   w = w*gain;
   x = x*lac;
  }
  n = n/norm;
 }
 if ((flags & 4u) != 0u) { n = 1.0 - 2.0*abs(n); }
 n = clamp(n, -1.0, 1.0);
 return select(n, -n, (flags & 8u) != 0u);
}

fn displace(rec: u32, d: f32, lose: f32, p0: vec3<f32>) -> f32 {
 let h0 = recs[rec];
 let h1 = recf(rec + 1u);
 let h2 = recf(rec + 2u);
 if (d - h2.w > lose) { return d; }
 let o = bitcast<vec3<f32>>(h0.xyz);
 var q = p0 - o;
 let fold = h0.w & 3u;
 if (fold < 3u) {
  let along = axis(i32(fold));
  if ((dot(o, along) < 0.0) != (dot(p0, along) < 0.0)) { q = p0*(vec3<f32>(1.0) - 2.0*along) - o; }
 }
 if ((h0.w & 4u) != 0u) { q = q.x*h1.xyz + q.y*h2.xyz + q.z*recf(rec + 3u).xyz; }
 q = q/h1.w;
 var sum = 0.0;
 let layers = h0.w >> 3u;
 for (var l = 0u; l < layers; l = l + 1u) {
  let b = rec + 4u + l*LV;
  let region = recs[b + 2u].w;
  var m = 1.0;
  if (region != 0u) {
   let t = clamp(rigidDist(region*PV, q)/bitcast<f32>(recs[b + 1u].w), 0.0, 1.0);
   m = 1.0 - t*t*(3.0 - 2.0*t);
  }
  if (m > 0.0) { sum = sum + bitcast<f32>(recs[b].y)*m*layerAt(b, q, p0, h1.w); }
 }
 return d - h1.w*sum;
}

// losesAbove is the distance above which an operand joined to d by op over k leaves it as it is, FAR for an intersect, which any operand changes.
fn losesAbove(d: f32, op: f32, k: f32) -> f32 {
 if (op == 2.0) { return FAR; }
 return select(d, -d, op == 1.0) + k;
}
`

// sculptSectionWGSL measures the shapes cut from a 2D section: a lens or ellipse sub-segment of a tube, as tubeSeg.distSection does, and a flat or wrapped panel, as compiledPanel.Dist does. compiledPanel.PackGPU writes a panel's record: its half-thickness, aspect, slope bound and scale; the number of its outline's, its wrap's and its reach curve's edges, and its roll; the two corners of its local box, with how far its solid goes on under the sheet; and those edges, one vec4 each, but for the wrap's, which are its points, each with how far float64 rounding puts the end of the edge before it off it.
const sculptSectionWGSL = `
fn ellipseDist(p: vec2<f32>, ab: vec2<f32>) -> f32 {
 let c = ab.x*ab.x - ab.y*ab.y;
 var t = vec2<f32>(0.70710678, 0.70710678);
 for (var i = 0; i < 5; i = i + 1) {
  let e = vec2<f32>(c*t.x*t.x*t.x/ab.x, -c*t.y*t.y*t.y/ab.y);
  let q = p - e;
  let ql = length(q);
  if (ql < 1e-20) { break; }
  let at = ab*t;
  let rl = length(at - e);
  // This is q*(rl/ql) + e, whose terms are far larger than their sum where a thin ellipse puts e far off, with 1 - rl/ql taken from the difference of the squares.
  t = clamp((p*(rl/ql) + e*(dot(p - at, q + at - e)/(ql*(ql + rl))))/ab, vec2<f32>(0.0), vec2<f32>(1.0));
  t = t/max(length(t), 1e-20);
 }
 var d = length(p - ab*t);
 let r = p/ab;
 if (dot(r, r) < 1.0) { d = -d; }
 return min(d, length(p) - ab.y);
}

fn sectionCore(ellipse: bool, u: f32, v: f32, a: f32, b: f32) -> f32 {
 // Float32 does not resolve an ellipse much thinner than this, which differs from the segment it flattens to by its thickness.
 if (b <= 1e-12 || (ellipse && b < 1e-5*a)) { return length(vec2<f32>(max(u - a, 0.0), v)); }
 if (ellipse) { return ellipseDist(vec2<f32>(u, v), vec2<f32>(a, b)); }
 let dd = (a*a/b - b)*0.5;
 if ((u - a)*dd > v*a) { return length(vec2<f32>(u - a, v)); }
 return ((u - a)*(u + a) + v*v + 2.0*v*dd)/(length(vec2<f32>(u, v + dd)) + dd + b);
}

// sectionDist is the distance to sub-segment j at p; code says whether its section is an ellipse and which of its ends are mitred. The two sub-segments of a mitre measure a point's side of the plane between them from the same corner, so they never both call it the other's.
fn sectionDist(j: u32, code: u32, p: vec3<f32>) -> f32 {
 let v0 = segs[j*SV];
 let ba = segs[j*SV + 1u].xyz;
 let v4 = segs[j*SV + 4u];
 let b2 = v0.w;
 let pa = p - v0.xyz;
 if (b2 <= 1e-12) { return length(pa) - max(v4.x, v4.y); }
 let v7 = segs[j*SV + 7u];
 let v8 = segs[j*SV + 8u];
 let l = sqrt(b2);
 let t = dot(pa, ba)/b2;
 var h = clamp(t, 0.0, 1.0);
 var da = max(-t, t - 1.0)*l;
 let mitreA = (code & 2u) != 0u;
 let mitreB = (code & 4u) != 0u;
 var sharp = false;
 if (mitreA || mitreB) {
  var ds = t*l;
  var de = (1.0 - t)*l;
  if (mitreA) { ds = dot(pa, v7.xyz); }
  if (mitreB) { de = -dot(p - segs[j*SV + 9u].yzw, v8.xyz); }
  sharp = (mitreA && ds < 0.0) || (mitreB && de < 0.0);
  if (!sharp) {
   if (ds + de > 1e-12) { h = clamp(ds/(ds + de), 0.0, 1.0); }
   da = -1.0e18;
   if (!mitreA) { da = -ds; }
   if (!mitreB) { da = max(da, -de); }
  }
 }
 let dv = pa - ba*t;
 var s = segs[j*SV + 2u].xyz + segs[j*SV + 3u].xyz*h;
 s = s - ba*(dot(s, ba)/b2);
 let n = length(s);
 var u = 0.0;
 var v = length(dv);
 if (n >= 1e-12) {
  s = s/n;
  u = dot(dv, s);
  v = length(dv - s*u);
  u = abs(u);
 }
 let r = v4.x + (v4.y - v4.x)*h;
 let w = v4.z + (v4.w - v4.z)*h;
 var q = v7.w + (v8.w - v7.w)*h;
 var dc = sectionCore((code & 1u) != 0u, u, v, r + w - q, r - q);
 if (sharp) {
  // Past a mitre the end has no rounded rim, which would stand out of a thinner neighbour.
  dc = dc - q;
  q = 0.0;
 }
 return length(vec2<f32>(max(dc, 0.0), max(da, 0.0))) + min(max(dc, da), 0.0) - q;
}

// edgeDist2 is the squared distance from p to the edge between e.xy and e.zw.
fn edgeDist2(e: vec4<f32>, p: vec2<f32>) -> f32 {
 let d = e.zw - e.xy;
 let w = p - e.xy;
 let d2 = dot(d, d);
 var h = 0.0;
 if (d2 > 0.0) { h = clamp(dot(w, d)/d2, 0.0, 1.0); }
 let o = w - d*h;
 return dot(o, o);
}

fn panelDist(base: u32, p: vec3<f32>) -> f32 {
 let rec = u32(prims[base + 7u].w);
 let h = recf(rec);
 let counts = recs[rec + 1u];
 let roll = bitcast<f32>(counts.w);
 let q = local(base, p)/h.w;
 let outline = rec + 4u;
 let wrap = outline + counts.x;
 let reach = wrap + counts.y + 1u;
 let rho = length(vec2<f32>(q.x, q.z/h.y));
 var at = q;
 var total = 0.0;
 let skirt = recf(rec + 2u).w;
 if (counts.y > 0u) {
  // The place along the wrap's meridian and off it, and the radius there.
  var best = FAR;
  var near = 0u;
  var ends = 0.0;
  var along = 0.0;
  var r = 0.0;
  var corner = 0u;
  var off = vec2<f32>(0.0);
  for (var k = 0u; k < counts.y; k = k + 1u) {
   let a = recf(wrap + k);
   let ab = recf(wrap + k + 1u).xy - a.xy;
   let l = length(ab);
   let t = ab/l;
   let o = vec2<f32>(rho, q.y) - a.xy;
   let x = dot(o, t);
   var s = x;
   if (k > 0u) { s = max(s, 0.0); }
   if (k + 1u < counts.y) { s = min(s, l); }
   let w = o - t*s;
   let d = length(w);
   let g = gains(x, s, l);
   var nearer = d < best;
   if (k > 0u && k == near + 1u) {
    // Of two edges as near, the CPU picks the second where the end of the first, rounded, lies farther by more than float64 rounds the distance.
    nearer = g.x > ends || (g.x == 0.0 && ends == 0.0 && dot(a.zw, w) < -8e-17*d*d);
   }
   if (nearer) {
    best = d;
    near = k;
    ends = g.y;
    at = vec3<f32>(0.0, along + s, w.y*t.x - w.x*t.y);
    r = a.x + t.x*s;
    off = w;
    corner = select(0u, k, k > 0u && s <= 0.0);
    if (corner == 0u && k + 1u < counts.y && s >= l) { corner = k + 1u; }
   }
   along = along + l;
  }
  total = along;
  if (skirt != 0.0 && corner > 0u) {
   let b = recf(wrap + corner).xy;
   let t = normalize(b - recf(wrap + corner - 1u).xy) + normalize(recf(wrap + corner + 1u).xy - b);
   at.z = select(best, -best, off.y*t.x - off.x*t.y < 0.0);
  }
  if (rho > 0.0) { at.x = atan2(q.x, q.z/h.y)*max(r, 0.0); }
 }
 var d2 = FAR;
 var inside = false;
 for (var k = 0u; k < counts.x; k = k + 1u) {
  let e = recf(outline + k);
  d2 = min(d2, edgeDist2(e, at.xy));
  if ((e.y > at.y) != (e.w > at.y)) {
   if (at.x < e.x + (at.y - e.y)*(e.z - e.x)/(e.w - e.y)) { inside = !inside; }
  }
 }
 var o = sqrt(d2);
 if (inside) { o = -o; }
 var d = abs(at.z) - h.x;
 if (o + h.x > 0.0) { d = length(vec2<f32>(o + h.x, at.z)) - h.x; }
 if (skirt != 0.0) {
  var c = vec2<f32>(o + h.x, abs(at.z - skirt*0.5) - abs(skirt)*0.5);
  if (counts.y > 0u) { c.x = max(c.x, h.x + max(-at.y, at.y - total)); }
  d = min(d, length(max(c, vec2<f32>(0.0))) + min(max(c.x, c.y), 0.0) - h.x);
 }
 if (roll > 0.0) { d = min(d, length(vec2<f32>(o + roll, at.z - roll + h.x)) - roll); }
 d = d*h.z;
 if (counts.y > 0u) {
  let b = max(recf(rec + 2u).xyz - q, q - recf(rec + 3u).xyz);
  let box = length(max(b, vec3<f32>(0.0))) + min(max(b.x, max(b.y, b.z)), 0.0);
  var near = FAR;
  for (var k = 0u; k < counts.z; k = k + 1u) {
   let e = recf(reach + k);
   near = min(near, min(edgeDist2(e, vec2<f32>(rho, q.y)), edgeDist2(e, vec2<f32>(-rho, q.y))));
  }
  d = max(d, max(box, (sqrt(near) - h.x - 2.0*roll - abs(skirt))*h.z));
 }
 return d*h.w;
}
`
