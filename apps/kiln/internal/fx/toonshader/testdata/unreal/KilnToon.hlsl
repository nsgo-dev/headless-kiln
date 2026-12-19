// Kiln toon shading, the Custom expression that build_kiln_toon in kiln_toon.py makes the Emissive Color of M_KilnToon, an Unlit material. Inputs: kiln_base_texture, kiln_toon_ramp, kiln_rim_lut (Texture Object), kiln_uv (float2), kiln_normal and kiln_camera_vector (world space float3), kiln_base_color, kiln_specular_color, kiln_light_direction, kiln_light_color and kiln_ambient_color (vectors) and the kiln_* scalars. Output: float3.
// kiln:core begin
// NSGo Game's cel shading (scenemodel's toon fragment stage), with the band colours read from the shader pack's toon_ramp.png instead of mixed from a shadow colour. The functions are members of a struct so that Unreal's Custom expressions, whose code is a function body, can declare them.
struct KilnToonShade
{
	float smooth_step(float e0, float e1, float x)
	{
		float t = saturate((x - e0) / max(e1 - e0, 0.00001));
		return t * t * (3.0 - 2.0 * t);
	}

	// ramp_u maps an unclamped N·L to the ramp's U, so the first band edge falls at threshold and the last at N·L 1, as NSGo Game remaps N·L before banding it.
	float ramp_u(float ndl, float bands, float threshold)
	{
		float n = max(bands, 2.0);
		return saturate(1.0 / n + (ndl - threshold) * ((n - 1.0) / n) / max(1.0 - threshold, 0.001));
	}

	// shadow_step is the share of a light a surface keeps at shadow visibility vis: a smoothstep across half visibility, so partly lit shadow-map texels cut no stripes into a band.
	float shadow_step(float vis, float softness)
	{
		float w = 0.1 + 0.8 * min(softness, 0.5);
		return smooth_step(0.5 - w, 0.5 + w, saturate(vis));
	}

	// specular_step is the cel highlight: pow(N·H, 32) stepped at 1 - size and softened by smoothness, nothing where N·L is not positive.
	float specular_step(float3 n, float3 l, float3 v, float size, float smoothness)
	{
		if (dot(n, l) <= 0.0)
		{
			return 0.0;
		}
		float3 hs = l + v;
		float hl = length(hs);
		if (hl <= 0.00001)
		{
			return 0.0;
		}
		float x = dot(n, hs / hl);
		if (x <= 0.0)
		{
			return 0.0;
		}
		float raw = pow(x, 32.0);
		float thr = 1.0 - size;
		if (smoothness <= 0.00001)
		{
			return raw >= thr ? 1.0 : 0.0;
		}
		return smooth_step(thr - smoothness, thr + smoothness, raw);
	}

	// outline_offset is the clip-space offset that moves a vertex width pixels along its projected normal clipN, the same in x and y on a viewport of size viewport; multiply it by the clip position's w.
	float2 outline_offset(float2 clipN, float2 viewport, float width)
	{
		float aspect = viewport.x / max(viewport.y, 1.0);
		float2 screenN = float2(clipN.x * aspect, clipN.y);
		float len = length(screenN);
		if (len <= 0.00001)
		{
			return float2(0.0, 0.0);
		}
		float2 dir = screenN / len;
		return float2(dir.x / aspect, dir.y) * (width * 2.0 / max(viewport.y, 1.0));
	}
};
// kiln:core end

KilnToonShade k;
float3 base = kiln_base_color.rgb * kiln_base_texture.Sample(kiln_base_textureSampler, kiln_uv).rgb;
float3 n = normalize(kiln_normal);
float3 v = normalize(kiln_camera_vector);
float3 l = normalize(kiln_light_direction.xyz);
float ndl = dot(n, l);
// An Unlit material sees no shadow map, so the key light reaches every surface facing it.
float s = k.shadow_step(1.0, kiln_softness);
float u = min(k.ramp_u(ndl, kiln_bands, kiln_threshold), s);
float3 ramp = kiln_toon_ramp.SampleLevel(kiln_toon_rampSampler, float2(u, kiln_ramp_v), 0.0).rgb;
float3 radiance = kiln_light_color.rgb;
float3 color = kiln_ambient_color.rgb * base + base * ramp * radiance;
color += kiln_specular_color.rgb * radiance * (k.specular_step(n, l, v, kiln_specular_size, kiln_specular_smoothness) * s);
float2 rimUV = float2(saturate(dot(n, v)), 1.0 - saturate(ndl));
color += kiln_rim_lut.SampleLevel(kiln_rim_lutSampler, rimUV, 0.0).rgb * kiln_rim_strength;
return color;
