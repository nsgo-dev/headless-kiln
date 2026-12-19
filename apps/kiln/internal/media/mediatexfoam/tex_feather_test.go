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

func TestGenerateFeatherAllPresets(t *testing.T) {
	presets := ListTexFeatherPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	reports := make(map[string]TexFeatherReport, len(presets))

	for _, presetStr := range presets {
		preset, err := ParseTexFeatherPreset(presetStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", presetStr, err)
		}
		opts := DefaultTexFeatherOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateTexFeather(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", presetStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", presetStr, img.Bounds())
		}
		if rep.Preset != presetStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", presetStr, rep)
		}
		if rep.FeatherCoverage <= 0.50 {
			t.Fatalf("preset %q expected high feather coverage, got %.4f", presetStr, rep.FeatherCoverage)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.95 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", presetStr, rep.MeanHeight)
		}
		if rep.MeanAO <= 0.30 || rep.MeanAO >= 0.99 {
			t.Fatalf("preset %q expected realistic mean AO, got %.4f", presetStr, rep.MeanAO)
		}
		if rep.ContrastStdDev <= 0.01 {
			t.Fatalf("preset %q expected visible contrast, got %.4f", presetStr, rep.ContrastStdDev)
		}

		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", presetStr, prevName)
			}
		}
		seen[presetStr] = append([]byte(nil), img.Pix...)
		reports[presetStr] = rep
	}

	if reports["swan"].MeanLuminance <= reports["hawk"].MeanLuminance {
		t.Fatalf("expected swan (%.4f) to be brighter than hawk (%.4f)", reports["swan"].MeanLuminance, reports["hawk"].MeanLuminance)
	}
	if reports["raven"].MeanLuminance >= reports["hawk"].MeanLuminance {
		t.Fatalf("expected raven (%.4f) to be darker than hawk (%.4f)", reports["raven"].MeanLuminance, reports["hawk"].MeanLuminance)
	}
	if reports["peacock"].MeanRoughness >= reports["hawk"].MeanRoughness {
		t.Fatalf("expected peacock (%.4f) to have lower roughness than hawk (%.4f)", reports["peacock"].MeanRoughness, reports["hawk"].MeanRoughness)
	}
	if reports["raven"].MeanRoughness >= reports["swan"].MeanRoughness {
		t.Fatalf("expected raven (%.4f) to be glossier than swan (%.4f)", reports["raven"].MeanRoughness, reports["swan"].MeanRoughness)
	}
}

func TestGenerateFeatherAllModesAndPBRMaps(t *testing.T) {
	opts := DefaultTexFeatherOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexFeatherPeacock

	set, _, err := GenerateTexFeatherSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexFeatherSet: %v", err)
	}

	modeImgs := map[TexFeatherMode]*image.NRGBA{
		TexFeatherModeAlbedo:    set.Albedo,
		TexFeatherModeNormal:    set.Normal,
		TexFeatherModeRoughness: set.Roughness,
		TexFeatherModeHeight:    set.Height,
		TexFeatherModeAO:        set.AO,
	}

	for _, mStr := range ListTexFeatherModes() {
		m, err := ParseTexFeatherMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexFeather(o2)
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

	// Verify roughness, height, and AO are strictly opaque grayscale, and normal map is valid tangent-space RGB.
	var normalZSum float64
	var normalNonFlat int
	nPix := opts.Width * opts.Height

	for i := 0; i < len(set.Albedo.Pix); i += 4 {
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
			t.Fatalf("normal pixel %d has negative Z component: b=%d", i/4, nb)
		}
		normalZSum += float64(nb)
		if nr != 128 || ng != 128 {
			normalNonFlat++
		}
	}

	if normalZSum/float64(nPix) < 180.0 {
		t.Fatalf("expected tangent-space normal map mean B > 180, got %.2f", normalZSum/float64(nPix))
	}
	if normalNonFlat < nPix/2 {
		t.Fatalf("expected rich normal relief across feather surface, got %d/%d non-flat pixels", normalNonFlat, nPix)
	}
}

