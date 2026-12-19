package sceneobject

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestCampGenAllPiecesAndStyles(t *testing.T) {
	pieces := CampPieces()
	styles := CampStyles()
	if len(pieces) != 9 {
		t.Fatalf("expected 9 camp pieces, got %d: %v", len(pieces), pieces)
	}
	if len(styles) != 4 {
		t.Fatalf("expected 4 camp styles, got %d: %v", len(styles), styles)
	}

	type heightRange struct {
		minH, maxH float64
	}
	expectedHeights := map[string]heightRange{
		CampPieceTent:       {1.40, 2.20},
		CampPieceCampfire:   {0.20, 0.50},
		CampPieceCookingPot: {1.50, 1.90},
		CampPieceBedroll:    {0.18, 0.35},
		CampPieceWoodpile:   {0.70, 1.15},
		CampPieceWatchtower: {4.20, 5.00},
		CampPieceBarricade:  {1.10, 1.50},
		CampPieceWell:       {2.50, 3.10},
		CampPieceCampsite:   {1.40, 2.20},
	}

	for _, piece := range pieces {
		for _, style := range styles {
			t.Run(piece+"/"+style, func(t *testing.T) {
				sc, stats, err := BuildCamp(CampSpec{
					Piece: piece,
					Style: style,
					Scale: 1.0,
					Seed:  1,
				})
				if err != nil {
					t.Fatalf("BuildCamp(%s, %s): %v", piece, style, err)
				}
				if stats.Piece != piece || stats.Style != style || !stats.Lit {
					t.Fatalf("unexpected stats header: %+v", stats)
				}
				if stats.Vertices <= 0 || stats.Triangles <= 0 {
					t.Fatalf("expected non-empty geometry: %+v", stats)
				}
				if !stats.HasTangents {
					t.Fatalf("expected glTF tangents on %s/%s", piece, style)
				}
				if len(stats.Materials) == 0 {
					t.Fatalf("expected at least one material on %s/%s", piece, style)
				}

				// Ground alignment: bottom must rest flush on Y = 0.
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s MinY = %.6f, want 0", piece, style, stats.Bounds.Min[1])
				}

				// Height sanity check.
				hr := expectedHeights[piece]
				height := stats.Bounds.Max[1] - stats.Bounds.Min[1]
				if height < hr.minH || height > hr.maxH {
					t.Errorf("%s/%s height = %.4f, want in [%.2f, %.2f]", piece, style, height, hr.minH, hr.maxH)
				}

				// Piece-specific material & socket checks.
				switch piece {
				case CampPieceCampfire:
					for _, m := range []string{"stone", "charred", "ember"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("campfire/%s missing material %q (got %v)", style, m, stats.Materials)
						}
					}
					if _, ok := sc.Built.Objects["socket_flame"]; !ok {
						t.Errorf("campfire/%s missing socket_flame node", style)
					}
				case CampPieceCookingPot:
					for _, m := range []string{"wood", "rope", "metal", "ember"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("cooking-pot/%s missing material %q (got %v)", style, m, stats.Materials)
						}
					}
					if _, ok := sc.Built.Objects["socket_flame"]; !ok {
						t.Errorf("cooking-pot/%s missing socket_flame node", style)
					}
				case CampPieceWoodpile:
					for _, m := range []string{"bark", "wood_end", "wood", "metal"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("woodpile/%s missing material %q (got %v)", style, m, stats.Materials)
						}
					}
				case CampPieceWell:
					for _, m := range []string{"stone", "wood", "roof", "rope", "metal", "water"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("well/%s missing material %q (got %v)", style, m, stats.Materials)
						}
					}
				case CampPieceCampsite:
					for _, m := range []string{"canvas", "wood", "bark", "wood_end", "stone", "metal", "rope", "ember"} {
						if !slices.Contains(stats.Materials, m) {
							t.Errorf("campsite/%s missing material %q (got %v)", style, m, stats.Materials)
						}
					}
					if _, ok := sc.Built.Objects["socket_flame"]; !ok {
						t.Errorf("campsite/%s missing socket_flame node", style)
					}
					width := stats.Bounds.Max[0] - stats.Bounds.Min[0]
					if width < 5.0 {
						t.Errorf("campsite/%s width = %.4f, want >= 5.0", style, width)
					}
				}

				// Verify normals, UVs, tangents, and lit emissive vectors on every part.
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
					if p.Material.Name == "ember" {
						em := p.Material.Emissive
						if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
							t.Errorf("lit ember part has zero Emissive vector: %+v", em)
						}
					}
				}

				// GLB export and reload round-trip.
				glb, report, err := sceneexportglb.ExportGLB(sc.Built, nil)
				if err != nil {
					t.Fatalf("ExportGLB(%s/%s): %v", piece, style, err)
				}
				if len(glb) == 0 || report.Materials != len(parts) {
					t.Fatalf("unexpected GLB export: bytes=%d materials=%d (want %d)", len(glb), report.Materials, len(parts))
				}
				fsys := fstest.MapFS{"camp.glb": &fstest.MapFile{Data: glb}}
				reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "camp.glb", scenecore2.ImportOptions{})
				if err != nil {
					t.Fatalf("LoadModelFS(%s/%s): %v", piece, style, err)
				}
				if len(reloaded.Built.Drawables) == 0 || len(reloaded.Built.Drawables[0].Parts) == 0 {
					t.Fatalf("reloaded GLB for %s/%s has no drawable parts", piece, style)
				}
			})
		}
	}
}

