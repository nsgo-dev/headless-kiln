package clitexpack

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// NSGo Game v0.7.0 gives a custom WGSL material only POSITION, NORMAL and TEXCOORD_0 at @location(0) to @location(2) (pkg/render3d/custom_material.go:319, and pkg/scenemodel/normalmap.go:94 keeps COLOR_0 from custom shaders too), so the shader cannot read the bake's TEXCOORD_1 lookup UVs (https://github.com/nsgo-dev/nsgo-game/issues/4247). It finds each vertex's texel from @builtin(vertex_index) instead, which NSGo Game draws as the glTF vertex index of the part (indexed draws with base vertex 0, pkg/render3d/mesh.go:443), so kiln vat -nsgo writes the rest-pose mesh as one primitive in texel order (sceneclothproxy.VATBakeResult.MergedMeshGLB). NSGo Game uploads every params.texture image as RGBA8 without sRGB decoding (pkg/scenemodel/dynamic.go:2209 passes srgb false; pkg/render3d/texture.go:163 converts other images, 16-bit PNGs included, to 8 bits per channel, and :709 takes no float format), so only png8 bundles keep the precision they were baked with. The camera uniform and PBRDrawUniform carry no time (pkg/render3d/camera.go:22), so playback time is the vat_time param, which a game sets each frame. A custom shader gets no scene lights (https://github.com/nsgo-dev/nsgo-game/issues/4242), so the shader lights the surface itself and returns sRGB.

// Files kiln vat -nsgo writes into the bundle's nsgo directory, where the material and mesh take the input's name, as the scene beside vat.json does.
const (
	VATNSGoDir        = "nsgo"
	VATNSGoShaderFile = "kiln_vat.wgsl"
)

// The NSGo Game material's params beyond the textures and vat.json constants: the playback time in seconds, the base colour, the world-space direction towards the shader's one directional light, and the share of light every side gets, 1 for unlit.
const (
	VATNSGoTime     = "vat_time"
	VATNSGoColor    = "vat_color"
	VATNSGoLightDir = "vat_light_dir"
	VATNSGoAmbient  = "vat_ambient"
)

var vatNSGoDefaultLight = [3]float32{0.4, 0.8, 0.45}

const (
	vatNSGoDefaultAmbient = 0.35
	vatNSGoDefaultColor   = "#c8c8c8"
)

// VATNSGoWGSL is kiln_vat.wgsl: the vertex stage plays a soft VAT bundle by vertex index, interpolating between neighbouring frames, and the fragment stage lights it with one directional light.
const VATNSGoWGSL = `// Kiln vertex animation texture player for NSGo Game custom materials, written by kiln vat -nsgo for soft bundles.
// NSGo Game gives a custom shader no TEXCOORD_1, so vertex i of the mesh (the bundle's nsgo/<name>.glb, one primitive in texel order) reads column i % vat_tex_width of row vat_start_row + frame * vat_rows_per_frame + i / vat_tex_width. vat_pos holds positions remapped into vat_bounds_min..vat_bounds_max (added to POSITION when vat_delta is 1) and vat_norm normals as rgb * 2 - 1, both png8 read as linear data with textureLoad.
// vat_time is the playback time in seconds, which the game sets each frame since custom shaders get no clock (https://github.com/nsgo-dev/nsgo-game/issues/4130): frame = vat_time * vat_fps, wrapped when vat_loop is 1 and held at the last frame otherwise, blending linearly between neighbouring frames. vat_start_row, vat_frame_count, vat_fps and vat_loop select one clip from vat.json's clips table.
// NSGo Game gives a custom shader neither its scene lights nor tone mapping (https://github.com/nsgo-dev/nsgo-game/issues/4242), so fs_main lights vat_color with one directional light towards vat_light_dir (world space) over vat_ambient, the share of light every side gets (1 draws vat_color unlit), and returns sRGB.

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

// kiln_vat_frame wraps or clamps frame f into the clip.
fn kiln_vat_frame(f: f32) -> f32 {
	let count = max(material.vat_frame_count, 1.0);
	if (material.vat_loop > 0.5) {
		return f - count * floor(f / count);
	}
	return clamp(f, 0.0, count - 1.0);
}

// kiln_vat_texel returns the texel of vertex vi in frame f.
fn kiln_vat_texel(vi: u32, f: f32) -> vec2<i32> {
	let w = max(u32(material.vat_tex_width), 1u);
	let row = u32(material.vat_start_row + f * material.vat_rows_per_frame) + vi / w;
	return vec2<i32>(i32(vi % w), i32(row));
}

@vertex
fn vs_main(in: VertexIn, @builtin(vertex_index) vi: u32) -> VertexOut {
	let f = material.vat_time * material.vat_fps;
	let f0 = floor(f);
	let a = f - f0;
	let t0 = kiln_vat_texel(vi, kiln_vat_frame(f0));
	let t1 = kiln_vat_texel(vi, kiln_vat_frame(f0 + 1.0));
	let span = material.vat_bounds_max - material.vat_bounds_min;
	var p = material.vat_bounds_min + mix(textureLoad(vat_pos, t0, 0).rgb, textureLoad(vat_pos, t1, 0).rgb, a) * span;
	if (material.vat_delta > 0.5) {
		p = p + in.pos;
	}
	let n = mix(textureLoad(vat_norm, t0, 0).rgb, textureLoad(vat_norm, t1, 0).rgb, a) * 2.0 - 1.0;
	var out: VertexOut;
	out.clip = camera.view_proj * (pbr_draw.model * vec4<f32>(p, 1.0));
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(n, 0.0)).xyz;
	out.uv = in.uv;
	return out;
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let n = normalize(in.world_normal);
	let l = normalize(material.vat_light_dir);
	let shade = mix(max(dot(n, l), 0.0), 1.0, clamp(material.vat_ambient, 0.0, 1.0));
	return vec4<f32>(kiln_linear_to_srgb(kiln_srgb_to_linear(material.vat_color.rgb) * shade), 1.0);
}
`

