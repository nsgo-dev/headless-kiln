package scenespline

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestBuildingGenAllStylesAndGLBExport(t *testing.T) {
	styles := BuildingStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 building styles, got %d: %v", len(styles), styles)
	}

	wantMats := []string{"facade", "trim", "glass", "roof", "emissive"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			sc, stats, err := BuildBuilding(BuildingSpec{
				Style:  style,
				Floors: 4,
				Width:  8,
				Depth:  6,
				Seed:   1,
			})
			if err != nil {
				t.Fatalf("BuildBuilding(%s): %v", style, err)
			}
			if stats.Style != style {
				t.Fatalf("style = %q, want %q", stats.Style, style)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry: %+v", stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", style)
			}
			if !slices.Equal(stats.Materials, wantMats) {
				t.Fatalf("materials = %v, want %v", stats.Materials, wantMats)
			}

			// Bottom-center pivot: rests flush on Y = 0 and centered near (0, 0).
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", style, stats.Bounds.Min[1])
			}
			minExpectedH := float64(stats.Floors) * stats.FloorHeight
			if stats.Bounds.Max[1] < minExpectedH-1e-3 {
				t.Errorf("%s MaxY = %.3f, want >= %.3f", style, stats.Bounds.Max[1], minExpectedH)
			}
			cx := 0.5 * (stats.Bounds.Min[0] + stats.Bounds.Max[0])
			cz := 0.5 * (stats.Bounds.Min[2] + stats.Bounds.Max[2])
			if math.Abs(cx) > 0.6 || math.Abs(cz) > 0.6 {
				t.Errorf("%s center (%.3f, %.3f) not near (0, 0)", style, cx, cz)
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
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) || len(p.Mesh.UVs) != len(p.Mesh.Positions) || len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d attribute length mismatch", i)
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
			}

			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", style, err)
			}
			if len(glb) == 0 || report.Materials != len(parts) {
				t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
			}
		})
	}
}

func TestBuildingGenAllRoofsAndFloors(t *testing.T) {
	for _, roof := range BuildingRoofs() {
		t.Run("roof-"+roof, func(t *testing.T) {
			sc, stats, err := BuildBuilding(BuildingSpec{
				Style:       BuildingStyleModern,
				Roof:        roof,
				Floors:      3,
				Width:       7,
				Depth:       5,
				FloorHeight: 3.0,
				Seed:        5,
			})
			if err != nil {
				t.Fatalf("BuildBuilding(roof=%s): %v", roof, err)
			}
			if stats.Roof != roof {
				t.Fatalf("roof = %q, want %q", stats.Roof, roof)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("MinY = %.5f, want 0", stats.Bounds.Min[1])
			}
			if !stats.HasTangents || stats.Triangles <= 0 {
				t.Fatalf("invalid geometry for roof %s: %+v", roof, stats)
			}
			if _, _, err := sceneexportglb.ExportGLB(sc.Built, nil); err != nil {
				t.Fatalf("ExportGLB(roof=%s): %v", roof, err)
			}
		})
	}

	// Verify 1-floor and 12-floor extremes.
	_, st1, err := BuildBuilding(BuildingSpec{Style: BuildingStyleMedieval, Floors: 1, Seed: 2})
	if err != nil {
		t.Fatalf("1-floor medieval: %v", err)
	}
	_, st12, err := BuildBuilding(BuildingSpec{Style: BuildingStyleTower, Floors: 12, Width: 5, Depth: 5, Seed: 2})
	if err != nil {
		t.Fatalf("12-floor tower: %v", err)
	}
	if st12.Bounds.Max[1] <= st1.Bounds.Max[1]*4 {
		t.Errorf("expected 12-floor tower (%.2fm) to be much taller than 1-floor medieval (%.2fm)", st12.Bounds.Max[1], st1.Bounds.Max[1])
	}
}

func TestBuildingGenDeterminismAndColors(t *testing.T) {
	spec := BuildingSpec{
		Style:       BuildingStyleSciFi,
		Floors:      6,
		Width:       10,
		Depth:       8,
		FloorHeight: 3.5,
		Roof:        BuildingRoofFlat,
		Seed:        42,
		FacadeColor: "#334155",
		TrimColor:   "#0f172a",
		RoofColor:   "#1e293b",
	}
	sc1, st1, err := BuildBuilding(spec)
	if err != nil {
		t.Fatalf("BuildBuilding 1: %v", err)
	}
	sc2, st2, err := BuildBuilding(spec)
	if err != nil {
		t.Fatalf("BuildBuilding 2: %v", err)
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
}

func TestBuildingGenCityBlockCombinedAndDeterminism(t *testing.T) {
	spec := CityBlockSpec{
		Cols:    3,
		Rows:    2,
		Spacing: 2.5,
		Mixed:   true,
		Base: BuildingSpec{
			Floors: 4,
			Width:  8,
			Depth:  6,
			Seed:   11,
		},
	}

	sc1, st1, err := BuildCityBlock(spec)
	if err != nil {
		t.Fatalf("BuildCityBlock 1: %v", err)
	}
	sc2, st2, err := BuildCityBlock(spec)
	if err != nil {
		t.Fatalf("BuildCityBlock 2: %v", err)
	}
	if len(st1.Buildings) != 6 {
		t.Fatalf("expected 6 buildings in 3x2 block, got %d", len(st1.Buildings))
	}
	if math.Abs(st1.Bounds.Min[1]) > 1e-4 {
		t.Errorf("city block MinY = %.5f, want 0 (sidewalk flush on ground)", st1.Bounds.Min[1])
	}
	if !st1.HasTangents || st1.Triangles <= 0 || st1.Vertices <= 0 {
		t.Fatalf("invalid city block stats: %+v", st1)
	}
	if !slices.Contains(st1.Materials, "sidewalk") {
		t.Errorf("expected sidewalk material in city block: %v", st1.Materials)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic city block stats")
	}

	glb1, report, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB city block 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB city block 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("city block GLB outputs are not byte-identical")
	}
	if report.Meshes < 7 {
		t.Fatalf("expected >= 7 meshes in 3x2 block + sidewalk, got %d", report.Meshes)
	}
}

func TestBuildingGenValidation(t *testing.T) {
	badBuildings := []BuildingSpec{
		{Style: "baroque"},
		{Style: BuildingStyleModern, Roof: "dome"},
		{Style: BuildingStyleModern, Floors: -1},
		{Style: BuildingStyleModern, Floors: 13},
		{Style: BuildingStyleModern, Width: 1.0},
		{Style: BuildingStyleModern, Depth: -5},
		{Style: BuildingStyleModern, FloorHeight: 1.0},
		{Style: BuildingStyleModern, FacadeColor: "nothex"},
		{Style: BuildingStyleModern, TrimColor: "#12"},
		{Style: BuildingStyleModern, RoofColor: "#zzzzzz"},
	}
	for i, bad := range badBuildings {
		if _, _, err := BuildBuilding(bad); err == nil {
			t.Errorf("building case %d (%+v): expected error, got nil", i, bad)
		}
	}

	badBlocks := []CityBlockSpec{
		{Cols: 0, Rows: 2},
		{Cols: 2, Rows: 17},
		{Cols: 2, Rows: 2, Spacing: -1},
		{Cols: 2, Rows: 2, Base: BuildingSpec{Style: "invalid"}},
	}
	for i, bad := range badBlocks {
		if _, _, err := BuildCityBlock(bad); err == nil {
			t.Errorf("block case %d (%+v): expected error, got nil", i, bad)
		}
	}
}
