package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tpadMakeSquareIsland(w, h, x0, y0, size int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := y0; y < y0+size; y++ {
		for x := x0; x < x0+size; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexPadDilateAndPreserveAlpha(t *testing.T) {
	islandColor := color.NRGBA{R: 220, G: 80, B: 40, A: 255}
	// 24x24 canvas with a 4x4 island at [10..13, 10..13].
	src := tpadMakeSquareIsland(24, 24, 10, 10, 4, islandColor)

	// Dilate by 4 pixels with PreserveAlpha=false (default): padded ring becomes opaque.
	opts := DefaultTexPadOptions()
	opts.Mode = TexPadModeDilate
	opts.Pixels = 4
	opts.PreserveAlpha = false

	got, rep, err := TexPad(src, opts)
	if err != nil {
		t.Fatalf("TexPad dilate: %v", err)
	}
	// Original 4x4 = 16; expanded by 4 on each side = 12x12 = 144 -> padded = 128.
	if rep.Width != 24 || rep.Height != 24 || rep.Mode != TexPadModeDilate || rep.Pixels != 4 {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if rep.InitialValidPixels != 16 || rep.PaddedPixels != 128 || rep.RemainingEmptyPixels != 24*24-144 {
		t.Fatalf("unexpected pixel counts: %+v", rep)
	}
	if rep.PreserveAlpha {
		t.Fatalf("expected PreserveAlpha=false")
	}

	// Pixel 4 steps away from island (x=6, y=10) must be padded and opaque.
	pIn := got.NRGBAAt(6, 10)
	if pIn != islandColor {
		t.Fatalf("expected padded pixel at (6,10) = %+v, got %+v", islandColor, pIn)
	}
	// Pixel 5 steps away (x=5, y=10) must remain untouched transparent black.
	pOut := got.NRGBAAt(5, 10)
	if pOut != (color.NRGBA{}) {
		t.Fatalf("expected unpadded pixel at (5,10) to remain transparent, got %+v", pOut)
	}

	// Repeat with PreserveAlpha=true: padded pixels get island RGB but keep A=0.
	opts.PreserveAlpha = true
	gotPreserve, repPreserve, err := TexPad(src, opts)
	if err != nil {
		t.Fatalf("TexPad dilate preserve-alpha: %v", err)
	}
	if !repPreserve.PreserveAlpha || repPreserve.PaddedPixels != 128 {
		t.Fatalf("unexpected preserve-alpha report: %+v", repPreserve)
	}
	pKeep := gotPreserve.NRGBAAt(6, 10)
	wantKeep := color.NRGBA{R: 220, G: 80, B: 40, A: 0}
	if pKeep != wantKeep {
		t.Fatalf("expected preserve-alpha padded pixel = %+v, got %+v", wantKeep, pKeep)
	}
	// Original island pixel must still have A=255.
	if gotPreserve.NRGBAAt(11, 11) != islandColor {
		t.Fatalf("expected original island pixel untouched, got %+v", gotPreserve.NRGBAAt(11, 11))
	}
}

func TestTexPadInfiniteBleed(t *testing.T) {
	islandColor := color.NRGBA{R: 30, G: 180, B: 90, A: 255}
	src := tpadMakeSquareIsland(20, 16, 2, 3, 2, islandColor)

	for _, mode := range []string{TexPadModeDilate, TexPadModeVoronoi} {
		opts := DefaultTexPadOptions()
		opts.Mode = mode
		opts.Pixels = 0 // fill entire empty gutter

		got, rep, err := TexPad(src, opts)
		if err != nil {
			t.Fatalf("TexPad %s Pixels=0: %v", mode, err)
		}
		if rep.RemainingEmptyPixels != 0 {
			t.Fatalf("mode %s: expected RemainingEmptyPixels=0, got %d", mode, rep.RemainingEmptyPixels)
		}
		if rep.InitialValidPixels != 4 || rep.PaddedPixels != 20*16-4 {
			t.Fatalf("mode %s: unexpected counts %+v", mode, rep)
		}
		if got.NRGBAAt(19, 15) != islandColor {
			t.Fatalf("mode %s: far corner not filled with island color: %+v", mode, got.NRGBAAt(19, 15))
		}
	}
}

func TestTexPadVoronoiNearestIsland(t *testing.T) {
	red := color.NRGBA{R: 240, G: 20, B: 20, A: 255}
	blue := color.NRGBA{R: 20, G: 60, B: 240, A: 255}

	src := image.NewNRGBA(image.Rect(0, 0, 21, 11))
	// Left island at (3, 5), right island at (17, 5). Midpoint is x=10.
	src.SetNRGBA(3, 5, red)
	src.SetNRGBA(17, 5, blue)

	opts := DefaultTexPadOptions()
	opts.Mode = TexPadModeVoronoi
	opts.Pixels = 0

	got, rep, err := TexPad(src, opts)
	if err != nil {
		t.Fatalf("TexPad voronoi: %v", err)
	}
	if rep.RemainingEmptyPixels != 0 || rep.InitialValidPixels != 2 || rep.PaddedPixels != 21*11-2 {
		t.Fatalf("unexpected voronoi report: %+v", rep)
	}

	for y := range 11 {
		for x := range 21 {
			p := got.NRGBAAt(x, y)
			if x < 10 && p != red {
				t.Fatalf("pixel (%d,%d) closer to red island: got %+v, want %+v", x, y, p, red)
			}
			if x > 10 && p != blue {
				t.Fatalf("pixel (%d,%d) closer to blue island: got %+v, want %+v", x, y, p, blue)
			}
		}
	}

	// Verify radius clamping in Voronoi mode.
	opts.Pixels = 3
	gotClamped, repClamped, err := TexPad(src, opts)
	if err != nil {
		t.Fatalf("TexPad voronoi clamped: %v", err)
	}
	if repClamped.RemainingEmptyPixels == 0 {
		t.Fatalf("expected unpadded pixels outside radius 3")
	}
	// Distance from (3,5) to (6,5) is 3 -> padded.
	if gotClamped.NRGBAAt(6, 5) != red {
		t.Fatalf("expected (6,5) within radius 3 to be red, got %+v", gotClamped.NRGBAAt(6, 5))
	}
	// Distance from (3,5) to (7,5) is 4 -> unpadded.
	if gotClamped.NRGBAAt(7, 5) != (color.NRGBA{}) {
		t.Fatalf("expected (7,5) outside radius 3 to stay empty, got %+v", gotClamped.NRGBAAt(7, 5))
	}
}

func TestTexPadWrapToroidal(t *testing.T) {
	green := color.NRGBA{R: 40, G: 210, B: 60, A: 255}
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	// Single pixel at top-left corner (0, 0).
	src.SetNRGBA(0, 0, green)

	for _, mode := range []string{TexPadModeDilate, TexPadModeVoronoi} {
		// Without wrap, bottom-right corner (15, 15) is 15+ pixels away -> untouched with Pixels=2.
		noWrap := DefaultTexPadOptions()
		noWrap.Mode = mode
		noWrap.Pixels = 2
		noWrap.Wrap = false
		gotNoWrap, _, err := TexPad(src, noWrap)
		if err != nil {
			t.Fatalf("%s nowrap: %v", mode, err)
		}
		if gotNoWrap.NRGBAAt(15, 15) != (color.NRGBA{}) {
			t.Fatalf("%s nowrap: expected (15,15) empty, got %+v", mode, gotNoWrap.NRGBAAt(15, 15))
		}

		// With wrap, (15, 15) is diagonally 1 pixel away across the toroidal seam -> filled!
		withWrap := noWrap
		withWrap.Wrap = true
		gotWrap, repWrap, err := TexPad(src, withWrap)
		if err != nil {
			t.Fatalf("%s wrap: %v", mode, err)
		}
		if !repWrap.Wrap {
			t.Fatalf("%s wrap: expected report.Wrap=true", mode)
		}
		if gotWrap.NRGBAAt(15, 15) != green {
			t.Fatalf("%s wrap: expected (15,15) to receive wrapped color %+v, got %+v", mode, green, gotWrap.NRGBAAt(15, 15))
		}
		if gotWrap.NRGBAAt(15, 0) != green || gotWrap.NRGBAAt(0, 15) != green {
			t.Fatalf("%s wrap: expected edge-wrapped neighbors filled", mode)
		}
	}
}

func TestTexPadDeterminismAndAlphaThreshold(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	// Island with A=200 and low-alpha fringe with A=10.
	src.SetNRGBA(4, 4, color.NRGBA{R: 255, G: 0, B: 0, A: 200})
	src.SetNRGBA(11, 11, color.NRGBA{R: 0, G: 0, B: 255, A: 200})
	src.SetNRGBA(5, 4, color.NRGBA{R: 10, G: 10, B: 10, A: 10})

	for _, mode := range []string{TexPadModeDilate, TexPadModeVoronoi} {
		opts := DefaultTexPadOptions()
		opts.Mode = mode
		opts.Pixels = 6
		opts.AlphaThreshold = 16

		a, repA, err := TexPad(src, opts)
		if err != nil {
			t.Fatalf("%s first run: %v", mode, err)
		}
		b, repB, err := TexPad(src, opts)
		if err != nil {
			t.Fatalf("%s second run: %v", mode, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
			t.Fatalf("%s output is not deterministic", mode)
		}
		// Only the 2 pixels with A=200 > 16 are initially valid; (5,4) with A=10 was treated as gutter and overwritten.
		if repA.InitialValidPixels != 2 {
			t.Fatalf("%s expected 2 initial valid pixels, got %d", mode, repA.InitialValidPixels)
		}
		if a.NRGBAAt(5, 4) != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
			t.Fatalf("%s expected fringe pixel (5,4) to be padded with red, got %+v", mode, a.NRGBAAt(5, 4))
		}
	}
}

func TestTexPadEmptyAndErrors(t *testing.T) {
	// Fully transparent image produces 0 padded pixels without error.
	blank := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	_, rep, err := TexPad(blank, DefaultTexPadOptions())
	if err != nil {
		t.Fatalf("TexPad blank: %v", err)
	}
	if rep.InitialValidPixels != 0 || rep.PaddedPixels != 0 || rep.RemainingEmptyPixels != 64 {
		t.Fatalf("unexpected blank report: %+v", rep)
	}

	// Nil image.
	if _, _, err := TexPad(nil, DefaultTexPadOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	// Empty bounds image.
	if _, _, err := TexPad(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexPadOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	// Invalid options.
	badCases := []TexPadOptions{
		{Mode: "bogus", Pixels: 4},
		{Mode: TexPadModeDilate, Pixels: -1},
		{Mode: TexPadModeDilate, AlphaThreshold: -1},
		{Mode: TexPadModeDilate, AlphaThreshold: 255},
	}
	for _, opts := range badCases {
		if _, _, err := TexPad(blank, opts); err == nil {
			t.Fatalf("expected error for invalid opts %+v", opts)
		}
	}
}

func TestTexPadFileRoundtrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := tpadMakeSquareIsland(12, 12, 4, 4, 4, color.NRGBA{R: 100, G: 150, B: 200, A: 255})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexPadOptions()
	opts.Pixels = 2
	rep, err := TexPadFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexPadFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.PaddedPixels != 48 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
