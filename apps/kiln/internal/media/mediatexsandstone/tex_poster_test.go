package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tpstGradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		fy := float64(y) / float64(max(1, h-1))
		for x := range w {
			fx := float64(x) / float64(max(1, w-1))
			r := mediatexpack.QuantizeU8(fx)
			g := mediatexpack.QuantizeU8(fy)
			b := mediatexpack.QuantizeU8(mediatexpack.Clamp01(0.5*(1.0-fx) + 0.5*fy))
			a := uint8(255)
			if x == 0 && y == 0 {
				a = 90
			} else if x == 1 && y == 0 {
				a = 200
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func tpstPaletteSet(entries []tpstRGB) map[[3]uint8]bool {
	m := make(map[[3]uint8]bool, len(entries))
	for _, e := range entries {
		m[[3]uint8{e.r, e.g, e.b}] = true
	}
	return m
}

func TestTexPosterDefaultAndLevelsQuantization(t *testing.T) {
	src := tpstGradientImage(32, 24)

	out, rep, err := PosterTex(src, TexPosterOptions{})
	if err != nil {
		t.Fatalf("default PosterTex: %v", err)
	}
	if rep.Width != 32 || rep.Height != 24 ||
		rep.Palette != TexPosterPaletteLevels ||
		rep.Dither != TexPosterDitherBayer4 ||
		rep.DitherStrength != 0.35 ||
		rep.Levels != 6 ||
		rep.PixelSize != 1 ||
		rep.AlphaCut != 0 ||
		rep.PaletteSize != 216 {
		t.Fatalf("unexpected default report: %+v", rep)
	}
	if rep.UniqueColorsOut < 2 || rep.UniqueColorsOut > rep.PaletteSize {
		t.Fatalf("unexpected uniqueColorsOut=%d (paletteSize=%d)", rep.UniqueColorsOut, rep.PaletteSize)
	}
	if rep.MeanRGBError <= 0 {
		t.Fatalf("expected positive meanRGBError on gradient, got %v", rep.MeanRGBError)
	}

	// Valid quantized 6-level values: 0, 51, 102, 153, 204, 255.
	validLevels := map[uint8]bool{0: true, 51: true, 102: true, 153: true, 204: true, 255: true}
	for y := range 24 {
		for x := range 32 {
			c := out.NRGBAAt(x, y)
			if !validLevels[c.R] || !validLevels[c.G] || !validLevels[c.B] {
				t.Fatalf("at (%d,%d): non-quantized color %+v", x, y, c)
			}
		}
	}
	if out.NRGBAAt(0, 0).A != 90 || out.NRGBAAt(1, 0).A != 200 {
		t.Fatalf("expected alpha preserved verbatim, got (0,0)=%d (1,0)=%d",
			out.NRGBAAt(0, 0).A, out.NRGBAAt(1, 0).A)
	}
}

func TestTexPosterBuiltinPalettes(t *testing.T) {
	src := tpstGradientImage(32, 32)
	cases := []struct {
		name    string
		entries []tpstRGB
		size    int
	}{
		{TexPosterPaletteGameBoy, tpstPaletteGameBoy, 4},
		{TexPosterPalettePico8, tpstPalettePico8, 16},
		{TexPosterPaletteSweetie16, tpstPaletteSweetie16, 16},
		{TexPosterPaletteCGA, tpstPaletteCGA, 4},
		{TexPosterPaletteSepia, tpstPaletteSepia, 6},
	}

	for _, tc := range cases {
		opts := DefaultTexPosterOptions()
		opts.Palette = tc.name
		out, rep, err := PosterTex(src, opts)
		if err != nil {
			t.Fatalf("palette %s: %v", tc.name, err)
		}
		if rep.Palette != tc.name || rep.PaletteSize != tc.size {
			t.Fatalf("palette %s: unexpected report %+v", tc.name, rep)
		}
		if rep.UniqueColorsOut < 2 || rep.UniqueColorsOut > tc.size {
			t.Fatalf("palette %s: uniqueColorsOut=%d, want 2..%d", tc.name, rep.UniqueColorsOut, tc.size)
		}
		allowed := tpstPaletteSet(tc.entries)
		for y := range 32 {
			for x := range 32 {
				c := out.NRGBAAt(x, y)
				if !allowed[[3]uint8{c.R, c.G, c.B}] {
					t.Fatalf("palette %s at (%d,%d): color %+v not in palette", tc.name, x, y, c)
				}
			}
		}
	}
}

func TestTexPosterCustomPaletteAndExactMatch(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	c1 := color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}
	c2 := color.NRGBA{R: 0xf0, G: 0xd0, B: 0x10, A: 180}
	for y := range 8 {
		for x := range 8 {
			if x < 4 {
				img.SetNRGBA(x, y, c1)
			} else {
				img.SetNRGBA(x, y, c2)
			}
		}
	}

	opts := DefaultTexPosterOptions()
	opts.Palette = TexPosterPaletteCustom
	opts.Colors = "#102030, #f0d010"
	opts.Dither = TexPosterDitherNone

	out, rep, err := PosterTex(img, opts)
	if err != nil {
		t.Fatalf("custom palette: %v", err)
	}
	if rep.PaletteSize != 2 || rep.UniqueColorsOut != 2 || rep.MeanRGBError != 0 {
		t.Fatalf("expected exact 2-color match with zero error, got %+v", rep)
	}
	if !bytes.Equal(out.Pix, img.Pix) {
		t.Fatalf("expected exact pixel match on custom palette with dither=none")
	}
}

func TestTexPosterOrderedDitheringAndBayerMatrices(t *testing.T) {
	// Verify Bayer matrices are exact permutations of 0..N^2-1.
	checkMatrix := func(name string, n int, at func(x, y int) int) {
		seen := make([]bool, n*n)
		sum := 0.0
		for y := range n {
			for x := range n {
				v := at(x, y)
				if v < 0 || v >= n*n || seen[v] {
					t.Fatalf("%s: invalid or duplicate entry %d at (%d,%d)", name, v, x, y)
				}
				seen[v] = true
				sum += (float64(v)+0.5)/float64(n*n) - 0.5
			}
		}
		if math.Abs(sum) > 1e-12 {
			t.Fatalf("%s: expected zero-mean Bayer bias, got sum=%v", name, sum)
		}
	}
	checkMatrix("bayer2", 2, func(x, y int) int { return tpstBayer2[y][x] })
	checkMatrix("bayer4", 4, func(x, y int) int { return tpstBayer4[y][x] })
	checkMatrix("bayer8", 8, func(x, y int) int { return tpstBayer8[y][x] })

	// Mid-gray flat image between black and white with 2 levels.
	mid := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			mid.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
		}
	}

	optsNone := DefaultTexPosterOptions()
	optsNone.Levels = 2
	optsNone.Dither = TexPosterDitherNone
	outNone, repNone, err := PosterTex(mid, optsNone)
	if err != nil {
		t.Fatalf("dither=none: %v", err)
	}
	if repNone.UniqueColorsOut != 1 {
		t.Fatalf("expected 1 flat color with dither=none, got %d", repNone.UniqueColorsOut)
	}

	// ditherStrength=0 must equal dither=none.
	optsZero := DefaultTexPosterOptions()
	optsZero.Levels = 2
	optsZero.Dither = TexPosterDitherBayer4
	optsZero.DitherStrength = 0
	outZero, _, err := PosterTex(mid, optsZero)
	if err != nil {
		t.Fatalf("ditherStrength=0: %v", err)
	}
	if !bytes.Equal(outZero.Pix, outNone.Pix) {
		t.Fatalf("expected ditherStrength=0 to match dither=none")
	}

	// Bayer 2/4/8 with strength > 0 must dither mid-gray into both 0 and 255.
	for _, mode := range []string{TexPosterDitherBayer2, TexPosterDitherBayer4, TexPosterDitherBayer8} {
		opts := DefaultTexPosterOptions()
		opts.Levels = 2
		opts.Dither = mode
		opts.DitherStrength = 0.5
		_, rep, err := PosterTex(mid, opts)
		if err != nil {
			t.Fatalf("dither %s: %v", mode, err)
		}
		if rep.UniqueColorsOut != 2 {
			t.Fatalf("dither %s: expected 2 dithered colors on mid-gray, got %d", mode, rep.UniqueColorsOut)
		}
	}
}

