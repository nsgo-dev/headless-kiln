package mediatexwear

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

func ttrmMakeSprite(w, h, rx, ry, rw, rh int, fg color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := ry; y < ry+rh; y++ {
		for x := rx; x < rx+rw; x++ {
			img.SetNRGBA(x, y, fg)
		}
	}
	return img
}

func TestTexTrimAlphaExactAndPivot(t *testing.T) {
	fg := color.NRGBA{R: 210, G: 90, B: 40, A: 255}
	src := ttrmMakeSprite(32, 32, 10, 12, 8, 6, fg)
	// Put a distinct corner pixel to verify exact placement.
	corner := color.NRGBA{R: 15, G: 240, B: 180, A: 255}
	src.SetNRGBA(10, 12, corner)

	out, rep, err := TexTrim(src, DefaultTexTrimOptions())
	if err != nil {
		t.Fatalf("TexTrim: %v", err)
	}
	if rep.Empty {
		t.Fatalf("expected Empty=false")
	}
	if rep.OrigWidth != 32 || rep.OrigHeight != 32 {
		t.Fatalf("orig = %dx%d, want 32x32", rep.OrigWidth, rep.OrigHeight)
	}
	if rep.TrimX != 10 || rep.TrimY != 12 || rep.TrimWidth != 8 || rep.TrimHeight != 6 {
		t.Fatalf("trim = (%d,%d %dx%d), want (10,12 8x6)", rep.TrimX, rep.TrimY, rep.TrimWidth, rep.TrimHeight)
	}
	if rep.OutWidth != 8 || rep.OutHeight != 6 {
		t.Fatalf("out = %dx%d, want 8x6", rep.OutWidth, rep.OutHeight)
	}
	if out.Bounds().Dx() != 8 || out.Bounds().Dy() != 6 {
		t.Fatalf("image bounds = %dx%d, want 8x6", out.Bounds().Dx(), out.Bounds().Dy())
	}

	// Exact pixel match.
	for y := range 6 {
		for x := range 8 {
			got := out.NRGBAAt(x, y)
			want := fg
			if x == 0 && y == 0 {
				want = corner
			}
			if got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}

	// Pivot check: (0.5*32 - 10 + 0)/8 = 6/8 = 0.75; (0.5*32 - 12 + 0)/6 = 4/6 = 0.666666...
	wantPivotX := 6.0 / 8.0
	wantPivotY := 4.0 / 6.0
	if math.Abs(rep.PivotX-wantPivotX) > 1e-9 || math.Abs(rep.PivotY-wantPivotY) > 1e-9 {
		t.Fatalf("pivot = (%v, %v), want (%v, %v)", rep.PivotX, rep.PivotY, wantPivotX, wantPivotY)
	}

	wantSaved := 1.0 - float64(8*6)/float64(32*32)
	if math.Abs(rep.SavedPixelFraction-wantSaved) > 1e-9 {
		t.Fatalf("saved = %v, want %v", rep.SavedPixelFraction, wantSaved)
	}
}

func TestTexTrimPaddingSquarePOTAndEven(t *testing.T) {
	fg := color.NRGBA{R: 80, G: 180, B: 220, A: 255}
	src := ttrmMakeSprite(32, 32, 10, 12, 8, 6, fg)

	// Padding=2 -> 12x10 with 2px transparent border.
	opts := DefaultTexTrimOptions()
	opts.Padding = 2
	out, rep, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim padding: %v", err)
	}
	if rep.OutWidth != 12 || rep.OutHeight != 10 {
		t.Fatalf("padding out = %dx%d, want 12x10", rep.OutWidth, rep.OutHeight)
	}
	for y := range 10 {
		for x := range 12 {
			got := out.NRGBAAt(x, y)
			inSprite := x >= 2 && x < 10 && y >= 2 && y < 8
			if inSprite && got != fg {
				t.Fatalf("sprite pixel (%d,%d) = %+v, want %+v", x, y, got, fg)
			}
			if !inSprite && got.A != 0 {
				t.Fatalf("border pixel (%d,%d) = %+v, want transparent", x, y, got)
			}
		}
	}

	// Padding=2 + Square=true -> 12x12 centered (padLeft=2, padTop=3).
	opts.Square = true
	outSq, repSq, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim square: %v", err)
	}
	if repSq.OutWidth != 12 || repSq.OutHeight != 12 {
		t.Fatalf("square out = %dx%d, want 12x12", repSq.OutWidth, repSq.OutHeight)
	}
	if outSq.NRGBAAt(2, 3) != fg || outSq.NRGBAAt(9, 8) != fg {
		t.Fatalf("square sprite not centered at (2,3)..(9,8)")
	}
	if outSq.NRGBAAt(2, 2).A != 0 || outSq.NRGBAAt(2, 9).A != 0 {
		t.Fatalf("square top/bottom border should be transparent")
	}

	// Padding=2 + Square=true + PowerOfTwo=true -> 16x16 centered (padLeft=4, padTop=5).
	opts.PowerOfTwo = true
	outPOT, repPOT, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim pot: %v", err)
	}
	if repPOT.OutWidth != 16 || repPOT.OutHeight != 16 {
		t.Fatalf("pot out = %dx%d, want 16x16", repPOT.OutWidth, repPOT.OutHeight)
	}
	if outPOT.NRGBAAt(4, 5) != fg || outPOT.NRGBAAt(11, 10) != fg {
		t.Fatalf("pot sprite not centered at (4,5)..(11,10)")
	}
	if outPOT.NRGBAAt(3, 5).A != 0 || outPOT.NRGBAAt(12, 5).A != 0 {
		t.Fatalf("pot horizontal border should be transparent")
	}

	// Even=true turns odd 7x5 into 8x6.
	oddSrc := ttrmMakeSprite(20, 20, 4, 5, 7, 5, fg)
	evenOpts := DefaultTexTrimOptions()
	evenOpts.Even = true
	outEven, repEven, err := TexTrim(oddSrc, evenOpts)
	if err != nil {
		t.Fatalf("TexTrim even: %v", err)
	}
	if repEven.TrimWidth != 7 || repEven.TrimHeight != 5 {
		t.Fatalf("odd trim = %dx%d, want 7x5", repEven.TrimWidth, repEven.TrimHeight)
	}
	if repEven.OutWidth != 8 || repEven.OutHeight != 6 || outEven.Bounds().Dx() != 8 || outEven.Bounds().Dy() != 6 {
		t.Fatalf("even out = %dx%d, want 8x6", repEven.OutWidth, repEven.OutHeight)
	}
}

