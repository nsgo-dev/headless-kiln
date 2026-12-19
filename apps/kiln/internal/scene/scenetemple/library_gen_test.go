package scenetemple

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildLibraryAllPresets(t *testing.T) {
	types := LibraryTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 library presets, got %d: %v", len(types), types)
	}

	for _, preset := range types {
		t.Run(preset, func(t *testing.T) {
			sc, stats, err := BuildLibrary(LibrarySpec{
				Type:  preset,
				Style: LibraryStyleMahogany,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildLibrary(%s): %v", preset, err)
			}
			if sc == nil || sc.Built == nil {
				t.Fatalf("BuildLibrary(%s) returned nil scene", preset)
			}
			if stats.Type != preset {
				t.Fatalf("stats.Type = %q, want %q", stats.Type, preset)
			}
			if stats.Vertices <= 0 || stats.Triangles <= 0 {
				t.Fatalf("empty geometry for %s: %+v", preset, stats)
			}
			if !stats.HasUVs || !stats.HasTangents {
				t.Fatalf("%s: expected HasUVs=true and HasTangents=true, got %+v", preset, stats)
			}
			if len(stats.Materials) < 3 {
				t.Fatalf("%s: expected >= 3 distinct PBR materials, got %v", preset, stats.Materials)
			}

			// Ground alignment: bottom must rest flush on Y = 0.
			if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
				t.Errorf("%s: Bounds.Min.Y = %.6f, want 0", preset, stats.Bounds.Min[1])
			}
			if stats.Bounds.Max[1] <= 0.4 {
				t.Errorf("%s: Bounds.Max.Y = %.4f, want > 0.4m", preset, stats.Bounds.Max[1])
			}

			// Verify outward unit normals, UVs, and tangents on every part.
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
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glbBytes) == 0 || report.Meshes == 0 {
				t.Fatalf("empty GLB export for %s: bytes=%d report=%+v", preset, len(glbBytes), report)
			}
			doc, err := gltf.Load(glbBytes, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", preset, err)
			}
			if len(doc.Meshes) == 0 || len(doc.Materials) != len(stats.Materials) {
				t.Fatalf("gltf.Load(%s) meshes=%d materials=%d want materials=%d",
					preset, len(doc.Meshes), len(doc.Materials), len(stats.Materials))
			}
		})
	}
}

func TestBuildLibraryStylesAndMaterials(t *testing.T) {
	styles := LibraryStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 library styles, got %d: %v", len(styles), styles)
	}

	seenWood := make(map[[3]float32]string)
	seenBrass := make(map[[3]float32]string)
	seenArcane := make(map[[3]float32]string)

	for _, style := range styles {
		sc, stats, err := BuildLibrary(LibrarySpec{
			Type:  LibraryTypeObservatoryStudy,
			Style: style,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildLibrary(style=%s): %v", style, err)
		}
		if stats.Style != style {
			t.Fatalf("stats.Style = %q, want %q", stats.Style, style)
		}
		if !stats.HasEmissive {
			t.Fatalf("style %s observatory-study expected HasEmissive=true", style)
		}

		for _, p := range sc.Built.Drawables[0].Parts {
			switch p.Material.Name {
			case "polished_hardwood":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenWood[key]; dup {
					t.Errorf("style %q shares polished_hardwood color with %q", style, prev)
				}
				seenWood[key] = style
			case "antique_brass":
				key := [3]float32{p.Material.BaseColor.X, p.Material.BaseColor.Y, p.Material.BaseColor.Z}
				if prev, dup := seenBrass[key]; dup {
					t.Errorf("style %q shares antique_brass color with %q", style, prev)
				}
				seenBrass[key] = style
			case "arcane_rune_glow":
				key := [3]float32{p.Material.Emissive.X, p.Material.Emissive.Y, p.Material.Emissive.Z}
				if prev, dup := seenArcane[key]; dup {
					t.Errorf("style %q shares arcane_rune_glow emissive with %q", style, prev)
				}
				seenArcane[key] = style
			}
		}
	}

	// Spot-check signature materials per preset.
	_, orreryStats, err := BuildLibrary(LibrarySpec{Type: LibraryTypeOrrery, Style: LibraryStyleArcane, Seed: 2})
	if err != nil {
		t.Fatalf("orrery: %v", err)
	}
	if !slices.Contains(orreryStats.Materials, "antique_brass") || !slices.Contains(orreryStats.Materials, "marble_plinth") || !slices.Contains(orreryStats.Materials, "golden_sun_glow") || !orreryStats.HasEmissive {
		t.Errorf("orrery missing expected materials/emissive: %+v", orreryStats)
	}

	_, scopeStats, err := BuildLibrary(LibrarySpec{Type: LibraryTypeTelescope, Style: LibraryStyleMahogany, Seed: 2})
	if err != nil {
		t.Fatalf("telescope: %v", err)
	}
	if !slices.Contains(scopeStats.Materials, "antique_brass") || !slices.Contains(scopeStats.Materials, "optical_glass") {
		t.Errorf("telescope missing expected materials: %v", scopeStats.Materials)
	}

	_, lecternStats, err := BuildLibrary(LibrarySpec{Type: LibraryTypeLectern, Style: LibraryStyleGothic, Seed: 2})
	if err != nil {
		t.Fatalf("lectern: %v", err)
	}
	if !slices.Contains(lecternStats.Materials, "arcane_rune_glow") || !slices.Contains(lecternStats.Materials, "aged_parchment") || !lecternStats.HasEmissive {
		t.Errorf("lectern missing expected materials/emissive: %+v", lecternStats)
	}

	// Dimension overrides should scale bounds proportionally.
	_, baseStats, err := BuildLibrary(LibrarySpec{Type: LibraryTypeGrandBookcase, Seed: 4})
	if err != nil {
		t.Fatalf("grand-bookcase default: %v", err)
	}
	_, scaledStats, err := BuildLibrary(LibrarySpec{
		Type:   LibraryTypeGrandBookcase,
		Width:  6.4,
		Depth:  1.44,
		Height: 7.6,
		Seed:   4,
	})
	if err != nil {
		t.Fatalf("grand-bookcase scaled: %v", err)
	}
	if scaledStats.Height < baseStats.Height*1.8 {
		t.Errorf("scaled grand-bookcase height %.2f expected ~2x base %.2f", scaledStats.Height, baseStats.Height)
	}
}

