package mediatexmagic

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexKnurlParsers(t *testing.T) {
	patterns := ListTexKnurlPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d: %v", len(patterns), patterns)
	}
	for _, name := range patterns {
		parsed, err := ParseTexKnurlPattern("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexKnurlPattern(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexKnurlPattern(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexKnurlPattern("waffle"); err == nil {
		t.Fatalf("expected error for unknown pattern")
	}

	presets := ListTexKnurlPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, name := range presets {
		parsed, err := ParseTexKnurlPreset(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexKnurlPreset(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexKnurlPreset(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexKnurlPreset("titanium"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexKnurlAllPatterns(t *testing.T) {
	for _, name := range ListTexKnurlPatterns() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexKnurlOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexKnurlPattern(name)
			opts.Scale = 8
			opts.Seed = 7

			img, report, err := GenerateTexKnurl(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnurl(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Pattern != name || report.Preset != string(TexKnurlGunmetal) || report.Scale != 8 || report.HeightMap {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MeanLuminance <= 0.03 || report.MeanLuminance >= 0.95 {
				t.Fatalf("%s unexpected mean luminance: %.4f", name, report.MeanLuminance)
			}
			if report.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s seamless edge diff too high: %.6f", name, report.SeamlessEdgeDiff)
			}

			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+3] != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, img.Pix[i+3])
				}
			}
		})
	}
}

func TestTexKnurlAllPresets(t *testing.T) {
	seen := make(map[string]float64, 6)
	var prevPix []byte
	for _, name := range ListTexKnurlPresets() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexKnurlOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexKnurlDiamond
			opts.Preset = TexKnurlPreset(name)
			opts.Scale = 8
			opts.Seed = 3

			img, report, err := GenerateTexKnurl(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnurl(preset=%s) failed: %v", name, err)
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

	if !(seen["brass-machined"] > seen["gunmetal"] && seen["gunmetal"] > seen["carbon-black"]) {
		t.Fatalf("unexpected preset luminance ordering: %+v", seen)
	}
}

func TestTexKnurlHeightMapGrayscale(t *testing.T) {
	for _, pattern := range ListTexKnurlPatterns() {
		t.Run(pattern, func(t *testing.T) {
			opts := DefaultTexKnurlOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexKnurlPattern(pattern)
			opts.Scale = 8
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexKnurl(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnurl(heightmap, %s) failed: %v", pattern, err)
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
			if maxVal-minVal < 40 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", pattern, minVal, maxVal)
			}
		})
	}
}

func TestTexKnurlSeamlessTiling(t *testing.T) {
	cases := []struct {
		pattern TexKnurlPattern
		maxMAE  float64
	}{
		{TexKnurlDiamond, 0.08},
		{TexKnurlCarbon, 0.08},
		{TexKnurlStipple, 0.08},
		{TexKnurlGrille, 0.08},
		{TexKnurlTread, 0.08},
	}
	for _, tc := range cases {
		t.Run(string(tc.pattern), func(t *testing.T) {
			opts := DefaultTexKnurlOptions()
			opts.Width = 256
			opts.Height = 256
			opts.Pattern = tc.pattern
			opts.Scale = 8
			opts.Seed = 11

			p, err := tknrResolveParams(opts)
			if err != nil {
				t.Fatalf("tknrResolveParams failed: %v", err)
			}
			// Verify strict mathematical periodicity across u+1 and v+1.
			for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
				for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
					c0 := tknrEval(p, u, v)
					cu := tknrEval(p, u+1.0, v)
					cv := tknrEval(p, u, v+1.0)
					for ch := range 3 {
						if math.Abs(c0[ch]-cu[ch]) > 1e-9 {
							t.Fatalf("%s horizontal periodicity mismatch at (%.3f,%.3f): %v vs %v", tc.pattern, u, v, c0, cu)
						}
						if math.Abs(c0[ch]-cv[ch]) > 1e-9 {
							t.Fatalf("%s vertical periodicity mismatch at (%.3f,%.3f): %v vs %v", tc.pattern, u, v, c0, cv)
						}
					}
				}
			}

			img, rep, err := GenerateTexKnurl(opts)
			if err != nil {
				t.Fatalf("GenerateTexKnurl failed: %v", err)
			}
			hMAE, vMAE := tknrSeamMAE(img)
			if hMAE > tc.maxMAE || vMAE > tc.maxMAE || rep.SeamlessEdgeDiff > tc.maxMAE {
				t.Fatalf("%s edge seam MAE too large: horiz=%.4f vert=%.4f report=%.4f (max=%.4f)",
					tc.pattern, hMAE, vMAE, rep.SeamlessEdgeDiff, tc.maxMAE)
			}
		})
	}
}

