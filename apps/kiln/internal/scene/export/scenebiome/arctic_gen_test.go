package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildArcticAllPresets(t *testing.T) {
	types := ArcticTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 arctic presets, got %d: %v", len(types), types)
	}

	for _, assetType := range types {
		t.Run(assetType, func(t *testing.T) {
			sc, stats, err := BuildArctic(ArcticSpec{
				Type:    assetType,
				Palette: ArcticPaletteDaylight,
				Seed:    7,
			})
			if err != nil {
				t.Fatalf("BuildArctic(%s): %v", assetType, err)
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

func TestBuildArcticPalettesAndSnow(t *testing.T) {
	palettes := ArcticPalettes()
	if len(palettes) != 4 {
		t.Fatalf("expected 4 arctic palettes, got %d: %v", len(palettes), palettes)
	}

	// Each palette should produce distinct packed_snow base colors.
	seenSnow := make(map[[3]float32]string)
	for _, pal := range palettes {
		sc, stats, err := BuildArctic(ArcticSpec{
			Type:    ArcticTypeIgloo,
			Palette: pal,
			Seed:    3,
		})
		if err != nil {
			t.Fatalf("BuildArctic(palette=%s): %v", pal, err)
		}
		if stats.Palette != pal {
			t.Fatalf("stats.Palette = %q, want %q", stats.Palette, pal)
		}
		snowMat := sc.Built.Drawables[0].Parts[0].Material
		key := [3]float32{snowMat.BaseColor.X, snowMat.BaseColor.Y, snowMat.BaseColor.Z}
		if prev, dup := seenSnow[key]; dup {
			t.Errorf("palette %q shares packed_snow base color with %q", pal, prev)
		}
		seenSnow[key] = pal
	}

	// Test -snow variation (0.0 vs 0.5 vs 1.0) across presets.
	snowZero := 0.0
	snowHalf := 0.5
	snowFull := 1.0
	_, st0, err := BuildArctic(ArcticSpec{Type: ArcticTypeSnowPine, Snow: &snowZero, Seed: 11})
	if err != nil {
		t.Fatalf("snow-pine snow=0: %v", err)
	}
	_, st5, err := BuildArctic(ArcticSpec{Type: ArcticTypeSnowPine, Snow: &snowHalf, Seed: 11})
	if err != nil {
		t.Fatalf("snow-pine snow=0.5: %v", err)
	}
	_, st1, err := BuildArctic(ArcticSpec{Type: ArcticTypeSnowPine, Snow: &snowFull, Seed: 11})
	if err != nil {
		t.Fatalf("snow-pine snow=1: %v", err)
	}
	if st0.Snow != 0.0 || st5.Snow != 0.5 || st1.Snow != 1.0 {
		t.Fatalf("unexpected snow stats: %.2f, %.2f, %.2f", st0.Snow, st5.Snow, st1.Snow)
	}
	if st1.Triangles <= st0.Triangles {
		t.Errorf("expected snow=1.0 (%d tris) to add snow geometry over snow=0.0 (%d tris)", st1.Triangles, st0.Triangles)
	}
	if st1.Height <= st0.Height {
		t.Errorf("expected snow=1.0 height (%.3f) > snow=0.0 height (%.3f)", st1.Height, st0.Height)
	}
	if len(st0.Materials) < 3 {
		t.Errorf("expected >= 3 materials even at snow=0, got %v", st0.Materials)
	}

	// Dimension overrides should take effect.
	_, statsOv, err := BuildArctic(ArcticSpec{
		Type:   ArcticTypePolarCabin,
		Width:  7.0,
		Depth:  5.8,
		Height: 5.5,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("polar-cabin overrides: %v", err)
	}
	if statsOv.Width < 5.5 || statsOv.Depth < 5.0 || statsOv.Height < 5.2 {
		t.Errorf("expected overridden dimensions near 7.0x5.8x5.5, got %.2fx%.2fx%.2f", statsOv.Width, statsOv.Depth, statsOv.Height)
	}
}

func TestBuildArcticDeterminism(t *testing.T) {
	snow := 0.85
	spec := ArcticSpec{
		Type:    ArcticTypeArcticOutpost,
		Palette: ArcticPaletteAurora,
		Snow:    &snow,
		Seed:    42,
	}
	scA, statsA, err := BuildArctic(spec)
	if err != nil {
		t.Fatalf("BuildArctic A: %v", err)
	}
	scB, statsB, err := BuildArctic(spec)
	if err != nil {
		t.Fatalf("BuildArctic B: %v", err)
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

func TestBuildArcticSceneDocValidation(t *testing.T) {
	for _, pal := range ArcticPalettes() {
		t.Run(pal, func(t *testing.T) {
			_, stats, err := BuildArctic(ArcticSpec{
				Type:    ArcticTypeArcticOutpost,
				Palette: pal,
				Seed:    9,
			})
			if err != nil {
				t.Fatalf("BuildArctic(outpost, %s): %v", pal, err)
			}
			doc, yamlBytes, err := BuildArcticSceneDoc(stats, "arctic_outpost.glb")
			if err != nil {
				t.Fatalf("BuildArcticSceneDoc(%s): %v", pal, err)
			}
			if doc.Version != sceneformat.CurrentVersion {
				t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", pal, err)
			}
			decoded, err := sceneformat.Parse(yamlBytes)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", pal, err)
			}
			if err := sceneformat.Validate(decoded); err != nil {
				t.Fatalf("sceneformat.Validate(decoded, %s): %v", pal, err)
			}
		})
	}
}

func TestBuildArcticInvalidSpec(t *testing.T) {
	negSnow := -0.1
	highSnow := 1.5
	cases := []ArcticSpec{
		{Type: "unknown-arctic-prop"},
		{Type: ArcticTypeIgloo, Palette: "tropical"},
		{Type: ArcticTypeIgloo, Snow: &negSnow},
		{Type: ArcticTypeIgloo, Snow: &highSnow},
		{Type: ArcticTypeIceberg, Width: -2.0},
		{Type: ArcticTypeIceberg, Depth: -1.0},
		{Type: ArcticTypeIceberg, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildArctic(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
