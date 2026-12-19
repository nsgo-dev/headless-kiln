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

func TestGenerateTartanAllPresets(t *testing.T) {
	presets := ListTexTartanPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexTartanPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexTartanOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateTexTartan(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.MeanHeight <= 0.20 || rep.MeanHeight >= 0.85 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanRoughness < 0.65 || rep.MeanRoughness > 0.98 {
			t.Fatalf("preset %q expected textile roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO < 0.55 || rep.MeanAO > 0.99 {
			t.Fatalf("preset %q expected physical mean AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.04 || rep.ContrastStdDev <= 0.015 {
			t.Fatalf("preset %q expected visible plaid contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
	}
}

func TestGenerateTartanAllModesAndMaps(t *testing.T) {
	opts := DefaultTexTartanOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexTartanRoyal

	set, _, err := GenerateTexTartanSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexTartanSet: %v", err)
	}

	modeImgs := map[TexTartanMode]*image.NRGBA{
		TexTartanAlbedo:    set.Albedo,
		TexTartanNormal:    set.Normal,
		TexTartanRoughness: set.Roughness,
		TexTartanHeight:    set.Height,
		TexTartanAO:        set.AO,
	}
	for _, mStr := range ListTexTartanModes() {
		m, err := ParseTexTartanMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexTartan(o2)
		if err != nil {
			t.Fatalf("mode %q failed: %v", mStr, err)
		}
		if rep.Mode != mStr {
			t.Fatalf("mode %q unexpected report mode %q", mStr, rep.Mode)
		}
		if !bytes.Equal(single.Pix, modeImgs[m].Pix) {
			t.Fatalf("mode %q standalone pixels differ from set pixels", mStr)
		}
	}

	// Verify grayscale maps are opaque grayscale and tangent-space normal points +Z with relief.
	var normalZSum float64
	var normalXYSpread float64
	nPix := len(set.Normal.Pix) / 4
	for i := 0; i < len(set.Normal.Pix); i += 4 {
		for name, img := range map[string]*image.NRGBA{
			"roughness": set.Roughness,
			"height":    set.Height,
			"ao":        set.AO,
		} {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("%s pixel %d not opaque grayscale: (%d,%d,%d,%d)", name, i/4, r, g, b, a)
			}
		}
		nr, ng, nb, na := set.Normal.Pix[i], set.Normal.Pix[i+1], set.Normal.Pix[i+2], set.Normal.Pix[i+3]
		if na != 255 {
			t.Fatalf("normal pixel %d not opaque: alpha=%d", i/4, na)
		}
		if nb < 128 {
			t.Fatalf("normal pixel %d has negative Z: (%d,%d,%d)", i/4, nr, ng, nb)
		}
		normalZSum += float64(nb)
		normalXYSpread += math.Abs(float64(nr)-128.0) + math.Abs(float64(ng)-128.0)
	}
	if normalZSum/float64(nPix) < 180.0 {
		t.Fatalf("expected tangent-space normal mean Z >= 180, got %.2f", normalZSum/float64(nPix))
	}
	if normalXYSpread/float64(nPix) < 2.0 {
		t.Fatalf("expected non-flat tangent-space normal map, got mean XY spread %.2f", normalXYSpread/float64(nPix))
	}
}

func TestGenerateTartanSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexTartanPresets() {
		preset, err := ParseTexTartanPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexTartanOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 3        // odd sett repeat
		opts.ThreadCount = 37 // non-multiple-of-4 thread count still snaps to seamless twill
		opts.Seed = 42

		set, _, err := GenerateTexTartanSet(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for name, img := range map[string]*image.NRGBA{
			"albedo": set.Albedo,
			"height": set.Height,
			"normal": set.Normal,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += ttrtPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += ttrtPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += ttrtPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += ttrtPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.2, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateTartanParametersAndDeterminism(t *testing.T) {
	base := DefaultTexTartanOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexTartanTweed
	base.Seed = 99

	img1, rep1, err := GenerateTexTartan(base)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexTartan(base)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	variants := []struct {
		name string
		edit func(*TexTartanOptions)
	}{
		{"scale", func(o *TexTartanOptions) { o.Scale = 4 }},
		{"threadCount", func(o *TexTartanOptions) { o.ThreadCount = 96 }},
		{"weaveDepth", func(o *TexTartanOptions) { o.WeaveDepth = 0.95 }},
		{"fuzz", func(o *TexTartanOptions) { o.Fuzz = 0.90 }},
		{"wear", func(o *TexTartanOptions) { o.Wear = 0.85 }},
		{"seed", func(o *TexTartanOptions) { o.Seed = 100 }},
	}
	for _, v := range variants {
		o := base
		v.edit(&o)
		imgV, _, err := GenerateTexTartan(o)
		if err != nil {
			t.Fatalf("variant %s: %v", v.name, err)
		}
		if bytes.Equal(img1.Pix, imgV.Pix) {
			t.Fatalf("expected %s change to produce distinct output", v.name)
		}
	}
}

func TestGenerateTartanFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "tartan_albedo.png")
	normalPath := filepath.Join(dir, "sub", "tartan_normal.png")
	roughPath := filepath.Join(dir, "sub", "tartan_roughness.png")
	heightPath := filepath.Join(dir, "sub", "tartan_height.png")
	aoPath := filepath.Join(dir, "sub", "tartan_ao.png")

	opts := DefaultTexTartanOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexTartanFlannel
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexTartanFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexTartanFile: %v", err)
	}
	if rep.Output != albedoPath || rep.NormalOutput != normalPath ||
		rep.RoughnessOutput != roughPath || rep.HeightOutput != heightPath || rep.AOOutput != aoPath {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for _, p := range []string{albedoPath, normalPath, roughPath, heightPath, aoPath} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s unexpected bounds %v", p, img.Bounds())
		}
	}
}

func TestGenerateTartanValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexTartanOptions)
	}{
		{"small width", func(o *TexTartanOptions) { o.Width = 8 }},
		{"huge width", func(o *TexTartanOptions) { o.Width = MaxTexTartanDim + 1 }},
		{"small height", func(o *TexTartanOptions) { o.Height = 8 }},
		{"huge height", func(o *TexTartanOptions) { o.Height = MaxTexTartanDim + 1 }},
		{"bad preset", func(o *TexTartanOptions) { o.Preset = "paisley" }},
		{"bad mode", func(o *TexTartanOptions) { o.Mode = "metallic" }},
		{"negative scale", func(o *TexTartanOptions) { o.Scale = -1 }},
		{"huge scale", func(o *TexTartanOptions) { o.Scale = MaxTexTartanScale + 1 }},
		{"small threadCount", func(o *TexTartanOptions) { o.ThreadCount = 4 }},
		{"huge threadCount", func(o *TexTartanOptions) { o.ThreadCount = MaxTexTartanThreadCount + 1 }},
		{"weaveDepth negative", func(o *TexTartanOptions) { o.WeaveDepth = -0.1 }},
		{"weaveDepth too high", func(o *TexTartanOptions) { o.WeaveDepth = 1.2 }},
		{"weaveDepth NaN", func(o *TexTartanOptions) { o.WeaveDepth = math.NaN() }},
		{"fuzz negative", func(o *TexTartanOptions) { o.Fuzz = -0.1 }},
		{"fuzz Inf", func(o *TexTartanOptions) { o.Fuzz = math.Inf(1) }},
		{"wear negative", func(o *TexTartanOptions) { o.Wear = -0.2 }},
		{"wear too high", func(o *TexTartanOptions) { o.Wear = 1.5 }},
	}

	for _, tc := range cases {
		opts := DefaultTexTartanOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexTartan(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexTartanFile("", DefaultTexTartanOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func ttrtPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
