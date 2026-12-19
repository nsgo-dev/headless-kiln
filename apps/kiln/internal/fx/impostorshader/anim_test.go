package impostorshader

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

// animVariants covers every animated template branch: yaw rings blended and nearest, with and without elevation, hemisphere and full-sphere grids, one and several pages, and with and without normals and depth.
func animVariants() []AnimParams {
	base := AnimParams{
		Params:      Params{Center: [3]float64{0.0625, 0.875, -0.03125}, Radius: 0.9375, DepthNear: -0.9375, DepthFar: 0.9375, HasNormal: true, NormalSpace: mediatexdelight.ImpostorNormalSpaceTangent, AlphaCutoff: 0.5},
		Layout:      LayoutYaw,
		Views:       8,
		BlendViews:  true,
		CellSize:    [2]float64{1.25, 2.5},
		CellPivot:   [2]float64{0.5, 0.96875},
		CellPixels:  [2]int{32, 64},
		AtlasPixels: [2]int{512, 256},
		ViewCols:    8, ViewRows: 1, BlockCols: 2, BlockRows: 4, Pages: 1,
		Clips: []AnimClip{{FirstFrame: 0, Frames: 8, FPS: 10, Loop: true}, {FirstFrame: 8, Frames: 6, FPS: 12.5}},
	}
	nearest := base
	nearest.BlendViews, nearest.Elevation, nearest.HasDepth = false, 22.5, true
	hemi := base
	hemi.Layout, hemi.Grid, hemi.Hemi, hemi.Views = LayoutHemi, 4, true, 0
	hemi.ViewCols, hemi.ViewRows, hemi.BlockCols, hemi.BlockRows = 4, 4, 2, 1
	hemi.CellPixels, hemi.AtlasPixels, hemi.CellSize = [2]int{24, 24}, [2]int{192, 96}, [2]float64{1.5, 1.5}
	octa := hemi
	octa.Layout, octa.Hemi, octa.Pages, octa.HasDepth = LayoutOcta, false, 3, true
	octa.Clips = []AnimClip{{FirstFrame: 0, Frames: 5, FPS: 8, Loop: true}}
	bare := base
	bare.HasNormal, bare.NormalSpace, bare.Pages, bare.Views = false, "", 2, 1
	bare.Clips = []AnimClip{{FirstFrame: 0, Frames: 1}}
	return []AnimParams{base, nearest, hemi, octa, bare}
}

func generateAnimAll(t *testing.T, p AnimParams) map[string][]File {
	t.Helper()
	out := make(map[string][]File, len(Targets))
	for _, target := range Targets {
		files, err := GenerateAnim(target, p)
		if err != nil {
			t.Fatalf("GenerateAnim(%s, %s): %v", target, p.Layout, err)
		}
		out[target] = files
	}
	return out
}

// TestGenerateAnimDeterministicAndFilled checks that every target's animated files are byte-identical across runs, carry the bake's constants and clips, leave no template placeholder unfilled and balance their braces.
func TestGenerateAnimDeterministicAndFilled(t *testing.T) {
	for i, p := range animVariants() {
		first, second := generateAnimAll(t, p), generateAnimAll(t, p)
		for _, target := range Targets {
			for j, f := range first[target] {
				if !bytes.Equal(f.Data, second[target][j].Data) {
					t.Fatalf("variant %d %s %s differs between runs", i, target, f.Name)
				}
				src := string(f.Data)
				for _, bad := range []string{"{{", "<no value>", "%!", "\n\n\n"} {
					if strings.Contains(src, bad) {
						t.Errorf("variant %d %s %s contains %q", i, target, f.Name, bad)
					}
				}
				if strings.HasSuffix(f.Name, ".md") {
					continue
				}
				want := []string{floatLiteral(p.Radius), floatLiteral(p.Center[1]), floatLiteral(p.CellSize[1]), fmt.Sprintf("%d.0", p.AtlasPixels[0]), floatLiteral(p.AlphaCutoff)}
				for _, c := range p.Clips {
					want = append(want, fmt.Sprintf("%d.0, %d.0, %s", c.FirstFrame, c.Frames, floatLiteral(c.FPS)))
				}
				for _, w := range want {
					if !strings.Contains(src, w) {
						t.Errorf("variant %d %s %s lacks %s", i, target, f.Name, w)
					}
				}
				if err := balanced(src); err != nil {
					t.Errorf("variant %d %s %s: %v", i, target, f.Name, err)
				}
				if got := strings.Contains(src, "depthTex") || strings.Contains(src, "kiln_depth") || strings.Contains(src, "impostor_depth"); got != p.HasDepth {
					t.Errorf("variant %d %s %s mentions the depth atlas = %v, want %v", i, target, f.Name, got, p.HasDepth)
				}
				if got := strings.Contains(src, "Texture2DArray") || strings.Contains(src, "sampler2DArray") || strings.Contains(src, "impostor_albedo_1"); got != (p.Pages > 1) {
					t.Errorf("variant %d %s %s samples pages as layers or textures = %v, want %v", i, target, f.Name, got, p.Pages > 1)
				}
			}
		}
	}
}

