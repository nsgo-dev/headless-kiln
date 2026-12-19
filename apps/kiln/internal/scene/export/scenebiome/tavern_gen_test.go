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

func TestBuildTavernAllPresets(t *testing.T) {
	types := TavernTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 tavern presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildTavern(TavernSpec{
				Type:  assetType,
				Style: TavernStyleRustic,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildTavern(%s): %v", assetType, err)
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

func TestBuildTavernStylesAndClutter(t *testing.T) {
	styles := TavernStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 tavern styles, got %d: %v", len(styles), styles)
	}

	// Each style should produce distinct wood material colors.
	seenWood := make(map[[3]float32]string)
	for _, style := range styles {
		sc, stats, err := BuildTavern(TavernSpec{
			Type:  TavernTypeBarCounter,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildTavern(style=%s): %v", style, err)
		}
		if stats.Style != style {
			t.Fatalf("stats.Style = %q, want %q", stats.Style, style)
		}
		woodMat := sc.Built.Drawables[0].Parts[0].Material
		key := [3]float32{woodMat.BaseColor.X, woodMat.BaseColor.Y, woodMat.BaseColor.Z}
		if prev, dup := seenWood[key]; dup {
			t.Errorf("style %q shares oak_wood base color with %q", style, prev)
		}
		seenWood[key] = style
	}

	// Clutter=1.0 should produce significantly more geometry than clutter=0.0.
	zeroC := 0.0
	fullC := 1.0
	for _, preset := range []string{TavernTypeBarCounter, TavernTypeFeastTable, TavernTypeWineRack, TavernTypeTavernHall} {
		_, statsSparse, err := BuildTavern(TavernSpec{Type: preset, Clutter: &zeroC, Seed: 11})
		if err != nil {
			t.Fatalf("%s clutter=0: %v", preset, err)
		}
		_, statsDense, err := BuildTavern(TavernSpec{Type: preset, Clutter: &fullC, Seed: 11})
		if err != nil {
			t.Fatalf("%s clutter=1: %v", preset, err)
		}
		if statsDense.Triangles <= statsSparse.Triangles {
			t.Errorf("%s clutter=1 tris (%d) should exceed clutter=0 tris (%d)", preset, statsDense.Triangles, statsSparse.Triangles)
		}
	}

	// Hearth fireplace should include emissive embers and hearth_stone.
	_, hearthStats, err := BuildTavern(TavernSpec{Type: TavernTypeHearthFireplace, Seed: 1})
	if err != nil {
		t.Fatalf("hearth-fireplace: %v", err)
	}
	if !slices.Contains(hearthStats.Materials, "ember_glow") || !slices.Contains(hearthStats.Materials, "hearth_stone") {
		t.Errorf("expected ember_glow and hearth_stone on hearth-fireplace, got %v", hearthStats.Materials)
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildTavern(TavernSpec{
		Type:   TavernTypeFeastTable,
		Width:  3.8,
		Depth:  2.1,
		Height: 0.92,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("feast-table overrides: %v", err)
	}
	if statsOv.Width < 3.6 || statsOv.Height < 0.88 {
		t.Errorf("expected overridden dimensions near 3.8x2.1x0.92, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}
}

func TestBuildTavernDeterminism(t *testing.T) {
	c := 0.75
	spec := TavernSpec{
		Type:    TavernTypeTavernHall,
		Style:   TavernStyleNoble,
		Clutter: &c,
		Seed:    42,
	}
	scA, statsA, err := BuildTavern(spec)
	if err != nil {
		t.Fatalf("BuildTavern A: %v", err)
	}
	scB, statsB, err := BuildTavern(spec)
	if err != nil {
		t.Fatalf("BuildTavern B: %v", err)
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

func TestBuildTavernSceneDocValidation(t *testing.T) {
	_, stats, err := BuildTavern(TavernSpec{
		Type:  TavernTypeTavernHall,
		Style: TavernStyleNordic,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("BuildTavern(tavern-hall): %v", err)
	}
	doc, yamlBytes, err := BuildTavernSceneDoc(stats, "tavern_hall.glb")
	if err != nil {
		t.Fatalf("BuildTavernSceneDoc: %v", err)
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

func TestBuildTavernInvalidSpec(t *testing.T) {
	badC := 1.5
	negC := -0.1
	cases := []TavernSpec{
		{Type: "unknown-tavern-prop"},
		{Type: TavernTypeBarCounter, Style: "cyberpunk"},
		{Type: TavernTypeFeastTable, Clutter: &badC},
		{Type: TavernTypeFeastTable, Clutter: &negC},
		{Type: TavernTypeWineRack, Width: -2.0},
		{Type: TavernTypeWineRack, Depth: -1.0},
		{Type: TavernTypeWineRack, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildTavern(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
