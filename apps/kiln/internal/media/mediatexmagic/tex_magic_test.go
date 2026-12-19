package mediatexmagic

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexMagicModeParsing(t *testing.T) {
	modes := ListTexMagicModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}
	for _, name := range modes {
		parsed, err := ParseTexMagicMode("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexMagicMode(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexMagicMode(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexMagicMode("plasma"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexMagicAllModesAndSeamlessness(t *testing.T) {
	for _, name := range ListTexMagicModes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexMagicOptions()
			opts.Mode = TexMagicMode(name)
			opts.Width = 128
			opts.Height = 128
			opts.Scale = 4
			opts.Depth = 2
			opts.Distortion = 1.2
			opts.ZSlice = 0.35
			if opts.Mode == TexMagicDuotone {
				opts.ColorA = "#120824"
				opts.ColorB = "#38e8ff"
			}

			img, report, err := GenerateTexMagic(opts)
			if err != nil {
				t.Fatalf("GenerateTexMagic(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image size: %v", img.Bounds())
			}
			if report.Mode != name || report.Width != 128 || report.Height != 128 || report.Scale != 4 || report.Depth != 2 {
				t.Fatalf("unexpected report: %+v", report)
			}
			expectedSeam := 0.5 * (report.HorizSeamMAE + report.VertSeamMAE)
			if math.Abs(report.SeamMAE-expectedSeam) > 1e-12 {
				t.Fatalf("unexpected SeamMAE: got %v, want %v", report.SeamMAE, expectedSeam)
			}

			// Verify strict mathematical 2D toroidal periodicity at u+1 and v+1.
			for _, scale := range []int{1, 4} {
				for _, depth := range []int{0, 2, 6, 10} {
					for _, u := range []float64{0.003, 0.21, 0.5, 0.79, 0.997} {
						for _, v := range []float64{0.004, 0.27, 0.51, 0.73, 0.996} {
							c0, f0 := tmagEval(u, v, scale, depth, opts.Distortion, opts.ZSlice)
							cu, fu := tmagEval(u+1.0, v, scale, depth, opts.Distortion, opts.ZSlice)
							cv, fv := tmagEval(u, v+1.0, scale, depth, opts.Distortion, opts.ZSlice)
							if math.Abs(f0-fu) > 1e-9 ||
								math.Abs(c0[0]-cu[0]) > 1e-9 || math.Abs(c0[1]-cu[1]) > 1e-9 || math.Abs(c0[2]-cu[2]) > 1e-9 {
								t.Fatalf("%s horizontal periodicity mismatch (scale=%d depth=%d) at (%.3f,%.3f): %v vs %v", name, scale, depth, u, v, c0, cu)
							}
							if math.Abs(f0-fv) > 1e-9 ||
								math.Abs(c0[0]-cv[0]) > 1e-9 || math.Abs(c0[1]-cv[1]) > 1e-9 || math.Abs(c0[2]-cv[2]) > 1e-9 {
								t.Fatalf("%s vertical periodicity mismatch (scale=%d depth=%d) at (%.3f,%.3f): %v vs %v", name, scale, depth, u, v, c0, cv)
							}
						}
					}
				}
			}

			// Border seam MAE should remain small across the wrapped boundary.
			if report.SeamMAE > 0.12 {
				t.Fatalf("%s seam MAE too large: horiz=%.4f vert=%.4f seam=%.4f", name, report.HorizSeamMAE, report.VertSeamMAE, report.SeamMAE)
			}

			// Verify opaque alpha, dynamic range, and channel properties.
			minCh, maxCh := uint8(255), uint8(0)
			hasColor := false
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if a != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, a)
				}
				for _, ch := range []uint8{r, g, b} {
					if ch < minCh {
						minCh = ch
					}
					if ch > maxCh {
						maxCh = ch
					}
				}
				if r != g || g != b {
					hasColor = true
				}
			}
			if maxCh-minCh < 60 {
				t.Fatalf("%s dynamic range too narrow: min=%d max=%d", name, minCh, maxCh)
			}
			switch opts.Mode {
			case TexMagicFac:
				if hasColor {
					t.Fatalf("fac mode expected strictly grayscale output")
				}
			case TexMagicColor, TexMagicIridescent, TexMagicDuotone:
				if !hasColor {
					t.Fatalf("%s mode expected non-grayscale RGB output", name)
				}
			}
		})
	}
}

