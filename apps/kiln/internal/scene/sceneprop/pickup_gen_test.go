package sceneprop

import (
	"bytes"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestPickupGenAllTypesAndGLBRoundTrip(t *testing.T) {
	types := PickupTypes()
	if len(types) != 9 {
		t.Fatalf("expected 9 pickup types, got %d: %v", len(types), types)
	}

	for _, pt := range types {
		t.Run(pt, func(t *testing.T) {
			sc, stats, err := BuildPickup(PickupSpec{
				Type:   pt,
				Rarity: PickupRarityRare,
				Pivot:  PickupPivotBottom,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("BuildPickup(%s): %v", pt, err)
			}
			if stats.Type != pt {
				t.Fatalf("type = %q, want %q", stats.Type, pt)
			}
			if stats.Rarity != PickupRarityRare || stats.Pivot != PickupPivotBottom {
				t.Fatalf("unexpected rarity/pivot: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", pt)
			}
			if len(stats.Materials) < 2 {
				t.Fatalf("expected multiple materials on %s, got %v", pt, stats.Materials)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("bottom pivot MinY = %.6f, want 0", stats.Bounds.Min[1])
			}

			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
			}

			foundEmissive := false
			foundTrim := false
			for i, p := range parts {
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
				if p.Material.Name == "trim" {
					foundTrim = true
					if p.Material.Metallic < 0.8 {
						t.Errorf("trim material metallic = %v, want >= 0.8", p.Material.Metallic)
					}
				}
				if p.Material.Emissive.X > 0 || p.Material.Emissive.Y > 0 || p.Material.Emissive.Z > 0 {
					foundEmissive = true
				}
			}
			if !foundTrim {
				t.Errorf("%s missing rarity-tuned trim material", pt)
			}
			if !foundEmissive {
				t.Errorf("%s missing glowing emissive accent", pt)
			}

			// GLB export and round-trip parse.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", pt, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
			gdoc, err := gltf.LoadFS(fstest.MapFS{"pickup.glb": {Data: glb}}, "pickup.glb")
			if err != nil {
				t.Fatalf("gltf.LoadFS(%s): %v", pt, err)
			}
			if len(gdoc.Meshes) == 0 || len(gdoc.Materials) != len(parts) {
				t.Fatalf("round-trip GLB meshes=%d materials=%d (want %d)", len(gdoc.Meshes), len(gdoc.Materials), len(parts))
			}
			rtTris := 0
			for _, m := range gdoc.Meshes {
				for _, prim := range m.Primitives {
					if len(prim.Positions) == 0 || len(prim.Normals) != len(prim.Positions) || len(prim.TexCoords0) != len(prim.Positions) {
						t.Errorf("round-trip primitive missing attributes: pos=%d nrm=%d uv=%d", len(prim.Positions), len(prim.Normals), len(prim.TexCoords0))
					}
					rtTris += len(prim.Indices) / 3
				}
			}
			if rtTris != stats.Triangles {
				t.Errorf("round-trip triangles = %d, want %d", rtTris, stats.Triangles)
			}
		})
	}
}

func TestPickupGenAllRaritiesDistinctTrimAndEmissive(t *testing.T) {
	rarities := PickupRarities()
	if len(rarities) != 5 {
		t.Fatalf("expected 5 rarities, got %d: %v", len(rarities), rarities)
	}

	type sig struct {
		tr, tg, tb float32
		er, eg, eb float32
	}
	seen := make(map[sig]string, len(rarities))

	for _, rarity := range rarities {
		sc, stats, err := BuildPickup(PickupSpec{
			Type:   PickupTypeOrbRelic,
			Rarity: rarity,
			Seed:   1,
		})
		if err != nil {
			t.Fatalf("BuildPickup(rarity=%s): %v", rarity, err)
		}
		if stats.Rarity != rarity {
			t.Errorf("rarity = %q, want %q", stats.Rarity, rarity)
		}

		var s sig
		foundTrim, foundEmissive := false, false
		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "trim":
				foundTrim = true
				s.tr, s.tg, s.tb = p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z
			case "emissive":
				foundEmissive = true
				s.er, s.eg, s.eb = p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z
			}
		}
		if !foundTrim || !foundEmissive {
			t.Fatalf("rarity %s missing trim (%v) or emissive (%v)", rarity, foundTrim, foundEmissive)
		}
		if prev, dup := seen[s]; dup {
			t.Errorf("rarity %q shares identical trim/emissive PBR with %q", rarity, prev)
		}
		seen[s] = rarity
	}
}

