package toonshader

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatrimsheet"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

var update = flag.Bool("update", false, "rewrite the engine goldens in testdata")

// testParams has a value distinct from its default in every parameter, so a template reading the wrong field shows in the goldens.
func testParams() Parameters {
	p := PackParameters(4, 0.125, "#ffeedd", "#102030", 3.5)
	p.Threshold = 0.2
	p.RampV = 0.25
	p.SpecularSize = 0.375
	p.SpecularSmoothness = 0.0625
	p.RimStrength = 0.75
	p.AlphaCutoff = 0.5
	p.BaseColor = "#c08040"
	return p
}

// nsgoPackDir is where the NSGo Game tests put the pack, from the project root.
const nsgoPackDir = "assets/toon"

func packFiles(t *testing.T, target string, p Parameters) []File {
	t.Helper()
	dir := ".."
	if target == TargetNSGo {
		dir = nsgoPackDir
	}
	files, err := PackFiles(target, p, dir)
	if err != nil {
		t.Fatalf("PackFiles(%s): %v", target, err)
	}
	return files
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

// TestGoldens holds every engine's files to testdata/<engine>/; go test -run TestGoldens -update rewrites them.
func TestGoldens(t *testing.T) {
	for _, target := range Targets {
		for _, f := range packFiles(t, target, testParams()) {
			path := filepath.Join("testdata", target, f.Name)
			if *update {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, f.Data, 0o644); err != nil {
					t.Fatal(err)
				}
				continue
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("%v (run go test -run TestGoldens -update)", err)
			}
			if !bytes.Equal(f.Data, want) {
				t.Errorf("%s differs from its golden (run go test -run TestGoldens -update and review the diff)", path)
			}
		}
	}
}

// TestDeterministicAndFilled checks that every engine's files are byte-identical across runs, leave no template placeholder unfilled and balance their brackets.
func TestDeterministicAndFilled(t *testing.T) {
	for _, p := range []Parameters{testParams(), PackParameters(2, 0, "#ffffff", DefaultOutlineColor, DefaultOutlineWidth)} {
		for _, target := range Targets {
			first, second := packFiles(t, target, p), packFiles(t, target, p)
			if len(first) != len(second) {
				t.Fatalf("%s: %d then %d files", target, len(first), len(second))
			}
			for i, f := range first {
				if f.Name != second[i].Name || !bytes.Equal(f.Data, second[i].Data) {
					t.Fatalf("%s %s differs between runs", target, f.Name)
				}
				if strings.HasSuffix(f.Name, ".png") {
					continue
				}
				src := string(f.Data)
				for _, bad := range []string{"{{", "<no value>", "%!", "NaN", "Inf"} {
					if strings.Contains(src, bad) {
						t.Errorf("%s %s contains %q", target, f.Name, bad)
					}
				}
				comment := "//"
				if strings.HasSuffix(f.Name, ".py") || strings.HasSuffix(f.Name, ".yaml") {
					comment = "#"
				}
				if err := balanced(src, comment); err != nil {
					t.Errorf("%s %s: %v", target, f.Name, err)
				}
			}
		}
	}
}