func TestTexPosterPixelSizeAndAlphaCut(t *testing.T) {
	// Use non-divisible dimensions (15x13) with pixelSize=4.
	src := tpstGradientImage(15, 13)
	for y := range 13 {
		for x := range 15 {
			c := src.NRGBAAt(x, y)
			if x < 8 {
				c.A = 80 // below 0.5
			} else {
				c.A = 200 // above 0.5
			}
			src.SetNRGBA(x, y, c)
		}
	}

	opts := DefaultTexPosterOptions()
	opts.Palette = TexPosterPaletteGameBoy
	opts.PixelSize = 4
	opts.AlphaCut = 0.5

	out, rep, err := PosterTex(src, opts)
	if err != nil {
		t.Fatalf("pixelSize+alphaCut: %v", err)
	}
	if rep.Width != 15 || rep.Height != 13 || rep.PixelSize != 4 || rep.AlphaCut != 0.5 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Verify every 4x4 block is uniform and alpha is strictly 0 or 255.
	for by := 0; by < 13; by += 4 {
		for bx := 0; bx < 15; bx += 4 {
			ref := out.NRGBAAt(bx, by)
			if ref.A != 0 && ref.A != 255 {
				t.Fatalf("at (%d,%d): expected binary alpha 0/255, got %d", bx, by, ref.A)
			}
			for y := by; y < min(13, by+4); y++ {
				for x := bx; x < min(15, bx+4); x++ {
					got := out.NRGBAAt(x, y)
					if got != ref {
						t.Fatalf("block (%d,%d) not uniform at (%d,%d): got %+v, want %+v",
							bx, by, x, y, got, ref)
					}
				}
			}
		}
	}
	if out.NRGBAAt(0, 0).A != 0 || out.NRGBAAt(12, 0).A != 255 {
		t.Fatalf("unexpected alpha cutout sides: left=%d right=%d",
			out.NRGBAAt(0, 0).A, out.NRGBAAt(12, 0).A)
	}
}

