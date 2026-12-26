package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexCropAutoAlpha(t *testing.T) {
	// 32x24 transparent canvas with a 10x6 opaque sprite at (7, 9)..(16, 14)
	// plus faint alpha=2 noise at (1, 1) which is <= 0.01 threshold (2/255 ~= 0.0078).
	src := image.NewNRGBA(image.Rect(0, 0, 32, 24))
	src.SetNRGBA(1, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 2})
	for y := 9; y < 15; y++ {
		for x := 7; x < 17; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 10), G: uint8(y * 10), B: 200, A: 255})
		}
	}

	out, rep, err := CropTex(src, TexCropOptions{})
	if err != nil {
		t.Fatalf("CropTex default auto alpha: %v", err)
	}
	if rep.InputWidth != 32 || rep.InputHeight != 24 ||
		rep.CropX != 7 || rep.CropY != 9 || rep.CropWidth != 10 || rep.CropHeight != 6 ||
		rep.OutputWidth != 10 || rep.OutputHeight != 6 ||
		rep.OffsetX != 0 || rep.OffsetY != 0 ||
		rep.TrimmedPixels != (32*24-10*6) || !rep.Auto || rep.TrimBy != TexCropTrimByAlpha {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if wantRatio := tcrpRound6(60.0 / 768.0); rep.AreaRatio != wantRatio {
		t.Fatalf("AreaRatio = %v, want %v", rep.AreaRatio, wantRatio)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 70, G: 90, B: 200, A: 255}) {
		t.Fatalf("top-left cropped pixel = %+v, want (70,90,200,255)", got)
	}

	// With Threshold=0 explicitly set, alpha=2 at (1,1) is included.
	outZero, repZero, err := CropTex(src, TexCropOptions{
		Threshold:    0,
		ThresholdSet: true,
	})
	if err != nil {
		t.Fatalf("CropTex threshold=0: %v", err)
	}
	if repZero.CropX != 1 || repZero.CropY != 1 || repZero.CropWidth != 16 || repZero.CropHeight != 14 {
		t.Fatalf("threshold=0 crop bounds = (%d,%d,%dx%d), want (1,1,16x14)",
			repZero.CropX, repZero.CropY, repZero.CropWidth, repZero.CropHeight)
	}
	if outZero.Bounds().Dx() != 16 || outZero.Bounds().Dy() != 14 {
		t.Fatalf("threshold=0 output size = %dx%d, want 16x14", outZero.Bounds().Dx(), outZero.Bounds().Dy())
	}
}

func TestTexCropAutoCorner(t *testing.T) {
	// 20x16 opaque canvas filled with magenta key color (255, 0, 255)
	// plus slight compression noise (253, 2, 254) at the border, and a 6x5 sprite at (5, 4).
	src := image.NewNRGBA(image.Rect(0, 0, 20, 16))
	tcrpFillNRGBA(src, color.NRGBA{R: 255, G: 0, B: 255, A: 255})
	src.SetNRGBA(19, 15, color.NRGBA{R: 253, G: 2, B: 254, A: 255})
	for y := 4; y < 9; y++ {
		for x := 5; x < 11; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 200, B: 60, A: 255})
		}
	}

	out, rep, err := CropTex(src, TexCropOptions{
		TrimBy:       TexCropTrimByCorner,
		Threshold:    0.02,
		ThresholdSet: true,
	})
	if err != nil {
		t.Fatalf("CropTex corner: %v", err)
	}
	if rep.CropX != 5 || rep.CropY != 4 || rep.CropWidth != 6 || rep.CropHeight != 5 ||
		rep.OutputWidth != 6 || rep.OutputHeight != 5 || rep.TrimBy != TexCropTrimByCorner {
		t.Fatalf("unexpected corner report: %+v", rep)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 40, G: 200, B: 60, A: 255}) {
		t.Fatalf("corner cropped pixel = %+v, want (40,200,60,255)", got)
	}
}

func TestTexCropExplicitRect(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x), G: uint8(y), B: 100, A: 255})
		}
	}

	out, rep, err := CropTex(src, TexCropOptions{
		X:      3,
		Y:      5,
		Width:  6,
		Height: 4,
	})
	if err != nil {
		t.Fatalf("CropTex explicit: %v", err)
	}
	if rep.Auto || rep.CropX != 3 || rep.CropY != 5 || rep.CropWidth != 6 || rep.CropHeight != 4 ||
		rep.OutputWidth != 6 || rep.OutputHeight != 4 || rep.TrimBy != "" {
		t.Fatalf("unexpected explicit report: %+v", rep)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 3, G: 5, B: 100, A: 255}) {
		t.Fatalf("pixel(0,0) = %+v, want (3,5,100,255)", got)
	}
	if got := out.NRGBAAt(5, 3); got != (color.NRGBA{R: 8, G: 8, B: 100, A: 255}) {
		t.Fatalf("pixel(5,3) = %+v, want (8,8,100,255)", got)
	}
}

