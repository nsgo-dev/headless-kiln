package mediatexsynth

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo/gpu"
)

func shaderMaps() []ShaderMap {
	return []ShaderMap{
		{Name: "base", Gauss: "base_gauss.png", LUT: "base_lut.png", Origin: [3]float64{0.125, -0.25, 0.0625}, Axes: [3][3]float64{{0.5, 0.5, 0.5}, {0.25, -0.125, 0}, {0.0625, 0.03125, -0.09375}}, LUTWidth: 256, SRGB: true},
		{Name: "roughness", Gauss: "roughness_gauss.png", LUT: "roughness_lut.png", Axes: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, LUTWidth: 128},
		{Name: "dirt_mask", Gauss: "dirt_mask_gauss.png", LUT: "dirt_mask_lut.png", Axes: [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, LUTWidth: 64},
	}
}

func generateAll(t *testing.T, maps []ShaderMap) map[string][]File {
	t.Helper()
	out := map[string][]File{}
	for _, target := range Targets {
		files, err := Generate(target, maps)
		if err != nil {
			t.Fatalf("Generate(%s): %v", target, err)
		}
		out[target] = files
	}
	return out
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

// TestGenerateDeterministicAndFilled checks that every target's files are byte-identical across runs, carry each map's constants, leave no template placeholder unfilled and balance their brackets.
func TestGenerateDeterministicAndFilled(t *testing.T) {
	maps := shaderMaps()
	first, second := generateAll(t, maps), generateAll(t, maps)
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
			if err := balanced(src); err != nil {
				t.Errorf("%s %s: %v", target, f.Name, err)
			}
			if !strings.Contains(src, floatLiteral(GridScale)) {
				t.Errorf("%s %s lacks the grid scale", target, f.Name)
			}
		}
	}
	for _, target := range []string{TargetGLSL, TargetUnity, TargetGodot, TargetWGSL} {
		src := string(first[target][0].Data)
		for _, m := range maps {
			for _, want := range []string{fmt.Sprintf("%d.0", m.LUTWidth), floatLiteral(m.Origin[0]), floatLiteral(m.Axes[2][2])} {
				if !strings.Contains(src, want) {
					t.Errorf("%s lacks %s's constant %s", target, m.Name, want)
				}
			}
		}
	}
	if n := len(first[TargetUnreal]); n != len(maps)+1 {
		t.Errorf("unreal-hlsl wrote %d files, want one per map and the notes", n)
	}
	godot := fileNamed(t, first[TargetGodot], "kiln_stochastic.gdshader")
	for _, want := range []string{"ALBEDO = kiln_srgb_to_linear(kiln_base(", "ROUGHNESS = kiln_roughness(roughness_gauss, roughness_lut, uv, dx, dy, g).r;", "// dirt_mask: kiln_dirt_mask("} {
		if !strings.Contains(godot, want) {
			t.Errorf("Godot shader lacks %q", want)
		}
	}
	unity := fileNamed(t, first[TargetUnity], "KilnStochastic.hlsl")
	if !strings.Contains(unity, "void KilnStochasticDirtMask_float(") || strings.Count(unity, "SrgbToLinear(Out)") != 1 {
		t.Error("Unity functions are missing or decode the wrong maps")
	}
}

func TestGenerateRejects(t *testing.T) {
	maps := shaderMaps()
	if _, err := Generate("hlsl", maps); err == nil {
		t.Error("unknown target accepted")
	}
	if _, err := Generate(TargetGLSL, nil); err == nil {
		t.Error("no maps accepted")
	}
	bad := append([]ShaderMap{}, maps...)
	bad[1].Name = "Rough-ness"
	if _, err := Generate(TargetGLSL, bad); err == nil {
		t.Error("bad map name accepted")
	}
	dup := append([]ShaderMap{}, maps[0], maps[0])
	if _, err := Generate(TargetGLSL, dup); err == nil {
		t.Error("duplicate map name accepted")
	}
}

