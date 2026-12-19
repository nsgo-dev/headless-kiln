package scenebiome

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
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildShipAllTypes(t *testing.T) {
	types := ShipTypes()
	if len(types) != 6 {
		t.Fatalf("expected 6 ship types, got %d: %v", len(types), types)
	}

	for _, sType := range types {
		t.Run(sType, func(t *testing.T) {
			sc, stats, err := BuildShip(ShipSpec{
				Type:    sType,
				Sails:   ShipSailsFull,
				Palette: ShipPaletteClassic,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("BuildShip(%s): %v", sType, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildShip(%s) returned nil scene", sType)
			}
			if stats.Type != sType {
				t.Errorf("stats.Type = %q, want %q", stats.Type, sType)
			}
			wantLen := DefaultShipLength(sType)
			if math.Abs(stats.Length-wantLen) > 1e-6 {
				t.Errorf("%s: stats.Length = %.2f, want %.2f", sType, stats.Length, wantLen)
			}
			if stats.Vertices < 100 || stats.Triangles < 60 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", sType, stats.Vertices, stats.Triangles)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Errorf("%s: expected HasUVs and HasTangents true, got UVs=%v tangents=%v", sType, stats.HasUVs, stats.HasTangents)
			}
			if len(stats.Materials) < 3 {
				t.Errorf("%s: expected >= 3 materials, got %v", sType, stats.Materials)
			}
			// Default waterline=false aligns keel bottom to Y=0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s: expected keel grounded at Y=0, got Bounds.Min[1]=%.4f", sType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: expected positive height, got Bounds.Max[1]=%.4f", sType, stats.Bounds.Max[1])
			}

			// Verify every part has unit-length normals, UVs, and tangents.
			for _, dr := range sc.Built.Drawables {
				for _, part := range dr.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s: empty part mesh %s", sType, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s: attribute length mismatch on %s", sType, part.Material.Name)
					}
					for vi, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s: part %s normal[%d] not unit length: %.6f", sType, part.Material.Name, vi, l)
						}
					}
				}
			}

			// Export GLB and verify gltf.Load + LoadModelFS round-trip.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", sType, err)
			}
			if len(glb) < 256 || !bytes.Equal(glb[:4], []byte("glTF")) {
				t.Fatalf("ExportGLB(%s): invalid GLB (%d bytes)", sType, len(glb))
			}
			if report.Meshes == 0 {
				t.Fatalf("ExportGLB(%s): reported 0 meshes", sType)
			}
			if _, err := gltf.Load(glb, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", sType, err)
			}

			tmpDir := t.TempDir()
			fileName := sType + ".glb"
			if err := os.WriteFile(filepath.Join(tmpDir, fileName), glb, 0o644); err != nil {
				t.Fatalf("write tmp glb: %v", err)
			}
			reloaded, diags, err := sceneclothedit1.LoadModelFS(os.DirFS(tmpDir), fileName, scenecore2.ImportOptions{})
			if err != nil || reloaded == nil || reloaded.Built == nil {
				t.Fatalf("LoadModelFS(%s) failed: err=%v diags=%v", sType, err, diags)
			}
			if len(reloaded.Built.Drawables) == 0 {
				t.Fatalf("LoadModelFS(%s) returned 0 drawables", sType)
			}
		})
	}
}

func TestBuildShipSailStates(t *testing.T) {
	for _, sType := range []string{ShipTypeGalleon, ShipTypeLongship} {
		t.Run(sType, func(t *testing.T) {
			_, fullStats, err := BuildShip(ShipSpec{Type: sType, Sails: ShipSailsFull, Seed: 3})
			if err != nil {
				t.Fatalf("full: %v", err)
			}
			_, furledStats, err := BuildShip(ShipSpec{Type: sType, Sails: ShipSailsFurled, Seed: 3})
			if err != nil {
				t.Fatalf("furled: %v", err)
			}
			_, noneStats, err := BuildShip(ShipSpec{Type: sType, Sails: ShipSailsNone, Seed: 3})
			if err != nil {
				t.Fatalf("none: %v", err)
			}

			if !slices.Contains(fullStats.Materials, "sail_canvas") {
				t.Errorf("%s full: expected sail_canvas material, got %v", sType, fullStats.Materials)
			}
			if !slices.Contains(furledStats.Materials, "sail_canvas") {
				t.Errorf("%s furled: expected sail_canvas material, got %v", sType, furledStats.Materials)
			}
			if slices.Contains(noneStats.Materials, "sail_canvas") {
				t.Errorf("%s none: did not expect sail_canvas material, got %v", sType, noneStats.Materials)
			}
			if fullStats.Triangles <= furledStats.Triangles {
				t.Errorf("%s: expected full tris (%d) > furled tris (%d)", sType, fullStats.Triangles, furledStats.Triangles)
			}
			if furledStats.Triangles <= noneStats.Triangles {
				t.Errorf("%s: expected furled tris (%d) > none tris (%d)", sType, furledStats.Triangles, noneStats.Triangles)
			}
		})
	}
}

