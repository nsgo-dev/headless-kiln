package mediatexsandstone

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexRoofParsers(t *testing.T) {
	modes := ListTexRoofModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d: %v", len(modes), modes)
	}
	for _, name := range modes {
		parsed, err := ParseTexRoofMode("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexRoofMode(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexRoofMode(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexRoofMode("shingle-unknown"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}

	presets := ListTexRoofPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, name := range presets {
		parsed, err := ParseTexRoofPreset(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexRoofPreset(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexRoofPreset(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexRoofPreset("marble"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexRoofAllModes(t *testing.T) {
	for _, name := range ListTexRoofModes() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexRoofOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = TexRoofMode(name)
			opts.Seed = 7

			img, report, err := GenerateTexRoof(opts)
			if err != nil {
				t.Fatalf("GenerateTexRoof(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Mode != name || report.Preset != string(DefaultTexRoofPreset) ||
				report.Cols != DefaultTexRoofCols || report.Rows != DefaultTexRoofRows || report.HeightMap {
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

func TestTexRoofAllPresets(t *testing.T) {
	var prevPix []byte
	seen := make(map[string]float64, 6)
	for _, name := range ListTexRoofPresets() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexRoofOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = TexRoofModeTerracotta
			opts.Preset = TexRoofPreset(name)
			opts.Seed = 3

			img, report, err := GenerateTexRoof(opts)
			if err != nil {
				t.Fatalf("GenerateTexRoof(preset=%s) failed: %v", name, err)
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

func TestTexRoofHeightMapGrayscale(t *testing.T) {
	for _, mode := range ListTexRoofModes() {
		t.Run(mode, func(t *testing.T) {
			opts := DefaultTexRoofOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = TexRoofMode(mode)
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexRoof(opts)
			if err != nil {
				t.Fatalf("GenerateTexRoof(heightmap, %s) failed: %v", mode, err)
			}
			if !report.HeightMap {
				t.Fatalf("expected report.HeightMap=true")
			}

			minVal, maxVal := uint8(255), uint8(0)
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s heightmap pixel not grayscale: (%d,%d,%d)", mode, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s heightmap pixel alpha not opaque: %d", mode, a)
				}
				if r < minVal {
					minVal = r
				}
				if r > maxVal {
					maxVal = r
				}
			}
			if maxVal-minVal < 60 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", mode, minVal, maxVal)
			}
		})
	}
}

func TestTexRoofSeamlessTiling(t *testing.T) {
	gridPairs := [][2]int{{8, 8}, {7, 9}} // Verify both even and odd col/row counts tile seamlessly.
	for _, grid := range gridPairs {
		for _, mode := range ListTexRoofModes() {
			t.Run(mode, func(t *testing.T) {
				opts := DefaultTexRoofOptions()
				opts.Width = 256
				opts.Height = 256
				opts.Mode = TexRoofMode(mode)
				opts.Cols = grid[0]
				opts.Rows = grid[1]
				opts.Moss = 0.35
				opts.Wear = 0.3
				opts.Seed = 11

				p, err := trofResolveParams(opts)
				if err != nil {
					t.Fatalf("trofResolveParams failed: %v", err)
				}

				// Verify strict mathematical periodicity across u+1 and v+1.
				for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
					for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
						c0, h0 := trofEval(p, u, v)
						cu, hu := trofEval(p, u+1.0, v)
						cv, hv := trofEval(p, u, v+1.0)
						for ch := range 3 {
							if math.Abs(c0[ch]-cu[ch]) > 1e-9 {
								t.Fatalf("%s (%dx%d) horizontal periodicity mismatch at (%.3f,%.3f): %v vs %v",
									mode, grid[0], grid[1], u, v, c0, cu)
							}
							if math.Abs(c0[ch]-cv[ch]) > 1e-9 {
								t.Fatalf("%s (%dx%d) vertical periodicity mismatch at (%.3f,%.3f): %v vs %v",
									mode, grid[0], grid[1], u, v, c0, cv)
							}
						}
						if math.Abs(h0-hu) > 1e-9 || math.Abs(h0-hv) > 1e-9 {
							t.Fatalf("%s (%dx%d) height periodicity mismatch at (%.3f,%.3f)", mode, grid[0], grid[1], u, v)
						}
					}
				}

				_, report, err := GenerateTexRoof(opts)
				if err != nil {
					t.Fatalf("GenerateTexRoof failed: %v", err)
				}
				if report.SeamlessEdgeDiff > 0.12 {
					t.Fatalf("%s (%dx%d) SeamlessEdgeDiff too large: %.6f", mode, grid[0], grid[1], report.SeamlessEdgeDiff)
				}
			})
		}
	}
}

func TestTexRoofMossIncreasesGreen(t *testing.T) {
	for _, mode := range ListTexRoofModes() {
		t.Run(mode, func(t *testing.T) {
			baseOpts := DefaultTexRoofOptions()
			baseOpts.Width = 128
			baseOpts.Height = 128
			baseOpts.Mode = TexRoofMode(mode)
			baseOpts.Preset = TexRoofPresetTuscanClay
			baseOpts.Moss = 0.0
			baseOpts.Seed = 13

			baseImg, _, err := GenerateTexRoof(baseOpts)
			if err != nil {
				t.Fatalf("base GenerateTexRoof failed: %v", err)
			}

			mossOpts := baseOpts
			mossOpts.Moss = 0.85
			mossImg, _, err := GenerateTexRoof(mossOpts)
			if err != nil {
				t.Fatalf("moss GenerateTexRoof failed: %v", err)
			}

			if bytes.Equal(baseImg.Pix, mossImg.Pix) {
				t.Fatalf("%s expected moss>0 to change output pixels", mode)
			}

			var baseG, mossG float64
			var baseGreenDom, mossGreenDom float64
			for i := 0; i < len(baseImg.Pix); i += 4 {
				br, bg, bb := float64(baseImg.Pix[i]), float64(baseImg.Pix[i+1]), float64(baseImg.Pix[i+2])
				mr, mg, mb := float64(mossImg.Pix[i]), float64(mossImg.Pix[i+1]), float64(mossImg.Pix[i+2])
				baseG += bg
				mossG += mg
				baseGreenDom += bg - 0.5*(br+bb)
				mossGreenDom += mg - 0.5*(mr+mb)
			}
			if mossG <= baseG {
				t.Fatalf("%s expected moss to increase green channel sum: base=%.0f moss=%.0f", mode, baseG, mossG)
			}
			if mossGreenDom <= baseGreenDom {
				t.Fatalf("%s expected moss to increase green dominance: base=%.0f moss=%.0f", mode, baseGreenDom, mossGreenDom)
			}
		})
	}
}

func TestTexRoofDeterminismAndSeeds(t *testing.T) {
	opts := DefaultTexRoofOptions()
	opts.Width = 96
	opts.Height = 64
	opts.Mode = TexRoofModeSlate
	opts.Preset = TexRoofPresetEnglishSlate
	opts.Wear = 0.4
	opts.Moss = 0.2
	opts.Seed = 42

	img1, rep1, err := GenerateTexRoof(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, rep2, err := GenerateTexRoof(opts)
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
	img3, _, err := GenerateTexRoof(opts2)
	if err != nil {
		t.Fatalf("seed 99 failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "roof.png")
	fileRep, err := GenerateTexRoofFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexRoofFile failed: %v", err)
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

func TestTexRoofValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexRoofOptions)
	}{
		{"width too small", func(o *TexRoofOptions) { o.Width = 8 }},
		{"width too large", func(o *TexRoofOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexRoofOptions) { o.Height = 8 }},
		{"height too large", func(o *TexRoofOptions) { o.Height = 8192 }},
		{"bad mode", func(o *TexRoofOptions) { o.Mode = "wood-shingle" }},
		{"bad preset", func(o *TexRoofOptions) { o.Preset = "gold-leaf" }},
		{"cols too small", func(o *TexRoofOptions) { o.Cols = 1 }},
		{"cols too large", func(o *TexRoofOptions) { o.Cols = 128 }},
		{"rows too small", func(o *TexRoofOptions) { o.Rows = 1 }},
		{"rows too large", func(o *TexRoofOptions) { o.Rows = 128 }},
		{"moss negative", func(o *TexRoofOptions) { o.Moss = -0.1 }},
		{"moss too large", func(o *TexRoofOptions) { o.Moss = 1.5 }},
		{"moss NaN", func(o *TexRoofOptions) { o.Moss = math.NaN() }},
		{"moss Inf", func(o *TexRoofOptions) { o.Moss = math.Inf(1) }},
		{"wear negative", func(o *TexRoofOptions) { o.Wear = -0.1 }},
		{"wear too large", func(o *TexRoofOptions) { o.Wear = 1.5 }},
		{"wear NaN", func(o *TexRoofOptions) { o.Wear = math.NaN() }},
		{"wear Inf", func(o *TexRoofOptions) { o.Wear = math.Inf(-1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexRoofOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexRoof(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexRoofFile("", DefaultTexRoofOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
