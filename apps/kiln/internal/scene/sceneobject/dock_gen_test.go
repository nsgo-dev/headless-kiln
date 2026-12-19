package sceneobject

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func TestBuildDockAllTypes(t *testing.T) {
	for _, dType := range DockTypes() {
		t.Run(dType, func(t *testing.T) {
			sc, stats, err := BuildDock(DockSpec{
				Type:       dType,
				Theme:      DockThemeWooden,
				Length:     8.0,
				Width:      3.4,
				DeckHeight: 1.2,
				WaterDepth: 2.5,
				Scale:      1.0,
				Seed:       7,
			})
			if err != nil {
				t.Fatalf("BuildDock(%s) failed: %v", dType, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildDock(%s) returned nil scene", dType)
			}
			if stats.Type != dType {
				t.Fatalf("got type %q, want %q", stats.Type, dType)
			}
			if stats.Vertices == 0 || stats.Triangles == 0 {
				t.Fatalf("BuildDock(%s) produced empty geometry: verts=%d tris=%d", dType, stats.Vertices, stats.Triangles)
			}
			if !stats.HasTangents {
				t.Fatalf("BuildDock(%s) expected tangents on all meshes", dType)
			}
			if len(stats.Materials) == 0 {
				t.Fatalf("BuildDock(%s) expected named materials", dType)
			}

			// Verify waterline alignment: pilings/foundations extend cleanly down to -WaterDepth,
			// and deck/superstructure extends above +DeckHeight.
			if math.Abs(stats.Bounds.Min[1]-(-2.5)) > 0.05 {
				t.Errorf("%s: expected Bounds.Min.Y ~= -2.5 (water-depth), got %.4f", dType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] < 1.2-0.02 {
				t.Errorf("%s: expected Bounds.Max.Y >= 1.2 (deck-height), got %.4f", dType, stats.Bounds.Max[1])
			}

			// Verify every mesh part has unit-length normals, UVs, and tangents.
			for _, dr := range sc.Built.Drawables {
				for _, part := range dr.Parts {
					if len(part.Mesh.Positions) == 0 || len(part.Mesh.Indices) == 0 {
						t.Errorf("%s: empty part mesh", dType)
					}
					if len(part.Mesh.Normals) != len(part.Mesh.Positions) {
						t.Errorf("%s: normals mismatch %d != %d", dType, len(part.Mesh.Normals), len(part.Mesh.Positions))
					}
					if len(part.Mesh.UVs) != len(part.Mesh.Positions) {
						t.Errorf("%s: UVs mismatch %d != %d", dType, len(part.Mesh.UVs), len(part.Mesh.Positions))
					}
					if len(part.Mesh.Tangents) != len(part.Mesh.Positions) {
						t.Errorf("%s: tangents mismatch %d != %d", dType, len(part.Mesh.Tangents), len(part.Mesh.Positions))
					}
				}
			}

			// GLB round-trip export and reload.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s) failed: %v", dType, err)
			}
			if len(glb) < 256 || !bytes.Equal(glb[:4], []byte("glTF")) {
				t.Fatalf("ExportGLB(%s) produced invalid GLB (%d bytes)", dType, len(glb))
			}
			if report.Meshes == 0 {
				t.Fatalf("ExportGLB(%s) reported 0 meshes", dType)
			}

			tmpDir := t.TempDir()
			fileName := dType + ".glb"
			tmpPath := filepath.Join(tmpDir, fileName)
			if err := os.WriteFile(tmpPath, glb, 0o644); err != nil {
				t.Fatalf("write tmp glb: %v", err)
			}
			reloaded, diags, err := sceneclothedit1.LoadModelFS(os.DirFS(tmpDir), fileName, scenecore2.ImportOptions{})
			if err != nil || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("LoadModelFS(%s) failed: err=%v diags=%v", dType, err, diags)
			}
			if len(reloaded.Built.Drawables) == 0 {
				t.Fatalf("LoadModelFS(%s) returned 0 drawables", dType)
			}
		})
	}
}

