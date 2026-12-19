package scenevfx

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildWatermillAllPresets(t *testing.T) {
	types := WatermillTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 watermill presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			built, report, err := BuildWatermill(WatermillOptions{
				Type:  assetType,
				Style: WatermillStyleCotswoldOak,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildWatermill(%s): %v", assetType, err)
			}
			if report.Type != assetType {
				t.Fatalf("report.Type = %q, want %q", report.Type, assetType)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", assetType, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: %+v", assetType, report)
			}
			if len(report.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", assetType, report.Materials)
			}

			// Exact y=0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s MaxY = %.4f, expected > 0.8m", assetType, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			if len(built.Drawables) != 1 {
				t.Fatalf("expected 1 drawable, got %d", len(built.Drawables))
			}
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
				if p.Material.Name == "millrace_water" {
					if p.Material.AlphaMode != render3d.AlphaBlend || p.Material.BaseColor.W >= 1.0 {
						t.Errorf("%s millrace_water expected AlphaBlend translucent material, got mode=%v alpha=%.2f",
							assetType, p.Material.AlphaMode, p.Material.BaseColor.W)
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

			// Companion .scene.yaml validation.
			sceneYAML, err := BuildWatermillSceneYAML(assetType+".glb", report)
			if err != nil {
				t.Fatalf("BuildWatermillSceneYAML(%s): %v", assetType, err)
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

func TestBuildWatermillStylesAndEmissive(t *testing.T) {
	styles := WatermillStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 watermill styles, got %d: %v", len(styles), styles)
	}

	seenOak := make(map[[3]float32]string)
	for _, style := range styles {
		built, report, err := BuildWatermill(WatermillOptions{
			Type:  WatermillTypePaddleWheel,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildWatermill(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Errorf("expected warm lantern emissive on paddle-wheel (%s)", style)
		}
		mat := built.Drawables[0].Parts[0].Material
		key := [3]float32{mat.BaseColor.X, mat.BaseColor.Y, mat.BaseColor.Z}
		if prev, dup := seenOak[key]; dup {
			t.Errorf("style %q shares weathered_oak base color with %q", style, prev)
		}
		seenOak[key] = style
	}
}

func TestBuildWatermillDeterminism(t *testing.T) {
	opts := WatermillOptions{
		Type:  WatermillTypeTimberWatermill,
		Style: WatermillStyleBlackForest,
		Seed:  42,
	}
	builtA, repA, err := BuildWatermill(opts)
	if err != nil {
		t.Fatalf("BuildWatermill A: %v", err)
	}
	builtB, repB, err := BuildWatermill(opts)
	if err != nil {
		t.Fatalf("BuildWatermill B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bounds != repB.Bounds {
		t.Fatalf("non-deterministic reports: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB outputs are not byte-identical")
	}
}

func TestBuildWatermillDimensionOverrides(t *testing.T) {
	_, defRep, err := BuildWatermill(WatermillOptions{
		Type:  WatermillTypeSluiceGate,
		Style: WatermillStyleMossyGranite,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildWatermill default: %v", err)
	}
	_, bigRep, err := BuildWatermill(WatermillOptions{
		Type:   WatermillTypeSluiceGate,
		Style:  WatermillStyleMossyGranite,
		Width:  5.0,
		Depth:  3.0,
		Height: 4.8,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildWatermill override: %v", err)
	}
	if bigRep.Width <= defRep.Width || bigRep.Depth <= defRep.Depth || bigRep.Height <= defRep.Height {
		t.Fatalf("expected dimension overrides to scale asset: default=(%.2f,%.2f,%.2f) override=(%.2f,%.2f,%.2f)",
			defRep.Width, defRep.Depth, defRep.Height, bigRep.Width, bigRep.Depth, bigRep.Height)
	}
}

func TestBuildWatermillValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts WatermillOptions
	}{
		{"unknown type", WatermillOptions{Type: "reactor"}},
		{"unknown style", WatermillOptions{Type: WatermillTypePaddleWheel, Style: "neon"}},
		{"negative width", WatermillOptions{Type: WatermillTypeSluiceGate, Width: -2}},
		{"NaN depth", WatermillOptions{Type: WatermillTypeSluiceGate, Depth: math.NaN()}},
		{"Inf height", WatermillOptions{Type: WatermillTypeSluiceGate, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildWatermill(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
