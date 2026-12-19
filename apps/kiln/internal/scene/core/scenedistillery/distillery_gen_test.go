package scenedistillery

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildDistilleryAllPresets(t *testing.T) {
	types := DistilleryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 distillery presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			built, report, err := BuildDistillery(DistilleryOptions{
				Type:  assetType,
				Style: DistilleryStyleHighlandCopper,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildDistillery(%s): %v", assetType, err)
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
			if len(report.Materials) < 4 {
				t.Fatalf("expected >= 4 distinct PBR materials on %s, got %v", assetType, report.Materials)
			}

			// Exact y=0 grounding.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s MaxY = %.4f, expected > 0.8m", assetType, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, tangents, and translucent glass AlphaBlend on every part.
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
				if p.Material.Name == "spirit_glass" || p.Material.Name == "amber_glass" {
					if p.Material.AlphaMode != render3d.AlphaBlend || p.Material.BaseColor.W >= 1.0 {
						t.Errorf("%s %s expected AlphaBlend translucent material, got mode=%v alpha=%.2f",
							assetType, p.Material.Name, p.Material.AlphaMode, p.Material.BaseColor.W)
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
			sceneYAML, err := BuildDistillerySceneYAML(assetType+".glb", report)
			if err != nil {
				t.Fatalf("BuildDistillerySceneYAML(%s): %v", assetType, err)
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

func TestBuildDistilleryStylesAndEmissive(t *testing.T) {
	styles := DistilleryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 distillery styles, got %d: %v", len(styles), styles)
	}

	seenCopper := make(map[[3]float32]string)
	for _, style := range styles {
		built, report, err := BuildDistillery(DistilleryOptions{
			Type:  DistilleryTypeCopperStill,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildDistillery(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		if !report.HasEmissive {
			t.Errorf("expected warm ember/lamp emissive on copper-still (%s)", style)
		}
		mat := built.Drawables[0].Parts[0].Material
		key := [3]float32{mat.BaseColor.X, mat.BaseColor.Y, mat.BaseColor.Z}
		if prev, dup := seenCopper[key]; dup {
			t.Errorf("style %q shares burnished_copper base color with %q", style, prev)
		}
		seenCopper[key] = style
	}
}

func TestBuildDistilleryDeterminism(t *testing.T) {
	opts := DistilleryOptions{
		Type:  DistilleryTypeStillhouseHall,
		Style: DistilleryStyleKentuckyBourbon,
		Seed:  42,
	}
	builtA, repA, err := BuildDistillery(opts)
	if err != nil {
		t.Fatalf("BuildDistillery A: %v", err)
	}
	builtB, repB, err := BuildDistillery(opts)
	if err != nil {
		t.Fatalf("BuildDistillery B: %v", err)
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

func TestBuildDistilleryDimensionOverrides(t *testing.T) {
	_, defRep, err := BuildDistillery(DistilleryOptions{
		Type:  DistilleryTypeBarrelRick,
		Style: DistilleryStyleVictorianGin,
		Seed:  5,
	})
	if err != nil {
		t.Fatalf("BuildDistillery default: %v", err)
	}
	_, bigRep, err := BuildDistillery(DistilleryOptions{
		Type:   DistilleryTypeBarrelRick,
		Style:  DistilleryStyleVictorianGin,
		Width:  5.2,
		Depth:  2.8,
		Height: 4.4,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildDistillery override: %v", err)
	}
	if bigRep.Width <= defRep.Width || bigRep.Depth <= defRep.Depth || bigRep.Height <= defRep.Height {
		t.Fatalf("expected dimension overrides to scale asset: default=(%.2f,%.2f,%.2f) override=(%.2f,%.2f,%.2f)",
			defRep.Width, defRep.Depth, defRep.Height, bigRep.Width, bigRep.Depth, bigRep.Height)
	}
}

func TestBuildDistilleryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts DistilleryOptions
	}{
		{"unknown type", DistilleryOptions{Type: "reactor"}},
		{"unknown style", DistilleryOptions{Type: DistilleryTypeCopperStill, Style: "neon"}},
		{"negative width", DistilleryOptions{Type: DistilleryTypeMashTun, Width: -2}},
		{"NaN depth", DistilleryOptions{Type: DistilleryTypeMashTun, Depth: math.NaN()}},
		{"Inf height", DistilleryOptions{Type: DistilleryTypeMashTun, Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildDistillery(tc.opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
