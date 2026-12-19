package mediatexfoam

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateFoamAllPresets(t *testing.T) {
	presets := ListTexFoamPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, prStr := range presets {
		pr, err := ParseTexFoamPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexFoamOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = pr

		img, rep, err := GenerateTexFoam(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", prStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", prStr, img.Bounds())
		}
		if rep.Preset != prStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", prStr, rep)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.95 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", prStr, rep.MeanHeight)
		}
		if rep.MeanAO <= 0.20 || rep.MeanAO >= 0.995 {
			t.Fatalf("preset %q expected balanced mean AO, got %.4f", prStr, rep.MeanAO)
		}
		if rep.ContrastStdDev <= 0.01 {
			t.Fatalf("preset %q expected visible contrast, got %.4f", prStr, rep.ContrastStdDev)
		}

		switch pr {
		case TexFoamAcoustic:
			if rep.MeanRoughness < 0.78 || rep.MeanRoughness > 0.97 {
				t.Fatalf("acoustic expected matte roughness, got %.4f", rep.MeanRoughness)
			}
			if rep.MeanLuminance > 0.35 {
				t.Fatalf("acoustic expected dark charcoal luminance, got %.4f", rep.MeanLuminance)
			}
		case TexFoamSeafoam:
			if rep.MeanRoughness < 0.12 || rep.MeanRoughness > 0.60 {
				t.Fatalf("seafoam expected glossy-to-frothy roughness, got %.4f", rep.MeanRoughness)
			}
		case TexFoamStyrofoam:
			if rep.MeanLuminance < 0.75 {
				t.Fatalf("styrofoam expected bright white luminance, got %.4f", rep.MeanLuminance)
			}
		case TexFoamSponge:
			if rep.MeanRoughness < 0.78 {
				t.Fatalf("sponge expected high matte roughness, got %.4f", rep.MeanRoughness)
			}
		case TexFoamEVA:
			if rep.MeanLuminance > 0.35 {
				t.Fatalf("eva expected dark charcoal luminance, got %.4f", rep.MeanLuminance)
			}
			if rep.MeanRoughness < 0.55 || rep.MeanRoughness > 0.90 {
				t.Fatalf("eva expected matte closed-cell roughness, got %.4f", rep.MeanRoughness)
			}
		}

		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", prStr, prevName)
			}
		}
		seen[prStr] = append([]byte(nil), img.Pix...)
	}
}

func TestGenerateFoamAllModes(t *testing.T) {
	opts := DefaultTexFoamOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexFoamAcoustic

	set, _, err := GenerateTexFoamSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexFoamMode]*image.NRGBA{
		TexFoamAlbedo:    set.Primary,
		TexFoamNormal:    set.Normal,
		TexFoamRoughness: set.Roughness,
		TexFoamHeight:    set.Height,
		TexFoamAO:        set.AO,
	}
	for _, mStr := range ListTexFoamModes() {
		m, err := ParseTexFoamMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexFoam(o2)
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

	// Verify roughness, height, and AO are strictly opaque grayscale, and normal map has
	// tangent-space Z >= 0 (B >= 127) with non-flat slope variation.
	var nonFlatNormals int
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
		if na != 255 || nb < 127 {
			t.Fatalf("normal pixel %d invalid tangent-space value: (%d,%d,%d,%d)", i/4, nr, ng, nb, na)
		}
		if math.Abs(float64(nr)-128) > 8 || math.Abs(float64(ng)-128) > 8 {
			nonFlatNormals++
		}
	}
	if nonFlatNormals < 200 {
		t.Fatalf("expected pronounced tangent-space normal relief, got only %d non-flat pixels", nonFlatNormals)
	}
}

