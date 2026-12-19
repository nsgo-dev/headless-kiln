package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestWeaponGenAllTypesAndGLBExport(t *testing.T) {
	types := WeaponKitTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 weapon kit types, got %d: %v", len(types), types)
	}

	wantMats := map[string][]string{
		WeaponTypeSword:  {"metal", "guard", "grip"},
		WeaponTypeAxe:    {"metal", "guard", "grip", "wood"},
		WeaponTypeSpear:  {"metal", "guard", "grip", "wood"},
		WeaponTypeShield: {"metal", "guard", "grip", "wood"},
		WeaponTypeStaff:  {"metal", "guard", "grip", "wood", "emissive"},
		WeaponTypeBow:    {"guard", "grip", "wood"},
		WeaponTypeHammer: {"metal", "guard", "grip", "wood"},
		WeaponTypeDagger: {"metal", "guard", "grip"},
	}

	for _, weaponType := range types {
		t.Run(weaponType, func(t *testing.T) {
			sc, stats, err := BuildWeapon(WeaponSpec{Type: weaponType, Seed: 1})
			if err != nil {
				t.Fatalf("BuildWeapon(%s): %v", weaponType, err)
			}
			if stats.Type != weaponType {
				t.Fatalf("type = %q, want %q", stats.Type, weaponType)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", weaponType)
			}
			if !slices.Equal(stats.Materials, wantMats[weaponType]) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats[weaponType])
			}

			// Every weapon must have its grip-center origin (0, 0, 0) inside its bounds.
			if stats.Bounds.Min[0] > 0 || stats.Bounds.Max[0] < 0 {
				t.Errorf("%s X bounds [%.4f, %.4f] do not contain grip origin 0", weaponType, stats.Bounds.Min[0], stats.Bounds.Max[0])
			}
			if stats.Bounds.Min[1] >= 0 || stats.Bounds.Max[1] <= 0 {
				t.Errorf("%s Y bounds [%.4f, %.4f] do not straddle grip origin 0", weaponType, stats.Bounds.Min[1], stats.Bounds.Max[1])
			}
			if stats.Bounds.Min[2] > 0 || stats.Bounds.Max[2] < 0 {
				t.Errorf("%s Z bounds [%.4f, %.4f] do not contain grip origin 0", weaponType, stats.Bounds.Min[2], stats.Bounds.Max[2])
			}
			// Melee, polearm, and staff weapons point along +Y from the grip.
			if weaponType != WeaponTypeShield && weaponType != WeaponTypeBow {
				if stats.Bounds.Max[1] <= math.Abs(stats.Bounds.Min[1]) {
					t.Errorf("%s expected +Y weapon length (%.4f) > -Y handle length (%.4f)", weaponType, stats.Bounds.Max[1], math.Abs(stats.Bounds.Min[1]))
				}
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
			}
			for i, p := range parts {
				wantName := stats.Materials[i]
				if p.Material.Name != wantName {
					t.Errorf("part %d material name = %q, want %q", i, p.Material.Name, wantName)
				}
				if sc.MaterialNames[p.MaterialID] != wantName {
					t.Errorf("sc.MaterialNames[%d] = %q, want %q", p.MaterialID, sc.MaterialNames[p.MaterialID], wantName)
				}
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals count mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs count mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents count mismatch", i)
				}
				for vi, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
					}
				}
				if wantName == "emissive" {
					em := p.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Errorf("emissive material has zero Emissive vector: %+v", em)
					}
				}
				if (wantName == "metal" || wantName == "guard") && p.Material.Metallic <= 0.5 {
					t.Errorf("%s material metallic = %v, want > 0.5", wantName, p.Material.Metallic)
				}
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", weaponType, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestWeaponGenDeterminismSeedAndScale(t *testing.T) {
	spec := WeaponSpec{
		Type:          WeaponTypeStaff,
		Scale:         1.25,
		Seed:          42,
		MetalColor:    "#c2cbd4",
		GuardColor:    "#d4a84f",
		GripColor:     "#3b2314",
		WoodColor:     "#6f4623",
		EmissiveColor: "#66e0ff",
	}
	sc1, st1, err := BuildWeapon(spec)
	if err != nil {
		t.Fatalf("BuildWeapon 1: %v", err)
	}
	sc2, st2, err := BuildWeapon(spec)
	if err != nil {
		t.Fatalf("BuildWeapon 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs")
	}

	// Verify seed-driven variants (shield heater/round/kite, axe single/double-bit).
	for _, wt := range []string{WeaponTypeAxe, WeaponTypeShield, WeaponTypeDagger, WeaponTypeSword} {
		var first []byte
		differs := false
		for seed := int64(1); seed <= 6; seed++ {
			sc, _, err := BuildWeapon(WeaponSpec{Type: wt, Seed: seed})
			if err != nil {
				t.Fatalf("BuildWeapon(%s, seed=%d): %v", wt, seed, err)
			}
			glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s, seed=%d): %v", wt, seed, err)
			}
			if first == nil {
				first = glb
			} else if !bytes.Equal(first, glb) {
				differs = true
				break
			}
		}
		if !differs {
			t.Errorf("expected different seeds to produce distinct %s geometry", wt)
		}
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildWeapon(WeaponSpec{Type: WeaponTypeSword, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("sword 1x: %v", err)
	}
	_, stTwo, err := BuildWeapon(WeaponSpec{Type: WeaponTypeSword, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("sword 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-4 {
			t.Errorf("axis %d Min: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Min[axis], 2*stOne.Bounds.Min[axis])
		}
		if math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-4 {
			t.Errorf("axis %d Max: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Max[axis], 2*stOne.Bounds.Max[axis])
		}
	}
}

func TestWeaponGenValidation(t *testing.T) {
	badCases := []WeaponSpec{
		{Type: "lightsaber"},
		{Type: WeaponTypeSword, Scale: -1},
		{Type: WeaponTypeSword, Scale: math.NaN()},
		{Type: WeaponTypeSword, Scale: math.Inf(1)},
		{Type: WeaponTypeSword, MetalColor: "invalid"},
		{Type: WeaponTypeAxe, GuardColor: "#12"},
		{Type: WeaponTypeSpear, GripColor: "nothex"},
		{Type: WeaponTypeBow, WoodColor: "#zzzzzz"},
		{Type: WeaponTypeStaff, EmissiveColor: "#gggggg"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildWeapon(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
