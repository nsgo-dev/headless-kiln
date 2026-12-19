package mediatexthatch

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateThatchAllPresetsAndSeamless(t *testing.T) {
	presets := []TexThatchPreset{
		TexThatchPresetStraw,
		TexThatchPresetPalm,
		TexThatchPresetMossy,
		TexThatchPresetKayabuki,
		TexThatchPresetWoven,
	}

	lumaByPreset := make(map[TexThatchPreset]float64, len(presets))
	mossByPreset := make(map[TexThatchPreset]float64, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexThatchOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Scale = 1.0
			opts.Tiers = 4
			opts.StalkDensity = 1.0
			opts.Weathering = 0.3
			opts.WeatheringSet = true
			opts.MossAmount = 0.35
			opts.MossAmountSet = true
			opts.Seed = 42

			img, rep, err := GenerateTexThatch(opts)
			if err != nil {
				t.Fatalf("GenerateTexThatch(%s) failed: %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("got bounds %v, want 128x128", img.Bounds())
			}
			if rep.Preset != string(preset) {
				t.Fatalf("report preset = %q, want %q", rep.Preset, preset)
			}
			if rep.MeanLuminance <= 0.08 || rep.MeanLuminance >= 0.90 {
				t.Fatalf("preset %s unexpected mean luminance %.4f", preset, rep.MeanLuminance)
			}
			if rep.MeanRoughness < 0.55 || rep.MeanRoughness > 0.98 {
				t.Fatalf("preset %s unexpected mean roughness %.4f", preset, rep.MeanRoughness)
			}
			if rep.MeanAO <= 0.25 || rep.MeanAO >= 0.99 {
				t.Fatalf("preset %s unexpected mean AO %.4f", preset, rep.MeanAO)
			}

			// Verify strict seamless wrap continuity across both X and Y borders.
			hSeam, vSeam := tthcSeamMAE(img)
			if hSeam > 0.14 || vSeam > 0.10 {
				t.Fatalf("preset %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", preset, hSeam, vSeam)
			}
			if rep.SeamlessEdgeDiff > 0.12 {
				t.Fatalf("preset %s reported SeamlessEdgeDiff=%.4f > 0.12", preset, rep.SeamlessEdgeDiff)
			}

			lumaByPreset[preset] = rep.MeanLuminance
			mossByPreset[preset] = rep.MossCoverage
		})
	}

	if lumaByPreset[TexThatchPresetStraw] <= lumaByPreset[TexThatchPresetKayabuki] {
		t.Fatalf("expected golden straw (luma=%.4f) brighter than dark-silver kayabuki (luma=%.4f)",
			lumaByPreset[TexThatchPresetStraw], lumaByPreset[TexThatchPresetKayabuki])
	}
	if mossByPreset[TexThatchPresetMossy] <= mossByPreset[TexThatchPresetStraw]+0.05 {
		t.Fatalf("expected mossy preset (moss=%.4f) to have higher moss coverage than straw (moss=%.4f)",
			mossByPreset[TexThatchPresetMossy], mossByPreset[TexThatchPresetStraw])
	}
}

