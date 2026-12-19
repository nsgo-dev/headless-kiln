package clitests2

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/pkg/kiln"
)

func TestAssembleHybridSculptAndCAD(t *testing.T) {
	dir := t.TempDir()

	// 1. Organic skinned sculpt body with spine, head, and shoulder_l bones.
	sculptPath := filepath.Join(dir, "hero_body.sculpt.yaml")
	sculptYAML := `version: 1
name: hero_body
resolution: 24
materials:
  - name: skin
    color: "#d9a98b"
    roughness: 0.65
bones:
  - name: spine
    head: [0, 0, 0]
    tail: [0, 0.7, 0]
  - name: head
    parent: spine
    head: [0, 0.7, 0]
    tail: [0, 1.05, 0]
  - name: shoulder_l
    parent: spine
    head: [0.28, 0.55, 0]
    tail: [0.55, 0.50, 0]
primitives:
  - shape: capsule
    a: [0, 0.05, 0]
    b: [0, 0.65, 0]
    radius: 0.24
    material: skin
  - shape: sphere
    pos: [0, 0.88, 0]
    radius: 0.20
    k: 0.06
    material: skin
`
	if err := os.WriteFile(sculptPath, []byte(sculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 2. Hard-surface CAD pauldron.
	pauldronPath := filepath.Join(dir, "pauldron.cad.yaml")
	pauldronYAML := `version: 1
name: pauldron
units: m
parts:
  - name: plate
    primitive: box
    size: [0.22, 0.14, 0.24]
    modifiers:
      - op: bevel
        width: 0.02
`
	if err := os.WriteFile(pauldronPath, []byte(pauldronYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Hard-surface CAD helmet visor.
	visorPath := filepath.Join(dir, "visor.cad.yaml")
	visorYAML := `version: 1
name: visor
units: m
parts:
  - name: crest
    primitive: cylinder
    radius: 0.14
    height: 0.08
    segments: 16
`
	if err := os.WriteFile(visorPath, []byte(visorYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Hybrid assembly recipe combining organic sculpt + CAD armor + procedural PBR materials.
	asmPath := filepath.Join(dir, "hero.assembly.yaml")
	asmYAML := `version: 1
name: armored_hero
materials:
  armor_paint:
    preset: painted-metal
    size: 128
    color: "#36506c"
    edgeWear: 0.7
    creviceGrime: 0.4
  visor_metal:
    preset: brushed-metal
    size: 128
parts:
  - id: body
    sculpt: hero_body.sculpt.yaml
    material: leather
    texSize: 128
  - id: pauldron_l
    cad: pauldron.cad.yaml
    attachTo: shoulder_l
    pos: [0.05, 0.08, 0]
    material: armor_paint
  - id: visor
    cad: visor.cad.yaml
    attachTo: head
    pos: [0, 0.18, 0.05]
    material: visor_metal
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	outGLB := filepath.Join(dir, "armored_hero.glb")
	outScene := filepath.Join(dir, "armored_hero.scene.yaml")

	code, out, errOut := clitest3.RunCLIForTest(t, "assemble", "-o", outGLB, "-scene", outScene, "-json", asmPath)
	if code != clicore.ExitOK {
		t.Fatalf("kiln assemble failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var ar cliassemble2.AssembleResult
	if err := json.Unmarshal([]byte(out), &ar); err != nil {
		t.Fatalf("unmarshal assembleResult: %v\n%s", err, out)
	}
	if !ar.OK || ar.Bytes == 0 || len(ar.Parts) != 3 {
		t.Fatalf("unexpected assemble result: %+v", ar)
	}
	if ar.Skins != 1 || ar.Joints != 3 {
		t.Fatalf("expected 1 skin with 3 joints preserved, got skins=%d joints=%d", ar.Skins, ar.Joints)
	}
	if len(ar.Attachments) != 2 {
		t.Fatalf("expected 2 bone attachments, got %+v", ar.Attachments)
	}

	// Verify kiln check passes cleanly on the generated standard *.scene.yaml.
	code, checkOut, checkErr := clitest3.RunCLIForTest(t, "check", outScene, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln check failed (exit %d): stdout=%s stderr=%s", code, checkOut, checkErr)
	}

	// Verify pkg/kiln.LoadScene and pkg/kiln.LoadModel load the hybrid asset cleanly.
	if ksc, kds, kerr := kiln.LoadScene(outScene, kiln.SceneOptions{}); kerr != nil || kiln.HasErrors(kds) || ksc == nil {
		t.Fatalf("pkg/kiln.LoadScene: err=%v diags=%v", kerr, kds)
	}
	if km, kds, kerr := kiln.LoadModel(outGLB, kiln.ModelOptions{}); kerr != nil || kiln.HasErrors(kds) || km == nil {
		t.Fatalf("pkg/kiln.LoadModel: err=%v diags=%v", kerr, kds)
	}
	sc, ds, err := sceneclothedit1.Load(outScene, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("scene.Load: %v (diags=%v)", err, ds)
	}
	if diag.HasErrors(ds) {
		t.Fatalf("pkg/kiln.Load reported errors: %v", ds)
	}
	// Verify glTF skin is preserved on the loaded skinned drawable (Built.Skins holds envelope skins only).
	var loadedSkins int
	var loadedJoints int
	seenSkin := map[any]bool{}
	for _, d := range sc.Built.Drawables {
		if d != nil && d.Skin != nil && !seenSkin[d.Skin] {
			seenSkin[d.Skin] = true
			loadedSkins++
			loadedJoints += len(d.Skin.Joints)
		}
	}
	if loadedSkins != 1 || loadedJoints != 3 {
		t.Fatalf("expected 1 skin with 3 joints in loaded GLB scene, got skins=%d joints=%d", loadedSkins, loadedJoints)
	}

	// Verify CAD parts are attached under skeleton bone nodes in the loaded glTF hierarchy.
	rootNode := sc.Built.Layers["main"]
	shoulderNode := rootNode.FindByName("shoulder_l")
	headNode := rootNode.FindByName("head")
	if shoulderNode == nil || headNode == nil {
		t.Fatalf("expected skeleton bone nodes shoulder_l and head in loaded GLB")
	}
	if shoulderNode.FindByName("pauldron_l") == nil {
		t.Fatalf("expected pauldron_l to be attached under shoulder_l bone node")
	}
	if headNode.FindByName("visor") == nil {
		t.Fatalf("expected visor to be attached under head bone node")
	}

	// Verify embedded PBR textures are present on the loaded hybrid asset.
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
		t.Fatalf("expected embedded PBR maps in assembled GLB: base=%v normal=%v orm=%v", hasBase, hasNorm, hasORM)
	}

	// Verify kiln render renders the assembled scene cleanly.
	renderPNG := filepath.Join(dir, "hero-render.png")
	code, rOut, rErr := clitest3.RunCLIForTest(t, "render", outScene, "-size", "96x96", "-o", renderPNG, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln render failed (exit %d): stdout=%s stderr=%s", code, rOut, rErr)
	}
	if _, err := os.Stat(renderPNG); err != nil {
		t.Fatalf("expected rendered PNG %s: %v", renderPNG, err)
	}
}

// TestAssemblePreviewMultiMaterial renders the studio -preview of an assembly whose parts carry more than one material.
func TestAssemblePreviewMultiMaterial(t *testing.T) {
	dir := t.TempDir()
	clitest2.WriteFile(t, filepath.Join(dir, "panel.cad.yaml"), clitest1.InternalTestBakeCADYAML)
	asmPath := filepath.Join(dir, "combo.assembly.yaml")
	clitest2.WriteFile(t, asmPath, "version: 1\nname: combo\nparts:\n  - id: base\n    cad: panel.cad.yaml\n")
	preview := filepath.Join(dir, "combo.png")
	code, stdout, stderr := clitest1.RunCapture(t, "assemble", asmPath, "-o", filepath.Join(dir, "combo.glb"), "-preview", preview, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("assemble -preview: exit %d, stderr=%s\n%s", code, stderr, stdout)
	}
	if _, err := os.Stat(preview); err != nil {
		t.Fatalf("assemble preview missing: %v", err)
	}
}
