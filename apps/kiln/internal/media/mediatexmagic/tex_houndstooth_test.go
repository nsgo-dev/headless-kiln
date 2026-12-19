package mediatexmagic

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateHoundstoothAllPresets(t *testing.T) {
	presets := ListTexHoundstoothPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	roughByPreset := make(map[string]float64, len(presets))

	for _, prStr := range presets {
		pr, err := ParseTexHoundstoothPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexHoundstoothOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = pr

		img, rep, err := GenerateTexHoundstooth(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", prStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", prStr, img.Bounds())
		}
		if rep.Preset != prStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", prStr, rep)
		}
		if rep.DarkFraction <= 0.25 || rep.DarkFraction >= 0.75 {
			t.Fatalf("preset %q expected balanced dark/light houndstooth fraction, got %.4f", prStr, rep.DarkFraction)
		}
		if rep.MeanHeight <= 0.20 || rep.MeanHeight >= 0.90 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", prStr, rep.MeanHeight)
		}
		if rep.MeanRoughness < 0.45 || rep.MeanRoughness > 0.97 {
			t.Fatalf("preset %q expected woven fabric roughness, got %.4f", prStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.35 || rep.MeanAO >= 0.99 {
			t.Fatalf("preset %q expected realistic weave AO, got %.4f", prStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.05 {
			t.Fatalf("preset %q expected strong houndstooth luminance/contrast, got luma=%.4f contrast=%.4f", prStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", prStr, prevName)
			}
		}
		seen[prStr] = append([]byte(nil), img.Pix...)
		roughByPreset[prStr] = rep.MeanRoughness
	}

	if roughByPreset["puppytooth"] >= roughByPreset["tweed"] {
		t.Fatalf("expected satin puppytooth (%.4f) to be smoother than fuzzy tweed (%.4f)",
			roughByPreset["puppytooth"], roughByPreset["tweed"])
	}
}

func TestGenerateHoundstoothAllModes(t *testing.T) {
	opts := DefaultTexHoundstoothOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexHoundstoothClassic

	set, _, err := GenerateTexHoundstoothSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexHoundstoothMode]*image.NRGBA{
		TexHoundstoothAlbedo:    set.Primary,
		TexHoundstoothNormal:    set.Normal,
		TexHoundstoothRoughness: set.Roughness,
		TexHoundstoothHeight:    set.Height,
		TexHoundstoothAO:        set.AO,
	}
	for _, mStr := range ListTexHoundstoothModes() {
		m, err := ParseTexHoundstoothMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexHoundstooth(o2)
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

	// Verify roughness, height, and AO are strictly opaque grayscale.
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

	// Verify tangent-space normal map points predominantly outward (+Z) with real weave relief.
	var nzSum float64
	var nonFlat int
	for i := 0; i < len(set.Normal.Pix); i += 4 {
		nx := set.Normal.Pix[i+0]
		ny := set.Normal.Pix[i+1]
		nz := set.Normal.Pix[i+2]
		a := set.Normal.Pix[i+3]
		if a != 255 {
			t.Fatalf("normal pixel %d alpha=%d, want 255", i/4, a)
		}
		if nz < 128 {
			t.Fatalf("normal pixel %d has negative Z (%d)", i/4, nz)
		}
		nzSum += float64(nz)
		if math.Abs(float64(nx)-128) > 6 || math.Abs(float64(ny)-128) > 6 {
			nonFlat++
		}
	}
	meanNZ := nzSum / float64(opts.Width*opts.Height)
	if meanNZ < 180 {
		t.Fatalf("expected mean normal Z >= 180, got %.2f", meanNZ)
	}
	if nonFlat < opts.Width*opts.Height/4 {
		t.Fatalf("expected substantial non-flat weave normals, got %d/%d", nonFlat, opts.Width*opts.Height)
	}
}

func TestGenerateHoundstoothSeamlessWrap(t *testing.T) {
	for _, prStr := range ListTexHoundstoothPresets() {
		pr, err := ParseTexHoundstoothPreset(prStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", prStr, err)
		}
		opts := DefaultTexHoundstoothOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = pr
		opts.Scale = 3 // odd repeat count exercises wrap alignment
		opts.ThreadCount = 8
		opts.WeaveDepth = 0.6
		opts.Fuzz = 0.4
		opts.Wear = 0.25
		opts.Seed = 42

		set, _, err := GenerateTexHoundstoothSet(opts, true, true, true, true)
		if err != nil {
			t.Fatalf("preset %q failed: %v", prStr, err)
		}

		for name, img := range map[string]*image.NRGBA{
			"albedo":    set.Primary,
			"normal":    set.Normal,
			"roughness": set.Roughness,
			"height":    set.Height,
			"ao":        set.AO,
		} {
			var seamXDiff, maxInteriorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += thndPixelDelta(img, 0, y, opts.Width-1, y)
			}
			seamXDiff /= float64(opts.Height)
			for x := 0; x < opts.Width-1; x++ {
				var colDiff float64
				for y := 0; y < opts.Height; y++ {
					colDiff += thndPixelDelta(img, x, y, x+1, y)
				}
				colDiff /= float64(opts.Height)
				if colDiff > maxInteriorXDiff {
					maxInteriorXDiff = colDiff
				}
			}

			var seamYDiff, maxInteriorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += thndPixelDelta(img, x, 0, x, opts.Height-1)
			}
			seamYDiff /= float64(opts.Width)
			for y := 0; y < opts.Height-1; y++ {
				var rowDiff float64
				for x := 0; x < opts.Width; x++ {
					rowDiff += thndPixelDelta(img, x, y, x, y+1)
				}
				rowDiff /= float64(opts.Width)
				if rowDiff > maxInteriorYDiff {
					maxInteriorYDiff = rowDiff
				}
			}

			if seamXDiff > math.Max(maxInteriorXDiff*1.15, 2.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f maxInterior=%.2f", prStr, name, seamXDiff, maxInteriorXDiff)
			}
			if seamYDiff > math.Max(maxInteriorYDiff*1.15, 2.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f maxInterior=%.2f", prStr, name, seamYDiff, maxInteriorYDiff)
			}
		}
	}
}

