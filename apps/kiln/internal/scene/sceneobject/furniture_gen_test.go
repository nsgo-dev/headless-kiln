package sceneobject

import (
	"bytes"
	"math"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func TestFurnitureGenAllPiecesAndStyles(t *testing.T) {
	pieces := FurniturePieces()
	styles := FurnitureStyles()
	if len(pieces) != 9 {
		t.Fatalf("expected 9 furniture pieces, got %d: %v", len(pieces), pieces)
	}
	if len(styles) != 4 {
		t.Fatalf("expected 4 furniture styles, got %d: %v", len(styles), styles)
	}

	type heightRange struct {
		minH, maxH float64
	}
	ergonomicHeights := map[string]heightRange{
		FurniturePieceTable:     {0.70, 0.80},
		FurniturePieceChair:     {0.80, 1.15},
		FurniturePieceBed:       {0.95, 1.45},
		FurniturePieceBookshelf: {1.90, 2.10},
		FurniturePieceDesk:      {0.70, 0.80},
		FurniturePieceCabinet:   {1.20, 1.45},
		FurniturePieceCouch:     {0.78, 0.96},
		FurniturePieceLamp:      {1.50, 1.80},
		FurniturePieceRug:       {0.01, 0.04},
	}

	for _, piece := range pieces {
		for _, style := range styles {
			t.Run(piece+"/"+style, func(t *testing.T) {
				sc, stats, err := BuildFurniture(FurnitureSpec{
					Piece: piece,
					Style: style,
					Scale: 1.0,
					Seed:  1,
				})
				if err != nil {
					t.Fatalf("BuildFurniture(%s, %s): %v", piece, style, err)
				}
				if stats.Piece != piece || stats.Style != style {
					t.Fatalf("stats piece/style = %s/%s, want %s/%s", stats.Piece, stats.Style, piece, style)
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

				// Floor grounding: bottom must rest flush on Y = 0.
				if math.Abs(stats.Bounds.Min[1]) > 1e-4 {
					t.Errorf("%s/%s MinY = %.6f, want 0", piece, style, stats.Bounds.Min[1])
				}

				// Ergonomic height sanity.
				hr := ergonomicHeights[piece]
				height := stats.Bounds.Max[1] - stats.Bounds.Min[1]
				if height < hr.minH || height > hr.maxH {
					t.Errorf("%s/%s height = %.4f, want in [%.2f, %.2f]", piece, style, height, hr.minH, hr.maxH)
				}

				// Piece-specific material and proportion checks.
				switch piece {
				case FurniturePieceBookshelf:
					bookMats := 0
					for _, m := range stats.Materials {
						if strings.HasPrefix(m, "book_") && m != "book_pages" {
							bookMats++
						}
					}
					if bookMats < 3 {
						t.Errorf("bookshelf/%s expected >= 3 varied book cover materials, got %d (%v)", style, bookMats, stats.Materials)
					}
				case FurniturePieceLamp:
					if !slices.Contains(stats.Materials, "emissive") {
						t.Errorf("lamp/%s expected emissive material, got %v", style, stats.Materials)
					}
				case FurniturePieceBed:
					length := stats.Bounds.Max[2] - stats.Bounds.Min[2]
					if length < 1.90 {
						t.Errorf("bed/%s length = %.4f, want >= 1.90", style, length)
					}
				case FurniturePieceCouch:
					width := stats.Bounds.Max[0] - stats.Bounds.Min[0]
					if width < 1.80 {
						t.Errorf("couch/%s width = %.4f, want >= 1.80", style, width)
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
					if p.Material.Name == "emissive" {
						em := p.Material.Emissive
						if em.X <= 0 && em.Y <= 0 && em.Z <= 0 {
							t.Errorf("emissive part has zero Emissive vector: %+v", em)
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
				fsys := fstest.MapFS{"piece.glb": &fstest.MapFile{Data: glb}}
				reloaded, _, err := sceneclothedit1.LoadModelFS(fsys, "piece.glb", scenecore2.ImportOptions{})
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

func TestFurnitureGenDeterminismScaleAndStyles(t *testing.T) {
	spec := FurnitureSpec{
		Piece: FurniturePieceBookshelf,
		Style: FurnitureStyleMedieval,
		Scale: 1.0,
		Seed:  42,
	}
	sc1, st1, err := BuildFurniture(spec)
	if err != nil {
		t.Fatalf("BuildFurniture 1: %v", err)
	}
	sc2, st2, err := BuildFurniture(spec)
	if err != nil {
		t.Fatalf("BuildFurniture 2: %v", err)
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

	// Different seed alters procedural book packing on the bookshelf.
	scOther, _, err := BuildFurniture(FurnitureSpec{
		Piece: FurniturePieceBookshelf,
		Style: FurnitureStyleMedieval,
		Scale: 1.0,
		Seed:  99,
	})
	if err != nil {
		t.Fatalf("BuildFurniture seed 99: %v", err)
	}
	glbOther, _, err := sceneexportglb.ExportGLB(scOther.Built, nil)
	if err != nil {
		t.Fatalf("ExportGLB seed 99: %v", err)
	}
	if bytes.Equal(glb1, glbOther) {
		t.Errorf("expected different seeds to produce different bookshelf geometry")
	}

	// Scale 2.0 doubles all bounds of scale 1.0.
	_, stOne, err := BuildFurniture(FurnitureSpec{Piece: FurniturePieceTable, Style: FurnitureStyleModern, Scale: 1.0, Seed: 7})
	if err != nil {
		t.Fatalf("table 1x: %v", err)
	}
	_, stTwo, err := BuildFurniture(FurnitureSpec{Piece: FurniturePieceTable, Style: FurnitureStyleModern, Scale: 2.0, Seed: 7})
	if err != nil {
		t.Fatalf("table 2x: %v", err)
	}
	for axis := range 3 {
		if math.Abs(stTwo.Bounds.Min[axis]-2*stOne.Bounds.Min[axis]) > 1e-3 ||
			math.Abs(stTwo.Bounds.Max[axis]-2*stOne.Bounds.Max[axis]) > 1e-3 {
			t.Errorf("axis %d bounds not 2x scaled: 1x=[%.4f,%.4f] 2x=[%.4f,%.4f]",
				axis, stOne.Bounds.Min[axis], stOne.Bounds.Max[axis], stTwo.Bounds.Min[axis], stTwo.Bounds.Max[axis])
		}
	}

	// Distinct styles produce distinct GLB output for the same piece and seed.
	scMed, _, _ := BuildFurniture(FurnitureSpec{Piece: FurniturePieceTable, Style: FurnitureStyleMedieval, Seed: 5})
	scTav, _, _ := BuildFurniture(FurnitureSpec{Piece: FurniturePieceTable, Style: FurnitureStyleTavern, Seed: 5})
	glbMed, _, _ := sceneexportglb.ExportGLB(scMed.Built, nil)
	glbTav, _, _ := sceneexportglb.ExportGLB(scTav.Built, nil)
	if bytes.Equal(glbMed, glbTav) {
		t.Errorf("expected medieval and tavern tables to differ")
	}
}

func TestFurnitureGenValidationErrors(t *testing.T) {
	cases := []FurnitureSpec{
		{Piece: "chandelier", Style: FurnitureStyleMedieval},
		{Piece: FurniturePieceTable, Style: "baroque"},
		{Piece: FurniturePieceChair, Style: FurnitureStyleModern, Scale: -0.5},
		{Piece: FurniturePieceChair, Style: FurnitureStyleModern, Scale: math.NaN()},
	}
	for _, tc := range cases {
		if _, _, err := BuildFurniture(tc); err == nil {
			t.Errorf("BuildFurniture(%+v): expected error, got nil", tc)
		}
	}
}
