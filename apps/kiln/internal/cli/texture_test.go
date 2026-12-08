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
