package mediatexmagic

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexLightningModes(t *testing.T) {
	modes := ListTexLightningModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}

	for _, name := range modes {
		t.Run(name, func(t *testing.T) {
			mode, err := ParseTexLightningMode(name)
			if err != nil {
				t.Fatalf("ParseTexLightningMode(%q): %v", name, err)
			}
			opts := DefaultTexLightningOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode

			img, rep, err := GenerateTexLightning(opts)
			if err != nil {
				t.Fatalf("GenerateTexLightning(%s): %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Width != 128 || rep.Height != 128 || rep.Mode != name || rep.Bolts != opts.Bolts || !rep.Alpha {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.SegmentsDrawn <= 0 {
				t.Fatalf("mode %s: expected SegmentsDrawn > 0, got %d", name, rep.SegmentsDrawn)
			}
			if rep.PeakIntensity <= 0.9 {
				t.Fatalf("mode %s: expected PeakIntensity > 0.9, got %v", name, rep.PeakIntensity)
			}
			if rep.MeanIntensity <= 0 || rep.MeanIntensity >= 1 {
				t.Fatalf("mode %s: unexpected MeanIntensity %v", name, rep.MeanIntensity)
			}

			if mode == TexLightningModeOrb {
				if rep.BorderMaxAlpha != 0 {
					t.Fatalf("orb mode: expected BorderMaxAlpha == 0, got %v", rep.BorderMaxAlpha)
				}
				w, h := 128, 128
				for x := range w {
					for _, y := range []int{0, h - 1} {
						c := img.NRGBAAt(x, y)
						if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
							t.Fatalf("orb border (%d,%d) = %+v, want {0 0 0 0}", x, y, c)
						}
					}
				}
				for y := range h {
					for _, x := range []int{0, w - 1} {
						c := img.NRGBAAt(x, y)
						if c.A != 0 || c.R != 0 || c.G != 0 || c.B != 0 {
							t.Fatalf("orb border (%d,%d) = %+v, want {0 0 0 0}", x, y, c)
						}
					}
				}
			}
		})
	}
}

func TestTexLightningOrbNonSquareZeroBorder(t *testing.T) {
	opts := DefaultTexLightningOptions()
	opts.Width = 160
	opts.Height = 96
	opts.Mode = TexLightningModeOrb
	opts.Bolts = 6
	opts.Branches = 12
	opts.Glow = 24.0

	_, rep, err := GenerateTexLightning(opts)
	if err != nil {
		t.Fatalf("GenerateTexLightning: %v", err)
	}
	if rep.BorderMaxAlpha != 0 {
		t.Fatalf("expected BorderMaxAlpha == 0 on non-square orb, got %v", rep.BorderMaxAlpha)
	}
	if rep.PeakIntensity <= 0.9 {
		t.Fatalf("expected bright orb core PeakIntensity > 0.9, got %v", rep.PeakIntensity)
	}
}

func TestTexLightningAdditiveOpaqueBlackCorners(t *testing.T) {
	for _, name := range ListTexLightningModes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexLightningOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = TexLightningMode(name)
			opts.Alpha = false

			img, rep, err := GenerateTexLightning(opts)
			if err != nil {
				t.Fatalf("GenerateTexLightning(%s): %v", name, err)
			}
			if rep.Alpha {
				t.Fatalf("expected report.Alpha == false")
			}

			corners := [][2]int{{0, 0}, {127, 0}, {0, 127}, {127, 127}}
			for _, pt := range corners {
				c := img.NRGBAAt(pt[0], pt[1])
				if c.A != 255 || c.R != 0 || c.G != 0 || c.B != 0 {
					t.Fatalf("mode %s corner (%d,%d) = %+v, want {0 0 0 255}", name, pt[0], pt[1], c)
				}
			}
		})
	}
}

func TestTexLightningCustomColor(t *testing.T) {
	optsRed := DefaultTexLightningOptions()
	optsRed.Width = 128
	optsRed.Height = 128
	optsRed.Mode = TexLightningModeOrb
	optsRed.Color = "#EF4444"
	optsRed.Alpha = false

	imgRed, _, err := GenerateTexLightning(optsRed)
	if err != nil {
		t.Fatalf("GenerateTexLightning red: %v", err)
	}

	var sumR, sumB int64
	for y := range 128 {
		for x := range 128 {
			c := imgRed.NRGBAAt(x, y)
			sumR += int64(c.R)
			sumB += int64(c.B)
		}
	}
	if sumR <= sumB {
		t.Fatalf("expected red-dominant halo for #EF4444, got sumR=%d sumB=%d", sumR, sumB)
	}
}

func TestTexLightningDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexLightningOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Mode = TexLightningModeBolt
	opts.Seed = 42

	img1, rep1, err := GenerateTexLightning(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexLightning(opts)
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
	img3, _, err := GenerateTexLightning(optsDiff)
	if err != nil {
		t.Fatalf("diff seed run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different pixels for different seed")
	}
}

func TestTexLightningFileOutput(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "sub", "lightning.png")
	opts := DefaultTexLightningOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Mode = TexLightningModeArc

	rep, err := GenerateTexLightningFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexLightningFile: %v", err)
	}
	if rep.Output != outPath || rep.SegmentsDrawn <= 0 || rep.PeakIntensity <= 0.9 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexLightningValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexLightningOptions)
	}{
		{"bad mode", func(o *TexLightningOptions) { o.Mode = "laser" }},
		{"width too small", func(o *TexLightningOptions) { o.Width = 32 }},
		{"width too large", func(o *TexLightningOptions) { o.Width = 5000 }},
		{"height too small", func(o *TexLightningOptions) { o.Height = 16 }},
		{"height too large", func(o *TexLightningOptions) { o.Height = 8192 }},
		{"bolts negative", func(o *TexLightningOptions) { o.Bolts = -1 }},
		{"bolts too large", func(o *TexLightningOptions) { o.Bolts = 32 }},
		{"branches negative", func(o *TexLightningOptions) { o.Branches = -1 }},
		{"branches too large", func(o *TexLightningOptions) { o.Branches = 64 }},
		{"jaggedness too small", func(o *TexLightningOptions) { o.Jaggedness = 0.01 }},
		{"jaggedness too large", func(o *TexLightningOptions) { o.Jaggedness = 1.5 }},
		{"jaggedness NaN", func(o *TexLightningOptions) { o.Jaggedness = math.NaN() }},
		{"thickness too small", func(o *TexLightningOptions) { o.Thickness = 0.2 }},
		{"thickness too large", func(o *TexLightningOptions) { o.Thickness = 20.0 }},
		{"glow too small", func(o *TexLightningOptions) { o.Glow = 0.5 }},
		{"glow too large", func(o *TexLightningOptions) { o.Glow = 100.0 }},
		{"bad color", func(o *TexLightningOptions) { o.Color = "#ZZZZZZ" }},
		{"invalid color format", func(o *TexLightningOptions) { o.Color = "cyan" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexLightningOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexLightning(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexLightningFile("", DefaultTexLightningOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