func TestGenerateFoamSeamlessWrap(t *testing.T) {
	for _, prStr := range ListTexFoamPresets() {
		pr, err := ParseTexFoamPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexFoamOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = pr
		opts.Scale = 1.5
		opts.CellDensity = 1.25
		opts.RidgeCount = 5
		opts.PoreDepth = 0.6
		opts.Wear = 0.25
		opts.Seed = 42

		set, _, err := GenerateTexFoamSet(opts, true, false, false, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", prStr, err)
		}

		for mapName, img := range map[string]*image.NRGBA{
			"albedo": set.Primary,
			"normal": set.Normal,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tfomPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tfomPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tfomPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tfomPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.3, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", prStr, mapName, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.3, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", prStr, mapName, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateFoamParameters(t *testing.T) {
	base := DefaultTexFoamOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexFoamAcoustic

	imgBase, _, err := GenerateTexFoam(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	checks := []struct {
		name string
		edit func(*TexFoamOptions)
	}{
		{"scale", func(o *TexFoamOptions) { o.Scale = 2.0 }},
		{"cellDensity", func(o *TexFoamOptions) { o.CellDensity = 2.5 }},
		{"ridgeCount", func(o *TexFoamOptions) { o.RidgeCount = 8 }},
		{"poreDepth", func(o *TexFoamOptions) { o.PoreDepth = 0.95 }},
		{"wear", func(o *TexFoamOptions) { o.Wear = 0.85 }},
	}

	for _, tc := range checks {
		o := base
		tc.edit(&o)
		img, _, err := GenerateTexFoam(o)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if bytes.Equal(imgBase.Pix, img.Pix) {
			t.Fatalf("expected %s change to alter output pixels", tc.name)
		}
	}
}

func TestGenerateFoamDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexFoamOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFoamSponge
	opts.Seed = 77

	img1, rep1, err := GenerateTexFoam(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexFoam(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexFoam(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateFoamFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "foam_albedo.png")
	normalPath := filepath.Join(dir, "sub", "foam_normal.png")
	roughPath := filepath.Join(dir, "sub", "foam_roughness.png")
	heightPath := filepath.Join(dir, "sub", "foam_height.png")
	aoPath := filepath.Join(dir, "sub", "foam_ao.png")

	opts := DefaultTexFoamOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFoamStyrofoam
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexFoamFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFoamFile: %v", err)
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

func TestGenerateFoamValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexFoamOptions)
	}{
		{"negative width", func(o *TexFoamOptions) { o.Width = -1 }},
		{"huge width", func(o *TexFoamOptions) { o.Width = MaxTexFoamDim + 1 }},
		{"negative height", func(o *TexFoamOptions) { o.Height = -4 }},
		{"huge height", func(o *TexFoamOptions) { o.Height = MaxTexFoamDim + 1 }},
		{"bad preset", func(o *TexFoamOptions) { o.Preset = "latex" }},
		{"bad mode", func(o *TexFoamOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexFoamOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexFoamOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexFoamOptions) { o.Scale = math.NaN() }},
		{"cellDensity too low", func(o *TexFoamOptions) { o.CellDensity = 0.1 }},
		{"cellDensity too high", func(o *TexFoamOptions) { o.CellDensity = 5.0 }},
		{"cellDensity Inf", func(o *TexFoamOptions) { o.CellDensity = math.Inf(1) }},
		{"ridgeCount negative", func(o *TexFoamOptions) { o.RidgeCount = -1 }},
		{"ridgeCount too high", func(o *TexFoamOptions) { o.RidgeCount = MaxTexFoamRidgeCount + 1 }},
		{"poreDepth negative", func(o *TexFoamOptions) { o.PoreDepth = -0.1 }},
		{"poreDepth too high", func(o *TexFoamOptions) { o.PoreDepth = 1.2 }},
		{"poreDepth NaN", func(o *TexFoamOptions) { o.PoreDepth = math.NaN() }},
		{"wear negative", func(o *TexFoamOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexFoamOptions) { o.Wear = 1.2 }},
		{"wear Inf", func(o *TexFoamOptions) { o.Wear = math.Inf(-1) }},
	}

	for _, tc := range cases {
		opts := DefaultTexFoamOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexFoam(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexFoamFile("", DefaultTexFoamOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tfomPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
