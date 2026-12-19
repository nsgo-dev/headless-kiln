package mediatexsandstone

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexRadialShapesAndZeroBorder(t *testing.T) {
	shapes := ListTexRadialShapes()
	if len(shapes) != 5 {
		t.Fatalf("expected 5 shapes, got %d: %v", len(shapes), shapes)
	}

	for _, name := range shapes {
		t.Run(name, func(t *testing.T) {
			shape, err := ParseTexRadialShape(name)
			if err != nil {
				t.Fatalf("ParseTexRadialShape(%q): %v", name, err)
			}
			opts := DefaultTexRadialOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Shape = shape

			img, rep, err := GenerateTexRadial(opts)
			if err != nil {
				t.Fatalf("GenerateTexRadial(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 96 || rep.Height != 96 || rep.Shape != name || !rep.Alpha {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.BorderMaxAlpha != 0 {
				t.Fatalf("shape %s: expected BorderMaxAlpha == 0, got %v", name, rep.BorderMaxAlpha)
			}
			if rep.MeanIntensity <= 0 || rep.MeanIntensity >= 1 {
				t.Fatalf("shape %s: unexpected MeanIntensity %v", name, rep.MeanIntensity)
			}
			if rep.PeakIntensity < 0.5 {
				t.Fatalf("shape %s: expected PeakIntensity >= 0.5, got %v", name, rep.PeakIntensity)
			}

			// Verify every border pixel is strictly transparent black.
			w, h := 96, 96
			for x := range w {
				for _, y := range []int{0, h - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("shape %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
			for y := range h {
				for _, x := range []int{0, w - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("shape %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
		})
	}
}

func TestTexRadialNonSquareZeroBorder(t *testing.T) {
	opts := DefaultTexRadialOptions()
	opts.Width = 128
	opts.Height = 64
	opts.Shape = TexRadialShapeHalo
	opts.Radius = 0.85
	opts.Thickness = 0.25

	_, rep, err := GenerateTexRadial(opts)
	if err != nil {
		t.Fatalf("GenerateTexRadial: %v", err)
	}
	if rep.BorderMaxAlpha != 0 {
		t.Fatalf("expected BorderMaxAlpha == 0 on non-square image, got %v", rep.BorderMaxAlpha)
	}
}

func TestTexRadialAdditiveOpaqueBlack(t *testing.T) {
	opts := DefaultTexRadialOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Shape = TexRadialShapeGlow
	opts.Alpha = false

	img, rep, err := GenerateTexRadial(opts)
	if err != nil {
		t.Fatalf("GenerateTexRadial: %v", err)
	}
	if rep.Alpha {
		t.Fatalf("expected report.Alpha == false")
	}

	// Verify border pixels are opaque black (A == 255, RGB == 0).
	for x := range 64 {
		for _, y := range []int{0, 63} {
			c := img.NRGBAAt(x, y)
			if c.A != 255 || c.R != 0 || c.G != 0 || c.B != 0 {
				t.Fatalf("border (%d,%d) = %+v, want {0 0 0 255}", x, y, c)
			}
		}
	}
	for y := range 64 {
		for _, x := range []int{0, 63} {
			c := img.NRGBAAt(x, y)
			if c.A != 255 || c.R != 0 || c.G != 0 || c.B != 0 {
				t.Fatalf("border (%d,%d) = %+v, want {0 0 0 255}", x, y, c)
			}
		}
	}

	// Center must be bright and opaque.
	center := img.NRGBAAt(32, 32)
	if center.A != 255 || center.R < 200 || center.G < 200 || center.B < 200 {
		t.Fatalf("expected bright opaque center, got %+v", center)
	}
}

func TestTexRadialCustomColors(t *testing.T) {
	opts := DefaultTexRadialOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Shape = TexRadialShapeGlow
	opts.InnerColor = "#FF0000"
	opts.OuterColor = "#0000FF"

	img, _, err := GenerateTexRadial(opts)
	if err != nil {
		t.Fatalf("GenerateTexRadial: %v", err)
	}

	// Center should be dominated by InnerColor (red).
	center := img.NRGBAAt(32, 32)
	if center.R <= center.B || center.R < 180 {
		t.Fatalf("expected red-dominant center, got %+v", center)
	}
	// Outer skirt should be dominated by OuterColor (blue).
	skirt := img.NRGBAAt(52, 32)
	if skirt.A == 0 || skirt.B <= skirt.R {
		t.Fatalf("expected blue-dominant outer skirt, got %+v", skirt)
	}
}

func TestTexRadialNoiseAndDeterminism(t *testing.T) {
	opts := DefaultTexRadialOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Shape = TexRadialShapeVortex
	opts.Noise = 0.6
	opts.Seed = 42

	img1, rep1, err := GenerateTexRadial(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexRadial(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected identical pixels for same seed")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	img3, _, err := GenerateTexRadial(optsDiffSeed)
	if err != nil {
		t.Fatalf("diff seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seed when noise > 0")
	}

	optsNoNoise := opts
	optsNoNoise.Noise = 0.0
	img4, _, err := GenerateTexRadial(optsNoNoise)
	if err != nil {
		t.Fatalf("no noise run: %v", err)
	}
	if bytes.Equal(img1.Pix, img4.Pix) {
		t.Fatalf("expected noise > 0 to alter output")
	}
}

func TestTexRadialFileOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "radial.png")
	opts := DefaultTexRadialOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Shape = TexRadialShapeStarburst

	rep, err := GenerateTexRadialFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexRadialFile: %v", err)
	}
	if rep.Output != outPath || rep.BorderMaxAlpha != 0 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexRadialValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexRadialOptions)
	}{
		{"bad shape", func(o *TexRadialOptions) { o.Shape = "triangle" }},
		{"width too small", func(o *TexRadialOptions) { o.Width = 8 }},
		{"width too large", func(o *TexRadialOptions) { o.Width = 5000 }},
		{"height too small", func(o *TexRadialOptions) { o.Height = 4 }},
		{"height too large", func(o *TexRadialOptions) { o.Height = 8192 }},
		{"falloff too small", func(o *TexRadialOptions) { o.Falloff = 0.1 }},
		{"falloff too large", func(o *TexRadialOptions) { o.Falloff = 20.0 }},
		{"falloff NaN", func(o *TexRadialOptions) { o.Falloff = math.NaN() }},
		{"radius too small", func(o *TexRadialOptions) { o.Radius = 0.01 }},
		{"radius too large", func(o *TexRadialOptions) { o.Radius = 0.99 }},
		{"thickness too small", func(o *TexRadialOptions) { o.Thickness = 0.005 }},
		{"thickness too large", func(o *TexRadialOptions) { o.Thickness = 0.8 }},
		{"rays negative", func(o *TexRadialOptions) { o.Rays = -1 }},
		{"rays too large", func(o *TexRadialOptions) { o.Rays = 64 }},
		{"twist too low", func(o *TexRadialOptions) { o.Twist = -25.0 }},
		{"twist too high", func(o *TexRadialOptions) { o.Twist = 25.0 }},
		{"noise negative", func(o *TexRadialOptions) { o.Noise = -0.1 }},
		{"noise too high", func(o *TexRadialOptions) { o.Noise = 1.5 }},
		{"bad inner color", func(o *TexRadialOptions) { o.InnerColor = "#ZZZZZZ" }},
		{"bad outer color", func(o *TexRadialOptions) { o.OuterColor = "not-hex" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexRadialOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexRadial(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexRadialFile("", DefaultTexRadialOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
