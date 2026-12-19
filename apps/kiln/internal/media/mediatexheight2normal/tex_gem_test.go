package mediatexheight2normal

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexGemModesAndSeamlessTiling(t *testing.T) {
	modes := []TexGemMode{TexGemFaceted, TexGemGeode, TexGemOpal, TexGemMana}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGemOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 8

			img, rep, err := GenerateTexGem(opts)
			if err != nil {
				t.Fatalf("GenerateTexGem(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexGemPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 8 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.99 {
				t.Fatalf("expected non-trivial mean luminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tgemSeamMAE(img)
			if hDiff > 0.14 || vDiff > 0.14 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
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

func TestTexGemAllPresetsDistinct(t *testing.T) {
	presets := []TexGemPreset{
		TexGemAmethyst,
		TexGemRuby,
		TexGemEmerald,
		TexGemSapphire,
		TexGemCitrine,
		TexGemObsidianPrism,
	}

	rendered := make(map[TexGemPreset][]byte, len(presets))
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexGemOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Preset = preset

			img, rep, err := GenerateTexGem(opts)
			if err != nil {
				t.Fatalf("GenerateTexGem(%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("expected report preset %s, got %s", preset, rep.Preset)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.99 {
				t.Fatalf("expected non-trivial mean luminance for %s, got %f", preset, rep.MeanLuminance)
			}
			rendered[preset] = img.Pix
		})
	}

	for i := 0; i < len(presets); i++ {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(rendered[presets[i]], rendered[presets[j]]) {
				t.Fatalf("expected presets %s and %s to produce distinct textures", presets[i], presets[j])
			}
		}
	}
}

func TestTexGemHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexGemMode{TexGemFaceted, TexGemGeode, TexGemOpal, TexGemMana}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGemOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexGem(opts)
			if err != nil {
				t.Fatalf("GenerateTexGem(%s, heightMap): %v", mode, err)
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
				t.Fatalf("%s heightmap expected measurable contrast, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexGemSparkleAndEdgeGlowVariation(t *testing.T) {
	modes := []TexGemMode{TexGemFaceted, TexGemGeode, TexGemOpal, TexGemMana}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			lowSparkle := DefaultTexGemOptions()
			lowSparkle.Width = 64
			lowSparkle.Height = 64
			lowSparkle.Mode = mode
			lowSparkle.Sparkle = 0.0
			lowSparkle.SparkleSet = true

			highSparkle := lowSparkle
			highSparkle.Sparkle = 1.0

			imgLowS, repLowS, err := GenerateTexGem(lowSparkle)
			if err != nil {
				t.Fatalf("low sparkle: %v", err)
			}
			imgHighS, repHighS, err := GenerateTexGem(highSparkle)
			if err != nil {
				t.Fatalf("high sparkle: %v", err)
			}
			if repLowS.Sparkle != 0 || repHighS.Sparkle != 1 {
				t.Fatalf("unexpected sparkle report values: low=%f high=%f", repLowS.Sparkle, repHighS.Sparkle)
			}
			if bytes.Equal(imgLowS.Pix, imgHighS.Pix) {
				t.Fatalf("%s: expected sparkle 0 vs 1 to change pixels", mode)
			}
			if repHighS.MeanLuminance <= repLowS.MeanLuminance {
				t.Fatalf("%s: expected higher sparkle to increase MeanLuminance, got low=%f high=%f",
					mode, repLowS.MeanLuminance, repHighS.MeanLuminance)
			}

			lowEdge := DefaultTexGemOptions()
			lowEdge.Width = 64
			lowEdge.Height = 64
			lowEdge.Mode = mode
			lowEdge.EdgeGlow = 0.0
			lowEdge.EdgeGlowSet = true

			highEdge := lowEdge
			highEdge.EdgeGlow = 1.0

			imgLowE, repLowE, err := GenerateTexGem(lowEdge)
			if err != nil {
				t.Fatalf("low edge-glow: %v", err)
			}
			imgHighE, repHighE, err := GenerateTexGem(highEdge)
			if err != nil {
				t.Fatalf("high edge-glow: %v", err)
			}
			if repLowE.EdgeGlow != 0 || repHighE.EdgeGlow != 1 {
				t.Fatalf("unexpected edgeGlow report values: low=%f high=%f", repLowE.EdgeGlow, repHighE.EdgeGlow)
			}
			if bytes.Equal(imgLowE.Pix, imgHighE.Pix) {
				t.Fatalf("%s: expected edge-glow 0 vs 1 to change pixels", mode)
			}
			if repHighE.MeanLuminance <= repLowE.MeanLuminance {
				t.Fatalf("%s: expected higher edge-glow to increase MeanLuminance, got low=%f high=%f",
					mode, repLowE.MeanLuminance, repHighE.MeanLuminance)
			}
		})
	}
}

func TestTexGemDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexGemOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexGem(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexGem(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexGem(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "amethyst.png")
	fileRep, err := GenerateTexGemFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexGemFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexGemInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexGemOptions)
	}{
		{"unknown-mode", func(o *TexGemOptions) { o.Mode = "diamond" }},
		{"unknown-preset", func(o *TexGemOptions) { o.Preset = "topaz" }},
		{"width-small", func(o *TexGemOptions) { o.Width = 8 }},
		{"width-large", func(o *TexGemOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexGemOptions) { o.Height = 4 }},
		{"height-large", func(o *TexGemOptions) { o.Height = 5000 }},
		{"scale-one", func(o *TexGemOptions) { o.Scale = 1 }},
		{"scale-neg", func(o *TexGemOptions) { o.Scale = -2 }},
		{"scale-large", func(o *TexGemOptions) { o.Scale = 64 }},
		{"sparkle-neg", func(o *TexGemOptions) { o.Sparkle = -0.1; o.SparkleSet = true }},
		{"sparkle-high", func(o *TexGemOptions) { o.Sparkle = 1.5; o.SparkleSet = true }},
		{"sparkle-nan", func(o *TexGemOptions) { o.Sparkle = math.NaN(); o.SparkleSet = true }},
		{"edge-glow-neg", func(o *TexGemOptions) { o.EdgeGlow = -0.1; o.EdgeGlowSet = true }},
		{"edge-glow-high", func(o *TexGemOptions) { o.EdgeGlow = 1.2; o.EdgeGlowSet = true }},
		{"edge-glow-inf", func(o *TexGemOptions) { o.EdgeGlow = math.Inf(1); o.EdgeGlowSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexGemOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexGem(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexGemFile("", DefaultTexGemOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
