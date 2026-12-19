package scenefloristry

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildBakeryAllPresets(t *testing.T) {
	types := BakeryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 bakery presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildBakery(BakeryOptions{
				Type:  preset,
				Style: BakeryStyleRusticStone,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildBakery(%s): %v", preset, err)
			}
			if report.Type != preset {
				t.Fatalf("report.Type = %q, want %q", report.Type, preset)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: %+v", preset, report)
			}
			if len(report.Materials) < 4 {
				t.Fatalf("expected >= 4 distinct PBR materials on %s, got %v", preset, report.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want 0", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 0.5 {
				t.Errorf("%s MaxY = %.4f, expected > 0.5m", preset, report.Bounds.Max[1])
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
			glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || expReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expReport)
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

func TestBuildBakeryStylesAndOverrides(t *testing.T) {
	styles := BakeryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 bakery styles, got %d: %v", len(styles), styles)
	}

	seenBrick := make(map[[3]float32]string)
	for _, style := range styles {
		built, report, err := BuildBakery(BakeryOptions{
			Type:  BakeryTypeBrickOven,
			Style: style,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildBakery(style=%s): %v", style, err)
		}
		if report.Style != style {
			t.Fatalf("report.Style = %q, want %q", report.Style, style)
		}
		brickMat := built.Drawables[0].Parts[0].Material
		key := [3]float32{brickMat.BaseColor.X, brickMat.BaseColor.Y, brickMat.BaseColor.Z}
		if prev, dup := seenBrick[key]; dup {
			t.Errorf("style %q shares brick_masonry base color with %q", style, prev)
		}
		seenBrick[key] = style
	}

	// Emissive glow on brick-oven, cauldron-hearth, and bakery-interior.
	for _, preset := range []string{BakeryTypeBrickOven, BakeryTypeCauldronHearth, BakeryTypeBakeryInterior} {
		_, rep, err := BuildBakery(BakeryOptions{Type: preset, Seed: 1})
		if err != nil {
			t.Fatalf("%s: %v", preset, err)
		}
		if !rep.HasEmissive || !slices.Contains(rep.Materials, "ember_glow") {
			t.Errorf("%s expected emissive ember_glow material, got hasEmissive=%v mats=%v", preset, rep.HasEmissive, rep.Materials)
		}
	}

	// Non-uniform dimension overrides preserve grounding and unit normals.
	builtOv, repOv, err := BuildBakery(BakeryOptions{
		Type:   BakeryTypePrepCounter,
		Style:  BakeryStyleParisianCafe,
		Width:  2.80,
		Depth:  1.20,
		Height: 1.30,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("prep-counter overrides: %v", err)
	}
	if math.Abs(repOv.Bounds.Min[1]) > 1e-4 {
		t.Errorf("overridden MinY = %.6f, want 0", repOv.Bounds.Min[1])
	}
	if repOv.Width < 2.60 || repOv.Depth < 1.10 {
		t.Errorf("expected overridden dimensions near 2.80x1.20, got %.2fx%.2f", repOv.Width, repOv.Depth)
	}
	for i, p := range builtOv.Drawables[0].Parts {
		for j, n := range p.Mesh.Normals {
			nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
			if math.Abs(nLen-1.0) > 1e-3 {
				t.Fatalf("overridden part %d normal[%d] not unit length: %.6f", i, j, nLen)
			}
		}
	}
}

func TestBuildBakeryDeterminism(t *testing.T) {
	opts := BakeryOptions{
		Type:  BakeryTypeBakeryInterior,
		Style: BakeryStyleCottageOak,
		Seed:  42,
	}
	builtA, repA, err := BuildBakery(opts)
	if err != nil {
		t.Fatalf("BuildBakery A: %v", err)
	}
	builtB, repB, err := BuildBakery(opts)
	if err != nil {
		t.Fatalf("BuildBakery B: %v", err)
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

func TestBuildBakerySceneDocValidation(t *testing.T) {
	_, report, err := BuildBakery(BakeryOptions{
		Type:  BakeryTypeBakeryInterior,
		Style: BakeryStyleModernBistro,
		Seed:  9,
	})
	if err != nil {
		t.Fatalf("BuildBakery(bakery-interior): %v", err)
	}
	doc := BuildBakerySceneDoc("bakery_interior.glb", report)
	if doc.Version != sceneformat.CurrentVersion {
		t.Fatalf("scene version = %d, want %d", doc.Version, sceneformat.CurrentVersion)
	}
	if err := sceneformat.Validate(doc); err != nil {
		t.Fatalf("sceneformat.Validate(doc): %v", err)
	}
	yamlBytes, err := BuildBakerySceneYAML("bakery_interior.glb", report)
	if err != nil {
		t.Fatalf("BuildBakerySceneYAML: %v", err)
	}
	decoded, err := sceneformat.Parse(yamlBytes)
	if err != nil {
		t.Fatalf("sceneformat.Parse: %v", err)
	}
	if err := sceneformat.Validate(decoded); err != nil {
		t.Fatalf("sceneformat.Validate(decoded): %v", err)
	}
}

func TestBuildBakeryInvalidOptions(t *testing.T) {
	cases := []BakeryOptions{
		{Type: "unknown-bakery-prop"},
		{Type: BakeryTypeBrickOven, Style: "neon-cyber"},
		{Type: BakeryTypeBreadRack, Width: -2.0},
		{Type: BakeryTypeBreadRack, Depth: -1.0},
		{Type: BakeryTypeBreadRack, Height: -1.0},
	}
	for i, tc := range cases {
		if _, _, err := BuildBakery(tc); err == nil {
			t.Errorf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
