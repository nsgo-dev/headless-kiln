package mediatexdelight

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateCorkAllPresets(t *testing.T) {
	presets := ListTexCorkPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	lumaByPreset := make(map[string]float64, len(presets))

	for _, prStr := range presets {
		pr, err := ParseTexCorkPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexCorkOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = pr

		img, rep, err := GenerateCork(opts)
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
		if rep.MeanRoughness < 0.62 || rep.MeanRoughness > 0.98 {
			t.Fatalf("preset %q expected matte cork roughness, got %.4f", prStr, rep.MeanRoughness)
		}
		if rep.MeanAO < 0.45 || rep.MeanAO > 0.99 {
			t.Fatalf("preset %q expected balanced AO, got %.4f", prStr, rep.MeanAO)
		}
		if rep.PoreFraction <= 0.01 || rep.PoreFraction >= 0.95 {
			t.Fatalf("preset %q expected balanced pore fraction, got %.4f", prStr, rep.PoreFraction)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.015 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", prStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", prStr, prevName)
			}
		}
		seen[prStr] = append([]byte(nil), img.Pix...)
		lumaByPreset[prStr] = rep.MeanLuminance
	}

	if lumaByPreset["smoked"] >= lumaByPreset["board"] {
		t.Fatalf("expected smoked cork (%.4f) to be darker than board cork (%.4f)", lumaByPreset["smoked"], lumaByPreset["board"])
	}
	if lumaByPreset["smoked"] >= lumaByPreset["natural"] {
		t.Fatalf("expected smoked cork (%.4f) to be darker than natural cork (%.4f)", lumaByPreset["smoked"], lumaByPreset["natural"])
	}
}

func TestGenerateCorkAllModesAndPBRSet(t *testing.T) {
	opts := DefaultTexCorkOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexCorkBoard

	set, _, err := GenerateCorkSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexCorkMode]*image.NRGBA{
		TexCorkAlbedo:    set.Primary,
		TexCorkNormal:    set.Normal,
		TexCorkRoughness: set.Roughness,
		TexCorkHeight:    set.Height,
		TexCorkAO:        set.AO,
	}
	for _, mStr := range ListTexCorkModes() {
		m, err := ParseTexCorkMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateCork(o2)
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

	// Verify roughness, height, and AO are opaque grayscale.
	for i := 0; i < len(set.Height.Pix); i += 4 {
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
	}

	// Verify tangent-space normal map points upward (+Z: B > 128) and has real relief.
	var sumB float64
	var nonFlat int
	nPixels := opts.Width * opts.Height
	for i := 0; i < len(set.Normal.Pix); i += 4 {
		r, g, b, a := set.Normal.Pix[i], set.Normal.Pix[i+1], set.Normal.Pix[i+2], set.Normal.Pix[i+3]
		if a != 255 {
			t.Fatalf("normal pixel %d not opaque: alpha=%d", i/4, a)
		}
		if b < 128 {
			t.Fatalf("normal pixel %d has negative Z: B=%d", i/4, b)
		}
		sumB += float64(b)
		if math.Abs(float64(r)-128) > 4 || math.Abs(float64(g)-128) > 4 {
			nonFlat++
		}
	}
	meanB := sumB / float64(nPixels)
	if meanB < 180 {
		t.Fatalf("expected upward-facing normal map (mean B >= 180), got %.2f", meanB)
	}
	if nonFlat < nPixels/10 {
		t.Fatalf("expected textured normal relief, only %d/%d non-flat pixels", nonFlat, nPixels)
	}
}

