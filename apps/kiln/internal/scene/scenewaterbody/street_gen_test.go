package scenewaterbody

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestStreetGenAllPiecesAndThemes(t *testing.T) {
	pieces := StreetPieces()
	themes := StreetThemes()
	if len(pieces) != 10 {
		t.Fatalf("expected 10 street pieces, got %d: %v", len(pieces), pieces)
	}
	if len(themes) != 4 {
		t.Fatalf("expected 4 street themes, got %d: %v", len(themes), themes)
	}

	type heightRange struct {
		minH, maxH float64
	}
	metricHeights := map[string]heightRange{
		StreetPieceStreetlight:    {4.50, 5.40},
		StreetPieceTrafficLight:   {4.30, 5.10},
		StreetPieceFireHydrant:    {0.78, 0.92},
		StreetPieceBench:          {0.80, 0.96},
		StreetPieceTrashBin:       {0.94, 1.15},
		StreetPieceBusStop:        {2.50, 2.85},
		StreetPieceMailbox:        {1.20, 1.38},
		StreetPieceBollard:        {0.84, 1.02},
		StreetPieceVendingMachine: {1.84, 2.02},
		StreetPiecePhoneBooth:     {2.35, 2.60},
	}

	for _, piece := range pieces {
		for _, theme := range themes {
			t.Run(piece+"/"+theme, func(t *testing.T) {
				sc, stats, err := BuildStreet(StreetSpec{
					Piece: piece,
					Theme: theme,
					Scale: 1.0,
					Seed:  1,
				})
				if err != nil {
					t.Fatalf("BuildStreet(%s, %s): %v", piece, theme, err)
				}
				if stats.Piece != piece || stats.Theme != theme || !stats.Lit {
					t.Fatalf("stats piece/theme/lit = %s/%s/%t, want %s/%s/true", stats.Piece, stats.Theme, stats.Lit, piece, theme)
				}
				if stats.Vertices <= 0 || stats.Triangles <= 0 {
					t.Fatalf("expected non-empty geometry: %+v", stats)
				}
				if !stats.HasTangents {
					t.Fatalf("expected glTF tangents on %s/%s", piece, theme)
				}
				if len(stats.Materials) == 0 {
					t.Fatalf("expected at least one material on %s/%s", piece, theme)
				}

				// Ground alignment: bottom must rest flush on Y = 0.
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s MinY = %.6f, want 0", piece, theme, stats.Bounds.Min[1])
				}

				// Realistic metric street scale height sanity.
				hr := metricHeights[piece]
				height := stats.Bounds.Max[1] - stats.Bounds.Min[1]
				if height < hr.minH || height > hr.maxH {
					t.Errorf("%s/%s height = %.4f, want in [%.2f, %.2f]", piece, theme, height, hr.minH, hr.maxH)
				}

				// Piece-specific material and socket checks.
				switch piece {
				case StreetPieceStreetlight:
					if !slices.Contains(stats.Materials, "emissive") {
						t.Errorf("streetlight/%s expected emissive diffuser material, got %v", theme, stats.Materials)
					}
					if !slices.Contains(stats.Sockets, "socket_light") {
						t.Errorf("streetlight/%s expected socket_light in stats.Sockets, got %v", theme, stats.Sockets)
					}
					if _, ok := sc.Built.Objects["socket_light"]; !ok {
						t.Errorf("streetlight/%s missing socket_light node in Built.Objects", theme)
					}
				case StreetPieceTrafficLight:
					for _, sig := range []string{"signal_red", "signal_amber", "signal_green"} {
						if !slices.Contains(stats.Materials, sig) {
							t.Errorf("traffic-light/%s missing %s material: %v", theme, sig, stats.Materials)
						}
					}
				case StreetPieceBusStop, StreetPieceVendingMachine, StreetPiecePhoneBooth:
					if !slices.Contains(stats.Materials, "glass") {
						t.Errorf("%s/%s expected glass material, got %v", piece, theme, stats.Materials)
					}
					if !slices.Contains(stats.Materials, "emissive") {
						t.Errorf("%s/%s expected emissive material, got %v", piece, theme, stats.Materials)
					}
				case StreetPieceBollard:
					if !slices.Contains(stats.Materials, "emissive") {
						t.Errorf("bollard/%s expected emissive collar material, got %v", theme, stats.Materials)
					}
				}

				// Verify normals, UVs, tangents, and emissive vectors on every part.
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
					switch p.Material.Name {
					case "emissive", "emissive_alt", "signal_red", "signal_amber", "signal_green":
						em := p.Material.Emissive
						if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
							t.Errorf("%s/%s lit part %q has zero Emissive vector: %+v", piece, theme, p.Material.Name, em)
						}
					}
				}

				// GLB export and reload round-trip.
				glb, report, err := ExportStreetGLB(sc, stats)
				if err != nil {
					t.Fatalf("ExportStreetGLB(%s/%s): %v", piece, theme, err)
				}
				if len(glb) == 0 || report.Materials != len(parts) {
					t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
				}
				fsys := fstest.MapFS{"street.glb": &fstest.MapFile{Data: glb}}
				reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "street.glb", scenecore2.ImportOptions{})
				if err != nil {
					t.Fatalf("LoadModelFS(%s/%s): %v", piece, theme, err)
				}
				if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
					t.Fatalf("reloaded GLB for %s/%s has no drawable parts", piece, theme)
				}
				if piece == StreetPieceStreetlight {
					doc, err := gltf.Load(glb, nil)
					if err != nil {
						t.Fatalf("gltf.Load(streetlight/%s): %v", theme, err)
					}
					foundSocket := false
					for _, n := range doc.Nodes {
						if n.Name == "socket_light" && n.Mesh < 0 {
							foundSocket = true
							break
						}
					}
					if !foundSocket {
						t.Errorf("exported GLB for streetlight/%s missing empty socket_light node", theme)
					}
				}
			})
		}
	}
}

