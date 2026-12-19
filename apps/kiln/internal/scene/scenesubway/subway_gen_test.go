package scenesubway

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildSubwayAllPresets(t *testing.T) {
	types := SubwayTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 subway presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			built, report, err := BuildSubway(SubwayOptions{
				Type:  assetType,
				Style: SubwayStyleNYCTile,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildSubway(%s): %v", assetType, err)
			}
			if report.Type != assetType || report.Style != SubwayStyleNYCTile {
				t.Fatalf("unexpected report type/style: %+v", report)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", assetType, report)
			}
			if !report.HasTangents {
				t.Fatalf("expected glTF tangents on %s", assetType)
			}
			if len(report.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", assetType, report.Materials)
			}

			// Exact Y=0 ground alignment.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", assetType, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(report.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(report.Materials))
			}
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
				for j, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: %.6f", i, j, nLen)
					}
				}
			}

			// glTF export & load round-trip.
			glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", assetType, err)
			}
			if len(glbBytes) == 0 || expReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", assetType, len(glbBytes), expReport)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", assetType, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(report.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					assetType, len(doc.Meshes), len(doc.Materials), len(report.Materials))
			}

			// Companion .scene.yaml round-trip & validation.
			sceneYAML, err := BuildSubwaySceneYAML(report, assetType+".glb")
			if err != nil {
				t.Fatalf("BuildSubwaySceneYAML(%s): %v", assetType, err)
			}
			parsed, err := sceneformat.Parse(sceneYAML)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", assetType, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", assetType, err)
			}
		})
	}
}

func TestBuildSubwayAllStyles(t *testing.T) {
	styles := SubwayStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 subway styles, got %d: %v", len(styles), styles)
	}

	seenTile := make(map[[3]float32]string)
	seenTrim := make(map[[3]float32]string)
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, report, err := BuildSubway(SubwayOptions{
				Type:  SubwayTypeTilePillar,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildSubway(style=%s): %v", style, err)
			}
			if report.Style != style {
				t.Fatalf("report.Style = %q, want %q", report.Style, style)
			}
			var foundTile, foundTrim bool
			for _, p := range built.Drawables[0].Parts {
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				switch p.Material.Name {
				case "ceramic_tile":
					foundTile = true
					if prev, dup := seenTile[key]; dup {
						t.Errorf("style %q shares ceramic_tile color with %q", style, prev)
					}
					seenTile[key] = style
				case "tile_trim":
					foundTrim = true
					if prev, dup := seenTrim[key]; dup {
						t.Errorf("style %q shares tile_trim color with %q", style, prev)
					}
					seenTrim[key] = style
				}
			}
			if !foundTile || !foundTrim {
				t.Fatalf("style %q missing ceramic_tile (%v) or tile_trim (%v)", style, foundTile, foundTrim)
			}
		})
	}
}

func TestBuildSubwayDeterminism(t *testing.T) {
	opts := SubwayOptions{
		Type:  SubwayTypeStationPlatform,
		Style: SubwayStyleTokyoModern,
		Seed:  42,
	}
	builtA, repA, err := BuildSubway(opts)
	if err != nil {
		t.Fatalf("BuildSubway A: %v", err)
	}
	builtB, repB, err := BuildSubway(opts)
	if err != nil {
		t.Fatalf("BuildSubway B: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(builtA, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(builtB, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("BuildSubway GLB output is not byte-deterministic")
	}
	yamlA, err := BuildSubwaySceneYAML(repA, "station.glb")
	if err != nil {
		t.Fatalf("BuildSubwaySceneYAML A: %v", err)
	}
	yamlB, err := BuildSubwaySceneYAML(repB, "station.glb")
	if err != nil {
		t.Fatalf("BuildSubwaySceneYAML B: %v", err)
	}
	if !bytes.Equal(yamlA, yamlB) {
		t.Fatalf("BuildSubwaySceneYAML output is not byte-deterministic")
	}
}

func TestBuildSubwayOverridesAndValidation(t *testing.T) {
	_, rep, err := BuildSubway(SubwayOptions{
		Type:   SubwayTypePlatformBench,
		Style:  SubwayStyleLondonRetro,
		Width:  3.2,
		Depth:  0.8,
		Height: 0.95,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("BuildSubway override: %v", err)
	}
	if math.Abs(rep.Width-3.2) > 0.15 {
		t.Errorf("override width = %.3f, want ~3.2", rep.Width)
	}
	if math.Abs(rep.Height-0.95) > 0.15 {
		t.Errorf("override height = %.3f, want ~0.95", rep.Height)
	}

	badCases := []SubwayOptions{
		{Type: "monorail-pod"},
		{Type: SubwayTypeTurnstile, Style: "cyber-invalid"},
		{Type: SubwayTypeTurnstile, Width: -1},
		{Type: SubwayTypeTurnstile, Depth: math.NaN()},
		{Type: SubwayTypeTurnstile, Height: math.Inf(1)},
	}
	for _, tc := range badCases {
		if _, _, err := BuildSubway(tc); err == nil {
			t.Errorf("expected error for invalid options %+v", tc)
		}
	}
	if _, err := BuildSubwaySceneDoc(rep, ""); err == nil {
		t.Errorf("expected error for empty modelPath in BuildSubwaySceneDoc")
	}
}
