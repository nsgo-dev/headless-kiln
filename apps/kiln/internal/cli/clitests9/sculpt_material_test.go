package clitests9

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// TestSculptMaterialLookRoundTrip builds a sculpt whose materials set alpha, doubleSided, unlit and emissive, and checks the .glb carries each, by material name, through painting with vertex colours and with a baked colour atlas.
func TestSculptMaterialLookRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := `version: 1
resolution: 32
materials:
  - {name: veil, color: '#8080ff', alpha: 0.4, doubleSided: true}
  - {name: glint, color: '#ffffff', unlit: true, emissive: '#ff8000', emissiveStrength: 2}
primitives:
  - {shape: sphere, radius: 0.1}
  - {shape: sphere, pos: [0.12, 0, 0], radius: 0.06, material: veil}
  - {shape: sphere, pos: [-0.12, 0, 0], radius: 0.06, material: glint}
`
	if err := os.WriteFile(filepath.Join(dir, "m.sculpt.yaml"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, atlas := range []bool{false, true} {
		args := []string{"sculpt", filepath.Join(dir, "m.sculpt.yaml"), "-o", filepath.Join(dir, "m.glb"), "-json"}
		if atlas {
			args = append(args, "-color-texture", "512")
		}
		if code, out, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("sculpt: exit %d, stdout=%s stderr=%s", code, out, stderr)
		}
		gdoc, err := gltf.LoadFS(os.DirFS(dir), "m.glb")
		if err != nil {
			t.Fatal(err)
		}
		checkMaterialLooks(t, gdoc, atlas)
	}
}

// checkMaterialLooks checks the veil, glint and default materials of TestSculptMaterialLookRoundTrip's .glb, each sampling the colour atlas when atlas is set.
func checkMaterialLooks(t *testing.T, gdoc *gltf.Document, atlas bool) {
	t.Helper()
	mats := map[string]gltf.Material{}
	for _, m := range gdoc.Materials {
		mats[m.Name] = m
	}
	veil, ok := mats["m_veil"]
	if !ok {
		t.Fatalf("no veil material among %v", gdoc.Materials)
	}
	if atlas && veil.BaseColorTexture == nil {
		t.Errorf("with -color-texture the veil samples no texture")
	}
	if veil.AlphaMode != gltf.AlphaBlend || math.Abs(float64(veil.BaseColorFactor.W)-0.4) > 1e-6 || !veil.DoubleSided {
		t.Errorf("atlas %v: veil alphaMode %q alpha %v doubleSided %v, want BLEND 0.4 double-sided", atlas, veil.AlphaMode, veil.BaseColorFactor.W, veil.DoubleSided)
	}
	glint, ok := mats["m_glint"]
	if !ok {
		t.Fatalf("no glint material")
	}
	strength, err := glint.EmissiveStrength()
	if err != nil {
		t.Fatal(err)
	}
	// #ff8000 is linear [1, 0.216, 0] times 2.
	if e := glint.EmissiveFactor; math.Abs(float64(e.X*strength)-2) > 1e-3 || math.Abs(float64(e.Y*strength)-0.4325) > 2e-3 || e.Z != 0 || !glint.Unlit {
		t.Errorf("glint emissive %v x %v unlit %v, want [2 0.43 0] unlit", e, strength, glint.Unlit)
	}
	if def := mats["m_default"]; def.AlphaMode == gltf.AlphaBlend || def.Unlit || def.DoubleSided {
		t.Errorf("the default material took another material's look: %+v", def)
	}
}