func TestTexKnurlDepthContrast(t *testing.T) {
	base := DefaultTexKnurlOptions()
	base.Width = 96
	base.Height = 96
	base.Pattern = TexKnurlDiamond
	base.Preset = TexKnurlGunmetal
	base.Scale = 8
	base.HeightMap = true
	base.Seed = 17

	shallowOpts := base
	shallowOpts.Depth = 0.15
	shallowImg, _, err := GenerateTexKnurl(shallowOpts)
	if err != nil {
		t.Fatalf("shallow run failed: %v", err)
	}

	deepOpts := base
	deepOpts.Depth = 0.95
	deepImg, _, err := GenerateTexKnurl(deepOpts)
	if err != nil {
		t.Fatalf("deep run failed: %v", err)
	}

	if bytes.Equal(shallowImg.Pix, deepImg.Pix) {
		t.Fatalf("expected depth=0.15 and depth=0.95 to produce different pixels")
	}

	shallowRange := tknrChannelRange(shallowImg.Pix)
	deepRange := tknrChannelRange(deepImg.Pix)
	if deepRange <= shallowRange+40 {
		t.Fatalf("expected deeper relief to have wider height range: shallow=%d deep=%d", shallowRange, deepRange)
	}
}

func TestTexKnurlDeterminismAndSeeds(t *testing.T) {
	opts := DefaultTexKnurlOptions()
	opts.Width = 96
	opts.Height = 64
	opts.Pattern = TexKnurlStipple
	opts.Preset = TexKnurlPolymerFDE
	opts.Scale = 8
	opts.Depth = 0.8
	opts.Seed = 42

	img1, rep1, err := GenerateTexKnurl(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, rep2, err := GenerateTexKnurl(opts)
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
	img3, _, err := GenerateTexKnurl(opts2)
	if err != nil {
		t.Fatalf("seed 99 failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "knurl.png")
	fileRep, err := GenerateTexKnurlFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexKnurlFile failed: %v", err)
	}
	if fileRep.Output != outPath || fileRep.Width != 96 || fileRep.Height != 64 || fileRep.Scale != 8 {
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

func TestTexKnurlValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexKnurlOptions)
	}{
		{"width too small", func(o *TexKnurlOptions) { o.Width = 8 }},
		{"width too large", func(o *TexKnurlOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexKnurlOptions) { o.Height = 8 }},
		{"height too large", func(o *TexKnurlOptions) { o.Height = 8192 }},
		{"bad pattern", func(o *TexKnurlOptions) { o.Pattern = "hex" }},
		{"bad preset", func(o *TexKnurlOptions) { o.Preset = "chrome" }},
		{"scale too small", func(o *TexKnurlOptions) { o.Scale = 1 }},
		{"scale negative", func(o *TexKnurlOptions) { o.Scale = -4 }},
		{"scale too large", func(o *TexKnurlOptions) { o.Scale = 256 }},
		{"depth too small", func(o *TexKnurlOptions) { o.Depth = 0.01 }},
		{"depth negative", func(o *TexKnurlOptions) { o.Depth = -0.2 }},
		{"depth too large", func(o *TexKnurlOptions) { o.Depth = 1.5 }},
		{"depth NaN", func(o *TexKnurlOptions) { o.Depth = math.NaN() }},
		{"depth Inf", func(o *TexKnurlOptions) { o.Depth = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexKnurlOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexKnurl(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexKnurlFile("", DefaultTexKnurlOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tknrChannelRange(pix []byte) int {
	minVal, maxVal := uint8(255), uint8(0)
	for i := 0; i < len(pix); i += 4 {
		v := pix[i]
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	return int(maxVal) - int(minVal)
}