// VATNSGo lists the files kiln vat -nsgo wrote.
type VATNSGo struct {
	Shader   string `json:"shader"`
	Material string `json:"material"`
	Mesh     string `json:"mesh"`
	Scene    string `json:"scene"`
}

// writeVATNSGo writes the NSGo Game shader, material and merged mesh of a soft png8 bundle in outDir into its nsgo directory and the scene drawing them into outDir, where kiln render finds its files when outDir is the project root, naming files by their slash-separated paths from the project root, the nearest directory at or above outDir holding game.yaml, else outDir. The material starts at playback time t.
func writeVATNSGo(outDir, stem string, res *sceneclothproxy.VATBakeResult, t float64) (*VATNSGo, error) {
	root, err := climesh.NSGoProjectRoot(outDir)
	if err != nil {
		return nil, err
	}
	abs, err := filepath.Abs(outDir)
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
	m := res.Metadata
	names := map[string]string{
		"shader":   filepath.Join(VATNSGoDir, VATNSGoShaderFile),
		"material": filepath.Join(VATNSGoDir, stem+".material.yaml"),
		"mesh":     filepath.Join(VATNSGoDir, stem+".glb"),
		"scene":    stem + ".scene.yaml",
		"pos":      m.PosTexture,
		"norm":     m.NormTexture,
	}
	refs := map[string]string{}
	for k, name := range names {
		if refs[k], err = rel(name); err != nil {
			return nil, err
		}
	}
	material, err := VATNSGoMaterial(stem, refs["shader"], refs["pos"], refs["norm"], m, t)
	if err != nil {
		return nil, err
	}
	scene, err := vatNSGoScene(stem, refs["mesh"], refs["material"], res)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Join(outDir, VATNSGoDir), 0o755); err != nil {
		return nil, err
	}
	for _, f := range []struct {
		name string
		data []byte
	}{{names["shader"], []byte(VATNSGoWGSL)}, {names["material"], material}, {names["mesh"], res.MergedMeshGLB}, {names["scene"], scene}} {
		if err := mediaexr.WriteFile(filepath.Join(outDir, f.name), f.data); err != nil {
			return nil, err
		}
	}
	return &VATNSGo{
		Shader:   filepath.Join(outDir, names["shader"]),
		Material: filepath.Join(outDir, names["material"]),
		Mesh:     filepath.Join(outDir, names["mesh"]),
		Scene:    filepath.Join(outDir, names["scene"]),
	}, nil
}

