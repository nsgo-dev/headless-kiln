package clitests11

import (
	"encoding/json"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

func TestTextureStandaloneAndMaterialPreview(t *testing.T) {
	dir := t.TempDir()
	texDir := filepath.Join(dir, "leather_mat")

	code, out, errOut := clitest3.RunCLIForTest(t, "texture", "-preset", "leather", "-size", "128", "-seed", "5", "-o", texDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatalf("unmarshal texture result: %v\n%s", err, out)
	}
	if !tr.OK || tr.Preset != "leather" || tr.Size != 128 {
		t.Fatalf("unexpected texture result: %+v", tr)
	}
	for _, k := range []string{"basecolor", "normal", "orm"} {
		p := tr.MapFiles[k]
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected map %s at %s: %v", k, p, err)
		}
	}
	if _, err := os.Stat(tr.MaterialFile); err != nil {
		t.Fatalf("expected material file %s: %v", tr.MaterialFile, err)
	}

	// Render the generated *.material.yaml twice via kiln material and verify determinism.
	p1 := filepath.Join(dir, "preview1.png")
	p2 := filepath.Join(dir, "preview2.png")
	code1, out1, err1 := clitest3.RunCLIForTest(t, "material", tr.MaterialFile, "-size", "96x96", "-o", p1, "-json")
	if code1 != clicore.ExitOK {
		t.Fatalf("kiln material run 1 failed (exit %d): stdout=%s stderr=%s", code1, out1, err1)
	}
	code2, out2, err2 := clitest3.RunCLIForTest(t, "material", tr.MaterialFile, "-size", "96x96", "-o", p2, "-json")
	if code2 != clicore.ExitOK {
		t.Fatalf("kiln material run 2 failed (exit %d): stdout=%s stderr=%s", code2, out2, err2)
	}
	var m1, m2 climesh.MaterialResult
	if err := json.Unmarshal([]byte(out1), &m1); err != nil {
		t.Fatalf("unmarshal m1: %v", err)
	}
	if err := json.Unmarshal([]byte(out2), &m2); err != nil {
		t.Fatalf("unmarshal m2: %v", err)
	}
	if !m1.OK || m1.PixelSHA256 == "" || m1.PixelSHA256 != m2.PixelSHA256 {
		t.Fatalf("material preview not deterministic: m1=%+v m2=%+v", m1, m2)
	}
}

func TestMaterialPresetDeterministic(t *testing.T) {
	dir := t.TempDir()
	p1 := filepath.Join(dir, "metal1.png")
	p2 := filepath.Join(dir, "metal2.png")
	p3 := filepath.Join(dir, "wood.png")

	code, out1, errOut := clitest3.RunCLIForTest(t, "material", "-preset", "brushed-metal", "-tex-size", "128", "-size", "96x96", "-o", p1, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material -preset brushed-metal failed: %s %s", out1, errOut)
	}
	code, out2, errOut := clitest3.RunCLIForTest(t, "material", "-preset", "brushed-metal", "-tex-size", "128", "-size", "96x96", "-o", p2, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material -preset brushed-metal repeat failed: %s %s", out2, errOut)
	}
	code, out3, errOut := clitest3.RunCLIForTest(t, "material", "-preset", "wood", "-tex-size", "128", "-size", "96x96", "-o", p3, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("material -preset wood failed: %s %s", out3, errOut)
	}

	var r1, r2, r3 climesh.MaterialResult
	_ = json.Unmarshal([]byte(out1), &r1)
	_ = json.Unmarshal([]byte(out2), &r2)
	_ = json.Unmarshal([]byte(out3), &r3)
	if !r1.OK || r1.PixelSHA256 == "" || r1.PixelSHA256 != r2.PixelSHA256 {
		t.Fatalf("expected deterministic brushed-metal preview: r1=%q r2=%q", r1.PixelSHA256, r2.PixelSHA256)
	}
	if r1.PixelSHA256 == r3.PixelSHA256 {
		t.Fatalf("expected brushed-metal and wood shader-ball previews to differ, both had %s", r1.PixelSHA256)
	}
}