func TestPickupGenPivotBottomVsCenter(t *testing.T) {
	for _, pt := range PickupTypes() {
		t.Run(pt, func(t *testing.T) {
			_, botSt, err := BuildPickup(PickupSpec{
				Type:   pt,
				Rarity: PickupRarityEpic,
				Pivot:  PickupPivotBottom,
				Seed:   2,
			})
			if err != nil {
				t.Fatalf("bottom: %v", err)
			}
			_, cenSt, err := BuildPickup(PickupSpec{
				Type:   pt,
				Rarity: PickupRarityEpic,
				Pivot:  PickupPivotCenter,
				Seed:   2,
			})
			if err != nil {
				t.Fatalf("center: %v", err)
			}

			if botSt.Vertices != cenSt.Vertices || botSt.Triangles != cenSt.Triangles {
				t.Fatalf("pivot changed mesh counts: bottom=(%d,%d) center=(%d,%d)",
					botSt.Vertices, botSt.Triangles, cenSt.Vertices, cenSt.Triangles)
			}
			if math.Abs(botSt.Bounds.Min[1]) > 1e-4 {
				t.Errorf("bottom pivot MinY = %.5f, want 0", botSt.Bounds.Min[1])
			}
			if botSt.Bounds.Max[1] <= 0 {
				t.Errorf("bottom pivot MaxY = %.5f, want > 0", botSt.Bounds.Max[1])
			}

			// Center pivot must place geometric bounding-box center at (0, 0, 0).
			for axis := range 3 {
				mid := 0.5 * (cenSt.Bounds.Min[axis] + cenSt.Bounds.Max[axis])
				if math.Abs(mid) > 1e-4 {
					t.Errorf("center pivot axis %d midpoint = %.6f (min=%.5f max=%.5f), want 0",
						axis, mid, cenSt.Bounds.Min[axis], cenSt.Bounds.Max[axis])
				}
				extBot := botSt.Bounds.Max[axis] - botSt.Bounds.Min[axis]
				extCen := cenSt.Bounds.Max[axis] - cenSt.Bounds.Min[axis]
				if math.Abs(extBot-extCen) > 1e-4 {
					t.Errorf("axis %d extent changed across pivots: bottom=%.5f center=%.5f", axis, extBot, extCen)
				}
			}
		})
	}
}

