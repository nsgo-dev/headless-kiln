package mediatexsandstone

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexRuneStylesAndZeroBorder(t *testing.T) {
	styles := ListTexRuneStyles()
	if len(styles) != 4 {
		t.Fatalf("expected 4 styles, got %d: %v", len(styles), styles)
	}

	var prevPix []byte
	for _, name := range styles {
		t.Run(name, func(t *testing.T) {
			style, err := ParseTexRuneStyle(name)
			if err != nil {
				t.Fatalf("ParseTexRuneStyle(%q): %v", name, err)
			}
			opts := DefaultTexRuneOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style

			img, rep, err := GenerateTexRune(opts)
			if err != nil {
				t.Fatalf("GenerateTexRune(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Style != name || rep.Points != DefaultTexRunePoints {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.GlyphsDrawn <= 0 {
				t.Fatalf("style %s: expected GlyphsDrawn > 0, got %d", name, rep.GlyphsDrawn)
			}
			if rep.LineCoverage <= 0.02 || rep.LineCoverage >= 0.98 {
				t.Fatalf("style %s: unexpected LineCoverage %v", name, rep.LineCoverage)
			}
			if rep.BorderMaxAlpha != 0 {
				t.Fatalf("style %s: expected BorderMaxAlpha == 0, got %v", name, rep.BorderMaxAlpha)
			}

			// Verify every border pixel is strictly transparent black.
			w, h := 128, 128
			for x := range w {
				for _, y := range []int{0, h - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("style %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
			for y := range h {
				for _, x := range []int{0, w - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("style %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}

			if prevPix != nil && bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("style %s produced identical pixels to previous style", name)
			}
			prevPix = append([]byte(nil), img.Pix...)
		})
	}
}

func TestTexRuneNonSquareAndMaxGlowZeroBorder(t *testing.T) {
	opts := DefaultTexRuneOptions()
	opts.Width = 160
	opts.Height = 96
	opts.Style = TexRuneStyleHolo
	opts.LineWidth = 8.0
	opts.Glow = 24.0

	_, rep, err := GenerateTexRune(opts)
	if err != nil {
		t.Fatalf("GenerateTexRune: %v", err)
	}
	if rep.BorderMaxAlpha != 0 {
		t.Fatalf("expected BorderMaxAlpha == 0 on non-square max-glow decal, got %v", rep.BorderMaxAlpha)
	}
}

func TestTexRuneOpaqueBackground(t *testing.T) {
	opts := DefaultTexRuneOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexRuneStyleArcane
	opts.Transparent = false
	opts.BgColor = "#102030"

	img, rep, err := GenerateTexRune(opts)
	if err != nil {
		t.Fatalf("GenerateTexRune: %v", err)
	}
	if rep.BorderMaxAlpha != 1.0 {
		t.Fatalf("expected BorderMaxAlpha == 1.0 when Transparent=false, got %v", rep.BorderMaxAlpha)
	}

	// Verify all pixels are opaque and border matches BgColor.
	for y := range 96 {
		for x := range 96 {
			c := img.NRGBAAt(x, y)
			if c.A != 255 {
				t.Fatalf("pixel (%d,%d) alpha = %d, want 255", x, y, c.A)
			}
		}
	}
	corner := img.NRGBAAt(0, 0)
	if corner.R != 0x10 || corner.G != 0x20 || corner.B != 0x30 || corner.A != 255 {
		t.Fatalf("corner = %+v, want {16 32 48 255}", corner)
	}
}

func TestTexRunePointsDistinctGeometry(t *testing.T) {
	for _, style := range []TexRuneStyle{TexRuneStyleArcane, TexRuneStyleEldritch, TexRuneStyleHolo, TexRuneStyleAlchemy} {
		t.Run(string(style), func(t *testing.T) {
			opts5 := DefaultTexRuneOptions()
			opts5.Width = 128
			opts5.Height = 128
			opts5.Style = style
			opts5.Points = 5

			opts8 := opts5
			opts8.Points = 8

			img5, rep5, err := GenerateTexRune(opts5)
			if err != nil {
				t.Fatalf("points=5: %v", err)
			}
			img8, rep8, err := GenerateTexRune(opts8)
			if err != nil {
				t.Fatalf("points=8: %v", err)
			}
			if rep5.Points != 5 || rep8.Points != 8 {
				t.Fatalf("unexpected points in reports: %d vs %d", rep5.Points, rep8.Points)
			}
			if bytes.Equal(img5.Pix, img8.Pix) {
				t.Fatalf("style %s: expected points=5 and points=8 to produce distinct geometry", style)
			}
		})
	}
}

func TestTexRuneGlowIncreasesCoverage(t *testing.T) {
	optsNoGlow := DefaultTexRuneOptions()
	optsNoGlow.Width = 128
	optsNoGlow.Height = 128
	optsNoGlow.Style = TexRuneStyleArcane
	optsNoGlow.Glow = 0.0

	optsGlow := optsNoGlow
	optsGlow.Glow = 8.0

	_, repNoGlow, err := GenerateTexRune(optsNoGlow)
	if err != nil {
		t.Fatalf("no glow: %v", err)
	}
	_, repGlow, err := GenerateTexRune(optsGlow)
	if err != nil {
		t.Fatalf("with glow: %v", err)
	}
	if repGlow.LineCoverage <= repNoGlow.LineCoverage {
		t.Fatalf("expected glow > 0 to increase coverage: noGlow=%.4f, glow=%.4f", repNoGlow.LineCoverage, repGlow.LineCoverage)
	}
}

func TestTexRuneDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexRuneOptions()
	opts.Width = 128
	opts.Height = 128
	opts.Style = TexRuneStyleEldritch
	opts.Seed = 42

	img1, rep1, err := GenerateTexRune(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexRune(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("expected identical pixels for same seed")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	optsDiff := opts
	optsDiff.Seed = 99
	img3, _, err := GenerateTexRune(optsDiff)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seed")
	}
}

func TestTexRuneFileOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "rune.png")
	opts := DefaultTexRuneOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexRuneStyleAlchemy

	rep, err := GenerateTexRuneFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexRuneFile: %v", err)
	}
	if rep.Output != outPath || rep.BorderMaxAlpha != 0 || rep.GlyphsDrawn <= 0 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexRuneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexRuneOptions)
	}{
		{"bad style", func(o *TexRuneOptions) { o.Style = "celestial" }},
		{"width too small", func(o *TexRuneOptions) { o.Width = 32 }},
		{"width too large", func(o *TexRuneOptions) { o.Width = 5000 }},
		{"height too small", func(o *TexRuneOptions) { o.Height = 16 }},
		{"height too large", func(o *TexRuneOptions) { o.Height = 8192 }},
		{"points too small", func(o *TexRuneOptions) { o.Points = 2 }},
		{"points too large", func(o *TexRuneOptions) { o.Points = 13 }},
		{"line width too small", func(o *TexRuneOptions) { o.LineWidth = 0.5 }},
		{"line width too large", func(o *TexRuneOptions) { o.LineWidth = 20.0 }},
		{"line width NaN", func(o *TexRuneOptions) { o.LineWidth = math.NaN() }},
		{"glow negative", func(o *TexRuneOptions) { o.Glow = -1.0 }},
		{"glow too large", func(o *TexRuneOptions) { o.Glow = 30.0 }},
		{"glow Inf", func(o *TexRuneOptions) { o.Glow = math.Inf(1) }},
		{"bad color", func(o *TexRuneOptions) { o.Color = "#ZZZZZZ" }},
		{"bad bg color", func(o *TexRuneOptions) { o.BgColor = "not-hex" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexRuneOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexRune(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexRuneFile("", DefaultTexRuneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
