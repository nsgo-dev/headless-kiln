package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestSpaceGenAllTypesAndGLBSockets(t *testing.T) {
	types := SpaceTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 space types, got %d: %v", len(types), types)
	}

	wantSockets := map[string][]string{
		SpaceTypeStationRing:   {"socket_dock_top", "socket_dock_bottom"},
		SpaceTypeHangarBay:     {"socket_landing_pad"},
		SpaceTypeSatellite:     {"socket_dish_focus", "socket_thruster"},
		SpaceTypeSolarArray:    {"socket_mount_base"},
		SpaceTypeAsteroid:      {"socket_core_center"},
		SpaceTypeJumpGate:      {"socket_warp_center"},
		SpaceTypeCryoPod:       {"socket_occupant"},
		SpaceTypeCommandBridge: {"socket_captain_seat", "socket_holo_center"},
	}
	groundedTypes := map[string]bool{
		SpaceTypeHangarBay:     true,
		SpaceTypeSolarArray:    true,
		SpaceTypeCryoPod:       true,
		SpaceTypeCommandBridge: true,
	}

	for _, sType := range types {
		t.Run(sType, func(t *testing.T) {
			sc, stats, err := BuildSpace(SpaceSpec{
				Type:    sType,
				Faction: SpaceFactionFederation,
				Seed:    1,
			})
			if err != nil {
				t.Fatalf("BuildSpace(%s): %v", sType, err)
			}
			if stats.Type != sType || stats.Faction != SpaceFactionFederation {
				t.Fatalf("unexpected type/faction: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", sType, stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", sType)
			}
			if len(stats.Materials) == 0 {
				t.Fatalf("expected at least one material on %s", sType)
			}

			if groundedTypes[sType] {
				if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
					t.Errorf("%s MinY = %.6f, want grounded at 0", sType, stats.Bounds.Min[1])
				}
			}

			// Verify unit normals, UVs, and tangents on every part.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d normals count mismatch", d.Object, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d UVs count mismatch", d.Object, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d tangents count mismatch", d.Object, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", d.Object, pi, vi, nLen)
						}
					}
				}
			}

			// Verify sockets match expected.
			gotSockets := make([]string, len(stats.Sockets))
			for i, s := range stats.Sockets {
				gotSockets[i] = s.Name
			}
			if !slices.Equal(gotSockets, wantSockets[sType]) {
				t.Fatalf("%s sockets = %v, want %v", sType, gotSockets, wantSockets[sType])
			}

			// GLB round-trip verification.
			glb, report, err := ExportSpaceGLB(sc, stats)
			if err != nil {
				t.Fatalf("ExportSpaceGLB(%s): %v", sType, err)
			}
			if len(glb) == 0 || report.Nodes < 1+len(wantSockets[sType]) {
				t.Fatalf("unexpected GLB export report for %s: bytes=%d report=%+v", sType, len(glb), report)
			}

			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", sType, err)
			}
			nodeNames := make([]string, len(doc.Nodes))
			for i, n := range doc.Nodes {
				nodeNames[i] = n.Name
			}
			for _, sock := range wantSockets[sType] {
				if !slices.Contains(nodeNames, sock) {
					t.Errorf("%s GLB missing socket node %q in %v", sType, sock, nodeNames)
				}
			}
		})
	}
}

func TestSpaceGenAllFactionsDistinctMaterials(t *testing.T) {
	factions := SpaceFactions()
	if len(factions) != 4 {
		t.Fatalf("expected 4 factions, got %d: %v", len(factions), factions)
	}

	seenHull := make(map[[3]int]string)
	for _, faction := range factions {
		sc, stats, err := BuildSpace(SpaceSpec{
			Type:    SpaceTypeStationRing,
			Faction: faction,
			Seed:    3,
		})
		if err != nil {
			t.Fatalf("BuildSpace(%s): %v", faction, err)
		}
		if stats.Faction != faction {
			t.Fatalf("got faction %q, want %q", stats.Faction, faction)
		}
		var foundHull bool
		for _, p := range sc.Built.Drawables[0].Parts {
			if p.Material.Name == "hull" {
				foundHull = true
				key := [3]int{
					int(math.Round(float64(p.Material.BaseColor.X) * 1000)),
					int(math.Round(float64(p.Material.BaseColor.Y) * 1000)),
					int(math.Round(float64(p.Material.BaseColor.Z) * 1000)),
				}
				if prev, dup := seenHull[key]; dup {
					t.Errorf("faction %s hull color collides with %s: %v", faction, prev, key)
				}
				seenHull[key] = faction
			}
		}
		if !foundHull {
			t.Fatalf("faction %s missing hull material", faction)
		}
	}
}

