package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexMetalParsers(t *testing.T) {
	patterns := ListTexMetalPatterns()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d: %v", len(patterns), patterns)
	}
	for _, name := range patterns {
		parsed, err := ParseTexMetalPattern("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexMetalPattern(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexMetalPattern(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexMetalPattern("chrome"); err == nil {
		t.Fatalf("expected error for unknown pattern")
	}

	presets := ListTexMetalPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, name := range presets {
		parsed, err := ParseTexMetalPreset(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexMetalPreset(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexMetalPreset(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexMetalPreset("titanium"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexMetalAllPatterns(t *testing.T) {
	for _, name := range ListTexMetalPatterns() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexMetalOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexMetalPattern(name)
			opts.Seed = 7

			img, report, err := GenerateTexMetal(opts)
			if err != nil {
				t.Fatalf("GenerateTexMetal(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Pattern != name || report.Preset != string(TexMetalSteel) || report.Scale != DefaultTexMetalScale || report.HeightMap {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MeanLuminance <= 0.05 || report.MeanLuminance >= 0.95 {
				t.Fatalf("%s unexpected mean luminance: %.4f", name, report.MeanLuminance)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("%s expected visible texture contrast, got %.6f", name, report.ContrastStdDev)
			}

			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i+3] != 255 {
					t.Fatalf("%s pixel alpha not opaque: %d", name, img.Pix[i+3])
				}
			}
		})
	}
}

func TestTexMetalAllPresets(t *testing.T) {
	seen := make(map[string]float64, 6)
	var prevPix []byte
	for _, name := range ListTexMetalPresets() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexMetalOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexMetalDiamondPlate
			opts.Preset = TexMetalPreset(name)
			opts.Seed = 3

			img, report, err := GenerateTexMetal(opts)
			if err != nil {
				t.Fatalf("GenerateTexMetal(preset=%s) failed: %v", name, err)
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

	// Verify metallic brightness ordering: aluminum > steel > gunmetal.
	if !(seen["aluminum"] > seen["steel"] && seen["steel"] > seen["gunmetal"]) {
		t.Fatalf("unexpected preset luminance ordering: %+v", seen)
	}
}

func TestTexMetalHeightMapGrayscale(t *testing.T) {
	for _, pattern := range ListTexMetalPatterns() {
		t.Run(pattern, func(t *testing.T) {
			opts := DefaultTexMetalOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexMetalPattern(pattern)
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexMetal(opts)
			if err != nil {
				t.Fatalf("GenerateTexMetal(heightmap, %s) failed: %v", pattern, err)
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
			if maxVal-minVal < 25 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", pattern, minVal, maxVal)
			}
		})
	}
}

func TestTexMetalSeamlessTiling(t *testing.T) {
	cases := []struct {
		pattern TexMetalPattern
		maxMAE  float64
	}{
		{TexMetalBrushed, 0.05},
		{TexMetalDiamondPlate, 0.06},
		{TexMetalCorrugated, 0.06},
		{TexMetalRiveted, 0.08},
		{TexMetalHexMesh, 0.08},
	}
	for _, tc := range cases {
		t.Run(string(tc.pattern), func(t *testing.T) {
			opts := DefaultTexMetalOptions()
			opts.Width = 256
			opts.Height = 256
			opts.Pattern = tc.pattern
			opts.Scale = 8
			opts.Seed = 11

			p, err := tmtlResolveParams(opts)
			if err != nil {
				t.Fatalf("tmtlResolveParams failed: %v", err)
			}
			// Verify strict mathematical periodicity across u+1 and v+1.
			for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
				for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
					c0 := tmtlEval(p, u, v)
					cu := tmtlEval(p, u+1.0, v)
					cv := tmtlEval(p, u, v+1.0)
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

			// Verify pixel-level edge continuity across wrapped tile borders.
			img, _, err := GenerateTexMetal(opts)
			if err != nil {
				t.Fatalf("GenerateTexMetal failed: %v", err)
			}
			hMAE, vMAE := tmtlTestEdgeMAE(img)
			if hMAE > tc.maxMAE || vMAE > tc.maxMAE {
				t.Fatalf("%s edge seam MAE too large: horiz=%.4f vert=%.4f (max=%.4f)", tc.pattern, hMAE, vMAE, tc.maxMAE)
			}
		})
	}
}

func TestTexMetalWearVariation(t *testing.T) {
	base := DefaultTexMetalOptions()
	base.Width = 96
	base.Height = 96
	base.Pattern = TexMetalRiveted
	base.Preset = TexMetalCopper
	base.Seed = 17

	cleanOpts := base
	cleanOpts.Wear = 0.0
	cleanImg, _, err := GenerateTexMetal(cleanOpts)
	if err != nil {
		t.Fatalf("clean run failed: %v", err)
	}

	wornOpts := base
	wornOpts.Wear = 0.85
	wornImg, _, err := GenerateTexMetal(wornOpts)
	if err != nil {
		t.Fatalf("worn run failed: %v", err)
	}

	if bytes.Equal(cleanImg.Pix, wornImg.Pix) {
		t.Fatalf("expected wear=0.0 and wear=0.85 to produce different pixels")
	}

	diffSum := 0.0
	for i := 0; i < len(cleanImg.Pix); i += 4 {
		diffSum += math.Abs(float64(cleanImg.Pix[i]) - float64(wornImg.Pix[i]))
		diffSum += math.Abs(float64(cleanImg.Pix[i+1]) - float64(wornImg.Pix[i+1]))
		diffSum += math.Abs(float64(cleanImg.Pix[i+2]) - float64(wornImg.Pix[i+2]))
	}
	meanDiff := diffSum / float64(96*96*3)
	if meanDiff < 3.0 {
		t.Fatalf("expected visible wear difference, got mean channel diff %.3f", meanDiff)
	}
}

func TestTexMetalDeterminismAndSeeds(t *testing.T) {
	opts := DefaultTexMetalOptions()
	opts.Width = 96
	opts.Height = 64
	opts.Pattern = TexMetalCorrugated
	opts.Preset = TexMetalBrass
	opts.Scale = 6
	opts.Wear = 0.4
	opts.Seed = 42

	img1, rep1, err := GenerateTexMetal(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, rep2, err := GenerateTexMetal(opts)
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
	img3, _, err := GenerateTexMetal(opts2)
	if err != nil {
		t.Fatalf("seed 99 failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "metal.png")
	fileRep, err := GenerateTexMetalFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexMetalFile failed: %v", err)
	}
	if fileRep.Output != outPath || fileRep.Width != 96 || fileRep.Height != 64 || fileRep.Scale != 6 {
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

func TestTexMetalValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexMetalOptions)
	}{
		{"width too small", func(o *TexMetalOptions) { o.Width = 8 }},
		{"width too large", func(o *TexMetalOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexMetalOptions) { o.Height = 8 }},
		{"height too large", func(o *TexMetalOptions) { o.Height = 8192 }},
		{"bad pattern", func(o *TexMetalOptions) { o.Pattern = "woven" }},
		{"bad preset", func(o *TexMetalOptions) { o.Preset = "gold" }},
		{"scale too small", func(o *TexMetalOptions) { o.Scale = 1 }},
		{"scale negative", func(o *TexMetalOptions) { o.Scale = -4 }},
		{"scale too large", func(o *TexMetalOptions) { o.Scale = 128 }},
		{"wear negative", func(o *TexMetalOptions) { o.Wear = -0.1 }},
		{"wear too large", func(o *TexMetalOptions) { o.Wear = 1.5 }},
		{"wear NaN", func(o *TexMetalOptions) { o.Wear = math.NaN() }},
		{"wear Inf", func(o *TexMetalOptions) { o.Wear = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMetalOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexMetal(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexMetalFile("", DefaultTexMetalOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tmtlTestEdgeMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	hSum := 0.0
	for y := range h {
		oL := y * img.Stride
		oR := y*img.Stride + (w-1)*4
		hSum += math.Abs(float64(img.Pix[oL+0]) - float64(img.Pix[oR+0]))
		hSum += math.Abs(float64(img.Pix[oL+1]) - float64(img.Pix[oR+1]))
		hSum += math.Abs(float64(img.Pix[oL+2]) - float64(img.Pix[oR+2]))
	}
	horizMAE = hSum / (3.0 * 255.0 * float64(h))

	vSum := 0.0
	botRow := (h - 1) * img.Stride
	for x := range w {
		oT := x * 4
		oB := botRow + x*4
		vSum += math.Abs(float64(img.Pix[oT+0]) - float64(img.Pix[oB+0]))
		vSum += math.Abs(float64(img.Pix[oT+1]) - float64(img.Pix[oB+1]))
		vSum += math.Abs(float64(img.Pix[oT+2]) - float64(img.Pix[oB+2]))
	}
	vertMAE = vSum / (3.0 * 255.0 * float64(w))
	return horizMAE, vertMAE
}
