package mediasprite

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexScalesParsers(t *testing.T) {
	patterns := ListTexScalesPatterns()
	if len(patterns) != 4 {
		t.Fatalf("expected 4 patterns, got %d: %v", len(patterns), patterns)
	}
	for _, name := range patterns {
		parsed, err := ParseTexScalesPattern("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexScalesPattern(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexScalesPattern(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexScalesPattern("feathers"); err == nil {
		t.Fatalf("expected error for unknown pattern")
	}

	presets := ListTexScalesPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, name := range presets {
		parsed, err := ParseTexScalesPreset(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexScalesPreset(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexScalesPreset(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexScalesPreset("obsidian"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexScalesAllPatterns(t *testing.T) {
	for _, name := range ListTexScalesPatterns() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexScalesOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexScalesPattern(name)
			opts.Seed = 7

			img, report, err := GenerateTexScales(opts)
			if err != nil {
				t.Fatalf("GenerateTexScales(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Pattern != name || report.Preset != string(TexScalesEmeraldDragon) ||
				report.Cols != DefaultTexScalesCols || report.Rows != DefaultTexScalesRows || report.HeightMap {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MeanLuminance <= 0.04 || report.MeanLuminance >= 0.95 {
				t.Fatalf("%s unexpected mean luminance: %.4f", name, report.MeanLuminance)
			}

			hasChroma := false
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+3] != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, img.Pix[i+3])
				}
				if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
					hasChroma = true
				}
			}
			if !hasChroma {
				t.Fatalf("%s expected chromatic RGB albedo output", name)
			}
		})
	}
}

func TestTexScalesAllPresets(t *testing.T) {
	var prevPix []byte
	seen := make(map[string]float64, 6)
	for _, name := range ListTexScalesPresets() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexScalesOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexScalesDragon
			opts.Preset = TexScalesPreset(name)
			opts.Seed = 3

			img, report, err := GenerateTexScales(opts)
			if err != nil {
				t.Fatalf("GenerateTexScales(preset=%s) failed: %v", name, err)
			}
			if report.Preset != name {
				t.Fatalf("report.Preset = %q, want %q", report.Preset, name)
			}
			if prevPix != nil && bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %s produced identical pixels to previous preset", name)
			}
			prevPix = append(prevPix[:0], img.Pix...)
			seen[name] = report.MeanLuminance
		})
	}
	if len(seen) != 6 {
		t.Fatalf("expected 6 presets tested, got %d", len(seen))
	}
}

func TestTexScalesHeightMapGrayscale(t *testing.T) {
	for _, pattern := range ListTexScalesPatterns() {
		t.Run(pattern, func(t *testing.T) {
			opts := DefaultTexScalesOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexScalesPattern(pattern)
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexScales(opts)
			if err != nil {
				t.Fatalf("GenerateTexScales(heightmap, %s) failed: %v", pattern, err)
			}
			if !report.HeightMap {
				t.Fatalf("expected report.HeightMap=true")
			}

			minVal, maxVal := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s heightmap pixel not grayscale: (%d,%d,%d)", pattern, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s heightmap pixel alpha not opaque: %d", pattern, a)
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if maxVal-minVal < 60 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", pattern, minVal, maxVal)
			}
		})
	}
}

func TestTexScalesSeamlessTiling(t *testing.T) {
	rowCounts := []int{10, 7} // Verify both even and odd row counts tile seamlessly across Y.
	for _, rows := range rowCounts {
		for _, pattern := range ListTexScalesPatterns() {
			t.Run(pattern, func(t *testing.T) {
				opts := DefaultTexScalesOptions()
				opts.Width = 256
				opts.Height = 256
				opts.Pattern = TexScalesPattern(pattern)
				opts.Cols = 8
				opts.Rows = rows
				opts.Seed = 11

				p, err := tsclResolveParams(opts)
				if err != nil {
					t.Fatalf("tsclResolveParams failed: %v", err)
				}

				// Verify strict mathematical periodicity across u+1 and v+1.
				for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
					for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
						c0, h0 := tsclEval(p, u, v)
						cu, hu := tsclEval(p, u+1.0, v)
						cv, hv := tsclEval(p, u, v+1.0)
						for ch := range 3 {
							if math.Abs(c0[ch]-cu[ch]) > 1e-9 {
								t.Fatalf("%s (rows=%d) horizontal periodicity mismatch at (%.3f,%.3f): %v vs %v", pattern, rows, u, v, c0, cu)
							}
							if math.Abs(c0[ch]-cv[ch]) > 1e-9 {
								t.Fatalf("%s (rows=%d) vertical periodicity mismatch at (%.3f,%.3f): %v vs %v", pattern, rows, u, v, c0, cv)
							}
						}
						if math.Abs(h0-hu) > 1e-9 || math.Abs(h0-hv) > 1e-9 {
							t.Fatalf("%s (rows=%d) height periodicity mismatch at (%.3f,%.3f)", pattern, rows, u, v)
						}
					}
				}

				// Verify pixel-level edge continuity across wrapped tile borders.
				_, report, err := GenerateTexScales(opts)
				if err != nil {
					t.Fatalf("GenerateTexScales failed: %v", err)
				}
				if report.SeamlessEdgeDiff > 0.12 {
					t.Fatalf("%s (rows=%d) SeamlessEdgeDiff too large: %.6f", pattern, rows, report.SeamlessEdgeDiff)
				}
			})
		}
	}
}

