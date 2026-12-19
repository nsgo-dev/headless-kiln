package mediatexspecaa

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSmokeModesAndBorder(t *testing.T) {
	modes := []TexSmokeMode{
		TexSmokeModePuff,
		TexSmokeModePlume,
		TexSmokeModeDust,
		TexSmokeModeExplosion,
	}

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSmokeOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Seed = 42

			img, rep, err := GenerateTexSmoke(opts)
			if err != nil {
				t.Fatalf("GenerateTexSmoke(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Width != 96 || rep.Height != 96 {
				t.Fatalf("unexpected report header: %+v", rep)
			}
			if rep.BorderMaxAlpha != 0 {
				t.Fatalf("mode %s: expected BorderMaxAlpha == 0, got %v", mode, rep.BorderMaxAlpha)
			}
			if rep.MeanAlpha <= 0.02 || rep.PeakAlpha < 0.3 {
				t.Fatalf("mode %s: expected visible smoke alpha, got mean=%v peak=%v", mode, rep.MeanAlpha, rep.PeakAlpha)
			}

			// Verify every single 1px border pixel has alpha == 0.
			w, h := img.Bounds().Dx(), img.Bounds().Dy()
			for x := range w {
				if a := img.NRGBAAt(x, 0).A; a != 0 {
					t.Fatalf("mode %s: top border (%d, 0) alpha=%d, want 0", mode, x, a)
				}
				if a := img.NRGBAAt(x, h-1).A; a != 0 {
					t.Fatalf("mode %s: bottom border (%d, %d) alpha=%d, want 0", mode, x, h-1, a)
				}
			}
			for y := range h {
				if a := img.NRGBAAt(0, y).A; a != 0 {
					t.Fatalf("mode %s: left border (0, %d) alpha=%d, want 0", mode, y, a)
				}
				if a := img.NRGBAAt(w-1, y).A; a != 0 {
					t.Fatalf("mode %s: right border (%d, %d) alpha=%d, want 0", mode, w-1, y, a)
				}
			}
		})
	}
}

func TestTexSmokeRectangularZeroBorder(t *testing.T) {
	opts := DefaultTexSmokeOptions()
	opts.Width = 128
	opts.Height = 64
	opts.Mode = TexSmokeModePlume
	opts.Density = 1.0
	opts.Turbulence = 1.5

	_, rep, err := GenerateTexSmoke(opts)
	if err != nil {
		t.Fatalf("GenerateTexSmoke rectangular: %v", err)
	}
	if rep.BorderMaxAlpha != 0 {
		t.Fatalf("expected BorderMaxAlpha == 0 for rectangular sprite, got %v", rep.BorderMaxAlpha)
	}
}

func TestTexSmokePeriodicPhase(t *testing.T) {
	base := DefaultTexSmokeOptions()
	base.Width = 64
	base.Height = 64
	base.Mode = TexSmokeModePuff
	base.Turbulence = 1.0
	base.Seed = 7

	opts0 := base
	opts0.Phase = 0.0
	img0, rep0, err := GenerateTexSmoke(opts0)
	if err != nil {
		t.Fatalf("phase 0.0: %v", err)
	}

	opts1 := base
	opts1.Phase = 1.0
	img1, rep1, err := GenerateTexSmoke(opts1)
	if err != nil {
		t.Fatalf("phase 1.0: %v", err)
	}

	if !bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("phase=0.0 and phase=1.0 must match bit-for-bit")
	}
	if rep0.Phase != 0 || rep1.Phase != 0 {
		t.Fatalf("expected normalized phase 0, got %v and %v", rep0.Phase, rep1.Phase)
	}

	optsMid := base
	optsMid.Phase = 0.5
	imgMid, _, err := GenerateTexSmoke(optsMid)
	if err != nil {
		t.Fatalf("phase 0.5: %v", err)
	}
	if bytes.Equal(img0.Pix, imgMid.Pix) {
		t.Fatalf("phase=0.5 should differ from phase=0.0")
	}
}

func TestTexSmokeDensityMonotonic(t *testing.T) {
	low := DefaultTexSmokeOptions()
	low.Width = 64
	low.Height = 64
	low.Density = 0.25

	high := low
	high.Density = 0.95

	_, repLow, err := GenerateTexSmoke(low)
	if err != nil {
		t.Fatalf("low density: %v", err)
	}
	_, repHigh, err := GenerateTexSmoke(high)
	if err != nil {
		t.Fatalf("high density: %v", err)
	}
	if repHigh.MeanAlpha <= repLow.MeanAlpha {
		t.Fatalf("expected higher density to increase MeanAlpha: low=%v high=%v", repLow.MeanAlpha, repHigh.MeanAlpha)
	}
	if repHigh.PeakAlpha <= repLow.PeakAlpha {
		t.Fatalf("expected higher density to increase PeakAlpha: low=%v high=%v", repLow.PeakAlpha, repHigh.PeakAlpha)
	}
}

