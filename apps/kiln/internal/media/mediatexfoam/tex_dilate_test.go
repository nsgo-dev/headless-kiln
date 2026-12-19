package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"testing"
)

func TestDilateAlphaMarginKeepAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, red)
		}
	}

	out, rep, err := DilateTexture(src, DilateOptions{
		Mode:         DilateModeAlpha,
		Method:       DilateMethodDiffusion,
		Margin:       4,
		MarginSet:    true,
		KeepAlpha:    true,
		KeepAlphaSet: true,
	})
	if err != nil {
		t.Fatalf("DilateTexture failed: %v", err)
	}

	if rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected dimensions: %dx%d", rep.Width, rep.Height)
	}
	if !rep.KeepAlpha {
		t.Fatalf("expected KeepAlpha=true")
	}
	if rep.ForegroundPixels != 64 {
		t.Fatalf("foregroundPixels = %d, want 64", rep.ForegroundPixels)
	}
	if rep.PixelsFilled != 192 {
		t.Fatalf("pixelsFilled = %d, want 192", rep.PixelsFilled)
	}
	if rep.PixelsRemainingEmpty != 32*32-256 {
		t.Fatalf("pixelsRemainingEmpty = %d, want %d", rep.PixelsRemainingEmpty, 32*32-256)
	}
	if rep.PassesRun != 4 {
		t.Fatalf("passesRun = %d, want 4", rep.PassesRun)
	}

	for y := range 32 {
		for x := range 32 {
			got := out.NRGBAAt(x, y)
			inSquare := x >= 12 && x < 20 && y >= 12 && y < 20
			inMargin := x >= 8 && x < 24 && y >= 8 && y < 24
			switch {
			case inSquare:
				if got != red {
					t.Fatalf("foreground (%d,%d) modified: got %+v, want %+v", x, y, got, red)
				}
			case inMargin:
				want := color.NRGBA{R: 255, G: 0, B: 0, A: 0}
				if got != want {
					t.Fatalf("margin (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			default:
				want := color.NRGBA{R: 0, G: 0, B: 0, A: 0}
				if got != want {
					t.Fatalf("outside margin (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			}
		}
	}
}

func TestDilateAlphaInfiniteOpaque(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, red)
		}
	}

	out, rep, err := DilateTexture(src, DilateOptions{
		Mode:         DilateModeAlpha,
		Method:       DilateMethodDiffusion,
		Margin:       0,
		MarginSet:    true,
		KeepAlpha:    false,
		KeepAlphaSet: true,
	})
	if err != nil {
		t.Fatalf("DilateTexture failed: %v", err)
	}

	if rep.KeepAlpha {
		t.Fatalf("expected KeepAlpha=false")
	}
	if rep.ForegroundPixels != 64 {
		t.Fatalf("foregroundPixels = %d, want 64", rep.ForegroundPixels)
	}
	if rep.PixelsFilled != 32*32-64 {
		t.Fatalf("pixelsFilled = %d, want %d", rep.PixelsFilled, 32*32-64)
	}
	if rep.PixelsRemainingEmpty != 0 {
		t.Fatalf("pixelsRemainingEmpty = %d, want 0", rep.PixelsRemainingEmpty)
	}
	for y := range 32 {
		for x := range 32 {
			if got := out.NRGBAAt(x, y); got != red {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, red)
			}
		}
	}
}

func TestDilateNearestVoronoiTwoIslands(t *testing.T) {
	const w, h = 32, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}

	// Left island at x=4, right island at x=27 (vertical bars spanning y=4..11).
	for y := 4; y < 12; y++ {
		src.SetNRGBA(4, y, red)
		src.SetNRGBA(27, y, blue)
	}

	out, rep, err := DilateTexture(src, DilateOptions{
		Mode:         DilateModeAlpha,
		Method:       DilateMethodNearest,
		Margin:       0,
		MarginSet:    true,
		KeepAlpha:    false,
		KeepAlphaSet: true,
	})
	if err != nil {
		t.Fatalf("DilateTexture nearest failed: %v", err)
	}
	if rep.PixelsRemainingEmpty != 0 {
		t.Fatalf("pixelsRemainingEmpty = %d, want 0", rep.PixelsRemainingEmpty)
	}
	if rep.PassesRun == 0 {
		t.Fatalf("expected passesRun > 0")
	}

	for y := range h {
		for x := range w {
			got := out.NRGBAAt(x, y)
			// Midpoint between x=4 and x=27 is 15.5, so x <= 15 is strictly closer to 4, x >= 16 to 27.
			if x <= 15 && got != red {
				t.Fatalf("pixel (%d,%d) = %+v, want red %+v", x, y, got, red)
			}
			if x >= 16 && got != blue {
				t.Fatalf("pixel (%d,%d) = %+v, want blue %+v", x, y, got, blue)
			}
		}
	}
}

