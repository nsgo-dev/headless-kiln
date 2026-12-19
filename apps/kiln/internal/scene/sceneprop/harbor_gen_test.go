package sceneprop

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildHarborAllPresets(t *testing.T) {
	types := HarborTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 harbor presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			built, report, err := BuildHarbor(HarborOptions{
				Type:  preset,
				Style: HarborStyleNewEngland,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildHarbor(%s) failed: %v", preset, err)
			}
			if built == nil || len(built.Drawables) == 0 {
				t.Fatalf("BuildHarbor(%s) returned empty built scene", preset)
			}
			if report.Type != preset || report.Style != HarborStyleNewEngland {
				t.Fatalf("unexpected report header: %+v", report)
			}
			if report.Vertices <= 0 || report.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, report)
			}
			if !report.HasUVs || !report.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: hasUVs=%v hasTangents=%v", preset, report.HasUVs, report.HasTangents)
			}
			if len(report.Materials) < 3 {
				t.Fatalf("expected >= 3 distinct PBR materials on %s, got %v", preset, report.Materials)
			}

			// Flush y = 0 grounding check.
			if math.Abs(report.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: expected Bounds.Min[1] == 0, got %.6f", preset, report.Bounds.Min[1])
			}
			if report.Bounds.Max[1] <= 1.0 {
				t.Errorf("%s: expected Bounds.Max[1] > 1.0m, got %.4f", preset, report.Bounds.Max[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			parts := built.Drawables[0].Parts
			if len(parts) != len(report.Materials) {
				t.Fatalf("parts=%d != materials=%d", len(parts), len(report.Materials))
			}
			for i, p := range parts {
				if len(p.Mesh.Positions) == 0 || len(p.Mesh.Indices) == 0 {
					t.Fatalf("part %d has empty mesh", i)
				}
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

			// GLB export and gltf.Load round-trip.
			glbBytes, expReport, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s) failed: %v", preset, err)
			}
			if len(glbBytes) == 0 || expReport.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), expReport)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(report.Materials) {
				t.Fatalf("gltf.Load(%s): meshes=%d materials=%d want %d", preset, len(doc.Meshes), len(doc.Materials), len(report.Materials))
			}

			// Companion .scene.yaml validation.
			sceneYAML, err := BuildHarborSceneYAML(preset+".glb", report)
			if err != nil {
				t.Fatalf("BuildHarborSceneYAML(%s) failed: %v", preset, err)
			}
			parsedScene, err := sceneformat.Parse(sceneYAML)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s) failed: %v", preset, err)
			}
			if err := sceneformat.Validate(parsedScene); err != nil {
				t.Fatalf("sceneformat.Validate(%s) failed: %v", preset, err)
			}
		})
	}
}

func TestBuildHarborAllStyles(t *testing.T) {
	styles := HarborStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 harbor styles, got %d: %v", len(styles), styles)
	}

	seenPrimary := make(map[[3]float32]string)
	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			built, report, err := BuildHarbor(HarborOptions{
				Type:  HarborTypeLighthouseTower,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildHarbor(style=%s): %v", style, err)
			}
			if report.Style != style {
				t.Fatalf("report.Style = %q, want %q", report.Style, style)
			}
			if !report.HasEmissive {
				t.Fatalf("lighthouse-tower (%s) must have emissive Fresnel beacon", style)
			}

			var (
				foundPrimary bool
				foundGlass   bool
				foundBeacon  bool
				primaryKey   [3]float32
			)
			for _, p := range built.Drawables[0].Parts {
				switch p.Material.Name {
				case "masonry_primary":
					foundPrimary = true
					primaryKey = [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				case "lantern_glass":
					if p.Material.AlphaMode == render3d.AlphaBlend && p.Material.BaseColor.W < 0.8 {
						foundGlass = true
					}
				case "fresnel_beacon":
					if p.Material.Emissive.X > 0.5 || p.Material.Emissive.Y > 0.5 || p.Material.Emissive.Z > 0.5 {
						foundBeacon = true
					}
				}
			}
			if !foundPrimary || !foundGlass || !foundBeacon {
				t.Fatalf("style %s missing core lighthouse materials: primary=%v glass=%v beacon=%v",
					style, foundPrimary, foundGlass, foundBeacon)
			}
			if prev, dup := seenPrimary[primaryKey]; dup {
				t.Errorf("style %q shares masonry_primary color with %q", style, prev)
			}
			seenPrimary[primaryKey] = style
		})
	}
}

func TestBuildHarborHeadlandAndOverrides(t *testing.T) {
	_, report, err := BuildHarbor(HarborOptions{
		Type:  HarborTypeCoastalHeadland,
		Style: HarborStyleStormBeacon,
		Seed:  11,
	})
	if err != nil {
		t.Fatalf("BuildHarbor(coastal-headland): %v", err)
	}
	for _, wantMat := range []string{"masonry_primary", "masonry_stripe", "coastal_granite", "weathered_copper", "marine_brass", "rusted_iron", "lantern_glass", "fresnel_beacon"} {
		if !slices.Contains(report.Materials, wantMat) {
			t.Errorf("coastal-headland missing material %q (got %v)", wantMat, report.Materials)
		}
	}

	_, ovReport, err := BuildHarbor(HarborOptions{
		Type:   HarborTypeFoghornShed,
		Width:  6.0,
		Depth:  4.5,
		Height: 5.0,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildHarbor(foghorn-shed overrides): %v", err)
	}
	if ovReport.Width < 5.5 || ovReport.Height < 4.8 {
		t.Errorf("expected overridden foghorn-shed dimensions near 6.0x4.5x5.0, got %.2fx%.2fx%.2f",
			ovReport.Width, ovReport.Depth, ovReport.Height)
	}
}

func TestBuildHarborDeterminism(t *testing.T) {
	opts := HarborOptions{
		Type:  HarborTypeCoastalHeadland,
		Style: HarborStyleNordicStone,
		Seed:  42,
	}
	b1, r1, err := BuildHarbor(opts)
	if err != nil {
		t.Fatalf("first BuildHarbor: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	b2, r2, err := BuildHarbor(opts)
	if err != nil {
		t.Fatalf("second BuildHarbor: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}

	if r1.Vertices != r2.Vertices || r1.Triangles != r2.Triangles || r1.Bounds != r2.Bounds {
		t.Fatalf("non-deterministic reports: %+v vs %+v", r1, r2)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildHarbor GLB outputs are not byte-identical")
	}
}

func TestBuildHarborErrors(t *testing.T) {
	cases := []HarborOptions{
		{Type: "submarine"},
		{Style: "cyberpunk"},
		{Width: -2},
		{Depth: math.NaN()},
		{Height: math.Inf(1)},
	}
	for _, tc := range cases {
		if _, _, err := BuildHarbor(tc); err == nil {
			t.Errorf("expected error for %+v, got nil", tc)
		}
	}
}
