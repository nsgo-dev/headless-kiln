package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tqntTestGradient24Bit(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			g := uint8(math.Round(float64(y) / float64(h-1) * 255.0))
			b := uint8(math.Round(float64((x*3+y*5)%(w+h)) / float64(w+h-1) * 255.0))
			a := uint8(50 + ((x+y)*7)%206)
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func TestTexQuantParseAndList(t *testing.T) {
	palettes := ListTexQuantPalettes()
	if len(palettes) != 7 {
		t.Fatalf("expected 7 palettes, got %d: %v", len(palettes), palettes)
	}
	for _, p := range palettes {
		got, err := ParseTexQuantPalette(string(p))
		if err != nil || got != p {
			t.Fatalf("ParseTexQuantPalette(%q) = (%q, %v)", p, got, err)
		}
	}
	if _, err := ParseTexQuantPalette("snes"); err == nil {
		t.Fatalf("expected error for unknown palette")
	}

	dithers := ListTexQuantDithers()
	if len(dithers) != 4 {
		t.Fatalf("expected 4 dither modes, got %d: %v", len(dithers), dithers)
	}
	for _, d := range dithers {
		got, err := ParseTexQuantDither(string(d))
		if err != nil || got != d {
			t.Fatalf("ParseTexQuantDither(%q) = (%q, %v)", d, got, err)
		}
	}
	if _, err := ParseTexQuantDither("atkinson"); err == nil {
		t.Fatalf("expected error for unknown dither")
	}
}

func TestTexQuantMedianCut8Colors(t *testing.T) {
	src := tqntTestGradient24Bit(48, 48)
	opts := DefaultTexQuantOptions()
	opts.Palette = TexQuantPaletteMedianCut
	opts.Colors = 8
	opts.Dither = TexQuantDitherBayer4

	out, rep, err := QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatalf("QuantizeTextureImage median-cut: %v", err)
	}
	if rep.Width != 48 || rep.Height != 48 {
		t.Fatalf("unexpected dimensions %dx%d", rep.Width, rep.Height)
	}
	if rep.UniqueColorsBefore <= 8 {
		t.Fatalf("expected rich gradient input, got %d unique colors", rep.UniqueColorsBefore)
	}
	if rep.UniqueColorsAfter > 8 || rep.UniqueColorsAfter < 2 {
		t.Fatalf("expected 2..8 unique colors after median-cut, got %d", rep.UniqueColorsAfter)
	}
	if len(rep.PaletteHex) > 8 || len(rep.PaletteHex) == 0 {
		t.Fatalf("unexpected paletteHex count: %d", len(rep.PaletteHex))
	}
	if got := tqntCountUniqueRGB(out); got != rep.UniqueColorsAfter {
		t.Fatalf("report uniqueColorsAfter=%d != actual=%d", rep.UniqueColorsAfter, got)
	}
}

func TestTexQuantPresetPalettes(t *testing.T) {
	src := tqntTestGradient24Bit(40, 40)

	cases := []struct {
		palette  TexQuantPalette
		maxCount int
	}{
		{TexQuantPaletteGameBoy, 4},
		{TexQuantPalettePico8, 16},
		{TexQuantPaletteNES, 16},
		{TexQuantPaletteCGA, 4},
		{TexQuantPaletteC64, 16},
	}

	for _, tc := range cases {
		t.Run(string(tc.palette), func(t *testing.T) {
			opts := DefaultTexQuantOptions()
			opts.Palette = tc.palette
			opts.Dither = TexQuantDitherBayer4

			out, rep, err := QuantizeTextureImage(src, opts)
			if err != nil {
				t.Fatalf("QuantizeTextureImage(%s): %v", tc.palette, err)
			}
			if rep.UniqueColorsAfter > tc.maxCount {
				t.Fatalf("%s: got %d unique colors, want <= %d", tc.palette, rep.UniqueColorsAfter, tc.maxCount)
			}

			allowed := make(map[tqntRGB]bool, len(tqntPresetPalettes[tc.palette]))
			for _, c := range tqntPresetPalettes[tc.palette] {
				allowed[c] = true
			}
			for y := range 40 {
				for x := range 40 {
					c := out.NRGBAAt(x, y)
					rgb := tqntRGB{c.R, c.G, c.B}
					if !allowed[rgb] {
						t.Fatalf("%s: pixel (%d,%d) = %v not in preset palette", tc.palette, x, y, rgb)
					}
				}
			}
		})
	}
}

func TestTexQuantPS15BitGrid(t *testing.T) {
	src := tqntTestGradient24Bit(48, 32)
	opts := DefaultTexQuantOptions()
	opts.Palette = TexQuantPalettePS15Bit
	opts.Dither = TexQuantDitherBayer4

	out, rep, err := QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatalf("QuantizeTextureImage ps1-5bit: %v", err)
	}
	if rep.Palette != string(TexQuantPalettePS15Bit) {
		t.Fatalf("unexpected palette in report: %q", rep.Palette)
	}
	for y := range 32 {
		for x := range 48 {
			c := out.NRGBAAt(x, y)
			if tqntExpand5Bit(int(c.R>>3)) != c.R ||
				tqntExpand5Bit(int(c.G>>3)) != c.G ||
				tqntExpand5Bit(int(c.B>>3)) != c.B {
				t.Fatalf("pixel (%d,%d) RGB=(%d,%d,%d) not aligned to 5-bit grid", x, y, c.R, c.G, c.B)
			}
		}
	}
}

