package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexPixelateModes(t *testing.T) {
	// 4x4 single block:
	// 12 pixels red (200, 0, 0, 255), 3 pixels blue (0, 0, 200, 255),
	// center pixel (2, 2) is green (0, 220, 0, 255).
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
		}
	}
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
	src.SetNRGBA(0, 1, color.NRGBA{R: 0, G: 0, B: 200, A: 255})
	src.SetNRGBA(2, 2, color.NRGBA{R: 0, G: 220, B: 0, A: 255})

	// Average mode blends all 16 pixels.
	optsAvg := DefaultTexPixelateOptions()
	optsAvg.BlockSize = 4
	optsAvg.Mode = TexPixelateModeAverage
	outAvg, repAvg, err := ApplyTexPixelate(src, optsAvg)
	if err != nil {
		t.Fatalf("average mode: %v", err)
	}
	if repAvg.Mode != TexPixelateModeAverage || repAvg.OutWidth != 4 || repAvg.OutHeight != 4 || repAvg.GridCols != 1 || repAvg.GridRows != 1 {
		t.Fatalf("unexpected average report: %+v", repAvg)
	}
	gotAvg := outAvg.NRGBAAt(0, 0)
	// R = 12*200/16 = 150, G = 220/16 = 14, B = 3*200/16 = 38.
	if gotAvg.R != 150 || gotAvg.G != 14 || gotAvg.B != 38 || gotAvg.A != 255 {
		t.Fatalf("average pixel = %+v, want (150,14,38,255)", gotAvg)
	}

	// Center mode picks pixel (2, 2) directly.
	optsCenter := DefaultTexPixelateOptions()
	optsCenter.BlockSize = 4
	optsCenter.Mode = TexPixelateModeCenter
	outCenter, _, err := ApplyTexPixelate(src, optsCenter)
	if err != nil {
		t.Fatalf("center mode: %v", err)
	}
	gotCenter := outCenter.NRGBAAt(0, 0)
	if gotCenter != (color.NRGBA{R: 0, G: 220, B: 0, A: 255}) {
		t.Fatalf("center pixel = %+v, want (0,220,0,255)", gotCenter)
	}

	// Dominant mode picks the majority red bucket without averaging in blue/green.
	optsDom := DefaultTexPixelateOptions()
	optsDom.BlockSize = 4
	optsDom.Mode = TexPixelateModeDominant
	outDom, _, err := ApplyTexPixelate(src, optsDom)
	if err != nil {
		t.Fatalf("dominant mode: %v", err)
	}
	gotDom := outDom.NRGBAAt(3, 3)
	if gotDom != (color.NRGBA{R: 200, G: 0, B: 0, A: 255}) {
		t.Fatalf("dominant pixel = %+v, want (200,0,0,255)", gotDom)
	}
}

func TestTexPixelateDownscaleDimensions(t *testing.T) {
	// 10x7 with block=4 -> ceil(10/4)=3 x ceil(7/4)=2.
	src := image.NewNRGBA(image.Rect(0, 0, 10, 7))
	for y := range 7 {
		for x := range 10 {
			src.SetNRGBA(x, y, color.NRGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}

	opts := DefaultTexPixelateOptions()
	opts.BlockSize = 4
	opts.Downscale = true
	out, rep, err := ApplyTexPixelate(src, opts)
	if err != nil {
		t.Fatalf("downscale: %v", err)
	}
	if out.Bounds().Dx() != 3 || out.Bounds().Dy() != 2 {
		t.Fatalf("downscale bounds = %v, want 3x2", out.Bounds())
	}
	if rep.SrcWidth != 10 || rep.SrcHeight != 7 || rep.OutWidth != 3 || rep.OutHeight != 2 || rep.GridCols != 3 || rep.GridRows != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
}

func TestTexPixelateAlphaThreshold(t *testing.T) {
	// 8x4 image: left 4x4 block has alpha 100, right 4x4 block has alpha 180.
	src := image.NewNRGBA(image.Rect(0, 0, 8, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 100})
		}
		for x := 4; x < 8; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 0, A: 180})
		}
	}

	// Default AlphaThreshold=128 snaps left to 0 and right to 255.
	optsBin := DefaultTexPixelateOptions()
	optsBin.BlockSize = 4
	outBin, _, err := ApplyTexPixelate(src, optsBin)
	if err != nil {
		t.Fatalf("binary alpha: %v", err)
	}
	if got := outBin.NRGBAAt(1, 1); got != (color.NRGBA{}) {
		t.Fatalf("left block = %+v, want transparent zero", got)
	}
	if got := outBin.NRGBAAt(5, 1); got.A != 255 || got.G != 255 {
		t.Fatalf("right block = %+v, want opaque green", got)
	}

	// AlphaThreshold=0 preserves continuous alpha.
	optsCont := DefaultTexPixelateOptions()
	optsCont.BlockSize = 4
	optsCont.AlphaThreshold = 0
	outCont, _, err := ApplyTexPixelate(src, optsCont)
	if err != nil {
		t.Fatalf("continuous alpha: %v", err)
	}
	if got := outCont.NRGBAAt(1, 1).A; got != 100 {
		t.Fatalf("left continuous alpha = %d, want 100", got)
	}
	if got := outCont.NRGBAAt(5, 1).A; got != 180 {
		t.Fatalf("right continuous alpha = %d, want 180", got)
	}
}