func TestBuildLibraryDeterministic(t *testing.T) {
	spec := LibrarySpec{
		Type:  LibraryTypeObservatoryStudy,
		Style: LibraryStyleArcane,
		Seed:  42,
	}
	sc1, _, err := BuildLibrary(spec)
	if err != nil {
		t.Fatalf("first BuildLibrary: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(sc1.Built, nil)
	if err != nil {
		t.Fatalf("first ExportGLB: %v", err)
	}

	sc2, _, err := BuildLibrary(spec)
	if err != nil {
		t.Fatalf("second BuildLibrary: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(sc2.Built, nil)
	if err != nil {
		t.Fatalf("second ExportGLB: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildLibrary/ExportGLB is not byte-for-byte deterministic")
	}
}

func TestBuildLibrarySceneYAML(t *testing.T) {
	for _, style := range LibraryStyles() {
		t.Run(style, func(t *testing.T) {
			_, stats, err := BuildLibrary(LibrarySpec{
				Type:  LibraryTypeGrandBookcase,
				Style: style,
				Seed:  3,
			})
			if err != nil {
				t.Fatalf("BuildLibrary(%s): %v", style, err)
			}
			raw, err := BuildLibrarySceneYAML("grand_bookcase.glb", stats)
			if err != nil {
				t.Fatalf("BuildLibrarySceneYAML(%s): %v", style, err)
			}
			doc, err := sceneformat.Parse(raw)
			if err != nil {
				t.Fatalf("sceneformat.Parse(%s): %v", style, err)
			}
			if err := sceneformat.Validate(doc); err != nil {
				t.Fatalf("sceneformat.Validate(%s): %v", style, err)
			}
			if doc.Environment == nil || doc.Environment.Sky == nil {
				t.Fatalf("expected atmospheric environment in %s scene", style)
			}
		})
	}
}

func TestBuildLibraryValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		spec LibrarySpec
	}{
		{"bad type", LibrarySpec{Type: "potion-cauldron"}},
		{"bad style", LibrarySpec{Type: LibraryTypeGrandBookcase, Style: "neon-cyber"}},
		{"negative width", LibrarySpec{Type: LibraryTypeGrandBookcase, Width: -2.0}},
		{"negative depth", LibrarySpec{Type: LibraryTypeGrandBookcase, Depth: -2.0}},
		{"negative height", LibrarySpec{Type: LibraryTypeGrandBookcase, Height: -2.0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildLibrary(tc.spec); err == nil {
				t.Errorf("expected error for %s, got nil", tc.name)
			}
		})
	}
}
