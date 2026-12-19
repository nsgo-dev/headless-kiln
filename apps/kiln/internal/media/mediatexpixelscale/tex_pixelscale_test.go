package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func tpxsDiagonal8x8() *image.NRGBA {
	// 8x8 pixel-art diagonal band (y >= x - 1 && y <= x + 1) on a dark background,
	// with a transparent accent corner to verify straight RGBA preservation.
	bg := color.NRGBA{R: 16, G: 24, B: 40, A: 255}
	fg := color.NRGBA{R: 240, G: 180, B: 60, A: 255}
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			if y >= x {
				img.SetNRGBA(x, y, fg)
			} else {
				img.SetNRGBA(x, y, bg)
			}
		}
	}
	return img
}

func tpxsPaletteSet(img *image.NRGBA) map[color.NRGBA]bool {
	set := make(map[color.NRGBA]bool)
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			set[img.NRGBAAt(x, y)] = true
		}
	}
	return set
}

func tpxsCountDiffPixels(a, b *image.NRGBA) int {
	if a.Bounds() != b.Bounds() {
		return -1
	}
	diff := 0
	for i := 0; i < len(a.Pix); i += 4 {
		if a.Pix[i] != b.Pix[i] || a.Pix[i+1] != b.Pix[i+1] || a.Pix[i+2] != b.Pix[i+2] || a.Pix[i+3] != b.Pix[i+3] {
			diff++
		}
	}
	return diff
}

func TestTexPixelScaleDiagonalSmoothingAndPalette(t *testing.T) {
	src := tpxsDiagonal8x8()
	srcPalette := tpxsPaletteSet(src)

	near2, _, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoNearest, Scale: 2})
	if err != nil {
		t.Fatalf("nearest 2x: %v", err)
	}
	near3, _, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoNearest, Scale: 3})
	if err != nil {
		t.Fatalf("nearest 3x: %v", err)
	}

	cases := []struct {
		name     string
		algo     string
		wantW    int
		wantH    int
		wantScl  int
		wantPass int
		compare  *image.NRGBA
	}{
		{"scale2x", TexPixelScaleAlgoScale2x, 16, 16, 2, 1, near2},
		{"scale3x", TexPixelScaleAlgoScale3x, 24, 24, 3, 1, near3},
		{"eagle2x", TexPixelScaleAlgoEagle2x, 16, 16, 2, 1, near2},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexPixelScaleOptions()
			opts.Algo = tc.algo
			out, rep, err := TexPixelScale(src, opts)
			if err != nil {
				t.Fatalf("TexPixelScale(%s): %v", tc.algo, err)
			}
			if rep.SrcWidth != 8 || rep.SrcHeight != 8 || rep.OutWidth != tc.wantW || rep.OutHeight != tc.wantH {
				t.Fatalf("unexpected dims: %+v", rep)
			}
			if out.Bounds().Dx() != tc.wantW || out.Bounds().Dy() != tc.wantH {
				t.Fatalf("output bounds %v, want %dx%d", out.Bounds(), tc.wantW, tc.wantH)
			}
			if rep.Algo != tc.algo || rep.Scale != tc.wantScl || rep.Passes != tc.wantPass {
				t.Fatalf("unexpected report metadata: %+v", rep)
			}
			if rep.UniqueColorsBefore != 2 || rep.UniqueColorsAfter != rep.UniqueColorsBefore {
				t.Fatalf("palette changed: before=%d after=%d", rep.UniqueColorsBefore, rep.UniqueColorsAfter)
			}
			for c := range tpxsPaletteSet(out) {
				if !srcPalette[c] {
					t.Fatalf("output introduced non-palette color %+v", c)
				}
			}
			diffs := tpxsCountDiffPixels(out, tc.compare)
			if diffs <= 0 {
				t.Fatalf("expected %s to smooth diagonal corners compared to nearest, got %d differing pixels", tc.algo, diffs)
			}
		})
	}
}

