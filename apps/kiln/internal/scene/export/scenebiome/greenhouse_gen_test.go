package scenebiome

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildGreenhouseAllPresets(t *testing.T) {
	types := GreenhouseTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 greenhouse presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			built, rep, err := BuildGreenhouse(GreenhouseOptions{
				Type:  assetType,
				Style: GreenhouseStyleVictorianIron,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildGreenhouse(%s): %v", assetType, err)
			}
			if rep.Type != assetType {
				t.Fatalf("rep.Type = %q, want %q", rep.Type, assetType)
			}
			if rep.Vertices <= 0 || rep.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", assetType, rep)
			}
			if !rep.HasTangents {
				t.Fatalf("expected glTF tangents on %s", assetType)
			}
			if len(rep.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", assetType, rep.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(rep.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", assetType, rep.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(rep.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(rep.Materials))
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
			glbBytes, report, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", assetType, err)
			}
			if len(glbBytes) == 0 || report.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", assetType, len(glbBytes), report)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", assetType, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(rep.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					assetType, len(doc.Meshes), len(doc.Materials), len(rep.Materials))
			}
		})
	}
}

func TestBuildGreenhouseStylesAndOverrides(t *testing.T) {
	styles := GreenhouseStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 greenhouse styles, got %d: %v", len(styles), styles)
	}

	seenFrame := make(map[[3]float32]string)
	for _, style := range styles {
		built, rep, err := BuildGreenhouse(GreenhouseOptions{
			Type:  GreenhouseTypeGlassHouse,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildGreenhouse(style=%s): %v", style, err)
		}
		if rep.Style != style {
			t.Fatalf("rep.Style = %q, want %q", rep.Style, style)
		}
		if !slices.Contains(rep.Materials, "glass_pane") {
			t.Errorf("glass-house (%s) missing glass_pane material: %v", style, rep.Materials)
		}
		frameMat := built.Drawables[0].Parts[0].Material
		key := [3]float32{frameMat.BaseColor.X, frameMat.BaseColor.Y, frameMat.BaseColor.Z}
		if prev, dup := seenFrame[key]; dup {
			t.Errorf("style %q shares frame_metal base color with %q", style, prev)
		}
		seenFrame[key] = style

		if style == GreenhouseStyleHydroScifi {
			foundGrowEmissive := false
			for _, p := range built.Drawables[0].Parts {
				if p.Material.Name == "grow_light" && p.Material.Emissive.X > 1.0 && p.Material.Emissive.Z > 1.0 {
					foundGrowEmissive = true
				}
			}
			if !foundGrowEmissive {
				t.Errorf("hydro-scifi style missing bright emissive grow_light material")
			}
		}
	}

	// Dimension overrides should take effect.
	_, repOv, err := BuildGreenhouse(GreenhouseOptions{
		Type:   GreenhouseTypeGlassHouse,
		Width:  6.0,
		Depth:  7.2,
		Height: 4.4,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("glass-house overrides: %v", err)
	}
	if repOv.Width < 5.8 || repOv.Depth < 7.0 || repOv.Height < 4.2 {
		t.Errorf("expected overridden dimensions near 6.0x7.2x4.4, got %.2fx%.2fx%.2f", repOv.Width, repOv.Depth, repOv.Height)
	}

	// Invalid options should return errors.
	if _, _, err := BuildGreenhouse(GreenhouseOptions{Type: "unknown-prop"}); err == nil {
		t.Errorf("expected error for unknown type")
	}
	if _, _, err := BuildGreenhouse(GreenhouseOptions{Style: "unknown-style"}); err == nil {
		t.Errorf("expected error for unknown style")
	}
	if _, _, err := BuildGreenhouse(GreenhouseOptions{Width: -1}); err == nil {
		t.Errorf("expected error for negative width")
	}
}

func TestBuildGreenhouseDeterminism(t *testing.T) {
	opts := GreenhouseOptions{
		Type:  GreenhouseTypeConservatory,
		Style: GreenhouseStyleBotanicalWhite,
		Seed:  42,
	}
	builtA, repA, err := BuildGreenhouse(opts)
	if err != nil {
		t.Fatalf("BuildGreenhouse A: %v", err)
	}
	builtB, repB, err := BuildGreenhouse(opts)
	if err != nil {
		t.Fatalf("BuildGreenhouse B: %v", err)
	}
	if repA.Vertices != repB.Vertices || repA.Triangles != repB.Triangles || repA.Bounds != repB.Bounds {
		t.Fatalf("non-deterministic report: %+v vs %+v", repA, repB)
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
		t.Fatalf("GLB outputs are not byte-identical for identical seeds")
	}
}

func TestBuildGreenhouseSceneDocValidation(t *testing.T) {
	for _, style := range []string{GreenhouseStyleVictorianIron, GreenhouseStyleHydroScifi} {
		_, rep, err := BuildGreenhouse(GreenhouseOptions{
			Type:  GreenhouseTypeConservatory,
			Style: style,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildGreenhouse(%s): %v", style, err)
		}
		raw, err := BuildGreenhouseSceneYAML("conservatory.glb", rep)
		if err != nil {
			t.Fatalf("BuildGreenhouseSceneYAML(%s): %v", style, err)
		}
		parsed, err := sceneformat.Parse(raw)
		if err != nil {
			t.Fatalf("sceneformat.Parse(%s): %v", style, err)
		}
		if err := sceneformat.Validate(parsed); err != nil {
			t.Fatalf("sceneformat.Validate(%s): %v", style, err)
		}
	}
}
