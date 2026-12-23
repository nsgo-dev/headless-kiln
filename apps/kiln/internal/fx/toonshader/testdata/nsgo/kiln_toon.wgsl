// Kiln toon shading for NSGo Game custom materials, written by kiln shader -type pack -engine nsgo. It draws the shader pack in one of three styles that kiln_style selects: 0 is NSGo Game's cel shading with the band colours read from kiln_toon_ramp, a stepped highlight and the rim from kiln_rim_lut, as the Godot, Unity and Unreal shaders draw it; 1 is a MatCap, kiln_matcap read at the view-space normal; 2 is hatching, the four tones of the Tonal Art Map kiln_tam (R lightest to A darkest, ink 0 on paper 1) blended by how much light reaches the surface, tiled kiln_hatch_tiling times across the UVs.
// NSGo Game gives a custom shader neither its scene lights nor tone mapping and writes the returned colour to the target as it is (https://github.com/nsgo-dev/nsgo-game/issues/4242), so the shader lights the surface with one directional light towards kiln_light_direction (world space) of colour kiln_light_color over kiln_ambient_color, without shadows, and returns sRGB. NSGo Game uploads colour params as their sRGB components and textures without sRGB decoding, so the shader decodes the colours, the base texture, the ramp, the rim LUT and the MatCap itself, and reads the TAM as stored. A custom material draws one pass, so there is no outline; kiln material -engine nsgo -toon writes NSGo Game's built-in toon material, which draws one.

struct PBRDrawUniform {
	model: mat4x4<f32>,
	normal_matrix: mat4x4<f32>,
	base_color: vec4<f32>,
	pbr_params: vec4<f32>,
	emissive: vec4<f32>,
	visibility: vec4<u32>,
}

@group(2) @binding(0) var<uniform> pbr_draw: PBRDrawUniform;

