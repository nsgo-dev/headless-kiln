package mediatrimsheet

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWoodParsers(t *testing.T) {
	patterns := ListTexWoodPatterns()
	if len(patterns) != 4 {
		t.Fatalf("expected 4 patterns, got %d: %v", len(patterns), patterns)
	}
	for _, name := range patterns {
		parsed, err := ParseTexWoodPattern("  " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexWoodPattern(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexWoodPattern(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexWoodPattern("bark"); err == nil {
		t.Fatalf("expected error for unknown pattern")
	}

	presets := ListTexWoodPresets()
	if len(presets) != 6 {
		t.Fatalf("expected 6 presets, got %d: %v", len(presets), presets)
	}
	for _, name := range presets {
		parsed, err := ParseTexWoodPreset(" " + name + " ")
		if err != nil {
			t.Fatalf("ParseTexWoodPreset(%q) failed: %v", name, err)
		}
		if string(parsed) != name {
			t.Fatalf("ParseTexWoodPreset(%q) = %q", name, parsed)
		}
	}
	if _, err := ParseTexWoodPreset("bamboo"); err == nil {
		t.Fatalf("expected error for unknown preset")
	}
}

func TestTexWoodAllPatterns(t *testing.T) {
	for _, name := range ListTexWoodPatterns() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexWoodOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Pattern = TexWoodPattern(name)
			opts.Seed = 7

			img, report, err := GenerateTexWood(opts)
			if err != nil {
				t.Fatalf("GenerateTexWood(%s) failed: %v", name, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected image bounds: %v", img.Bounds())
			}
			if report.Pattern != name || report.Preset != string(TexWoodOak) || report.HeightMap {
				t.Fatalf("unexpected report: %+v", report)
			}
			if report.MeanLuminance <= 0.05 || report.MeanLuminance >= 0.95 {
				t.Fatalf("%s unexpected mean luminance: %.4f", name, report.MeanLuminance)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("%s expected visible texture contrast, got %.6f", name, report.ContrastStdDev)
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

func TestTexWoodAllPresets(t *testing.T) {
	seen := make(map[string]float64, 6)
	var prevPix []byte
	for _, name := range ListTexWoodPresets() {
		t.Run(name, func(t *testing.T) {
			opts := DefaultTexWoodOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexWoodGrain
			opts.Preset = TexWoodPreset(name)
			opts.Seed = 3

			img, report, err := GenerateTexWood(opts)
			if err != nil {
				t.Fatalf("GenerateTexWood(preset=%s) failed: %v", name, err)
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

	// Sanity check relative brightness of species presets: pine > oak > walnut > ebony.
	if !(seen["pine"] > seen["oak"] && seen["oak"] > seen["walnut"] && seen["walnut"] > seen["ebony"]) {
		t.Fatalf("unexpected preset luminance ordering: %+v", seen)
	}
}

func TestTexWoodHeightMapGrayscale(t *testing.T) {
	for _, pattern := range ListTexWoodPatterns() {
		t.Run(pattern, func(t *testing.T) {
			opts := DefaultTexWoodOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = TexWoodPattern(pattern)
			opts.HeightMap = true
			opts.Seed = 5

			img, report, err := GenerateTexWood(opts)
			if err != nil {
				t.Fatalf("GenerateTexWood(heightmap, %s) failed: %v", pattern, err)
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
			if maxVal-minVal < 20 {
				t.Fatalf("%s heightmap dynamic range too narrow: min=%d max=%d", pattern, minVal, maxVal)
			}
		})
	}
}

func TestTexWoodSeamlessTiling(t *testing.T) {
	cases := []struct {
		pattern TexWoodPattern
		maxMAE  float64
	}{
		{TexWoodGrain, 0.04},
		{TexWoodPlanks, 0.12},
		{TexWoodHerringbone, 0.12},
	}
	for _, tc := range cases {
		t.Run(string(tc.pattern), func(t *testing.T) {
			opts := DefaultTexWoodOptions()
			opts.Width = 256
			opts.Height = 256
			opts.Pattern = tc.pattern
			opts.Seed = 11

			p, err := twodResolveParams(opts)
			if err != nil {
				t.Fatalf("twodResolveParams failed: %v", err)
			}
			// Verify strict mathematical periodicity across u+1 and v+1.
			for _, u := range []float64{0.003, 0.17, 0.5, 0.83, 0.997} {
				for _, v := range []float64{0.004, 0.23, 0.51, 0.77, 0.996} {
					c0 := twodEval(p, u, v)
					cu := twodEval(p, u+1.0, v)
					cv := twodEval(p, u, v+1.0)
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
			img, _, err := GenerateTexWood(opts)
			if err != nil {
				t.Fatalf("GenerateTexWood failed: %v", err)
			}
			hMAE, vMAE := twodTestEdgeMAE(img)
			if hMAE > tc.maxMAE || vMAE > tc.maxMAE {
				t.Fatalf("%s edge seam MAE too large: horiz=%.4f vert=%.4f (max=%.4f)", tc.pattern, hMAE, vMAE, tc.maxMAE)
			}
		})
	}
}

func TestTexWoodDeterminismAndSeeds(t *testing.T) {
	opts := DefaultTexWoodOptions()
	opts.Width = 96
	opts.Height = 64
	opts.Pattern = TexWoodPlanks
	opts.Preset = TexWoodWalnut
	opts.Seed = 42

	img1, rep1, err := GenerateTexWood(opts)
	if err != nil {
		t.Fatalf("run 1 failed: %v", err)
	}
	img2, rep2, err := GenerateTexWood(opts)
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
	img3, _, err := GenerateTexWood(opts2)
	if err != nil {
		t.Fatalf("seed 99 failed: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seeds to produce different pixels")
	}

	dir := t.TempDir()
	outPath := filepath.Join(dir, "nested", "wood.png")
	fileRep, err := GenerateTexWoodFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexWoodFile failed: %v", err)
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

func TestTexWoodValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexWoodOptions)
	}{
		{"width too small", func(o *TexWoodOptions) { o.Width = 8 }},
		{"width too large", func(o *TexWoodOptions) { o.Width = 8192 }},
		{"height too small", func(o *TexWoodOptions) { o.Height = 8 }},
		{"height too large", func(o *TexWoodOptions) { o.Height = 8192 }},
		{"bad pattern", func(o *TexWoodOptions) { o.Pattern = "parquet" }},
		{"bad preset", func(o *TexWoodOptions) { o.Preset = "mahogany" }},
		{"planks-x negative", func(o *TexWoodOptions) { o.PlanksX = -1 }},
		{"planks-x too large", func(o *TexWoodOptions) { o.PlanksX = 64 }},
		{"planks-y negative", func(o *TexWoodOptions) { o.PlanksY = -1 }},
		{"planks-y too large", func(o *TexWoodOptions) { o.PlanksY = 128 }},
		{"rings too small", func(o *TexWoodOptions) { o.RingScale = 0.5 }},
		{"rings too large", func(o *TexWoodOptions) { o.RingScale = 150.0 }},
		{"rings NaN", func(o *TexWoodOptions) { o.RingScale = math.NaN() }},
		{"distortion negative", func(o *TexWoodOptions) { o.Distortion = -0.5 }},
		{"distortion too large", func(o *TexWoodOptions) { o.Distortion = 25.0 }},
		{"distortion Inf", func(o *TexWoodOptions) { o.Distortion = math.Inf(1) }},
		{"seam negative", func(o *TexWoodOptions) { o.SeamWidth = -0.01 }},
		{"seam too large", func(o *TexWoodOptions) { o.SeamWidth = 0.5 }},
		{"bad earlywood hex", func(o *TexWoodOptions) { o.EarlywoodColor = "not-hex" }},
		{"bad latewood hex", func(o *TexWoodOptions) { o.LatewoodColor = "#12345" }},
		{"bad seam hex", func(o *TexWoodOptions) { o.SeamColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWoodOptions()
			tc.mod(&opts)
			if _, _, err := GenerateTexWood(opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexWoodFile("", DefaultTexWoodOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func twodTestEdgeMAE(img *image.NRGBA) (horizMAE, vertMAE float64) {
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
