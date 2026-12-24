package clitexpack

// vatNSGoPrelude declares what every kiln vat -nsgo shader shares beyond NSGo Game's scene include: the draw uniform and the vertex stage's outputs.
const vatNSGoPrelude = `
struct PBRDrawUniform {
	model: mat4x4<f32>,
	normal_matrix: mat4x4<f32>,
	base_color: vec4<f32>,
	pbr_params: vec4<f32>,
	emissive: vec4<f32>,
	visibility: vec4<u32>,
}

@group(2) @binding(0) var<uniform> pbr_draw: PBRDrawUniform;

struct VertexOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) world_pos: vec3<f32>,
	@location(1) world_normal: vec3<f32>,
}

struct KilnVATPose {
	pos: vec3<f32>,
	normal: vec3<f32>,
}

// kiln_vat_frame wraps or clamps frame f into the clip.
fn kiln_vat_frame(f: f32) -> f32 {
	let count = max(material.vat_frame_count, 1.0);
	if (material.vat_loop > 0.5) {
		return f - count * floor(f / count);
	}
	return clamp(f, 0.0, count - 1.0);
}
`

// vatNSGoStages are the entry points of the rigid and bones shaders, which pose each vertex with their kiln_vat_pose.
const vatNSGoStages = `
@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	let pose = kiln_vat_pose(in);
	let world = pbr_draw.model * vec4<f32>(pose.pos, 1.0);
	var out: VertexOut;
	out.clip = camera.view_proj * world;
	out.world_pos = world.xyz;
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(pose.normal, 0.0)).xyz;
	return out;
}

@vertex
fn vs_shadow(in: VertexIn) -> @builtin(position) vec4<f32> {
	return camera.view_proj * (pbr_draw.model * vec4<f32>(kiln_vat_pose(in).pos, 1.0));
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let base = scene_srgb_to_linear(material.vat_color.rgb);
	let rgb = scene_light_pbr(in.world_pos, normalize(in.world_normal), base, 0.0, 1.0, in.clip, pbr_draw.visibility);
	return scene_output(rgb);
}
`

// vatNSGoTimeDoc explains the playhead, which every kiln vat -nsgo shader shares.
const vatNSGoTimeDoc = `// The clip plays at frame.time, the scene time, plus vat_time: frame = (frame.time + vat_time) * vat_fps, wrapped when vat_loop is 1 and held at the last frame otherwise, blending linearly between neighbouring frames. vat_start_row, vat_frame_count, vat_fps and vat_loop select one clip from vat.json's clips table; an object's shaderParams can set them per object.
// fs_main lights vat_color with the scene's lights, shadows and fog, and vs_shadow draws the animated shape into shadow maps.
`

// VATNSGoRigidWGSL is kiln_vat_rigid.wgsl: the vertex stage moves each vertex with its piece, blending the piece's pivot linearly and its rotation by normalized lerp between neighbouring frames, vs_shadow casts the same shape's shadow, and the fragment stage lights it with the scene.
const VATNSGoRigidWGSL = `// Kiln vertex animation texture player for NSGo Game custom materials, written by kiln vat -nsgo for rigid bundles.
// The mesh (the bundle's nsgo/<name>.glb, the rest pose as one primitive) carries each vertex's piece in its _VAT_PIECE attribute, the material's one vertex input: the piece's rest pivot in xyz and its index in w. Piece i reads column i % vat_tex_width of row vat_start_row + frame * vat_rows_per_frame + i / vat_tex_width. vat_pos holds where the pivot is, remapped into vat_bounds_min..vat_bounds_max, and vat_rot the piece's turn from its rest pose as a quaternion (x, y, z, w) = rgba * 2 - 1, both png8 or png16 read as linear data with textureLoad.
` + vatNSGoTimeDoc + vatNSGoPrelude + `
struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
	@location(3) piece: vec4<f32>,
}

// kiln_vat_texel returns the texel of piece i in frame f.
fn kiln_vat_texel(i: u32, f: f32) -> vec2<i32> {
	let w = max(u32(material.vat_tex_width), 1u);
	let row = u32(material.vat_start_row + f * material.vat_rows_per_frame) + i / w;
	return vec2<i32>(i32(i % w), i32(row));
}

// kiln_vat_rotate turns v by the unit quaternion q.
fn kiln_vat_rotate(q: vec4<f32>, v: vec3<f32>) -> vec3<f32> {
	return v + 2.0 * cross(q.xyz, cross(q.xyz, v) + q.w * v);
}

// kiln_vat_pose returns the vertex's object-space position and normal at the current time.
fn kiln_vat_pose(in: VertexIn) -> KilnVATPose {
	let f = (frame.time + material.vat_time) * material.vat_fps;
	let f0 = floor(f);
	let a = f - f0;
	let piece = u32(in.piece.w + 0.5);
	let t0 = kiln_vat_texel(piece, kiln_vat_frame(f0));
	let t1 = kiln_vat_texel(piece, kiln_vat_frame(f0 + 1.0));
	let span = material.vat_bounds_max - material.vat_bounds_min;
	let pivot = material.vat_bounds_min + mix(textureLoad(vat_pos, t0, 0).rgb, textureLoad(vat_pos, t1, 0).rgb, a) * span;
	let q0 = textureLoad(vat_rot, t0, 0) * 2.0 - 1.0;
	var q1 = textureLoad(vat_rot, t1, 0) * 2.0 - 1.0;
	// Neighbouring frames share a hemisphere, except where a looping clip wraps from its last frame to its first.
	if (dot(q0, q1) < 0.0) {
		q1 = -q1;
	}
	let q = normalize(mix(q0, q1, a));
	var out: KilnVATPose;
	out.pos = pivot + kiln_vat_rotate(q, in.pos - in.piece.xyz);
	out.normal = kiln_vat_rotate(q, in.normal);
	return out;
}
` + vatNSGoStages