func TestTexTrimColorModeAndTolerance(t *testing.T) {
	bg := color.NRGBA{R: 255, G: 0, B: 255, A: 255}
	fg := color.NRGBA{R: 40, G: 200, B: 90, A: 255}

	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			src.SetNRGBA(x, y, bg)
		}
	}
	// Add slight compression-like noise on one background pixel.
	src.SetNRGBA(2, 2, color.NRGBA{R: 252, G: 3, B: 253, A: 255})
	for y := 8; y < 14; y++ {
		for x := 6; x < 16; x++ {
			src.SetNRGBA(x, y, fg)
		}
	}

	// Explicit #ff00ff with tolerance 5 trims the noisy background too.
	opts := DefaultTexTrimOptions()
	opts.Mode = TexTrimModeColor
	opts.BgColor = "#ff00ff"
	opts.Tolerance = 5
	out, rep, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim color explicit: %v", err)
	}
	if rep.TrimX != 6 || rep.TrimY != 8 || rep.TrimWidth != 10 || rep.TrimHeight != 6 {
		t.Fatalf("color trim = (%d,%d %dx%d), want (6,8 10x6)", rep.TrimX, rep.TrimY, rep.TrimWidth, rep.TrimHeight)
	}
	if out.Bounds().Dx() != 10 || out.Bounds().Dy() != 6 {
		t.Fatalf("color out = %dx%d, want 10x6", out.Bounds().Dx(), out.Bounds().Dy())
	}

	// Empty BgColor samples top-left (0,0) which is #ff00ff.
	optsAuto := DefaultTexTrimOptions()
	optsAuto.Mode = TexTrimModeColor
	optsAuto.Tolerance = 5
	_, repAuto, err := TexTrim(src, optsAuto)
	if err != nil {
		t.Fatalf("TexTrim color auto bg: %v", err)
	}
	if repAuto.TrimX != 6 || repAuto.TrimY != 8 || repAuto.TrimWidth != 10 || repAuto.TrimHeight != 6 {
		t.Fatalf("auto bg trim = (%d,%d %dx%d), want (6,8 10x6)", repAuto.TrimX, repAuto.TrimY, repAuto.TrimWidth, repAuto.TrimHeight)
	}
}