// VATNSGoMaterial returns the NSGo Game material file (pkg/resource/material.go of v0.7.0) playing the first clip of bundle m through shader at time t, with its position and normal textures and vat.json's constants as params. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func VATNSGoMaterial(name, shader, pos, norm string, m sceneclothproxy.VATMetadata, t float64) ([]byte, error) {
	if len(m.Clips) == 0 {
		return nil, fmt.Errorf("vat: NSGo Game material %s: the bundle has no clips", name)
	}
	c := m.Clips[0]
	flag := func(b bool) float32 {
		if b {
			return 1
		}
		return 0
	}
	vec := func(v [3]float64) [3]float32 { return [3]float32{float32(v[0]), float32(v[1]), float32(v[2])} }
	repeat := false
	mat := &resource.Material{
		Header: resource.NewHeader(resource.KindMaterial),
		Name:   name + " VAT",
		Shader: shader,
		Filter: "nearest",
		Repeat: &repeat,
		Params: resource.ShaderParams{
			Textures: map[string]resource.ShaderTexture{"vat_pos": {Path: pos}, "vat_norm": {Path: norm}},
			Colors:   map[string]string{VATNSGoColor: vatNSGoDefaultColor},
			Vec3: map[string][3]float32{
				"vat_bounds_min": vec(m.BoundsMin),
				"vat_bounds_max": vec(m.BoundsMax),
				VATNSGoLightDir:  vatNSGoDefaultLight,
			},
			Scalars: map[string]float32{
				VATNSGoTime:          float32(t),
				VATNSGoAmbient:       vatNSGoDefaultAmbient,
				"vat_fps":            float32(c.FPS),
				"vat_frame_count":    float32(c.FrameCount),
				"vat_start_row":      float32(c.StartRow),
				"vat_loop":           flag(c.Loop),
				"vat_rows_per_frame": float32(m.RowsPerFrame),
				"vat_tex_width":      float32(m.TexWidth),
				"vat_delta":          flag(m.DeltaMode),
			},
		},
	}
	data, err := resource.Encode(mat)
	if err != nil {
		return nil, fmt.Errorf("vat: NSGo Game material %s: %w", name, err)
	}
	if _, err := resource.ParseAs[*resource.Material](data); err != nil {
		return nil, fmt.Errorf("vat: the written NSGo Game material %s does not load: %w", name, err)
	}
	return data, nil
}

// vatNSGoScene returns the NSGo Game scene drawing mesh with material, framed by a camera looking at the bounds' centre. The shader moves the vertices away from the rest-pose bounds NSGo Game culls with, and its shadow pass would draw the rest pose, so the object casts no shadow and grows its cull bounds until they hold every frame (https://github.com/nsgo-dev/nsgo-game/issues/4247).
func vatNSGoScene(name, mesh, material string, res *sceneclothproxy.VATBakeResult) ([]byte, error) {
	m := res.Metadata
	lo, hi := m.BoundsMin, m.BoundsMax
	if m.DeltaMode {
		for k := range 3 {
			lo[k], hi[k] = res.RestBoundsMin[k]+m.BoundsMin[k], res.RestBoundsMax[k]+m.BoundsMax[k]
		}
	}
	margin, radius := 0.0, 0.0
	var center [3]float64
	for k := range 3 {
		margin = max(margin, res.RestBoundsMin[k]-lo[k], hi[k]-res.RestBoundsMax[k])
		lo[k], hi[k] = min(lo[k], res.RestBoundsMin[k]), max(hi[k], res.RestBoundsMax[k])
		center[k] = (lo[k] + hi[k]) / 2
		radius += (hi[k] - lo[k]) * (hi[k] - lo[k]) / 4
	}
	radius = max(math.Sqrt(radius), 1e-3)
	const fov = 40
	dist := 1.1 * radius / math.Sin(fov/2*math.Pi/180)
	fovV := float32(fov)
	// The camera looks at the centre from 30 degrees to the right and 15 degrees above, so the shader's light shows two sides.
	az, el := 30*math.Pi/180, 15*math.Pi/180
	eye := [3]float64{center[0] + dist*math.Cos(el)*math.Sin(az), center[1] + dist*math.Sin(el), center[2] + dist*math.Cos(el)*math.Cos(az)}
	doc := &sceneformat.SceneDoc{Version: 4, Name: name + " VAT", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{
		{ID: "camera", X: float32(eye[0]), Y: float32(eye[1]), PosZ: float32(eye[2]), RotX: float32(-el), RotY: float32(az), Camera: &sceneformat.Camera3DDoc{FOV: &fovV, Current: true}},
		{ID: "vat", Model: mesh, Material: material, CastShadow: sceneformat.CastShadowOff, ExtraCullMargin: float32(margin)},
	}}}}
	data, err := sceneformat.Encode(doc)
	if err != nil {
		return nil, fmt.Errorf("vat: NSGo Game scene: %w", err)
	}
	if _, err := sceneformat.ParseWith(data, sceneformat.ParseOptions{File: name + ".scene.yaml"}); err != nil {
		return nil, fmt.Errorf("vat: the written NSGo Game scene does not load: %w", err)
	}
	return data, nil
}