func TestDilateColorModeBlackGutter(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	// Fill entire image with opaque black background gutter.
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	green := color.NRGBA{R: 40, G: 200, B: 60, A: 255}
	for y := 6; y < 10; y++ {
		for x := 6; x < 10; x++ {
			src.SetNRGBA(x, y, green)
		}
	}

	out, rep, err := DilateTexture(src, DilateOptions{
		Mode:      DilateModeColor,
		Method:    DilateMethodDiffusion,
		Margin:    2,
		MarginSet: true,
		BGColor:   color.NRGBA{R: 0, G: 0, B: 0, A: 255},
	})
	if err != nil {
		t.Fatalf("DilateTexture color mode failed: %v", err)
	}
	if rep.KeepAlpha {
		t.Fatalf("expected KeepAlpha=false by default in color mode")
	}
	if rep.ForegroundPixels != 16 {
		t.Fatalf("foregroundPixels = %d, want 16", rep.ForegroundPixels)
	}
	// Margin 2 around 4x4 square produces 8x8 filled region => 64 - 16 = 48 filled.
	if rep.PixelsFilled != 48 {
		t.Fatalf("pixelsFilled = %d, want 48", rep.PixelsFilled)
	}
	if got := out.NRGBAAt(4, 4); got != green {
		t.Fatalf("margin corner (4,4) = %+v, want %+v", got, green)
	}
	if got := out.NRGBAAt(3, 3); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("outside margin (3,3) = %+v, want black", got)
	}
}

func TestDilateMaskModeAndWrap(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	mask := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	cyan := color.NRGBA{R: 0, G: 220, B: 240, A: 255}
	// Place foreground pixel on left edge x=0 so wrap=true bleeds into x=7.
	src.SetNRGBA(0, 4, cyan)
	mask.SetNRGBA(0, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	out, rep, err := DilateTexture(src, DilateOptions{
		Mode:      DilateModeMask,
		Method:    DilateMethodDiffusion,
		Margin:    1,
		MarginSet: true,
		Mask:      mask,
		Wrap:      true,
	})
	if err != nil {
		t.Fatalf("DilateTexture mask+wrap failed: %v", err)
	}
	if rep.ForegroundPixels != 1 || rep.PixelsFilled != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if got := out.NRGBAAt(7, 4); got != cyan {
		t.Fatalf("wrapped pixel (7,4) = %+v, want %+v", got, cyan)
	}
}

func TestDilateDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := 4; y < 10; y++ {
		for x := 3; x < 9; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 25), G: uint8(y * 20), B: 180, A: 255})
		}
	}
	for y := 14; y < 20; y++ {
		for x := 14; x < 20; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: uint8(x * 10), B: uint8(y * 10), A: 255})
		}
	}

	for _, method := range []DilateMethod{DilateMethodDiffusion, DilateMethodNearest} {
		opts := DilateOptions{
			Mode:      DilateModeAlpha,
			Method:    method,
			Margin:    0,
			MarginSet: true,
		}
		a, repA, err := DilateTexture(src, opts)
		if err != nil {
			t.Fatalf("first run (%s): %v", method, err)
		}
		b, repB, err := DilateTexture(src, opts)
		if err != nil {
			t.Fatalf("second run (%s): %v", method, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("method %s is not byte-deterministic", method)
		}
		if repA != repB {
			t.Fatalf("method %s report mismatch: %+v vs %+v", method, repA, repB)
		}
	}
}
