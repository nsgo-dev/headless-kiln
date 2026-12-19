package mediatexsandstone

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexPlasterModesAndSeamlessTiling(t *testing.T) {
	modes := []TexPlasterMode{TexPlasterStucco, TexPlasterAdobe, TexPlasterDrywall, TexPlasterPeeling}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPlasterOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Mode = mode
			opts.Scale = 4

			img, rep, err := GenerateTexPlaster(opts)
			if err != nil {
				t.Fatalf("GenerateTexPlaster(%s): %v", mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("unexpected bounds %v", img.Bounds())
			}
			if rep.Mode != string(mode) || rep.Preset != string(DefaultTexPlasterPreset) ||
				rep.Width != 128 || rep.Height != 128 || rep.Scale != 4 || rep.HeightMap {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MeanLuminance <= 0.1 || rep.MeanLuminance >= 0.99 {
				t.Fatalf("expected non-trivial MeanLuminance for %s, got %f", mode, rep.MeanLuminance)
			}

			// Verify opaque alpha across all pixels.
			for i := 3; i < len(img.Pix); i += 4 {
				if img.Pix[i] != 255 {
					t.Fatalf("%s: expected opaque alpha 255, got %d", mode, img.Pix[i])
				}
			}

			// Verify seamless wrap continuity at left/right and top/bottom borders.
			hDiff, vDiff := tplsSeamMAE(img)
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

func TestTexPlasterPresetsDistinct(t *testing.T) {
	presets := []TexPlasterPreset{
		TexPlasterWarmCream,
		TexPlasterTerracottaAdobe,
		TexPlasterSageStucco,
		TexPlasterAgedOchre,
		TexPlasterHauntedTeal,
		TexPlasterGalleryWhite,
	}

	seen := make(map[string][]byte, len(presets))
	lumas := make(map[TexPlasterPreset]float64, len(presets))
	for _, preset := range presets {
		opts := DefaultTexPlasterOptions()
		opts.Width = 64
		opts.Height = 64
		opts.Preset = preset

		img, rep, err := GenerateTexPlaster(opts)
		if err != nil {
			t.Fatalf("GenerateTexPlaster(preset=%s): %v", preset, err)
		}
		if rep.Preset != string(preset) {
			t.Fatalf("unexpected preset in report: %+v", rep)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("presets %s and %s produced identical images", prevName, preset)
			}
		}
		seen[string(preset)] = append([]byte(nil), img.Pix...)
		lumas[preset] = rep.MeanLuminance
	}

	// Gallery white should be noticeably brighter than haunted teal.
	if lumas[TexPlasterGalleryWhite] <= lumas[TexPlasterHauntedTeal]+0.30 {
		t.Fatalf("expected gallery-white (%.3f) much brighter than haunted-teal (%.3f)",
			lumas[TexPlasterGalleryWhite], lumas[TexPlasterHauntedTeal])
	}
}

func TestTexPlasterHeightMapGrayscaleInvariant(t *testing.T) {
	modes := []TexPlasterMode{TexPlasterStucco, TexPlasterAdobe, TexPlasterDrywall, TexPlasterPeeling}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexPlasterOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Mode = mode
			opts.HeightMap = true

			img, rep, err := GenerateTexPlaster(opts)
			if err != nil {
				t.Fatalf("GenerateTexPlaster(%s, heightmap): %v", mode, err)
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
			if int(maxV)-int(minV) < 40 {
				t.Fatalf("%s heightmap expected meaningful dynamic range, got min=%d max=%d", mode, minV, maxV)
			}
			if rep.SeamlessEdgeDiff > 0.14 {
				t.Fatalf("%s heightmap seamless edge diff too high: %f", mode, rep.SeamlessEdgeDiff)
			}
		})
	}
}