func TestTexPixelateOutline(t *testing.T) {
	// 12x12 transparent canvas with a single 4x4 opaque block in the center (block (1,1)).
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := 4; y < 8; y++ {
		for x := 4; x < 8; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 240, G: 200, B: 40, A: 255})
		}
	}

	opts := DefaultTexPixelateOptions()
	opts.BlockSize = 4
	opts.Downscale = true
	opts.Outline = true
	opts.OutlineColor = "#141013"

	out, rep, err := ApplyTexPixelate(src, opts)
	if err != nil {
		t.Fatalf("outline: %v", err)
	}
	// 4-connected neighbors of (1,1): (0,1), (2,1), (1,0), (1,2) -> 4 outline blocks.
	if rep.OutlineBlocks != 4 {
		t.Fatalf("OutlineBlocks = %d, want 4", rep.OutlineBlocks)
	}
	wantOutline := color.NRGBA{R: 0x14, G: 0x10, B: 0x13, A: 255}
	for _, pt := range [][2]int{{0, 1}, {2, 1}, {1, 0}, {1, 2}} {
		if got := out.NRGBAAt(pt[0], pt[1]); got != wantOutline {
			t.Fatalf("neighbor (%d,%d) = %+v, want %+v", pt[0], pt[1], got, wantOutline)
		}
	}
	// Corners remain transparent.
	for _, pt := range [][2]int{{0, 0}, {2, 0}, {0, 2}, {2, 2}} {
		if got := out.NRGBAAt(pt[0], pt[1]); got.A != 0 {
			t.Fatalf("corner (%d,%d) = %+v, want transparent", pt[0], pt[1], got)
		}
	}
}

func TestTexPixelateGridAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 100, A: 255})
		}
	}

	opts := DefaultTexPixelateOptions()
	opts.BlockSize = 4
	opts.GridAlpha = 0.5
	out, _, err := ApplyTexPixelate(src, opts)
	if err != nil {
		t.Fatalf("grid alpha: %v", err)
	}
	// Interior pixel (1,1) stays untouched.
	if got := out.NRGBAAt(1, 1); got != (color.NRGBA{R: 200, G: 100, B: 100, A: 255}) {
		t.Fatalf("interior pixel = %+v, want (200,100,100,255)", got)
	}
	// Separator line pixel at x=4 or y=4 is darkened by 50%.
	if got := out.NRGBAAt(4, 1); got != (color.NRGBA{R: 100, G: 50, B: 50, A: 255}) {
		t.Fatalf("vertical grid pixel (4,1) = %+v, want (100,50,50,255)", got)
	}
	if got := out.NRGBAAt(1, 4); got != (color.NRGBA{R: 100, G: 50, B: 50, A: 255}) {
		t.Fatalf("horizontal grid pixel (1,4) = %+v, want (100,50,50,255)", got)
	}
}

func TestTexPixelateDeterminismAndDefaults(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 17) & 0xff),
				G: uint8((y * 19) & 0xff),
				B: uint8(((x + y) * 11) & 0xff),
				A: 255,
			})
		}
	}

	// Bare zero-value options should apply defaults (BlockSize=8, Mode=average).
	out1, rep1, err := ApplyTexPixelate(src, TexPixelateOptions{})
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := ApplyTexPixelate(src, TexPixelateOptions{})
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1 != rep2 || rep1.BlockSize != 8 || rep1.Mode != TexPixelateModeAverage {
		t.Fatalf("reports mismatch or wrong defaults: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("non-deterministic output")
	}

	// Dominant mode determinism on tie-heavy block.
	domOpts := DefaultTexPixelateOptions()
	domOpts.BlockSize = 4
	domOpts.Mode = TexPixelateModeDominant
	d1, _, err := ApplyTexPixelate(src, domOpts)
	if err != nil {
		t.Fatalf("dominant 1: %v", err)
	}
	d2, _, err := ApplyTexPixelate(src, domOpts)
	if err != nil {
		t.Fatalf("dominant 2: %v", err)
	}
	if !bytes.Equal(d1.Pix, d2.Pix) {
		t.Fatalf("non-deterministic dominant mode output")
	}
}

func TestTexPixelateInvalidOptions(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))

	if _, _, err := ApplyTexPixelate(nil, DefaultTexPixelateOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ApplyTexPixelate(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexPixelateOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	cases := []struct {
		name string
		edit func(*TexPixelateOptions)
	}{
		{"block_zero", func(o *TexPixelateOptions) { o.BlockSize = 0 }},
		{"block_too_large", func(o *TexPixelateOptions) { o.BlockSize = 257 }},
		{"bad_mode", func(o *TexPixelateOptions) { o.Mode = "bicubic" }},
		{"alpha_neg", func(o *TexPixelateOptions) { o.AlphaThreshold = -1 }},
		{"alpha_high", func(o *TexPixelateOptions) { o.AlphaThreshold = 256 }},
		{"bad_outline_color", func(o *TexPixelateOptions) { o.OutlineColor = "#12345" }},
		{"grid_neg", func(o *TexPixelateOptions) { o.GridAlpha = -0.1 }},
		{"grid_high", func(o *TexPixelateOptions) { o.GridAlpha = 1.1 }},
		{"grid_nan", func(o *TexPixelateOptions) { o.GridAlpha = math.NaN() }},
	}

	for _, tc := range cases {
		opts := DefaultTexPixelateOptions()
		tc.edit(&opts)
		if _, _, err := ApplyTexPixelate(src, opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}
	if _, err := ApplyTexPixelateFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexPixelateOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
