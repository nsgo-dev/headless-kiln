package mediatexfoam

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexFireModesAndZeroBorder(t *testing.T) {
	modes := ListTexFireModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}

	for _, name := range modes {
		t.Run(name, func(t *testing.T) {
			mode, err := ParseTexFireMode(name)
			if err != nil {
				t.Fatalf("ParseTexFireMode(%q): %v", name, err)
			}
			opts := DefaultTexFireOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode

			img, rep, err := GenerateTexFire(opts)
			if err != nil {
				t.Fatalf("GenerateTexFire(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 96 || rep.Height != 96 || rep.Mode != name || rep.Palette != "fire" || !rep.Alpha {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.BorderMaxAlpha != 0 {
				t.Fatalf("mode %s: expected BorderMaxAlpha == 0, got %v", name, rep.BorderMaxAlpha)
			}
			if rep.MeanIntensity <= 0.02 || rep.MeanIntensity >= 0.95 {
				t.Fatalf("mode %s: unexpected MeanIntensity %v", name, rep.MeanIntensity)
			}
			if rep.PeakIntensity < 0.7 {
				t.Fatalf("mode %s: expected PeakIntensity >= 0.7, got %v", name, rep.PeakIntensity)
			}

			// Verify every perimeter pixel is strictly transparent black.
			w, h := 96, 96
			for x := range w {
				for _, y := range []int{0, h - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("mode %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
			for y := range h {
				for _, x := range []int{0, w - 1} {
					c := img.NRGBAAt(x, y)
					if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
						t.Fatalf("mode %s border (%d,%d) = %+v, want {0 0 0 0}", name, x, y, c)
					}
				}
			}
		})
	}
}

func TestTexFirePalettes(t *testing.T) {
	palettes := ListTexFirePalettes()
	if len(palettes) != 4 {
		t.Fatalf("expected 4 palettes, got %d: %v", len(palettes), palettes)
	}

	pixelsByPalette := make(map[string][]byte, len(palettes))
	for _, name := range palettes {
		p, err := ParseTexFirePalette(name)
		if err != nil {
			t.Fatalf("ParseTexFirePalette(%q): %v", name, err)
		}
		opts := DefaultTexFireOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = TexFireModeFireball
		opts.Palette = p

		img, rep, err := GenerateTexFire(opts)
		if err != nil {
			t.Fatalf("GenerateTexFire(palette=%s): %v", name, err)
		}
		if rep.Palette != name || rep.BorderMaxAlpha != 0 {
			t.Fatalf("palette %s: unexpected report %+v", name, rep)
		}
		pixelsByPalette[name] = append([]byte(nil), img.Pix...)
	}

	// All palettes must produce distinct RGB outputs.
	for i := range palettes {
		for j := i + 1; j < len(palettes); j++ {
			if bytes.Equal(pixelsByPalette[palettes[i]], pixelsByPalette[palettes[j]]) {
				t.Fatalf("palettes %s and %s produced identical pixels", palettes[i], palettes[j])
			}
		}
	}
}

func TestTexFireNonSquareHighIntensityZeroBorder(t *testing.T) {
	opts := DefaultTexFireOptions()
	opts.Width = 128
	opts.Height = 64
	opts.Mode = TexFireModeThruster
	opts.Intensity = 3.0
	opts.Turbulence = 2.0

	_, rep, err := GenerateTexFire(opts)
	if err != nil {
		t.Fatalf("GenerateTexFire: %v", err)
	}
	if rep.BorderMaxAlpha != 0 {
		t.Fatalf("expected BorderMaxAlpha == 0 under max intensity/turbulence, got %v", rep.BorderMaxAlpha)
	}
}

func TestTexFireAdditiveOpaqueBlack(t *testing.T) {
	opts := DefaultTexFireOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexFireModeFireball
	opts.Alpha = false

	img, rep, err := GenerateTexFire(opts)
	if err != nil {
		t.Fatalf("GenerateTexFire: %v", err)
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
	if center.A != 255 || center.R < 200 || center.G < 180 {
		t.Fatalf("expected bright opaque center, got %+v", center)
	}
}

func TestTexFirePeriodicPhaseContinuity(t *testing.T) {
	for _, name := range ListTexFireModes() {
		t.Run(name, func(t *testing.T) {
			mode, _ := ParseTexFireMode(name)

			opts0 := DefaultTexFireOptions()
			opts0.Width = 64
			opts0.Height = 64
			opts0.Mode = mode
			opts0.Phase = 0.0

			opts1 := opts0
			opts1.Phase = 1.0

			optsMid := opts0
			optsMid.Phase = 0.5

			optsNear := opts0
			optsNear.Phase = 0.999

			img0, rep0, err := GenerateTexFire(opts0)
			if err != nil {
				t.Fatalf("phase 0: %v", err)
			}
			img1, rep1, err := GenerateTexFire(opts1)
			if err != nil {
				t.Fatalf("phase 1: %v", err)
			}
			imgMid, _, err := GenerateTexFire(optsMid)
			if err != nil {
				t.Fatalf("phase 0.5: %v", err)
			}
			imgNear, _, err := GenerateTexFire(optsNear)
			if err != nil {
				t.Fatalf("phase 0.999: %v", err)
			}

			// phase=0 and phase=1 must be bit-for-bit identical.
			if !bytes.Equal(img0.Pix, img1.Pix) {
				t.Fatalf("mode %s: phase=0 and phase=1 differ", name)
			}
			if rep0 != rep1 {
				t.Fatalf("mode %s: reports differ: %+v vs %+v", name, rep0, rep1)
			}

			// phase=0.5 must animate (differ from phase=0).
			if bytes.Equal(img0.Pix, imgMid.Pix) {
				t.Fatalf("mode %s: phase=0.5 did not animate relative to phase=0", name)
			}

			// phase=0.999 must be continuously close to phase=0 (no seam jump across wrap).
			diffSum := 0.0
			for i := range img0.Pix {
				d := float64(img0.Pix[i]) - float64(imgNear.Pix[i])
				if d < 0 {
					d = -d
				}
				diffSum += d
			}
			meanChannelDiff := diffSum / float64(len(img0.Pix))
			if meanChannelDiff > 2.5 {
				t.Fatalf("mode %s: phase wrap discontinuity too large (mean channel diff %.3f)", name, meanChannelDiff)
			}
		})
	}
}

func TestTexFireDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexFireOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexFireModeFlame
	opts.Turbulence = 0.9
	opts.Seed = 42

	img1, rep1, err := GenerateTexFire(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexFire(opts)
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
	img3, _, err := GenerateTexFire(optsDiffSeed)
	if err != nil {
		t.Fatalf("diff seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seed")
	}
}

func TestTexFireFileOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "fire.png")
	opts := DefaultTexFireOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexFireModeWisp
	opts.Palette = TexFirePaletteSoul

	rep, err := GenerateTexFireFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFireFile: %v", err)
	}
	if rep.Output != outPath || rep.BorderMaxAlpha != 0 || rep.Mode != "wisp" || rep.Palette != "soul" {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexFireValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexFireOptions)
	}{
		{"bad mode", func(o *TexFireOptions) { o.Mode = "lightning" }},
		{"bad palette", func(o *TexFireOptions) { o.Palette = "rainbow" }},
		{"width too small", func(o *TexFireOptions) { o.Width = 16 }},
		{"width too large", func(o *TexFireOptions) { o.Width = 5000 }},
		{"height too small", func(o *TexFireOptions) { o.Height = 8 }},
		{"height too large", func(o *TexFireOptions) { o.Height = 8192 }},
		{"intensity too small", func(o *TexFireOptions) { o.Intensity = 0.1 }},
		{"intensity too large", func(o *TexFireOptions) { o.Intensity = 4.0 }},
		{"intensity NaN", func(o *TexFireOptions) { o.Intensity = math.NaN() }},
		{"turbulence negative", func(o *TexFireOptions) { o.Turbulence = -0.1 }},
		{"turbulence too large", func(o *TexFireOptions) { o.Turbulence = 2.5 }},
		{"turbulence Inf", func(o *TexFireOptions) { o.Turbulence = math.Inf(1) }},
		{"phase NaN", func(o *TexFireOptions) { o.Phase = math.NaN() }},
		{"phase Inf", func(o *TexFireOptions) { o.Phase = math.Inf(-1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexFireOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexFire(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexFireFile("", DefaultTexFireOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