func TestTexPlasterDamageVariation(t *testing.T) {
	modes := []TexPlasterMode{TexPlasterStucco, TexPlasterAdobe, TexPlasterDrywall, TexPlasterPeeling}
	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			clean := DefaultTexPlasterOptions()
			clean.Width = 64
			clean.Height = 64
			clean.Mode = mode
			clean.Damage = 0.0
			clean.DamageSet = true

			damaged := clean
			damaged.Damage = 0.85

			imgClean, _, err := GenerateTexPlaster(clean)
			if err != nil {
				t.Fatalf("clean: %v", err)
			}
			imgDamaged, _, err := GenerateTexPlaster(damaged)
			if err != nil {
				t.Fatalf("damaged: %v", err)
			}
			if bytes.Equal(imgClean.Pix, imgDamaged.Pix) {
				t.Fatalf("%s: expected damage=0.85 to differ from damage=0.0", mode)
			}

			// Also verify heightmap changes with damage (cracks / peeling lower height).
			clean.HeightMap = true
			damaged.HeightMap = true
			_, repCleanH, err := GenerateTexPlaster(clean)
			if err != nil {
				t.Fatalf("clean heightmap: %v", err)
			}
			_, repDamagedH, err := GenerateTexPlaster(damaged)
			if err != nil {
				t.Fatalf("damaged heightmap: %v", err)
			}
			if repDamagedH.MeanLuminance >= repCleanH.MeanLuminance {
				t.Fatalf("%s: expected higher damage to lower mean height: clean=%.4f damaged=%.4f",
					mode, repCleanH.MeanLuminance, repDamagedH.MeanLuminance)
			}
		})
	}
}

func TestTexPlasterDeterminismSeedRoughnessAndFileOutput(t *testing.T) {
	opts := DefaultTexPlasterOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Seed = 42

	imgA, repA, err := GenerateTexPlaster(opts)
	if err != nil {
		t.Fatalf("run A: %v", err)
	}
	imgB, repB, err := GenerateTexPlaster(opts)
	if err != nil {
		t.Fatalf("run B: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical calls")
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	imgC, _, err := GenerateTexPlaster(optsDiffSeed)
	if err != nil {
		t.Fatalf("run C: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seeds to produce different textures")
	}

	// Explicit Roughness=0 differs from default Roughness=0.4 when RoughnessSet is true.
	optsSmooth := opts
	optsSmooth.Roughness = 0.0
	optsSmooth.RoughnessSet = true
	imgSmooth, _, err := GenerateTexPlaster(optsSmooth)
	if err != nil {
		t.Fatalf("roughness=0: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgSmooth.Pix) {
		t.Fatalf("expected roughness=0 to differ from default roughness")
	}

	outPath := filepath.Join(t.TempDir(), "sub", "plaster.png")
	fileRep, err := GenerateTexPlasterFile(outPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexPlasterFile: %v", err)
	}
	if fileRep.Output != outPath {
		t.Fatalf("unexpected output path: %q", fileRep.Output)
	}
}

func TestTexPlasterInvalidOptions(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*TexPlasterOptions)
	}{
		{"unknown-mode", func(o *TexPlasterOptions) { o.Mode = "concrete" }},
		{"unknown-preset", func(o *TexPlasterOptions) { o.Preset = "neon-pink" }},
		{"width-small", func(o *TexPlasterOptions) { o.Width = 8 }},
		{"width-large", func(o *TexPlasterOptions) { o.Width = 8192 }},
		{"height-small", func(o *TexPlasterOptions) { o.Height = 4 }},
		{"height-large", func(o *TexPlasterOptions) { o.Height = 5000 }},
		{"scale-neg", func(o *TexPlasterOptions) { o.Scale = -1 }},
		{"scale-large", func(o *TexPlasterOptions) { o.Scale = 64 }},
		{"roughness-neg", func(o *TexPlasterOptions) { o.Roughness = -0.1; o.RoughnessSet = true }},
		{"roughness-high", func(o *TexPlasterOptions) { o.Roughness = 1.5; o.RoughnessSet = true }},
		{"roughness-nan", func(o *TexPlasterOptions) { o.Roughness = math.NaN(); o.RoughnessSet = true }},
		{"damage-neg", func(o *TexPlasterOptions) { o.Damage = -0.1; o.DamageSet = true }},
		{"damage-high", func(o *TexPlasterOptions) { o.Damage = 1.5; o.DamageSet = true }},
		{"damage-inf", func(o *TexPlasterOptions) { o.Damage = math.Inf(1); o.DamageSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexPlasterOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mutate(&opts)
			if _, _, err := GenerateTexPlaster(opts); err == nil {
				t.Fatalf("expected error for case %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexPlasterFile("", DefaultTexPlasterOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
