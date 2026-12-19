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

func TestBuildIndustrialAllPresets(t *testing.T) {
	types := IndustrialTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 industrial presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildIndustrial(IndustrialSpec{
				Type:  assetType,
				Tiers: 2,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildIndustrial(%s): %v", assetType, err)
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

func TestBuildIndustrialDeterminism(t *testing.T) {
	w := 0.45
	spec := IndustrialSpec{
		Type:      IndustrialTypeScaffolding,
		Tiers:     3,
		Weathered: &w,
		Seed:      42,
	}
	scA, statsA, err := BuildIndustrial(spec)
	if err != nil {
		t.Fatalf("BuildIndustrial A: %v", err)
	}
	scB, statsB, err := BuildIndustrial(spec)
	if err != nil {
		t.Fatalf("BuildIndustrial B: %v", err)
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

func TestBuildIndustrialTiersAndWeathering(t *testing.T) {
	// Multi-tier presets should grow taller and have more triangles with more tiers.
	for _, preset := range []string{IndustrialTypeScaffolding, IndustrialTypePipeRack, IndustrialTypePalletStack} {
		_, stats1, err := BuildIndustrial(IndustrialSpec{Type: preset, Tiers: 1, Seed: 5})
		if err != nil {
			t.Fatalf("%s tiers=1: %v", preset, err)
		}
		_, stats3, err := BuildIndustrial(IndustrialSpec{Type: preset, Tiers: 3, Seed: 5})
		if err != nil {
			t.Fatalf("%s tiers=3: %v", preset, err)
		}
		if stats3.Height <= stats1.Height {
			t.Errorf("%s tiers=3 height (%.3f) should exceed tiers=1 (%.3f)", preset, stats3.Height, stats1.Height)
		}
		if stats3.Triangles <= stats1.Triangles {
			t.Errorf("%s tiers=3 tris (%d) should exceed tiers=1 (%d)", preset, stats3.Triangles, stats1.Triangles)
		}
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildIndustrial(IndustrialSpec{
		Type:   IndustrialTypeGenerator,
		Width:  3.4,
		Depth:  1.8,
		Height: 2.3,
		Seed:   3,
	})
	if err != nil {
		t.Fatalf("generator overrides: %v", err)
	}
	if statsOv.Width < 3.2 || statsOv.Height < 2.1 {
		t.Errorf("expected overridden dimensions near 3.4x1.8x2.3, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}

	// Weathering should increase surface roughness and shift metallic/color.
	cleanW := 0.0
	rustyW := 0.95
	scClean, _, err := BuildIndustrial(IndustrialSpec{Type: IndustrialTypeStorageTank, Weathered: &cleanW, Seed: 1})
	if err != nil {
		t.Fatalf("clean storage-tank: %v", err)
	}
	scRusty, _, err := BuildIndustrial(IndustrialSpec{Type: IndustrialTypeStorageTank, Weathered: &rustyW, Seed: 1})
	if err != nil {
		t.Fatalf("rusty storage-tank: %v", err)
	}
	cleanMat := scClean.Built.Drawables[0].Parts[0].Material
	rustyMat := scRusty.Built.Drawables[0].Parts[0].Material
	if rustyMat.Roughness <= cleanMat.Roughness {
		t.Errorf("expected weathered roughness (%.3f) > clean roughness (%.3f)", rustyMat.Roughness, cleanMat.Roughness)
	}
	if rustyMat.BaseColor == cleanMat.BaseColor {
		t.Errorf("expected weathered base color to differ from clean base color")
	}

	// Control panel should include emissive gauge/indicator materials.
	_, cpStats, err := BuildIndustrial(IndustrialSpec{Type: IndustrialTypeControlPanel, Seed: 1})
	if err != nil {
		t.Fatalf("control-panel: %v", err)
	}
	if !slices.Contains(cpStats.Materials, "gauge_glass") {
		t.Errorf("expected gauge_glass material on control-panel, got %v", cpStats.Materials)
	}
}

func TestBuildIndustrialSceneDocValidation(t *testing.T) {
	_, stats, err := BuildIndustrial(IndustrialSpec{
		Type:  IndustrialTypeSilo,
		Tiers: 2,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("BuildIndustrial(silo): %v", err)
	}
	doc, yamlBytes, err := BuildIndustrialSceneDoc(stats, "silo.glb")
	if err != nil {
		t.Fatalf("BuildIndustrialSceneDoc: %v", err)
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

func TestBuildIndustrialInvalidSpec(t *testing.T) {
	badW := 1.5
	negW := -0.1
	cases := []IndustrialSpec{
		{Type: "unknown-factory-prop"},
		{Type: IndustrialTypeScaffolding, Tiers: -1},
		{Type: IndustrialTypeScaffolding, Tiers: MaxIndustrialTiers + 1},
		{Type: IndustrialTypeGenerator, Weathered: &badW},
		{Type: IndustrialTypeGenerator, Weathered: &negW},
		{Type: IndustrialTypeConveyor, Width: -2.0},
		{Type: IndustrialTypeConveyor, Depth: -1.0},
		{Type: IndustrialTypeConveyor, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildIndustrial(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
