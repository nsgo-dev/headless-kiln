package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tgrmMeanHalf(img *image.NRGBA, y0, y1 int) float64 {
	w := img.Bounds().Dx()
	var sum float64
	count := 0
	for y := y0; y < y1; y++ {
		for x := range w {
			sum += float64(img.NRGBAAt(x, y).R) / 255.0
			count++
		}
	}
	if count == 0 {
		return 0
	}
	return sum / float64(count)
}

func TestTexGrimeStandaloneStylesAndDirectionalBias(t *testing.T) {
	styles := []string{"streaks", "ground", "splatter", "soot"}

	for _, style := range styles {
		t.Run(style, func(t *testing.T) {
			opts := DefaultTexGrimeOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Style = style
			opts.Amount = 0.55
			opts.Seed = 7

			img, rep, err := TexGrime(nil, opts)
			if err != nil {
				t.Fatalf("TexGrime(%s): %v", style, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Width != 96 || rep.Height != 96 || rep.Style != style || rep.Seed != 7 || rep.Composited {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanMask <= 0.02 || rep.MeanMask >= 0.98 {
				t.Fatalf("expected non-degenerate MeanMask for %s, got %f", style, rep.MeanMask)
			}
			if rep.GrimeFraction <= 0.0 || rep.GrimeFraction >= 1.0 {
				t.Fatalf("expected partial GrimeFraction for %s, got %f", style, rep.GrimeFraction)
			}

			// Standalone mode outputs pure grayscale mask with opaque alpha.
			for y := range 96 {
				for x := range 96 {
					c := img.NRGBAAt(x, y)
					if c.R != c.G || c.G != c.B || c.A != 255 {
						t.Fatalf("style %s pixel (%d,%d) not grayscale mask: %+v", style, x, y, c)
					}
				}
			}

			topMean := tgrmMeanHalf(img, 0, 48)
			botMean := tgrmMeanHalf(img, 48, 96)
			switch style {
			case "ground":
				if botMean <= topMean {
					t.Fatalf("ground: expected bottom half mean (%f) > top half mean (%f)", botMean, topMean)
				}
			case "soot":
				if topMean <= botMean {
					t.Fatalf("soot: expected top half mean (%f) > bottom half mean (%f)", topMean, botMean)
				}
			}

			// Higher Amount must strictly increase MeanMask.
			lowOpts := opts
			lowOpts.Amount = 0.25
			_, lowRep, err := TexGrime(nil, lowOpts)
			if err != nil {
				t.Fatalf("low amount: %v", err)
			}
			highOpts := opts
			highOpts.Amount = 0.85
			_, highRep, err := TexGrime(nil, highOpts)
			if err != nil {
				t.Fatalf("high amount: %v", err)
			}
			if !(lowRep.MeanMask < rep.MeanMask && rep.MeanMask < highRep.MeanMask) {
				t.Fatalf("style %s: expected MeanMask to increase with Amount: low=%f mid=%f high=%f",
					style, lowRep.MeanMask, rep.MeanMask, highRep.MeanMask)
			}
		})
	}
}

func TestTexGrimeCompositedAndMaskOnly(t *testing.T) {
	base := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 0
			}
			base.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: a})
		}
	}

	opts := DefaultTexGrimeOptions()
	opts.Style = "streaks"
	opts.Amount = 0.65
	opts.Color = "#3a3228"
	opts.Seed = 3

	comp, rep, err := TexGrime(base, opts)
	if err != nil {
		t.Fatalf("TexGrime composited: %v", err)
	}
	if !rep.Composited || rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected composited report: %+v", rep)
	}

	darkened := 0
	tinted := 0
	for y := range 64 {
		for x := range 64 {
			sc := base.NRGBAAt(x, y)
			dc := comp.NRGBAAt(x, y)
			if dc.A != sc.A {
				t.Fatalf("alpha mismatch at (%d,%d): got %d want %d", x, y, dc.A, sc.A)
			}
			if sc.A == 0 {
				if dc != sc {
					t.Fatalf("transparent pixel modified at (%d,%d): got %+v want %+v", x, y, dc, sc)
				}
				continue
			}
			if dc.R < 250 && dc.G < 250 && dc.B < 250 {
				darkened++
				// #3a3228 has R > G > B, so darkened white pixels should inherit R >= G >= B.
				if dc.R >= dc.G && dc.G >= dc.B && dc.R > dc.B {
					tinted++
				}
			}
		}
	}
	if darkened == 0 || tinted == 0 {
		t.Fatalf("expected composited white image to be darkened and tinted toward #3a3228 (darkened=%d tinted=%d)", darkened, tinted)
	}

	// MaskOnly=true with base image outputs pure grayscale mask matching base dimensions.
	maskOpts := opts
	maskOpts.MaskOnly = true
	maskImg, maskRep, err := TexGrime(base, maskOpts)
	if err != nil {
		t.Fatalf("TexGrime MaskOnly: %v", err)
	}
	if maskRep.Composited || maskRep.Width != 64 || maskRep.Height != 64 {
		t.Fatalf("unexpected maskOnly report: %+v", maskRep)
	}
	for y := range 64 {
		for x := range 64 {
			c := maskImg.NRGBAAt(x, y)
			if c.R != c.G || c.G != c.B || c.A != 255 {
				t.Fatalf("maskOnly pixel (%d,%d) not grayscale mask: %+v", x, y, c)
			}
		}
	}
}

func TestTexGrimeDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexGrimeOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = "splatter"
	opts.Amount = 0.6
	opts.Seed = 42

	a, repA, err := TexGrime(nil, opts)
	if err != nil {
		t.Fatalf("first TexGrime: %v", err)
	}
	b, repB, err := TexGrime(nil, opts)
	if err != nil {
		t.Fatalf("second TexGrime: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("expected deterministic output for identical seed")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	c, _, err := TexGrime(nil, optsDiff)
	if err != nil {
		t.Fatalf("diff seed TexGrime: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("expected different seed to produce different grime mask")
	}

	// File round-trip: standalone and composited.
	dir := t.TempDir()
	maskPath := filepath.Join(dir, "mask.png")
	repMask, err := TexGrimeFile("", maskPath, opts)
	if err != nil {
		t.Fatalf("TexGrimeFile standalone: %v", err)
	}
	if repMask.Output != maskPath || repMask.Input != "" || repMask.Composited {
		t.Fatalf("unexpected standalone file report: %+v", repMask)
	}

	inPath := filepath.Join(dir, "albedo.png")
	base := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for i := 0; i < len(base.Pix); i += 4 {
		base.Pix[i+0] = 220
		base.Pix[i+1] = 220
		base.Pix[i+2] = 220
		base.Pix[i+3] = 255
	}
	if err := mediaexr.WritePNG(inPath, base); err != nil {
		t.Fatalf("WritePNG base: %v", err)
	}

	compPath := filepath.Join(dir, "out", "composited.png")
	repComp, err := TexGrimeFile(inPath, compPath, opts)
	if err != nil {
		t.Fatalf("TexGrimeFile composited: %v", err)
	}
	if repComp.Input != inPath || repComp.Output != compPath || !repComp.Composited || repComp.Width != 32 || repComp.Height != 32 {
		t.Fatalf("unexpected composited file report: %+v", repComp)
	}
}

func TestTexGrimeInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexGrimeOptions)
	}{
		{"unknown style", func(o *TexGrimeOptions) { o.Style = "lava" }},
		{"zero width", func(o *TexGrimeOptions) { o.Width = 0 }},
		{"negative height", func(o *TexGrimeOptions) { o.Height = -4 }},
		{"oversized width", func(o *TexGrimeOptions) { o.Width = 5000 }},
		{"negative amount", func(o *TexGrimeOptions) { o.Amount = -0.1 }},
		{"amount > 1", func(o *TexGrimeOptions) { o.Amount = 1.2 }},
		{"amount NaN", func(o *TexGrimeOptions) { o.Amount = math.NaN() }},
		{"zero scale", func(o *TexGrimeOptions) { o.Scale = 0 }},
		{"negative scale", func(o *TexGrimeOptions) { o.Scale = -2 }},
		{"negative streak-length", func(o *TexGrimeOptions) { o.StreakLength = -0.1 }},
		{"streak-length > 1", func(o *TexGrimeOptions) { o.StreakLength = 1.5 }},
		{"invalid color short", func(o *TexGrimeOptions) { o.Color = "#fff" }},
		{"invalid color chars", func(o *TexGrimeOptions) { o.Color = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexGrimeOptions()
			tc.mod(&opts)
			if _, _, err := TexGrime(nil, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := TexGrimeFile("", "", DefaultTexGrimeOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexGrimeFile("/nonexistent/texgrime-input.png", filepath.Join(t.TempDir(), "out.png"), DefaultTexGrimeOptions()); err == nil {
		t.Fatalf("expected error for missing inPath")
	}
}
