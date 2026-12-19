package mediatexpixelscale

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGeneratePaisleyAllPresets(t *testing.T) {
	presets := ListTexPaisleyPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexPaisleyPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexPaisleyOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateTexPaisley(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.MotifCoverage <= 0.10 || rep.MotifCoverage >= 0.98 {
			t.Fatalf("preset %q expected balanced motif coverage, got %.4f", pStr, rep.MotifCoverage)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.95 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanRoughness <= 0.15 || rep.MeanRoughness >= 0.98 {
			t.Fatalf("preset %q expected valid mean roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.40 || rep.MeanAO > 1.0 {
			t.Fatalf("preset %q expected valid mean AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.04 || rep.ContrastStdDev <= 0.02 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
	}
}

func TestGeneratePaisleyAllModes(t *testing.T) {
	opts := DefaultTexPaisleyOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexPaisleyBrocade
	opts.MetallicAccent = 0.8

	set, _, err := GenerateTexPaisleySet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexPaisleyMode]*image.NRGBA{
		TexPaisleyAlbedo:    set.Primary,
		TexPaisleyNormal:    set.Normal,
		TexPaisleyRoughness: set.Roughness,
		TexPaisleyHeight:    set.Height,
		TexPaisleyAO:        set.AO,
	}
	for _, mStr := range ListTexPaisleyModes() {
		m, err := ParseTexPaisleyMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexPaisley(o2)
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

	// Verify grayscale maps are opaque grayscale and tangent-space normal map is +Z-facing with relief.
	var normalXYVar float64
	var lowRoughCount, highRoughCount int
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
		nr, ng, nb, na := set.Normal.Pix[i], set.Normal.Pix[i+1], set.Normal.Pix[i+2], set.Normal.Pix[i+3]
		if na != 255 || nb < 128 {
			t.Fatalf("normal pixel %d expected opaque +Z normal, got (%d,%d,%d,%d)", i/4, nr, ng, nb, na)
		}
		normalXYVar += math.Abs(float64(nr)-128.0) + math.Abs(float64(ng)-128.0)

		rv := set.Roughness.Pix[i]
		if rv < 110 {
			lowRoughCount++
		} else if rv > 165 {
			highRoughCount++
		}
	}
	if normalXYVar/float64(opts.Width*opts.Height) < 2.0 {
		t.Fatalf("expected non-flat tangent-space normal relief, got avg XY deviation %.3f", normalXYVar/float64(opts.Width*opts.Height))
	}
	if lowRoughCount == 0 || highRoughCount == 0 {
		t.Fatalf("expected brocade roughness contrast between metallic gold (%d) and matte damask (%d)", lowRoughCount, highRoughCount)
	}
}

func TestGeneratePaisleySeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexPaisleyPresets() {
		preset, err := ParseTexPaisleyPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexPaisleyOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 1.25
		opts.Seed = 42

		set, _, err := GenerateTexPaisleySet(opts, true, true, true, true)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for name, img := range map[string]*image.NRGBA{
			"albedo":    set.Primary,
			"normal":    set.Normal,
			"roughness": set.Roughness,
			"height":    set.Height,
			"ao":        set.AO,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tpsyPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tpsyPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tpsyPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tpsyPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.4, 24.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.4, 24.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGeneratePaisleyParameters(t *testing.T) {
	base := DefaultTexPaisleyOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexPaisleyKashmir

	imgBase, repBase, err := GenerateTexPaisley(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	scaled := base
	scaled.Scale = 2.0
	imgScaled, repScaled, err := GenerateTexPaisley(scaled)
	if err != nil {
		t.Fatalf("scale=2: %v", err)
	}
	if repScaled.Scale != 2.0 || bytes.Equal(imgBase.Pix, imgScaled.Pix) {
		t.Fatalf("expected scale=2 to change output")
	}

	sparse := base
	sparse.MotifDensity = 0.1
	_, repSparse, err := GenerateTexPaisley(sparse)
	if err != nil {
		t.Fatalf("density=0.1: %v", err)
	}
	dense := base
	dense.MotifDensity = 0.95
	_, repDense, err := GenerateTexPaisley(dense)
	if err != nil {
		t.Fatalf("density=0.95: %v", err)
	}
	if repDense.MotifCoverage <= repSparse.MotifCoverage {
		t.Fatalf("expected denser motifs to increase coverage: sparse=%.4f dense=%.4f", repSparse.MotifCoverage, repDense.MotifCoverage)
	}

	flatWeave := base
	flatWeave.Mode = TexPaisleyHeight
	flatWeave.WeaveDepth = 0.0
	imgFlat, _, err := GenerateTexPaisley(flatWeave)
	if err != nil {
		t.Fatalf("weaveDepth=0: %v", err)
	}
	deepWeave := flatWeave
	deepWeave.WeaveDepth = 1.0
	imgDeep, _, err := GenerateTexPaisley(deepWeave)
	if err != nil {
		t.Fatalf("weaveDepth=1: %v", err)
	}
	if bytes.Equal(imgFlat.Pix, imgDeep.Pix) {
		t.Fatalf("expected weaveDepth=0 vs 1 to change height output")
	}

	lowMetal := base
	lowMetal.Preset = TexPaisleyBrocade
	lowMetal.Mode = TexPaisleyRoughness
	lowMetal.MetallicAccent = 0.0
	_, repLowMetal, err := GenerateTexPaisley(lowMetal)
	if err != nil {
		t.Fatalf("metallicAccent=0: %v", err)
	}
	hiMetal := lowMetal
	hiMetal.MetallicAccent = 1.0
	_, repHiMetal, err := GenerateTexPaisley(hiMetal)
	if err != nil {
		t.Fatalf("metallicAccent=1: %v", err)
	}
	if repHiMetal.MeanRoughness >= repLowMetal.MeanRoughness {
		t.Fatalf("expected higher metallicAccent to reduce brocade roughness: low=%.4f hi=%.4f", repLowMetal.MeanRoughness, repHiMetal.MeanRoughness)
	}

	worn := base
	worn.Wear = 0.85
	imgWorn, repWorn, err := GenerateTexPaisley(worn)
	if err != nil {
		t.Fatalf("wear=0.85: %v", err)
	}
	if repWorn.MeanRoughness <= repBase.MeanRoughness || bytes.Equal(imgBase.Pix, imgWorn.Pix) {
		t.Fatalf("expected wear=0.85 to alter albedo and increase roughness (base=%.4f worn=%.4f)", repBase.MeanRoughness, repWorn.MeanRoughness)
	}
}

func TestGeneratePaisleyDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexPaisleyOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexPaisleyPsychedelic
	opts.Seed = 77

	img1, rep1, err := GenerateTexPaisley(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexPaisley(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexPaisley(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGeneratePaisleyFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "paisley_albedo.png")
	normalPath := filepath.Join(dir, "sub", "paisley_normal.png")
	roughPath := filepath.Join(dir, "sub", "paisley_roughness.png")
	heightPath := filepath.Join(dir, "sub", "paisley_height.png")
	aoPath := filepath.Join(dir, "sub", "paisley_ao.png")

	opts := DefaultTexPaisleyOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexPaisleyIndigo
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexPaisleyFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexPaisleyFile: %v", err)
	}
	if rep.Output != albedoPath || rep.NormalOutput != normalPath ||
		rep.RoughnessOutput != roughPath || rep.HeightOutput != heightPath ||
		rep.AOOutput != aoPath {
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

func TestGeneratePaisleyValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexPaisleyOptions)
	}{
		{"negative width", func(o *TexPaisleyOptions) { o.Width = -1 }},
		{"huge width", func(o *TexPaisleyOptions) { o.Width = MaxTexPaisleyDim + 1 }},
		{"negative height", func(o *TexPaisleyOptions) { o.Height = -4 }},
		{"huge height", func(o *TexPaisleyOptions) { o.Height = MaxTexPaisleyDim + 1 }},
		{"bad preset", func(o *TexPaisleyOptions) { o.Preset = "tartan" }},
		{"bad mode", func(o *TexPaisleyOptions) { o.Mode = "specular" }},
		{"scale too low", func(o *TexPaisleyOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexPaisleyOptions) { o.Scale = 5.0 }},
		{"scale NaN", func(o *TexPaisleyOptions) { o.Scale = math.NaN() }},
		{"motifDensity negative", func(o *TexPaisleyOptions) { o.MotifDensity = -0.1 }},
		{"motifDensity too high", func(o *TexPaisleyOptions) { o.MotifDensity = 1.2 }},
		{"motifDensity Inf", func(o *TexPaisleyOptions) { o.MotifDensity = math.Inf(1) }},
		{"weaveDepth negative", func(o *TexPaisleyOptions) { o.WeaveDepth = -0.1 }},
		{"weaveDepth too high", func(o *TexPaisleyOptions) { o.WeaveDepth = 1.5 }},
		{"metallicAccent negative", func(o *TexPaisleyOptions) { o.MetallicAccent = -0.1 }},
		{"metallicAccent too high", func(o *TexPaisleyOptions) { o.MetallicAccent = 1.1 }},
		{"wear negative", func(o *TexPaisleyOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexPaisleyOptions) { o.Wear = 1.3 }},
	}

	for _, tc := range cases {
		opts := DefaultTexPaisleyOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexPaisley(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexPaisleyFile("", DefaultTexPaisleyOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tpsyPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