func TestGenerateFeatherSeamlessWrap(t *testing.T) {
	for _, presetStr := range ListTexFeatherPresets() {
		preset, err := ParseTexFeatherPreset(presetStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", presetStr, err)
		}
		for _, rows := range []int{6, 5} {
			opts := DefaultTexFeatherOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Preset = preset
			opts.Rows = rows
			opts.Cols = 4
			opts.Seed = 42

			set, _, err := GenerateTexFeatherSet(opts)
			if err != nil {
				t.Fatalf("preset %q rows=%d failed: %v", presetStr, rows, err)
			}

			for mapName, img := range map[string]*image.NRGBA{
				"albedo": set.Albedo,
				"height": set.Height,
				"normal": set.Normal,
			} {
				var seamXDiff, interiorXDiff float64
				for y := 0; y < opts.Height; y++ {
					seamXDiff += tfthTestPixelDelta(img, 0, y, opts.Width-1, y)
					interiorXDiff += tfthTestPixelDelta(img, 32, y, 33, y)
				}
				seamXDiff /= float64(opts.Height)
				interiorXDiff /= float64(opts.Height)

				var seamYDiff, interiorYDiff float64
				for x := 0; x < opts.Width; x++ {
					seamYDiff += tfthTestPixelDelta(img, x, 0, x, opts.Height-1)
					interiorYDiff += tfthTestPixelDelta(img, x, 32, x, 33)
				}
				seamYDiff /= float64(opts.Width)
				interiorYDiff /= float64(opts.Width)

				if seamXDiff > math.Max(interiorXDiff*2.4, 24.0) {
					t.Fatalf("preset %q rows=%d %s X wrap discontinuity: seam=%.2f interior=%.2f", presetStr, rows, mapName, seamXDiff, interiorXDiff)
				}
				if seamYDiff > math.Max(interiorYDiff*2.4, 24.0) {
					t.Fatalf("preset %q rows=%d %s Y wrap discontinuity: seam=%.2f interior=%.2f", presetStr, rows, mapName, seamYDiff, interiorYDiff)
				}
			}
		}
	}
}

