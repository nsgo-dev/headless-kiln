package mediatrimsheet

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func twthMakeTestPanel(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Leave a 2px transparent border at top-left corner to verify alpha preservation.
			if x < 2 && y < 2 {
				img.SetNRGBA(x, y, color.NRGBA{R: 10, G: 20, B: 30, A: 0})
				continue
			}
			// Panel with darker bevel seam in the middle.
			v := uint8(115)
			if x == w/2 || y == h/2 {
				v = 55
			} else if x == w/2+1 || y == h/2+1 {
				v = 165
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func TestTexWeatherModesAndParse(t *testing.T) {
	modes := TexWeatherModes()
	if len(modes) != 5 {
		t.Fatalf("expected 5 modes, got %d", len(modes))
	}
	for _, m := range modes {
		got, err := ParseTexWeatherMode(" " + string(m) + " ")
		if err != nil || got != m {
			t.Fatalf("ParseTexWeatherMode(%q) = %q, %v", m, got, err)
		}
	}
	if _, err := ParseTexWeatherMode("lava"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexWeatherAllModesDistinctAndRealistic(t *testing.T) {
	src := twthMakeTestPanel(64, 64)
	modes := TexWeatherModes()
	outputs := make(map[TexWeatherMode]*image.NRGBA, len(modes))

	for _, mode := range modes {
		opts := DefaultTexWeatherOptions()
		opts.Mode = mode
		opts.Amount = 0.65
		opts.Scale = 1.0
		opts.Seed = 7
		opts.Tileable = true

		out, rep, err := ApplyTexWeather(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if rep.Width != 64 || rep.Height != 64 || rep.Mode != string(mode) || rep.Seed != 7 || !rep.Tileable {
			t.Fatalf("mode %s: unexpected report %+v", mode, rep)
		}
		if rep.Coverage <= 0 {
			t.Fatalf("mode %s: expected positive coverage, got %v", mode, rep.Coverage)
		}

		// Verify alpha preservation and transparent pixels untouched.
		var sumR, sumG, sumB, sumInLuma, sumOutLuma float64
		var changed int
		for y := range 64 {
			for x := range 64 {
				sc := src.NRGBAAt(x, y)
				dc := out.NRGBAAt(x, y)
				if dc.A != sc.A {
					t.Fatalf("mode %s: alpha mismatch at (%d,%d): got %d want %d", mode, x, y, dc.A, sc.A)
				}
				if sc.A == 0 {
					if dc != sc {
						t.Fatalf("mode %s: transparent pixel modified at (%d,%d): got %+v want %+v", mode, x, y, dc, sc)
					}
					continue
				}
				inL := 0.2126*float64(sc.R) + 0.7152*float64(sc.G) + 0.0722*float64(sc.B)
				outL := 0.2126*float64(dc.R) + 0.7152*float64(dc.G) + 0.0722*float64(dc.B)
				sumInLuma += inL
				sumOutLuma += outL
				if twthAbsDiffU8(dc.R, sc.R) >= 4 || twthAbsDiffU8(dc.G, sc.G) >= 4 || twthAbsDiffU8(dc.B, sc.B) >= 4 {
					sumR += float64(dc.R)
					sumG += float64(dc.G)
					sumB += float64(dc.B)
					changed++
				}
			}
		}
		if changed == 0 {
			t.Fatalf("mode %s: expected changed pixels", mode)
		}

		switch mode {
		case TexWeatherRust:
			if !(sumR > sumG && sumG > sumB) {
				t.Fatalf("rust: expected warm orange-brown shift (R>G>B), got R=%.1f G=%.1f B=%.1f", sumR, sumG, sumB)
			}
		case TexWeatherMoss:
			if !(sumG > sumR && sumG > sumB) {
				t.Fatalf("moss: expected green-olive shift (G>R && G>B), got R=%.1f G=%.1f B=%.1f", sumR, sumG, sumB)
			}
		case TexWeatherGrime:
			if !(sumOutLuma < sumInLuma) {
				t.Fatalf("grime: expected darkening, got out=%.1f >= in=%.1f", sumOutLuma, sumInLuma)
			}
		case TexWeatherDust:
			if !(sumOutLuma > sumInLuma) {
				t.Fatalf("dust: expected lightening, got out=%.1f <= in=%.1f", sumOutLuma, sumInLuma)
			}
		case TexWeatherScratches:
			if !(sumOutLuma > sumInLuma) {
				t.Fatalf("scratches: expected lighter bare-substrate scratches, got out=%.1f <= in=%.1f", sumOutLuma, sumInLuma)
			}
		}

		outputs[mode] = out
	}

	// Ensure every pair of modes produces distinct pixel output.
	for i := 0; i < len(modes); i++ {
		for j := i + 1; j < len(modes); j++ {
			if bytes.Equal(outputs[modes[i]].Pix, outputs[modes[j]].Pix) {
				t.Fatalf("modes %s and %s produced identical outputs", modes[i], modes[j])
			}
		}
	}
}

func TestTexWeatherDeterminismAndSeed(t *testing.T) {
	src := twthMakeTestPanel(48, 48)
	opts := DefaultTexWeatherOptions()
	opts.Mode = TexWeatherRust
	opts.Amount = 0.55
	opts.Seed = 42

	out1, rep1, err := ApplyTexWeather(src, opts)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	out2, rep2, err := ApplyTexWeather(src, opts)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected bit-exact deterministic output for identical seed")
	}

	opts.Seed = 99
	out3, _, err := ApplyTexWeather(src, opts)
	if err != nil {
		t.Fatalf("different seed pass: %v", err)
	}
	if bytes.Equal(out1.Pix, out3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexWeatherAmountZeroAndMonotonic(t *testing.T) {
	src := twthMakeTestPanel(48, 48)

	zeroOpts := DefaultTexWeatherOptions()
	zeroOpts.Mode = TexWeatherMoss
	zeroOpts.Amount = 0
	outZero, repZero, err := ApplyTexWeather(src, zeroOpts)
	if err != nil {
		t.Fatalf("zero amount: %v", err)
	}
	if !bytes.Equal(outZero.Pix, src.Pix) {
		t.Fatalf("expected amount=0 to leave image unchanged")
	}
	if repZero.Coverage != 0 {
		t.Fatalf("expected coverage=0 for amount=0, got %v", repZero.Coverage)
	}

	lowOpts := DefaultTexWeatherOptions()
	lowOpts.Mode = TexWeatherMoss
	lowOpts.Amount = 0.2
	_, repLow, err := ApplyTexWeather(src, lowOpts)
	if err != nil {
		t.Fatalf("low amount: %v", err)
	}

	highOpts := DefaultTexWeatherOptions()
	highOpts.Mode = TexWeatherMoss
	highOpts.Amount = 0.85
	_, repHigh, err := ApplyTexWeather(src, highOpts)
	if err != nil {
		t.Fatalf("high amount: %v", err)
	}

	if repHigh.Coverage <= repLow.Coverage {
		t.Fatalf("expected higher amount to increase coverage: low=%v high=%v", repLow.Coverage, repHigh.Coverage)
	}
}

func TestTexWeatherTileableSeams(t *testing.T) {
	// Flat opaque texture so any seam comes purely from the weathering field.
	src := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			src.SetNRGBA(x, y, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
		}
	}

	for _, mode := range []TexWeatherMode{TexWeatherRust, TexWeatherMoss, TexWeatherGrime, TexWeatherDust} {
		opts := DefaultTexWeatherOptions()
		opts.Mode = mode
		opts.Amount = 0.6
		opts.Tileable = true

		out, _, err := ApplyTexWeather(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}

		// Compare average adjacent-pixel step inside the image vs across the wrap seam.
		var seamDiff, interiorDiff float64
		for y := range 64 {
			c0 := out.NRGBAAt(0, y)
			c1 := out.NRGBAAt(63, y)
			ci := out.NRGBAAt(31, y)
			cj := out.NRGBAAt(32, y)
			seamDiff += math.Abs(float64(c0.R)-float64(c1.R)) + math.Abs(float64(c0.G)-float64(c1.G)) + math.Abs(float64(c0.B)-float64(c1.B))
			interiorDiff += math.Abs(float64(ci.R)-float64(cj.R)) + math.Abs(float64(ci.G)-float64(cj.G)) + math.Abs(float64(ci.B)-float64(cj.B))
		}
		if seamDiff > interiorDiff*3.5+64.0 {
			t.Fatalf("mode %s: horizontal wrap seam too large (seam=%.1f interior=%.1f)", mode, seamDiff, interiorDiff)
		}
	}
}

func TestTexWeatherValidationAndFileIO(t *testing.T) {
	if _, _, err := ApplyTexWeather(nil, DefaultTexWeatherOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	src := twthMakeTestPanel(32, 32)
	badOpts := []TexWeatherOptions{
		{Mode: "invalid"},
		{Mode: TexWeatherRust, Amount: -0.1, AmountSet: true},
		{Mode: TexWeatherRust, Amount: 1.5, AmountSet: true},
		{Mode: TexWeatherRust, Amount: math.NaN(), AmountSet: true},
		{Mode: TexWeatherRust, Scale: 0, ScaleSet: true},
		{Mode: TexWeatherRust, Scale: -2.0, ScaleSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := ApplyTexWeather(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatalf("create input: %v", err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatalf("encode input: %v", err)
	}
	_ = f.Close()

	if _, err := ApplyTexWeatherFile("", filepath.Join(dir, "out.png"), DefaultTexWeatherOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := ApplyTexWeatherFile(inPath, "", DefaultTexWeatherOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := ApplyTexWeatherFile(inPath, filepath.Join(dir, "out.bmp"), DefaultTexWeatherOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}

	for _, ext := range []string{".png", ".jpg"} {
		outPath := filepath.Join(dir, "weathered"+ext)
		opts := DefaultTexWeatherOptions()
		opts.Mode = TexWeatherScratches
		opts.Amount = 0.5
		opts.Tileable = false
		rep, err := ApplyTexWeatherFile(inPath, outPath, opts)
		if err != nil {
			t.Fatalf("ApplyTexWeatherFile(%s): %v", ext, err)
		}
		if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 || rep.Tileable {
			t.Fatalf("unexpected file report: %+v", rep)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("output file %s missing: %v", outPath, err)
		}
	}
}