func TestPickupGenTreasureChestOpenChangesLidBounds(t *testing.T) {
	_, closedSt, err := BuildPickup(PickupSpec{
		Type:   PickupTypeTreasureChest,
		Rarity: PickupRarityLegendary,
		Pivot:  PickupPivotBottom,
		Open:   0.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("closed chest: %v", err)
	}
	_, halfSt, err := BuildPickup(PickupSpec{
		Type:   PickupTypeTreasureChest,
		Rarity: PickupRarityLegendary,
		Pivot:  PickupPivotBottom,
		Open:   0.5,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("half-open chest: %v", err)
	}
	_, openSt, err := BuildPickup(PickupSpec{
		Type:   PickupTypeTreasureChest,
		Rarity: PickupRarityLegendary,
		Pivot:  PickupPivotBottom,
		Open:   1.0,
		Seed:   1,
	})
	if err != nil {
		t.Fatalf("open chest: %v", err)
	}

	if closedSt.Triangles != openSt.Triangles || closedSt.Vertices != openSt.Vertices {
		t.Errorf("opening chest changed topology: closed=(%d,%d) open=(%d,%d)",
			closedSt.Vertices, closedSt.Triangles, openSt.Vertices, openSt.Triangles)
	}
	// Opening the hinged lid lifts its front lip upward (+Y) and swings it backward (-Z).
	if halfSt.Bounds.Max[1] <= closedSt.Bounds.Max[1]+0.05 {
		t.Errorf("expected half-open MaxY (%.4f) > closed MaxY (%.4f)", halfSt.Bounds.Max[1], closedSt.Bounds.Max[1])
	}
	if openSt.Bounds.Max[1] <= closedSt.Bounds.Max[1]+0.10 {
		t.Errorf("expected open MaxY (%.4f) > closed MaxY (%.4f)", openSt.Bounds.Max[1], closedSt.Bounds.Max[1])
	}
	if openSt.Bounds.Min[2] >= closedSt.Bounds.Min[2]-0.05 {
		t.Errorf("expected open MinZ (%.4f) < closed MinZ (%.4f)", openSt.Bounds.Min[2], closedSt.Bounds.Min[2])
	}
}

func TestPickupGenEmissiveControlAndDeterminism(t *testing.T) {
	spec := PickupSpec{
		Type:     PickupTypeGemCrystal,
		Rarity:   PickupRarityEpic,
		Pivot:    PickupPivotCenter,
		Emissive: 3.5,
		Scale:    1.25,
		Seed:     42,
	}
	sc1, st1, err := BuildPickup(spec)
	if err != nil {
		t.Fatalf("BuildPickup 1: %v", err)
	}
	sc2, st2, err := BuildPickup(spec)
	if err != nil {
		t.Fatalf("BuildPickup 2: %v", err)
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

	// Explicit Emissive=0 zeroes emissive vectors.
	scZero, stZero, err := BuildPickup(PickupSpec{
		Type:             PickupTypeHealthPotion,
		Rarity:           PickupRarityLegendary,
		Emissive:         0,
		EmissiveExplicit: true,
		Seed:             1,
	})
	if err != nil {
		t.Fatalf("emissive=0: %v", err)
	}
	if stZero.Emissive != 0 {
		t.Errorf("stats.Emissive = %v, want 0", stZero.Emissive)
	}
	for _, p := range scZero.Built.Drawables[0].Parts {
		if p.Material.Emissive.X != 0 || p.Material.Emissive.Y != 0 || p.Material.Emissive.Z != 0 {
			t.Errorf("expected zero emissive on %s when Emissive=0, got %+v", p.Material.Name, p.Material.Emissive)
		}
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildPickup(PickupSpec{Type: PickupTypeMedkit, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("medkit 1x: %v", err)
	}
	_, stTwo, err := BuildPickup(PickupSpec{Type: PickupTypeMedkit, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("medkit 2x: %v", err)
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

func TestPickupGenValidation(t *testing.T) {
	badCases := []PickupSpec{
		{Type: "bandage"},
		{Type: PickupTypeHealthPotion, Rarity: "mythic"},
		{Type: PickupTypeHealthPotion, Pivot: "top"},
		{Type: PickupTypeTreasureChest, Open: -0.1},
		{Type: PickupTypeTreasureChest, Open: 1.2},
		{Type: PickupTypeTreasureChest, Open: math.NaN()},
		{Type: PickupTypeGemCrystal, Emissive: -1.0},
		{Type: PickupTypeGemCrystal, Emissive: math.Inf(1)},
		{Type: PickupTypeKeycard, Scale: -1.0},
		{Type: PickupTypeKeycard, Scale: math.NaN()},
		{Type: PickupTypeKeycard, Scale: math.Inf(1)},
	}
	for i, bad := range badCases {
		if _, _, err := BuildPickup(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
