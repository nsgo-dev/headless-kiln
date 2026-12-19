package mediaexr

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateBambooAllPresetsAndSeamless(t *testing.T) {
	presets := []TexBambooPreset{
		TexBambooStalks,
		TexBambooWoven,
		TexBambooGreen,
		TexBambooSmoked,
		TexBambooFence,
	}

	lumaByPreset := make(map[TexBambooPreset]float64, len(presets))

	for _, preset := range presets {
		t.Run(string(preset), func(t *testing.T) {
			opts := DefaultTexBambooOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Poles = 8
			opts.NodeFreq = 3.0
			opts.FiberStrength = 0.6
			opts.Weathering = 0.25
			opts.Gloss = 0.65
			opts.Seed = 42

			img, rep, err := GenerateTexBamboo(opts)
			if err != nil {
				t.Fatalf("GenerateTexBamboo(%s) failed: %v", preset, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("got bounds %v, want 128x128", img.Bounds())
			}
			if rep.Preset != string(preset) {
				t.Fatalf("got preset %q, want %q", rep.Preset, preset)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.95 {
				t.Fatalf("unexpected mean luminance %.4f for %s", rep.MeanLuminance, preset)
			}
			lumaByPreset[preset] = rep.MeanLuminance

			// Verify strict seamless wrap continuity across both X and Y borders.
			hSeam, vSeam := tbmbSeamMAE(img)
			if hSeam > 0.08 || vSeam > 0.08 {
				t.Fatalf("preset %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", preset, hSeam, vSeam)
			}
			if rep.SeamlessEdgeDiff > 0.08 {
				t.Fatalf("preset %s reported SeamlessEdgeDiff=%.4f > 0.08", preset, rep.SeamlessEdgeDiff)
			}

			// Green preset should be distinctly greenish (mean G > mean R and mean G > mean B).
			if preset == TexBambooGreen {
				var sumR, sumG, sumB float64
				for i := 0; i < len(img.Pix); i += 4 {
					sumR += float64(img.Pix[i+0])
					sumG += float64(img.Pix[i+1])
					sumB += float64(img.Pix[i+2])
				}
				if sumG <= sumR || sumG <= sumB {
					t.Fatalf("green preset should have G > R and G > B, got R=%.1f G=%.1f B=%.1f", sumR, sumG, sumB)
				}
			}
		})
	}

	if lumaByPreset[TexBambooSmoked] >= lumaByPreset[TexBambooStalks] {
		t.Fatalf("expected smoked preset (luma=%.4f) darker than stalks preset (luma=%.4f)",
			lumaByPreset[TexBambooSmoked], lumaByPreset[TexBambooStalks])
	}
}

func TestGenerateBambooAllModes(t *testing.T) {
	modes := []TexBambooMode{
		TexBambooModeAlbedo,
		TexBambooModeNormal,
		TexBambooModeRoughness,
		TexBambooModeHeight,
		TexBambooModeAO,
	}

	imgs := make(map[TexBambooMode]*image.NRGBA, len(modes))

	for _, mode := range modes {
		t.Run(string(mode), func(t *testing.T) {
			opts := DefaultTexBambooOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Preset = TexBambooFence
			opts.Mode = mode
			opts.Seed = 19

			img, rep, err := GenerateTexBamboo(opts)
			if err != nil {
				t.Fatalf("GenerateTexBamboo(mode=%s) failed: %v", mode, err)
			}
			if rep.Mode != string(mode) {
				t.Fatalf("report mode=%q, want %q", rep.Mode, mode)
			}
			imgs[mode] = img

			switch mode {
			case TexBambooModeRoughness, TexBambooModeHeight, TexBambooModeAO:
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if r != g || g != b || a != 255 {
						t.Fatalf("mode %s pixel not opaque grayscale: (%d,%d,%d,%d)", mode, r, g, b, a)
					}
				}
			case TexBambooModeNormal:
				var zSum float64
				nPx := len(img.Pix) / 4
				for i := 0; i < len(img.Pix); i += 4 {
					r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
					if a != 255 {
						t.Fatalf("normal pixel alpha=%d, want 255", a)
					}
					if b < 128 {
						t.Fatalf("normal Z channel %d < 128 (downward facing)", b)
					}
					nx := (float64(r)/255.0)*2.0 - 1.0
					ny := (float64(g)/255.0)*2.0 - 1.0
					nz := (float64(b)/255.0)*2.0 - 1.0
					mag := math.Sqrt(nx*nx + ny*ny + nz*nz)
					if math.Abs(mag-1.0) > 0.06 {
						t.Fatalf("normal vector not unit length: (%d,%d,%d) mag=%.4f", r, g, b, mag)
					}
					zSum += float64(b) / 255.0
				}
				if meanZ := zSum / float64(nPx); meanZ < 0.70 {
					t.Fatalf("expected positive mean normal Z >= 0.70, got %.4f", meanZ)
				}
			}

			// Every PBR channel must wrap seamlessly.
			hSeam, vSeam := tbmbSeamMAE(img)
			if hSeam > 0.10 || vSeam > 0.10 {
				t.Fatalf("mode %s seam discontinuity too high: hSeam=%.4f vSeam=%.4f", mode, hSeam, vSeam)
			}
		})
	}

	// Verify height and AO both have genuine dynamic range (not flat).
	for _, m := range []TexBambooMode{TexBambooModeHeight, TexBambooModeAO, TexBambooModeRoughness} {
		img := imgs[m]
		minV, maxV := uint8(255), uint8(0)
		for i := 0; i < len(img.Pix); i += 4 {
			v := img.Pix[i]
			if v < minV {
				minV = v
			}
			if v > maxV {
				maxV = v
			}
		}
		if int(maxV)-int(minV) < 60 {
			t.Fatalf("mode %s dynamic range too narrow: min=%d max=%d", m, minV, maxV)
		}
	}
}

func TestGenerateBambooParameterEffects(t *testing.T) {
	base := DefaultTexBambooOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexBambooStalks
	base.Seed = 7

	// Higher gloss should yield lower mean roughness.
	matte := base
	matte.Gloss = 0.0
	matte.GlossSet = true
	glossy := base
	glossy.Gloss = 1.0
	glossy.GlossSet = true

	_, repMatte, err := GenerateTexBamboo(matte)
	if err != nil {
		t.Fatalf("matte run failed: %v", err)
	}
	_, repGlossy, err := GenerateTexBamboo(glossy)
	if err != nil {
		t.Fatalf("glossy run failed: %v", err)
	}
	if repGlossy.MeanRoughness >= repMatte.MeanRoughness-0.20 {
		t.Fatalf("expected glossy roughness (%.4f) significantly below matte roughness (%.4f)",
			repGlossy.MeanRoughness, repMatte.MeanRoughness)
	}

	// Zero fiberStrength vs high fiberStrength should differ.
	noFiber := base
	noFiber.FiberStrength = 0
	noFiber.FiberStrengthSet = true
	hiFiber := base
	hiFiber.FiberStrength = 1.0
	hiFiber.FiberStrengthSet = true
	img0, _, err := GenerateTexBamboo(noFiber)
	if err != nil {
		t.Fatalf("noFiber failed: %v", err)
	}
	img1, _, err := GenerateTexBamboo(hiFiber)
	if err != nil {
		t.Fatalf("hiFiber failed: %v", err)
	}
	if bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("expected fiberStrength=0 and fiberStrength=1 to produce different textures")
	}

	// Zero weathering vs high weathering should differ.
	clean := base
	clean.Weathering = 0
	clean.WeatheringSet = true
	aged := base
	aged.Weathering = 0.9
	aged.WeatheringSet = true
	imgC, _, err := GenerateTexBamboo(clean)
	if err != nil {
		t.Fatalf("clean failed: %v", err)
	}
	imgA, _, err := GenerateTexBamboo(aged)
	if err != nil {
		t.Fatalf("aged failed: %v", err)
	}
	if bytes.Equal(imgC.Pix, imgA.Pix) {
		t.Fatalf("expected weathering=0 and weathering=0.9 to produce different textures")
	}
}

func TestGenerateBambooDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexBambooOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexBambooWoven
	opts.Seed = 12345

	a, _, err := GenerateTexBamboo(opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	b, _, err := GenerateTexBamboo(opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 67890
	c, _, err := GenerateTexBamboo(opts)
	if err != nil {
		t.Fatalf("different seed run failed: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestGenerateBambooMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	out := TexBambooOutputs{
		Primary:   filepath.Join(dir, "albedo.png"),
		Normal:    filepath.Join(dir, "normal.png"),
		Roughness: filepath.Join(dir, "roughness.png"),
		Height:    filepath.Join(dir, "height.png"),
		AO:        filepath.Join(dir, "ao.png"),
	}
	opts := DefaultTexBambooOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexBambooStalks
	opts.Mode = TexBambooModeAlbedo
	opts.Seed = 99

	rep, err := GenerateTexBambooFiles(out, opts)
	if err != nil {
		t.Fatalf("GenerateTexBambooFiles failed: %v", err)
	}
	if rep.Output != out.Primary || rep.OutNormal != out.Normal || rep.OutRoughness != out.Roughness ||
		rep.OutHeight != out.Height || rep.OutAO != out.AO {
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
	maps, _, err := GenerateTexBambooSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("GenerateTexBambooSet failed: %v", err)
	}
	nOpts := opts
	nOpts.Mode = TexBambooModeNormal
	directN, _, err := GenerateTexBamboo(nOpts)
	if err != nil {
		t.Fatalf("direct normal failed: %v", err)
	}
	if !bytes.Equal(maps.Normal.Pix, directN.Pix) {
		t.Fatalf("companion normal map differs from direct normal mode")
	}
	aoOpts := opts
	aoOpts.Mode = TexBambooModeAO
	directAO, _, err := GenerateTexBamboo(aoOpts)
	if err != nil {
		t.Fatalf("direct ao failed: %v", err)
	}
	if !bytes.Equal(maps.AO.Pix, directAO.Pix) {
		t.Fatalf("companion ao map differs from direct ao mode")
	}
}

func TestGenerateBambooValidation(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexBambooOptions)
	}{
		{"small-width", func(o *TexBambooOptions) { o.Width = MinTexBambooDim - 1 }},
		{"huge-width", func(o *TexBambooOptions) { o.Width = MaxTexBambooDim + 1 }},
		{"negative-height", func(o *TexBambooOptions) { o.Height = -4 }},
		{"bad-preset", func(o *TexBambooOptions) { o.Preset = "rattan" }},
		{"bad-mode", func(o *TexBambooOptions) { o.Mode = "metallic" }},
		{"few-poles", func(o *TexBambooOptions) { o.Poles = MinTexBambooPoles - 1 }},
		{"many-poles", func(o *TexBambooOptions) { o.Poles = MaxTexBambooPoles + 1 }},
		{"low-node-freq", func(o *TexBambooOptions) { o.NodeFreq = 0.5 }},
		{"high-node-freq", func(o *TexBambooOptions) { o.NodeFreq = 20.0 }},
		{"nan-node-freq", func(o *TexBambooOptions) { o.NodeFreq = math.NaN() }},
		{"neg-fiber", func(o *TexBambooOptions) { o.FiberStrength = -0.1; o.FiberStrengthSet = true }},
		{"high-fiber", func(o *TexBambooOptions) { o.FiberStrength = 1.5; o.FiberStrengthSet = true }},
		{"neg-weathering", func(o *TexBambooOptions) { o.Weathering = -0.1; o.WeatheringSet = true }},
		{"inf-weathering", func(o *TexBambooOptions) { o.Weathering = math.Inf(1); o.WeatheringSet = true }},
		{"neg-gloss", func(o *TexBambooOptions) { o.Gloss = -0.2; o.GlossSet = true }},
		{"high-gloss", func(o *TexBambooOptions) { o.Gloss = 1.2; o.GlossSet = true }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexBambooOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexBamboo(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexBambooFiles(TexBambooOutputs{}, DefaultTexBambooOptions()); err == nil {
		t.Fatalf("expected error for empty primary output path")
	}
}
