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

// kiln vat -nsgo writes the bundle's mesh as one primitive (sceneclothproxy.VATBakeResult.MergedMeshGLB). A soft bundle's player finds each vertex's texel from @builtin(vertex_index), which NSGo Game draws as the glTF vertex index of the part (indexed draws with base vertex 0, pkg/render3d/mesh.go:443), so its mesh is in texel order and needs no lookup UVs. A rigid bundle's mesh carries each vertex's piece, and a bones bundle's its bones and weights, as glTF application attributes its material reads through vertexInputs, so NSGo Game skins nothing itself. A png16 bundle's material names its textures in params.texturePrecision, so NSGo Game uploads them as floats and the shader reads every bit they were baked with; EXR bundles hold unremapped values the shaders do not decode. Each shader plays at frame.time, the scene time, plus the vat_time param, lights itself with the scene through scene_light_pbr and scene_output, and casts the shadow of the animated shape through vs_shadow (docs/public/en/scenemodel.md, custom shader materials).

// Files kiln vat -nsgo writes into the bundle's nsgo directory, where the material and mesh take the input's name, as the scene beside vat.json does: the shader of the bundle's mode, and the material and mesh.
const (
	VATNSGoDir             = "nsgo"
	VATNSGoShaderFile      = "kiln_vat.wgsl"
	VATNSGoRigidShaderFile = "kiln_vat_rigid.wgsl"
	VATNSGoBonesShaderFile = "kiln_vat_bones.wgsl"
)

// The NSGo Game material's params beyond the textures and vat.json constants: the playback offset in seconds, added to the scene time, and the base colour.
const (
	VATNSGoTime  = "vat_time"
	VATNSGoColor = "vat_color"
)

const vatNSGoDefaultColor = "#c8c8c8"

// VATNSGoWGSL is kiln_vat.wgsl: the vertex stage plays a soft VAT bundle by vertex index, interpolating between neighbouring frames, vs_shadow casts the same shape's shadow, and the fragment stage lights it with the scene.
const VATNSGoWGSL = `// Kiln vertex animation texture player for NSGo Game custom materials, written by kiln vat -nsgo for soft bundles.
// Vertex i of the mesh (the bundle's nsgo/<name>.glb, one primitive in texel order) reads column i % vat_tex_width of row vat_start_row + frame * vat_rows_per_frame + i / vat_tex_width. vat_pos holds positions remapped into vat_bounds_min..vat_bounds_max (added to POSITION when vat_delta is 1) and vat_norm normals as rgb * 2 - 1, both png8 or png16 read as linear data with textureLoad.
// The clip plays at frame.time, the scene time, plus vat_time: frame = (frame.time + vat_time) * vat_fps, wrapped when vat_loop is 1 and held at the last frame otherwise, blending linearly between neighbouring frames. vat_start_row, vat_frame_count, vat_fps and vat_loop select one clip from vat.json's clips table; an object's shaderParams can set them per object.
// fs_main lights vat_color with the scene's lights, shadows and fog, and vs_shadow draws the animated shape into shadow maps.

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

struct KilnVATPose {
	pos: vec3<f32>,
	normal: vec3<f32>,
}

// kiln_vat_pose returns vertex vi's object-space position and normal at the current time.
fn kiln_vat_pose(rest: vec3<f32>, vi: u32) -> KilnVATPose {
	let f = (frame.time + material.vat_time) * material.vat_fps;
	let f0 = floor(f);
	let a = f - f0;
	let t0 = kiln_vat_texel(vi, kiln_vat_frame(f0));
	let t1 = kiln_vat_texel(vi, kiln_vat_frame(f0 + 1.0));
	let span = material.vat_bounds_max - material.vat_bounds_min;
	var out: KilnVATPose;
	out.pos = material.vat_bounds_min + mix(textureLoad(vat_pos, t0, 0).rgb, textureLoad(vat_pos, t1, 0).rgb, a) * span;
	if (material.vat_delta > 0.5) {
		out.pos = out.pos + rest;
	}
	out.normal = mix(textureLoad(vat_norm, t0, 0).rgb, textureLoad(vat_norm, t1, 0).rgb, a) * 2.0 - 1.0;
	return out;
}

@vertex
fn vs_main(in: VertexIn, @builtin(vertex_index) vi: u32) -> VertexOut {
	let pose = kiln_vat_pose(in.pos, vi);
	let world = pbr_draw.model * vec4<f32>(pose.pos, 1.0);
	var out: VertexOut;
	out.clip = camera.view_proj * world;
	out.world_pos = world.xyz;
	out.world_normal = (pbr_draw.normal_matrix * vec4<f32>(pose.normal, 0.0)).xyz;
	return out;
}

@vertex
fn vs_shadow(in: VertexIn, @builtin(vertex_index) vi: u32) -> @builtin(position) vec4<f32> {
	return camera.view_proj * (pbr_draw.model * vec4<f32>(kiln_vat_pose(in.pos, vi).pos, 1.0));
}

@fragment
fn fs_main(in: VertexOut) -> @location(0) vec4<f32> {
	let base = scene_srgb_to_linear(material.vat_color.rgb);
	let rgb = scene_light_pbr(in.world_pos, normalize(in.world_normal), base, 0.0, 1.0, in.clip, pbr_draw.visibility);
	return scene_output(rgb);
}
`