func TestTexQuantDitherModesDistinctAndDeterministic(t *testing.T) {
	src := tqntTestGradient24Bit(48, 48)
	modes := ListTexQuantDithers()
	outputs := make(map[TexQuantDither][]byte, len(modes))

	for _, mode := range modes {
		opts := DefaultTexQuantOptions()
		opts.Palette = TexQuantPaletteGameBoy
		opts.Dither = mode
		opts.Strength = 1.0

		out1, rep1, err := QuantizeTextureImage(src, opts)
		if err != nil {
			t.Fatalf("dither %s run1: %v", mode, err)
		}
		out2, rep2, err := QuantizeTextureImage(src, opts)
		if err != nil {
			t.Fatalf("dither %s run2: %v", mode, err)
		}
		if !bytes.Equal(out1.Pix, out2.Pix) {
			t.Fatalf("dither %s not byte-deterministic", mode)
		}
		if !reflect.DeepEqual(rep1, rep2) {
			t.Fatalf("dither %s report not deterministic: %+v vs %+v", mode, rep1, rep2)
		}
		outputs[mode] = append([]byte(nil), out1.Pix...)
	}

	for i := range modes {
		for j := i + 1; j < len(modes); j++ {
			if bytes.Equal(outputs[modes[i]], outputs[modes[j]]) {
				t.Fatalf("expected dither modes %s and %s to produce distinct outputs", modes[i], modes[j])
			}
		}
	}
}

func TestTexQuantAlphaPreservation(t *testing.T) {
	src := tqntTestGradient24Bit(24, 24)

	// Default preserves alpha.
	outPreserve, _, err := QuantizeTextureImage(src, TexQuantOptions{})
	if err != nil {
		t.Fatalf("QuantizeTextureImage default: %v", err)
	}
	for y := range 24 {
		for x := range 24 {
			wantA := src.NRGBAAt(x, y).A
			gotA := outPreserve.NRGBAAt(x, y).A
			if gotA != wantA {
				t.Fatalf("preserveAlpha=true: (%d,%d) alpha=%d, want %d", x, y, gotA, wantA)
			}
		}
	}

	// Explicit PreserveAlpha: false sets alpha to 255.
	opts := DefaultTexQuantOptions()
	opts.PreserveAlpha = false
	outOpaque, _, err := QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatalf("QuantizeTextureImage opaque: %v", err)
	}
	for y := range 24 {
		for x := range 24 {
			if gotA := outOpaque.NRGBAAt(x, y).A; gotA != 255 {
				t.Fatalf("preserveAlpha=false: (%d,%d) alpha=%d, want 255", x, y, gotA)
			}
		}
	}
}

func TestTexQuantFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	src := tqntTestGradient24Bit(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	// PNG round-trip.
	outPNG := filepath.Join(dir, "out.png")
	opts := DefaultTexQuantOptions()
	opts.Palette = TexQuantPalettePico8
	opts.Dither = TexQuantDitherFloyd
	repPNG, err := QuantizeTextureFile(inPath, outPNG, opts)
	if err != nil {
		t.Fatalf("QuantizeTextureFile PNG: %v", err)
	}
	if repPNG.Input != inPath || repPNG.Output != outPNG || repPNG.UniqueColorsAfter > 16 {
		t.Fatalf("unexpected PNG report: %+v", repPNG)
	}
	f, err := os.Open(outPNG)
	if err != nil {
		t.Fatalf("open outPNG: %v", err)
	}
	decodedPNG, _, err := image.Decode(f)
	f.Close()
	if err != nil {
		t.Fatalf("decode outPNG: %v", err)
	}
	if decodedPNG.Bounds().Dx() != 32 || decodedPNG.Bounds().Dy() != 32 {
		t.Fatalf("unexpected decoded PNG bounds: %v", decodedPNG.Bounds())
	}

	// JPEG round-trip.
	outJPG := filepath.Join(dir, "out.jpg")
	repJPG, err := QuantizeTextureFile(inPath, outJPG, opts)
	if err != nil {
		t.Fatalf("QuantizeTextureFile JPEG: %v", err)
	}
	if repJPG.Output != outJPG {
		t.Fatalf("unexpected JPEG report: %+v", repJPG)
	}
	fj, err := os.Open(outJPG)
	if err != nil {
		t.Fatalf("open outJPG: %v", err)
	}
	decodedJPG, fmtName, err := image.Decode(fj)
	fj.Close()
	if err != nil {
		t.Fatalf("decode outJPG: %v", err)
	}
	if fmtName != "jpeg" || decodedJPG.Bounds().Dx() != 32 || decodedJPG.Bounds().Dy() != 32 {
		t.Fatalf("unexpected decoded JPEG: fmt=%s bounds=%v", fmtName, decodedJPG.Bounds())
	}
}

func TestTexQuantValidationErrors(t *testing.T) {
	src := tqntTestGradient24Bit(8, 8)
	if _, _, err := QuantizeTextureImage(nil, TexQuantOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := QuantizeTextureImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), TexQuantOptions{}); err == nil {
		t.Fatalf("expected error for empty image")
	}
	if _, _, err := QuantizeTextureImage(src, TexQuantOptions{Colors: 1}); err == nil {
		t.Fatalf("expected error for colors=1")
	}
	if _, _, err := QuantizeTextureImage(src, TexQuantOptions{Colors: 300}); err == nil {
		t.Fatalf("expected error for colors=300")
	}
	if _, _, err := QuantizeTextureImage(src, TexQuantOptions{Strength: 1.5, StrengthSet: true}); err == nil {
		t.Fatalf("expected error for strength=1.5")
	}
	if _, _, err := QuantizeTextureImage(src, TexQuantOptions{Palette: "bad"}); err == nil {
		t.Fatalf("expected error for bad palette")
	}
	if _, _, err := QuantizeTextureImage(src, TexQuantOptions{Dither: "bad"}); err == nil {
		t.Fatalf("expected error for bad dither")
	}
	if _, err := QuantizeTextureFile("in.png", "out.bmp", TexQuantOptions{}); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}