func TestTexPixelScaleMultiPassAndNearest(t *testing.T) {
	src := tpxsDiagonal8x8()

	t.Run("scale2x_4x", func(t *testing.T) {
		out, rep, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoScale2x, Scale: 4})
		if err != nil {
			t.Fatalf("scale2x 4x: %v", err)
		}
		if rep.OutWidth != 32 || rep.OutHeight != 32 || rep.Scale != 4 || rep.Passes != 2 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if out.Bounds().Dx() != 32 || out.Bounds().Dy() != 32 {
			t.Fatalf("unexpected bounds: %v", out.Bounds())
		}
		if rep.UniqueColorsAfter != rep.UniqueColorsBefore {
			t.Fatalf("palette not preserved: %d -> %d", rep.UniqueColorsBefore, rep.UniqueColorsAfter)
		}
	})

	t.Run("scale2x_8x", func(t *testing.T) {
		out, rep, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoScale2x, Scale: 8})
		if err != nil {
			t.Fatalf("scale2x 8x: %v", err)
		}
		if rep.OutWidth != 64 || rep.OutHeight != 64 || rep.Scale != 8 || rep.Passes != 3 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 64 {
			t.Fatalf("unexpected bounds: %v", out.Bounds())
		}
	})

	t.Run("scale3x_9x", func(t *testing.T) {
		out, rep, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoScale3x, Scale: 9})
		if err != nil {
			t.Fatalf("scale3x 9x: %v", err)
		}
		if rep.OutWidth != 72 || rep.OutHeight != 72 || rep.Scale != 9 || rep.Passes != 2 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if out.Bounds().Dx() != 72 || out.Bounds().Dy() != 72 {
			t.Fatalf("unexpected bounds: %v", out.Bounds())
		}
	})

	t.Run("eagle2x_4x", func(t *testing.T) {
		out, rep, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoEagle2x, Scale: 4})
		if err != nil {
			t.Fatalf("eagle2x 4x: %v", err)
		}
		if rep.OutWidth != 32 || rep.OutHeight != 32 || rep.Scale != 4 || rep.Passes != 2 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if out.Bounds().Dx() != 32 || out.Bounds().Dy() != 32 {
			t.Fatalf("unexpected bounds: %v", out.Bounds())
		}
	})

	t.Run("nearest_5x", func(t *testing.T) {
		out, rep, err := TexPixelScale(src, TexPixelScaleOptions{Algo: TexPixelScaleAlgoNearest, Scale: 5})
		if err != nil {
			t.Fatalf("nearest 5x: %v", err)
		}
		if rep.OutWidth != 40 || rep.OutHeight != 40 || rep.Scale != 5 || rep.Passes != 1 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		for y := range 8 {
			for x := range 8 {
				want := src.NRGBAAt(x, y)
				for oy := range 5 {
					for ox := range 5 {
						if got := out.NRGBAAt(x*5+ox, y*5+oy); got != want {
							t.Fatalf("nearest 5x mismatch at (%d,%d): got %+v, want %+v", x*5+ox, y*5+oy, got, want)
						}
					}
				}
			}
		}
	})
}

func TestTexPixelScaleWrapTiling(t *testing.T) {
	// Create an 8x8 periodic diagonal stripe where wrapping across the border
	// produces exact equivalence with scaling a 3x3 tiled mosaic and cropping the center tile.
	bg := color.NRGBA{R: 10, G: 20, B: 30, A: 255}
	fg := color.NRGBA{R: 220, G: 80, B: 90, A: 255}
	tile := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			d := (x - y + 8) % 8
			if d <= 2 {
				tile.SetNRGBA(x, y, fg)
			} else {
				tile.SetNRGBA(x, y, bg)
			}
		}
	}

	// Build 3x3 tiled mosaic (24x24).
	tiled := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			tiled.SetNRGBA(x, y, tile.NRGBAAt(x%8, y%8))
		}
	}

	for _, algo := range []string{TexPixelScaleAlgoScale2x, TexPixelScaleAlgoScale3x, TexPixelScaleAlgoEagle2x} {
		t.Run(algo, func(t *testing.T) {
			wrapped, rep, err := TexPixelScale(tile, TexPixelScaleOptions{Algo: algo, Wrap: true})
			if err != nil {
				t.Fatalf("wrapped %s: %v", algo, err)
			}
			clamped, _, err := TexPixelScale(tile, TexPixelScaleOptions{Algo: algo, Wrap: false})
			if err != nil {
				t.Fatalf("clamped %s: %v", algo, err)
			}
			mosaicOut, _, err := TexPixelScale(tiled, TexPixelScaleOptions{Algo: algo, Wrap: false})
			if err != nil {
				t.Fatalf("mosaic %s: %v", algo, err)
			}

			// Wrapped tile must exactly match the center tile of the scaled 3x3 mosaic.
			tw, th := rep.OutWidth, rep.OutHeight
			for y := range th {
				for x := range tw {
					got := wrapped.NRGBAAt(x, y)
					want := mosaicOut.NRGBAAt(tw+x, th+y)
					if got != want {
						t.Fatalf("%s wrap mismatch at (%d,%d): got %+v, want %+v", algo, x, y, got, want)
					}
				}
			}

			// Clamped borders should differ from wrapped borders on this periodic diagonal.
			if tpxsCountDiffPixels(wrapped, clamped) == 0 {
				t.Fatalf("%s: expected Wrap=true to differ from Wrap=false at tile borders", algo)
			}
		})
	}
}

