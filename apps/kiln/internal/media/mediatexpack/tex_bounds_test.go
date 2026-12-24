package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tbndMakeRectSprite(w, h, rx, ry, rw, rh int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := ry; y < ry+rh; y++ {
		for x := rx; x < rx+rw; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexBoundsRectTrimAndModes(t *testing.T) {
	red := color.NRGBA{R: 220, G: 40, B: 40, A: 255}
	src := tbndMakeRectSprite(32, 32, 10, 12, 8, 10, red)

	// Tight trim (default options).
	out, rep, err := AnalyzeTextureBounds(src, TexBoundsOptions{})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds: %v", err)
	}
	wantBBox := TexBoundsRect{X: 10, Y: 12, W: 8, H: 10}
	if !rep.HasContent || rep.BBox != wantBBox {
		t.Fatalf("HasContent=%v BBox=%+v, want true %+v", rep.HasContent, rep.BBox, wantBBox)
	}
	if rep.RecommendedAlphaMode != "MASK" {
		t.Fatalf("RecommendedAlphaMode = %q, want MASK", rep.RecommendedAlphaMode)
	}
	if rep.OpaquePixels != 80 || rep.SemiTransPixels != 0 || rep.TransparentPixels != 32*32-80 {
		t.Fatalf("unexpected pixel counts: opaque=%d semi=%d trans=%d",
			rep.OpaquePixels, rep.SemiTransPixels, rep.TransparentPixels)
	}
	if rep.TrimmedWidth != 8 || rep.TrimmedHeight != 10 {
		t.Fatalf("trimmed = %dx%d, want 8x10", rep.TrimmedWidth, rep.TrimmedHeight)
	}
	if out.Bounds().Dx() != 8 || out.Bounds().Dy() != 10 {
		t.Fatalf("out bounds = %v, want 8x10", out.Bounds())
	}
	if got := out.NRGBAAt(0, 0); got != red {
		t.Fatalf("out(0,0) = %+v, want %+v", got, red)
	}
	wantOcc := 80.0 / 1024.0 * 100.0
	wantWaste := (1.0 - 80.0/1024.0) * 100.0
	if math.Abs(rep.OccupiedPct-wantOcc) > 1e-6 || math.Abs(rep.WastedAreaPct-wantWaste) > 1e-6 || math.Abs(rep.PixelSavingsPct-wantWaste) > 1e-6 {
		t.Fatalf("unexpected percentages: occ=%.4f waste=%.4f savings=%.4f",
			rep.OccupiedPct, rep.WastedAreaPct, rep.PixelSavingsPct)
	}

	// Margin 2 -> 12x14, content centered at (2, 2).
	outM, repM, err := AnalyzeTextureBounds(src, TexBoundsOptions{Margin: 2})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds margin: %v", err)
	}
	if repM.TrimmedWidth != 12 || repM.TrimmedHeight != 14 || outM.Bounds().Dx() != 12 || outM.Bounds().Dy() != 14 {
		t.Fatalf("margin 2: trimmed=%dx%d bounds=%v, want 12x14", repM.TrimmedWidth, repM.TrimmedHeight, outM.Bounds())
	}
	if outM.NRGBAAt(1, 1).A != 0 || outM.NRGBAAt(2, 2) != red || outM.NRGBAAt(9, 11) != red || outM.NRGBAAt(10, 12).A != 0 {
		t.Fatalf("margin 2 centering mismatch")
	}

	// Square -> 10x10, content centered at (1, 0).
	outS, repS, err := AnalyzeTextureBounds(src, TexBoundsOptions{Square: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds square: %v", err)
	}
	if repS.TrimmedWidth != 10 || repS.TrimmedHeight != 10 || outS.Bounds().Dx() != 10 || outS.Bounds().Dy() != 10 {
		t.Fatalf("square: trimmed=%dx%d bounds=%v, want 10x10", repS.TrimmedWidth, repS.TrimmedHeight, outS.Bounds())
	}
	if outS.NRGBAAt(0, 0).A != 0 || outS.NRGBAAt(1, 0) != red || outS.NRGBAAt(8, 9) != red || outS.NRGBAAt(9, 9).A != 0 {
		t.Fatalf("square centering mismatch")
	}

	// Pow2 alone on 8x10 -> 8x16 (next pow2 per axis).
	outP, repP, err := AnalyzeTextureBounds(src, TexBoundsOptions{Pow2: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds pow2: %v", err)
	}
	if repP.TrimmedWidth != 8 || repP.TrimmedHeight != 16 || outP.Bounds().Dx() != 8 || outP.Bounds().Dy() != 16 {
		t.Fatalf("pow2: trimmed=%dx%d bounds=%v, want 8x16", repP.TrimmedWidth, repP.TrimmedHeight, outP.Bounds())
	}
	if outP.NRGBAAt(0, 2).A != 0 || outP.NRGBAAt(0, 3) != red || outP.NRGBAAt(7, 12) != red || outP.NRGBAAt(7, 13).A != 0 {
		t.Fatalf("pow2 centering mismatch")
	}

	// Margin 2 + Pow2 on 8x10 (12x14) -> 16x16.
	outMP, repMP, err := AnalyzeTextureBounds(src, TexBoundsOptions{Margin: 2, Pow2: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds margin+pow2: %v", err)
	}
	if repMP.TrimmedWidth != 16 || repMP.TrimmedHeight != 16 || outMP.Bounds().Dx() != 16 || outMP.Bounds().Dy() != 16 {
		t.Fatalf("margin+pow2: trimmed=%dx%d bounds=%v, want 16x16", repMP.TrimmedWidth, repMP.TrimmedHeight, outMP.Bounds())
	}
	if outMP.NRGBAAt(4, 3) != red || outMP.NRGBAAt(11, 12) != red || outMP.NRGBAAt(3, 3).A != 0 {
		t.Fatalf("margin+pow2 centering mismatch")
	}

	// Square + Pow2 on 8x10 -> 16x16.
	outSP, repSP, err := AnalyzeTextureBounds(src, TexBoundsOptions{Square: true, Pow2: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureBounds square+pow2: %v", err)
	}
	if repSP.TrimmedWidth != 16 || repSP.TrimmedHeight != 16 || outSP.Bounds().Dx() != 16 || outSP.Bounds().Dy() != 16 {
		t.Fatalf("square+pow2: trimmed=%dx%d bounds=%v, want 16x16", repSP.TrimmedWidth, repSP.TrimmedHeight, outSP.Bounds())
	}
}

func TestTexBoundsAlphaModesAndThreshold(t *testing.T) {
	// Fully opaque -> OPAQUE.
	opaque := tbndMakeRectSprite(16, 16, 0, 0, 16, 16, color.NRGBA{R: 100, G: 150, B: 200, A: 255})
	_, repO, err := AnalyzeTextureBounds(opaque, TexBoundsOptions{})
	if err != nil {
		t.Fatalf("opaque: %v", err)
	}
	if repO.RecommendedAlphaMode != "OPAQUE" || repO.WastedAreaPct != 0 || repO.PixelSavingsPct != 0 {
		t.Fatalf("unexpected opaque report: %+v", repO)
	}

	// Semi-transparent pixel (A=128) -> BLEND.
	blend := tbndMakeRectSprite(16, 16, 4, 4, 8, 8, color.NRGBA{R: 10, G: 20, B: 30, A: 255})
	blend.SetNRGBA(2, 2, color.NRGBA{R: 50, G: 60, B: 70, A: 128})
	_, repB, err := AnalyzeTextureBounds(blend, TexBoundsOptions{})
	if err != nil {
		t.Fatalf("blend: %v", err)
	}
	if repB.RecommendedAlphaMode != "BLEND" || repB.SemiTransPixels != 1 {
		t.Fatalf("unexpected blend report: %+v", repB)
	}
	if repB.BBox != (TexBoundsRect{X: 2, Y: 2, W: 10, H: 10}) {
		t.Fatalf("blend bbox = %+v, want {2 2 10 10}", repB.BBox)
	}

	// A pixel whose alpha equals AlphaThreshold counts: 128 keeps the A=128 pixel in the bbox, and 129 drops it, shrinking the bbox to {4 4 8 8}.
	_, repEq, err := AnalyzeTextureBounds(blend, TexBoundsOptions{AlphaThreshold: 128})
	if err != nil {
		t.Fatalf("threshold 128: %v", err)
	}
	if repEq.BBox != (TexBoundsRect{X: 2, Y: 2, W: 10, H: 10}) {
		t.Fatalf("threshold 128 bbox = %+v, want {2 2 10 10}", repEq.BBox)
	}
	_, repT, err := AnalyzeTextureBounds(blend, TexBoundsOptions{AlphaThreshold: 129})
	if err != nil {
		t.Fatalf("threshold 129: %v", err)
	}
	if repT.BBox != (TexBoundsRect{X: 4, Y: 4, W: 8, H: 8}) {
		t.Fatalf("threshold 129 bbox = %+v, want {4 4 8 8}", repT.BBox)
	}
}

func TestTexBoundsEmptyTransparentImage(t *testing.T) {
	empty := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	out, rep, err := AnalyzeTextureBounds(empty, TexBoundsOptions{})
	if err != nil {
		t.Fatalf("empty: %v", err)
	}
	if out != nil || rep.HasContent || rep.BBox != (TexBoundsRect{}) || rep.WastedAreaPct != 100.0 || rep.RecommendedAlphaMode != "MASK" {
		t.Fatalf("unexpected empty report: out=%v rep=%+v", out, rep)
	}
}

func TestTexBoundsFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath1 := filepath.Join(dir, "trimmed1.png")
	outPath2 := filepath.Join(dir, "trimmed2.png")

	src := tbndMakeRectSprite(32, 32, 10, 12, 8, 10, color.NRGBA{R: 80, G: 180, B: 240, A: 255})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := TexBoundsOptions{Margin: 2, Pow2: true}
	rep1, err := AnalyzeTextureBoundsFile(inPath, outPath1, opts)
	if err != nil {
		t.Fatalf("AnalyzeTextureBoundsFile 1: %v", err)
	}
	rep2, err := AnalyzeTextureBoundsFile(inPath, outPath2, opts)
	if err != nil {
		t.Fatalf("AnalyzeTextureBoundsFile 2: %v", err)
	}

	if rep1.Input != inPath || rep1.Output != outPath1 || rep1.TrimmedWidth != 16 || rep1.TrimmedHeight != 16 {
		t.Fatalf("unexpected rep1: %+v", rep1)
	}
	if rep1.BBox != rep2.BBox || rep1.TrimmedWidth != rep2.TrimmedWidth || rep1.TrimmedHeight != rep2.TrimmedHeight {
		t.Fatalf("reports diverged: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("PNG outputs are not byte-deterministic")
	}
}

func TestTexBoundsValidationErrors(t *testing.T) {
	src := tbndMakeRectSprite(8, 8, 2, 2, 4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	if _, _, err := AnalyzeTextureBounds(nil, TexBoundsOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := AnalyzeTextureBounds(src, TexBoundsOptions{Margin: -1}); err == nil {
		t.Fatalf("expected error for negative margin")
	}
	if _, _, err := AnalyzeTextureBounds(src, TexBoundsOptions{Margin: 257}); err == nil {
		t.Fatalf("expected error for margin > 256")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "empty.png")
	if err := mediaexr.WritePNG(inPath, image.NewNRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := AnalyzeTextureBoundsFile(inPath, filepath.Join(dir, "out.png"), TexBoundsOptions{}); err == nil {
		t.Fatalf("expected error when writing trimmed output of empty image")
	}
	if _, err := AnalyzeTextureBoundsFile(inPath, filepath.Join(dir, "out.jpg"), TexBoundsOptions{}); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
