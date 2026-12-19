package mediatexheight2normal

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexFurModesAndSeamlessTiling(t *testing.T) {
	modes := []TexFurMode{TexFurPelt, TexFurTiger, TexFurLeopard, TexFurWool}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexFurOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexFur(opts)
			if err != nil {
				t.Fatalf("GenerateTexFur(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(TexFurTimberWolf) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.96 {
				t.Fatalf("expected realistic MeanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on albedo output.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tfurSeamMAE(img)
			if hDiff > 0.16 || vDiff > 0.16 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.16 {
				t.Fatalf("%s report SeamlessEdgeDiff too high: %f", mode, rep.SeamlessEdgeDiff)
			}

			// Compare seam MAE against interior adjacent column/row MAE.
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

			interiorV := 0.0
			rowA := 63 * img.Stride
			rowB := 64 * img.Stride
			for x := range 128 {
				oA := rowA + x*4
				oB := rowB + x*4
				interiorV += math.Abs(float64(img.Pix[oA+0]) - float64(img.Pix[oB+0]))
				interiorV += math.Abs(float64(img.Pix[oA+1]) - float64(img.Pix[oB+1]))
				interiorV += math.Abs(float64(img.Pix[oA+2]) - float64(img.Pix[oB+2]))
			}
			interiorV /= 3.0 * 255.0 * 128.0
			if vDiff > interiorV*3.0+0.025 {
				t.Fatalf("%s vertical seam discontinuity: edge=%f interior=%f", mode, vDiff, interiorV)
			}
		})
	}
}

func TestTexFurPresetsDistinct(t *testing.T) {
	presets := []TexFurPreset{
		TexFurTimberWolf,
		TexFurGrizzlyBrown,
		TexFurArcticWhite,
		TexFurBengalOrange,
		TexFurSavannaGold,
		TexFurCreamWool,
	}
	images := make([][]byte, len(presets))
	for i, preset := range presets {
		opts := DefaultTexFurOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Mode = TexFurPelt
		opts.Preset = preset
		opts.Scale = 6

		img, rep, err := GenerateTexFur(opts)
		if err != nil {
			t.Fatalf("GenerateTexFur(preset=%s): %v", preset, err)
		}
		if rep.Preset != string(preset) {
			t.Fatalf("expected preset %s in report, got %s", preset, rep.Preset)
		}
		if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.96 {
			t.Fatalf("preset %s unexpected MeanLuminance: %f", preset, rep.MeanLuminance)
		}
		images[i] = img.Pix
	}

	for i := range presets {
		for j := i + 1; j < len(presets); j++ {
			if bytes.Equal(images[i], images[j]) {
				t.Fatalf("presets %s and %s produced identical images", presets[i], presets[j])
			}
		}
	}
}

func TestTexFurHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexFurMode{TexFurPelt, TexFurTiger, TexFurLeopard, TexFurWool}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexFurOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Scale = 6
			opts.HeightMap = true

			img, rep, err := GenerateTexFur(opts)
			if err != nil {
				t.Fatalf("GenerateTexFur(%s, heightmap): %v", mode, err)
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
			if maxV-minV < 60 {
				t.Fatalf("%s heightmap expected meaningful relief range, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.16 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexFurWaveVariation(t *testing.T) {
	for _, mode := range []TexFurMode{TexFurPelt, TexFurWool} {
		t.Run(string(mode), func(t *testing.T) {
			straight := DefaultTexFurOptions()
			straight.Width = 96
			straight.Height = 96
			straight.Mode = mode
			straight.Scale = 6
			straight.Wave = 0.0

			imgStraight, _, err := GenerateTexFur(straight)
			if err != nil {
				t.Fatalf("straight %s: %v", mode, err)
			}

			wavy := straight
			wavy.Wave = 0.90
			imgWavy, repWavy, err := GenerateTexFur(wavy)
			if err != nil {
				t.Fatalf("wavy %s: %v", mode, err)
			}

			if bytes.Equal(imgStraight.Pix, imgWavy.Pix) {
				t.Fatalf("expected Wave variation to alter %s output pixels", mode)
			}
			if repWavy.SeamlessEdgeDiff > 0.18 {
				t.Fatalf("wavy %s seamless edge diff too high: %f", mode, repWavy.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexFurDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexFurOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexFurLeopard
	opts.Preset = TexFurSavannaGold
	opts.Seed = 42

	imgA, repA, err := GenerateTexFur(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexFur(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexFur(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "fur.png")
	fileRep, err := GenerateTexFurFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFurFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexFurInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexFurOptions)
	}{
		{"unknown-mode", func(o *TexFurOptions) { o.Mode = "feathers" }},
		{"unknown-preset", func(o *TexFurOptions) { o.Preset = "neon-pink" }},
		{"width-small", func(o *TexFurOptions) { o.Width = 16 }},
		{"width-large", func(o *TexFurOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexFurOptions) { o.Height = 16 }},
		{"height-large", func(o *TexFurOptions) { o.Height = 5000 }},
		{"scale-small", func(o *TexFurOptions) { o.Scale = 1 }},
		{"scale-neg", func(o *TexFurOptions) { o.Scale = -2 }},
		{"scale-large", func(o *TexFurOptions) { o.Scale = 64 }},
		{"density-low", func(o *TexFurOptions) { o.Density = 0.05 }},
		{"density-high", func(o *TexFurOptions) { o.Density = 1.2 }},
		{"density-nan", func(o *TexFurOptions) { o.Density = math.NaN() }},
		{"wave-neg", func(o *TexFurOptions) { o.Wave = -0.1 }},
		{"wave-high", func(o *TexFurOptions) { o.Wave = 1.5 }},
		{"wave-inf", func(o *TexFurOptions) { o.Wave = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexFurOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexFur(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexFurFile("", DefaultTexFurOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