func TestGenerateAnimRejects(t *testing.T) {
	p := animVariants()[0]
	if _, err := GenerateAnim("hlsl", p); err == nil {
		t.Error("unknown target accepted")
	}
	bad := p
	bad.Clips = nil
	if _, err := GenerateAnim(TargetGodot, bad); err == nil {
		t.Error("no clips accepted")
	}
	bad = p
	bad.Layout = "ring"
	if _, err := GenerateAnim(TargetGodot, bad); err == nil {
		t.Error("unknown layout accepted")
	}
	// Six pages of albedo, normal and depth are 18 textures, more than a WebGPU stage binds; the array-based targets still take them.
	many := animVariants()[3]
	many.Pages = 6
	if _, err := GenerateAnim(TargetWGSL, many); err == nil {
		t.Error("WGSL with 18 textures accepted")
	}
	if _, err := GenerateAnim(TargetGodot, many); err != nil {
		t.Errorf("Godot with 6 array layers: %v", err)
	}
}

func TestAnimFrame(t *testing.T) {
	loop := AnimClip{FirstFrame: 8, Frames: 4, FPS: 10, Loop: true}
	hold := AnimClip{FirstFrame: 2, Frames: 3, FPS: 4}
	still := AnimClip{FirstFrame: 5, Frames: 1}
	for _, c := range []struct {
		clip AnimClip
		t    float64
		want int
	}{{loop, 0, 8}, {loop, 0.25, 10}, {loop, 0.4, 12 - 4}, {loop, 0.35, 11}, {loop, -0.05, 11}, {hold, 0.3, 3}, {hold, 5, 4}, {hold, -1, 2}, {still, 3, 5}} {
		if got := AnimFrame(c.clip, c.t); got != c.want {
			t.Errorf("AnimFrame(%+v, %v) = %d, want %d", c.clip, c.t, got, c.want)
		}
	}
}

func TestPlayheadTint(t *testing.T) {
	for _, c := range []struct {
		clip int
		t    float64
		want string
	}{{0, 0, "#000000"}, {1, 0.25, "#0100fa"}, {3, 65.535, "#03ffff"}, {255, 70, "#fffffe"}, {-2, -1, "#000000"}} {
		if got := PlayheadTint(c.clip, c.t); got != c.want {
			t.Errorf("PlayheadTint(%d, %v) = %s, want %s", c.clip, c.t, got, c.want)
		}
	}
}

// animWGSLParams returns the material params NSGo Game declares for the animated WGSL shader of p.
func animWGSLParams(p AnimParams) []render3d.ShaderParamDesc {
	params := []render3d.ShaderParamDesc{{Name: ParamClip, Kind: render3d.ParamFloat}, {Name: ParamSpeed, Kind: render3d.ParamFloat, Default: float32(1)}, {Name: ParamTime, Kind: render3d.ParamFloat}, {Name: ParamTimeOffset, Kind: render3d.ParamFloat}}
	for _, kind := range []string{"albedo", "normal", "depth"} {
		if (kind == "normal" && !p.HasNormal) || (kind == "depth" && !p.HasDepth) {
			continue
		}
		for pg := range p.Pages {
			params = append(params, render3d.ShaderParamDesc{Name: AnimWGSLTexture(kind, pg), Kind: render3d.ParamTexture})
		}
	}
	return params
}