func TestTexPosterDeterminismAndFileRoundTrip(t *testing.T) {
	src := tpstGradientImage(24, 24)
	opts := DefaultTexPosterOptions()
	opts.Palette = TexPosterPalettePico8
	opts.Dither = TexPosterDitherBayer8
	opts.DitherStrength = 0.4
	opts.PixelSize = 2

	a, repA, err := PosterTex(src, opts)
	if err != nil {
		t.Fatalf("pass A: %v", err)
	}
	b, repB, err := PosterTex(src, opts)
	if err != nil {
		t.Fatalf("pass B: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("non-deterministic output: repA=%+v repB=%+v", repA, repB)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}

	repFile, err := PosterTexFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("PosterTexFile: %v", err)
	}
	if repFile.Input != inPath || repFile.Output != outPath ||
		repFile.Palette != TexPosterPalettePico8 || repFile.UniqueColorsOut != repA.UniqueColorsOut {
		t.Fatalf("unexpected file report: %+v", repFile)
	}
}

func TestTexPosterValidationErrors(t *testing.T) {
	src := tpstGradientImage(8, 8)
	if _, _, err := PosterTex(nil, TexPosterOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := PosterTex(image.NewNRGBA(image.Rect(0, 0, 0, 0)), TexPosterOptions{}); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexPosterOptions{
		{Palette: "unknown"},
		{Palette: TexPosterPaletteCustom, Colors: ""},
		{Palette: TexPosterPaletteCustom, Colors: "#12345"},
		{Palette: TexPosterPaletteCustom, Colors: "#zzzzzz"},
		{Palette: TexPosterPaletteCustom, Colors: "#ff0000,"},
		{Levels: 1, LevelsSet: true},
		{Levels: 65, LevelsSet: true},
		{Dither: "floyd"},
		{DitherStrength: -0.1, DitherStrengthSet: true},
		{DitherStrength: 1.1, DitherStrengthSet: true},
		{DitherStrength: math.NaN(), DitherStrengthSet: true},
		{PixelSize: -1, PixelSizeSet: true},
		{AlphaCut: -0.1, AlphaCutSet: true},
		{AlphaCut: 1.5, AlphaCutSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := PosterTex(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := PosterTexFile("", filepath.Join(dir, "out.png"), TexPosterOptions{}); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := PosterTexFile(inPath, "", TexPosterOptions{}); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := PosterTexFile(inPath, filepath.Join(dir, "out.jpg"), TexPosterOptions{}); err == nil {
		t.Fatalf("expected error for non-png outPath")
	}
}
