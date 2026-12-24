package clitintmask

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// NSGo Game: a material file whose shader names a .wgsl file draws through render3d.CustomMaterial with the camera at @group(0), the params at @group(1) (the uniform block material, then each texture and its <name>_sampler) and the per-draw PBRDrawUniform at @group(2) (pkg/scenemodel/custom_shader.go and docs/public/en/scenemodel.md of v0.7.0). It uploads params.texture images without sRGB decoding (scenemodel dynamic.go:2209 passes srgb false to acquireTexture) and params.color colours as their sRGB components (render3d custom_material.go:745), so the shader decodes the base and the colours itself and reads the mask as it is stored. A material with a shader takes none of the built-in PBR fields. The shader lights the surface itself with one directional light and encodes it to sRGB; NSGo Game's scene include (scene_light_pbr and scene_output, pkg/scenemodel/custom_scene.go:84) could now light it with the scene instead, which this shader does not use yet (https://github.com/nsgo-dev/nsgo-game/issues/4242).

// TintNSGoShaderFile names the WGSL shader the NSGo Game tint materials draw through, in the output's nsgo directory.
const TintNSGoShaderFile = "kiln_tint.wgsl"

// The NSGo Game shader's lighting params: the world-space direction towards its one directional light, and the share of light every side gets, 1 for unlit.
const (
	TintNSGoLightDir = "tint_light_dir"
	TintNSGoAmbient  = "tint_ambient"
)

// tintNSGoDefaultLight is the light direction the materials start with: above, in front and to the right, as a key light.
var tintNSGoDefaultLight = [3]float32{0.4, 0.8, 0.45}

const tintNSGoDefaultAmbient = 0.35

func tintNSGoWGSL() string {
	p := tintRoleParams["nsgo"]
	var b strings.Builder
	fmt.Fprintf(&b, "// Kiln tint mask for NSGo Game custom materials (and other WGSL renderers), written by kiln tintmask: %s multiplied by white blended towards each channel's colour by %s, in linear light, as the Unity, Unreal and Godot snippets compute it.\n", p[0], p[1])
	fmt.Fprintf(&b, "// NSGo Game: each nsgo/<model>_<palette>.material.yaml names this file as its shader, binds %s and %s as texture params and sets %s as #rrggbb colour params. NSGo Game gives a custom shader neither its scene lights nor tone mapping and writes the returned colour to the target as it is, so fs_main lights the surface with one directional light towards %s (world space) over %s, the share of light every side gets (1 draws the tinted base colour unlit), and returns sRGB. Another renderer supplies camera.view_proj, pbr_draw.model and normal_matrix, the material block and the textures with their samplers.\n\n", p[0], p[1], strings.Join(p[2:], ", "), TintNSGoLightDir, TintNSGoAmbient)
	b.WriteString(`struct PBRDrawUniform {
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
	@location(0) world_normal: vec3<f32>,
	@location(1) uv: vec2<f32>,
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

`)
	fmt.Fprintf(&b, `// kiln_tint returns the tinted base colour in linear light from a base sample (sRGB) and a mask sample (stored linear).
fn kiln_tint(base: vec3<f32>, m: vec4<f32>) -> vec3<f32> {
	let s = clamp(m.r + m.g + m.b + m.a, 0.0, 1.0);
	let tint = vec3<f32>(1.0 - s) + m.r * kiln_srgb_to_linear(material.%s.rgb) + m.g * kiln_srgb_to_linear(material.%s.rgb) + m.b * kiln_srgb_to_linear(material.%s.rgb) + m.a * kiln_srgb_to_linear(material.%s.rgb);
	return kiln_srgb_to_linear(base) * tint;
}

@vertex
fn vs_main(in: VertexIn) -> VertexOut {
	var out: VertexOut;
	out.clip = camera.view_proj * (pbr_draw.model * vec4<f32>(in.pos, 1.0));
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(in.normal, 0.0)).xyz;
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let base = textureSample(%s, %s_sampler, in.uv);
	let m = textureSample(%s, %s_sampler, in.uv);
	let n = normalize(in.world_normal);
	let l = normalize(material.%s);
	let shade = mix(max(dot(n, l), 0.0), 1.0, clamp(material.%s, 0.0, 1.0));
	return vec4<f32>(kiln_linear_to_srgb(kiln_tint(base.rgb, m) * shade), base.a);
}
`, p[2], p[3], p[4], p[5], p[0], p[0], p[1], p[1], TintNSGoLightDir, TintNSGoAmbient)
	return b.String()
}

// tintNSGo writes the NSGo Game WGSL shader and one material file per palette into the nsgo directory of out, naming the shader and the textures by their slash-separated paths from the project root, the nearest directory at or above out holding game.yaml, else out.
func tintNSGo(out, stem, maskFile, baseFile string, palettes []tintPreset) ([]tintFile, error) {
	root, err := climesh.NSGoProjectRoot(out)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(out)
	if err != nil {
		return nil, err
	}
	rel := func(name string) (string, error) {
		r, err := filepath.Rel(root, filepath.Join(abs, name))
		if err != nil {
			return "", err
		}
		return filepath.ToSlash(r), nil
	}
	shader, err := rel(filepath.Join("nsgo", TintNSGoShaderFile))
	if err != nil {
		return nil, err
	}
	base, err := rel(baseFile)
	if err != nil {
		return nil, err
	}
	mask, err := rel(maskFile)
	if err != nil {
		return nil, err
	}
	files := []tintFile{{"nsgo/" + TintNSGoShaderFile, tintNSGoWGSL()}}
	for _, pal := range palettes {
		data, err := tintNSGoMaterial(stem+" "+pal.Name, shader, base, mask, pal)
		if err != nil {
			return nil, err
		}
		files = append(files, tintFile{"nsgo/" + stem + "_" + clicore.SanitizeFilePart(pal.Name) + ".material.yaml", string(data)})
	}
	return files, nil
}

// tintNSGoMaterial returns the NSGo Game material file (pkg/resource/material.go of v0.7.0) drawing palette pal through the shader, with the base and mask textures; channels pal leaves out are white, as in tintLinearPalette. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func tintNSGoMaterial(name, shader, base, mask string, pal tintPreset) ([]byte, error) {
	p := tintRoleParams["nsgo"]
	colors := map[string]string{}
	for k, ch := range scenelighting.TintChannelNames {
		c, ok := pal.Colors[ch]
		if !ok {
			c = "#ffffff"
		}
		colors[p[2+k]] = c
	}
	repeat := true
	m := &resource.Material{
		Header: resource.NewHeader(resource.KindMaterial),
		Name:   name,
		Shader: shader,
		Filter: "linearMipmap",
		Repeat: &repeat,
		Params: resource.ShaderParams{
			Textures: map[string]resource.ShaderTexture{p[0]: {Path: base}, p[1]: {Path: mask}},
			Colors:   colors,
			Vec3:     map[string][3]float32{TintNSGoLightDir: tintNSGoDefaultLight},
			Scalars:  map[string]float32{TintNSGoAmbient: tintNSGoDefaultAmbient},
		},
	}
	data, err := resource.Encode(m)
	if err != nil {
		return nil, fmt.Errorf("tintmask: NSGo Game material %s: %w", name, err)
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("tintmask: the written NSGo Game material %s does not load: %w", name, err)
	}
	return data, nil
}
