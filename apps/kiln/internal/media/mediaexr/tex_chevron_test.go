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

func TestGenerateChevronAllPresets(t *testing.T) {
	presets := ListTexChevronPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexChevronPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexChevronOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateTexChevron(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.95 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanRoughness <= 0.10 || rep.MeanRoughness >= 0.98 {
			t.Fatalf("preset %q expected valid PBR roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.25 || rep.MeanAO > 1.0 {
			t.Fatalf("preset %q expected valid mean AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.015 {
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

func TestGenerateChevronAllModesAndPBRMaps(t *testing.T) {
	opts := DefaultTexChevronOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexChevronSciFi

	set, _, err := GenerateTexChevronSet(opts)
	if err != nil {
		t.Fatalf("GenerateTexChevronSet: %v", err)
	}

	modeImgs := map[TexChevronMode]*image.NRGBA{
		TexChevronAlbedo:    set.Albedo,
		TexChevronNormal:    set.Normal,
		TexChevronRoughness: set.Roughness,
		TexChevronHeight:    set.Height,
		TexChevronAO:        set.AO,
	}
	for _, mStr := range ListTexChevronModes() {
		m, err := ParseTexChevronMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexChevron(o2)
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

	// Verify roughness, height, and AO are strictly opaque grayscale, and normal map is valid tangent-space.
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
		if na != 255 || nb <= 127 {
			t.Fatalf("normal pixel %d invalid tangent-space +Z hemisphere: (%d,%d,%d,%d)", i/4, nr, ng, nb, na)
		}
		if nr != 128 || ng != 128 || nb != 255 {
			nonFlatNormals++
		}
	}
	if nonFlatNormals < 200 {
		t.Fatalf("expected visible tangent-space normal relief, got only %d non-flat pixels", nonFlatNormals)
	}
}

func TestGenerateChevronSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexChevronPresets() {
		preset, err := ParseTexChevronPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexChevronOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Cols = 3
		opts.Rows = 7
		opts.Angle = 37.0
		opts.BevelWidth = 0.05
		opts.Wear = 0.35
		opts.Seed = 42

		set, _, err := GenerateTexChevronSet(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for mapName, img := range map[string]*image.NRGBA{
			"albedo":    set.Albedo,
			"normal":    set.Normal,
			"roughness": set.Roughness,
			"height":    set.Height,
			"ao":        set.AO,
		} {
			var seamXDiff, interiorXDiff float64
			for y := range opts.Height {
				seamXDiff += tchvPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tchvPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := range opts.Width {
				seamYDiff += tchvPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tchvPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.4, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.4, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateChevronParametersAndDeterminism(t *testing.T) {
	base := DefaultTexChevronOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexChevronSafety
	base.Seed = 19

	img1, rep1, err := GenerateTexChevron(base)
	if err != nil {
		t.Fatalf("base run 1: %v", err)
	}
	img2, rep2, err := GenerateTexChevron(base)
	if err != nil {
		t.Fatalf("base run 2: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	variants := []struct {
		name string
		edit func(*TexChevronOptions)
	}{
		{"cols", func(o *TexChevronOptions) { o.Cols = 8 }},
		{"rows", func(o *TexChevronOptions) { o.Rows = 14 }},
		{"angle", func(o *TexChevronOptions) { o.Angle = 60 }},
		{"bevelWidth", func(o *TexChevronOptions) { o.BevelWidth = 0.14 }},
		{"wear", func(o *TexChevronOptions) { o.Wear = 0.90 }},
		{"seed", func(o *TexChevronOptions) { o.Seed = 20 }},
	}
	for _, tc := range variants {
		o := base
		tc.edit(&o)
		img, _, err := GenerateTexChevron(o)
		if err != nil {
			t.Fatalf("variant %q: %v", tc.name, err)
		}
		if bytes.Equal(img1.Pix, img.Pix) {
			t.Fatalf("variant %q produced identical pixels to base", tc.name)
		}
	}
}

func TestGenerateChevronFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "chevron_albedo.png")
	normalPath := filepath.Join(dir, "sub", "chevron_normal.png")
	roughPath := filepath.Join(dir, "sub", "chevron_roughness.png")
	heightPath := filepath.Join(dir, "sub", "chevron_height.png")
	aoPath := filepath.Join(dir, "sub", "chevron_ao.png")

	opts := DefaultTexChevronOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexChevronMarble
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexChevronFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexChevronFile: %v", err)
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

func TestGenerateChevronValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexChevronOptions)
	}{
		{"width too small", func(o *TexChevronOptions) { o.Width = MinTexChevronDim - 1 }},
		{"width too large", func(o *TexChevronOptions) { o.Width = MaxTexChevronDim + 1 }},
		{"height too small", func(o *TexChevronOptions) { o.Height = MinTexChevronDim - 1 }},
		{"height too large", func(o *TexChevronOptions) { o.Height = MaxTexChevronDim + 1 }},
		{"bad preset", func(o *TexChevronOptions) { o.Preset = "concrete" }},
		{"bad mode", func(o *TexChevronOptions) { o.Mode = "metallic" }},
		{"cols negative", func(o *TexChevronOptions) { o.Cols = -1 }},
		{"cols too large", func(o *TexChevronOptions) { o.Cols = MaxTexChevronCols + 1 }},
		{"rows negative", func(o *TexChevronOptions) { o.Rows = -1 }},
		{"rows too large", func(o *TexChevronOptions) { o.Rows = MaxTexChevronRows + 1 }},
		{"angle too low", func(o *TexChevronOptions) { o.Angle = 10 }},
		{"angle too high", func(o *TexChevronOptions) { o.Angle = 80 }},
		{"angle NaN", func(o *TexChevronOptions) { o.Angle = math.NaN() }},
		{"bevel negative", func(o *TexChevronOptions) { o.BevelWidth = -0.01 }},
		{"bevel too high", func(o *TexChevronOptions) { o.BevelWidth = 0.5 }},
		{"bevel Inf", func(o *TexChevronOptions) { o.BevelWidth = math.Inf(1) }},
		{"wear negative", func(o *TexChevronOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexChevronOptions) { o.Wear = 1.2 }},
		{"wear NaN", func(o *TexChevronOptions) { o.Wear = math.NaN() }},
	}

	for _, tc := range cases {
		opts := DefaultTexChevronOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexChevron(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexChevronFile("", DefaultTexChevronOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tchvPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
