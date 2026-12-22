package sceneboids

import (
	"regexp"
	"strings"
)

// liquidGPUWGSL runs one FLIP substep of liquidSim in float32 compute shaders, kernel for kernel with the CPU step: particle-to-grid splatting (fixed-point atomics), gravity, viscosity, wall and obstacle boundaries, the pressure solve by Jacobi-preconditioned conjugate gradients with the CPU's density correction, extrapolation, grid-to-particle FLIP and RK2 advection. Particles that end within a cell of an obstacle are listed for the CPU's exact mesh push-out.
//
// Buffers: parts holds three vec4 per particle (position, velocity, position before advection); faces holds the u, v and w faces back to back in five regions of nf (VAL, OLD, DA, DB, SRC); acc holds the fixed-point splat sums (nf velocity, nf weight) and the nc particle counts; cells holds nc cell flags (bit 0 solid, bit 1 fluid) and three nf face flag regions (VA, VB, ACT); pcg holds X, R, Z, S, AS and DIAG over the cells and three regions of npart partial sums; scal holds the solver's scalars; phi the obstacle's and each inflow's corner distances.
//
// Every 1D dispatch is at most 1024 workgroups wide, so an invocation's index is gid.x + gid.y * 1024 * workgroup size.
const liquidGPUWGSL = `
struct Params {
	lo: vec3<f32>,
	h: f32,
	nx: u32,
	ny: u32,
	nz: u32,
	np: u32,
	nu: u32,
	nv: u32,
	nw: u32,
	nf: u32,
	nc: u32,
	npart: u32,
	ninf: u32,
	hasObs: u32,
	g: vec3<f32>,
	dt: f32,
	visc: f32,
	flip: f32,
	corr: f32,
	eps: f32,
	inflowVel: vec3<f32>,
	nfix: u32,
}

@group(0) @binding(0) var<uniform> P: Params;
@group(0) @binding(1) var<storage, read_write> parts: array<vec4<f32>>;
@group(0) @binding(2) var<storage, read_write> faces: array<f32>;
@group(0) @binding(3) var<storage, read_write> acc: array<atomic<i32>>;
@group(0) @binding(4) var<storage, read_write> cells: array<u32>;
@group(0) @binding(5) var<storage, read_write> pcg: array<f32>;
@group(0) @binding(6) var<storage, read_write> scal: array<f32>;
@group(0) @binding(7) var<storage, read> phi: array<f32>;
@group(0) @binding(8) var<storage, read_write> list: array<atomic<u32>>;
@group(0) @binding(9) var<storage, read_write> fix: array<vec4<f32>>;

const ROW64: u32 = 65536u;
const ROW256: u32 = 262144u;
const SV: f32 = 262144.0;
const SW: f32 = 1048576.0;
const VCLAMP: f32 = 512.0;
const PPC: f32 = 8.0;

// scal slots
const SIGMA: u32 = 0u;
const ALPHA: u32 = 1u;
const BETA: u32 = 2u;
const MAXR: u32 = 3u;
const TOL: u32 = 4u;
const DONE: u32 = 5u;
const VMAX: u32 = 6u;
const ITERS: u32 = 7u;

var<workgroup> shA: array<f32, 256>;
var<workgroup> shB: array<f32, 256>;

fn rVAL() -> u32 { return 0u; }
fn rOLD() -> u32 { return P.nf; }
fn rDA() -> u32 { return 2u * P.nf; }
fn rDB() -> u32 { return 3u * P.nf; }
fn rSRC() -> u32 { return 4u * P.nf; }

fn cVA() -> u32 { return P.nc; }
fn cVB() -> u32 { return P.nc + P.nf; }
fn cACT() -> u32 { return P.nc + 2u * P.nf; }

fn pX() -> u32 { return 0u; }
fn pR() -> u32 { return P.nc; }
fn pZ() -> u32 { return 2u * P.nc; }
fn pS() -> u32 { return 3u * P.nc; }
fn pAS() -> u32 { return 4u * P.nc; }
fn pDIAG() -> u32 { return 5u * P.nc; }
fn pPART(slot: u32) -> u32 { return 6u * P.nc + slot * P.npart; }

fn cellIdx(i: i32, j: i32, k: i32) -> u32 {
	return u32(i + i32(P.nx) * (j + i32(P.ny) * k));
}

fn inGrid(i: i32, j: i32, k: i32) -> bool {
	return i >= 0 && j >= 0 && k >= 0 && i < i32(P.nx) && j < i32(P.ny) && k < i32(P.nz);
}

fn isSolid(c: u32) -> bool { return (cells[c] & 1u) != 0u; }
fn isFluid(c: u32) -> bool { return (cells[c] & 2u) != 0u; }

fn openCell(i: i32, j: i32, k: i32) -> bool {
	return inGrid(i, j, k) && !isSolid(cellIdx(i, j, k));
}

fn fluidCell(i: i32, j: i32, k: i32) -> bool {
	return openCell(i, j, k) && isFluid(cellIdx(i, j, k));
}

fn compDims(c: u32) -> vec3<i32> {
	let n = vec3<i32>(i32(P.nx), i32(P.ny), i32(P.nz));
	if c == 0u {
		return n + vec3<i32>(1, 0, 0);
	}
	if c == 1u {
		return n + vec3<i32>(0, 1, 0);
	}
	return n + vec3<i32>(0, 0, 1);
}

fn compBase(c: u32) -> u32 {
	if c == 0u {
		return 0u;
	}
	if c == 1u {
		return P.nu;
	}
	return P.nu + P.nv;
}

fn compOff(c: u32) -> vec3<f32> {
	if c == 0u {
		return vec3<f32>(0.0, 0.5, 0.5);
	}
	if c == 1u {
		return vec3<f32>(0.5, 0.0, 0.5);
	}
	return vec3<f32>(0.5, 0.5, 0.0);
}

fn faceIdx(c: u32, d: vec3<i32>, i: i32, j: i32, k: i32) -> u32 {
	return compBase(c) + u32(i + d.x * (j + d.y * k));
}

// faceOf decodes a flat face index into its component and coordinates.
fn faceOf(fi: u32) -> vec4<i32> {
	var c = 0u;
	var r = fi;
	if fi >= P.nu + P.nv {
		c = 2u;
		r = fi - P.nu - P.nv;
	} else if fi >= P.nu {
		c = 1u;
		r = fi - P.nu;
	}
	let d = compDims(c);
	let i = i32(r) % d.x;
	let j = (i32(r) / d.x) % d.y;
	let k = i32(r) / (d.x * d.y);
	return vec4<i32>(i, j, k, i32(c));
}

// faceCells are the cells below and above face (i, j, k) of component c, -1 beyond the domain.
fn faceCells(c: u32, i: i32, j: i32, k: i32) -> vec2<i32> {
	var a = -1;
	var b = -1;
	if c == 0u {
		if i > 0 {
			a = i32(cellIdx(i - 1, j, k));
		}
		if i < i32(P.nx) {
			b = i32(cellIdx(i, j, k));
		}
	} else if c == 1u {
		if j > 0 {
			a = i32(cellIdx(i, j - 1, k));
		}
		if j < i32(P.ny) {
			b = i32(cellIdx(i, j, k));
		}
	} else {
		if k > 0 {
			a = i32(cellIdx(i, j, k - 1));
		}
		if k < i32(P.nz) {
			b = i32(cellIdx(i, j, k));
		}
	}
	return vec2<i32>(a, b);
}

fn bordersFluid(c: u32, i: i32, j: i32, k: i32) -> bool {
	let ab = faceCells(c, i, j, k);
	return (ab.x >= 0 && isFluid(u32(ab.x))) || (ab.y >= 0 && isFluid(u32(ab.y)));
}

fn axisOf(v: vec3<f32>, a: u32) -> f32 {
	if a == 0u {
		return v.x;
	}
	if a == 1u {
		return v.y;
	}
	return v.z;
}

fn axisOfI(v: vec3<i32>, a: u32) -> i32 {
	if a == 0u {
		return v.x;
	}
	if a == 1u {
		return v.y;
	}
	return v.z;
}

struct Stencil {
	i0: vec3<i32>,
	t: vec3<f32>,
}

// stencil returns the base index of p in component c and its trilinear fractions.
fn stencil(c: u32, p: vec3<f32>) -> Stencil {
	let d = compDims(c);
	let o = compOff(c);
	var st: Stencil;
	for (var a = 0u; a < 3u; a = a + 1u) {
		let n = axisOfI(d, a);
		let x = clamp((axisOf(p, a) - axisOf(P.lo, a)) / P.h - axisOf(o, a), 0.0, f32(n - 1));
		let ia = min(i32(x), max(n - 2, 0));
		let ta = x - f32(ia);
		if a == 0u {
			st.i0.x = ia;
			st.t.x = ta;
		} else if a == 1u {
			st.i0.y = ia;
			st.t.y = ta;
		} else {
			st.i0.z = ia;
			st.t.z = ta;
		}
	}
	return st;
}

fn lw(t: f32, d: i32) -> f32 {
	if d == 0 {
		return 1.0 - t;
	}
	return t;
}

fn sampleComp(c: u32, region: u32, p: vec3<f32>) -> f32 {
	let st = stencil(c, p);
	let i0 = st.i0;
	let t = st.t;
	let d = compDims(c);
	var s = 0.0;
	for (var dz = 0; dz < 2; dz = dz + 1) {
		for (var dy = 0; dy < 2; dy = dy + 1) {
			for (var dx = 0; dx < 2; dx = dx + 1) {
				let w = lw(t.x, dx) * lw(t.y, dy) * lw(t.z, dz);
				s = s + w * faces[region + faceIdx(c, d, i0.x + dx, i0.y + dy, i0.z + dz)];
			}
		}
	}
	return s;
}

fn velAt(region: u32, p: vec3<f32>) -> vec3<f32> {
	return vec3<f32>(sampleComp(0u, region, p), sampleComp(1u, region, p), sampleComp(2u, region, p));
}

// sampleNode trilinearly interpolates corner field f (0 the obstacle when there is one, then the inflows) at p, as meshField.Sample does.
fn sampleNode(f: u32, p: vec3<f32>) -> f32 {
	let n = vec3<i32>(i32(P.nx), i32(P.ny), i32(P.nz));
	var i0 = vec3<i32>(0, 0, 0);
	var g = vec3<f32>(0.0, 0.0, 0.0);
	for (var a = 0u; a < 3u; a = a + 1u) {
		let na = axisOfI(n, a);
		let x = min(max((axisOf(p, a) - axisOf(P.lo, a)) / P.h, 0.0), f32(na));
		let ia = min(i32(x), na - 1);
		if a == 0u {
			i0.x = ia;
			g.x = x - f32(ia);
		} else if a == 1u {
			i0.y = ia;
			g.y = x - f32(ia);
		} else {
			i0.z = ia;
			g.z = x - f32(ia);
		}
	}
	let sx = n.x + 1;
	let sy = n.y + 1;
	let base = f * u32(sx * sy * (n.z + 1));
	var s = 0.0;
	for (var dz = 0; dz < 2; dz = dz + 1) {
		for (var dy = 0; dy < 2; dy = dy + 1) {
			for (var dx = 0; dx < 2; dx = dx + 1) {
				let w = lw(g.x, dx) * lw(g.y, dy) * lw(g.z, dz);
				s = s + w * phi[base + u32((i0.x + dx) + sx * ((i0.y + dy) + sy * (i0.z + dz)))];
			}
		}
	}
	return s;
}

fn cellOf(p: vec3<f32>) -> u32 {
	let i = min(max(i32((p.x - P.lo.x) / P.h), 0), i32(P.nx) - 1);
	let j = min(max(i32((p.y - P.lo.y) / P.h), 0), i32(P.ny) - 1);
	let k = min(max(i32((p.z - P.lo.z) / P.h), 0), i32(P.nz) - 1);
	return cellIdx(i, j, k);
}

fn neighbour(d: u32) -> vec3<i32> {
	switch d {
		case 0u: { return vec3<i32>(-1, 0, 0); }
		case 1u: { return vec3<i32>(1, 0, 0); }
		case 2u: { return vec3<i32>(0, -1, 0); }
		case 3u: { return vec3<i32>(0, 1, 0); }
		case 4u: { return vec3<i32>(0, 0, -1); }
		default: { return vec3<i32>(0, 0, 1); }
	}
}

// ---- grid clears and the particle splat ----

@compute @workgroup_size(64)
fn lq_clear_acc(@builtin(global_invocation_id) gid: vec3<u32>) {
	let i = gid.x + gid.y * ROW64;
	if i >= 2u * P.nf + P.nc {
		return;
	}
	atomicStore(&acc[i], 0);
}

@compute @workgroup_size(64)
fn lq_p2g(@builtin(global_invocation_id) gid: vec3<u32>) {
	let pi = gid.x + gid.y * ROW64;
	if pi >= P.np {
		return;
	}
	let p = parts[3u * pi].xyz;
	let v = clamp(parts[3u * pi + 1u].xyz, vec3<f32>(-VCLAMP), vec3<f32>(VCLAMP));
	for (var c = 0u; c < 3u; c = c + 1u) {
		let st = stencil(c, p);
		let i0 = st.i0;
		let t = st.t;
		let d = compDims(c);
		let vc = axisOf(v, c);
		for (var dz = 0; dz < 2; dz = dz + 1) {
			for (var dy = 0; dy < 2; dy = dy + 1) {
				for (var dx = 0; dx < 2; dx = dx + 1) {
					let w = lw(t.x, dx) * lw(t.y, dy) * lw(t.z, dz);
					let fi = faceIdx(c, d, i0.x + dx, i0.y + dy, i0.z + dz);
					atomicAdd(&acc[fi], i32(round(w * vc * SV)));
					atomicAdd(&acc[P.nf + fi], i32(round(w * SW)));
				}
			}
		}
	}
	atomicAdd(&acc[2u * P.nf + cellOf(p)], 1);
}

@compute @workgroup_size(64)
fn lq_count(@builtin(global_invocation_id) gid: vec3<u32>) {
	let pi = gid.x + gid.y * ROW64;
	if pi >= P.np {
		return;
	}
	atomicAdd(&acc[2u * P.nf + cellOf(parts[3u * pi].xyz)], 1);
}

@compute @workgroup_size(64)
fn lq_cell_flags(@builtin(global_invocation_id) gid: vec3<u32>) {
	let c = gid.x + gid.y * ROW64;
	if c >= P.nc {
		return;
	}
	let solid = cells[c] & 1u;
	var fl = solid;
	if solid == 0u && atomicLoad(&acc[2u * P.nf + c]) > 0 {
		fl = fl | 2u;
	}
	cells[c] = fl;
}

// normalize turns the splat into face velocities, keeps them as the FLIP reference and adds gravity.
@compute @workgroup_size(64)
fn lq_normalize(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	let w = atomicLoad(&acc[P.nf + fi]);
	var v = 0.0;
	if w > 0 {
		v = (f32(atomicLoad(&acc[fi])) / SV) / (f32(w) / SW);
	}
	faces[rOLD() + fi] = v;
	let c = u32(faceOf(fi).w);
	faces[fi] = v + axisOf(P.g, c);
}

// ---- viscosity: backward Euler by Jacobi iterations over the faces bordering liquid ----

@compute @workgroup_size(64)
fn lq_diffuse_init(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	let f = faceOf(fi);
	faces[rSRC() + fi] = faces[fi];
	faces[rDA() + fi] = faces[fi];
	var a = 0u;
	if bordersFluid(u32(f.w), f.x, f.y, f.z) {
		a = 1u;
	}
	cells[cACT() + fi] = a;
}

fn diffuseStep(fi: u32, from: u32, to: u32) {
	if cells[cACT() + fi] == 0u {
		faces[to + fi] = faces[from + fi];
		return;
	}
	let f = faceOf(fi);
	let c = u32(f.w);
	let d = compDims(c);
	var sum = 0.0;
	var nn = 0.0;
	for (var q = 0u; q < 6u; q = q + 1u) {
		let o = neighbour(q);
		let x = f.x + o.x;
		let y = f.y + o.y;
		let z = f.z + o.z;
		if x < 0 || y < 0 || z < 0 || x >= d.x || y >= d.y || z >= d.z {
			continue;
		}
		sum = sum + faces[from + faceIdx(c, d, x, y, z)];
		nn = nn + 1.0;
	}
	let alpha = P.visc;
	faces[to + fi] = (faces[rSRC() + fi] + alpha * sum) / (1.0 + alpha * nn);
}

@compute @workgroup_size(64)
fn lq_diffuse_ab(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	diffuseStep(fi, rDA(), rDB());
}

@compute @workgroup_size(64)
fn lq_diffuse_ba(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	diffuseStep(fi, rDB(), rDA());
}

@compute @workgroup_size(64)
fn lq_diffuse_done(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	faces[fi] = faces[rDA() + fi];
}

@compute @workgroup_size(64)
fn lq_boundaries(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	let f = faceOf(fi);
	let ab = faceCells(u32(f.w), f.x, f.y, f.z);
	if ab.x < 0 || ab.y < 0 || isSolid(u32(ab.x)) || isSolid(u32(ab.y)) {
		faces[fi] = 0.0;
	}
}

// ---- pressure: Jacobi-preconditioned conjugate gradients on the CPU's 7-point system ----

fn faceVal(c: u32, i: i32, j: i32, k: i32) -> f32 {
	return faces[faceIdx(c, compDims(c), i, j, k)];
}

fn rowActive(c: u32) -> bool {
	return pcg[pDIAG() + c] > 0.0;
}

fn partialIdx(wid: vec3<u32>) -> u32 {
	return wid.x + wid.y * 1024u;
}

@compute @workgroup_size(256)
fn lq_pressure_init(@builtin(global_invocation_id) gid: vec3<u32>, @builtin(workgroup_id) wid: vec3<u32>, @builtin(local_invocation_index) lid: u32) {
	let c = gid.x + gid.y * ROW256;
	var zr = 0.0;
	var absr = 0.0;
	if c < P.nc {
		let i = i32(c % P.nx);
		let j = i32((c / P.nx) % P.ny);
		let k = i32(c / (P.nx * P.ny));
		var diag = 0.0;
		var rhs = 0.0;
		if isFluid(c) {
			var airNext = false;
			for (var q = 0u; q < 6u; q = q + 1u) {
				let o = neighbour(q);
				if openCell(i + o.x, j + o.y, k + o.z) {
					diag = diag + 1.0;
					if !fluidCell(i + o.x, j + o.y, k + o.z) {
						airNext = true;
					}
				}
			}
			var div = (faceVal(0u, i + 1, j, k) - faceVal(0u, i, j, k) + faceVal(1u, i, j + 1, k) - faceVal(1u, i, j, k) + faceVal(2u, i, j, k + 1) - faceVal(2u, i, j, k)) / P.h;
			var excess = f32(atomicLoad(&acc[2u * P.nf + c])) / PPC - 1.0;
			if excess < 0.0 && airNext {
				excess = 0.0;
			}
			div = div - P.corr * clamp(excess, -1.0, 1.0) / P.dt;
			rhs = -div * P.h * P.h / P.dt;
		}
		pcg[pDIAG() + c] = diag;
		var r = 0.0;
		var z = 0.0;
		if diag > 0.0 {
			r = rhs;
			z = r / diag;
		}
		pcg[pX() + c] = 0.0;
		pcg[pR() + c] = r;
		pcg[pZ() + c] = z;
		pcg[pS() + c] = z;
		pcg[pAS() + c] = 0.0;
		zr = z * r;
		absr = abs(r);
	}
	shA[lid] = zr;
	shB[lid] = absr;
	{{reduce}}
	{{partials 0u 2u}}
}

fn partialCount(n: u32) -> u32 {
	return min((n + 255u) / 256u, P.npart);
}

@compute @workgroup_size(256)
fn lq_reduce_init(@builtin(local_invocation_index) lid: u32) {
	{{slots 0u 2u P.nc}}
	if lid == 0u {
		let maxr = shB[0];
		scal[SIGMA] = shA[0];
		scal[MAXR] = maxr;
		scal[TOL] = 1e-6 * max(maxr, 1e-12);
		scal[ALPHA] = 0.0;
		scal[BETA] = 0.0;
		scal[ITERS] = 0.0;
		if maxr == 0.0 {
			scal[DONE] = 1.0;
		} else {
			scal[DONE] = 0.0;
		}
	}
}

@compute @workgroup_size(256)
fn lq_matvec(@builtin(global_invocation_id) gid: vec3<u32>, @builtin(workgroup_id) wid: vec3<u32>, @builtin(local_invocation_index) lid: u32) {
	let c = gid.x + gid.y * ROW256;
	var sas = 0.0;
	if c < P.nc && scal[DONE] == 0.0 {
		var out = 0.0;
		if rowActive(c) {
			let i = i32(c % P.nx);
			let j = i32((c / P.nx) % P.ny);
			let k = i32(c / (P.nx * P.ny));
			out = pcg[pDIAG() + c] * pcg[pS() + c];
			for (var q = 0u; q < 6u; q = q + 1u) {
				let o = neighbour(q);
				if fluidCell(i + o.x, j + o.y, k + o.z) {
					out = out - pcg[pS() + cellIdx(i + o.x, j + o.y, k + o.z)];
				}
			}
		}
		pcg[pAS() + c] = out;
		sas = pcg[pS() + c] * out;
	}
	shA[lid] = sas;
	shB[lid] = 0.0;
	{{reduce}}
	{{partials 1u 2u}}
}

@compute @workgroup_size(256)
fn lq_reduce_alpha(@builtin(local_invocation_index) lid: u32) {
	{{slots 1u 2u P.nc}}
	if lid == 0u && scal[DONE] == 0.0 {
		let den = shA[0];
		if den == 0.0 {
			scal[DONE] = 1.0;
		} else {
			scal[ALPHA] = scal[SIGMA] / den;
		}
	}
}

@compute @workgroup_size(256)
fn lq_update(@builtin(global_invocation_id) gid: vec3<u32>, @builtin(workgroup_id) wid: vec3<u32>, @builtin(local_invocation_index) lid: u32) {
	let c = gid.x + gid.y * ROW256;
	var zr = 0.0;
	var absr = 0.0;
	if c < P.nc && scal[DONE] == 0.0 {
		let alpha = scal[ALPHA];
		pcg[pX() + c] = pcg[pX() + c] + alpha * pcg[pS() + c];
		let r = pcg[pR() + c] - alpha * pcg[pAS() + c];
		pcg[pR() + c] = r;
		var z = 0.0;
		if rowActive(c) {
			z = r / pcg[pDIAG() + c];
		}
		pcg[pZ() + c] = z;
		zr = z * r;
		absr = abs(r);
	}
	shA[lid] = zr;
	shB[lid] = absr;
	{{reduce}}
	{{partials 0u 2u}}
}

@compute @workgroup_size(256)
fn lq_reduce_beta(@builtin(local_invocation_index) lid: u32) {
	{{slots 0u 2u P.nc}}
	if lid == 0u && scal[DONE] == 0.0 {
		scal[ITERS] = scal[ITERS] + 1.0;
		scal[MAXR] = shB[0];
		if shB[0] <= scal[TOL] {
			scal[DONE] = 1.0;
		} else {
			let sigma = shA[0];
			scal[BETA] = sigma / scal[SIGMA];
			scal[SIGMA] = sigma;
		}
	}
}

@compute @workgroup_size(64)
fn lq_direction(@builtin(global_invocation_id) gid: vec3<u32>) {
	let c = gid.x + gid.y * ROW64;
	if c >= P.nc || scal[DONE] != 0.0 {
		return;
	}
	pcg[pS() + c] = pcg[pZ() + c] + scal[BETA] * pcg[pS() + c];
}

fn pressureAt(i: i32, j: i32, k: i32) -> f32 {
	if !fluidCell(i, j, k) {
		return 0.0;
	}
	return pcg[pX() + cellIdx(i, j, k)];
}

@compute @workgroup_size(64)
fn lq_gradient(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	let f = faceOf(fi);
	let c = u32(f.w);
	var lo = vec3<i32>(f.x, f.y, f.z);
	var n = 0;
	if c == 0u {
		lo.x = lo.x - 1;
		n = i32(P.nx);
		if f.x < 1 || f.x >= n {
			return;
		}
	} else if c == 1u {
		lo.y = lo.y - 1;
		n = i32(P.ny);
		if f.y < 1 || f.y >= n {
			return;
		}
	} else {
		lo.z = lo.z - 1;
		n = i32(P.nz);
		if f.z < 1 || f.z >= n {
			return;
		}
	}
	if openCell(lo.x, lo.y, lo.z) && openCell(f.x, f.y, f.z) && (fluidCell(lo.x, lo.y, lo.z) || fluidCell(f.x, f.y, f.z)) {
		faces[fi] = faces[fi] - (P.dt / P.h) * (pressureAt(f.x, f.y, f.z) - pressureAt(lo.x, lo.y, lo.z));
	}
}

// ---- extrapolation into the air ----

@compute @workgroup_size(64)
fn lq_extrap_init(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	let f = faceOf(fi);
	var v = 0u;
	if bordersFluid(u32(f.w), f.x, f.y, f.z) {
		v = 1u;
	}
	cells[cVA() + fi] = v;
}

fn extrapStep(fi: u32, from: u32, to: u32) {
	if cells[from + fi] != 0u {
		cells[to + fi] = 1u;
		return;
	}
	let f = faceOf(fi);
	let c = u32(f.w);
	let d = compDims(c);
	var sum = 0.0;
	var nn = 0.0;
	for (var q = 0u; q < 6u; q = q + 1u) {
		let o = neighbour(q);
		let x = f.x + o.x;
		let y = f.y + o.y;
		let z = f.z + o.z;
		if x < 0 || y < 0 || z < 0 || x >= d.x || y >= d.y || z >= d.z {
			continue;
		}
		let ni = faceIdx(c, d, x, y, z);
		if cells[from + ni] != 0u {
			sum = sum + faces[ni];
			nn = nn + 1.0;
		}
	}
	if nn > 0.0 {
		faces[fi] = sum / nn;
		cells[to + fi] = 1u;
	} else {
		cells[to + fi] = 0u;
	}
}

@compute @workgroup_size(64)
fn lq_extrap_ab(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	extrapStep(fi, cVA(), cVB());
}

@compute @workgroup_size(64)
fn lq_extrap_ba(@builtin(global_invocation_id) gid: vec3<u32>) {
	let fi = gid.x + gid.y * ROW64;
	if fi >= P.nf {
		return;
	}
	extrapStep(fi, cVB(), cVA());
}

// ---- back to the particles ----

@compute @workgroup_size(64)
fn lq_g2p(@builtin(global_invocation_id) gid: vec3<u32>) {
	let pi = gid.x + gid.y * ROW64;
	if pi >= P.np {
		return;
	}
	let p = parts[3u * pi].xyz;
	let nv = velAt(rVAL(), p);
	let ov = velAt(rOLD(), p);
	let v = parts[3u * pi + 1u].xyz;
	let flip = v + nv - ov;
	parts[3u * pi + 1u] = vec4<f32>(P.flip * flip + (1.0 - P.flip) * nv, 0.0);
}

@compute @workgroup_size(64)
fn lq_advect(@builtin(global_invocation_id) gid: vec3<u32>) {
	let pi = gid.x + gid.y * ROW64;
	if pi >= P.np {
		return;
	}
	let old = parts[3u * pi].xyz;
	var v = parts[3u * pi + 1u].xyz;
	let v1 = velAt(rVAL(), old);
	let mid = old + 0.5 * P.dt * v1;
	let v2 = velAt(rVAL(), mid);
	var p = old + P.dt * v2;
	let hi = P.lo + vec3<f32>(f32(P.nx), f32(P.ny), f32(P.nz)) * P.h;
	if p.x < P.lo.x + P.eps {
		p.x = P.lo.x + P.eps;
		v.x = max(v.x, 0.0);
	} else if p.x > hi.x - P.eps {
		p.x = hi.x - P.eps;
		v.x = min(v.x, 0.0);
	}
	if p.y < P.lo.y + P.eps {
		p.y = P.lo.y + P.eps;
		v.y = max(v.y, 0.0);
	} else if p.y > hi.y - P.eps {
		p.y = hi.y - P.eps;
		v.y = min(v.y, 0.0);
	}
	if p.z < P.lo.z + P.eps {
		p.z = P.lo.z + P.eps;
		v.z = max(v.z, 0.0);
	} else if p.z > hi.z - P.eps {
		p.z = hi.z - P.eps;
		v.z = min(v.z, 0.0);
	}
	parts[3u * pi] = vec4<f32>(p, 0.0);
	parts[3u * pi + 1u] = vec4<f32>(v, 0.0);
	parts[3u * pi + 2u] = vec4<f32>(old, 0.0);
	if P.hasObs != 0u && sampleNode(0u, p) < P.h {
		let slot = atomicAdd(&list[0], 1u);
		atomicStore(&list[1u + slot], pi);
	}
}

@compute @workgroup_size(64)
fn lq_gather(@builtin(global_invocation_id) gid: vec3<u32>) {
	let k = gid.x + gid.y * ROW64;
	if k >= P.nfix {
		return;
	}
	let pi = atomicLoad(&list[1u + k]);
	fix[3u * k] = parts[3u * pi];
	fix[3u * k + 1u] = parts[3u * pi + 1u];
	fix[3u * k + 2u] = parts[3u * pi + 2u];
}

@compute @workgroup_size(64)
fn lq_scatter(@builtin(global_invocation_id) gid: vec3<u32>) {
	let k = gid.x + gid.y * ROW64;
	if k >= P.nfix {
		return;
	}
	let pi = atomicLoad(&list[1u + k]);
	parts[3u * pi] = fix[3u * k];
	parts[3u * pi + 1u] = fix[3u * k + 1u];
}

// inflow_drive sets the velocity of every particle inside an inflow to the flow's, as emitInflows does.
@compute @workgroup_size(64)
fn lq_inflow_drive(@builtin(global_invocation_id) gid: vec3<u32>) {
	let pi = gid.x + gid.y * ROW64;
	if pi >= P.np {
		return;
	}
	let p = parts[3u * pi].xyz;
	for (var f = 0u; f < P.ninf; f = f + 1u) {
		if sampleNode(P.hasObs + f, p) < 0.0 {
			parts[3u * pi + 1u] = vec4<f32>(P.inflowVel, 0.0);
			return;
		}
	}
}

@compute @workgroup_size(256)
fn lq_speed(@builtin(global_invocation_id) gid: vec3<u32>, @builtin(workgroup_id) wid: vec3<u32>, @builtin(local_invocation_index) lid: u32) {
	let pi = gid.x + gid.y * ROW256;
	var m = 0.0;
	if pi < P.np {
		m = length(parts[3u * pi + 1u].xyz);
	}
	shA[lid] = 0.0;
	shB[lid] = m;
	{{reduce}}
	{{partials 1u 2u}}
}

@compute @workgroup_size(256)
fn lq_reduce_speed(@builtin(local_invocation_index) lid: u32) {
	{{slots 1u 2u P.np}}
	if lid == 0u {
		scal[VMAX] = shB[0];
	}
}
`