// balanced checks that src's (), [] and {} nest properly, ignoring // comments.
func balanced(src string) error {
	var stack []rune
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	for n, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, "//"); i >= 0 {
			line = line[:i]
		}
		for _, r := range line {
			switch r {
			case '(', '[', '{':
				stack = append(stack, r)
			case ')', ']', '}':
				if len(stack) == 0 || stack[len(stack)-1] != pairs[r] {
					return fmt.Errorf("line %d: unbalanced %q", n+1, r)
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

// TestGeneratedWGSLCompiles compiles the WGSL module as NSGo Game compiles a custom material, with uv_scale and each map's T and LUT as params, on NSGo's software device.
func TestGeneratedWGSLCompiles(t *testing.T) {
	var sentinel gpu.BindGroupLayout
	maps := shaderMaps()
	files, err := Generate(TargetWGSL, maps)
	if err != nil {
		t.Fatal(err)
	}
	params := []render3d.ShaderParamDesc{{Name: "uv_scale", Kind: render3d.ParamFloat}}
	for _, m := range maps {
		params = append(params, render3d.ShaderParamDesc{Name: m.Name + "_gauss", Kind: render3d.ParamTexture}, render3d.ShaderParamDesc{Name: m.Name + "_lut", Kind: render3d.ParamTexture})
	}
	check := func(src string) error {
		return render3d.CompileCheckDesc(render3d.CustomShaderDesc{
			Label:        "kiln-stochastic",
			Language:     render3d.ShaderWGSL,
			Source:       src,
			Params:       params,
			CameraLayout: &sentinel,
			DrawLayout:   &sentinel,
		})
	}
	src := fileNamed(t, files, "kiln_stochastic.wgsl")
	if err := check(src); err != nil {
		t.Fatal(err)
	}
	if err := check(strings.Replace(src, "kiln_grid(uv)), 1.0)", "kiln_grid(uv, uv)), 1.0)", 1)); err == nil {
		t.Error("CompileCheckDesc accepted a call with an extra argument")
	}
}

// TestGeneratedShadersCompileWithGlslc compiles the GLSL file, Godot's core as GLSL, and the HLSL files (Unity's with Shader Graph's texture struct stubbed, Unreal's bodies wrapped in the function Unreal pastes them into) with glslang's front ends, when glslc is installed. Godot's shader_type, uniform hints and built-ins are not compiled.
func TestGeneratedShadersCompileWithGlslc(t *testing.T) {
	glslc, err := exec.LookPath("glslc")
	if err != nil {
		t.Skip("glslc not installed")
	}
	dir := t.TempDir()
	compile := func(name, lang, src string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		args := []string{"-x", lang, "-fshader-stage=frag", "-o", path + ".spv", path}
		if lang == "hlsl" {
			args = append([]string{"-fentry-point=main"}, args...)
		}
		if out, err := exec.Command(glslc, args...).CombinedOutput(); err != nil {
			t.Errorf("glslc %s: %v\n%s", name, err, out)
		}
	}
	maps := shaderMaps()
	all := generateAll(t, maps)

	var samplers, calls []string
	for i, m := range maps {
		samplers = append(samplers, fmt.Sprintf("layout(binding = %d) uniform sampler2D %sGauss;\nlayout(binding = %d) uniform sampler2D %sLut;", 2*i, m.Name, 2*i+1, m.Name))
		calls = append(calls, fmt.Sprintf("kiln_%s(%sGauss, %sLut, uv, dx, dy, g)", m.Name, m.Name, m.Name))
	}
	harness := func(core string) string {
		return "#version 450\n" + strings.Join(samplers, "\n") + "\nlayout(location = 0) in vec2 uv;\nlayout(location = 0) out vec4 color;\n" + core +
			"\nvoid main() {\n\tvec2 dx = dFdx(uv), dy = dFdy(uv);\n\tKilnGrid g = kiln_grid(uv);\n\tcolor = vec4(kiln_srgb_to_linear(" + strings.Join(calls, " + ") + "), 1.0);\n}\n"
	}
	compile("stochastic.frag", "glsl", harness(fileNamed(t, all[TargetGLSL], "kiln_stochastic.glsl")))
	godot := fileNamed(t, all[TargetGodot], "kiln_stochastic.gdshader")
	begin, end := strings.Index(godot, "// kiln:core begin"), strings.Index(godot, "// kiln:core end")
	if begin < 0 || end < begin {
		t.Fatal("no kiln:core markers in the Godot shader")
	}
	compile("godot.frag", "glsl", harness(godot[begin:end]))

	var decl, args []string
	for _, m := range maps {
		for _, n := range []string{"Gauss", "Lut"} {
			decl = append(decl, fmt.Sprintf("Texture2D g%s%s; SamplerState g%s%sSampler;", m.Name, n, m.Name, n))
		}
		args = append(args, fmt.Sprintf("KilnStochastic%s_float(MakeTex(g%sGauss, g%sGaussSampler), MakeTex(g%sLut, g%sLutSampler), uv, o); acc += o;", pascal(m.Name), m.Name, m.Name, m.Name, m.Name))
	}
	unity := "struct UnityTexture2D { Texture2D tex; SamplerState samplerstate; };\n" + strings.Join(decl, "\n") + "\n" +
		"UnityTexture2D MakeTex(Texture2D t, SamplerState s) { UnityTexture2D u; u.tex = t; u.samplerstate = s; return u; }\n" +
		fileNamed(t, all[TargetUnity], "KilnStochastic.hlsl") +
		"\nfloat4 main(float4 pos : SV_Position, float2 uv : TEXCOORD0) : SV_Target {\n\tfloat3 acc = 0, o;\n\t" + strings.Join(args, "\n\t") + "\n\treturn float4(acc, 1.0);\n}\n"
	compile("unity.hlsl", "hlsl", unity)

	for _, m := range maps {
		body := fileNamed(t, all[TargetUnreal], "KilnStochastic"+pascal(m.Name)+".hlsl")
		// glslang rejects member functions of a struct declared inside a function, which DXC and FXC accept, so the struct before the body's "k" moves to file scope.
		i := strings.Index(body, "KilnStochastic"+pascal(m.Name)+" k;")
		if i < 0 {
			t.Fatalf("no struct instance in the Unreal body for %s", m.Name)
		}
		src := body[:i] + "Texture2D Gauss; SamplerState GaussSampler; Texture2D Lut; SamplerState LutSampler;\n" +
			"float3 KilnCustom(float2 UV) {\n" + body[i:] + "}\n" +
			"float4 main(float4 pos : SV_Position, float2 uv : TEXCOORD0) : SV_Target {\n\treturn float4(KilnCustom(uv), 1.0);\n}\n"
		compile("unreal_"+m.Name+".hlsl", "hlsl", src)
	}
}