func TestStreetGenLitToggleDisablesEmissive(t *testing.T) {
	litTrue := true
	litFalse := false
	litPieces := []string{
		StreetPieceStreetlight,
		StreetPieceTrafficLight,
		StreetPieceBusStop,
		StreetPieceBollard,
		StreetPieceVendingMachine,
		StreetPiecePhoneBooth,
	}

	for _, piece := range litPieces {
		scLit, stLit, err := BuildStreet(StreetSpec{Piece: piece, Theme: StreetThemeCyberpunk, Lit: &litTrue, Seed: 3})
		if err != nil {
			t.Fatalf("BuildStreet(%s, lit=true): %v", piece, err)
		}
		scUnlit, stUnlit, err := BuildStreet(StreetSpec{Piece: piece, Theme: StreetThemeCyberpunk, Lit: &litFalse, Seed: 3})
		if err != nil {
			t.Fatalf("BuildStreet(%s, lit=false): %v", piece, err)
		}
		if !stLit.Lit || stUnlit.Lit {
			t.Fatalf("%s lit flags mismatch: lit=%t unlit=%t", piece, stLit.Lit, stUnlit.Lit)
		}

		// Lit version must have at least one non-zero emissive material.
		foundLitEmissive := false
		for _, p := range scLit.Built.Drawables[0].Parts {
			em := p.Material.Emissive
			if em.X > 0 || em.Y > 0 || em.Z > 0 {
				foundLitEmissive = true
				break
			}
		}
		if !foundLitEmissive {
			t.Errorf("%s lit=true expected at least one non-zero emissive material", piece)
		}

		// Unlit version must have zero emissive on every material.
		for _, p := range scUnlit.Built.Drawables[0].Parts {
			em := p.Material.Emissive
			if em.X != 0 || em.Y != 0 || em.Z != 0 {
				t.Errorf("%s lit=false part %q still has non-zero Emissive: %+v", piece, p.Material.Name, em)
			}
		}
	}
}

func TestStreetGenDeterminismScaleAndThemes(t *testing.T) {
	spec := StreetSpec{
		Piece: StreetPieceVendingMachine,
		Theme: StreetThemeCyberpunk,
		Scale: 1.0,
		Seed:  42,
	}
	sc1, st1, err := BuildStreet(spec)
	if err != nil {
		t.Fatalf("BuildStreet 1: %v", err)
	}
	sc2, st2, err := BuildStreet(spec)
	if err != nil {
		t.Fatalf("BuildStreet 2: %v", err)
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

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildStreet(StreetSpec{Piece: StreetPieceFireHydrant, Theme: StreetThemeModern, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("hydrant 1x: %v", err)
	}
	_, stTwo, err := BuildStreet(StreetSpec{Piece: StreetPieceFireHydrant, Theme: StreetThemeModern, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("hydrant 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-3 ||
			math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-3 {
			t.Errorf("axis %d bounds not 2x scaled: 1x=[%.4f,%.4f] 2x=[%.4f,%.4f]",
				axis, stOne.Bounds.Min[axis], stOne.Bounds.Max[axis], stTwo.Bounds.Min[axis], stTwo.Bounds.Max[axis])
		}
	}

	// Distinct themes produce distinct GLB outputs for the same piece and seed.
	scMod, _, _ := BuildStreet(StreetSpec{Piece: StreetPieceStreetlight, Theme: StreetThemeModern, Seed: 5})
	scVin, _, _ := BuildStreet(StreetSpec{Piece: StreetPieceStreetlight, Theme: StreetThemeVintage, Seed: 5})
	glbMod, _, _ := sceneexportglb.ExportGLB(scMod.Built, nil)
	glbVin, _, _ := sceneexportglb.ExportGLB(scVin.Built, nil)
	if bytes.Equal(glbMod, glbVin) {
		t.Errorf("expected modern and vintage streetlights to differ")
	}
}

func TestStreetGenValidationErrors(t *testing.T) {
	cases := []StreetSpec{
		{Piece: "billboard-tower", Theme: StreetThemeModern},
		{Piece: StreetPieceBench, Theme: "baroque"},
		{Piece: StreetPieceBollard, Theme: StreetThemeModern, Scale: -1.0},
		{Piece: StreetPieceBollard, Theme: StreetThemeModern, Scale: math.NaN()},
	}
	for _, tc := range cases {
		if _, _, err := BuildStreet(tc); err == nil {
			t.Errorf("BuildStreet(%+v): expected error, got nil", tc)
		}
	}
}