func TestTexCropPadSquarePOTAlignAndBG(t *testing.T) {
	// 12x6 solid sprite centered inside 20x20 transparent canvas.
	src := image.NewNRGBA(image.Rect(0, 0, 20, 20))
	spriteCol := color.NRGBA{R: 220, G: 140, B: 30, A: 255}
	for y := 7; y < 13; y++ {
		for x := 4; x < 16; x++ {
			src.SetNRGBA(x, y, spriteCol)
		}
	}

	// Pad=2 -> 16x10; Square -> 16x16; POT -> 16x16.
	// With align=bottom-center and bg=#11223380:
	// dstX = 2 + (16 - 16)/2 = 2; dstY = 16 - 2 - 6 = 8.
	out, rep, err := CropTex(src, TexCropOptions{
		Pad:    2,
		Square: true,
		POT:    true,
		Align:  TexCropAlignBottomCenter,
		BG:     "#11223380",
	})
	if err != nil {
		t.Fatalf("CropTex bottom-center: %v", err)
	}
	if rep.OutputWidth != 16 || rep.OutputHeight != 16 || rep.OffsetX != 2 || rep.OffsetY != 8 ||
		!rep.Square || !rep.POT || rep.Pad != 2 || rep.Align != TexCropAlignBottomCenter || rep.BG != "#11223380" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	bgWant := color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0x80}
	if got := out.NRGBAAt(0, 0); got != bgWant {
		t.Fatalf("top margin pixel = %+v, want %+v", got, bgWant)
	}
	if got := out.NRGBAAt(2, 8); got != spriteCol {
		t.Fatalf("sprite top-left = %+v, want %+v", got, spriteCol)
	}
	if got := out.NRGBAAt(13, 13); got != spriteCol {
		t.Fatalf("sprite bottom-right = %+v, want %+v", got, spriteCol)
	}
	if got := out.NRGBAAt(2, 14); got != bgWant {
		t.Fatalf("bottom pad pixel = %+v, want %+v", got, bgWant)
	}

	// POT only (non-square): 12x6 with pad=1 -> 14x8 -> POT 16x8, align=top-left, bg=#ff0000.
	outTL, repTL, err := CropTex(src, TexCropOptions{
		Pad:   1,
		POT:   true,
		Align: TexCropAlignTopLeft,
		BG:    "#FF0000",
	})
	if err != nil {
		t.Fatalf("CropTex top-left POT: %v", err)
	}
	if repTL.OutputWidth != 16 || repTL.OutputHeight != 8 || repTL.OffsetX != 1 || repTL.OffsetY != 1 || repTL.BG != "#ff0000" {
		t.Fatalf("unexpected top-left report: %+v", repTL)
	}
	if got := outTL.NRGBAAt(1, 1); got != spriteCol {
		t.Fatalf("top-left sprite pixel = %+v, want %+v", got, spriteCol)
	}
	if got := outTL.NRGBAAt(15, 7); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("bottom-right bg pixel = %+v, want opaque red", got)
	}

	// Passthrough (-auto=false) + POT on 20x20 -> 32x32 centered.
	outPass, repPass, err := CropTex(src, TexCropOptions{
		Auto:    false,
		AutoSet: true,
		POT:     true,
	})
	if err != nil {
		t.Fatalf("CropTex passthrough POT: %v", err)
	}
	if repPass.Auto || repPass.CropWidth != 20 || repPass.CropHeight != 20 ||
		repPass.OutputWidth != 32 || repPass.OutputHeight != 32 ||
		repPass.OffsetX != 6 || repPass.OffsetY != 6 || repPass.TrimmedPixels != 0 {
		t.Fatalf("unexpected passthrough report: %+v", repPass)
	}
	if outPass.Bounds().Dx() != 32 || outPass.Bounds().Dy() != 32 {
		t.Fatalf("passthrough output size = %dx%d, want 32x32", outPass.Bounds().Dx(), outPass.Bounds().Dy())
	}
}

func TestTexCropDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 18))
	for y := 3; y < 14; y++ {
		for x := 5; x < 19; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 12), G: uint8(y * 15), B: 90, A: 255})
		}
	}
	opts := TexCropOptions{
		Pad:    2,
		POT:    true,
		Square: true,
		Align:  TexCropAlignBottomCenter,
		BG:     "#0a141eff",
	}
	out1, rep1, err := CropTex(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := CropTex(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}
}

func TestTexCropFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "cropped.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := 4; y < 12; y++ {
		for x := 4; x < 12; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 45, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := CropTexFile(inPath, outPath, DefaultTexCropOptions())
	if err != nil {
		t.Fatalf("CropTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.OutputWidth != 8 || rep.OutputHeight != 8 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, _, err := CropTex(nil, DefaultTexCropOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := CropTex(image.NewNRGBA(image.Rect(0, 0, 8, 8)), DefaultTexCropOptions()); err == nil {
		t.Fatalf("expected error for fully transparent image in auto-trim")
	}
	if _, err := CropTexFile("", outPath, DefaultTexCropOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if report, err := CropTexFile(inPath, "", DefaultTexCropOptions()); err != nil || !report.HasContent || report.Output != "" {
		t.Fatalf("without an output path: %+v, %v; want a report only", report, err)
	}
	if _, err := CropTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexCropOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexCropOptions{
		{TrimBy: "luma"},
		{Threshold: -0.1, ThresholdSet: true},
		{Threshold: 1.5, ThresholdSet: true},
		{Pad: -1},
		{Align: "bottom-right"},
		{BG: "red"},
		{BG: "#12345"},
		{BG: "#zzzzzz"},
		{X: -1, Width: 4, Height: 4},
		{X: 0, Y: 0, Width: 0, Height: 4, HasRect: true},
		{X: 10, Y: 0, Width: 8, Height: 8},
		{Auto: true, AutoSet: true, Width: 4, Height: 4},
	}
	for i, opts := range badOpts {
		if _, _, err := CropTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
