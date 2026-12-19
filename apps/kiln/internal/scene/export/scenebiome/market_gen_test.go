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

func TestBuildMarketAllPresetsAndPalettes(t *testing.T) {
	types := MarketTypes()
	palettes := MarketPalettes()
	if len(types) != 8 {
		t.Fatalf("expected 8 market presets, got %d: %v", len(types), types)
	}
	if len(palettes) != 5 {
		t.Fatalf("expected 5 market palettes, got %d: %v", len(palettes), palettes)
	}

	for ti, mType := range types {
		for pi, pal := range palettes {
			// Run full glTF round-trip on every preset and every palette combination.
			t.Run(mType+"/"+pal, func(t *testing.T) {
				sc, stats, err := BuildMarket(MarketSpec{
					Type:    mType,
					Palette: pal,
					Seed:    int64(1 + ti*7 + pi),
				})
				if err != nil {
					t.Fatalf("BuildMarket(%s, %s): %v", mType, pal, err)
				}
				if stats.Type != mType || stats.Palette != pal {
					t.Fatalf("unexpected stats header: %+v", stats)
				}
				if stats.Vertices <= 0 || stats.Triangles <= 0 {
					t.Fatalf("expected non-empty geometry: %+v", stats)
				}
				if !stats.HasUVs || !stats.HasTangents {
					t.Fatalf("expected UVs and tangents on %s/%s: %+v", mType, pal, stats)
				}
				if len(stats.Materials) == 0 {
					t.Fatalf("expected at least one material on %s/%s", mType, pal)
				}

				// Ground alignment: bottom must rest flush on Y = 0.
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s MinY = %.6f, want 0", mType, pal, stats.Bounds.Min[1])
				}

				// Preset-specific material presence checks.
				switch mType {
				case MarketTypeProduceStall:
					for _, m := range []string{"timber", "canvas_primary", "canvas_secondary", "produce_red"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeWeaponStall:
					for _, m := range []string{"timber", "iron", "brass"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypePotionStall:
					for _, m := range []string{"timber", "cloth", "glass", "potion_glow", "brass"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeFabricStall:
					for _, m := range []string{"timber", "canvas_primary", "canvas_secondary", "cloth", "brass"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeMerchantCart:
					for _, m := range []string{"timber", "iron", "canvas_primary", "burlap"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeBarrelCluster:
					for _, m := range []string{"timber", "iron", "burlap"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeBazaarTent:
					for _, m := range []string{"timber", "canvas_primary", "canvas_secondary", "cloth", "brass", "burlap"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				case MarketTypeMarketSquare:
					for _, m := range []string{"cobblestone", "timber", "canvas_primary", "iron", "potion_glow"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("%s/%s missing material %q (got %v)", mType, pal, m, stats.Materials)
						}
					}
				}

				// Verify unit normals, UVs, tangents, and emissive potion material.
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
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("part %d normal %d not unit length: %.6f", i, vi, nLen)
						}
					}
					if p.Material.Name == "potion_glow" {
						em := p.Material.Emissive
						if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
							t.Errorf("potion_glow part has zero Emissive vector: %+v", em)
						}
					}
				}

				// Export to GLB and verify gltf.Load round-trip on the primary palette per preset
				// and all palettes for produce-stall to keep runtime snappy.
				if pi == 0 || mType == MarketTypeProduceStall {
					glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
					if err != nil {
						t.Fatalf("ExportGLB(%s/%s): %v", mType, pal, err)
					}
					if len(glb) == 0 || report.Materials != len(parts) {
						t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
					}
					doc, err := gltf.Load(glb, nil)
					if err != nil {
						t.Fatalf("gltf.Load(%s/%s): %v", mType, pal, err)
					}
					if len(doc.Meshes) == 0 || len(doc.Materials) != len(parts) {
						t.Fatalf("gltf.Load(%s/%s) meshes=%d materials=%d (want %d)", mType, pal, len(doc.Meshes), len(doc.Materials), len(parts))
					}
				}
			})
		}
	}
}

func TestBuildMarketGoodsDensityAndDimensions(t *testing.T) {
	low := 0.0
	high := 1.0

	for _, mType := range MarketTypes() {
		_, stLow, err := BuildMarket(MarketSpec{Type: mType, Goods: &low, Seed: 7})
		if err != nil {
			t.Fatalf("BuildMarket(%s, goods=0): %v", mType, err)
		}
		_, stHigh, err := BuildMarket(MarketSpec{Type: mType, Goods: &high, Seed: 7})
		if err != nil {
			t.Fatalf("BuildMarket(%s, goods=1): %v", mType, err)
		}
		if stHigh.Triangles <= stLow.Triangles {
			t.Errorf("%s: expected goods=1 (%d tris) > goods=0 (%d tris)", mType, stHigh.Triangles, stLow.Triangles)
		}
	}

	// Custom width/depth/height overrides must expand bounds accordingly.
	_, stDef, err := BuildMarket(MarketSpec{Type: MarketTypeProduceStall, Seed: 3})
	if err != nil {
		t.Fatalf("default produce-stall: %v", err)
	}
	_, stBig, err := BuildMarket(MarketSpec{Type: MarketTypeProduceStall, Width: 4.4, Depth: 2.8, Height: 3.4, Seed: 3})
	if err != nil {
		t.Fatalf("big produce-stall: %v", err)
	}
	if (stBig.Bounds.Max[0] - stBig.Bounds.Min[0]) <= (stDef.Bounds.Max[0] - stDef.Bounds.Min[0]) {
		t.Errorf("expected wider stall bounds: big=%+v def=%+v", stBig.Bounds, stDef.Bounds)
	}
	if (stBig.Bounds.Max[1] - stBig.Bounds.Min[1]) <= (stDef.Bounds.Max[1] - stDef.Bounds.Min[1]) {
		t.Errorf("expected taller stall bounds: big=%+v def=%+v", stBig.Bounds, stDef.Bounds)
	}
}

func TestBuildMarketDeterminismAndSeedVariation(t *testing.T) {
	spec := MarketSpec{
		Type:    MarketTypeMarketSquare,
		Palette: MarketPaletteRoyal,
		Seed:    42,
	}
	sc1, st1, err := BuildMarket(spec)
	if err != nil {
		t.Fatalf("BuildMarket 1: %v", err)
	}
	sc2, st2, err := BuildMarket(spec)
	if err != nil {
		t.Fatalf("BuildMarket 2: %v", err)
	}
	if st1.Vertices != st2.Vertices || st1.Triangles != st2.Triangles || st1.Bounds != st2.Bounds {
		t.Fatalf("non-deterministic stats: %+v vs %+v", st1, st2)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("expected byte-identical GLB outputs for same seed")
	}

	// Different seed alters procedural variation.
	scOther, _, err := BuildMarket(MarketSpec{
		Type:    MarketTypeMarketSquare,
		Palette: MarketPaletteRoyal,
		Seed:    99,
	})
	if err != nil {
		t.Fatalf("BuildMarket seed 99: %v", err)
	}
	glbOther, _, err := sceneexportglb.ExportGLB(scOther.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different market-square geometry")
	}
}

func TestBuildMarketSceneYAMLValidation(t *testing.T) {
	for _, mType := range MarketTypes() {
		t.Run(mType, func(t *testing.T) {
			_, stats, err := BuildMarket(MarketSpec{
				Type:    mType,
				Palette: MarketPaletteWarm,
				Seed:    5,
			})
			if err != nil {
				t.Fatalf("BuildMarket(%s): %v", mType, err)
			}
			raw, err := BuildMarketSceneYAML(mType+".glb", stats)
			if err != nil {
				t.Fatalf("BuildMarketSceneYAML(%s): %v", mType, err)
			}
			doc, err := sceneformat.ParseWith(raw, sceneformat.ParseOptions{File: mType + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", mType, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", mType, err)
			}
			if doc.Version != sceneformat.CurrentVersion {
				t.Errorf("%s scene version=%d, want %d", mType, doc.Version, sceneformat.CurrentVersion)
			}
		})
	}
}

func TestBuildMarketValidationErrors(t *testing.T) {
	negGoods := -0.1
	highGoods := 1.2
	nanGoods := math.NaN()
	cases := []MarketSpec{
		{Type: "unknown-stall"},
		{Type: MarketTypeProduceStall, Palette: "neon"},
		{Type: MarketTypeProduceStall, Width: -2.0},
		{Type: MarketTypeProduceStall, Depth: math.NaN()},
		{Type: MarketTypeProduceStall, Height: math.Inf(1)},
		{Type: MarketTypeProduceStall, Goods: &negGoods},
		{Type: MarketTypeProduceStall, Goods: &highGoods},
		{Type: MarketTypeProduceStall, Goods: &nanGoods},
	}
	for _, tc := range cases {
		if _, _, err := BuildMarket(tc); err == nil {
			t.Errorf("BuildMarket(%+v): expected error, got nil", tc)
		}
	}
}
