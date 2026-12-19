package scenebiome

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestBuildCastleAllPresets(t *testing.T) {
	presets := CastleTypes()
	if len(presets) != 8 {
		t.Fatalf("expected 8 castle presets, got %d: %v", len(presets), presets)
	}

	for _, preset := range presets {
		t.Run(preset, func(t *testing.T) {
			built, rep, err := BuildCastle(CastleOptions{
				Type:  preset,
				Style: CastleStyleRoyalCrimson,
				Seed:  7,
			})
			if err != nil {
				t.Fatalf("BuildCastle(%s): %v", preset, err)
			}
			if rep.Type != preset {
				t.Errorf("rep.Type = %q, want %q", rep.Type, preset)
			}
			if rep.Style != CastleStyleRoyalCrimson {
				t.Errorf("rep.Style = %q, want %q", rep.Style, CastleStyleRoyalCrimson)
			}
			if rep.Vertices < 64 || rep.Triangles < 32 {
				t.Errorf("%s: unexpectedly small mesh: verts=%d tris=%d", preset, rep.Vertices, rep.Triangles)
			}
			if !rep.HasUVs {
				t.Errorf("%s: expected HasUVs=true", preset)
			}
			if !rep.HasTangents {
				t.Errorf("%s: expected HasTangents=true", preset)
			}
			if len(rep.Materials) < 4 {
				t.Errorf("%s: expected >= 4 distinct PBR materials, got %v", preset, rep.Materials)
			}

			// Verify outward unit normals, UVs, tangents, and finite positions.
			for _, d := range built.Drawables {
				for _, part := range d.Parts {
					m := part.Mesh
					if len(m.Positions) == 0 || len(m.Indices) == 0 {
						t.Fatalf("%s part %s is empty", preset, part.Material.Name)
					}
					if len(m.Normals) != len(m.Positions) || len(m.UVs) != len(m.Positions) || len(m.Tangents) != len(m.Positions) {
						t.Fatalf("%s part %s attribute length mismatch (pos=%d nrm=%d uv=%d tan=%d)",
							preset, part.Material.Name, len(m.Positions), len(m.Normals), len(m.UVs), len(m.Tangents))
					}
					for _, n := range m.Normals {
						l := math.Sqrt(float64(n.X*n.X + n.Y*n.Y + n.Z*n.Z))
						if math.IsNaN(l) || math.Abs(l-1.0) > 1e-3 {
							t.Fatalf("%s part %s non-unit normal len=%v", preset, part.Material.Name, l)
						}
					}
				}
			}

			// Verify flush y = 0 grounding.
			if math.Abs(rep.Bounds.Min[1]) > 1e-3 {
				t.Errorf("%s minY = %v, want 0", preset, rep.Bounds.Min[1])
			}
			if rep.Bounds.Max[1] <= 0.8 {
				t.Errorf("%s maxY = %v, want > 0.8", preset, rep.Bounds.Max[1])
			}

			// Export GLB and verify gltf.Load round-trip.
			glb, _, err := sceneexportglb.ExportGLB(built, nil)
			if err != nil {
				t.Fatalf("ExportGLB(%s): %v", preset, err)
			}
			if len(glb) < 12 || string(glb[:4]) != "glTF" {
				t.Fatalf("%s: invalid GLB header", preset)
			}
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s) round-trip failed: %v", preset, err)
			}
			if doc == nil || len(doc.Meshes) == 0 {
				t.Fatalf("gltf.Load(%s) returned empty meshes", preset)
			}

			// Build, parse, and validate companion NSGo Game v4 .scene.yaml.
			sceneDoc, err := BuildCastleSceneDoc(preset+".glb", rep)
			if err != nil {
				t.Fatalf("BuildCastleSceneDoc(%s): %v", preset, err)
			}
			if err := sceneformat.Validate(sceneDoc); err != nil {
				t.Fatalf("sceneformat.Validate(doc %s): %v", preset, err)
			}
			sceneYAML, err := BuildCastleSceneYAML(preset+".glb", rep)
			if err != nil {
				t.Fatalf("BuildCastleSceneYAML(%s): %v", preset, err)
			}
			parsed, err := sceneformat.ParseWith(sceneYAML, sceneformat.ParseOptions{File: preset + ".scene.yaml"})
			if err != nil {
				t.Fatalf("sceneformat.ParseWith(%s): %v", preset, err)
			}
			if err := sceneformat.Validate(parsed); err != nil {
				t.Fatalf("sceneformat.Validate(parsed %s): %v", preset, err)
			}
		})
	}
}