func TestCampGenLitToggle(t *testing.T) {
	litFalse := false
	litTrue := true

	for _, piece := range []string{CampPieceCampfire, CampPieceCookingPot, CampPieceCampsite} {
		scLit, stLit, err := BuildCamp(CampSpec{Piece: piece, Style: CampStyleFrontier, Lit: &litTrue, Seed: 3})
		if err != nil {
			t.Fatalf("BuildCamp(%s, lit=true): %v", piece, err)
		}
		scUnlit, stUnlit, err := BuildCamp(CampSpec{Piece: piece, Style: CampStyleFrontier, Lit: &litFalse, Seed: 3})
		if err != nil {
			t.Fatalf("BuildCamp(%s, lit=false): %v", piece, err)
		}
		if !stLit.Lit || stUnlit.Lit {
			t.Fatalf("%s lit flags mismatch: lit=%v unlit=%v", piece, stLit.Lit, stUnlit.Lit)
		}

		findEmber := func(sc *sceneclothedit1.Scene) (found bool, emLen float64) {
			for _, p := range sc.Built.Drawables[0].Parts {
				if p.Material.Name == "ember" {
					e := p.Material.Emissive
					return true, math.Sqrt(float64(e.X*e.X + e.Y*e.Y + e.Z*e.Z))
				}
			}
			return false, 0
		}

		okLit, lenLit := findEmber(scLit)
		okUnlit, lenUnlit := findEmber(scUnlit)
		if !okLit || !okUnlit {
			t.Fatalf("%s missing ember part: lit=%v unlit=%v", piece, okLit, okUnlit)
		}
		if lenLit <= 0.1 {
			t.Errorf("%s lit=true expected positive emissive magnitude, got %.6f", piece, lenLit)
		}
		if lenUnlit != 0 {
			t.Errorf("%s lit=false expected zero emissive magnitude, got %.6f", piece, lenUnlit)
		}
	}
}

func TestCampGenDeterminismScaleAndStyles(t *testing.T) {
	spec := CampSpec{
		Piece: CampPieceCampsite,
		Style: CampStyleMedieval,
		Scale: 1.0,
		Seed:  42,
	}
	sc1, st1, err := BuildCamp(spec)
	if err != nil {
		t.Fatalf("BuildCamp 1: %v", err)
	}
	sc2, st2, err := BuildCamp(spec)
	if err != nil {
		t.Fatalf("BuildCamp 2: %v", err)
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
	scOther, _, err := BuildCamp(CampSpec{
		Piece: CampPieceCampsite,
		Style: CampStyleMedieval,
		Scale: 1.0,
		Seed:  99,
	})
	if err != nil {
		t.Fatalf("BuildCamp seed 99: %v", err)
	}
	glbOther, _, err := sceneexportglb.ExportGLB(scOther.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different campsite geometry")
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildCamp(CampSpec{Piece: CampPieceWell, Style: CampStyleFrontier, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("well 1x: %v", err)
	}
	_, stTwo, err := BuildCamp(CampSpec{Piece: CampPieceWell, Style: CampStyleFrontier, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("well 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-3 ||
			math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-3 {
			t.Errorf("axis %d bounds not 2x scaled: 1x=[%.4f,%.4f] 2x=[%.4f,%.4f]",
				axis, stOne.Bounds.Min[axis], stOne.Bounds.Max[axis], stTwo.Bounds.Min[axis], stTwo.Bounds.Max[axis])
		}
	}

	// Distinct styles produce distinct GLB output for the same piece and seed.
	scMed, _, _ := BuildCamp(CampSpec{Piece: CampPieceTent, Style: CampStyleMedieval, Seed: 5})
	scMil, _, _ := BuildCamp(CampSpec{Piece: CampPieceTent, Style: CampStyleMilitary, Seed: 5})
	glbMed, _, _ := sceneexportglb.ExportGLB(scMed.Built, nil)
	glbMil, _, _ := sceneexportglb.ExportGLB(scMil.Built, nil)
	if bytes.Equal(glbMed, glbMil) {
		t.Errorf("expected medieval and military tents to differ")
	}
}

func TestCampGenValidationErrors(t *testing.T) {
	cases := []CampSpec{
		{Piece: "igloo", Style: CampStyleMedieval},
		{Piece: CampPieceTent, Style: "cyberpunk"},
		{Piece: CampPieceCampfire, Style: CampStyleFrontier, Scale: -1.0},
		{Piece: CampPieceWell, Style: CampStyleNomad, Scale: math.NaN()},
	}
	for _, tc := range cases {
		if _, _, err := BuildCamp(tc); err == nil {
			t.Errorf("BuildCamp(%+v): expected error, got nil", tc)
		}
	}
}
