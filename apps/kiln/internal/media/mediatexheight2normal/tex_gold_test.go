package mediatexheight2normal

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexGoldModesAndSeamlessTiling(t *testing.T) {
	modes := []TexGoldMode{TexGoldHammered, TexGoldFiligree, TexGoldCoins, TexGoldDamascus}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGoldOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 6

			img, rep, err := GenerateTexGold(opts)
			if err != nil {
				t.Fatalf("GenerateTexGold(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexGoldPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 6 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.08 || rep.MeanLuminance >= 0.96 {
				t.Fatalf("expected realistic metallic luminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha on all pixels.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tgldSeamMAE(img)
			if hDiff > 0.12 || vDiff > 0.12 {
				t.Fatalf("%s wrap seam too high: horiz=%f vert=%f", mode, hDiff, vDiff)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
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

func TestTexGoldPresetsDistinct(t *testing.T) {
	presets := []TexGoldPreset{
		TexGoldPresetRoyalGold,
		TexGoldPresetAntiqueBronze,
		TexGoldPresetRoseGold,
		TexGoldPresetSterlingSilver,
		TexGoldPresetDamascusSteel,
		TexGoldPresetEldoradoJade,
	}
	seen := make(map[TexGoldPreset][]byte, len(presets))
	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexGoldOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Mode = TexGoldFiligree
			opts.Preset = preset

			img, rep, err := GenerateTexGold(opts)
			if err != nil {
				t.Fatalf("GenerateTexGold(preset=%s): %v", preset, err)
			}
			if rep.Preset != string(preset) {
				t.Fatalf("expected preset %q in report, got %q", preset, rep.Preset)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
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

func TestTexGoldHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexGoldMode{TexGoldHammered, TexGoldFiligree, TexGoldCoins, TexGoldDamascus}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexGoldOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.Scale = 6
			opts.HeightMap = true

			img, rep, err := GenerateTexGold(opts)
			if err != nil {
				t.Fatalf("GenerateTexGold(%s, heightMap): %v", mode, err)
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
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexGoldTarnishDarkensLuminance(t *testing.T) {
	modes := []TexGoldMode{TexGoldHammered, TexGoldFiligree, TexGoldCoins, TexGoldDamascus}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			clean := DefaultTexGoldOptions()
			clean.Width = 96
			clean.Height = 96
			clean.Mode = mode
			clean.Tarnish = 0.0

			imgClean, repClean, err := GenerateTexGold(clean)
			if err != nil {
				t.Fatalf("tarnish=0: %v", err)
			}

			aged := clean
			aged.Tarnish = 0.85

			imgAged, repAged, err := GenerateTexGold(aged)
			if err != nil {
				t.Fatalf("tarnish=0.85: %v", err)
			}
			if repAged.MeanLuminance >= repClean.MeanLuminance {
				t.Fatalf("%s: expected tarnish=0.85 to darken luminance (clean=%.6f, aged=%.6f)",
					mode, repClean.MeanLuminance, repAged.MeanLuminance)
			}
			if bytes.Equal(imgClean.Pix, imgAged.Pix) {
				t.Fatalf("%s: expected tarnish=0.85 to differ from tarnish=0", mode)
			}
		})
	}
}

func TestTexGoldDeterminismSeedAndFileOutput(t *testing.T) {
	opts := DefaultTexGoldOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Mode = TexGoldCoins
	opts.Preset = TexGoldPresetAntiqueBronze
	opts.Seed = 42

	imgA, repA, err := GenerateTexGold(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexGold(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexGold(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "gold.png")
	fileRep, err := GenerateTexGoldFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexGoldFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexGoldInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexGoldOptions)
	}{
		{"unknown-mode", func(o *TexGoldOptions) { o.Mode = "bullion" }},
		{"unknown-preset", func(o *TexGoldOptions) { o.Preset = "platinum-neon" }},
		{"width-small", func(o *TexGoldOptions) { o.Width = 16 }},
		{"width-large", func(o *TexGoldOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexGoldOptions) { o.Height = 8 }},
		{"height-large", func(o *TexGoldOptions) { o.Height = 5000 }},
		{"scale-low", func(o *TexGoldOptions) { o.Scale = 1 }},
		{"scale-large", func(o *TexGoldOptions) { o.Scale = 64 }},
		{"tarnish-neg", func(o *TexGoldOptions) { o.Tarnish = -0.1 }},
		{"tarnish-high", func(o *TexGoldOptions) { o.Tarnish = 1.5 }},
		{"tarnish-nan", func(o *TexGoldOptions) { o.Tarnish = math.NaN() }},
		{"tarnish-inf", func(o *TexGoldOptions) { o.Tarnish = math.Inf(1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexGoldOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexGold(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexGoldFile("", DefaultTexGoldOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
