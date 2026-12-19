package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildMechAllClassesAndHierarchy(t *testing.T) {
	types := MechTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 mech classes, got %d: %v", len(types), types)
	}

	for _, mType := range types {
		t.Run(mType, func(t *testing.T) {
			sc, stats, err := BuildMech(MechSpec{
				Type:    mType,
				Palette: MechPaletteMilitary,
				Weapons: MechWeaponsStandard,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("BuildMech(%s): %v", mType, err)
			}
			if stats.Type != mType || stats.Palette != MechPaletteMilitary || stats.Weapons != MechWeaponsStandard {
				t.Fatalf("unexpected stats metadata: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", mType, stats)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: hasUVs=%v hasTangents=%v", mType, stats.HasUVs, stats.HasTangents)
			}

			// Verify Y = 0 grounding and default height match.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0", mType, stats.Bounds.Min[1])
			}
			wantH := DefaultMechHeight(mType)
			if math.Abs(stats.Bounds.Max[1]-wantH) > 1e-2 {
				t.Errorf("%s MaxY = %.6f, want %.2f", mType, stats.Bounds.Max[1], wantH)
			}

			// Verify outward unit normals, UVs, and tangents on every part.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s/%s part %d normals mismatch", mType, d.Object, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s/%s part %d UVs mismatch", mType, d.Object, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s/%s part %d tangents mismatch", mType, d.Object, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s/%s part %d normal %d not unit length: %.6f", mType, d.Object, pi, vi, nLen)
						}
					}
				}
			}

			// Verify all 5 distinct PBR materials are present.
			for _, matName := range []string{"armor", "frame", "piston", "emissive", "trim"} {
				if !slices.Contains(stats.Materials, matName) {
					t.Errorf("%s missing material %q in %v", mType, matName, stats.Materials)
				}
			}

			// Export to GLB and parse back with gltf.Load to verify articulated node hierarchy.
			glb, report, err := ExportMechGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportMechGLB(%s): %v", mType, err)
			}
			if len(glb) == 0 || report.Meshes <= 0 {
				t.Fatalf("unexpected GLB export report for %s: bytes=%d report=%+v", mType, len(glb), report)
			}

			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", mType, err)
			}
			nodeByName := make(map[string]int, len(doc.Nodes))
			for i, n := range doc.Nodes {
				nodeByName[n.Name] = i
			}

			wantCore := []string{"mech_root", "mech_pelvis", "mech_torso", "mech_head", "mech_arm_l", "mech_arm_r"}
			var wantLegs []string
			if mType == MechTypeSpiderWalker {
				wantLegs = []string{"mech_leg_fl", "mech_leg_fr", "mech_leg_bl", "mech_leg_br"}
			} else {
				wantLegs = []string{"mech_leg_l", "mech_leg_r"}
			}

			for _, name := range append(wantCore, wantLegs...) {
				if _, ok := nodeByName[name]; !ok {
					t.Fatalf("%s GLB missing articulated node %q (got nodes: %v)", mType, name, nodeByName)
				}
			}

			// Check parent -> child relationships.
			checkParent := func(parentName, childName string) {
				pIdx := nodeByName[parentName]
				cIdx := nodeByName[childName]
				if !slices.Contains(doc.Nodes[pIdx].Children, cIdx) {
					t.Errorf("%s: node %q (%d) is not a child of %q (%d); children=%v",
						mType, childName, cIdx, parentName, pIdx, doc.Nodes[pIdx].Children)
				}
			}
			checkParent("mech_root", "mech_pelvis")
			checkParent("mech_pelvis", "mech_torso")
			checkParent("mech_torso", "mech_head")
			checkParent("mech_torso", "mech_arm_l")
			checkParent("mech_torso", "mech_arm_r")
			for _, leg := range wantLegs {
				checkParent("mech_pelvis", leg)
			}
		})
	}
}

