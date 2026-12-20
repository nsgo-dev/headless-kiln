package clitests11

import (
	"bytes"
	"encoding/json"
	"image"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// tintTestGLB writes a three-slot panel: one part per material (Hull, Trim, Lamp), each a quad on its own UV island along the top half of the atlas.
func tintTestGLB(t *testing.T, path string) [3][3]uint8 {
	t.Helper()
	colors := [3][3]uint8{{150, 40, 35}, {230, 210, 90}, {40, 120, 200}}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("panel")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "panel"}
	for i, name := range []string{"Hull", "Trim", "Lamp"} {
		u0 := float32(i)*0.33 + 0.03
		u1 := u0 + 0.27
		var m render3d.Mesh
		for _, c := range [4][2]float32{{u0, 0.1}, {u1, 0.1}, {u1, 0.4}, {u0, 0.4}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: c[0], Z: c[1]})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: c[0], Y: c[1]})
		}
		m.Indices = []uint32{0, 1, 2, 0, 2, 3}
		lin := math3d.Vec4{W: 1}
		lin.X = float32(scenelighting.SRGBToLinear(float64(colors[i][0]) / 255))
		lin.Y = float32(scenelighting.SRGBToLinear(float64(colors[i][1]) / 255))
		lin.Z = float32(scenelighting.SRGBToLinear(float64(colors[i][2]) / 255))
		d.Parts = append(d.Parts, scenemodel.Part{Mesh: m, MeshID: uint32(i), Material: scenemodel.Material{Name: name, BaseColor: lin, Roughness: 0.5}, MaterialID: uint32(i)})
	}
	b := &scenemodel.Built{Layers: map[string]*scene3d.Node{"main": root}, Objects: map[string]*scene3d.Node{"panel": n}, Drawables: []*scenemodel.Drawable{d}, Meshes: 3, Materials: 3}
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WriteFile(path, data); err != nil {
		t.Fatal(err)
	}
	return colors
}

func tintReadPNG(t *testing.T, path string) *image.NRGBA {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	n := image.NewNRGBA(img.Bounds())
	draw.Draw(n, n.Rect, img, img.Bounds().Min, draw.Src)
	return n
}

func tintReadFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestTintmaskCLI bakes the panel's slots with a preset and checks the palette file, the variants and that each engine's material files name the parameters the palette lists.
func TestTintmaskCLI(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "panel.glb")
	colors := tintTestGLB(t, model)
	out := filepath.Join(dir, "tint")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"tintmask", "-size", "64", "-g", "Trim", "-r", "Hull", "-b", "Lamp", "-preset", "red=#c02020,,#101010", "-variants", "-o", out, "-json", model}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("tintmask exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var res clitintmask.TintmaskResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	if len(res.Channels) != 3 || res.Channels[1].Regions[0] != "Trim" || res.Channels[1].Default != "#e6d25a" || len(res.Diagnostics) != 0 {
		t.Fatalf("channels %+v diagnostics %+v", res.Channels, res.Diagnostics)
	}

	var pal clitintmask.TintPalette
	if err := json.Unmarshal([]byte(tintReadFile(t, filepath.Join(out, "panel.palette.json"))), &pal); err != nil {
		t.Fatal(err)
	}
	if len(pal.Presets) != 2 || pal.Presets[1].Colors["r"] != "#c02020" || pal.Presets[1].Colors["g"] != "#e6d25a" || pal.Presets[1].Colors["b"] != "#101010" {
		t.Fatalf("presets %+v", pal.Presets)
	}

	// The default variant gives back each slot's colour; the red preset recolours the hull only.
	def := tintReadPNG(t, filepath.Join(out, pal.Presets[0].Variant))
	red := tintReadPNG(t, filepath.Join(out, pal.Presets[1].Variant))
	for i, c := range colors {
		x := int(64 * (float32(i)*0.33 + 0.165))
		o := def.PixOffset(x, 16)
		for k := range 3 {
			if d := int(def.Pix[o+k]) - int(c[k]); d < -3 || d > 3 {
				t.Errorf("slot %d default variant %v, want %v", i, def.Pix[o:o+3], c)
				break
			}
		}
		if i == 1 && !bytes.Equal(red.Pix[o:o+4], def.Pix[o:o+4]) {
			t.Errorf("the red preset keeps the trim colour, got %v want %v", red.Pix[o:o+4], def.Pix[o:o+4])
		}
		if i == 0 && (red.Pix[o] < 150 || red.Pix[o+1] > 60) {
			t.Errorf("the red preset hull is %v", red.Pix[o:o+4])
		}
	}

	params := pal.Parameters
	files := map[string][]string{
		"unity/KilnTint.hlsl":         {"void KilnTint_float(", "void KilnTint_half(", params["unity"]["base"], params["unity"]["mask"], params["unity"]["primary"], params["unity"]["detail"]},
		"unreal/panel_tint.py":        {"import unreal", "MI_panel_default", "MI_panel_red", params["unreal"]["primary"], params["unreal"]["mask"], "TC_MASKS"},
		"godot/kiln_tint.gdshader":    {"shader_type spatial;", "uniform sampler2D " + params["godot"]["mask"], "uniform vec3 " + params["godot"]["accent"] + " : source_color"},
		"godot/panel_red.tres":        {"[gd_resource type=\"ShaderMaterial\"", "shader_parameter/" + params["godot"]["primary"] + " = Color(0.752941, 0.12549, 0.12549, 1)", "path=\"../panel_tintmask.png\""},
		"godot/panel_default.tres":    {"shader_parameter/" + params["godot"]["base"] + " = ExtResource(\"2_base\")"},
		"panel_tintmask.png":          nil,
		"panel_tintbase.png":          nil,
		"panel_default_basecolor.png": nil,
	}
	for name, wants := range files {
		text := tintReadFile(t, filepath.Join(out, name))
		for _, w := range wants {
			if w == "" || !strings.Contains(text, w) {
				t.Errorf("%s lacks %q", name, w)
			}
		}
	}
	// Every parameter the palette lists is declared by its engine's material file.
	for engine, file := range map[string]string{"unity": "unity/KilnTint.hlsl", "unreal": "unreal/panel_tint.py", "godot": "godot/kiln_tint.gdshader", "nsgo": "nsgo/kiln_tint.wgsl"} {
		text := tintReadFile(t, filepath.Join(out, file))
		for role, p := range params[engine] {
			if !strings.Contains(text, p) {
				t.Errorf("%s: %s parameter %s missing from %s", engine, role, p, file)
			}
		}
	}

	// A second run writes the same bytes.
	again := filepath.Join(dir, "again")
	if code := cliassetgraph.Run([]string{"tintmask", "-size", "64", "-g", "Trim", "-r", "Hull", "-b", "Lamp", "-preset", "red=#c02020,,#101010", "-variants", "-o", again, "-json", model}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("second run exit %d", code)
	}
	for _, name := range []string{"panel_tintmask.png", "panel_tintbase.png", "panel.palette.json", "unreal/panel_tint.py"} {
		if tintReadFile(t, filepath.Join(out, name)) != tintReadFile(t, filepath.Join(again, name)) {
			t.Errorf("%s differs between runs", name)
		}
	}
}

// TestTintmaskCLIUsage checks the flag combinations tintmask refuses.
func TestTintmaskCLIUsage(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "panel.glb")
	tintTestGLB(t, model)
	for _, args := range [][]string{
		{"-source", "bogus"},
		{"-source", "idmap"},
		{"-id-map", "x.png"},
		{"-none", "#000000"},
		{"-source", "vcolor", "-r", "red"},
		{"-preset", "red=#ff0000,#00ff00,#0000ff,#ffffff"},
		{"-preset", "default=#ff0000"},
		{"-r", "Hull", "-preset", "x=,#00ff00"},
		{"-r", "Nothing"},
		{"-size", "100"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append(append([]string{"tintmask", "-o", filepath.Join(dir, "out")}, args...), model), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage; %s", args, code, stderr.String())
		}
	}
}