func TestSpaceGenAsteroidCraterDisplacementAndOreVeins(t *testing.T) {
	// With default emissive (1.0): asteroid has crater displacement AND glowing ore veins.
	scWithOre, statsWithOre, err := BuildSpace(SpaceSpec{
		Type:    SpaceTypeAsteroid,
		Faction: SpaceFactionAlien,
		Seed:    42,
	})
	if err != nil {
		t.Fatalf("BuildSpace(asteroid with ore): %v", err)
	}
	if !slices.Contains(statsWithOre.Materials, "rock") {
		t.Fatalf("expected rock material in asteroid, got %v", statsWithOre.Materials)
	}
	if !slices.Contains(statsWithOre.Materials, "emissive") {
		t.Fatalf("expected emissive mineral ore veins with default emissive, got %v", statsWithOre.Materials)
	}

	// Verify crater + fBM radial displacement on the rock mesh (clearly non-spherical).
	var minR, maxR, sumR float64
	minR = math.Inf(1)
	count := 0
	for _, p := range scWithOre.Built.Drawables[0].Parts {
		if p.Material.Name != "rock" {
			continue
		}
		for _, v := range p.Mesh.Positions {
			r := math.Sqrt(float64(v.X*v.X + v.Y*v.Y + v.Z*v.Z))
			minR = min(minR, r)
			maxR = max(maxR, r)
			sumR += r
			count++
		}
	}
	if count == 0 {
		t.Fatalf("asteroid rock mesh had 0 vertices")
	}
	meanR := sumR / float64(count)
	if (maxR-minR)/meanR < 0.25 {
		t.Errorf("expected significant crater/fBM radial displacement, got minR=%.4f meanR=%.4f maxR=%.4f", minR, meanR, maxR)
	}

	// With emissive = 0: ore veins are disabled, leaving only the rock material.
	zero := 0.0
	_, statsNoOre, err := BuildSpace(SpaceSpec{
		Type:     SpaceTypeAsteroid,
		Faction:  SpaceFactionIndustrial,
		Emissive: &zero,
		Seed:     42,
	})
	if err != nil {
		t.Fatalf("BuildSpace(asteroid no ore): %v", err)
	}
	if slices.Contains(statsNoOre.Materials, "emissive") {
		t.Errorf("expected no emissive ore veins when emissive=0, got %v", statsNoOre.Materials)
	}
	if statsNoOre.Triangles >= statsWithOre.Triangles {
		t.Errorf("expected fewer triangles without ore veins: noOre=%d withOre=%d", statsNoOre.Triangles, statsWithOre.Triangles)
	}
}

func TestSpaceGenDeterminismAndScale(t *testing.T) {
	em := 1.5
	spec := SpaceSpec{
		Type:     SpaceTypeJumpGate,
		Faction:  SpaceFactionEmpire,
		Emissive: &em,
		Scale:    1.25,
		Seed:     77,
	}
	scA, statsA, err := BuildSpace(spec)
	if err != nil {
		t.Fatalf("BuildSpace A: %v", err)
	}
	glbA, _, err := ExportSpaceGLB(scA, statsA)
	if err != nil {
		t.Fatalf("ExportSpaceGLB A: %v", err)
	}

	scB, statsB, err := BuildSpace(spec)
	if err != nil {
		t.Fatalf("BuildSpace B: %v", err)
	}
	glbB, _, err := ExportSpaceGLB(scB, statsB)
	if err != nil {
		t.Fatalf("ExportSpaceGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("ExportSpaceGLB outputs are not byte-identical for identical specs")
	}

	// Scale factor doubles bounds linearly.
	_, stats1, err := BuildSpace(SpaceSpec{Type: SpaceTypeCryoPod, Scale: 1.0, Seed: 5})
	if err != nil {
		t.Fatalf("BuildSpace scale 1: %v", err)
	}
	_, stats2, err := BuildSpace(SpaceSpec{Type: SpaceTypeCryoPod, Scale: 2.0, Seed: 5})
	if err != nil {
		t.Fatalf("BuildSpace scale 2: %v", err)
	}
	h1 := stats1.Bounds.Max[1] - stats1.Bounds.Min[1]
	h2 := stats2.Bounds.Max[1] - stats2.Bounds.Min[1]
	if math.Abs(h2-2.0*h1) > 1e-3 {
		t.Errorf("expected height to double with scale=2: h1=%.5f h2=%.5f", h1, h2)
	}
}

func TestSpaceGenValidationErrors(t *testing.T) {
	neg := -0.5
	cases := []SpaceSpec{
		{Type: "unknown-station"},
		{Type: SpaceTypeStationRing, Faction: "pirate"},
		{Type: SpaceTypeStationRing, Emissive: &neg},
		{Type: SpaceTypeStationRing, Scale: -1.0},
	}
	for _, spec := range cases {
		if _, _, err := BuildSpace(spec); err == nil {
			t.Errorf("expected error for invalid spec %+v, got nil", spec)
		}
	}
}