func TestTexMagicParametersAndModesDistinct(t *testing.T) {
	base := DefaultTexMagicOptions()
	base.Width = 64
	base.Height = 64
	base.Scale = 3
	base.Depth = 2
	base.Distortion = 1.0

	baseImg, _, err := GenerateTexMagic(base)
	if err != nil {
		t.Fatalf("base generation failed: %v", err)
	}

	// Iridescent mode differs from standard color mode.
	iriOpts := base
	iriOpts.Mode = TexMagicIridescent
	iriImg, _, err := GenerateTexMagic(iriOpts)
	if err != nil {
		t.Fatalf("iridescent failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, iriImg.Pix) {
		t.Fatalf("expected iridescent mode to differ from color mode")
	}

	// Depth progression produces distinct cascades across 0, 1, 2, 5, 10.
	var prevPix []byte
	for _, d := range []int{0, 1, 2, 5, 10} {
		o := base
		o.Depth = d
		img, _, err := GenerateTexMagic(o)
		if err != nil {
			t.Fatalf("depth=%d failed: %v", d, err)
		}
		if prevPix != nil && bytes.Equal(prevPix, img.Pix) {
			t.Fatalf("expected depth=%d to differ from previous depth", d)
		}
		prevPix = img.Pix
	}

	// Distortion changes the cascade output.
	distOpts := base
	distOpts.Distortion = 2.5
	distImg, _, err := GenerateTexMagic(distOpts)
	if err != nil {
		t.Fatalf("distortion=2.5 failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, distImg.Pix) {
		t.Fatalf("expected distortion=2.5 to differ from distortion=1.0")
	}

	// Z-slice phase offset changes the output while remaining periodic.
	zOpts := base
	zOpts.ZSlice = 1.25
	zImg, zRep, err := GenerateTexMagic(zOpts)
	if err != nil {
		t.Fatalf("z-slice=1.25 failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, zImg.Pix) {
		t.Fatalf("expected z-slice=1.25 to differ from z-slice=0.0")
	}
	if zRep.SeamMAE > 0.12 {
		t.Fatalf("z-slice seam MAE too large: %.4f", zRep.SeamMAE)
	}

	// Invert flips RGB channels.
	invOpts := base
	invOpts.Invert = true
	invImg, _, err := GenerateTexMagic(invOpts)
	if err != nil {
		t.Fatalf("invert failed: %v", err)
	}
	for i := 0; i < len(baseImg.Pix); i += 4 {
		for c := range 3 {
			diff := int(baseImg.Pix[i+c]) + int(invImg.Pix[i+c]) - 255
			if diff < -1 || diff > 1 {
				t.Fatalf("invert mismatch at pixel %d ch %d: %d + %d != 255", i/4, c, baseImg.Pix[i+c], invImg.Pix[i+c])
			}
		}
	}

	// Duotone maps fac strictly between ColorA and ColorB.
	duoOpts := base
	duoOpts.Mode = TexMagicDuotone
	duoOpts.ColorA = "#ff0000"
	duoOpts.ColorB = "#0000ff"
	duoImg, _, err := GenerateTexMagic(duoOpts)
	if err != nil {
		t.Fatalf("duotone failed: %v", err)
	}
	var sawRed, sawBlue bool
	for i := 0; i < len(duoImg.Pix); i += 4 {
		r, g, b := duoImg.Pix[i], duoImg.Pix[i+1], duoImg.Pix[i+2]
		if g != 0 {
			t.Fatalf("expected zero green channel for #ff0000->#0000ff duotone, got %d", g)
		}
		if r > 150 {
			sawRed = true
		}
		if b > 150 {
			sawBlue = true
		}
	}
	if !sawRed || !sawBlue {
		t.Fatalf("expected both red and blue duotone pixels (red=%v blue=%v)", sawRed, sawBlue)
	}
}

func TestTexMagicDeterminismAndFileRoundTrip(t *testing.T) {
	opts := DefaultTexMagicOptions()
	opts.Mode = TexMagicIridescent
	opts.Width = 96
	opts.Height = 64
	opts.Scale = 4
	opts.Depth = 3
	opts.Distortion = 1.4
	opts.ZSlice = 0.7

	img1, _, err := GenerateTexMagic(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, _, err := GenerateTexMagic(opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("output is not byte-deterministic")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "sub", "magic.png")
	rep, err := GenerateTexMagicFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexMagicFile failed: %v", err)
	}
	if rep.Output != outPath || rep.Width != 96 || rep.Height != 64 || rep.Mode != string(TexMagicIridescent) {
		t.Fatalf("unexpected report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open %s: %v", outPath, err)
	}
	decoded, err := png.Decode(f)
	_ = f.Close()
	if err != nil {
		t.Fatalf("decode %s: %v", outPath, err)
	}
	if decoded.Bounds().Dx() != 96 || decoded.Bounds().Dy() != 64 {
		t.Fatalf("decoded size mismatch: %v", decoded.Bounds())
	}
}

func TestTexMagicValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexMagicOptions)
	}{
		{"bad mode", func(o *TexMagicOptions) { o.Mode = "plasma" }},
		{"width too small", func(o *TexMagicOptions) { o.Width = 8 }},
		{"width too large", func(o *TexMagicOptions) { o.Width = 4096 }},
		{"height too small", func(o *TexMagicOptions) { o.Height = 8 }},
		{"height too large", func(o *TexMagicOptions) { o.Height = 4096 }},
		{"scale negative", func(o *TexMagicOptions) { o.Scale = -1 }},
		{"scale too large", func(o *TexMagicOptions) { o.Scale = 256 }},
		{"depth negative", func(o *TexMagicOptions) { o.Depth = -1 }},
		{"depth too large", func(o *TexMagicOptions) { o.Depth = 11 }},
		{"distortion negative", func(o *TexMagicOptions) { o.Distortion = -0.1 }},
		{"distortion too large", func(o *TexMagicOptions) { o.Distortion = 101.0 }},
		{"distortion NaN", func(o *TexMagicOptions) { o.Distortion = math.NaN() }},
		{"distortion Inf", func(o *TexMagicOptions) { o.Distortion = math.Inf(1) }},
		{"z-slice NaN", func(o *TexMagicOptions) { o.ZSlice = math.NaN() }},
		{"z-slice Inf", func(o *TexMagicOptions) { o.ZSlice = math.Inf(-1) }},
		{"bad color-a", func(o *TexMagicOptions) { o.ColorA = "not-a-color" }},
		{"bad color-b", func(o *TexMagicOptions) { o.ColorB = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMagicOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexMagic(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexMagicFile("", DefaultTexMagicOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