// VATNSGo lists the files kiln vat -nsgo wrote.
type VATNSGo struct {
	Shader   string `json:"shader"`
	Material string `json:"material"`
	Mesh     string `json:"mesh"`
	Scene    string `json:"scene"`
}

// vatNSGoPlayer is what a bundle mode's NSGo Game player is made of: its shader file and source, the material's texture params, each naming a vat.json texture, and the mesh attributes the shader reads.
type vatNSGoPlayer struct {
	file, source string
	textures     map[string]string
	inputs       []string
}

// vatNSGoPlayerOf returns the player of bundle m's mode.
func vatNSGoPlayerOf(m sceneclothproxy.VATMetadata) vatNSGoPlayer {
	switch m.Mode {
	case sceneclothproxy.VATModeRigid:
		return vatNSGoPlayer{VATNSGoRigidShaderFile, VATNSGoRigidWGSL, map[string]string{"vat_pos": m.PosTexture, "vat_rot": m.RotTexture}, []string{"custom:" + sceneclothproxy.VATPieceAttribute}}
	case sceneclothproxy.VATModeBones:
		return vatNSGoPlayer{VATNSGoBonesShaderFile, VATNSGoBonesWGSL, map[string]string{"vat_bones": m.BoneTexture}, []string{"custom:" + sceneclothproxy.VATJointsAttribute, "custom:" + sceneclothproxy.VATWeightsAttribute}}
	}
	return vatNSGoPlayer{VATNSGoShaderFile, VATNSGoWGSL, map[string]string{"vat_pos": m.PosTexture, "vat_norm": m.NormTexture}, nil}
}