func TestTextureApplyToCADModelAndBakemapsPreset(t *testing.T) {
	dir := t.TempDir()
	cadPath := filepath.Join(dir, "plate.cad.yaml")
	cadYAML := `version: 1
name: armor_plate
units: m
parts:
  - name: plate
    primitive: box
    size: [0.4, 0.3, 0.12]
    modifiers:
      - op: bevel
        width: 0.02
`
	if err := os.WriteFile(cadPath, []byte(cadYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Apply procedural painted-metal directly to the CAD part via kiln texture.
	texGLB := filepath.Join(dir, "plate-painted.glb")
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", "-preset", "painted-metal", "-size", "128", cadPath, "-o", texGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture apply failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatalf("unmarshal texture apply: %v", err)
	}
	if !tr.OK || tr.Bytes == 0 {
		t.Fatalf("unexpected texture apply result: %+v", tr)
	}

	// Load the textured GLB via a standard NSGo Game scene and pkg/kiln.Load.
	scenePath := filepath.Join(dir, "check.scene.yaml")
	sceneYAML := `version: 4
name: CheckTextured
layers:
  - name: main
    objects:
      - id: cam
        "y": 0.4
        posZ: 1.4
        camera:
          fov: 40
          current: true
      - id: plate
        model: "plate-painted.glb"
`
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	if ksc, kds, kerr := kiln.LoadScene(scenePath, kiln.SceneOptions{}); kerr != nil || kiln.HasErrors(kds) || ksc == nil {
		t.Fatalf("pkg/kiln.LoadScene: err=%v diags=%v", kerr, kds)
	}
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v (diags=%v)", err, ds)
	}
	if sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("expected drawables in loaded textured GLB")
	}
	hasBase, hasNorm, hasORM := false, false, false
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			if p.Material.BaseColorTexture != nil {
				hasBase = true
			}
			if p.Material.NormalTexture != nil {
				hasNorm = true
			}
			if p.Material.MetallicRoughnessTexture != nil && p.Material.OcclusionTexture != nil {
				hasORM = true
			}
		}
	}
	if !hasBase || !hasNorm || !hasORM {
		t.Fatalf("expected embedded PBR maps in textured GLB: base=%v normal=%v orm=%v", hasBase, hasNorm, hasORM)
	}

	// 2. One-pass kiln bakemaps -material-preset painted-metal.
	bakedGLB := filepath.Join(dir, "plate-baked-painted.glb")
	mapsDir := filepath.Join(dir, "baked_maps")
	code, out, errOut = clitest3.RunCLIForTest(t, "bakemaps", "-material-preset", "painted-metal", "-size", "64", "-ao-samples", "8", "-maps-dir", mapsDir, "-o", bakedGLB, "-json", cadPath)
	if code != clicore.ExitOK {
		t.Fatalf("kiln bakemaps -material-preset failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var br clibakemaps.BakemapsResult
	if err := json.Unmarshal([]byte(out), &br); err != nil {
		t.Fatalf("unmarshal bakemaps result: %v", err)
	}
	if !br.OK || br.MaterialPreset != "painted-metal" || br.Bytes == 0 {
		t.Fatalf("unexpected bakemaps result: %+v", br)
	}
	if _, err := os.Stat(bakedGLB); err != nil {
		t.Fatalf("expected baked GLB %s: %v", bakedGLB, err)
	}
}

// TestTextureStackFile synthesizes a *.texture.yaml: every map lands beside a material that references the emissive map, the material renders, the stack applies to a model, and a broken file or a preset-only flag is refused.
func TestTextureStackFile(t *testing.T) {
	dir := t.TempDir()
	stack := filepath.Join(dir, "panel.texture.yaml")
	src := `version: 1
size: 64
color: '#6a7078'
metallic: 0.8
layers:
  - {name: plate, pattern: tiles, period: 2, gap: 0.04, height: 0.6}
  - {pattern: fbm, period: 6, color: ['#555b63', '#9aa1aa'], roughness: [0.3, 0.6]}
  - {pattern: sum, of: [cavity], levels: [0.2, 0.5], emissive: '#30c0ff'}
`
	if err := os.WriteFile(stack, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	outDir := filepath.Join(dir, "maps")
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", stack, "-o", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture %s: exit %d\n%s\n%s", stack, code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Texture != stack || tr.Preset != "" || tr.Size != 64 {
		t.Fatalf("unexpected result: %+v", tr)
	}
	for _, k := range []string{"basecolor", "normal", "orm", "height", "emissive"} {
		if want := filepath.Join(outDir, "panel_"+k+".png"); tr.MapFiles[k] != want {
			t.Errorf("map %s: %q, want %q", k, tr.MapFiles[k], want)
		}
	}
	mat, err := os.ReadFile(tr.MaterialFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mat), "emissiveMap:\n  texture: \"panel_emissive.png\"\n  strength: 1\n") {
		t.Errorf("material does not reference the emissive map:\n%s", mat)
	}
	if code, out, errOut := clitest3.RunCLIForTest(t, "material", tr.MaterialFile, "-size", "64x64", "-o", filepath.Join(dir, "m.png"), "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln material of the written material: exit %d\n%s\n%s", code, out, errOut)
	}

	glb := filepath.Join(dir, "box.glb")
	model := filepath.Join(dir, "box.cad.yaml")
	if err := os.WriteFile(model, []byte("version: 1\nparts:\n  - {name: box, primitive: box, size: [0.3, 0.3, 0.3]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := clitest3.RunCLIForTest(t, "texture", model, stack, "-o", glb, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln texture onto a model: exit %d\n%s\n%s", code, out, errOut)
	}

	for _, args := range [][]string{
		{"texture", stack, "-preset", "brick"},
		{"texture", stack, "-color", "#ff0000"},
		{"texture", stack, stack},
	} {
		if code, _, _ := clitest3.RunCLIForTest(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}

	bad := filepath.Join(dir, "bad.texture.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nlayers:\n  - {pattern: fbm}\n  - {pattern: marble}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = clitest3.RunCLIForTest(t, "texture", bad, "-o", filepath.Join(dir, "bad"), "-json")
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatal(err)
	}
	if code == clicore.ExitOK || tr.OK || len(tr.Diagnostics) != 1 || tr.Diagnostics[0].Line != 4 || !strings.Contains(tr.Diagnostics[0].Message, "marble") {
		t.Errorf("broken stack: exit %d, %+v", code, tr.Diagnostics)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad")); !os.IsNotExist(err) {
		t.Error("a broken stack wrote maps")
	}
}

// TestTextureLevelKitPresets synthesizes each preset added with the layer stack through the CLI.
func TestTextureLevelKitPresets(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"brick", "tiles", "planks", "cobblestone", "metal-plate", "stylized-flat", "stylized-toon", "concrete", "bark", "sand-ripples", "hex-scifi"} {
		if code, out, errOut := clitest3.RunCLIForTest(t, "texture", "-preset", p, "-size", "64", "-o", filepath.Join(dir, p), "-json"); code != clicore.ExitOK {
			t.Errorf("kiln texture -preset %s: exit %d\n%s\n%s", p, code, out, errOut)
		}
	}
}