func TestBuildMechAllPalettes(t *testing.T) {
	palettes := MechPalettes()
	if len(palettes) != 6 {
		t.Fatalf("expected 6 palettes, got %d: %v", len(palettes), palettes)
	}

	armorColors := make(map[math3d.Vec4]string)
	for _, pal := range palettes {
		t.Run(pal, func(t *testing.T) {
			sc, stats, err := BuildMech(MechSpec{
				Type:    MechTypeAssault,
				Palette: pal,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("BuildMech palette %s: %v", pal, err)
			}
			if stats.Palette != pal {
				t.Fatalf("stats.Palette = %q, want %q", stats.Palette, pal)
			}
			var armorCol math3d.Vec4
			found := false
			for _, d := range sc.Built.Drawables {
				for _, p := range d.Parts {
					if p.Material.Name == "armor" {
						armorCol = p.Material.BaseColor
						found = true
						break
					}
				}
				if found {
					break
				}
			}
			if !found {
				t.Fatalf("palette %s missing armor material", pal)
			}
			if prev, dup := armorColors[armorCol]; dup {
				t.Errorf("palette %s shares identical armor BaseColor with %s", pal, prev)
			}
			armorColors[armorCol] = pal
		})
	}
}

func TestBuildMechWeaponsAndHeightOverride(t *testing.T) {
	weapons := MechWeaponsList()
	if len(weapons) != 4 {
		t.Fatalf("expected 4 weapon loadouts, got %d: %v", len(weapons), weapons)
	}

	triByWeapons := make(map[string]int)
	for _, w := range weapons {
		t.Run(w, func(t *testing.T) {
			_, stats, err := BuildMech(MechSpec{
				Type:    MechTypeAssault,
				Height:  12.0,
				Palette: MechPaletteObsidian,
				Weapons: w,
				Seed:    3,
			})
			if err != nil {
				t.Fatalf("BuildMech weapons=%s: %v", w, err)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("weapons=%s MinY = %.6f, want 0", w, stats.Bounds.Min[1])
			}
			if math.Abs(stats.Bounds.Max[1]-12.0) > 1e-2 {
				t.Errorf("weapons=%s MaxY = %.6f, want 12.0", w, stats.Bounds.Max[1])
			}
			triByWeapons[w] = stats.Triangles
		})
	}
	if triByWeapons[MechWeaponsHeavy] <= triByWeapons[MechWeaponsUnarmed] {
		t.Errorf("expected heavy loadout (%d tris) to have more triangles than unarmed (%d tris)",
			triByWeapons[MechWeaponsHeavy], triByWeapons[MechWeaponsUnarmed])
	}
}

func TestBuildMechDeterminismAndSceneYAML(t *testing.T) {
	spec := MechSpec{
		Type:    MechTypeSentinel,
		Height:  6.4,
		Palette: MechPaletteCrimson,
		Weapons: MechWeaponsStandard,
		Seed:    42,
	}
	scA, statsA, err := BuildMech(spec)
	if err != nil {
		t.Fatalf("BuildMech A: %v", err)
	}
	glbA, _, err := ExportMechGLB(scA, statsA)
	if err != nil {
		t.Fatalf("ExportMechGLB A: %v", err)
	}

	scB, statsB, err := BuildMech(spec)
	if err != nil {
		t.Fatalf("BuildMech B: %v", err)
	}
	glbB, _, err := ExportMechGLB(scB, statsB)
	if err != nil {
		t.Fatalf("ExportMechGLB B: %v", err)
	}

	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildMech/ExportMechGLB output is not deterministic")
	}

	yamlBytes, err := BuildMechSceneYAML("sentinel.glb", statsA)
	if err != nil {
		t.Fatalf("BuildMechSceneYAML: %v", err)
	}
	doc, err := sceneformat.ParseWith(yamlBytes, sceneformat.ParseOptions{File: "sentinel.scene.yaml"})
	if err != nil {
		t.Fatalf("sceneformat.ParseWith: %v", err)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
	if doc.Version != sceneformat.CurrentVersion {
		t.Errorf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
	}
}

func TestBuildMechValidationErrors(t *testing.T) {
	badSpecs := []MechSpec{
		{Type: "unknown-mech"},
		{Type: MechTypeScout, Palette: "neon-rainbow"},
		{Type: MechTypeScout, Weapons: "nuke"},
		{Type: MechTypeScout, Height: -3.0},
		{Type: MechTypeScout, Height: 200.0},
	}
	for _, sp := range badSpecs {
		if _, _, err := BuildMech(sp); err == nil {
			t.Errorf("BuildMech(%+v): expected error, got nil", sp)
		}
	}
}
