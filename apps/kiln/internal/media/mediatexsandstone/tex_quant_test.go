package mediatexsandstone

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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
	if len(palettes) != 12 {
		t.Fatalf("expected 12 palettes, got %d: %v", len(palettes), palettes)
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
	if len(dithers) != 8 {
		t.Fatalf("expected 8 dither modes, got %d: %v", len(dithers), dithers)
	}
	for _, d := range dithers {
		got, err := ParseTexQuantDither(string(d))
		if err != nil || got != d {
			t.Fatalf("ParseTexQuantDither(%q) = (%q, %v)", d, got, err)
		}
	}
	if _, err := ParseTexQuantDither("jarvis"); err == nil {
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

func TestTexQuantPortedPalettes(t *testing.T) {
	src := tqntTestGradient24Bit(40, 40)
	for _, pal := range []TexQuantPalette{TexQuantPaletteSweetie16, TexQuantPaletteSepia, TexQuantPalette1Bit} {
		t.Run(string(pal), func(t *testing.T) {
			opts := DefaultTexQuantOptions()
			opts.Palette = pal
			out, rep, err := QuantizeTextureImage(src, opts)
			if err != nil {
				t.Fatal(err)
			}
			allowed := map[tqntRGB]bool{}
			for _, c := range tqntPresetPalettes[pal] {
				allowed[c] = true
			}
			if len(rep.PaletteHex) != len(allowed) {
				t.Fatalf("paletteHex has %d colors, want %d", len(rep.PaletteHex), len(allowed))
			}
			for i := 0; i < len(out.Pix); i += 4 {
				if c := (tqntRGB{out.Pix[i], out.Pix[i+1], out.Pix[i+2]}); !allowed[c] {
					t.Fatalf("pixel %d = %v is not in %s", i/4, c, pal)
				}
			}
		})
	}

	t.Run("grayscale", func(t *testing.T) {
		opts := DefaultTexQuantOptions()
		opts.Palette = TexQuantPaletteGrayscale
		opts.Colors = 5
		opts.Dither = TexQuantDitherNone
		out, rep, err := QuantizeTextureImage(src, opts)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{"#000000", "#404040", "#808080", "#BFBFBF", "#FFFFFF"}
		if !reflect.DeepEqual(rep.PaletteHex, want) {
			t.Fatalf("grayscale palette = %v, want %v", rep.PaletteHex, want)
		}
		for i := 0; i < len(out.Pix); i += 4 {
			if out.Pix[i] != out.Pix[i+1] || out.Pix[i] != out.Pix[i+2] {
				t.Fatalf("pixel %d is not gray: %v", i/4, out.Pix[i:i+3])
			}
		}
	})

	t.Run("custom", func(t *testing.T) {
		img := image.NewNRGBA(image.Rect(0, 0, 3, 1))
		img.SetNRGBA(0, 0, color.NRGBA{0xff, 0x00, 0x00, 255})
		img.SetNRGBA(1, 0, color.NRGBA{0x10, 0x20, 0xf0, 255})
		img.SetNRGBA(2, 0, color.NRGBA{0xee, 0xee, 0xee, 255})
		opts := DefaultTexQuantOptions()
		opts.Palette = TexQuantPaletteCustom
		opts.CustomColors = "#FF0000, 0000ff,#ffffff"
		opts.Dither = TexQuantDitherNone
		out, rep, err := QuantizeTextureImage(img, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Palette != "custom" || !reflect.DeepEqual(rep.PaletteHex, []string{"#FF0000", "#0000FF", "#FFFFFF"}) {
			t.Fatalf("unexpected custom report: %+v", rep)
		}
		want := []color.NRGBA{{0xff, 0, 0, 255}, {0, 0, 0xff, 255}, {0xff, 0xff, 0xff, 255}}
		for x, w := range want {
			if got := out.NRGBAAt(x, 0); got != w {
				t.Fatalf("pixel %d = %v, want %v", x, got, w)
			}
		}
	})

	t.Run("levels", func(t *testing.T) {
		opts := DefaultTexQuantOptions()
		opts.Palette = TexQuantPaletteLevels
		opts.Levels = 4
		out, rep, err := QuantizeTextureImage(src, opts)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Levels != 4 || rep.UniqueColorsAfter > 64 {
			t.Fatalf("unexpected levels report: levels=%d unique=%d", rep.Levels, rep.UniqueColorsAfter)
		}
		grid := map[uint8]bool{0: true, 85: true, 170: true, 255: true}
		for i := 0; i < len(out.Pix); i += 4 {
			for c := range 3 {
				if !grid[out.Pix[i+c]] {
					t.Fatalf("pixel %d channel %d = %d is off the 4-level grid", i/4, c, out.Pix[i+c])
				}
			}
		}
	})
}

func TestTexQuantErrorDiffusionKernelsAndSerpentine(t *testing.T) {
	src := tqntTestGradient24Bit(32, 32)
	outputs := map[string][]byte{}
	for _, d := range []TexQuantDither{TexQuantDitherFloyd, TexQuantDitherAtkinson, TexQuantDitherStucki, TexQuantDitherSierraLite, TexQuantDitherBayer2} {
		for _, serp := range []bool{false, true} {
			opts := DefaultTexQuantOptions()
			opts.Palette = TexQuantPaletteLevels
			opts.Levels = 3
			opts.Dither = d
			opts.Serpentine = serp
			out1, rep, err := QuantizeTextureImage(src, opts)
			if err != nil {
				t.Fatal(err)
			}
			out2, _, _ := QuantizeTextureImage(src, opts)
			if !bytes.Equal(out1.Pix, out2.Pix) {
				t.Fatalf("%s serpentine=%v is not deterministic", d, serp)
			}
			if rep.Serpentine != serp {
				t.Fatalf("report serpentine = %v, want %v", rep.Serpentine, serp)
			}
			key := fmt.Sprintf("%s/%v", d, serp)
			for k, v := range outputs {
				if bytes.Equal(v, out1.Pix) && !(d == TexQuantDitherBayer2 && strings.HasPrefix(k, "bayer2/")) {
					t.Fatalf("%s gives the same output as %s", key, k)
				}
			}
			outputs[key] = out1.Pix
		}
	}
	// Serpentine scanning does not change the ordered dithers.
	if !bytes.Equal(outputs["bayer2/false"], outputs["bayer2/true"]) {
		t.Fatalf("serpentine changed bayer2 output")
	}
}

func TestTexQuantPixelSize(t *testing.T) {
	src := tqntTestGradient24Bit(15, 13)
	opts := DefaultTexQuantOptions()
	opts.Palette = TexQuantPaletteGameBoy
	opts.PixelSize = 4
	out, rep, err := QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Width != 15 || rep.Height != 13 || rep.PixelSize != 4 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	for by := 0; by < 13; by += 4 {
		for bx := 0; bx < 15; bx += 4 {
			ref := out.NRGBAAt(bx, by)
			for y := by; y < min(13, by+4); y++ {
				for x := bx; x < min(15, bx+4); x++ {
					if got := out.NRGBAAt(x, y); got != ref {
						t.Fatalf("block (%d,%d) is not uniform at (%d,%d): %v vs %v", bx, by, x, y, got, ref)
					}
				}
			}
		}
	}
	if _, rep1, _ := QuantizeTextureImage(src, DefaultTexQuantOptions()); rep1.PixelSize != 0 {
		t.Fatalf("pixelSize reported without -pixel-size: %d", rep1.PixelSize)
	}
}

func TestTexQuantBinaryAlphaAndThreshold(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			c := color.NRGBA{50, 180, 220, 200}
			switch {
			case y < 16 && x < 16:
				c = color.NRGBA{255, 0, 255, 0}
			case y < 16:
				c = color.NRGBA{200, 100, 50, 64}
			case x >= 16:
				c = color.NRGBA{20, 20, 20, 255}
			}
			src.SetNRGBA(x, y, c)
		}
	}
	opts := DefaultTexQuantOptions()
	opts.Colors = 4
	opts.Dither = TexQuantDitherNone
	out, rep, err := QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.NRGBAAt(20, 4).A != 64 || out.NRGBAAt(4, 20).A != 200 || !slices.Contains(rep.PaletteHex, "#C86432") {
		t.Fatalf("default: alpha not preserved or semi-transparent color missing from %v", rep.PaletteHex)
	}

	opts.BinaryAlpha = true
	opts.AlphaThreshold = 128
	out, rep, err = QuantizeTextureImage(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	if out.NRGBAAt(4, 4).A != 0 || out.NRGBAAt(20, 4).A != 0 || out.NRGBAAt(4, 20).A != 255 || out.NRGBAAt(20, 20).A != 255 {
		t.Fatalf("binary alpha did not snap at 128")
	}
	if slices.Contains(rep.PaletteHex, "#C86432") || !rep.BinaryAlpha || rep.AlphaThreshold != 128 {
		t.Fatalf("threshold 128 should drop the A=64 color from the palette: %+v", rep)
	}
}

func TestTexQuantAlphaDither(t *testing.T) {
	src := tqntTestGradient24Bit(32, 32)
	for _, d := range []TexQuantDither{TexQuantDitherFloyd, TexQuantDitherAtkinson, TexQuantDitherBayer4} {
		opts := DefaultTexQuantOptions()
		opts.Palette = TexQuantPaletteGameBoy
		opts.Dither = d
		opts.AlphaDither = true
		out, rep, err := QuantizeTextureImage(src, opts)
		if err != nil {
			t.Fatal(err)
		}
		zeros, fulls := 0, 0
		for i := 3; i < len(out.Pix); i += 4 {
			switch out.Pix[i] {
			case 0:
				zeros++
			case 255:
				fulls++
			default:
				t.Fatalf("%s: alpha dither left alpha %d", d, out.Pix[i])
			}
		}
		if zeros == 0 || fulls == 0 || !rep.AlphaDither {
			t.Fatalf("%s: expected both 0 and 255 alpha, got %d and %d", d, zeros, fulls)
		}
	}
}

func TestTexQuantPortedValidation(t *testing.T) {
	src := tqntTestGradient24Bit(8, 8)
	bad := []TexQuantOptions{
		{Palette: TexQuantPaletteLevels, Levels: 1},
		{Levels: 65},
		{PixelSize: -1},
		{AlphaThreshold: 256},
		{BinaryAlpha: true, AlphaDither: true},
		{BinaryAlpha: true, PreserveAlpha: false, PreserveAlphaSet: true},
		{Palette: TexQuantPaletteCustom},
		{Palette: TexQuantPaletteCustom, CustomColors: "#12345"},
		{Palette: TexQuantPaletteCustom, CustomColors: "#000000,,#ffffff"},
		{Palette: TexQuantPaletteGrayscale, Colors: 1},
	}
	for i, o := range bad {
		if _, _, err := QuantizeTextureImage(src, o); err == nil {
			t.Errorf("case %d: expected an error for %+v", i, o)
		}
	}
	if err := CheckTexQuantColors("#000000,#FFFFFF"); err != nil {
		t.Errorf("CheckTexQuantColors: %v", err)
	}
}