func TestGenerateCorkSeamlessWrap(t *testing.T) {
	for _, prStr := range ListTexCorkPresets() {
		pr, err := ParseTexCorkPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexCorkOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = pr
		opts.Scale = 1.3
		opts.Seed = 42

		set, _, err := GenerateCorkSet(opts, true, false, false, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", prStr, err)
		}

		for mapName, img := range map[string]*image.NRGBA{
			"albedo": set.Primary,
			"normal": set.Normal,
		} {
			var seamX, interiorX float64
			for y := 0; y < opts.Height; y++ {
				seamX += tcrkPixelDelta(img, 0, y, opts.Width-1, y)
				interiorX += tcrkPixelDelta(img, 32, y, 33, y)
			}
			seamX /= float64(opts.Height)
			interiorX /= float64(opts.Height)

			var seamY, interiorY float64
			for x := 0; x < opts.Width; x++ {
				seamY += tcrkPixelDelta(img, x, 0, x, opts.Height-1)
				interiorY += tcrkPixelDelta(img, x, 32, x, 33)
			}
			seamY /= float64(opts.Width)
			interiorY /= float64(opts.Width)

			if seamX > math.Max(interiorX*2.2, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", prStr, mapName, seamX, interiorX)
			}
			if seamY > math.Max(interiorY*2.2, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", prStr, mapName, seamY, interiorY)
			}
		}
	}
}

func TestGenerateCorkParameters(t *testing.T) {
	base := DefaultTexCorkOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexCorkBoard

	imgBase, _, err := GenerateCork(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	checks := []struct {
		name string
		edit func(*TexCorkOptions)
	}{
		{"scale", func(o *TexCorkOptions) { o.Scale = 2.0 }},
		{"grainSize", func(o *TexCorkOptions) { o.GrainSize = 2.0 }},
		{"poreDepth", func(o *TexCorkOptions) { o.PoreDepth = 0.95 }},
		{"colorVariation", func(o *TexCorkOptions) { o.ColorVariation = 0.05 }},
		{"wear", func(o *TexCorkOptions) { o.Wear = 0.9 }},
	}

	for _, tc := range checks {
		opts := base
		tc.edit(&opts)
		img, _, err := GenerateCork(opts)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if bytes.Equal(imgBase.Pix, img.Pix) {
			t.Fatalf("expected changing %s to produce distinct output", tc.name)
		}
	}
}

func TestGenerateCorkDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexCorkOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexCorkTiled
	opts.Seed = 77

	img1, rep1, err := GenerateCork(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateCork(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateCork(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateCorkFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "cork_albedo.png")
	normalPath := filepath.Join(dir, "sub", "cork_normal.png")
	roughPath := filepath.Join(dir, "sub", "cork_roughness.png")
	heightPath := filepath.Join(dir, "sub", "cork_height.png")
	aoPath := filepath.Join(dir, "sub", "cork_ao.png")

	opts := DefaultTexCorkOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexCorkNatural
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateCorkFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateCorkFile: %v", err)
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

func TestGenerateCorkValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexCorkOptions)
	}{
		{"negative width", func(o *TexCorkOptions) { o.Width = -1 }},
		{"huge width", func(o *TexCorkOptions) { o.Width = MaxTexCorkDim + 1 }},
		{"negative height", func(o *TexCorkOptions) { o.Height = -4 }},
		{"huge height", func(o *TexCorkOptions) { o.Height = MaxTexCorkDim + 1 }},
		{"bad preset", func(o *TexCorkOptions) { o.Preset = "oak" }},
		{"bad mode", func(o *TexCorkOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexCorkOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexCorkOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexCorkOptions) { o.Scale = math.NaN() }},
		{"grainSize too low", func(o *TexCorkOptions) { o.GrainSize = 0.1 }},
		{"grainSize too high", func(o *TexCorkOptions) { o.GrainSize = 5.0 }},
		{"poreDepth negative", func(o *TexCorkOptions) { o.PoreDepth = -0.1 }},
		{"poreDepth too high", func(o *TexCorkOptions) { o.PoreDepth = 1.2 }},
		{"poreDepth Inf", func(o *TexCorkOptions) { o.PoreDepth = math.Inf(1) }},
		{"colorVariation negative", func(o *TexCorkOptions) { o.ColorVariation = -0.2 }},
		{"colorVariation too high", func(o *TexCorkOptions) { o.ColorVariation = 1.5 }},
		{"wear negative", func(o *TexCorkOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexCorkOptions) { o.Wear = 1.5 }},
	}

	for _, tc := range cases {
		opts := DefaultTexCorkOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateCork(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateCorkFile("", DefaultTexCorkOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tcrkPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