func TestGenerateThatchAllModes(t *testing.T) {
	modes := []TexThatchMode{
		TexThatchModeAlbedo,
		TexThatchModeNormal,
		TexThatchModeRoughness,
		TexThatchModeHeight,
		TexThatchModeAO,
	}

	var normalImg, roughImg, heightImg, aoImg *image.NRGBA

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexThatchOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Preset = TexThatchPresetStraw
			opts.Mode = mode
			opts.Seed = 7

			img, rep, err := GenerateTexThatch(opts)
			if err != nil {
				t.Fatalf("GenerateTexThatch(mode=%s) failed: %v", mode, err)
			}
			if rep.Mode != string(mode) {
				t.Fatalf("report mode = %q, want %q", rep.Mode, mode)
			}

			switch mode {
			case TexThatchModeNormal:
				normalImg = img
			case TexThatchModeRoughness:
				roughImg = img
			case TexThatchModeHeight:
				heightImg = img
			case TexThatchModeAO:
				aoImg = img
			}

			if mode == TexThatchModeRoughness || mode == TexThatchModeHeight || mode == TexThatchModeAO {
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mode %s pixel not opaque grayscale: (%d,%d,%d,%d)", mode, r, g, b, a)
					}
				}
			}
		})
	}

	// Verify tangent-space normal map has positive Z hemisphere and meaningful XY slope variation.
	var sumZ float64
	var minX, maxX uint8 = 255, 0
	var minY, maxY uint8 = 255, 0
	for i := 0; i < len(normalImg.Pix); i += 4 {
		nx, ny, nz, a := normalImg.Pix[i], normalImg.Pix[i+1], normalImg.Pix[i+2], normalImg.Pix[i+3]
		if a != 255 {
			t.Fatalf("normal map pixel not opaque: alpha=%d", a)
		}
		if nx < minX {
			minX = nx
		}
		if nx > maxX {
			maxX = nx
		}
		if ny < minY {
			minY = ny
		}
		if ny > maxY {
			maxY = ny
		}
		sumZ += float64(nz)
	}
	meanZ := sumZ / float64(len(normalImg.Pix)/4)
	if meanZ < 150 {
		t.Fatalf("normal map mean Z channel %.1f too low for tangent-space normals", meanZ)
	}
	if maxX-minX < 25 || maxY-minY < 25 {
		t.Fatalf("normal map lacks sufficient relief variation: dX=%d dY=%d", maxX-minX, maxY-minY)
	}

	// Verify height and AO maps span meaningful dynamic range, and roughness is matte.
	hMin, hMax := tthcGrayMinMax(heightImg)
	if hMax-hMin < 60 {
		t.Fatalf("heightmap dynamic range too narrow: [%d..%d]", hMin, hMax)
	}
	aoMin, aoMax := tthcGrayMinMax(aoImg)
	if aoMax-aoMin < 40 {
		t.Fatalf("AO map dynamic range too narrow: [%d..%d]", aoMin, aoMax)
	}
	rMin, rMax := tthcGrayMinMax(roughImg)
	if rMin < 100 || rMax <= rMin {
		t.Fatalf("roughness map range unexpected for dry thatch: [%d..%d]", rMin, rMax)
	}
}

func tthcGrayMinMax(img *image.NRGBA) (uint8, uint8) {
	var lo, hi uint8 = 255, 0
	for i := 0; i < len(img.Pix); i += 4 {
		v := img.Pix[i]
		if v < lo {
			lo = v
		}
		if v > hi {
			hi = v
		}
	}
	return lo, hi
}

func TestGenerateThatchParametersAndMoss(t *testing.T) {
	base := DefaultTexThatchOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexThatchPresetMossy
	base.Seed = 19

	noMoss := base
	noMoss.MossAmount = 0
	noMoss.MossAmountSet = true

	heavyMoss := base
	heavyMoss.MossAmount = 0.95
	heavyMoss.MossAmountSet = true

	img0, rep0, err := GenerateTexThatch(noMoss)
	if err != nil {
		t.Fatalf("moss=0 failed: %v", err)
	}
	if rep0.MossCoverage != 0 {
		t.Fatalf("expected moss=0 to produce 0 mossCoverage, got %.6f", rep0.MossCoverage)
	}
	img1, rep1, err := GenerateTexThatch(heavyMoss)
	if err != nil {
		t.Fatalf("moss=0.95 failed: %v", err)
	}
	if rep1.MossCoverage <= 0.20 {
		t.Fatalf("expected heavy moss to produce substantial mossCoverage, got %.4f", rep1.MossCoverage)
	}
	if bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("expected moss=0 and moss=0.95 to differ")
	}

	// Verify weathering toggle changes output.
	fresh := base
	fresh.Weathering = 0
	fresh.WeatheringSet = true
	aged := base
	aged.Weathering = 1.0
	aged.WeatheringSet = true
	imgFresh, _, err := GenerateTexThatch(fresh)
	if err != nil {
		t.Fatalf("weathering=0 failed: %v", err)
	}
	imgAged, _, err := GenerateTexThatch(aged)
	if err != nil {
		t.Fatalf("weathering=1 failed: %v", err)
	}
	if bytes.Equal(imgFresh.Pix, imgAged.Pix) {
		t.Fatalf("expected weathering=0 and weathering=1 to differ")
	}
}

func TestGenerateThatchDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexThatchOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexThatchPresetPalm
	opts.Seed = 12345

	m1, _, err := GenerateTexThatchSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	m2, _, err := GenerateTexThatchSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(m1.Albedo.Pix, m2.Albedo.Pix) ||
		!bytes.Equal(m1.Normal.Pix, m2.Normal.Pix) ||
		!bytes.Equal(m1.Roughness.Pix, m2.Roughness.Pix) ||
		!bytes.Equal(m1.Height.Pix, m2.Height.Pix) ||
		!bytes.Equal(m1.AO.Pix, m2.AO.Pix) {
		t.Fatalf("same seed produced non-deterministic PBR maps")
	}

	opts.Seed = 67890
	m3, _, err := GenerateTexThatchSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(m1.Albedo.Pix, m3.Albedo.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestGenerateThatchMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexThatchOutputs{
		Primary:   filepath.Join(dir, "albedo.png"),
		Normal:    filepath.Join(dir, "normal.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Height:    filepath.Join(dir, "height.png"),
		AO:        filepath.Join(dir, "ao.png"),
	}
	opts := DefaultTexThatchOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexThatchPresetWoven
	opts.Mode = TexThatchModeAlbedo
	opts.Seed = 99

	rep, err := GenerateTexThatchFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexThatchFiles failed: %v", err)
	}
	if rep.Output != out.Primary || rep.OutNormal != out.Normal || rep.OutRoughness != out.Roughness || rep.OutHeight != out.Height || rep.OutAO != out.AO {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for name, path := range map[string]string{
		"primary":   out.Primary,
		"normal":    out.Normal,
		"roughness": out.Roughness,
		"height":    out.Height,
		"ao":        out.AO,
	} {
		f, err := os.Open(path)
		if err != nil {
			t.Fatalf("open %s (%s): %v", name, path, err)
		}
		img, err := png.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s PNG: %v", name, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s PNG bounds = %v, want 64x64", name, img.Bounds())
		}
	}

	// Verify companion normal and AO maps match direct mode generation byte-for-byte.
	maps, _, err := GenerateTexThatchSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("GenerateTexThatchSet failed: %v", err)
	}
	nOpts := opts
	nOpts.Mode = TexThatchModeNormal
	directN, _, err := GenerateTexThatch(nOpts)
	if err != nil {
		t.Fatalf("direct normal failed: %v", err)
	}
	if !bytes.Equal(maps.Normal.Pix, directN.Pix) {
		t.Fatalf("companion normal map differs from direct normal mode")
	}
	aoOpts := opts
	aoOpts.Mode = TexThatchModeAO
	directAO, _, err := GenerateTexThatch(aoOpts)
	if err != nil {
		t.Fatalf("direct ao failed: %v", err)
	}
	if !bytes.Equal(maps.AO.Pix, directAO.Pix) {
		t.Fatalf("companion AO map differs from direct AO mode")
	}
}

func TestGenerateThatchValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexThatchOptions)
	}{
		{"negative-width", func(o *TexThatchOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexThatchOptions) { o.Width = MaxTexThatchDim + 1 }},
		{"negative-height", func(o *TexThatchOptions) { o.Height = -4 }},
		{"bad-preset", func(o *TexThatchOptions) { o.Preset = "bamboo" }},
		{"bad-mode", func(o *TexThatchOptions) { o.Mode = "metallic" }},
		{"scale-too-small", func(o *TexThatchOptions) { o.Scale = 0.1 }},
		{"scale-too-large", func(o *TexThatchOptions) { o.Scale = 12.0 }},
		{"scale-nan", func(o *TexThatchOptions) { o.Scale = math.NaN() }},
		{"tiers-negative", func(o *TexThatchOptions) { o.Tiers = -1 }},
		{"tiers-too-large", func(o *TexThatchOptions) { o.Tiers = MaxTexThatchTiers + 1 }},
		{"density-too-small", func(o *TexThatchOptions) { o.StalkDensity = 0.1 }},
		{"density-too-large", func(o *TexThatchOptions) { o.StalkDensity = 8.0 }},
		{"weathering-negative", func(o *TexThatchOptions) { o.Weathering = -0.1; o.WeatheringSet = true }},
		{"weathering-too-large", func(o *TexThatchOptions) { o.Weathering = 1.5; o.WeatheringSet = true }},
		{"weathering-inf", func(o *TexThatchOptions) { o.Weathering = math.Inf(1); o.WeatheringSet = true }},
		{"moss-negative", func(o *TexThatchOptions) { o.MossAmount = -0.1; o.MossAmountSet = true }},
		{"moss-too-large", func(o *TexThatchOptions) { o.MossAmount = 1.2; o.MossAmountSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexThatchOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexThatch(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexThatchFiles(TexThatchOutputs{}, DefaultTexThatchOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