func TestGenerateFeatherParameters(t *testing.T) {
	base := DefaultTexFeatherOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexFeatherParrot

	imgBase, _, err := GenerateTexFeather(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	gridOpts := base
	gridOpts.Rows = 10
	gridOpts.Cols = 7
	imgGrid, repGrid, err := GenerateTexFeather(gridOpts)
	if err != nil {
		t.Fatalf("grid: %v", err)
	}
	if repGrid.Rows != 10 || repGrid.Cols != 7 || bytes.Equal(imgBase.Pix, imgGrid.Pix) {
		t.Fatalf("expected rows/cols change to alter output")
	}

	barbOpts := base
	barbOpts.BarbDensity = 0.05
	imgBarbLow, _, err := GenerateTexFeather(barbOpts)
	if err != nil {
		t.Fatalf("barb low: %v", err)
	}
	barbOpts.BarbDensity = 0.95
	imgBarbHi, _, err := GenerateTexFeather(barbOpts)
	if err != nil {
		t.Fatalf("barb high: %v", err)
	}
	if bytes.Equal(imgBarbLow.Pix, imgBarbHi.Pix) {
		t.Fatalf("expected barbDensity to alter output")
	}

	ovOpts := base
	ovOpts.Overlap = 0.05
	imgOvLow, repOvLow, err := GenerateTexFeather(ovOpts)
	if err != nil {
		t.Fatalf("overlap low: %v", err)
	}
	ovOpts.Overlap = 0.95
	imgOvHi, repOvHi, err := GenerateTexFeather(ovOpts)
	if err != nil {
		t.Fatalf("overlap high: %v", err)
	}
	if bytes.Equal(imgOvLow.Pix, imgOvHi.Pix) || repOvHi.FeatherCoverage < repOvLow.FeatherCoverage {
		t.Fatalf("expected higher overlap to increase coverage and alter output: low=%.4f hi=%.4f", repOvLow.FeatherCoverage, repOvHi.FeatherCoverage)
	}

	iriOpts := base
	iriOpts.Preset = TexFeatherRaven
	iriOpts.Iridescence = 0.0
	imgIriLow, _, err := GenerateTexFeather(iriOpts)
	if err != nil {
		t.Fatalf("iridescence low: %v", err)
	}
	iriOpts.Iridescence = 1.0
	imgIriHi, _, err := GenerateTexFeather(iriOpts)
	if err != nil {
		t.Fatalf("iridescence high: %v", err)
	}
	if bytes.Equal(imgIriLow.Pix, imgIriHi.Pix) {
		t.Fatalf("expected iridescence to alter output")
	}
}

func TestGenerateFeatherDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexFeatherOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFeatherHawk
	opts.Seed = 77

	img1, rep1, err := GenerateTexFeather(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexFeather(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexFeather(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateFeatherFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "feather_albedo.png")
	normalPath := filepath.Join(dir, "sub", "feather_normal.png")
	roughPath := filepath.Join(dir, "sub", "feather_roughness.png")
	heightPath := filepath.Join(dir, "sub", "feather_height.png")
	aoPath := filepath.Join(dir, "sub", "feather_ao.png")

	opts := DefaultTexFeatherOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFeatherPeacock
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexFeatherFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFeatherFile: %v", err)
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

func TestGenerateFeatherValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexFeatherOptions)
	}{
		{"small width", func(o *TexFeatherOptions) { o.Width = MinTexFeatherDim - 1 }},
		{"huge width", func(o *TexFeatherOptions) { o.Width = MaxTexFeatherDim + 1 }},
		{"small height", func(o *TexFeatherOptions) { o.Height = MinTexFeatherDim - 1 }},
		{"huge height", func(o *TexFeatherOptions) { o.Height = MaxTexFeatherDim + 1 }},
		{"bad preset", func(o *TexFeatherOptions) { o.Preset = "phoenix" }},
		{"bad mode", func(o *TexFeatherOptions) { o.Mode = "metallic" }},
		{"rows too low", func(o *TexFeatherOptions) { o.Rows = 1 }},
		{"rows too high", func(o *TexFeatherOptions) { o.Rows = MaxTexFeatherGrid + 1 }},
		{"cols too low", func(o *TexFeatherOptions) { o.Cols = 1 }},
		{"cols too high", func(o *TexFeatherOptions) { o.Cols = MaxTexFeatherGrid + 1 }},
		{"barbDensity negative", func(o *TexFeatherOptions) { o.BarbDensity = -0.1 }},
		{"barbDensity too high", func(o *TexFeatherOptions) { o.BarbDensity = 1.2 }},
		{"barbDensity NaN", func(o *TexFeatherOptions) { o.BarbDensity = math.NaN() }},
		{"overlap negative", func(o *TexFeatherOptions) { o.Overlap = -0.1 }},
		{"overlap too high", func(o *TexFeatherOptions) { o.Overlap = 1.1 }},
		{"overlap Inf", func(o *TexFeatherOptions) { o.Overlap = math.Inf(1) }},
		{"iridescence negative", func(o *TexFeatherOptions) { o.Iridescence = -0.1 }},
		{"iridescence too high", func(o *TexFeatherOptions) { o.Iridescence = 1.5 }},
		{"iridescence NaN", func(o *TexFeatherOptions) { o.Iridescence = math.NaN() }},
	}

	for _, tc := range cases {
		opts := DefaultTexFeatherOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexFeather(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexFeatherFile("", DefaultTexFeatherOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tfthTestPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