func TestBuildCastleAllStyles(t *testing.T) {
	styles := CastleStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 castle styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[string][]byte, len(styles))
	for _, st := range styles {
		built, rep, err := BuildCastle(CastleOptions{
			Type:  CastleTypeThroneHall,
			Style: st,
			Seed:  5,
		})
		if err != nil {
			t.Fatalf("BuildCastle(style=%s): %v", st, err)
		}
		if rep.Style != st {
			t.Errorf("rep.Style = %q, want %q", rep.Style, st)
		}
		glb, _, err := sceneexportglb.ExportGLB(built, nil)
		if err != nil {
			t.Fatalf("ExportGLB(style=%s): %v", st, err)
		}
		for prevStyle, prevBytes := range seen {
			if bytes.Equal(glb, prevBytes) {
				t.Errorf("styles %q and %q produced identical GLB", prevStyle, st)
			}
		}
		seen[st] = glb
	}
}

func TestBuildCastleDeterminismAndOverrides(t *testing.T) {
	opts := CastleOptions{
		Type:  CastleTypeWarTable,
		Style: CastleStyleObsidianDark,
		Seed:  42,
	}
	b1, _, err := BuildCastle(opts)
	if err != nil {
		t.Fatalf("BuildCastle 1: %v", err)
	}
	glb1, _, err := sceneexportglb.ExportGLB(b1, nil)
	if err != nil {
		t.Fatalf("ExportGLB 1: %v", err)
	}

	b2, _, err := BuildCastle(opts)
	if err != nil {
		t.Fatalf("BuildCastle 2: %v", err)
	}
	glb2, _, err := sceneexportglb.ExportGLB(b2, nil)
	if err != nil {
		t.Fatalf("ExportGLB 2: %v", err)
	}
	if !bytes.Equal(glb1, glb2) {
		t.Fatalf("BuildCastle/ExportGLB is not byte-deterministic for identical options")
	}

	// Different seed varies procedural placement/details.
	optsSeed := opts
	optsSeed.Seed = 101
	b3, _, err := BuildCastle(optsSeed)
	if err != nil {
		t.Fatalf("BuildCastle seed 101: %v", err)
	}
	glb3, _, err := sceneexportglb.ExportGLB(b3, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 101: %v", err)
	}
	if bytes.Equal(glb1, glb3) {
		t.Errorf("different seeds produced identical GLB")
	}

	// Dimension overrides preserve flush y=0 grounding.
	_, repScaled, err := BuildCastle(CastleOptions{
		Type:   CastleTypeGreatHearth,
		Style:  CastleStyleFrostCitadel,
		Width:  5.0,
		Depth:  2.0,
		Height: 4.5,
		Seed:   9,
	})
	if err != nil {
		t.Fatalf("BuildCastle scaled: %v", err)
	}
	if math.Abs(repScaled.Bounds.Min[1]) > 1e-3 {
		t.Errorf("scaled minY = %v, want 0", repScaled.Bounds.Min[1])
	}
	if repScaled.Width != 5.0 || repScaled.Depth != 2.0 || repScaled.Height != 4.5 {
		t.Errorf("unexpected scaled dims: %+v", repScaled)
	}
}

func TestBuildCastleValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		opts CastleOptions
	}{
		{"bad type", CastleOptions{Type: "bunker"}},
		{"bad style", CastleOptions{Style: "neon"}},
		{"negative width", CastleOptions{Width: -2}},
		{"negative depth", CastleOptions{Depth: -2}},
		{"negative height", CastleOptions{Height: -2}},
		{"NaN width", CastleOptions{Width: math.NaN()}},
		{"Inf height", CastleOptions{Height: math.Inf(1)}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := BuildCastle(tc.opts); err == nil {
				t.Errorf("%s: expected error, got nil", tc.name)
			}
		})
	}
}