// VATNSGoBonesWGSL is kiln_vat_bones.wgsl: the vertex stage skins each vertex with up to four bone matrices, each blended linearly between neighbouring frames, vs_shadow casts the same shape's shadow, and the fragment stage lights it with the scene.
const VATNSGoBonesWGSL = `// Kiln vertex animation texture player for NSGo Game custom materials, written by kiln vat -nsgo for bones bundles.
// The mesh (the bundle's nsgo/<name>.glb, the bind-space mesh as one primitive) carries each vertex's four bone indices in its _VAT_JOINTS attribute and their weights, summing to 1, in _VAT_WEIGHTS, the material's two vertex inputs. With bones_per_row = vat_tex_width / 3, row r = 0, 1, 2 of bone b's world-space skinning matrix sits at column 3 * (b % bones_per_row) + r of row vat_start_row + frame * vat_rows_per_frame + b / bones_per_row. vat_bones is png16 read as linear data with textureLoad: a texel's rgb is the row's first three entries, (rgb * 2 - 1) * vat_bone_scale, and its alpha the row's translation, remapped into vat_bone_translation_min..vat_bone_translation_max (x for row 0, y for row 1, z for row 2).
` + vatNSGoTimeDoc + vatNSGoPrelude + `
struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
	@location(3) joints: vec4<f32>,
	@location(4) weights: vec4<f32>,
}

struct KilnVATBone {
	r0: vec4<f32>,
	r1: vec4<f32>,
	r2: vec4<f32>,
}

// kiln_vat_decode turns texel t of a matrix row whose translation lies in lo..hi back into the row.
fn kiln_vat_decode(t: vec4<f32>, lo: f32, hi: f32) -> vec4<f32> {
	return vec4<f32>((t.rgb * 2.0 - 1.0) * material.vat_bone_scale, lo + t.a * (hi - lo));
}

// kiln_vat_bone_at returns bone b's matrix rows in frame f.
fn kiln_vat_bone_at(b: u32, f: f32) -> KilnVATBone {
	let per_row = max(u32(material.vat_tex_width) / 3u, 1u);
	let x = i32(3u * (b % per_row));
	let y = i32(u32(material.vat_start_row + f * material.vat_rows_per_frame) + b / per_row);
	let lo = material.vat_bone_translation_min;
	let hi = material.vat_bone_translation_max;
	var out: KilnVATBone;
	out.r0 = kiln_vat_decode(textureLoad(vat_bones, vec2<i32>(x, y), 0), lo.x, hi.x);
	out.r1 = kiln_vat_decode(textureLoad(vat_bones, vec2<i32>(x + 1, y), 0), lo.y, hi.y);
	out.r2 = kiln_vat_decode(textureLoad(vat_bones, vec2<i32>(x + 2, y), 0), lo.z, hi.z);
	return out;
}

// kiln_vat_bone returns bone j's matrix rows blended a of the way from frame f0 to frame f1.
fn kiln_vat_bone(j: f32, f0: f32, f1: f32, a: f32) -> KilnVATBone {
	let b = u32(j + 0.5);
	let m0 = kiln_vat_bone_at(b, f0);
	let m1 = kiln_vat_bone_at(b, f1);
	var out: KilnVATBone;
	out.r0 = mix(m0.r0, m1.r0, a);
	out.r1 = mix(m0.r1, m1.r1, a);
	out.r2 = mix(m0.r2, m1.r2, a);
	return out;
}

// kiln_vat_apply multiplies v by the 3x4 matrix m.
fn kiln_vat_apply(m: KilnVATBone, v: vec4<f32>) -> vec3<f32> {
	return vec3<f32>(dot(m.r0, v), dot(m.r1, v), dot(m.r2, v));
}

// kiln_vat_pose returns the vertex's position and normal at the current time, skinned into world space.
fn kiln_vat_pose(in: VertexIn) -> KilnVATPose {
	let f = (frame.time + material.vat_time) * material.vat_fps;
	let f0 = floor(f);
	let a = f - f0;
	let fa = kiln_vat_frame(f0);
	let fb = kiln_vat_frame(f0 + 1.0);
	let p = vec4<f32>(in.pos, 1.0);
	let n = vec4<f32>(in.normal, 0.0);
	var out: KilnVATPose;
	out.pos = vec3<f32>(0.0);
	out.normal = vec3<f32>(0.0);
	if (in.weights.x > 0.0) {
		let m = kiln_vat_bone(in.joints.x, fa, fb, a);
		out.pos = out.pos + in.weights.x * kiln_vat_apply(m, p);
		out.normal = out.normal + in.weights.x * kiln_vat_apply(m, n);
	}
	if (in.weights.y > 0.0) {
		let m = kiln_vat_bone(in.joints.y, fa, fb, a);
		out.pos = out.pos + in.weights.y * kiln_vat_apply(m, p);
		out.normal = out.normal + in.weights.y * kiln_vat_apply(m, n);
	}
	if (in.weights.z > 0.0) {
		let m = kiln_vat_bone(in.joints.z, fa, fb, a);
		out.pos = out.pos + in.weights.z * kiln_vat_apply(m, p);
		out.normal = out.normal + in.weights.z * kiln_vat_apply(m, n);
	}
	if (in.weights.w > 0.0) {
		let m = kiln_vat_bone(in.joints.w, fa, fb, a);
		out.pos = out.pos + in.weights.w * kiln_vat_apply(m, p);
		out.normal = out.normal + in.weights.w * kiln_vat_apply(m, n);
	}
	return out;
}
` + vatNSGoStages