// balanced reports an error when src's (), [] and {} do not nest, ignoring line comments and string literals.
func balanced(src, comment string) error {
	var stack []rune
	pairs := map[rune]rune{')': '(', ']': '[', '}': '{'}
	for ln, line := range strings.Split(src, "\n") {
		if i := strings.Index(line, comment); i >= 0 && (comment != "#" || !strings.Contains(line[:i], "\"")) {
			line = line[:i]
		}
		inString := false
		for _, r := range line {
			if r == '"' {
				inString = !inString
				continue
			}
			if inString {
				continue
			}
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

// TestParametersMatchJSON checks that Names lists Parameters' JSON keys in order, which shader_pack.json writes.
func TestParametersMatchJSON(t *testing.T) {
	data, err := json.Marshal(testParams())
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	dec := json.NewDecoder(bytes.NewReader(data))
	if _, err := dec.Token(); err != nil {
		t.Fatal(err)
	}
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			t.Fatal(err)
		}
		keys = append(keys, tok.(string))
		var v any
		if err := dec.Decode(&v); err != nil {
			t.Fatal(err)
		}
	}
	var names []string
	for _, p := range Names() {
		if !strings.HasPrefix(p.Name, "kiln_") {
			t.Errorf("%s lacks the kiln_ prefix", p.Name)
		}
		names = append(names, p.Name)
	}
	if !slices.Equal(keys, names) {
		t.Fatalf("JSON keys %v, Names %v", keys, names)
	}
}

// TestEveryEngineDeclaresEveryParameter checks that each engine declares each parameter under its own name with the right kind, binds the textures, and uses every uniform it declares.
func TestEveryEngineDeclaresEveryParameter(t *testing.T) {
	p := testParams()
	godot := packFiles(t, TargetGodot, p)
	gd := fileNamed(t, godot, GodotShader) + fileNamed(t, godot, GodotOutline)
	tres := fileNamed(t, godot, GodotMaterialFile)
	unity := fileNamed(t, packFiles(t, TargetUnityURP, p), UnityShader)
	unrealFiles := packFiles(t, TargetUnreal, p)
	script := fileNamed(t, unrealFiles, UnrealPackScript)
	hlsl := fileNamed(t, unrealFiles, UnrealShade) + fileNamed(t, unrealFiles, UnrealMask) + fileNamed(t, unrealFiles, UnrealOutline)
	for _, prm := range Names() {
		n := prm.Name
		godotType := map[Kind]string{KindColor: "vec4", KindTexture: "sampler2D", KindFloat: "float"}[prm.Kind]
		decl := regexp.MustCompile(`(?m)^uniform ` + godotType + ` ` + n + `\b`)
		if !decl.MatchString(gd) {
			t.Errorf("godot: no uniform %s %s", godotType, n)
		} else if strings.Count(gd, n) < 2 {
			t.Errorf("godot: %s is declared but not used", n)
		}
		if n != "kiln_base_texture" && !strings.Contains(tres, "shader_parameter/"+n+" = ") {
			t.Errorf("godot: kiln_toon.tres does not set %s", n)
		}
		unityType := map[Kind]string{KindColor: "Color", KindTexture: "2D", KindFloat: "Range"}[prm.Kind]
		if !regexp.MustCompile(`(?m)^\t\t(\[\w+\] )?` + n + ` \("[^"]+", ` + unityType).MatchString(unity) {
			t.Errorf("unity: no %s property %s", unityType, n)
		}
		unityDecl := map[Kind]string{KindColor: "float4 " + n + ";", KindTexture: "TEXTURE2D(" + n + ");", KindFloat: "float " + n + ";"}[prm.Kind]
		if !strings.Contains(unity, unityDecl) {
			t.Errorf("unity: no %s", unityDecl)
		} else if strings.Count(unity, n) < 3 {
			t.Errorf("unity: %s is declared but not used", n)
		}
		if !strings.Contains(script, `"`+n+`"`) {
			t.Errorf("unreal: the script never names %s", n)
		}
		if !strings.Contains(hlsl, n) && n != "kiln_outline_color" {
			// The outline colour is the outline material's Emissive Color itself.
			t.Errorf("unreal: no Custom expression reads %s", n)
		}
	}
	for _, n := range UnrealLightParameters {
		if !strings.Contains(script, `"`+n+`"`) || !strings.Contains(hlsl, n) {
			t.Errorf("unreal: %s missing", n)
		}
	}
	for _, want := range []string{`path="../toon_ramp.png"`, `path="../rim_lut.png"`, `next_pass = SubResource("ShaderMaterial_outline")`, "shader_parameter/kiln_outline_width = 3.5"} {
		if !strings.Contains(tres, want) {
			t.Errorf("godot: kiln_toon.tres lacks %s", want)
		}
	}
	for _, want := range []string{`"T_KilnToonRamp": "../toon_ramp.png"`, `"T_KilnRimLut": "../rim_lut.png"`} {
		if !strings.Contains(script, want) {
			t.Errorf("unreal: the script lacks %s", want)
		}
	}
	// Every Custom expression input the script connects is a name its code reads.
	for _, list := range []string{"KILN_SHADE_INPUTS", "KILN_MASK_INPUTS", "KILN_OUTLINE_INPUTS"} {
		m := regexp.MustCompile(list + ` = \[([^\]]*)\]`).FindStringSubmatch(script)
		if m == nil {
			t.Fatalf("unreal: no %s", list)
		}
		for _, in := range regexp.MustCompile(`"(\w+)"`).FindAllStringSubmatch(m[1], -1) {
			if !strings.Contains(hlsl, in[1]) {
				t.Errorf("unreal: %s names %s, which no Custom expression reads", list, in[1])
			}
		}
	}
}

// TestUnityMetaGUID checks that the shader's .meta carries the guid of its text, which changes with the defaults.
func TestUnityMetaGUID(t *testing.T) {
	files := packFiles(t, TargetUnityURP, testParams())
	shader, meta := fileNamed(t, files, UnityShader), fileNamed(t, files, UnityShader+".meta")
	if !strings.Contains(meta, "guid: "+UnityShaderGUID([]byte(shader))+"\n") || !strings.Contains(meta, "ShaderImporter:") {
		t.Fatalf("meta = %s", meta)
	}
	other := fileNamed(t, packFiles(t, TargetUnityURP, PackParameters(3, 0.08, "#ffffff", DefaultOutlineColor, DefaultOutlineWidth)), UnityShader+".meta")
	if other == meta {
		t.Error("different defaults share a guid")
	}
}

func TestValidateRejects(t *testing.T) {
	for name, mutate := range map[string]func(*Parameters){
		"bands":      func(p *Parameters) { p.Bands = 9 },
		"threshold":  func(p *Parameters) { p.Threshold = 1 },
		"color":      func(p *Parameters) { p.OutlineColor = "red" },
		"width":      func(p *Parameters) { p.OutlineWidth = -1 },
		"smoothness": func(p *Parameters) { p.SpecularSmoothness = 0.6 },
		"ramp":       func(p *Parameters) { p.ToonRamp = "" },
	} {
		p := testParams()
		mutate(&p)
		if _, err := Shaders(TargetGodot, p); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if _, err := Shaders("unity-hdrp", testParams()); err == nil {
		t.Error("unknown engine accepted")
	}
}

// TestRampUMatchesBands holds RampU to the pack's ramp and NSGo Game's banding: with a crisp ramp, every N·L inside one of NSGo Game's bands reads that band's colour from toon_ramp.png.
func TestRampUMatchesBands(t *testing.T) {
	for _, bands := range []int{2, 3, 4, 6} {
		for _, threshold := range []float64{1 / float64(bands), 0.1, -0.3} {
			ramp, err := mediatrimsheet.GenerateToonRamp(mediatrimsheet.ToonRampOptions{Width: 512, Height: 1, Bands: bands, Softness: 0})
			if err != nil {
				t.Fatal(err)
			}
			stops := map[float32][4]uint8{}
			for i := 0; i <= 200; i++ {
				ndl := -1 + 2*float64(i)/200
				u := RampU(ndl, bands, threshold)
				// NSGo Game's band for this N·L, away from the edges where rounding to a texel decides.
				band := render3d.ToonQuantizeBand(float32(u), bands, 0)
				if x := u * float64(bands); x-float64(int(x)) < 0.02 || x-float64(int(x)) > 0.98 {
					continue
				}
				c := ramp.Image.NRGBAAt(int(u*511+0.5), 0)
				got := [4]uint8{c.R, c.G, c.B, c.A}
				if prev, ok := stops[band]; ok && prev != got {
					t.Fatalf("bands %d threshold %v: band %v reads %v and %v", bands, threshold, band, prev, got)
				}
				stops[band] = got
			}
			if len(stops) < 2 {
				t.Errorf("bands %d threshold %v: only %d bands reached", bands, threshold, len(stops))
			}
		}
	}
	if u := RampU(0.25, 3, 1.0/3); u != 0.25 {
		t.Errorf("the default threshold remaps N·L: %v", u)
	}
}

// TestCoresCompileWithGlslc compiles the shared shading functions, Godot's as GLSL and the HLSL struct Unity and Unreal share, with glslang's front ends when glslc or glslangValidator is installed. Engine-specific parts (Godot's built-ins and uniform hints, Unity's and Unreal's includes and macros) are not compiled.
func TestCoresCompileWithGlslc(t *testing.T) {
	glslc, err := exec.LookPath("glslc")
	validator, verr := exec.LookPath("glslangValidator")
	if err != nil && verr != nil {
		t.Skip("neither glslc nor glslangValidator is installed")
	}
	dir := t.TempDir()
	compile := func(name, lang, src string) {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		tool, args := glslc, []string{"-x", lang, "-fshader-stage=frag", "-o", path + ".spv", path}
		if lang == "hlsl" {
			args = append([]string{"-fentry-point=main"}, args...)
		}
		if glslc == "" {
			tool, args = validator, []string{"-V", "-S", "frag", "-o", path + ".spv", path}
			if lang == "hlsl" {
				args = append([]string{"-D", "-e", "main"}, args...)
			}
		}
		if out, err := exec.Command(tool, args...).CombinedOutput(); err != nil {
			t.Errorf("%s %s: %v\n%s", filepath.Base(tool), name, err, out)
		}
	}
	core := func(src string) string {
		begin, end := strings.Index(src, "// kiln:core begin"), strings.Index(src, "// kiln:core end")
		if begin < 0 || end < begin {
			t.Fatal("no core markers")
		}
		return src[begin:end]
	}
	p := testParams()
	gd := fileNamed(t, packFiles(t, TargetGodot, p), GodotShader)
	compile("godot.frag", "glsl", "#version 450\nlayout(location = 0) in vec3 n_in;\nlayout(location = 0) out vec4 frag;\n"+core(gd)+
		"void main() {\n\tvec3 n = normalize(n_in);\n\tvec3 l = normalize(vec3(0.3, 0.8, 0.5));\n\tfloat u = kiln_ramp_u(dot(n, l), 3.0, 0.33) * kiln_shadow_step(0.7, 0.1);\n\tfloat s = kiln_specular_step(n, l, vec3(0.0, 0.0, 1.0), 0.5, 0.05);\n\tfrag = vec4(u, s, kiln_outline_offset(n.xy, vec2(1920.0, 1080.0), 2.0));\n}\n")
	unrealFiles := packFiles(t, TargetUnreal, p)
	shade := fileNamed(t, unrealFiles, UnrealShade)
	// glslang rejects member functions of a struct declared inside a function, which DXC and FXC accept, so the struct moves to file scope and the rest becomes the body Unreal wraps it in.
	split := strings.Index(shade, "KilnToonShade k;")
	compile("unreal.hlsl", "hlsl", shade[:split]+
		"Texture2D kiln_base_texture; SamplerState kiln_base_textureSampler; Texture2D kiln_toon_ramp; SamplerState kiln_toon_rampSampler; Texture2D kiln_rim_lut; SamplerState kiln_rim_lutSampler;\n"+
		"float3 KilnShade(float2 kiln_uv, float3 kiln_normal, float3 kiln_camera_vector, float4 kiln_base_color, float4 kiln_specular_color, float4 kiln_light_direction, float4 kiln_light_color, float4 kiln_ambient_color, float kiln_bands, float kiln_threshold, float kiln_softness, float kiln_ramp_v, float kiln_specular_size, float kiln_specular_smoothness, float kiln_rim_strength) {\n"+shade[split:]+"}\n"+
		"float KilnMask(float2 kiln_uv, float kiln_alpha_cutoff) {\n"+fileNamed(t, unrealFiles, UnrealMask)+"\n}\n"+
		"float4 main(float4 pos : SV_Position, float3 n : TEXCOORD0, float2 uv : TEXCOORD1) : SV_Target {\n"+
		"\tfloat3 c = KilnShade(uv, n, float3(0.0, 0.0, 1.0), float4(1.0, 0.5, 0.25, 1.0), float4(1.0, 1.0, 1.0, 1.0), float4(0.3, 0.8, 0.5, 0.0), float4(1.0, 1.0, 1.0, 1.0), float4(0.1, 0.1, 0.1, 1.0), 3.0, 0.33, 0.08, 0.0, 0.5, 0.05, 1.0);\n"+
		"\treturn float4(c, KilnMask(uv, 0.5));\n}\n")
	unity := fileNamed(t, packFiles(t, TargetUnityURP, p), UnityShader)
	compile("unity.hlsl", "hlsl", core(unity)+
		"float4 main(float4 pos : SV_Position, float3 n : TEXCOORD0) : SV_Target {\n\tKilnToonCore k;\n\tfloat3 l = normalize(float3(0.3, 0.8, 0.5));\n"+
		"\treturn float4(k.ramp_u(dot(n, l), 3.0, 0.33), k.specular_step(n, l, float3(0.0, 0.0, 1.0), 0.5, 0.05), k.outline_offset(n.xy, float2(1920.0, 1080.0), 2.0) * k.shadow_step(0.6, 0.1));\n}\n")
}