func TestTexPixelScaleAlphaPreservationAndDeterminism(t *testing.T) {
	// Same RGB with different alpha values must be distinguished by edge rules.
	cOpaque := color.NRGBA{R: 100, G: 150, B: 200, A: 255}
	cTrans := color.NRGBA{R: 100, G: 150, B: 200, A: 0}
	src := image.NewNRGBA(image.Rect(0, 0, 6, 6))
	for y := range 6 {
		for x := range 6 {
			if y >= x {
				src.SetNRGBA(x, y, cOpaque)
			} else {
				src.SetNRGBA(x, y, cTrans)
			}
		}
	}

	opts := TexPixelScaleOptions{Algo: TexPixelScaleAlgoScale2x, Scale: 2}
	a, repA, err := TexPixelScale(src, opts)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	b, repB, err := TexPixelScale(src, opts)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if repA != repB || !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("non-deterministic output")
	}
	if repA.UniqueColorsBefore != 2 || repA.UniqueColorsAfter != 2 {
		t.Fatalf("expected 2 distinct RGBA colors preserved, got %d -> %d", repA.UniqueColorsBefore, repA.UniqueColorsAfter)
	}
}

func TestTexPixelScaleFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "sub", "sprite_2x.png")

	src := tpxsDiagonal8x8()
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatalf("encode input: %v", err)
	}
	if err := os.WriteFile(inPath, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := TexPixelScaleFile(inPath, outPath, DefaultTexPixelScaleOptions())
	if err != nil {
		t.Fatalf("TexPixelScaleFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.OutWidth != 16 || rep.OutHeight != 16 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if decoded.Bounds().Dx() != 16 || decoded.Bounds().Dy() != 16 {
		t.Fatalf("decoded bounds %v, want 16x16", decoded.Bounds())
	}
}

func TestTexPixelScaleErrors(t *testing.T) {
	src := tpxsDiagonal8x8()

	if _, _, err := TexPixelScale(nil, DefaultTexPixelScaleOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexPixelScale(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexPixelScaleOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	invalidOpts := []TexPixelScaleOptions{
		{Algo: "bilinear", Scale: 2},
		{Algo: TexPixelScaleAlgoScale2x, Scale: 3},
		{Algo: TexPixelScaleAlgoScale2x, Scale: 16},
		{Algo: TexPixelScaleAlgoScale2x, Scale: -2},
		{Algo: TexPixelScaleAlgoEagle2x, Scale: 3},
		{Algo: TexPixelScaleAlgoScale3x, Scale: 2},
		{Algo: TexPixelScaleAlgoScale3x, Scale: 27},
		{Algo: TexPixelScaleAlgoNearest, Scale: -1},
		{Algo: TexPixelScaleAlgoNearest, Scale: 17},
	}
	for _, opts := range invalidOpts {
		if _, _, err := TexPixelScale(src, opts); err == nil {
			t.Fatalf("expected error for invalid opts %+v", opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexPixelScaleFile("", filepath.Join(dir, "out.png"), DefaultTexPixelScaleOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexPixelScaleFile(filepath.Join(dir, "in.png"), "", DefaultTexPixelScaleOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexPixelScaleFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexPixelScaleOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