// writeVATNSGo writes the NSGo Game shader, material and merged mesh of a PNG bundle in outDir into its nsgo directory and the scene drawing them into outDir, where kiln render finds its files when outDir is the project root, naming files by their slash-separated paths from the project root, the nearest directory at or above outDir holding game.yaml, else outDir. The material starts at playback time t.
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
	player := vatNSGoPlayerOf(m)
	names := map[string]string{
		"shader":   filepath.Join(VATNSGoDir, player.file),
		"material": filepath.Join(VATNSGoDir, stem+".material.yaml"),
		"mesh":     filepath.Join(VATNSGoDir, stem+".glb"),
		"scene":    stem + ".scene.yaml",
	}
	refs := map[string]string{}
	for k, name := range names {
		if refs[k], err = rel(name); err != nil {
			return nil, err
		}
	}
	textures := map[string]string{}
	for param, name := range player.textures {
		if textures[param], err = rel(name); err != nil {
			return nil, err
		}
	}
	material, err := VATNSGoMaterial(stem, refs["shader"], textures, m, t)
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
	}{{names["shader"], []byte(player.source)}, {names["material"], material}, {names["mesh"], res.MergedMeshGLB}, {names["scene"], scene}} {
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

// VATNSGoMaterial returns the NSGo Game material file (pkg/resource/material.go) playing the first clip of bundle m through shader at time t, with textures, which map each texture param to its file, the vertex inputs of m's mode and vat.json's constants as params. It is encoded with resource.Encode and parsed back with resource.ParseAs.
func VATNSGoMaterial(name, shader string, textures map[string]string, m sceneclothproxy.VATMetadata, t float64) ([]byte, error) {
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
	params := resource.ShaderParams{
		Textures: map[string]resource.ShaderTexture{},
		Colors:   map[string]string{VATNSGoColor: vatNSGoDefaultColor},
		Vec3: map[string][3]float32{
			"vat_bounds_min": vec(m.BoundsMin),
			"vat_bounds_max": vec(m.BoundsMax),
		},
		Scalars: map[string]float32{
			VATNSGoTime:          float32(t),
			"vat_fps":            float32(c.FPS),
			"vat_frame_count":    float32(c.FrameCount),
			"vat_start_row":      float32(c.StartRow),
			"vat_loop":           flag(c.Loop),
			"vat_rows_per_frame": float32(m.RowsPerFrame),
			"vat_tex_width":      float32(m.TexWidth),
		},
	}
	// A 16-bit bundle reaches the shader as 32-bit floats, keeping every bit it was baked with.
	if m.Format == sceneclothproxy.VATFormatPNG16 {
		params.TexturePrecision = map[string]string{}
	}
	for param, path := range textures {
		params.Textures[param] = resource.ShaderTexture{Path: path}
		if params.TexturePrecision != nil {
			params.TexturePrecision[param] = resource.TexturePrecisionFloat
		}
	}
	switch m.Mode {
	case sceneclothproxy.VATModeSoft:
		params.Scalars["vat_delta"] = flag(m.DeltaMode)
	case sceneclothproxy.VATModeBones:
		r := m.BoneRange
		if r == nil {
			return nil, fmt.Errorf("vat: NSGo Game material %s: the bones bundle is not png16", name)
		}
		params.Scalars["vat_bone_scale"] = float32(r.Scale)
		params.Vec3["vat_bone_translation_min"] = vec(r.TranslationMin)
		params.Vec3["vat_bone_translation_max"] = vec(r.TranslationMax)
	}
	repeat := false
	mat := &resource.Material{
		Header:       resource.NewHeader(resource.KindMaterial),
		Name:         name + " VAT",
		Shader:       shader,
		Filter:       "nearest",
		Repeat:       &repeat,
		VertexInputs: vatNSGoPlayerOf(m).inputs,
		Params:       params,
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

// vatNSGoScene returns the NSGo Game scene drawing mesh with material, framed by a camera looking at the centre of every pose and lit by a key light and a hemisphere light. The shader moves the vertices away from the mesh's bounds, which NSGo Game culls with, so the object grows its cull bounds until they hold every frame.
func vatNSGoScene(name, mesh, material string, res *sceneclothproxy.VATBakeResult) ([]byte, error) {
	lo, hi := res.PoseBoundsMin, res.PoseBoundsMax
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
	keyIntensity, skyIntensity := float32(2.5), float32(0.6)
	// The camera looks at the centre from 30 degrees to the right and 15 degrees above, and the key light shines from above its right shoulder, so two sides show.
	az, el := 30*math.Pi/180, 15*math.Pi/180
	eye := [3]float64{center[0] + dist*math.Cos(el)*math.Sin(az), center[1] + dist*math.Sin(el), center[2] + dist*math.Cos(el)*math.Cos(az)}
	doc := &sceneformat.SceneDoc{Version: 4, Name: name + " VAT", Layers: []sceneformat.LayerDoc{{Name: "main", Objects: []sceneformat.ObjectDoc{
		{ID: "camera", X: float32(eye[0]), Y: float32(eye[1]), PosZ: float32(eye[2]), RotX: float32(-el), RotY: float32(az), Camera: &sceneformat.Camera3DDoc{FOV: &fovV, Current: true}},
		{ID: "key", RotX: -0.9, RotY: 0.7, Light: &sceneformat.LightDoc{Kind: sceneformat.LightDirectional, Intensity: &keyIntensity, Shadows: true}},
		{ID: "sky", Light: &sceneformat.LightDoc{Kind: sceneformat.LightHemisphere, Intensity: &skyIntensity}},
		{ID: "vat", Model: mesh, Material: material, ExtraCullMargin: float32(margin)},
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