// TestTextureTileSize puts a preset on a 2 m wall at a world scale and previews it, stretches it over the atlas at -tile-size 0, writes a triplanar material NSGo Game loads, and accepts a non-square size.
func TestTextureTileSize(t *testing.T) {
	dir := t.TempDir()
	model := filepath.Join(dir, "wall.cad.yaml")
	if err := os.WriteFile(model, []byte("version: 1\nparts:\n  - {name: wall, primitive: box, size: [2, 1, 0.01]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tiled := filepath.Join(dir, "tiled.glb")
	// The preview also renders a CAD file's scene, whose material IDs start at 1.
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", model, "-preset", "brick", "-size", "128x64", "-tile-size", "0.5", "-o", tiled, "-preview", filepath.Join(dir, "tiled.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture -tile-size: exit %d\n%s\n%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatal(err)
	}
	if tr.Size != 128 || tr.Height != 64 || tr.TileSize != 0.5 {
		t.Errorf("result %+v, want 128x64 at a 0.5 m tile", tr)
	}
	// A 128x64 tile 0.5 m wide is 0.25 m tall, so the 2 m x 1 m face spans 4 x 4 repeats.
	if du, dv := clitest3.GlbUVSpan(t, tiled); math.Abs(float64(du-4)) > 0.05 || math.Abs(float64(dv-4)) > 0.05 {
		t.Errorf("tiled wall spans %v x %v repeats, want 4 x 4", du, dv)
	}
	atlas := filepath.Join(dir, "atlas.glb")
	if code, out, errOut := clitest3.RunCLIForTest(t, "texture", model, "-preset", "brick", "-size", "64", "-tile-size", "0", "-o", atlas); code != clicore.ExitOK {
		t.Fatalf("kiln texture -tile-size 0: exit %d\n%s\n%s", code, out, errOut)
	}
	if du, dv := clitest3.GlbUVSpan(t, atlas); du > 1 || dv > 1 {
		t.Errorf("atlas UVs span %v x %v, want within the unit square", du, dv)
	}

	maps := filepath.Join(dir, "maps")
	if code, out, errOut := clitest3.RunCLIForTest(t, "texture", "-preset", "stone", "-size", "64", "-tile-size", "2", "-triplanar", "-o", maps, "-json"); code != clicore.ExitOK {
		t.Fatalf("kiln texture -triplanar: exit %d\n%s\n%s", code, out, errOut)
	}
	mat := filepath.Join(maps, "stone.material.yaml")
	raw, err := os.ReadFile(mat)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "uv:\n  triplanar: true\n  scale: [0.5, 0.5]\n") {
		t.Errorf("material has no triplanar uv block:\n%s", raw)
	}
	if code, out, errOut := clitest3.RunCLIForTest(t, "material", mat, "-size", "64x64", "-o", filepath.Join(dir, "m.png")); code != clicore.ExitOK {
		t.Fatalf("kiln material of the triplanar material: exit %d\n%s\n%s", code, out, errOut)
	}

	ao := filepath.Join(maps, "stone_orm.png")
	for _, args := range [][]string{
		{"texture", "-size", "8192"},
		{"texture", "-size", "64x100"},
		{"texture", "-tile-size", "-1"},
		{"texture", "-triplanar", "-tile-size", "0"},
		{"texture", model, "-ao", ao, "-tile-size", "1"},
	} {
		if code, _, _ := clitest3.RunCLIForTest(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}

// TestTexturePbrtex runs kiln pbrtex -style hex-scifi -wear 0.6 -tint '#ff8040' -directx as its merge note says: the texture wears by its own height, and the tools named after it give the tinted colour, the DirectX normal map and the separate maps.
func TestTexturePbrtex(t *testing.T) {
	dir := t.TempDir()
	run := func(args ...string) string {
		t.Helper()
		code, out, errOut := clitest3.RunCLIForTest(t, args...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d\n%s\n%s", args, code, out, errOut)
		}
		return out
	}
	var worn climesh.TextureResult
	if err := json.Unmarshal([]byte(run("texture", "-preset", "hex-scifi", "-size", "64", "-edge-wear", "0.6", "-crevice-grime", "0.6", "-o", dir, "-json")), &worn); err != nil {
		t.Fatal(err)
	}
	if worn.MeanWear == 0 || worn.MeanGrime == 0 {
		t.Errorf("the texture wears %v and soils %v", worn.MeanWear, worn.MeanGrime)
	}
	at := func(name string) color.NRGBA {
		t.Helper()
		img, err := climesh.DecodeImageFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		return color.NRGBAModel.Convert(img.At(9, 5)).(color.NRGBA)
	}
	run("texcolorgrade", "-tint-strength", "1", "-tint-color", "#ff8040", "-o", filepath.Join(dir, "tinted.png"), filepath.Join(dir, "hex-scifi_basecolor.png"))
	if a, b := at("hex-scifi_basecolor.png"), at("tinted.png"); b.R != a.R || math.Abs(float64(b.G)-float64(a.G)*128/255) > 1 || math.Abs(float64(b.B)-float64(a.B)*64/255) > 1 {
		t.Errorf("tinted %v is %v", a, b)
	}
	run("texnormalfix", "-in", filepath.Join(dir, "hex-scifi_normal.png"), "-flip-y", "-o", filepath.Join(dir, "directx.png"))
	if a, b := at("hex-scifi_normal.png"), at("directx.png"); math.Abs(float64(a.G)+float64(b.G)-255) > 2 || math.Abs(float64(a.R)-float64(b.R)) > 2 {
		t.Errorf("the DirectX normal of %v is %v", a, b)
	}
	run("texunpack", "-preset", "orm", "-in", filepath.Join(dir, "hex-scifi_orm.png"), "-out-dir", dir)
	orm := at("hex-scifi_orm.png")
	for i, name := range []string{"ao", "roughness", "metallic"} {
		if got, want := at("hex-scifi_orm_"+name+".png").R, []uint8{orm.R, orm.G, orm.B}[i]; got != want {
			t.Errorf("%s is %d, want %d", name, got, want)
		}
	}
}

// TestTextureLibraryPresets writes a preset of the material library as the maps every preset gives, applies it to a model and holds the flags it has no use for.
func TestTextureLibraryPresets(t *testing.T) {
	dir := t.TempDir()
	run := func(want int, args ...string) (tr climesh.TextureResult) {
		t.Helper()
		code, out, stderr := clitest3.RunCLIForTest(t, append([]string{"texture", "-json"}, args...)...)
		if code != want {
			t.Fatalf("kiln texture %v: exit %d, want %d\n%s%s", args, code, want, out, stderr)
		}
		if err := json.Unmarshal([]byte(out), &tr); err != nil {
			t.Fatalf("%v: %v", args, err)
		}
		return tr
	}

	tr := run(clicore.ExitOK, "-preset", "rust", "-size", "48x32", "-wear", "0.5", "-scale", "2", "-o", filepath.Join(dir, "rust"))
	lib := tr.Library
	if tr.Preset != "rust" || tr.Size != 48 || tr.Height != 32 || lib == nil || lib.Description == "" || lib.Wear != 0.5 || lib.NormalStrength != 2.5 || lib.Metallic.Max <= lib.Metallic.Min || len(tr.MapFiles) != 4 {
		t.Fatalf("rust: %+v, library %+v", tr, lib)
	}
	if yaml, err := os.ReadFile(tr.MaterialFile); err != nil || !strings.Contains(string(yaml), "rust_basecolor.png") {
		t.Errorf("material file %s: %v\n%s", tr.MaterialFile, err, yaml)
	}

	cad := filepath.Join(dir, "box.cad.yaml")
	if err := os.WriteFile(cad, []byte("version: 1\nname: box\nunits: m\nparts:\n  - {name: box, primitive: box, size: [1, 1, 1]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if tr := run(clicore.ExitOK, "-preset", "snow", "-size", "32", cad, "-o", filepath.Join(dir, "box.glb")); tr.Bytes == 0 {
		t.Errorf("snow on a box: %+v", tr)
	}

	out := filepath.Join(dir, "x")
	for _, c := range []struct {
		flag string
		args []string
	}{
		{"-edge-wear", []string{"-preset", "rust", "-edge-wear", "0.5", "-o", out}},
		{"-scale", []string{"-preset", "rust", "-scale", "1.5", "-o", out}},
		{"-bump", []string{"-preset", "rust", "-bump", "0", "-o", out}},
		{"-wear", []string{"-preset", "rust", "-wear", "2", "-o", out}},
		{"-size", []string{"-preset", "rust", "-size", "8", "-o", out}},
		{"-size", []string{"-preset", "brick", "-size", "48", "-o", out}},
		{"-crevice-grime", []string{"-preset", "brick", "-wear", "0.5", "-o", out}},
		{"-bake-3d", []string{"-preset", "rust", "-bake-3d", cad, "-o", out}},
		{"asphalt", []string{"-preset", "lava", "-o", out}},
		{"-size", []string{"-list", "-size", "64"}},
	} {
		if tr := run(clicore.ExitUsage, c.args...); !strings.Contains(tr.Error, c.flag) {
			t.Errorf("%v: error %q does not name %s", c.args, tr.Error, c.flag)
		}
	}

	if _, list, _ := clitest3.RunCLIForTest(t, "texture", "-list"); !strings.Contains(list, "brushed-metal\n") || !strings.Contains(list, "Oxidized flaking iron rust") {
		t.Errorf("kiln texture -list:\n%s", list)
	}
}
