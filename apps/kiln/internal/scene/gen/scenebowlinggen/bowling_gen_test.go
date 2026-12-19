package scenebowlinggen

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBowlingAllPresets(t *testing.T) {
	types := BowlingTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bowling presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBowling(BowlingOptions{
				Type:  preset,
				Style: BowlingStyleRetro70s,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBowling(%s): %v", preset, err)
			}
			if built == nil {
				t.Fatalf("BuildBowling(%s) returned nil Built", preset)
			}
			if report.Type != preset {
				t.Fatalf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, report)
			}
			if len(report.Materials) < 4 {
				t.Fatalf("%s: expected >= 4 distinct PBR materials, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.4m", preset, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(report.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(report.Materials))
			}
			for i, p := range parts {
				if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
					t.Fatalf("part %d normals mismatch", i)
				}
				if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Fatalf("part %d UVs mismatch", i)
				}
				if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
					t.Fatalf("part %d tangents mismatch", i)
				}
				for j, n := range p.Mesh.Normals {
					nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
					if math.Abs(nLen-1.0) > 1e-3 {
						t.Fatalf("part %d normal[%d] not unit length: %.6f", i, j, nLen)
					}
				}
			}

			// glTF export & load round-trip.
			glbBytes, glbReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || glbReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), glbReport)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(report.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(report.Materials))
			}
		})
	}
}

func TestBuildBowlingStylesAndMaterials(t *testing.T) {
	styles := BowlingStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bowling styles, got %d: %v", len(styles), styles)
	}

	seenMaple := make(map[[3]float32]string)
	seenNeon := make(map[[3]float32]string)
	seenVinyl := make(map[[3]float32]string)

	for _, style := range styles {
		built, report, err := BuildBowling(BowlingOptions{
			Type:  BowlingTypeBowlingAlley,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildBowling(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Fatalf("style %s bowling-alley expected HasEmissive=true", style)
		}
		if len(report.Materials) < 10 {
			t.Fatalf("style %s bowling-alley expected >= 10 materials, got %v", style, report.Materials)
		}

		for _, p := range built.Drawables[0].Parts {
			switch p.Material.Name {
			case "lacquered_maple":
				k := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenMaple[k]; dup {
					t.Errorf("style %s shares lacquered_maple color with %s", style, prev)
				}
				seenMaple[k] = style
			case "neon_primary_glow":
				k := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenNeon[k]; dup {
					t.Errorf("style %s shares neon_primary_glow emissive with %s", style, prev)
				}
				seenNeon[k] = style
			case "vinyl_seating":
				k := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenVinyl[k]; dup {
					t.Errorf("style %s shares vinyl_seating color with %s", style, prev)
				}
				seenVinyl[k] = style
			}
		}
	}
}

func TestBuildBowlingDeterminism(t *testing.T) {
	opts := BowlingOptions{
		Type:  BowlingTypeBowlingAlley,
		Style: BowlingStyleCosmicNeon,
		Seed:  42,
	}
	b1, r1, err := BuildBowling(opts)
	if err != nil {
		t.Fatalf("BuildBowling #1: %v", err)
	}
	b2, r2, err := BuildBowling(opts)
	if err != nil {
		t.Fatalf("BuildBowling #2: %v", err)
	}
	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles || !slices.Equal(r1.Materials, r2.Materials) {
		t.Fatalf("non-deterministic report: %+v vs %+v", r1, r2)
	}
	g1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB #1: %v", err)
	}
	g2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB #2: %v", err)
	}
	if !bytes.Equal(g1, g2) {
		t.Fatalf("non-deterministic GLB bytes: len %d vs %d", len(g1), len(g2))
	}
}

func TestBuildBowlingDimensionOverridesAndErrors(t *testing.T) {
	_, report, err := BuildBowling(BowlingOptions{
		Type:   BowlingTypeScoringDesk,
		Style:  BowlingStyleClassicWood,
		Width:  1.60,
		Depth:  1.20,
		Height: 1.85,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("BuildBowling with overrides: %v", err)
	}
	if math.Abs(report.Bounds.Min[1]) > 1e-4 {
		t.Errorf("Bounds.Min.Y = %.6f, want 0", report.Bounds.Min[1])
	}
	if report.Width < 1.4 || report.Height < 1.5 {
		t.Errorf("expected scaled bounds, got %.3fx%.3fx%.3f", report.Width, report.Depth, report.Height)
	}

	badCases := []BowlingOptions{
		{Type: "skee-ball"},
		{Style: "cyberpunk-2099"},
		{Width: -1},
		{Depth: math.NaN()},
		{Height: math.Inf(1)},
	}
	for _, tc := range badCases {
		if _, _, err := BuildBowling(tc); err == nil {
			t.Errorf("expected error for invalid opts %+v, got nil", tc)
		}
	}
}

func TestBuildBowlingSceneYAML(t *testing.T) {
	for _, style := range BowlingStyles() {
		t.Run(style, func(t *testing.T) {
			_, report, err := BuildBowling(BowlingOptions{
				Type:  BowlingTypeBowlingLane,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildBowling: %v", err)
			}
			raw, err := BuildBowlingSceneYAML("bowling_lane.glb", report)
			if err != nil {
				t.Fatalf("BuildBowlingSceneYAML: %v", err)
			}
			parsed, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: "bowling_lane.scene.yaml"})
			if err != nil {
				t.Fatalf("ParseWith: %v", err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("Validate: %v", err)
			}
		})
	}
}
