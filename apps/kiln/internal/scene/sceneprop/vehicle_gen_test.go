package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestVehicleGenAllTypesAndGLBExport(t *testing.T) {
	types := VehicleKitTypes()
	if len(types) != 5 {
		t.Fatalf("expected 5 vehicle kit types, got %d: %v", len(types), types)
	}

	wantMats := map[string][]string{
		VehicleTypeSpaceship: {"hull", "accent", "metal", "glass", "emissive"},
		VehicleTypeRover:     {"hull", "accent", "metal", "glass", "emissive"},
		VehicleTypeBoat:      {"hull", "accent", "metal"},
		VehicleTypeCart:      {"hull", "accent", "metal"},
		VehicleTypeDrone:     {"hull", "accent", "metal", "glass", "emissive"},
	}

	for _, vType := range types {
		t.Run(vType, func(t *testing.T) {
			sc, stats, err := BuildVehicle(VehicleSpec{Type: vType, Seed: 1})
			if err != nil {
				t.Fatalf("BuildVehicle(%s): %v", vType, err)
			}
			if stats.Type != vType {
				t.Fatalf("type = %q, want %q", stats.Type, vType)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", vType)
			}
			if !slices.Equal(stats.Materials, wantMats[vType]) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats[vType])
			}

			// Every vehicle must rest flush on Y = 0 (bottom-center pivot).
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s MinY = %.6f, want 0", vType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.3 {
				t.Errorf("%s MaxY = %.6f, expected positive height", vType, stats.Bounds.Max[1])
			}
			// Every vehicle must be symmetric across X = 0.
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			if math.Abs(cx) > 1e-3 {
				t.Errorf("%s X center = %.6f (min=%.5f, max=%.5f), want symmetric across X=0", vType, cx, stats.Bounds.Min[0], stats.Bounds.Max[0])
			}
			// Every vehicle must have meaningful length along +Z/-Z.
			if stats.Bounds.Max[2] <= 0.4 || stats.Bounds.Min[2] >= -0.4 {
				t.Errorf("%s Z bounds [%.3f, %.3f] not spanning around origin along Z", vType, stats.Bounds.Min[2], stats.Bounds.Max[2])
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
						t.Fatalf("part %d (%s) normal %d not unit length: %.6f", i, wantName, vi, nLen)
					}
				}
				if wantName == "emissive" {
					em := p.Material.Emissive
					if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
						t.Errorf("emissive material has zero Emissive vector: %+v", em)
					}
				}
				if wantName == "metal" && p.Material.Metallic <= 0.5 {
					t.Errorf("metal material metallic = %v, want > 0.5", p.Material.Metallic)
				}
				if wantName == "glass" && (p.Material.Transmission <= 0 || p.Material.Roughness > 0.25) {
					t.Errorf("glass material unexpected properties: transmission=%v roughness=%v", p.Material.Transmission, p.Material.Roughness)
				}
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", vType, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestVehicleGenDeterminismSeedAndScale(t *testing.T) {
	spec := VehicleSpec{
		Type:          VehicleTypeSpaceship,
		Scale:         1.5,
		Seed:          42,
		PrimaryColor:  "#2b4c6f",
		AccentColor:   "#e07a24",
		EmissiveColor: "#44eeff",
	}
	sc1, st1, err := BuildVehicle(spec)
	if err != nil {
		t.Fatalf("BuildVehicle 1: %v", err)
	}
	sc2, st2, err := BuildVehicle(spec)
	if err != nil {
		t.Fatalf("BuildVehicle 2: %v", err)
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

	// Verify seed variations produce distinct geometry while remaining grounded and symmetric.
	for _, vType := range VehicleKitTypes() {
		scA, stA, err := BuildVehicle(VehicleSpec{Type: vType, Seed: 1})
		if err != nil {
			t.Fatalf("%s seed 1: %v", vType, err)
		}
		glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
		if err != nil {
			t.Fatalf("%s export seed 1: %v", vType, err)
		}
		foundDiff := false
		for seed := int64(2); seed <= 8; seed++ {
			scB, stB, err := BuildVehicle(VehicleSpec{Type: vType, Seed: seed})
			if err != nil {
				t.Fatalf("%s seed %d: %v", vType, seed, err)
			}
			if math.Abs(stB.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s seed %d MinY = %.6f, want 0", vType, seed, stB.Bounds.Min[1])
			}
			if math.Abs(0.5*(stB.Bounds.Min[0]+stB.Bounds.Max[0])) > 1e-3 {
				t.Errorf("%s seed %d broke X symmetry: [%.5f, %.5f]", vType, seed, stB.Bounds.Min[0], stB.Bounds.Max[0])
			}
			glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
			if err != nil {
				t.Fatalf("%s export seed %d: %v", vType, seed, err)
			}
			if !bytes.Equal(glbA, glbB) {
				foundDiff = true
				break
			}
		}
		if !foundDiff {
			t.Errorf("%s: expected different seeds to produce distinct geometry (seed 1 bounds: %+v)", vType, stA.Bounds)
		}
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildVehicle(VehicleSpec{Type: VehicleTypeRover, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("rover 1x: %v", err)
	}
	_, stTwo, err := BuildVehicle(VehicleSpec{Type: VehicleTypeRover, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("rover 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-3 {
			t.Errorf("axis %d Min: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Min[axis], 2*stOne.Bounds.Min[axis])
		}
		if math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-3 {
			t.Errorf("axis %d Max: 2x=%.5f != 2*1x=%.5f", axis, stTwo.Bounds.Max[axis], 2*stOne.Bounds.Max[axis])
		}
	}
}

func TestVehicleGenValidation(t *testing.T) {
	badCases := []VehicleSpec{
		{Type: "submarine"},
		{Type: VehicleTypeSpaceship, Scale: -1},
		{Type: VehicleTypeRover, Scale: math.NaN()},
		{Type: VehicleTypeBoat, Scale: math.Inf(1)},
		{Type: VehicleTypeCart, PrimaryColor: "invalid"},
		{Type: VehicleTypeDrone, AccentColor: "#12"},
		{Type: VehicleTypeSpaceship, EmissiveColor: "#gggggg"},
	}
	for i, bad := range badCases {
		if _, _, err := BuildVehicle(bad); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
