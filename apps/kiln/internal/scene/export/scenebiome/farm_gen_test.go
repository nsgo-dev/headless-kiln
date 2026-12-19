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

func TestBuildFarmAllPresets(t *testing.T) {
	types := FarmTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 farm presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildFarm(FarmSpec{
				Type:  assetType,
				Style: FarmStyleClassic,
				Crop:  FarmCropWheat,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildFarm(%s): %v", assetType, err)
			}
			if stats.Type != assetType {
				t.Fatalf("stats.Type = %q, want %q", stats.Type, assetType)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", assetType, stats)
			}
			if !stats.HasTangents {
				t.Fatalf("expected glTF tangents on %s", assetType)
			}
			if len(stats.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", assetType, stats.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", assetType, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", assetType, stats.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := sc.Built.Drawables[0].Parts
			if len(parts) != len(stats.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(stats.Materials))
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
			glbBytes, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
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
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(stats.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					assetType, len(doc.Meshes), len(doc.Materials), len(stats.Materials))
			}
		})
	}
}

func TestBuildFarmStylesAndCrops(t *testing.T) {
	styles := FarmStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 farm styles, got %d: %v", len(styles), styles)
	}
	crops := FarmCrops()
	if len(crops) != 3 {
		t.Fatalf("expected 3 farm crops, got %d: %v", len(crops), crops)
	}

	// Each style should produce distinct barn_wood base colors.
	seenWood := make(map[[3]float32]string)
	for _, style := range styles {
		sc, stats, err := BuildFarm(FarmSpec{
			Type:  FarmTypeBarn,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildFarm(style=%s): %v", style, err)
		}
		if stats.Style != style {
			t.Fatalf("stats.Style = %q, want %q", stats.Style, style)
		}
		woodMat := sc.Built.Drawables[0].Parts[0].Material
		key := [3]float32{woodMat.BaseColor.X, woodMat.BaseColor.Y, woodMat.BaseColor.Z}
		if prev, dup := seenWood[key]; dup {
			t.Errorf("style %q shares barn_wood base color with %q", style, prev)
		}
		seenWood[key] = style
	}

	// Test all 3 crops on crop-plot, farm-cart, and farmstead.
	for _, preset := range []string{FarmTypeCropPlot, FarmTypeFarmCart, FarmTypeFarmstead} {
		for _, crop := range crops {
			_, stats, err := BuildFarm(FarmSpec{
				Type:  preset,
				Style: FarmStyleAutumn,
				Crop:  crop,
				Seed:  11,
			})
			if err != nil {
				t.Fatalf("BuildFarm(%s, crop=%s): %v", preset, crop, err)
			}
			if stats.Crop != crop {
				t.Errorf("%s stats.Crop = %q, want %q", preset, stats.Crop, crop)
			}
			if crop == FarmCropPumpkin && !slices.Contains(stats.Materials, "pumpkin_orange") {
				t.Errorf("%s with pumpkin crop missing pumpkin_orange material: %v", preset, stats.Materials)
			}
			if crop == FarmCropCabbage && !slices.Contains(stats.Materials, "crop_foliage") {
				t.Errorf("%s with cabbage crop missing crop_foliage material: %v", preset, stats.Materials)
			}
			if crop == FarmCropWheat && !slices.Contains(stats.Materials, "golden_straw") {
				t.Errorf("%s with wheat crop missing golden_straw material: %v", preset, stats.Materials)
			}
		}
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildFarm(FarmSpec{
		Type:   FarmTypeBarn,
		Width:  8.0,
		Depth:  10.0,
		Height: 7.5,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("barn overrides: %v", err)
	}
	if statsOv.Width < 7.8 || statsOv.Depth < 9.8 || statsOv.Height < 7.2 {
		t.Errorf("expected overridden dimensions near 8.0x10.0x7.5, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}
}

func TestBuildFarmDeterminism(t *testing.T) {
	spec := FarmSpec{
		Type:  FarmTypeFarmstead,
		Style: FarmStyleAutumn,
		Crop:  FarmCropPumpkin,
		Seed:  42,
	}
	scA, statsA, err := BuildFarm(spec)
	if err != nil {
		t.Fatalf("BuildFarm A: %v", err)
	}
	scB, statsB, err := BuildFarm(spec)
	if err != nil {
		t.Fatalf("BuildFarm B: %v", err)
	}
	if statsA.Vertices != statsB.Vertices || statsA.Triangles != statsB.Triangles || statsA.Bounds != statsB.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", statsA, statsB)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("GLB outputs are not byte-identical for identical seeds")
	}
}

func TestBuildFarmSceneDocValidation(t *testing.T) {
	_, stats, err := BuildFarm(FarmSpec{
		Type:  FarmTypeFarmstead,
		Style: FarmStyleClassic,
		Crop:  FarmCropWheat,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("BuildFarm(farmstead): %v", err)
	}
	doc, yamlBytes, err := BuildFarmSceneDoc(stats, "farmstead.glb")
	if err != nil {
		t.Fatalf("BuildFarmSceneDoc: %v", err)
	}
	if doc.Version != sceneformat.CurrentVersion {
		t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate: %v", err)
	}
	decoded, err := sceneformat.Parse(yamlBytes)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(decoded); err != nil {
		t.Fatalf("sceneformat.Validate(decoded): %v", err)
	}
}

func TestBuildFarmInvalidSpec(t *testing.T) {
	cases := []FarmSpec{
		{Type: "unknown-farm-prop"},
		{Type: FarmTypeBarn, Style: "cyberpunk"},
		{Type: FarmTypeCropPlot, Crop: "bamboo"},
		{Type: FarmTypeWell, Width: -2.0},
		{Type: FarmTypeWell, Depth: -1.0},
		{Type: FarmTypeWell, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildFarm(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
