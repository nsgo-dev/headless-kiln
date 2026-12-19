package mediatexpixelscale

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexPatternTypesAndParsing(t *testing.T) {
	types := ListTexPatternTypes()
	if len(types) != 8 {
		t.Fatalf("expected 8 pattern types, got %d: %v", len(types), types)
	}
	for _, name := range types {
		parsed, err := ParseTexPatternType("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexPatternType(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexPatternType(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexPatternType("checkerboard"); err == nil {
		t.Fatalf("expected error for unknown pattern type")
	}
}

func TestTexPatternAllPatternsAndSeamlessness(t *testing.T) {
	for _, name := range ListTexPatternTypes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexPatternOptions()
			opts.Type = TexPatternType(name)
			opts.Width = 128
			opts.Height = 128
			opts.Scale = 4
			opts.Grout = 0.08

			albedo, height, report, err := GenerateTexPattern(opts)
			if err != nil {
				t.Fatalf("GenerateTexPattern(%s) failed: %v", name, err)
			}
			if albedo.Bounds().Dx() != 128 || albedo.Bounds().Dy() != 128 {
				t.Fatalf("unexpected albedo size: %v", albedo.Bounds())
			}
			if height.Bounds().Dx() != 128 || height.Bounds().Dy() != 128 {
				t.Fatalf("unexpected height size: %v", height.Bounds())
			}
			if report.Type != name || report.Width != 128 || report.Height != 128 || report.Scale != 4 {
				t.Fatalf("unexpected report: %+v", report)
			}

			// Verify strict mathematical 2D toroidal periodicity for both geometry and wrapped cell IDs.
			aa := float64(opts.Scale) / float64(opts.Width)
			for _, u := range []float64{0.003, 0.17, 0.49, 0.83, 0.997} {
				for _, v := range []float64{0.004, 0.23, 0.51, 0.79, 0.996} {
					s0 := tpatEval(opts.Type, u, v, opts.Scale, opts.Grout, aa)
					su := tpatEval(opts.Type, u+1.0, v, opts.Scale, opts.Grout, aa)
					sv := tpatEval(opts.Type, u, v+1.0, opts.Scale, opts.Grout, aa)
					if math.Abs(s0.mask-su.mask) > 1e-9 || math.Abs(s0.height-su.height) > 1e-9 ||
						math.Abs(s0.colorMix-su.colorMix) > 1e-9 || s0.cellX != su.cellX || s0.cellY != su.cellY {
						t.Fatalf("%s horizontal periodicity mismatch at (%.3f,%.3f): %+v vs %+v", name, u, v, s0, su)
					}
					if math.Abs(s0.mask-sv.mask) > 1e-9 || math.Abs(s0.height-sv.height) > 1e-9 ||
						math.Abs(s0.colorMix-sv.colorMix) > 1e-9 || s0.cellX != sv.cellX || s0.cellY != sv.cellY {
						t.Fatalf("%s vertical periodicity mismatch at (%.3f,%.3f): %+v vs %+v", name, u, v, s0, sv)
					}
				}
			}

			// Verify border seam MAE is small (wrapping smoothly across x=0/W-1 and y=0/H-1).
			if report.HorizSeamMAE > 0.12 || report.VertSeamMAE > 0.12 {
				t.Fatalf("%s seam MAE too large: horiz=%.4f vert=%.4f", name, report.HorizSeamMAE, report.VertSeamMAE)
			}

			// Verify heightmap is strict grayscale with opaque alpha and non-trivial dynamic range.
			minH, maxH := uint8(255), uint8(0)
			for i := 0; i < len(height.Pix); i += 4 {
				r, g, b, a := height.Pix[i], height.Pix[i+1], height.Pix[i+2], height.Pix[i+3]
				if r != g || g != b || a != 255 {
					t.Fatalf("%s height pixel not grayscale RGBA(%d,%d,%d,%d)", name, r, g, b, a)
				}
				if r < minH {
					minH = r
				}
				if r > maxH {
					maxH = r
				}
			}
			if maxH-minH < 120 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", name, minH, maxH)
			}
		})
	}
}