// liquidGPUReduce, liquidGPUPartials and liquidGPUSlots are the workgroup reductions liquidGPUWGSL's {{reduce}}, {{partials a b}} and {{slots a b n}} expand to inside each entry point: NSGo's WGSL compiler accepts workgroupBarrier and var<workgroup> only in the body of a @compute entry point, not in the functions it calls (internal/shader/wgsl/pipeline.go:1339).
const (
	liquidGPUReduce = `workgroupBarrier();
	for (var s = 128u; s > 0u; s = s >> 1u) {
		if lid < s {
			shA[lid] = shA[lid] + shA[lid + s];
			shB[lid] = max(shB[lid], shB[lid + s]);
		}
		workgroupBarrier();
	}`
	liquidGPUPartials = `if lid == 0u && wid.x + wid.y * 1024u < P.npart {
		pcg[pPART($1) + wid.x + wid.y * 1024u] = shA[0];
		pcg[pPART($2) + wid.x + wid.y * 1024u] = shB[0];
	}`
	liquidGPUSlots = `var acc_s = 0.0;
	var acc_m = 0.0;
	for (var k = lid; k < min(($3 + 255u) / 256u, P.npart); k = k + 256u) {
		acc_s = acc_s + pcg[pPART($1) + k];
		acc_m = max(acc_m, pcg[pPART($2) + k]);
	}
	shA[lid] = acc_s;
	shB[lid] = acc_m;
	` + liquidGPUReduce
)

// liquidGPUSource is liquidGPUWGSL with its reductions expanded.
func liquidGPUSource() string {
	src := strings.ReplaceAll(liquidGPUWGSL, "{{reduce}}", liquidGPUReduce)
	src = regexp.MustCompile(`\{\{partials (\w+) (\w+)\}\}`).ReplaceAllString(src, liquidGPUPartials)
	return regexp.MustCompile(`\{\{slots (\w+) (\w+) ([\w.]+)\}\}`).ReplaceAllString(src, liquidGPUSlots)
}
