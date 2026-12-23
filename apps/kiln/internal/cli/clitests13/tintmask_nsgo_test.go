package clitests13

import (
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenelighting"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// tintNSGoPanel writes a panel facing +Z of three quads side by side, one part per material (Hull, Trim, Lamp), each on its own UV island.
func tintNSGoPanel(t *testing.T, path string) {
	t.Helper()
	colors := [3][3]uint8{{150, 40, 35}, {230, 210, 90}, {40, 120, 200}}
	root := scene3d.NewNode("main")
	n := scene3d.NewNode("panel")
	_ = root.AddChild(n)
	d := &scenemodel.Drawable{Node: n, Object: "panel"}
	for i, name := range []string{"Hull", "Trim", "Lamp"} {
		x0 := -1.2 + float32(i)*0.825
		u0 := float32(i)*0.33 + 0.03
		var m render3d.Mesh
		for _, c := range [4][2]float32{{0, 0}, {1, 0}, {1, 1}, {0, 1}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: x0 + c[0]*0.75, Y: c[1] - 0.5})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: u0 + c[0]*0.27, Y: 0.9 - c[1]*0.8})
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
}

// tintNSGoScene is a scene looking at panel.glb drawn with material.
func tintNSGoScene(material string) string {
	return `version: 4
name: tint
layers:
  - name: main
    objects:
      - id: cam
        posZ: 3
        camera: {fov: 40, current: true}
      - id: panel
        model: panel.glb
        material: ` + material + "\n"
}

// tintNSGoRender writes the scene drawing the panel with material beside it and renders it at 64x36 on the CPU.
func tintNSGoRender(t *testing.T, dir, name, material string) *image.NRGBA {
	t.Helper()
	scene := filepath.Join(dir, name+".scene.yaml")
	if err := os.WriteFile(scene, []byte(tintNSGoScene(material)), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, name+".png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
	}
	return readNRGBA(t, out)
}

