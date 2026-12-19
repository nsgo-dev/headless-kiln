// Kiln toon outline for Godot 4, written by kiln: the inverted hull NSGo Game draws around toon parts, each vertex pushed kiln_outline_width pixels (at the viewport's height) along its projected normal and only back faces drawn. Use it as the next pass of the kiln_toon.gdshader material; it needs smooth normals across hard edges, or the hull splits there.
shader_type spatial;
render_mode unshaded, cull_front, depth_draw_opaque, blend_mix;

uniform vec4 kiln_outline_color : source_color = vec4(0.062745, 0.12549, 0.188235, 1.0);
uniform float kiln_outline_width : hint_range(0.0, 64.0) = 3.5;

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

void vertex() {
	vec4 clip = PROJECTION_MATRIX * (MODELVIEW_MATRIX * vec4(VERTEX, 1.0));
	vec2 clip_n = (PROJECTION_MATRIX * vec4(normalize(MODELVIEW_NORMAL_MATRIX * NORMAL), 0.0)).xy;
	clip.xy += kiln_outline_offset(clip_n, VIEWPORT_SIZE, kiln_outline_width) * clip.w;
	POSITION = clip;
}

void fragment() {
	ALBEDO = kiln_outline_color.rgb;
}
