package toonshader

import (
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo/gpu"
)

// nsgoParamDescs returns the params of m in the order scenemodel declares them (colour, float, vec3, texture; sorted by name within each kind), with each value as its default.
func nsgoParamDescs(m *resource.Material) []render3d.ShaderParamDesc {
	var out []render3d.ShaderParamDesc
	sorted := func(keys []string) []string {
		slices.Sort(keys)
		return keys
	}
	var names []string
	for k := range m.Params.Colors {
		names = append(names, k)
	}
	for _, k := range sorted(names) {
		out = append(out, render3d.ShaderParamDesc{Name: k, Kind: render3d.ParamColor})
	}
	names = nil
	for k := range m.Params.Scalars {
		names = append(names, k)
	}
	for _, k := range sorted(names) {
		out = append(out, render3d.ShaderParamDesc{Name: k, Kind: render3d.ParamFloat, Default: m.Params.Scalars[k]})
	}
	names = nil
	for k := range m.Params.Vec3 {
		names = append(names, k)
	}
	for _, k := range sorted(names) {
		out = append(out, render3d.ShaderParamDesc{Name: k, Kind: render3d.ParamVec3})
	}
	names = nil
	for k := range m.Params.Textures {
		names = append(names, k)
	}
	for _, k := range sorted(names) {
		out = append(out, render3d.ShaderParamDesc{Name: k, Kind: render3d.ParamTexture})
	}
	return out
}

// TestNSGoMaterialsCompile checks that every NSGo Game material loads, names the shader and the pack's textures from the project root, sets the style it is named for and every param but the outline's, and that kiln_toon.wgsl compiles with its params through render3d.CompileCheckDesc, as scenemodel checks a material file's shader when it builds a scene.
func TestNSGoMaterialsCompile(t *testing.T) {
	files := packFiles(t, TargetNSGo, testParams())
	src := fileNamed(t, files, NSGoShader)
	fileNamed(t, files, NSGoWhite)
	var sentinel gpu.BindGroupLayout
	for style, name := range NSGoMaterials {
		m, err := resource.ParseAs[*resource.Material]([]byte(fileNamed(t, files, name)))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if m.Shader != nsgoPackDir+"/nsgo/"+NSGoShader || m.Filter != "linear" || m.Repeat == nil || !*m.Repeat {
			t.Errorf("%s: shader %q filter %q repeat %v", name, m.Shader, m.Filter, m.Repeat)
		}
		if m.Params.Scalars[NSGoStyleParam] != float32(style) {
			t.Errorf("%s: kiln_style %v, want %d", name, m.Params.Scalars[NSGoStyleParam], style)
		}
		wantTex := map[string]string{"kiln_base_texture": nsgoPackDir + "/nsgo/" + NSGoWhite, "kiln_toon_ramp": nsgoPackDir + "/toon_ramp.png", "kiln_rim_lut": nsgoPackDir + "/rim_lut.png", NSGoMatCapParam: nsgoPackDir + "/matcap.png", NSGoTAMParam: nsgoPackDir + "/tam.png"}
		for k, v := range wantTex {
			if m.Params.Textures[k].Path != v {
				t.Errorf("%s: texture %s %q, want %q", name, k, m.Params.Textures[k].Path, v)
			}
		}
		descs := nsgoParamDescs(m)
		var declared []string
		for _, d := range descs {
			declared = append(declared, d.Name)
			if !strings.Contains(src, "material."+d.Name) && !strings.Contains(src, "textureSampleLevel("+d.Name+", "+d.Name+"_sampler") {
				t.Errorf("%s: kiln_toon.wgsl never reads %s", name, d.Name)
			}
		}
		for _, p := range Names() {
			if slices.Contains(NSGoOutlineParameters, p.Name) == slices.Contains(declared, p.Name) {
				t.Errorf("%s: %s set %v", name, p.Name, slices.Contains(declared, p.Name))
			}
		}
		for _, n := range NSGoParameters {
			if !slices.Contains(declared, n) {
				t.Errorf("%s lacks %s", name, n)
			}
		}
		if m.Params.Colors["kiln_base_color"] != "#c08040" || m.Params.Scalars["kiln_bands"] != 4 || m.Params.Scalars["kiln_rim_strength"] != 0.75 || m.Params.Scalars["kiln_alpha_cutoff"] != 0.5 {
			t.Errorf("%s does not carry the parameters: %+v", name, m.Params)
		}
		check := func(src string) error {
			return render3d.CompileCheckDesc(render3d.CustomShaderDesc{Label: name, Language: render3d.ShaderWGSL, Source: src, Params: descs, CameraLayout: &sentinel, DrawLayout: &sentinel})
		}
		if err := check(src); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if style == NSGoToon {
			if err := check(strings.Replace(src, "kiln_hatch(tam, (1.0 - lit) * 4.0)", "kiln_hatch(tam)", 1)); err == nil {
				t.Error("CompileCheckDesc accepted a call with a missing argument")
			}
		}
	}
	// A pack outside any project names its files from the pack itself.
	plain, err := PackFiles(TargetNSGo, testParams(), ".")
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material]([]byte(fileNamed(t, plain, NSGoMaterials[NSGoHatch])))
	if err != nil {
		t.Fatal(err)
	}
	if m.Shader != "nsgo/"+NSGoShader || m.Params.Textures[NSGoTAMParam].Path != "tam.png" {
		t.Errorf("shader %q tam %q", m.Shader, m.Params.Textures[NSGoTAMParam].Path)
	}
	if _, err := NSGoMaterial(testParams(), 3, "s.wgsl", ".", "w.png"); err == nil {
		t.Error("style 3 accepted")
	}
}
