package mediatexspecaa

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexSnowModesAndSeamlessTiling(t *testing.T) {
	modes := []TexSnowMode{TexSnowPowder, TexSnowDrifts, TexSnowPacked, TexSnowSlush}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSnowOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexSnow(opts)
			if err != nil {
				t.Fatalf("GenerateTexSnow(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexSnowPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.15 || rep.MeanLuminance >= 0.99 {
				t.Fatalf("expected realistic snow luminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tsnwSeamMAE(img)
			if hDiff > 0.10 || vDiff > 0.10 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.10 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare seam MAE against interior adjacent column MAE.
			interiorH := 0.0
			for y := range 128 {
				oA := y*img.Stride + 63*4
				oB := y*img.Stride + 64*4
				interiorH += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
				interiorH += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
				interiorH += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
			}
			interiorH /= 3.0 * 255.0 * 128.0
			if hDiff > interiorH*3.0+0.025 {
				t.Fatalf("%s horizontal seam discontinuity: edge=%f interior=%f", mode, hDiff, interiorH)
			}
		})
	}
}

func TestTexSnowPresetsDistinct(t *testing.T) {
	presets := []TexSnowPreset{
		TexSnowPresetAlpineBlue,
		TexSnowPresetSunsetPink,
		TexSnowPresetOvercastGray,
		TexSnowPresetArcticTeal,
		TexSnowPresetUrbanSlush,
	}
	seen := make(map[TexSnowPreset][]byte, len(presets))
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexSnowOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = preset
			opts.Sparkle = 0
			opts.SparkleSet = true

			img, rep, err := GenerateTexSnow(opts)
			if err != nil {
				t.Fatalf("GenerateTexSnow(preset=%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("expected preset %q in report, got %q", preset, rep.Preset)
			}
			if rep.SeamlessEdgeDiff > 0.10 {
				t.Fatalf("preset %s seamless edge diff too high: %f", preset, rep.SeamlessEdgeDiff)
			}
			for prev, pix := range seen {
				if bytes.Equal(pix, img.Pix) {
					t.Fatalf("presets %s and %s produced identical pixels", prev, preset)
				}
			}
			seen[preset] = append([]byte(nil), img.Pix...)
		})
	}
}

func TestTexSnowHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexSnowMode{TexSnowPowder, TexSnowDrifts, TexSnowPacked, TexSnowSlush}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexSnowOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexSnow(opts)
			if err != nil {
				t.Fatalf("GenerateTexSnow(%s, heightMap): %v", mode, err)
			}
			if !rep.HeightMap {
				t.Fatalf("expected HeightMap=true in report")
			}

			var minV uint8 = 255
			var maxV uint8 = 0
			for i := 0; i < len(img.Pix); i += 4 {
				r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
				if r != g || g != b {
					t.Fatalf("%s heightmap pixel not grayscale: rgb=(%d,%d,%d)", mode, r, g, b)
				}
				if a != 255 {
					t.Fatalf("%s heightmap pixel alpha expected 255, got %d", mode, a)
				}
				if r < minV {
					minV = r
				}
				if r > maxV {
					maxV = r
				}
			}
			if int(maxV)-int(minV) < 80 {
				t.Fatalf("%s heightmap expected broad dynamic range, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.10 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexSnowSparkleControl(t *testing.T) {
	noSparkle := DefaultTexSnowOptions()
	noSparkle.Width = 96
	noSparkle.Height = 96
	noSparkle.Sparkle = 0.0
	noSparkle.SparkleSet = true

	imgNone, repNone, err := GenerateTexSnow(noSparkle)
	if err != nil {
		t.Fatalf("sparkle=0: %v", err)
	}
	if repNone.SparklePixels != 0 {
		t.Fatalf("expected SparklePixels == 0 for sparkle=0, got %d", repNone.SparklePixels)
	}

	highSparkle := noSparkle
	highSparkle.Sparkle = 0.8
	highSparkle.SparkleSet = true

	imgHigh, repHigh, err := GenerateTexSnow(highSparkle)
	if err != nil {
		t.Fatalf("sparkle=0.8: %v", err)
	}
	if repHigh.SparklePixels <= 0 {
		t.Fatalf("expected SparklePixels > 0 for sparkle=0.8, got %d", repHigh.SparklePixels)
	}
	if bytes.Equal(imgNone.Pix, imgHigh.Pix) {
		t.Fatalf("expected sparkle=0.8 to differ from sparkle=0")
	}
}

func TestTexSnowDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexSnowOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexSnowDrifts
	opts.Preset = TexSnowPresetSunsetPink
	opts.Seed = 42

	imgA, repA, err := GenerateTexSnow(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexSnow(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexSnow(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "snow.png")
	fileRep, err := GenerateTexSnowFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSnowFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexSnowInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexSnowOptions)
	}{
		{"unknown-mode", func(o *TexSnowOptions) { o.Mode = "blizzard" }},
		{"unknown-preset", func(o *TexSnowOptions) { o.Preset = "neon" }},
		{"width-small", func(o *TexSnowOptions) { o.Width = 8 }},
		{"width-large", func(o *TexSnowOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexSnowOptions) { o.Height = 4 }},
		{"height-large", func(o *TexSnowOptions) { o.Height = 5000 }},
		{"scale-low", func(o *TexSnowOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexSnowOptions) { o.Scale = 64 }},
		{"sparkle-neg", func(o *TexSnowOptions) { o.Sparkle = -0.1; o.SparkleSet = true }},
		{"sparkle-high", func(o *TexSnowOptions) { o.Sparkle = 1.5; o.SparkleSet = true }},
		{"sparkle-nan", func(o *TexSnowOptions) { o.Sparkle = math.NaN(); o.SparkleSet = true }},
		{"depth-low", func(o *TexSnowOptions) { o.Depth = 0.01 }},
		{"depth-high", func(o *TexSnowOptions) { o.Depth = 1.5 }},
		{"depth-inf", func(o *TexSnowOptions) { o.Depth = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSnowOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexSnow(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexSnowFile("", DefaultTexSnowOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