func TestGenerateHoundstoothParameters(t *testing.T) {
	base := DefaultTexHoundstoothOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexHoundstoothTweed

	imgBase, _, err := GenerateTexHoundstooth(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	scaled := base
	scaled.Scale = 6
	imgScale, repScale, err := GenerateTexHoundstooth(scaled)
	if err != nil {
		t.Fatalf("scale=6: %v", err)
	}
	if repScale.Scale != 6 || bytes.Equal(imgBase.Pix, imgScale.Pix) {
		t.Fatalf("expected scale=6 to change output")
	}

	dense := base
	dense.ThreadCount = 16
	imgDense, repDense, err := GenerateTexHoundstooth(dense)
	if err != nil {
		t.Fatalf("threadCount=16: %v", err)
	}
	if repDense.ThreadCount != 16 || bytes.Equal(imgBase.Pix, imgDense.Pix) {
		t.Fatalf("expected threadCount=16 to change output")
	}

	deep := base
	deep.WeaveDepth = 0.95
	imgDeep, repDeep, err := GenerateTexHoundstooth(deep)
	if err != nil {
		t.Fatalf("weaveDepth=0.95: %v", err)
	}
	if repDeep.WeaveDepth != 0.95 || bytes.Equal(imgBase.Pix, imgDeep.Pix) {
		t.Fatalf("expected weaveDepth=0.95 to change output")
	}

	fuzzy := base
	fuzzy.Fuzz = 0.95
	imgFuzz, repFuzz, err := GenerateTexHoundstooth(fuzzy)
	if err != nil {
		t.Fatalf("fuzz=0.95: %v", err)
	}
	if repFuzz.Fuzz != 0.95 || bytes.Equal(imgBase.Pix, imgFuzz.Pix) {
		t.Fatalf("expected fuzz=0.95 to change output")
	}

	worn := base
	worn.Wear = 0.85
	imgWear, repWear, err := GenerateTexHoundstooth(worn)
	if err != nil {
		t.Fatalf("wear=0.85: %v", err)
	}
	if repWear.Wear != 0.85 || bytes.Equal(imgBase.Pix, imgWear.Pix) {
		t.Fatalf("expected wear=0.85 to change output")
	}
}

func TestGenerateHoundstoothDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexHoundstoothOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexHoundstoothGlencheck
	opts.Seed = 77

	img1, rep1, err := GenerateTexHoundstooth(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexHoundstooth(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexHoundstooth(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateHoundstoothFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "houndstooth_albedo.png")
	normalPath := filepath.Join(dir, "sub", "houndstooth_normal.png")
	roughPath := filepath.Join(dir, "sub", "houndstooth_roughness.png")
	heightPath := filepath.Join(dir, "sub", "houndstooth_height.png")
	aoPath := filepath.Join(dir, "sub", "houndstooth_ao.png")

	opts := DefaultTexHoundstoothOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexHoundstoothUpholstery
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexHoundstoothFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexHoundstoothFile: %v", err)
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

func TestGenerateHoundstoothValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexHoundstoothOptions)
	}{
		{"negative width", func(o *TexHoundstoothOptions) { o.Width = -1 }},
		{"huge width", func(o *TexHoundstoothOptions) { o.Width = MaxTexHoundstoothDim + 1 }},
		{"negative height", func(o *TexHoundstoothOptions) { o.Height = -4 }},
		{"huge height", func(o *TexHoundstoothOptions) { o.Height = MaxTexHoundstoothDim + 1 }},
		{"bad preset", func(o *TexHoundstoothOptions) { o.Preset = "tartan" }},
		{"bad mode", func(o *TexHoundstoothOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexHoundstoothOptions) { o.Scale = -1 }},
		{"scale too high", func(o *TexHoundstoothOptions) { o.Scale = MaxTexHoundstoothScale + 1 }},
		{"threadCount too low", func(o *TexHoundstoothOptions) { o.ThreadCount = 2 }},
		{"threadCount too high", func(o *TexHoundstoothOptions) { o.ThreadCount = MaxTexHoundstoothThreadCount + 1 }},
		{"weaveDepth negative", func(o *TexHoundstoothOptions) { o.WeaveDepth = -0.1 }},
		{"weaveDepth too high", func(o *TexHoundstoothOptions) { o.WeaveDepth = 1.2 }},
		{"weaveDepth NaN", func(o *TexHoundstoothOptions) { o.WeaveDepth = math.NaN() }},
		{"fuzz negative", func(o *TexHoundstoothOptions) { o.Fuzz = -0.1 }},
		{"fuzz Inf", func(o *TexHoundstoothOptions) { o.Fuzz = math.Inf(1) }},
		{"wear negative", func(o *TexHoundstoothOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexHoundstoothOptions) { o.Wear = 1.5 }},
	}

	for _, tc := range cases {
		opts := DefaultTexHoundstoothOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexHoundstooth(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexHoundstoothFile("", DefaultTexHoundstoothOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func thndPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