// TestGeneratedAnimWGSLCompiles compiles the animated WGSL module as NSGo Game compiles a custom material, with its clip and time params and every page as a texture param, on NSGo's software device.
func TestGeneratedAnimWGSLCompiles(t *testing.T) {
	var sentinel gpu.BindGroupLayout
	for i, p := range animVariants() {
		files, err := GenerateAnim(TargetWGSL, p)
		if err != nil {
			t.Fatal(err)
		}
		check := func(src string, params []render3d.ShaderParamDesc) error {
			return render3d.CompileCheckDesc(render3d.CustomShaderDesc{
				Label:        "kiln-anim-impostor",
				Language:     render3d.ShaderWGSL,
				Source:       src,
				Params:       params,
				CameraLayout: &sentinel,
				DrawLayout:   &sentinel,
			})
		}
		src := fileNamed(t, files, AnimWGSLFile)
		if err := check(src, animWGSLParams(p)); err != nil {
			t.Errorf("variant %d (%s, %d pages): %v", i, p.Layout, p.Pages, err)
		}
		if err := check(src, animWGSLParams(p)[1:]); err == nil {
			t.Errorf("variant %d: CompileCheckDesc accepted the shader without its kiln_clip param", i)
		}
	}
}

// TestGeneratedAnimShadersCompileWithGlslc compiles the animated HLSL files (Unity's with Shader Graph's texture structs stubbed, Unreal's bodies wrapped in the functions Unreal pastes them into) with glslang's HLSL front end and Godot's mapping core as GLSL, when glslc is installed, as TestGeneratedShadersCompileWithGlslc does for billboard's.
func TestGeneratedAnimShadersCompileWithGlslc(t *testing.T) {
	glslc, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc not installed")
	}
	dir := t.TempDir()
	compile := func(name, lang, stage, src string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"-x", lang, "-fshader-stage=" + stage, "-o", path + ".spv", path}
		if lang == "hlsl" {
			args = append([]string{"-fentry-point=main"}, args...)
		}
		out, err := exec.Command(glslc, args...).CombinedOutput()
		if err != nil {
			t.Errorf("glslc %s: %v\n%s", name, err, out)
		}
	}
	for i, p := range animVariants() {
		all := generateAnimAll(t, p)
		names := []string{"Albedo"}
		if p.HasNormal {
			names = append(names, "Normal")
		}
		if p.HasDepth {
			names = append(names, "Depth")
		}
		tex := "Texture2D"
		if p.Pages > 1 {
			tex = "Texture2DArray"
		}
		var decl, sgArgs, uArgs, texParams []string
		for _, n := range names {
			decl = append(decl, fmt.Sprintf("%s g%s; SamplerState g%sSampler;", tex, n, n))
			sgArgs = append(sgArgs, "MakeTex(g"+n+", g"+n+"Sampler)")
			uArgs = append(uArgs, "g"+n+", g"+n+"Sampler")
			texParams = append(texParams, fmt.Sprintf("%s %s, SamplerState %sSampler", tex, n, n))
		}

		unity := fileNamed(t, all[TargetUnity], "KilnAnimImpostor.hlsl")
		utype := "UnityTexture2D"
		if p.Pages > 1 {
			utype = "UnityTexture2DArray"
		}
		compile(fmt.Sprintf("anim_unity%d.hlsl", i), "hlsl", "frag", "struct "+utype+" { "+tex+" tex; SamplerState samplerstate; };\n"+strings.Join(decl, "\n")+"\n"+
			utype+" MakeTex("+tex+" t, SamplerState s) { "+utype+" u; u.tex = t; u.samplerstate = s; return u; }\n"+
			unity+"\nfloat4 main(float4 pos : SV_Position, float3 posOS : TEXCOORD0, float4 inst : TEXCOORD1) : SV_Target {\n"+
			"\tfloat3 corner; KilnAnimImpostorVertex_float(posOS, float3(3.0, 2.0, 5.0), corner);\n"+
			"\tfloat3 c, n; float a, clip, depth = 0.0;\n"+
			"\tKilnAnimImpostorFragment_float("+strings.Join(sgArgs, ", ")+", corner, float3(3.0, 2.0, 5.0), inst.x, inst.y, inst.z, inst.w, c, a, clip, n"+depthArg(p.HasDepth, "depth")+");\n"+
			"\treturn float4(c * n, a - clip);\n}\n")

		// glslang rejects member functions of a struct declared inside a function, which DXC and FXC accept, so the struct before each body's "k" moves to file scope.
		hoist := func(body, structName string) (global, local string) {
			i := strings.Index(body, structName+" k;")
			if i < 0 {
				t.Fatalf("no %s k; in the Unreal body", structName)
			}
			return body[:i], body[i:]
		}
		vGlobal, vLocal := hoist(fileNamed(t, all[TargetUnreal], "KilnAnimImpostorVertex.hlsl"), "KilnAnimImpostorVS")
		compile(fmt.Sprintf("anim_unreal_vertex%d.hlsl", i), "hlsl", "vert", vGlobal+
			"float3 KilnVertex(float3 VertexLocal, float3 CameraLocal) {\n"+vLocal+"}\n"+
			"float4 main(float3 pos : POSITION) : SV_Position {\n\treturn float4(KilnVertex(pos, float3(300.0, 500.0, 200.0)), 1.0);\n}\n")
		pGlobal, pLocal := hoist(fileNamed(t, all[TargetUnreal], "KilnAnimImpostorPixel.hlsl"), "KilnAnimImpostorPS")
		compile(fmt.Sprintf("anim_unreal_pixel%d.hlsl", i), "hlsl", "frag", pGlobal+strings.Join(decl, "\n")+"\n"+
			"float4 KilnPixel("+strings.Join(texParams, ", ")+", float3 PositionLocal, float3 CameraLocal, float Clip, float Time, float TimeOffset, float Speed, out float3 NormalLocal"+depthArg(p.HasDepth, "out float DepthOffset")+") {\n"+pLocal+"}\n"+
			"float4 main(float4 pos : SV_Position, float3 posL : TEXCOORD0, float4 inst : TEXCOORD1) : SV_Target {\n"+
			"\tfloat3 n;\n\tfloat depth = 0.0;\n\tfloat4 c = KilnPixel("+strings.Join(uArgs, ", ")+", posL, float3(300.0, 500.0, 200.0), inst.x, inst.y, inst.z, inst.w, n"+depthArg(p.HasDepth, "depth")+");\n"+
			"\treturn c * n.x;\n}\n")

		godot := fileNamed(t, all[TargetGodot], "kiln_anim_impostor.gdshader")
		begin, end := strings.Index(godot, "// kiln:core begin"), strings.Index(godot, "// kiln:core end")
		if begin < 0 || end < begin {
			t.Fatal("godot shader lacks its core markers")
		}
		sampler := "sampler2D"
		if p.Pages > 1 {
			sampler = "sampler2DArray"
		}
		glsl := "#version 450\n"
		for b, n := range []string{"kiln_albedo", "kiln_normal", "kiln_depth"} {
			glsl += fmt.Sprintf("layout(binding = %d) uniform %s %s;\n", b, sampler, n)
		}
		glsl += "layout(location = 0) in vec3 kiln_pos;\nlayout(location = 1) in vec3 kiln_cam;\nlayout(location = 2) in vec4 inst;\nlayout(location = 0) out vec4 frag;\n" +
			godot[begin:end] +
			"void main() {\n\tvec3 n;\n\tfloat hit;\n\tvec3 p = kiln_corner(kiln_card_uv(kiln_pos), kiln_cam) + kiln_pos;\n\tfrag = kiln_shade(kiln_frame(inst.x, inst.y + inst.z * inst.w), p, normalize(p - kiln_cam), normalize(kiln_cam), n, hit) * n.x * hit;\n}\n"
		compile(fmt.Sprintf("anim_godot%d.frag", i), "glsl", "frag", glsl)
	}
}
