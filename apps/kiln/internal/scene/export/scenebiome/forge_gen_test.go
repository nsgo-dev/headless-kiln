package scenebiome

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildForgeAllPresets(t *testing.T) {
	types := ForgeTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 forge presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildForge(ForgeSpec{
				Type:  assetType,
				Style: ForgeStyleMedieval,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildForge(%s): %v", assetType, err)
			}
			if stats.Type != assetType {
				t.Fatalf("stats.Type = %q, want %q", stats.Type, assetType)
			}
			if !stats.Lit {
				t.Fatalf("expected default Lit=true for %s", assetType)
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

func TestBuildForgeStylesAndLit(t *testing.T) {
	styles := ForgeStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 forge styles, got %d: %v", len(styles), styles)
	}

	// Each style should produce distinct forge_stone base colors.
	seenStone := make(map[[3]float32]string)
	for _, style := range styles {
		sc, stats, err := BuildForge(ForgeSpec{
			Type:  ForgeTypeStoneHearth,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildForge(style=%s): %v", style, err)
		}
		if stats.Style != style {
			t.Fatalf("stats.Style = %q, want %q", stats.Style, style)
		}
		stoneMat := sc.Built.Drawables[0].Parts[0].Material
		key := [3]float32{stoneMat.BaseColor.X, stoneMat.BaseColor.Y, stoneMat.BaseColor.Z}
		if prev, dup := seenStone[key]; dup {
			t.Errorf("style %q shares forge_stone base color with %q", style, prev)
		}
		seenStone[key] = style
	}

	// Lit=true vs Lit=false should toggle emissive glow on forge_embers and heated_metal.
	litTrue := true
	litFalse := false
	findMat := func(sc *sceneclothedit1.Scene, name string) (emissiveSum float64, found bool) {
		for _, p := range sc.Built.Drawables[0].Parts {
			if p.Material.Name == name {
				e := p.Material.Emissive
				return float64(e.X + e.Y + e.Z), true
			}
		}
		return 0, false
	}

	scLitHearth, stLitHearth, err := BuildForge(ForgeSpec{Type: ForgeTypeStoneHearth, Style: ForgeStyleDwarven, Lit: &litTrue, Seed: 5})
	if err != nil {
		t.Fatalf("lit stone-hearth: %v", err)
	}
	scColdHearth, stColdHearth, err := BuildForge(ForgeSpec{Type: ForgeTypeStoneHearth, Style: ForgeStyleDwarven, Lit: &litFalse, Seed: 5})
	if err != nil {
		t.Fatalf("unlit stone-hearth: %v", err)
	}
	if !stLitHearth.Lit || stColdHearth.Lit {
		t.Fatalf("Lit flags mismatch: lit=%v cold=%v", stLitHearth.Lit, stColdHearth.Lit)
	}
	if em, ok := findMat(scLitHearth, "forge_embers"); !ok || em <= 0.5 {
		t.Errorf("expected glowing forge_embers when lit=true, found=%v sum=%.4f", ok, em)
	}
	if em, ok := findMat(scColdHearth, "forge_embers"); !ok || em != 0 {
		t.Errorf("expected zero emissive forge_embers when lit=false, found=%v sum=%.4f", ok, em)
	}

	scLitAnvil, _, err := BuildForge(ForgeSpec{Type: ForgeTypeAnvilBlock, Lit: &litTrue, Seed: 5})
	if err != nil {
		t.Fatalf("lit anvil-block: %v", err)
	}
	scColdAnvil, _, err := BuildForge(ForgeSpec{Type: ForgeTypeAnvilBlock, Lit: &litFalse, Seed: 5})
	if err != nil {
		t.Fatalf("unlit anvil-block: %v", err)
	}
	if em, ok := findMat(scLitAnvil, "heated_metal"); !ok || em <= 0.5 {
		t.Errorf("expected glowing heated_metal on anvil-block when lit=true, found=%v sum=%.4f", ok, em)
	}
	if em, ok := findMat(scColdAnvil, "heated_metal"); !ok || em != 0 {
		t.Errorf("expected zero emissive heated_metal on anvil-block when lit=false, found=%v sum=%.4f", ok, em)
	}

	// Smithy shop diorama should include core workshop materials.
	_, shopStats, err := BuildForge(ForgeSpec{Type: ForgeTypeSmithyShop, Seed: 1})
	if err != nil {
		t.Fatalf("smithy-shop: %v", err)
	}
	for _, wantMat := range []string{"forge_stone", "charred_oak", "forged_iron", "polished_steel", "forge_embers", "heated_metal", "sandstone_wheel", "quench_water"} {
		if !slices.Contains(shopStats.Materials, wantMat) {
			t.Errorf("expected %q material in smithy-shop, got %v", wantMat, shopStats.Materials)
		}
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildForge(ForgeSpec{
		Type:   ForgeTypeWorkbench,
		Width:  2.8,
		Depth:  1.2,
		Height: 1.55,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("workbench overrides: %v", err)
	}
	if statsOv.Width < 2.6 || statsOv.Height < 1.50 {
		t.Errorf("expected overridden dimensions near 2.8x1.2x1.55, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}
}

func TestBuildForgeDeterminism(t *testing.T) {
	litTrue := true
	spec := ForgeSpec{
		Type:  ForgeTypeSmithyShop,
		Style: ForgeStyleImperial,
		Lit:   &litTrue,
		Seed:  42,
	}
	scA, statsA, err := BuildForge(spec)
	if err != nil {
		t.Fatalf("BuildForge A: %v", err)
	}
	scB, statsB, err := BuildForge(spec)
	if err != nil {
		t.Fatalf("BuildForge B: %v", err)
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

func TestBuildForgeSceneDocValidation(t *testing.T) {
	for _, lit := range []bool{true, false} {
		litVal := lit
		_, stats, err := BuildForge(ForgeSpec{
			Type:  ForgeTypeSmithyShop,
			Style: ForgeStyleNordic,
			Lit:   &litVal,
			Seed:  9,
		})
		if err != nil {
			t.Fatalf("BuildForge(smithy-shop, lit=%t): %v", lit, err)
		}
		doc, yamlBytes, err := BuildForgeSceneDoc(stats, "smithy_shop.glb")
		if err != nil {
			t.Fatalf("BuildForgeSceneDoc(lit=%t): %v", lit, err)
		}
		if doc.Version != sceneformat.CurrentVersion {
			t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
		}
		if err := sceneformat.Validate(doc); err != nil {
			t.Fatalf("sceneformat.Validate(lit=%t): %v", lit, err)
		}
		decoded, err := sceneformat.Parse(yamlBytes)
		if err != nil {
			t.Fatalf("sceneformat.Parse(lit=%t): %v", lit, err)
		}
		if err := sceneformat.Validate(decoded); err != nil {
			t.Fatalf("sceneformat.Validate(decoded, lit=%t): %v", lit, err)
		}
	}
}

func TestBuildForgeInvalidSpec(t *testing.T) {
	cases := []ForgeSpec{
		{Type: "unknown-forge-prop"},
		{Type: ForgeTypeStoneHearth, Style: "cyberpunk"},
		{Type: ForgeTypeAnvilBlock, Width: -2.0},
		{Type: ForgeTypeQuenchTrough, Depth: -1.0},
		{Type: ForgeTypeGrindstone, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildForge(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
