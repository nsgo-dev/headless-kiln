package mediatexwear

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateVelvetAllPresets(t *testing.T) {
	presets := ListTexVelvetPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexVelvetPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexVelvetOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateVelvet(opts)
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
		if rep.MeanRoughness < 0.35 || rep.MeanRoughness > 0.95 {
			t.Fatalf("preset %q expected velvet PBR roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO < 0.30 || rep.MeanAO > 0.99 {
			t.Fatalf("preset %q expected balanced AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.03 || rep.ContrastStdDev <= 0.015 {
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

func TestGenerateVelvetAllModes(t *testing.T) {
	opts := DefaultTexVelvetOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexVelvetTufted

	set, _, err := GenerateVelvetSet(opts)
	if err != nil {
		t.Fatalf("GenerateVelvetSet: %v", err)
	}

	modeImgs := map[TexVelvetMode]*image.NRGBA{
		TexVelvetAlbedo:    set.Albedo,
		TexVelvetNormal:    set.Normal,
		TexVelvetRoughness: set.Roughness,
		TexVelvetHeight:    set.Height,
		TexVelvetAO:        set.AO,
	}
	for _, mStr := range ListTexVelvetModes() {
		m, err := ParseTexVelvetMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateVelvet(o2)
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

	// Verify grayscale maps are strictly opaque grayscale, and normal map is valid tangent-space RGB.
	nonFlatNormals := 0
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
			t.Fatalf("normal pixel %d alpha=%d, want 255", i/4, na)
		}
		if nb < 128 {
			t.Fatalf("normal pixel %d has negative Z (B=%d)", i/4, nb)
		}
		if nr != 128 || ng != 128 {
			nonFlatNormals++
		}
	}
	if nonFlatNormals < len(set.Normal.Pix)/8 {
		t.Fatalf("expected non-flat tangent-space normals, got %d/%d", nonFlatNormals, len(set.Normal.Pix)/4)
	}
}

func TestGenerateVelvetSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexVelvetPresets() {
		preset, err := ParseTexVelvetPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexVelvetOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 1.5
		opts.TuftCount = 3
		opts.Seed = 42

		set, _, err := GenerateVelvetSet(opts)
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
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tvlvPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tvlvPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tvlvPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tvlvPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.2, 18.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 18.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateVelvetParameters(t *testing.T) {
	base := DefaultTexVelvetOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexVelvetCrushed

	imgBase, _, err := GenerateVelvet(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	checkChanged := func(name string, edit func(*TexVelvetOptions)) {
		t.Helper()
		o := base
		edit(&o)
		img, _, err := GenerateVelvet(o)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if bytes.Equal(imgBase.Pix, img.Pix) {
			t.Fatalf("expected %s to change output", name)
		}
	}

	checkChanged("scale=2.5", func(o *TexVelvetOptions) { o.Scale = 2.5 })
	checkChanged("pileStrength=0.1", func(o *TexVelvetOptions) { o.PileStrength = 0.1 })
	checkChanged("sheen=0.05", func(o *TexVelvetOptions) { o.Sheen = 0.05 })
	checkChanged("crushAmount=0.05", func(o *TexVelvetOptions) { o.CrushAmount = 0.05 })

	// TuftCount specifically controls tufted diamond grid density.
	tuftBase := DefaultTexVelvetOptions()
	tuftBase.Width = 64
	tuftBase.Height = 64
	tuftBase.Preset = TexVelvetTufted
	tuftBase.TuftCount = 3
	imgTuft3, _, err := GenerateVelvet(tuftBase)
	if err != nil {
		t.Fatalf("tuft=3: %v", err)
	}
	tuftBase.TuftCount = 6
	imgTuft6, repTuft6, err := GenerateVelvet(tuftBase)
	if err != nil {
		t.Fatalf("tuft=6: %v", err)
	}
	if repTuft6.TuftCount != 6 || bytes.Equal(imgTuft3.Pix, imgTuft6.Pix) {
		t.Fatalf("expected tuftCount=6 to change tufted output")
	}
}

func TestGenerateVelvetDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexVelvetOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexVelvetDamask
	opts.Seed = 99

	img1, rep1, err := GenerateVelvet(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateVelvet(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 100
	img3, _, err := GenerateVelvet(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateVelvetFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "velvet_albedo.png")
	normalPath := filepath.Join(dir, "sub", "velvet_normal.png")
	roughPath := filepath.Join(dir, "sub", "velvet_roughness.png")
	heightPath := filepath.Join(dir, "sub", "velvet_height.png")
	aoPath := filepath.Join(dir, "sub", "velvet_ao.png")

	opts := DefaultTexVelvetOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexVelvetCorduroy
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateVelvetFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateVelvetFile: %v", err)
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

func TestGenerateVelvetValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexVelvetOptions)
	}{
		{"small width", func(o *TexVelvetOptions) { o.Width = 8 }},
		{"huge width", func(o *TexVelvetOptions) { o.Width = MaxTexVelvetDim + 1 }},
		{"small height", func(o *TexVelvetOptions) { o.Height = 4 }},
		{"huge height", func(o *TexVelvetOptions) { o.Height = MaxTexVelvetDim + 1 }},
		{"bad preset", func(o *TexVelvetOptions) { o.Preset = "silk" }},
		{"bad mode", func(o *TexVelvetOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexVelvetOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexVelvetOptions) { o.Scale = 32.0 }},
		{"scale NaN", func(o *TexVelvetOptions) { o.Scale = math.NaN() }},
		{"pile negative", func(o *TexVelvetOptions) { o.PileStrength = -0.1 }},
		{"pile too high", func(o *TexVelvetOptions) { o.PileStrength = 1.5 }},
		{"sheen negative", func(o *TexVelvetOptions) { o.Sheen = -0.2 }},
		{"sheen Inf", func(o *TexVelvetOptions) { o.Sheen = math.Inf(1) }},
		{"crush negative", func(o *TexVelvetOptions) { o.CrushAmount = -0.05 }},
		{"crush too high", func(o *TexVelvetOptions) { o.CrushAmount = 1.2 }},
		{"tuft negative", func(o *TexVelvetOptions) { o.TuftCount = -1 }},
		{"tuft too high", func(o *TexVelvetOptions) { o.TuftCount = MaxTexVelvetTuftCount + 1 }},
	}

	for _, tc := range cases {
		opts := DefaultTexVelvetOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateVelvet(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateVelvetFile("", DefaultTexVelvetOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tvlvPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
