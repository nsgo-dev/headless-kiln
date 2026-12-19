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

func TestBuildLabAllPresets(t *testing.T) {
	types := LabTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 lab presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildLab(LabSpec{
				Type:  preset,
				Theme: LabThemeCleanWhite,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildLab(%s): %v", preset, err)
			}
			if stats.Type != preset || stats.Theme != LabThemeCleanWhite {
				t.Fatalf("unexpected stats type/theme: %+v", stats)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("expected non-empty geometry for %s: %+v", preset, stats)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("expected UVs and tangents on %s: %+v", preset, stats)
			}
			if len(stats.Materials) < 4 {
				t.Fatalf("expected distinct PBR materials for %s, got %v", preset, stats.Materials)
			}
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s MinY = %.6f, want grounded at 0", preset, stats.Bounds.Min[1])
			}

			// Verify unit normals, UVs, and tangents on every part.
			for _, d := range sc.Built.Drawables {
				for pi, p := range d.Parts {
					if len(p.Mesh.Normals) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d normals count mismatch", d.Object, pi)
					}
					if len(p.Mesh.UVs) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d UVs count mismatch", d.Object, pi)
					}
					if len(p.Mesh.Tangents) != len(p.Mesh.Positions) {
						t.Fatalf("%s part %d tangents count mismatch", d.Object, pi)
					}
					for vi, n := range p.Mesh.Normals {
						nLen := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.Abs(nLen-1.0) > 1e-3 {
							t.Fatalf("%s part %d normal %d not unit length: %.6f", d.Object, pi, vi, nLen)
						}
					}
				}
			}

			// GLB round-trip verification.
			glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) == 0 || report.Meshes == 0 {
				t.Fatalf("unexpected GLB export report for %s: bytes=%d report=%+v", preset, len(glb), report)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) == 0 {
				t.Fatalf("loaded GLB for %s missing meshes or materials", preset)
			}

			// Companion .scene.yaml validation.
			yamlBytes, err := BuildLabSceneYAML(preset+".glb", stats)
			if err != nil {
				t.Fatalf("BuildLabSceneYAML(%s): %v", preset, err)
			}
			sceneDoc, err := sceneformat.Parse(yamlBytes)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", preset, err)
			}
			if err := sceneformat.Validate(sceneDoc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", preset, err)
			}
		})
	}
}

func TestBuildLabAllThemes(t *testing.T) {
	themes := LabThemes()
	if len(themes) != 5 {
		t.Fatalf("expected 5 lab themes, got %d: %v", len(themes), themes)
	}

	seenHull := make(map[[3]int]string)
	for _, theme := range themes {
		sc, stats, err := BuildLab(LabSpec{
			Type:  LabTypeBioTank,
			Theme: theme,
			Seed:  3,
		})
		if err != nil {
			t.Fatalf("BuildLab(%s): %v", theme, err)
		}
		if stats.Theme != theme {
			t.Fatalf("got theme %q, want %q", stats.Theme, theme)
		}
		var foundHull bool
		for _, p := range sc.Built.Drawables[0].Parts {
			if p.Material.Name == "ceramic_hull" {
				foundHull = true
				key := [3]int{
					int(math.Round(float64(p.Material.BaseColor.X) * 1000)),
					int(math.Round(float64(p.Material.BaseColor.Y) * 1000)),
					int(math.Round(float64(p.Material.BaseColor.Z) * 1000)),
				}
				if prev, dup := seenHull[key]; dup {
					t.Errorf("theme %s ceramic_hull color collides with %s: %v", theme, prev, key)
				}
				seenHull[key] = theme
			}
		}
		if !foundHull {
			t.Fatalf("theme %s missing ceramic_hull material", theme)
		}
	}
}