func TestBuildShipWaterlineVsKeel(t *testing.T) {
	for _, sType := range ShipTypes() {
		t.Run(sType, func(t *testing.T) {
			_, keelStats, err := BuildShip(ShipSpec{Type: sType, Waterline: false, Seed: 5})
			if err != nil {
				t.Fatalf("keel: %v", err)
			}
			_, wlStats, err := BuildShip(ShipSpec{Type: sType, Waterline: true, Seed: 5})
			if err != nil {
				t.Fatalf("waterline: %v", err)
			}

			if math.Abs(keelStats.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s keel: Bounds.Min[1]=%.4f, want 0", sType, keelStats.Bounds.Min[1])
			}
			if wlStats.Bounds.Min[1] >= -0.05 {
				t.Errorf("%s waterline: expected Bounds.Min[1] < 0, got %.4f", sType, wlStats.Bounds.Min[1])
			}
			if math.Abs(wlStats.Bounds.Min[1]-(-wlStats.Draft)) > 1e-3 {
				t.Errorf("%s waterline: Bounds.Min[1]=%.4f, want -draft (-%.4f)", sType, wlStats.Bounds.Min[1], wlStats.Draft)
			}
			if wlStats.Bounds.Max[1] <= 0 {
				t.Errorf("%s waterline: expected superstructure above Y=0, got %.4f", sType, wlStats.Bounds.Max[1])
			}
		})
	}
}

func TestBuildShipPalettes(t *testing.T) {
	seen := make(map[[3]float32]string)
	for _, pal := range ShipPalettes() {
		t.Run(pal, func(t *testing.T) {
			sc, stats, err := BuildShip(ShipSpec{Type: ShipTypeGalleon, Palette: pal, Seed: 2})
			if err != nil {
				t.Fatalf("BuildShip(%s): %v", pal, err)
			}
			if stats.Palette != pal {
				t.Fatalf("stats.Palette = %q, want %q", stats.Palette, pal)
			}
			var hullCol [3]float32
			found := false
			for _, dr := range sc.Built.Drawables {
				for _, part := range dr.Parts {
					if part.Material.Name == "hull_wood" {
						hullCol = [3]float32{part.Material.BaseColor.X, part.Material.BaseColor.Y, part.Material.BaseColor.Z}
						found = true
					}
				}
			}
			if !found {
				t.Fatalf("palette %s: hull_wood material not found", pal)
			}
			if prev, dup := seen[hullCol]; dup {
				t.Errorf("palette %s shares identical hull_wood color with %s", pal, prev)
			}
			seen[hullCol] = pal
		})
	}
}

func TestBuildShipDeterminism(t *testing.T) {
	sc1, _, err := BuildShip(ShipSpec{Type: ShipTypeGalleon, Palette: ShipPalettePirate, Sails: ShipSailsFull, Length: 28, Waterline: true, Seed: 42})
	if err != nil {
		t.Fatalf("BuildShip #1: %v", err)
	}
	sc2, _, err := BuildShip(ShipSpec{Type: ShipTypeGalleon, Palette: ShipPalettePirate, Sails: ShipSailsFull, Length: 28, Waterline: true, Seed: 42})
	if err != nil {
		t.Fatalf("BuildShip #2: %v", err)
	}
	b1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}
	b2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("BuildShip output is not byte-for-byte deterministic")
	}
}

func TestBuildShipSceneYAMLValidation(t *testing.T) {
	for _, sType := range ShipTypes() {
		t.Run(sType, func(t *testing.T) {
			_, stats, err := BuildShip(ShipSpec{
				Type:      sType,
				Palette:   ShipPaletteRoyal,
				Waterline: true,
				Seed:      9,
			})
			if err != nil {
				t.Fatalf("BuildShip(%s): %v", sType, err)
			}
			raw, err := BuildShipSceneYAML("ship.glb", stats)
			if err != nil {
				t.Fatalf("BuildShipSceneYAML(%s): %v", sType, err)
			}
			doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "ship.scene.yaml"})
			if err != nil {
				t.Fatalf("ParseWith(%s): %v", sType, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("Validate(%s): %v", sType, err)
			}
		})
	}
}

func TestBuildShipInvalidSpecs(t *testing.T) {
	cases := []struct {
		name string
		spec ShipSpec
	}{
		{"bad type", ShipSpec{Type: "submarine"}},
		{"bad sails", ShipSpec{Type: ShipTypeGalleon, Sails: "torn"}},
		{"bad palette", ShipSpec{Type: ShipTypeGalleon, Palette: "neon"}},
		{"too short", ShipSpec{Type: ShipTypeRowboat, Length: 0.2}},
		{"too long", ShipSpec{Type: ShipTypeGalleon, Length: 500}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildShip(tc.spec); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
