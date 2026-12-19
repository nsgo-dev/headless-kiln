// Kiln toon shading for Godot 4, written by kiln. It draws NSGo Game's cel shading, as kiln import -look toon previews it, from the shader pack's lookup textures: the band colours from kiln_toon_ramp, the rim from kiln_rim_lut, and a stepped highlight. kiln_toon_outline.gdshader draws the outline as this material's next pass.
// Import toon_ramp.png and rim_lut.png with mipmaps off. Every directional light is banded as the key light; omni and spot lights add their light above the ramp's shadow colour, so they add nothing where they do not reach. Godot adds the environment's ambient light itself.
shader_type spatial;
render_mode blend_mix, depth_draw_opaque, cull_back;

uniform vec4 kiln_base_color : source_color = vec4(0.752941, 0.501961, 0.25098, 1.0);
uniform sampler2D kiln_base_texture : source_color, filter_linear_mipmap, repeat_enable;
uniform sampler2D kiln_toon_ramp : source_color, filter_linear, repeat_disable;
uniform float kiln_bands : hint_range(2.0, 8.0, 1.0) = 4.0;
uniform float kiln_threshold : hint_range(-1.0, 0.999) = 0.2;
uniform float kiln_softness : hint_range(0.0, 1.0) = 0.125;
uniform float kiln_ramp_v : hint_range(0.0, 1.0) = 0.25;
uniform vec4 kiln_specular_color : source_color = vec4(1.0, 0.933333, 0.866667, 1.0);
uniform float kiln_specular_size : hint_range(0.0, 1.0) = 0.375;
uniform float kiln_specular_smoothness : hint_range(0.0, 0.5) = 0.0625;
uniform sampler2D kiln_rim_lut : source_color, filter_linear, repeat_disable;
uniform float kiln_rim_strength : hint_range(0.0, 1.0) = 0.75;
uniform float kiln_alpha_cutoff : hint_range(0.0, 1.0) = 0.5;

// kiln:core begin
// NSGo Game's cel shading (scenemodel's toon fragment stage), with the band colours read from the shader pack's toon_ramp.png instead of mixed from a shadow colour.
float kiln_smoothstep(float e0, float e1, float x) {
	float t = clamp((x - e0) / max(e1 - e0, 0.00001), 0.0, 1.0);
	return t * t * (3.0 - 2.0 * t);
}

// kiln_ramp_u maps an unclamped N·L to the ramp's U, so the first band edge falls at kiln_threshold and the last at N·L 1, as NSGo Game remaps N·L before banding it.
float kiln_ramp_u(float ndl, float bands, float threshold) {
	float n = max(bands, 2.0);
	return clamp(1.0 / n + (ndl - threshold) * ((n - 1.0) / n) / max(1.0 - threshold, 0.001), 0.0, 1.0);
}

// kiln_shadow_step is the share of a light a surface keeps at shadow visibility vis: a smoothstep across half visibility, so partly lit shadow-map texels cut no stripes into a band.
float kiln_shadow_step(float vis, float softness) {
	float w = 0.1 + 0.8 * min(softness, 0.5);
	return kiln_smoothstep(0.5 - w, 0.5 + w, clamp(vis, 0.0, 1.0));
}

// kiln_specular_step is the cel highlight: pow(N·H, 32) stepped at 1 - size and softened by smoothness, nothing where N·L is not positive.
float kiln_specular_step(vec3 n, vec3 l, vec3 v, float size, float smoothness) {
	if (dot(n, l) <= 0.0) { return 0.0; }
	vec3 hs = l + v;
	float hl = length(hs);
	if (hl <= 0.00001) { return 0.0; }
	float x = dot(n, hs / hl);
	if (x <= 0.0) { return 0.0; }
	float raw = pow(x, 32.0);
	float thr = 1.0 - size;
	if (smoothness <= 0.00001) { return raw >= thr ? 1.0 : 0.0; }
	return kiln_smoothstep(thr - smoothness, thr + smoothness, raw);
}

// kiln_outline_offset is the clip-space offset that moves a vertex width pixels along its projected normal clip_n, the same in x and y on a viewport of size viewport; multiply it by the clip position's w.
vec2 kiln_outline_offset(vec2 clip_n, vec2 viewport, float width) {
	float aspect = viewport.x / max(viewport.y, 1.0);
	vec2 screen_n = vec2(clip_n.x * aspect, clip_n.y);
	float len = length(screen_n);
	if (len <= 0.00001) { return vec2(0.0); }
	vec2 dir = screen_n / len;
	return vec2(dir.x / aspect, dir.y) * (width * 2.0 / max(viewport.y, 1.0));
}
// kiln:core end

void fragment() {
	vec4 base = kiln_base_color * texture(kiln_base_texture, UV);
	if (base.a < kiln_alpha_cutoff) {
		discard;
	}
	ALBEDO = base.rgb;
	METALLIC = 0.0;
	ROUGHNESS = 1.0;
	SPECULAR = 0.0;
}

void light() {
	vec3 n = normalize(NORMAL);
	vec3 l = normalize(LIGHT);
	vec3 v = normalize(VIEW);
	float ndl = dot(n, l);
	// Godot passes LIGHT_COLOR times PI, which physically based light functions divide back out.
	vec3 radiance = LIGHT_COLOR / PI;
	float vis = 1.0;
	if (LIGHT_IS_DIRECTIONAL) {
		vis = ATTENUATION;
	} else {
		radiance *= ATTENUATION;
	}
	float s = kiln_shadow_step(vis, kiln_softness);
	float u = min(kiln_ramp_u(ndl, kiln_bands, kiln_threshold), s);
	vec3 ramp = textureLod(kiln_toon_ramp, vec2(u, kiln_ramp_v), 0.0).rgb;
	if (!LIGHT_IS_DIRECTIONAL) {
		ramp = max(ramp - textureLod(kiln_toon_ramp, vec2(0.0, kiln_ramp_v), 0.0).rgb, vec3(0.0));
	}
	DIFFUSE_LIGHT += ramp * radiance;
	SPECULAR_LIGHT += kiln_specular_color.rgb * radiance * (kiln_specular_step(n, l, v, kiln_specular_size, kiln_specular_smoothness) * s);
	if (LIGHT_IS_DIRECTIONAL) {
		vec2 rim_uv = vec2(clamp(dot(n, v), 0.0, 1.0), 1.0 - clamp(ndl, 0.0, 1.0));
		SPECULAR_LIGHT += textureLod(kiln_rim_lut, rim_uv, 0.0).rgb * kiln_rim_strength;
	}
}