func TestBuildDockAllThemes(t *testing.T) {
	seenColors := make(map[[3]float32]string)
	for _, theme := range DockThemes() {
		t.Run(theme, func(t *testing.T) {
			sc, stats, err := BuildDock(DockSpec{
				Type:  DockTypeLighthouse,
				Theme: theme,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildDock(lighthouse, %s) failed: %v", theme, err)
			}
			if stats.Theme != theme {
				t.Fatalf("got theme %q, want %q", stats.Theme, theme)
			}
			var structCol [3]float32
			found := false
			for _, dr := range sc.Built.Drawables {
				for _, part := range dr.Parts {
					if part.Material.Name == "structure" {
						structCol = [3]float32{part.Material.BaseColor.X, part.Material.BaseColor.Y, part.Material.BaseColor.Z}
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("theme %s: structure material not found", theme)
			}
			if prev, dup := seenColors[structCol]; dup {
				t.Errorf("theme %s shares identical structure color with %s", theme, prev)
			}
			seenColors[structCol] = theme
		})
	}
}

func TestBuildDockLighthouseEmissiveBeacon(t *testing.T) {
	sc, stats, err := BuildDock(DockSpec{
		Type:       DockTypeLighthouse,
		Theme:      DockThemeCoastal,
		DeckHeight: 1.5,
		WaterDepth: 3.0,
	})
	if err != nil {
		t.Fatalf("BuildDock(lighthouse) failed: %v", err)
	}
	if !stats.HasEmissive {
		t.Fatalf("lighthouse must report HasEmissive=true")
	}
	if !slices.Contains(stats.Materials, "emissive") || !slices.Contains(stats.Materials, "glass") {
		t.Fatalf("lighthouse must include glass and emissive materials, got %v", stats.Materials)
	}
	if !slices.Contains(stats.Nodes, "beacon_core") {
		t.Fatalf("lighthouse must expose rotating beacon_core node, got %v", stats.Nodes)
	}

	foundEmissive := false
	foundGlass := false
	for _, dr := range sc.Built.Drawables {
		for _, part := range dr.Parts {
			if part.Material.Name == "emissive" && (part.Material.Emissive.X > 1.0 || part.Material.Emissive.Y > 1.0 || part.Material.Emissive.Z > 1.0) {
				foundEmissive = true
			}
			if part.Material.Name == "glass" && part.Material.AlphaMode == render3d.AlphaBlend && part.Material.BaseColor.W < 0.8 {
				foundGlass = true
			}
		}
	}
	if !foundEmissive {
		t.Fatalf("lighthouse missing glowing emissive beacon material")
	}
	if !foundGlass {
		t.Fatalf("lighthouse missing translucent glass lantern room material")
	}
}

func TestBuildDockCraneArticulatedYaw(t *testing.T) {
	sc, stats, err := BuildDock(DockSpec{
		Type:       DockTypeCrane,
		Theme:      DockThemeIndustrial,
		DeckHeight: 1.4,
		WaterDepth: 2.8,
	})
	if err != nil {
		t.Fatalf("BuildDock(crane) failed: %v", err)
	}
	if !slices.Contains(stats.Nodes, "dock_crane_base") || !slices.Contains(stats.Nodes, "crane_yaw") {
		t.Fatalf("crane must contain dock_crane_base and crane_yaw nodes, got %v", stats.Nodes)
	}
	yawNode, ok := sc.Built.Objects["crane_yaw"]
	if !ok || yawNode == nil {
		t.Fatalf("crane_yaw object missing from Built.Objects")
	}
	yawPivot := yawNode.WorldMatrix().TransformPoint(math3d.Vec3{})
	if yawPivot.Y <= 1.4 {
		t.Fatalf("expected crane_yaw pivot above deckHeight (1.4m), got %.3f", yawPivot.Y)
	}

	// Verify crane_yaw survives GLB export.
	glb, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(crane) failed: %v", err)
	}
	if !bytes.Contains(glb, []byte("crane_yaw")) {
		t.Fatalf("exported crane GLB missing crane_yaw node name")
	}
}

func TestBuildDockWaterlineAndScale(t *testing.T) {
	_, stats, err := BuildDock(DockSpec{
		Type:       DockTypePier,
		DeckHeight: 1.5,
		WaterDepth: 3.2,
		Scale:      2.0,
	})
	if err != nil {
		t.Fatalf("BuildDock scaled pier failed: %v", err)
	}
	wantMinY := -3.2 * 2.0
	if math.Abs(stats.Bounds.Min[1]-wantMinY) > 0.05 {
		t.Errorf("scaled pier Bounds.Min.Y = %.4f, want %.4f", stats.Bounds.Min[1], wantMinY)
	}
	if stats.Bounds.Max[1] < 1.5*2.0 {
		t.Errorf("scaled pier Bounds.Max.Y = %.4f, want >= %.4f", stats.Bounds.Max[1], 1.5*2.0)
	}
}

func TestBuildDockDeterministic(t *testing.T) {
	spec := DockSpec{
		Type:       DockTypeDockL,
		Theme:      DockThemeMedieval,
		Length:     9.5,
		Width:      3.5,
		DeckHeight: 1.3,
		WaterDepth: 2.6,
		Scale:      1.0,
		Seed:       42,
	}
	sc1, _, err := BuildDock(spec)
	if err != nil {
		t.Fatalf("first BuildDock failed: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("first ExportGLB failed: %v", err)
	}

	sc2, _, err := BuildDock(spec)
	if err != nil {
		t.Fatalf("second BuildDock failed: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("second ExportGLB failed: %v", err)
	}

	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildDock/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildDockValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec DockSpec
	}{
		{"bad type", DockSpec{Type: "submarine"}},
		{"bad theme", DockSpec{Type: DockTypePier, Theme: "cyberpunk"}},
		{"short length", DockSpec{Type: DockTypePier, Length: 0.5}},
		{"narrow width", DockSpec{Type: DockTypePier, Width: 0.3}},
		{"negative deck height", DockSpec{Type: DockTypePier, DeckHeight: -1.0}},
		{"negative water depth", DockSpec{Type: DockTypePier, WaterDepth: -2.0}},
		{"negative scale", DockSpec{Type: DockTypePier, Scale: -0.5}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildDock(tc.spec); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
