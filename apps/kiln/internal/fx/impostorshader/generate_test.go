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

// variants covers every template branch: hemisphere and full sphere, tangent, world and no normals, and with and without depth.
func variants() []Params {
	base := Params{Grid: 8, Hemi: true, Center: [3]float64{0.125, 1.5, -0.25}, Radius: 1.75, DepthNear: 4.125, DepthFar: 7.625, HasNormal: true, NormalSpace: mediatexdelight.ImpostorNormalSpaceTangent, HasDepth: true, AlphaCutoff: 0.5}
	full := base
	full.Hemi, full.Grid = false, 12
	world := base
	world.NormalSpace = mediatexdelight.ImpostorNormalSpaceWorld
	bare := full
	bare.HasNormal, bare.NormalSpace, bare.HasDepth = false, "", false
	depthOnly := base
	depthOnly.HasNormal, depthOnly.NormalSpace = false, ""
	return []Params{base, full, world, bare, depthOnly}
}

func generateAll(t *testing.T, p Params) map[string][]File {
	t.Helper()
	out := make(map[string][]File, len(Targets))
	for _, target := range Targets {
		files, err := Generate(target, p)
		if err != nil {
			t.Fatalf("Generate(%s, %+v): %v", target, p, err)
		}
		out[target] = files
	}
	return out
}

// TestGenerateDeterministicAndFilled checks that every target's files are byte-identical across runs, carry the bake's constants, leave no template placeholder unfilled and balance their braces.
func TestGenerateDeterministicAndFilled(t *testing.T) {
	for _, p := range variants() {
		first, second := generateAll(t, p), generateAll(t, p)
		for _, target := range Targets {
			for i, f := range first[target] {
				if !bytes.Equal(f.Data, second[target][i].Data) {
					t.Fatalf("%s %s differs between runs", target, f.Name)
				}
				src := string(f.Data)
				for _, bad := range []string{"{{", "<no value>", "%!"} {
					if strings.Contains(src, bad) {
						t.Errorf("%s %s contains %q", target, f.Name, bad)
					}
				}
				if strings.HasSuffix(f.Name, ".md") {
					continue
				}
				for _, want := range []string{fmt.Sprintf("%d.0", p.Grid), floatLiteral(p.Radius), floatLiteral(p.DepthNear), floatLiteral(p.DepthFar), floatLiteral(p.Center[2]), floatLiteral(p.AlphaCutoff)} {
					if !strings.Contains(src, want) {
						t.Errorf("%s %s lacks constant %s", target, f.Name, want)
					}
				}
				if err := balanced(src); err != nil {
					t.Errorf("%s %s: %v", target, f.Name, err)
				}
				if got := strings.Contains(src, "depthTex") || strings.Contains(src, "kiln_depth") || strings.Contains(src, "impostor_depth"); got != p.HasDepth {
					t.Errorf("%s %s mentions the depth atlas = %v, want %v", target, f.Name, got, p.HasDepth)
				}
				// Depth pixels outside the silhouette must not stop the ray.
				if p.HasDepth && !strings.Contains(src, "if (d.y < 0.5) { return -1e4; }") {
					t.Errorf("%s %s reads depth without testing its alpha", target, f.Name)
				}
			}
		}
	}
}

func TestGenerateRejects(t *testing.T) {
	p := variants()[0]
	if _, err := Generate("hlsl", p); err == nil {
		t.Error("unknown target accepted")
	}
	p.Grid = 1
	if _, err := Generate(TargetWGSL, p); err == nil {
		t.Error("grid 1 accepted")
	}
}

// balanced reports an error when src's (), [] and {} do not nest, ignoring // comments.
func balanced(src string) error {
	var stack []rune
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	for ln, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		for _, r := range line {
			switch r {
			case '(', '[', '{':
				stack = append(stack, r)
			case ')', ']', '}':
				if len(stack) == 0 || stack[len(stack)-1] != pairs[r] {
					return fmt.Errorf("line %d: unmatched %q", ln+1, r)
				}
				stack = stack[:len(stack)-1]
			}
		}
	}
	if len(stack) != 0 {
		return fmt.Errorf("%d unclosed brackets", len(stack))
	}
	return nil
}