// TestTintmaskNSGoMaterial bakes the panel's slots inside an NSGo Game project and draws its red palette through the written WGSL material: NSGo Game loads the material with its shader, textures and colours, its unlit render matches the panel drawn unlit with the recoloured base colour kiln's own preview applies, and its lit render keeps the tint under the shader's light.
func TestTintmaskNSGoMaterial(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "game.yaml"), []byte("name: test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tintNSGoPanel(t, filepath.Join(dir, "panel.glb"))
	out := filepath.Join(dir, "tint")
	if code, stdout, stderr := clitest1.RunCapture(t, "tintmask", "-size", "64", "-r", "Hull", "-g", "Trim", "-b", "Lamp", "-preset", "red=#c02020,,#101010", "-variants", "-o", out, filepath.Join(dir, "panel.glb")); code != clicore.ExitOK {
		t.Fatalf("tintmask exit %d: %s %s", code, stderr, stdout)
	}

	// The material file names its shader and textures from the project root, with every channel's colour.
	data, err := os.ReadFile(filepath.Join(out, "nsgo", "panel_red.material.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Shader != "tint/nsgo/"+clitintmask.TintNSGoShaderFile || m.Params.Textures["tint_base"].Path != "tint/panel_tintbase.png" || m.Params.Textures["tint_mask"].Path != "tint/panel_tintmask.png" {
		t.Fatalf("shader %q textures %v", m.Shader, m.Params.Textures)
	}
	wantColors := map[string]string{"tint_primary": "#c02020", "tint_secondary": "#e6d25a", "tint_accent": "#101010", "tint_detail": "#ffffff"}
	for k, v := range wantColors {
		if m.Params.Colors[k] != v {
			t.Errorf("colour %s %q, want %q", k, m.Params.Colors[k], v)
		}
	}
	wgsl, err := os.ReadFile(filepath.Join(out, "nsgo", clitintmask.TintNSGoShaderFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"fn vs_main(", "fn fs_main(", "material.tint_primary", "material.tint_detail", "textureSample(tint_mask, tint_mask_sampler", "material." + clitintmask.TintNSGoAmbient} {
		if !strings.Contains(string(wgsl), w) {
			t.Errorf("%s lacks %q", clitintmask.TintNSGoShaderFile, w)
		}
	}

	// NSGo Game builds the panel with the material: every part draws through the shader, with both textures and the palette's colours.
	if err := os.WriteFile(filepath.Join(dir, "lit.scene.yaml"), []byte(tintNSGoScene("tint/nsgo/panel_red.material.yaml")), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := sceneclothedit1.Load(filepath.Join(dir, "lit.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil || s == nil || s.Built == nil {
		t.Fatalf("load scene: %v %v", err, ds)
	}
	parts := 0
	for _, d := range s.Built.Drawables {
		for _, p := range d.Parts {
			cs := p.Material.Shader
			if cs == nil || cs.Path != m.Shader {
				t.Fatalf("part of %s draws without %s: %+v", d.Object, m.Shader, cs)
			}
			parts++
			seen := map[string]bool{}
			for _, sp := range cs.Params {
				seen[sp.Name] = true
				switch sp.Kind {
				case render3d.ParamTexture:
					if sp.Texture == nil || sp.Texture.Image == nil {
						t.Errorf("texture %s did not load", sp.Name)
					}
				case render3d.ParamColor:
					want, _ := core.ParseColor(wantColors[sp.Name])
					if sp.Color != want {
						t.Errorf("colour %s %v, want %v", sp.Name, sp.Color, want)
					}
				}
			}
			for _, name := range []string{"tint_base", "tint_mask", "tint_primary", "tint_secondary", "tint_accent", "tint_detail", clitintmask.TintNSGoLightDir, clitintmask.TintNSGoAmbient} {
				if !seen[name] {
					t.Errorf("the shader params lack %s", name)
				}
			}
		}
	}
	if parts != 3 {
		t.Fatalf("%d parts draw through the shader, want 3", parts)
	}

	// Unlit (tint_ambient 1), the shader draws what the panel drawn unlit with the red variant, kiln's tinted preview of the palette, shows.
	m.Params.Scalars[clitintmask.TintNSGoAmbient] = 1
	unlitData, err := resource.Encode(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(out, "nsgo", "unlit.material.yaml"), unlitData, 0o644); err != nil {
		t.Fatal(err)
	}
	repeat := true
	variantData, err := resource.Encode(&resource.Material{Header: resource.NewHeader(resource.KindMaterial), Texture: "tint/panel_red_basecolor.png", Unlit: true, Filter: "linearMipmap", Repeat: &repeat})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "variant.material.yaml"), variantData, 0o644); err != nil {
		t.Fatal(err)
	}
	unlit := tintNSGoRender(t, dir, "unlit", "tint/nsgo/unlit.material.yaml")
	variant := tintNSGoRender(t, dir, "variant", "variant.material.yaml")
	lit := tintNSGoRender(t, dir, "lit", "tint/nsgo/panel_red.material.yaml")
	off, covered := 0, 0
	for o := 0; o < len(unlit.Pix); o += 4 {
		if variant.Pix[o] != variant.Pix[0] || variant.Pix[o+1] != variant.Pix[1] || variant.Pix[o+2] != variant.Pix[2] {
			covered++
		}
		for k := range 3 {
			if d := int(unlit.Pix[o+k]) - int(variant.Pix[o+k]); d < -6 || d > 6 {
				off++
				break
			}
		}
	}
	if covered < 64*36/4 {
		t.Fatalf("the panel covers %d pixels", covered)
	}
	if off > covered/50 {
		t.Errorf("%d of %d panel pixels differ by more than 6 between the NSGo Game shader unlit and the red variant", off, covered)
	}

	// Lit, the shader dims each slot by the same share, so the hull stays red and the lamp keeps its accent.
	hull, lamp := unlit.PixOffset(18, 18), unlit.PixOffset(46, 18)
	if l, u := lit.Pix[hull:hull+3], unlit.Pix[hull:hull+3]; l[0] >= u[0] || l[0] < u[0]/2 || l[0] <= 2*l[1] {
		t.Errorf("lit hull %v against unlit %v", l, u)
	}
	if l := lit.Pix[lamp : lamp+3]; l[0] > 40 || l[1] > 40 || l[2] > 40 {
		t.Errorf("lit lamp %v, want the dark accent", l)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests13", "testdata", "tintmask-nsgo.png"), lit, clitest1.PixelTolerance)
}
