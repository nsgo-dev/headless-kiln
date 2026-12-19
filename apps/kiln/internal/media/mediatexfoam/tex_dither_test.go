package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tdthTestGradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(w-1, 1))
			g := uint8((y * 255) / max(h-1, 1))
			b := uint8(((w - 1 - x + y) * 255) / max(w+h-2, 1))
			a := uint8(((x + y) * 255) / max(w+h-2, 1))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func tdthCountUniqueRGB(img *image.NRGBA) int {
	seen := make(map[uint32]struct{})
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			key := uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
			seen[key] = struct{}{}
		}
	}
	return len(seen)
}

func TestTexDitherMethods(t *testing.T) {
	src := tdthTestGradient(32, 24)
	methods := []string{
		TexDitherMethodFloydSteinberg,
		TexDitherMethodAtkinson,
		TexDitherMethodStucki,
		TexDitherMethodSierraLite,
		TexDitherMethodBayer4,
		TexDitherMethodBayer8,
	}

	for _, m := range methods {
		t.Run(m, func(t *testing.T) {
			opts := DefaultTexDitherOptions()
			opts.Method = m
			opts.Palette = TexDitherPaletteUniform
			opts.Levels = 4

			out, rep, err := ApplyTexDither(src, opts)
			if err != nil {
				t.Fatalf("ApplyTexDither(%s): %v", m, err)
			}
			if rep.Width != 32 || rep.Height != 24 || rep.Method != m || rep.Palette != TexDitherPaletteUniform {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.UniqueColors < 2 || rep.UniqueColors > 64 {
				t.Fatalf("unexpected unique color count %d for %s", rep.UniqueColors, m)
			}
			if got := tdthCountUniqueRGB(out); got != rep.UniqueColors {
				t.Fatalf("report uniqueColors=%d, actual=%d", rep.UniqueColors, got)
			}
			if rep.MeanError < 0 || rep.MeanError > 1 {
				t.Fatalf("unexpected meanError=%v", rep.MeanError)
			}
			// Alpha should be preserved when AlphaDither is false.
			if out.NRGBAAt(10, 10).A != src.NRGBAAt(10, 10).A {
				t.Fatalf("expected alpha %d preserved, got %d", src.NRGBAAt(10, 10).A, out.NRGBAAt(10, 10).A)
			}
		})
	}
}

func TestTexDitherPalettes(t *testing.T) {
	src := tdthTestGradient(48, 32)
	cases := []struct {
		palette   string
		levels    int
		maxColors int
	}{
		{palette: TexDitherPaletteUniform, levels: 2, maxColors: 8},
		{palette: TexDitherPalette1Bit, levels: 4, maxColors: 2},
		{palette: TexDitherPaletteGameBoy, levels: 4, maxColors: 4},
		{palette: TexDitherPalettePico8, levels: 4, maxColors: 16},
		{palette: TexDitherPaletteCGA, levels: 4, maxColors: 4},
		{palette: TexDitherPaletteC64, levels: 4, maxColors: 16},
	}

	for _, tc := range cases {
		t.Run(tc.palette, func(t *testing.T) {
			opts := DefaultTexDitherOptions()
			opts.Method = TexDitherMethodAtkinson
			opts.Palette = tc.palette
			opts.Levels = tc.levels

			out, rep, err := ApplyTexDither(src, opts)
			if err != nil {
				t.Fatalf("ApplyTexDither(%s): %v", tc.palette, err)
			}
			if rep.Palette != tc.palette {
				t.Fatalf("got palette %q, want %q", rep.Palette, tc.palette)
			}
			if rep.UniqueColors < 1 || rep.UniqueColors > tc.maxColors {
				t.Fatalf("palette %s: got %d unique colors, want 1..%d", tc.palette, rep.UniqueColors, tc.maxColors)
			}
			if actual := tdthCountUniqueRGB(out); actual != rep.UniqueColors {
				t.Fatalf("palette %s: report uniqueColors=%d, actual=%d", tc.palette, rep.UniqueColors, actual)
			}
		})
	}
}

func TestTexDitherAlphaDither(t *testing.T) {
	src := tdthTestGradient(32, 32)
	for _, method := range []string{TexDitherMethodFloydSteinberg, TexDitherMethodBayer4} {
		t.Run(method, func(t *testing.T) {
			opts := DefaultTexDitherOptions()
			opts.Method = method
			opts.Palette = TexDitherPaletteGameBoy
			opts.AlphaDither = true

			out, _, err := ApplyTexDither(src, opts)
			if err != nil {
				t.Fatalf("ApplyTexDither(%s): %v", method, err)
			}
			zeros, fulls := 0, 0
			for y := range 32 {
				for x := range 32 {
					a := out.NRGBAAt(x, y).A
					switch a {
					case 0:
						zeros++
					case 255:
						fulls++
					default:
						t.Fatalf("alpha-dither produced non-binary alpha %d at (%d,%d)", a, x, y)
					}
				}
			}
			if zeros == 0 || fulls == 0 {
				t.Fatalf("expected both 0 and 255 alpha pixels, got zeros=%d fulls=%d", zeros, fulls)
			}
		})
	}
}

func TestTexDitherDeterminismAndSerpentine(t *testing.T) {
	src := tdthTestGradient(32, 32)
	opts := TexDitherOptions{} // bare zero-value defaults

	out1, rep1, err := ApplyTexDither(src, opts)
	if err != nil {
		t.Fatalf("first ApplyTexDither: %v", err)
	}
	out2, rep2, err := ApplyTexDither(src, opts)
	if err != nil {
		t.Fatalf("second ApplyTexDither: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output; rep1=%+v rep2=%+v", rep1, rep2)
	}
	if !rep1.Serpentine || rep1.Method != TexDitherMethodFloydSteinberg || rep1.Palette != TexDitherPaletteUniform {
		t.Fatalf("unexpected default report: %+v", rep1)
	}

	nonSerpOpts := DefaultTexDitherOptions()
	nonSerpOpts.Serpentine = false
	out3, rep3, err := ApplyTexDither(src, nonSerpOpts)
	if err != nil {
		t.Fatalf("non-serpentine ApplyTexDither: %v", err)
	}
	if rep3.Serpentine {
		t.Fatalf("expected Serpentine=false in report")
	}
	if bytes.Equal(out1.Pix, out3.Pix) {
		t.Fatalf("expected serpentine and non-serpentine error diffusion to differ")
	}
}

func TestTexDitherInvalidOptions(t *testing.T) {
	src := tdthTestGradient(8, 8)

	if _, _, err := ApplyTexDither(nil, DefaultTexDitherOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ApplyTexDither(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexDitherOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		mod  func(*TexDitherOptions)
	}{
		{"bad-method", func(o *TexDitherOptions) { o.Method = "jarvis" }},
		{"bad-palette", func(o *TexDitherOptions) { o.Palette = "nes" }},
		{"levels-low", func(o *TexDitherOptions) { o.Levels = 1 }},
		{"levels-high", func(o *TexDitherOptions) { o.Levels = 65 }},
		{"strength-neg", func(o *TexDitherOptions) { o.Strength = -0.1 }},
		{"strength-high", func(o *TexDitherOptions) { o.Strength = 1.1 }},
		{"strength-nan", func(o *TexDitherOptions) { o.Strength = math.NaN() }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexDitherOptions()
			tc.mod(&opts)
			if _, _, err := ApplyTexDither(src, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func TestTexDitherFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	if err := mediaexr.WritePNG(inPath, tdthTestGradient(16, 16)); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultTexDitherOptions()
	opts.Method = TexDitherMethodAtkinson
	opts.Palette = TexDitherPalette1Bit

	rep, err := ApplyTexDitherFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexDitherFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.UniqueColors > 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, err := ApplyTexDitherFile(inPath, filepath.Join(dir, "out.jpg"), opts); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