func fileNamed(t *testing.T, files []File, name string) string {
	t.Helper()
	for _, f := range files {
		if f.Name == name {
			return string(f.Data)
		}
	}
	t.Fatalf("no %s", name)
	return ""
}

// TestGeneratedWGSLCompiles compiles the WGSL module as NSGo Game compiles a custom material, with its atlases as texture params, on NSGo's software device.
func TestGeneratedWGSLCompiles(t *testing.T) {
	var sentinel gpu.BindGroupLayout
	for _, p := range variants() {
		files, err := Generate(TargetWGSL, p)
		if err != nil {
			t.Fatal(err)
		}
		params := []render3d.ShaderParamDesc{{Name: "impostor_albedo", Kind: render3d.ParamTexture}}
		if p.HasNormal {
			params = append(params, render3d.ShaderParamDesc{Name: "impostor_normal", Kind: render3d.ParamTexture})
		}
		if p.HasDepth {
			params = append(params, render3d.ShaderParamDesc{Name: "impostor_depth", Kind: render3d.ParamTexture})
		}
		check := func(src string) error {
			return render3d.CompileCheckDesc(render3d.CustomShaderDesc{
				Label:        "kiln-impostor",
				Language:     render3d.ShaderWGSL,
				Source:       src,
				Params:       params,
				CameraLayout: &sentinel,
				DrawLayout:   &sentinel,
			})
		}
		src := fileNamed(t, files, "kiln_impostor.wgsl")
		if err := check(src); err != nil {
			t.Errorf("hemi=%v normal=%q depth=%v: %v", p.Hemi, p.NormalSpace, p.HasDepth, err)
		}
		if err := check(strings.Replace(src, "kiln_frame_up(f.dir, f.right);", "kiln_frame_up(f.dir);", 1)); err == nil {
			t.Error("CompileCheckDesc accepted a call with a missing argument")
		}
	}
}