func TestTexSmokeCustomColorsAndExplosionEmber(t *testing.T) {
	opts := DefaultTexSmokeOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexSmokeModePuff
	opts.LightColor = "#FEF08A"
	opts.ShadowColor = "#1E3A8A"

	imgCustom, _, err := GenerateTexSmoke(opts)
	if err != nil {
		t.Fatalf("custom colors: %v", err)
	}
	optsDefault := DefaultTexSmokeOptions()
	optsDefault.Width = 64
	optsDefault.Height = 64
	optsDefault.Mode = TexSmokeModePuff
	imgDefault, _, err := GenerateTexSmoke(optsDefault)
	if err != nil {
		t.Fatalf("default colors: %v", err)
	}
	if bytes.Equal(imgCustom.Pix, imgDefault.Pix) {
		t.Fatalf("custom hex colors should produce distinct pixels")
	}

	// Explosion core should exhibit warm red/orange ember glow (R > B).
	expOpts := DefaultTexSmokeOptions()
	expOpts.Width = 96
	expOpts.Height = 96
	expOpts.Mode = TexSmokeModeExplosion
	imgExp, _, err := GenerateTexSmoke(expOpts)
	if err != nil {
		t.Fatalf("explosion: %v", err)
	}
	warmPixels := 0
	for y := 32; y < 64; y++ {
		for x := 32; x < 64; x++ {
			c := imgExp.NRGBAAt(x, y)
			if c.A > 64 && int(c.R) > int(c.B)+30 {
				warmPixels++
			}
		}
	}
	if warmPixels == 0 {
		t.Fatalf("expected warm orange-red ember pixels near explosion core")
	}
}

func TestTexSmokeDeterminismAndSeedVariation(t *testing.T) {
	optsA := DefaultTexSmokeOptions()
	optsA.Width = 64
	optsA.Height = 64
	optsA.Seed = 101

	img1, _, err := GenerateTexSmoke(optsA)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	img2, _, err := GenerateTexSmoke(optsA)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("same options must be deterministic")
	}

	optsB := optsA
	optsB.Seed = 202
	img3, _, err := GenerateTexSmoke(optsB)
	if err != nil {
		t.Fatalf("run 3: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("different seeds should produce different smoke patterns")
	}
}

func TestTexSmokeInvalidOptions(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexSmokeOptions)
	}{
		{"unknown_mode", func(o *TexSmokeOptions) { o.Mode = "steam" }},
		{"width_too_small", func(o *TexSmokeOptions) { o.Width = 16 }},
		{"width_too_large", func(o *TexSmokeOptions) { o.Width = 8192 }},
		{"height_too_small", func(o *TexSmokeOptions) { o.Height = 8 }},
		{"density_too_low", func(o *TexSmokeOptions) { o.Density = 0.05 }},
		{"density_too_high", func(o *TexSmokeOptions) { o.Density = 1.5 }},
		{"turbulence_negative", func(o *TexSmokeOptions) { o.Turbulence = -0.1 }},
		{"turbulence_too_high", func(o *TexSmokeOptions) { o.Turbulence = 2.5 }},
		{"softness_too_low", func(o *TexSmokeOptions) { o.Softness = 0.01 }},
		{"softness_too_high", func(o *TexSmokeOptions) { o.Softness = 1.2 }},
		{"phase_nan", func(o *TexSmokeOptions) { o.Phase = math.NaN() }},
		{"phase_inf", func(o *TexSmokeOptions) { o.Phase = math.Inf(1) }},
		{"bad_light_hex", func(o *TexSmokeOptions) { o.LightColor = "#GGGGGG" }},
		{"bad_shadow_hex", func(o *TexSmokeOptions) { o.ShadowColor = "not-a-color" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSmokeOptions()
			opts.Width = 64
			opts.Height = 64
			tc.mod(&opts)
			if _, _, err := GenerateTexSmoke(opts); err == nil {
				t.Fatalf("case %s: expected error, got nil", tc.name)
			}
		})
	}
}

func TestTexSmokeFileWrite(t *testing.T) {
	dir := t.TempDir()
	out := filepath.Join(dir, "sub", "smoke.png")

	opts := DefaultTexSmokeOptions()
	opts.Width = 64
	opts.Height = 64
	rep, err := GenerateTexSmokeFile(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexSmokeFile: %v", err)
	}
	if rep.Output != out || rep.BorderMaxAlpha != 0 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := GenerateTexSmokeFile("", opts); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