func TestTexPatternCustomColorsAndVariation(t *testing.T) {
	baseOpts := DefaultTexPatternOptions()
	baseOpts.Type = TexPatternBrick
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Scale = 2
	baseOpts.Grout = 0.1
	baseOpts.ColorA = "#ff0000"
	baseOpts.ColorB = "#00ff00"
	baseOpts.GroutColor = "#0000ff"
	baseOpts.Variation = 0.0

	baseImg, _, _, err := GenerateTexPattern(baseOpts)
	if err != nil {
		t.Fatalf("GenerateTexPattern base failed: %v", err)
	}

	var sawRed, sawGreen, sawBlue bool
	for i := 0; i < len(baseImg.Pix); i += 4 {
		r, g, b := baseImg.Pix[i], baseImg.Pix[i+1], baseImg.Pix[i+2]
		if r > 220 && g < 30 && b < 30 {
			sawRed = true
		}
		if g > 220 && r < 30 && b < 30 {
			sawGreen = true
		}
		if b > 220 && r < 30 && g < 30 {
			sawBlue = true
		}
	}
	if !sawRed || !sawGreen || !sawBlue {
		t.Fatalf("expected custom ColorA, ColorB, and GroutColor pixels (red=%v green=%v blue=%v)", sawRed, sawGreen, sawBlue)
	}

	varOpts := baseOpts
	varOpts.ColorA = "#808080"
	varOpts.ColorB = "#808080"
	varOpts.Variation = 0.25
	varOpts.Seed = 7

	varImg1, _, _, err := GenerateTexPattern(varOpts)
	if err != nil {
		t.Fatalf("GenerateTexPattern variation seed 7 failed: %v", err)
	}
	varOpts.Seed = 99
	varImg2, _, _, err := GenerateTexPattern(varOpts)
	if err != nil {
		t.Fatalf("GenerateTexPattern variation seed 99 failed: %v", err)
	}
	if bytes.Equal(varImg1.Pix, varImg2.Pix) {
		t.Fatalf("expected different seeds with variation > 0 to produce different pixels")
	}
}

func TestTexPatternZeroGrout(t *testing.T) {
	opts := DefaultTexPatternOptions()
	opts.Type = TexPatternDiamond
	opts.Width = 64
	opts.Height = 64
	opts.Scale = 2
	opts.Grout = 0.0
	opts.ColorA = "#ffffff"
	opts.ColorB = "#cccccc"
	opts.GroutColor = "#000000"

	img, _, report, err := GenerateTexPattern(opts)
	if err != nil {
		t.Fatalf("GenerateTexPattern grout=0 failed: %v", err)
	}
	if report.Grout != 0.0 {
		t.Fatalf("expected report.Grout == 0, got %v", report.Grout)
	}
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] < 180 {
			t.Fatalf("unexpected dark grout pixel with grout=0: R=%d", img.Pix[i])
		}
	}
}

func TestTexPatternDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexPatternOptions()
	opts.Type = TexPatternHex
	opts.Width = 96
	opts.Height = 96
	opts.Scale = 3
	opts.Grout = 0.08
	opts.Variation = 0.15
	opts.Seed = 42

	a1, h1, _, err := GenerateTexPattern(opts)
	if err != nil {
		t.Fatalf("GenerateTexPattern run 1 failed: %v", err)
	}
	a2, h2, _, err := GenerateTexPattern(opts)
	if err != nil {
		t.Fatalf("GenerateTexPattern run 2 failed: %v", err)
	}
	if !bytes.Equal(a1.Pix, a2.Pix) {
		t.Fatalf("albedo output is not byte-deterministic")
	}
	if !bytes.Equal(h1.Pix, h2.Pix) {
		t.Fatalf("heightmap output is not byte-deterministic")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "pattern.png")
	heightPath := filepath.Join(dir, "sub", "pattern_height.png")

	rep, err := GenerateTexPatternFile(outPath, heightPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexPatternFile failed: %v", err)
	}
	if rep.Output != outPath || rep.HeightOut != heightPath {
		t.Fatalf("unexpected report paths: %+v", rep)
	}

	for _, p := range []string{outPath, heightPath} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		decoded, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 96 {
			t.Fatalf("decoded %s size mismatch: %v", p, decoded.Bounds())
		}
	}
}

func TestTexPatternValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexPatternOptions)
	}{
		{"bad type", func(o *TexPatternOptions) { o.Type = "spiral" }},
		{"width too small", func(o *TexPatternOptions) { o.Width = 8 }},
		{"width too large", func(o *TexPatternOptions) { o.Width = 4096 }},
		{"height too small", func(o *TexPatternOptions) { o.Height = 8 }},
		{"scale too small", func(o *TexPatternOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexPatternOptions) { o.Scale = 64 }},
		{"grout negative", func(o *TexPatternOptions) { o.Grout = -0.05 }},
		{"grout too large", func(o *TexPatternOptions) { o.Grout = 0.5 }},
		{"variation negative", func(o *TexPatternOptions) { o.Variation = -0.1 }},
		{"variation too large", func(o *TexPatternOptions) { o.Variation = 0.8 }},
		{"bad color-a", func(o *TexPatternOptions) { o.ColorA = "not-a-color" }},
		{"bad color-b", func(o *TexPatternOptions) { o.ColorB = "#12345" }},
		{"bad grout-color", func(o *TexPatternOptions) { o.GroutColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexPatternOptions()
			tc.mod(&opts)
			if _, _, _, err := GenerateTexPattern(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexPatternFile("", "", DefaultTexPatternOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