// TestGeneratedShadersCompileWithGlslc compiles the HLSL files (Unity's with Shader Graph's texture struct stubbed, Unreal's bodies wrapped in the functions Unreal pastes them into) with glslang's HLSL front end and Godot's mapping core as GLSL, when glslc is installed. Engine-specific parts (Godot's shader_type, uniform hints and built-ins) are not compiled.
func TestGeneratedShadersCompileWithGlslc(t *testing.T) {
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
	for i, p := range variants() {
		all := generateAll(t, p)

		texParams := func(prefix string) (decl, args string) {
			names := []string{"Albedo"}
			if p.HasNormal {
				names = append(names, "Normal")
			}
			if p.HasDepth {
				names = append(names, "Depth")
			}
			var d, a []string
			for _, n := range names {
				d = append(d, fmt.Sprintf("Texture2D %s%s; SamplerState %s%sSampler;", prefix, n, prefix, n))
				a = append(a, prefix+n)
			}
			return strings.Join(d, "\n"), strings.Join(a, ", ")
		}

		decl, _ := texParams("g")
		unity := fileNamed(t, all[TargetUnity], "KilnImpostor.hlsl")
		var sgArgs []string
		for _, n := range []string{"Albedo", "Normal", "Depth"} {
			if n == "Albedo" || (n == "Normal" && p.HasNormal) || (n == "Depth" && p.HasDepth) {
				sgArgs = append(sgArgs, "MakeTex(g"+n+", g"+n+"Sampler)")
			}
		}
		unityHarness := "struct UnityTexture2D { Texture2D tex; SamplerState samplerstate; };\n" + decl + "\n" +
			"UnityTexture2D MakeTex(Texture2D t, SamplerState s) { UnityTexture2D u; u.tex = t; u.samplerstate = s; return u; }\n" +
			unity + "\nfloat4 main(float4 pos : SV_Position, float3 posOS : TEXCOORD0, float2 uv : TEXCOORD1) : SV_Target {\n" +
			"\tfloat3 corner; KilnImpostorVertex_float(uv, float3(3.0, 2.0, 5.0), corner);\n" +
			"\tfloat3 c, n; float a, clip, depth = 0.0;\n" +
			"\tKilnImpostorFragment_float(" + strings.Join(sgArgs, ", ") + ", posOS + corner, float3(3.0, 2.0, 5.0), c, a, clip, n" + depthArg(p.HasDepth, "depth") + ");\n" +
			"\treturn float4(c * n, a - clip);\n}\n"
		compile(fmt.Sprintf("unity%d.hlsl", i), "hlsl", "frag", unityHarness)

		uDecl, _ := texParams("u")
		_, uArgs := texParams("")
		vertex := fileNamed(t, all[TargetUnreal], "KilnImpostorVertex.hlsl")
		pixel := fileNamed(t, all[TargetUnreal], "KilnImpostorPixel.hlsl")
		var texArgs []string
		for _, n := range strings.Split(uArgs, ", ") {
			texArgs = append(texArgs, "Texture2D "+n+", SamplerState "+n+"Sampler")
		}
		// glslang rejects member functions of a struct declared inside a function, which DXC and FXC accept, so the struct before each body's "k" moves to file scope.
		hoist := func(body, structName string) (global, local string) {
			i := strings.Index(body, structName+" k;")
			if i < 0 {
				t.Fatalf("no %s k; in the Unreal body", structName)
			}
			return body[:i], body[i:]
		}
		vGlobal, vLocal := hoist(vertex, "KilnImpostorVS")
		compile(fmt.Sprintf("unreal_vertex%d.hlsl", i), "hlsl", "vert", vGlobal+
			"float3 KilnVertex(float2 UV, float3 CameraLocal) {\n"+vLocal+"}\n"+
			"float4 main(float2 uv : TEXCOORD0) : SV_Position {\n\treturn float4(KilnVertex(uv, float3(300.0, 500.0, 200.0)), 1.0);\n}\n")
		pGlobal, pLocal := hoist(pixel, "KilnImpostorPS")
		compile(fmt.Sprintf("unreal_pixel%d.hlsl", i), "hlsl", "frag", pGlobal+uDecl+"\n"+
			"float4 KilnPixel("+strings.Join(texArgs, ", ")+", float3 PositionLocal, float3 CameraLocal, out float3 NormalLocal"+depthArg(p.HasDepth, "out float DepthOffset")+") {\n"+pLocal+"}\n"+
			"float4 main(float4 pos : SV_Position, float3 posL : TEXCOORD0) : SV_Target {\n"+
			"\tfloat3 n;\n\tfloat depth = 0.0;\n\tfloat4 c = KilnPixel("+unrealTexArgs(p)+", posL, float3(300.0, 500.0, 200.0), n"+depthArg(p.HasDepth, "depth")+");\n"+
			"\treturn c * n.x;\n}\n")

		godot := fileNamed(t, all[TargetGodot], "kiln_impostor.gdshader")
		begin, end := strings.Index(godot, "// kiln:core begin"), strings.Index(godot, "// kiln:core end")
		if begin < 0 || end < begin {
			t.Fatal("godot shader lacks its core markers")
		}
		glsl := "#version 450\nlayout(binding = 0) uniform sampler2D kiln_albedo;\nlayout(binding = 1) uniform sampler2D kiln_normal;\nlayout(binding = 2) uniform sampler2D kiln_depth;\n" +
			"layout(location = 0) in vec3 kiln_pos;\nlayout(location = 1) in vec3 kiln_cam;\nlayout(location = 0) out vec4 frag;\n" +
			godot[begin:end] +
			"void main() {\n\tvec3 n;\n\tfloat hit;\n\tvec3 p = kiln_corner(vec2(0.25, 0.75), kiln_cam) + kiln_pos;\n\tfrag = kiln_shade(p, normalize(p - kiln_cam), normalize(kiln_cam), n, hit) * n.x * hit;\n}\n"
		compile(fmt.Sprintf("godot%d.frag", i), "glsl", "frag", glsl)
	}
}

func unrealTexArgs(p Params) string {
	args := []string{"uAlbedo, uAlbedoSampler"}
	if p.HasNormal {
		args = append(args, "uNormal, uNormalSampler")
	}
	if p.HasDepth {
		args = append(args, "uDepth, uDepthSampler")
	}
	return strings.Join(args, ", ")
}

// depthArg returns ", "+arg when the impostor has a depth atlas, for the depth offset output its engine shaders gain.
func depthArg(hasDepth bool, arg string) string {
	if !hasDepth {
		return ""
	}
	return ", " + arg
}