func TestTexTrimAlphaThresholdAndEmpty(t *testing.T) {
	// Faint halo (alpha=10) around solid sprite (alpha=255).
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 2; y < 14; y++ {
		for x := 2; x < 14; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 100, B: 100, A: 10})
		}
	}
	for y := 5; y < 9; y++ {
		for x := 6; x < 10; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	// A pixel whose alpha equals the threshold is kept: 10 keeps the halo, and 11 trims it to the solid sprite.
	opts := DefaultTexTrimOptions()
	opts.AlphaThreshold = 10
	_, repEq, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim threshold 10: %v", err)
	}
	if repEq.TrimX != 2 || repEq.TrimY != 2 || repEq.TrimWidth != 12 || repEq.TrimHeight != 12 {
		t.Fatalf("threshold 10 trim = (%d,%d %dx%d), want (2,2 12x12)", repEq.TrimX, repEq.TrimY, repEq.TrimWidth, repEq.TrimHeight)
	}
	opts.AlphaThreshold = 11
	_, rep, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("TexTrim threshold: %v", err)
	}
	if rep.TrimX != 6 || rep.TrimY != 5 || rep.TrimWidth != 4 || rep.TrimHeight != 4 {
		t.Fatalf("threshold trim = (%d,%d %dx%d), want (6,5 4x4)", rep.TrimX, rep.TrimY, rep.TrimWidth, rep.TrimHeight)
	}

	// Fully transparent input returns clean 1x1 transparent image with Empty=true.
	emptyImg := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	outEmpty, repEmpty, err := TexTrim(emptyImg, DefaultTexTrimOptions())
	if err != nil {
		t.Fatalf("TexTrim empty: %v", err)
	}
	if !repEmpty.Empty {
		t.Fatalf("expected Empty=true")
	}
	if repEmpty.OutWidth != 1 || repEmpty.OutHeight != 1 || outEmpty.Bounds().Dx() != 1 || outEmpty.Bounds().Dy() != 1 {
		t.Fatalf("empty out = %dx%d, want 1x1", repEmpty.OutWidth, repEmpty.OutHeight)
	}
	if outEmpty.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("empty pixel = %+v, want transparent", outEmpty.NRGBAAt(0, 0))
	}
}

func TestTexTrimDeterministicAndFileRoundTrip(t *testing.T) {
	fg := color.NRGBA{R: 250, G: 120, B: 30, A: 255}
	src := ttrmMakeSprite(32, 24, 5, 7, 11, 9, fg)

	opts := DefaultTexTrimOptions()
	opts.Padding = 1
	opts.Even = true

	out1, rep1, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("first TexTrim: %v", err)
	}
	out2, rep2, err := TexTrim(src, opts)
	if err != nil {
		t.Fatalf("second TexTrim: %v", err)
	}
	if rep1 != rep2 || !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("non-deterministic output: rep1=%+v rep2=%+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	fileRep, err := TexTrimFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexTrimFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("file report paths = (%q, %q), want (%q, %q)", fileRep.Input, fileRep.Output, inPath, outPath)
	}
	if fileRep.OutWidth != rep1.OutWidth || fileRep.OutHeight != rep1.OutHeight {
		t.Fatalf("file out = %dx%d, want %dx%d", fileRep.OutWidth, fileRep.OutHeight, rep1.OutWidth, rep1.OutHeight)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if decoded.Bounds().Dx() != rep1.OutWidth || decoded.Bounds().Dy() != rep1.OutHeight {
		t.Fatalf("decoded bounds = %dx%d, want %dx%d", decoded.Bounds().Dx(), decoded.Bounds().Dy(), rep1.OutWidth, rep1.OutHeight)
	}
}

func TestTexTrimInvalidOptions(t *testing.T) {
	src := ttrmMakeSprite(8, 8, 2, 2, 4, 4, color.NRGBA{R: 255, A: 255})

	if _, _, err := TexTrim(nil, DefaultTexTrimOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badOpts := []TexTrimOptions{
		{Mode: "bogus"},
		{Mode: TexTrimModeAlpha, AlphaThreshold: -1},
		{Mode: TexTrimModeAlpha, AlphaThreshold: 256},
		{Mode: TexTrimModeColor, Tolerance: -1},
		{Mode: TexTrimModeColor, Tolerance: 256},
		{Mode: TexTrimModeAlpha, Padding: -1},
		{Mode: TexTrimModeColor, BgColor: "not-hex"},
		{Mode: TexTrimModeColor, BgColor: "#12345"},
	}
	for i, opts := range badOpts {
		if _, _, err := TexTrim(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexTrimFile("", filepath.Join(dir, "out.png"), DefaultTexTrimOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexTrimFile(filepath.Join(dir, "in.png"), "", DefaultTexTrimOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexTrimFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexTrimOptions()); err == nil {
		t.Fatalf("expected error for non-png outPath")
	}
}