struct VertexIn {
	@location(0) pos: vec3<f32>,
	@location(1) normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

struct VertexOut {
	@builtin(position) clip: vec4<f32>,
	@location(0) world_pos: vec3<f32>,
	@location(1) world_normal: vec3<f32>,
	@location(2) uv: vec2<f32>,
}

fn kiln_srgb_to_linear_channel(c: f32) -> f32 {
	let x = clamp(c, 0.0, 1.0);
	if (x <= 0.04045) {
		return x / 12.92;
	}
	return pow((x + 0.055) / 1.055, 2.4);
}

fn kiln_srgb_to_linear(c: vec3<f32>) -> vec3<f32> {
	return vec3<f32>(kiln_srgb_to_linear_channel(c.x), kiln_srgb_to_linear_channel(c.y), kiln_srgb_to_linear_channel(c.z));
}

fn kiln_linear_to_srgb_channel(c: f32) -> f32 {
	let x = clamp(c, 0.0, 1.0);
	if (x <= 0.0031308) {
		return 12.92 * x;
	}
	return 1.055 * pow(x, 1.0 / 2.4) - 0.055;
}

fn kiln_linear_to_srgb(c: vec3<f32>) -> vec3<f32> {
	return vec3<f32>(kiln_linear_to_srgb_channel(c.x), kiln_linear_to_srgb_channel(c.y), kiln_linear_to_srgb_channel(c.z));
}

fn kiln_luminance(c: vec3<f32>) -> f32 {
	return dot(c, vec3<f32>(0.2126, 0.7152, 0.0722));
}

fn kiln_smoothstep(e0: f32, e1: f32, x: f32) -> f32 {
	let t = clamp((x - e0) / max(e1 - e0, 0.00001), 0.0, 1.0);
	return t * t * (3.0 - 2.0 * t);
}

// kiln_ramp_u maps an unclamped N·L to the ramp's U, so the first band edge falls at threshold and the last at N·L 1, as NSGo Game remaps N·L before banding it.
fn kiln_ramp_u(ndl: f32, bands: f32, threshold: f32) -> f32 {
	let n = max(bands, 2.0);
	return clamp(1.0 / n + (ndl - threshold) * ((n - 1.0) / n) / max(1.0 - threshold, 0.001), 0.0, 1.0);
}

// kiln_shadow_step is the share of a light a surface keeps at shadow visibility vis: a smoothstep across half visibility, so partly lit shadow-map texels cut no stripes into a band.
fn kiln_shadow_step(vis: f32, softness: f32) -> f32 {
	let w = 0.1 + 0.8 * min(softness, 0.5);
	return kiln_smoothstep(0.5 - w, 0.5 + w, clamp(vis, 0.0, 1.0));
}

// kiln_specular_step is the cel highlight: pow(N·H, 32) stepped at 1 - size and softened by smoothness, nothing where N·L is not positive.
fn kiln_specular_step(n: vec3<f32>, l: vec3<f32>, v: vec3<f32>, size: f32, smoothness: f32) -> f32 {
	if (dot(n, l) <= 0.0) {
		return 0.0;
	}
	let hs = l + v;
	let hl = length(hs);
	if (hl <= 0.00001) {
		return 0.0;
	}
	let x = dot(n, hs / hl);
	if (x <= 0.0) {
		return 0.0;
	}
	let raw = pow(x, 32.0);
	let thr = 1.0 - size;
	if (smoothness <= 0.00001) {
		return select(0.0, 1.0, raw >= thr);
	}
	return kiln_smoothstep(thr - smoothness, thr + smoothness, raw);
}

// kiln_inset keeps uv half a texel inside a lookup texture of size dims, so the material's repeat, which the TAM needs, does not blend a lookup's two ends.
fn kiln_inset(uv: vec2<f32>, dims: vec2<u32>) -> vec2<f32> {
	let half_texel = vec2<f32>(0.5) / max(vec2<f32>(dims), vec2<f32>(1.0));
	return clamp(uv, half_texel, vec2<f32>(1.0) - half_texel);
}

// kiln_hatch blends the paper (tone 0) and the TAM's four tones (1 to 4) at tone x, so darker light draws denser strokes.
fn kiln_hatch(tam: vec4<f32>, x: f32) -> f32 {
	let w0 = clamp(1.0 - abs(x), 0.0, 1.0);
	let w1 = clamp(1.0 - abs(x - 1.0), 0.0, 1.0);
	let w2 = clamp(1.0 - abs(x - 2.0), 0.0, 1.0);
	let w3 = clamp(1.0 - abs(x - 3.0), 0.0, 1.0);
	let w4 = clamp(1.0 - abs(x - 4.0), 0.0, 1.0);
	return w0 + w1 * tam.r + w2 * tam.g + w3 * tam.b + w4 * tam.a;
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	let world = pbr_draw.model * vec4<f32>(in.pos, 1.0);
	out.clip = camera.view_proj * world;
	out.world_pos = world.xyz;
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(in.normal, 0.0)).xyz;
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let tex = textureSampleLevel(kiln_base_texture, kiln_base_texture_sampler, in.uv, 0.0);
	let tam = textureSampleLevel(kiln_tam, kiln_tam_sampler, in.uv * material.kiln_hatch_tiling, 0.0);
	let alpha = material.kiln_base_color.a * tex.a;
	if (alpha < material.kiln_alpha_cutoff) {
		discard;
	}
	let base = kiln_srgb_to_linear(material.kiln_base_color.rgb) * kiln_srgb_to_linear(tex.rgb);
	let n = normalize(in.world_normal);
	// camera.eye is the eye point of a perspective camera (w 1) and the direction towards the viewer of an orthographic one (w 0).
	var v = normalize(camera.eye.xyz);
	if (camera.eye.w > 0.5) {
		v = normalize(camera.eye.xyz - in.world_pos);
	}
	let l = normalize(material.kiln_light_direction);
	let ndl = dot(n, l);
	let radiance = kiln_srgb_to_linear(material.kiln_light_color.rgb);
	let ambient = kiln_srgb_to_linear(material.kiln_ambient_color.rgb);
	// A custom material sees no shadow map, so the key light reaches every surface facing it.
	let s = kiln_shadow_step(1.0, material.kiln_softness);
	var color = vec3<f32>(0.0);
	if (material.kiln_style < 0.5) {
		let u = min(kiln_ramp_u(ndl, material.kiln_bands, material.kiln_threshold), s);
		let ramp = kiln_srgb_to_linear(textureSampleLevel(kiln_toon_ramp, kiln_toon_ramp_sampler, kiln_inset(vec2<f32>(u, material.kiln_ramp_v), textureDimensions(kiln_toon_ramp, 0)), 0.0).rgb);
		color = ambient * base + base * ramp * radiance;
		color += kiln_srgb_to_linear(material.kiln_specular_color.rgb) * radiance * (kiln_specular_step(n, l, v, material.kiln_specular_size, material.kiln_specular_smoothness) * s);
		let rim_uv = vec2<f32>(clamp(dot(n, v), 0.0, 1.0), 1.0 - clamp(ndl, 0.0, 1.0));
		color += kiln_srgb_to_linear(textureSampleLevel(kiln_rim_lut, kiln_rim_lut_sampler, kiln_inset(rim_uv, textureDimensions(kiln_rim_lut, 0)), 0.0).rgb) * material.kiln_rim_strength;
	} else if (material.kiln_style < 1.5) {
		// The MatCap is a lit sphere seen from the front: its texel at (x, y) in [-1, 1], y up, is the colour of the view-space normal (x, y).
		let vn = normalize((camera.view * vec4<f32>(n, 0.0)).xyz);
		let mc_uv = vec2<f32>(vn.x * 0.5 + 0.5, 0.5 - vn.y * 0.5);
		color = base * kiln_srgb_to_linear(textureSampleLevel(kiln_matcap, kiln_matcap_sampler, kiln_inset(mc_uv, textureDimensions(kiln_matcap, 0)), 0.0).rgb);
	} else {
		let lit = clamp(kiln_luminance(ambient) + max(ndl, 0.0) * s * kiln_luminance(radiance), 0.0, 1.0);
		color = base * kiln_hatch(tam, (1.0 - lit) * 4.0);
	}
	return vec4<f32>(kiln_linear_to_srgb(color), alpha);
}