func TestBuildLabGlowVariation(t *testing.T) {
	emissiveMag := func(glow float64) float64 {
		g := glow
		sc, stats, err := BuildLab(LabSpec{
			Type:  LabTypeCryoPod,
			Theme: LabThemeBioGreen,
			Glow:  &g,
			Seed:  11,
		})
		if err != nil {
			t.Fatalf("BuildLab(glow=%v): %v", glow, err)
		}
		if !slices.Contains(stats.Materials, "bio_glow") {
			t.Fatalf("expected bio_glow material, got %v", stats.Materials)
		}
		for _, p := range sc.Built.Drawables[0].Parts {
			if p.Material.Name == "bio_glow" {
				e := p.Material.Emissive
				return math.Sqrt(float64(e.X*e.X + e.Y*e.Y + e.Z*e.Z))
			}
		}
		t.Fatalf("bio_glow part not found")
		return 0
	}

	m0 := emissiveMag(0.0)
	m15 := emissiveMag(1.5)
	m30 := emissiveMag(3.0)

	if m0 != 0 {
		t.Errorf("glow=0 emissive magnitude = %v, want 0", m0)
	}
	if m15 <= 0 {
		t.Errorf("glow=1.5 emissive magnitude = %v, want > 0", m15)
	}
	if math.Abs(m30-2.0*m15) > 1e-3 {
		t.Errorf("expected glow=3.0 to double glow=1.5 emissive: m15=%v m30=%v", m15, m30)
	}
}

func TestBuildLabDimensionOverrides(t *testing.T) {
	_, stats, err := BuildLab(LabSpec{
		Type:   LabTypeServerRack,
		Width:  1.4,
		Depth:  1.6,
		Height: 3.1,
		Seed:   5,
	})
	if err != nil {
		t.Fatalf("BuildLab(overrides): %v", err)
	}
	if math.Abs(stats.Height-3.1) > 0.15 {
		t.Errorf("height override = %.3f, want ~3.1", stats.Height)
	}
	if math.Abs(stats.Width-1.4) > 0.15 {
		t.Errorf("width override = %.3f, want ~1.4", stats.Width)
	}
	if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
		t.Errorf("MinY = %.6f, want 0", stats.Bounds.Min[1])
	}
}

func TestBuildLabDeterminism(t *testing.T) {
	g := 2.0
	spec := LabSpec{
		Type:  LabTypeResearchBay,
		Theme: LabThemeDarkOps,
		Glow:  &g,
		Seed:  99,
	}
	scA, statsA, err := BuildLab(spec)
	if err != nil {
		t.Fatalf("BuildLab A: %v", err)
	}
	glbA, _, err := sceneexportglb.ExportGLB(scA.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB A: %v", err)
	}
	yamlA, err := BuildLabSceneYAML("bay.glb", statsA)
	if err != nil {
		t.Fatalf("BuildLabSceneYAML A: %v", err)
	}

	scB, statsB, err := BuildLab(spec)
	if err != nil {
		t.Fatalf("BuildLab B: %v", err)
	}
	glbB, _, err := sceneexportglb.ExportGLB(scB.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB B: %v", err)
	}
	yamlB, err := BuildLabSceneYAML("bay.glb", statsB)
	if err != nil {
		t.Fatalf("BuildLabSceneYAML B: %v", err)
	}

	if !bytes.Equal(glbA, glbB) {
		t.Fatalf("ExportGLB outputs are not byte-identical for identical specs")
	}
	if !bytes.Equal(yamlA, yamlB) {
		t.Fatalf("BuildLabSceneYAML outputs are not byte-identical for identical specs")
	}
}

func TestBuildLabValidationErrors(t *testing.T) {
	negGlow := -0.1
	highGlow := 3.5
	nanGlow := math.NaN()
	cases := []LabSpec{
		{Type: "unknown-lab"},
		{Type: LabTypeCryoPod, Theme: "neon-pink"},
		{Type: LabTypeCryoPod, Glow: &negGlow},
		{Type: LabTypeCryoPod, Glow: &highGlow},
		{Type: LabTypeCryoPod, Glow: &nanGlow},
		{Type: LabTypeCryoPod, Width: -1.0},
		{Type: LabTypeCryoPod, Depth: -0.5},
		{Type: LabTypeCryoPod, Height: math.Inf(1)},
	}
	for _, spec := range cases {
		if _, _, err := BuildLab(spec); err == nil {
			t.Errorf("expected error for invalid spec %+v, got nil", spec)
		}
	}
	if _, err := BuildLabSceneYAML("", LabStats{Type: LabTypeCryoPod}); err == nil {
		t.Errorf("expected error for empty modelPath in BuildLabSceneYAML")
	}
}
