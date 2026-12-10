package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
	"github.com/nsgo-dev/kiln-app/apps/kiln/pkg/kiln"
)

func runCLIForTest(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(args, strings.NewReader(""), &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestTextureStandaloneAndMaterialPreview(t *testing.T) {
	dir := t.TempDir()
	texDir := filepath.Join(dir, "leather_mat")

	code, out, errOut := runCLIForTest(t, "texture", "-preset", "leather", "-size", "128", "-seed", "5", "-o", texDir, "-json")
	if code != ExitOK {
		t.Fatalf("kiln texture failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr textureResult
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
	code1, out1, err1 := runCLIForTest(t, "material", tr.MaterialFile, "-size", "96x96", "-o", p1, "-json")
	if code1 != ExitOK {
		t.Fatalf("kiln material run 1 failed (exit %d): stdout=%s stderr=%s", code1, out1, err1)
	}
	code2, out2, err2 := runCLIForTest(t, "material", tr.MaterialFile, "-size", "96x96", "-o", p2, "-json")
	if code2 != ExitOK {
		t.Fatalf("kiln material run 2 failed (exit %d): stdout=%s stderr=%s", code2, out2, err2)
	}
	var m1, m2 materialResult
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

	code, out1, errOut := runCLIForTest(t, "material", "-preset", "brushed-metal", "-tex-size", "128", "-size", "96x96", "-o", p1, "-json")
	if code != ExitOK {
		t.Fatalf("material -preset brushed-metal failed: %s %s", out1, errOut)
	}
	code, out2, errOut := runCLIForTest(t, "material", "-preset", "brushed-metal", "-tex-size", "128", "-size", "96x96", "-o", p2, "-json")
	if code != ExitOK {
		t.Fatalf("material -preset brushed-metal repeat failed: %s %s", out2, errOut)
	}
	code, out3, errOut := runCLIForTest(t, "material", "-preset", "wood", "-tex-size", "128", "-size", "96x96", "-o", p3, "-json")
	if code != ExitOK {
		t.Fatalf("material -preset wood failed: %s %s", out3, errOut)
	}

	var r1, r2, r3 materialResult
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
	code, out, errOut := runCLIForTest(t, "texture", "-preset", "painted-metal", "-size", "128", cadPath, "-o", texGLB, "-json")
	if code != ExitOK {
		t.Fatalf("kiln texture apply failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr textureResult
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
	sc, ds, err := scene.Load(scenePath, scene.LoadOptions{})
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
	code, out, errOut = runCLIForTest(t, "bakemaps", "-material-preset", "painted-metal", "-size", "64", "-ao-samples", "8", "-maps-dir", mapsDir, "-o", bakedGLB, "-json", cadPath)
	if code != ExitOK {
		t.Fatalf("kiln bakemaps -material-preset failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var br bakemapsResult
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
	code, out, errOut := runCLIForTest(t, "texture", stack, "-o", outDir, "-json")
	if code != ExitOK {
		t.Fatalf("kiln texture %s: exit %d\n%s\n%s", stack, code, out, errOut)
	}
	var tr textureResult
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
	if code, out, errOut := runCLIForTest(t, "material", tr.MaterialFile, "-size", "64x64", "-o", filepath.Join(dir, "m.png"), "-json"); code != ExitOK {
		t.Fatalf("kiln material of the written material: exit %d\n%s\n%s", code, out, errOut)
	}

	glb := filepath.Join(dir, "box.glb")
	model := filepath.Join(dir, "box.cad.yaml")
	if err := os.WriteFile(model, []byte("version: 1\nparts:\n  - {name: box, primitive: box, size: [0.3, 0.3, 0.3]}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, out, errOut := runCLIForTest(t, "texture", model, stack, "-o", glb, "-json"); code != ExitOK {
		t.Fatalf("kiln texture onto a model: exit %d\n%s\n%s", code, out, errOut)
	}

	for _, args := range [][]string{
		{"texture", stack, "-preset", "brick"},
		{"texture", stack, "-color", "#ff0000"},
		{"texture", stack, stack},
	} {
		if code, _, _ := runCLIForTest(t, args...); code != ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, ExitUsage)
		}
	}

	bad := filepath.Join(dir, "bad.texture.yaml")
	if err := os.WriteFile(bad, []byte("version: 1\nlayers:\n  - {pattern: fbm}\n  - {pattern: marble}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runCLIForTest(t, "texture", bad, "-o", filepath.Join(dir, "bad"), "-json")
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatal(err)
	}
	if code == ExitOK || tr.OK || len(tr.Diagnostics) != 1 || tr.Diagnostics[0].Line != 4 || !strings.Contains(tr.Diagnostics[0].Message, "marble") {
		t.Errorf("broken stack: exit %d, %+v", code, tr.Diagnostics)
	}
	if _, err := os.Stat(filepath.Join(dir, "bad")); !os.IsNotExist(err) {
		t.Error("a broken stack wrote maps")
	}
}

// TestTextureLevelKitPresets synthesizes each preset added with the layer stack through the CLI.
func TestTextureLevelKitPresets(t *testing.T) {
	dir := t.TempDir()
	for _, p := range []string{"brick", "tiles", "planks", "cobblestone", "metal-plate", "stylized-flat", "stylized-toon"} {
		if code, out, errOut := runCLIForTest(t, "texture", "-preset", p, "-size", "64", "-o", filepath.Join(dir, p), "-json"); code != ExitOK {
			t.Errorf("kiln texture -preset %s: exit %d\n%s\n%s", p, code, out, errOut)
		}
	}
}
