package clitests2

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneassembly"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestAssembleGarmentConformTransferSkinAndExclude(t *testing.T) {
	dir := t.TempDir()

	// 1. Build a rigged multi-material character GLB (body + default shirt) via kiln sculpt.
	heroSculptPath := filepath.Join(dir, "hero.sculpt.yaml")
	heroSculptYAML := `version: 1
name: hero
resolution: 28
materials:
  - name: Body_SKIN
    color: "#f2d6c4"
    roughness: 0.65
  - name: Default_CLOTH
    color: "#e6e6e6"
    roughness: 0.8
bones:
  - name: hips
    head: [0, 0.0, 0]
    tail: [0, 0.35, 0]
  - name: chest
    parent: hips
    head: [0, 0.35, 0]
    tail: [0, 0.72, 0]
  - name: head
    parent: chest
    head: [0, 0.72, 0]
    tail: [0, 1.0, 0]
groups:
  - name: shirt_shell
    surface: separate
primitives:
  - shape: capsule
    a: [0, 0.08, 0]
    b: [0, 0.68, 0]
    radius: 0.22
    material: Body_SKIN
  - shape: sphere
    pos: [0, 0.88, 0]
    radius: 0.16
    k: 0.04
    material: Body_SKIN
  - shape: capsule
    group: shirt_shell
    a: [0, 0.28, 0]
    b: [0, 0.62, 0]
    radius: 0.24
    material: Default_CLOTH
`
	if err := os.WriteFile(heroSculptPath, []byte(heroSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	heroGLB := filepath.Join(dir, "hero.glb")
	code, stdout, stderr := clitest3.RunCLIForTest(t, "sculpt", "-o", heroGLB, heroSculptPath)
	if code != clicore.ExitOK {
		t.Fatalf("sculpt hero failed (%d): %s %s", code, stdout, stderr)
	}

	// 2. Sculpt a tunic slightly intersecting the body (radius 0.19 < body 0.22) so conformTo must push it out.
	tunicSculptPath := filepath.Join(dir, "tunic.sculpt.yaml")
	tunicSculptYAML := `version: 1
name: tunic
resolution: 24
color: "#3f62a8"
primitives:
  - shape: capsule
    a: [0, 0.15, 0]
    b: [0, 0.58, 0]
    radius: 0.19
`
	if err := os.WriteFile(tunicSculptPath, []byte(tunicSculptYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3. Assembly hiding Default_CLOTH, conforming tunic outward by 0.015m, and transferring hero's skin.
	asmPath := filepath.Join(dir, "dressed.assembly.yaml")
	asmYAML := `version: 1
name: dressed_hero
parts:
  - id: hero
    model: hero.glb
    hideMaterials:
      - Default_CLOTH
  - id: tunic
    sculpt: tunic.sculpt.yaml
    conformTo: hero
    conformOffset: 0.015
    transferSkinFrom: hero
`
	if err := os.WriteFile(asmPath, []byte(asmYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	// 3a. Verify hideMaterials actually drops Default_CLOTH primitives compared to an unfiltered import.
	unfilteredPath := filepath.Join(dir, "unfiltered.assembly.yaml")
	unfilteredYAML := `version: 1
name: unfiltered_hero
parts:
  - id: hero
    model: hero.glb
`
	if err := os.WriteFile(unfilteredPath, []byte(unfilteredYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	code, unfOut, unfErr := clitest3.RunCLIForTest(t, "assemble", "-o", filepath.Join(dir, "unf.glb"), "-json", unfilteredPath)
	if code != clicore.ExitOK {
		t.Fatalf("assemble unfiltered failed (%d): %s\n%s", code, unfOut, unfErr)
	}
	var unfRes cliassemble2.AssembleResult
	if err := json.Unmarshal([]byte(unfOut), &unfRes); err != nil {
		t.Fatalf("decode unfiltered assemble JSON: %v", err)
	}

	// 3b. Full preview assembly (hero with Default_CLOTH hidden + fitted skinned tunic).
	fullGLB := filepath.Join(dir, "full.glb")
	code, stdout, stderr = clitest3.RunCLIForTest(t, "assemble", "-o", fullGLB, "-json", asmPath)
	if code != clicore.ExitOK {
		t.Fatalf("assemble full failed (%d): %s\n%s", code, stdout, stderr)
	}
	var fullRes cliassemble2.AssembleResult
	if err := json.Unmarshal([]byte(stdout), &fullRes); err != nil {
		t.Fatalf("decode full assemble JSON: %v\n%s", err, stdout)
	}
	if fullRes.Skins != 1 || fullRes.Joints != 3 {
		t.Fatalf("full assembly skins=%d joints=%d, want 1 skin and 3 joints", fullRes.Skins, fullRes.Joints)
	}
	if len(fullRes.Parts) != 2 || !fullRes.Parts[1].Skinned {
		t.Fatalf("expected 2 parts with tunic skinned, got %+v", fullRes.Parts)
	}
	if fullRes.Parts[0].Triangles >= unfRes.Parts[0].Triangles {
		t.Fatalf("hideMaterials did not drop Default_CLOTH: filtered=%d unfiltered=%d",
			fullRes.Parts[0].Triangles, unfRes.Parts[0].Triangles)
	}

	// 3c. Standalone garment export using -exclude hero (keeps hero skeleton, omits hero mesh!).
	garmentGLB := filepath.Join(dir, "garment_only.glb")
	code, stdout, stderr = clitest3.RunCLIForTest(t, "assemble", "-exclude", "hero", "-o", garmentGLB, "-json", asmPath)
	if code != clicore.ExitOK {
		t.Fatalf("assemble -exclude hero failed (%d): %s\n%s", code, stdout, stderr)
	}
	var gRes cliassemble2.AssembleResult
	if err := json.Unmarshal([]byte(stdout), &gRes); err != nil {
		t.Fatalf("decode garment assemble JSON: %v\n%s", err, stdout)
	}
	if len(gRes.Parts) != 1 || gRes.Parts[0].ID != "tunic" || !gRes.Parts[0].Skinned {
		t.Fatalf("expected only skinned tunic in excluded export, got %+v", gRes.Parts)
	}
	if gRes.Triangles >= fullRes.Triangles {
		t.Fatalf("excluded garment triangles (%d) should be fewer than full assembly (%d)", gRes.Triangles, fullRes.Triangles)
	}

	// Parse garment_only.glb directly and verify:
	// (a) valid glTF skin with 3 joints (hips, chest, head)
	// (b) every garment vertex carries normalized JOINTS_0/WEIGHTS_0
	// (c) conformTo pushed tunic vertices outward beyond the body cylinder radius (>= 0.225m).
	raw, err := os.ReadFile(garmentGLB)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load garment_only.glb: %v", err)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 3 {
		t.Fatalf("garment GLB skins=%d joints=%d, want 1 and 3", len(doc.Skins), len(doc.Skins[0].Joints))
	}
	if len(doc.Meshes) == 0 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("garment GLB has no meshes")
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Joints0) != len(prim.Positions) || len(prim.Weights0) != len(prim.Positions) {
		t.Fatalf("garment GLB missing JOINTS_0/WEIGHTS_0: pos=%d joints=%d weights=%d",
			len(prim.Positions), len(prim.Joints0), len(prim.Weights0))
	}
	maxMidR := 0.0
	seenJoints := map[uint16]bool{}
	for i, p := range prim.Positions {
		w := prim.Weights0[i]
		j := prim.Joints0[i]
		sum := float64(w.X + w.Y + w.Z + w.W)
		if math.Abs(sum-1.0) > 0.02 {
			t.Fatalf("vertex %d weights sum = %f, want ~1.0", i, sum)
		}
		if w.X > 0.1 {
			seenJoints[j[0]] = true
		}
		if p.Y >= 0.28 && p.Y <= 0.48 {
			r := math.Hypot(float64(p.X), float64(p.Z))
			if r > maxMidR {
				maxMidR = r
			}
		}
	}
	if len(seenJoints) < 2 {
		t.Fatalf("expected transferred weights across at least 2 joints (hips & chest), got %v", seenJoints)
	}
	if maxMidR < 0.22 {
		t.Fatalf("conformTo failed to push intersecting tunic outward: maxMidR=%.4f, want >= 0.22", maxMidR)
	}
}

func TestParseAssemblyGarmentValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		yaml string
	}{
		{
			name: "hideMaterials on non-model",
			yaml: `version: 1
name: bad1
parts:
  - id: a
    sculpt: a.sculpt.yaml
    hideMaterials: ["Shirt"]
`,
		},
		{
			name: "conformTo forward ref",
			yaml: `version: 1
name: bad2
parts:
  - id: a
    sculpt: a.sculpt.yaml
    conformTo: b
  - id: b
    model: b.glb
`,
		},
		{
			name: "transferSkinFrom with attachTo",
			yaml: `version: 1
name: bad3
parts:
  - id: hero
    model: hero.glb
  - id: tunic
    sculpt: tunic.sculpt.yaml
    attachTo: chest
    transferSkinFrom: hero
`,
		},
		{
			name: "negative conformOffset",
			yaml: `version: 1
name: bad4
parts:
  - id: hero
    model: hero.glb
  - id: tunic
    sculpt: tunic.sculpt.yaml
    conformTo: hero
    conformOffset: -0.01
`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, ds := sceneassembly.ParseAssembly("bad.assembly.yaml", []byte(tc.yaml)); len(ds) == 0 {
				t.Fatalf("expected validation error for %s, got none", tc.name)
			}
		})
	}
}