func TestTexScalesColorOverrides(t *testing.T) {
	baseOpts := DefaultTexScalesOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Pattern = TexScalesDragon
	baseOpts.Preset = TexScalesEmeraldDragon
	baseImg, _, err := GenerateTexScales(baseOpts)
	if err != nil {
		t.Fatalf("base GenerateTexScales failed: %v", err)
	}

	overrideOpts := baseOpts
	overrideOpts.ColorA = "#ff3366"
	overrideOpts.ColorB = "#110822"
	overImg, _, err := GenerateTexScales(overrideOpts)
	if err != nil {
		t.Fatalf("override GenerateTexScales failed: %v", err)
	}
	if bytes.Equal(baseImg.Pix, overImg.Pix) {
		t.Fatalf("expected ColorA/ColorB overrides to change output pixels")
	}

	// Verify dominant red channel over green for the overridden pink-red ColorA.
	var rSum, gSum float64
	for i := 0; i < len(overImg.Pix); i += 4 {
		rSum += float64(overImg.Pix[i+0])
		gSum += float64(overImg.Pix[i+1])
	}
	if rSum <= gSum {
		t.Fatalf("expected red channel (%.0f) > green channel (%.0f) for #ff3366 override", rSum, gSum)
	}
}

func TestTexScalesDeterminismAndSeeds(t *testing.T) {
	opts := DefaultTexScalesOptions()
	opts.Width = 96
	opts.Height = 64
	opts.Pattern = TexScalesArmor
	opts.Preset = TexScalesSteelLamellar
	opts.Seed = 42

	img1, rep1, err := GenerateTexScales(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, rep2, err := GenerateTexScales(opts)
	if err != nil {
		t.Fatalf("run 2 failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) {
		t.Fatalf("output is not byte-deterministic")
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ across deterministic runs: %+v vs %+v", rep1, rep2)
	}

	opts2 := opts
	opts2.Seed = 99
	img3, _, err := GenerateTexScales(opts2)
	if err != nil {
		t.Fatalf("seed 99 failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "scales.png")
	fileRep, err := GenerateTexScalesFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexScalesFile failed: %v", err)
	}
	if fileRep.Output != outPath || fileRep.Width != 96 || fileRep.Height != 64 {
		t.Fatalf("unexpected file report: %+v", fileRep)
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

func TestTexScalesValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexScalesOptions)
	}{
		{"width too small", func(o *TexScalesOptions) { o.Width = 8 }},
		{"width too large", func(o *TexScalesOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexScalesOptions) { o.Height = 8 }},
		{"height too large", func(o *TexScalesOptions) { o.Height = 8192 }},
		{"bad pattern", func(o *TexScalesOptions) { o.Pattern = "feathers" }},
		{"bad preset", func(o *TexScalesOptions) { o.Preset = "gold-plated" }},
		{"cols too small", func(o *TexScalesOptions) { o.Cols = 1 }},
		{"cols too large", func(o *TexScalesOptions) { o.Cols = 128 }},
		{"rows too small", func(o *TexScalesOptions) { o.Rows = 1 }},
		{"rows too large", func(o *TexScalesOptions) { o.Rows = 128 }},
		{"variation negative", func(o *TexScalesOptions) { o.Variation = -0.1 }},
		{"variation too large", func(o *TexScalesOptions) { o.Variation = 1.5 }},
		{"variation NaN", func(o *TexScalesOptions) { o.Variation = math.NaN() }},
		{"variation Inf", func(o *TexScalesOptions) { o.Variation = math.Inf(1) }},
		{"bad color-a hex", func(o *TexScalesOptions) { o.ColorA = "not-hex" }},
		{"bad color-b hex", func(o *TexScalesOptions) { o.ColorB = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexScalesOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexScales(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexScalesFile("", DefaultTexScalesOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
