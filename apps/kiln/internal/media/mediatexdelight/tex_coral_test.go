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

func TestGenerateCoralAllPresets(t *testing.T) {
	presets := ListTexCoralPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	reports := make(map[string]TexCoralReport, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexCoralPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexCoralOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateCoral(opts)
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
		if rep.MeanRoughness <= 0.15 || rep.MeanRoughness >= 0.98 {
			t.Fatalf("preset %q expected valid mean roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.20 || rep.MeanAO >= 0.99 {
			t.Fatalf("preset %q expected balanced mean AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.02 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
		reports[pStr] = rep
	}

	if reports["bleached"].MeanLuminance <= reports["biolum"].MeanLuminance {
		t.Fatalf("expected bleached coral (%.4f) to be brighter than biolum coral (%.4f)",
			reports["bleached"].MeanLuminance, reports["biolum"].MeanLuminance)
	}
	if reports["bleached"].MeanRoughness <= reports["reef"].MeanRoughness {
		t.Fatalf("expected chalky bleached coral (%.4f) to be rougher than wet reef coral (%.4f)",
			reports["bleached"].MeanRoughness, reports["reef"].MeanRoughness)
	}
}

func TestGenerateCoralAllModes(t *testing.T) {
	opts := DefaultTexCoralOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexCoralBrain

	set, _, err := GenerateCoralSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("GenerateCoralSet: %v", err)
	}

	modeImgs := map[TexCoralMode]*image.NRGBA{
		TexCoralAlbedo:    set.Primary,
		TexCoralNormal:    set.Normal,
		TexCoralRoughness: set.Roughness,
		TexCoralHeight:    set.Height,
		TexCoralAO:        set.AO,
	}
	for _, mStr := range ListTexCoralModes() {
		m, err := ParseTexCoralMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateCoral(o2)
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
	var normalTiltCount int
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
		nr := (float64(set.Normal.Pix[i+0])/255.0)*2.0 - 1.0
		ng := (float64(set.Normal.Pix[i+1])/255.0)*2.0 - 1.0
		nb := (float64(set.Normal.Pix[i+2])/255.0)*2.0 - 1.0
		if set.Normal.Pix[i+3] != 255 {
			t.Fatalf("normal pixel %d not opaque: alpha=%d", i/4, set.Normal.Pix[i+3])
		}
		if nb <= 0 {
			t.Fatalf("normal pixel %d has non-positive Z: (%d,%d,%d)", i/4, set.Normal.Pix[i+0], set.Normal.Pix[i+1], set.Normal.Pix[i+2])
		}
		length := math.Sqrt(nr*nr + ng*ng + nb*nb)
		if math.Abs(length-1.0) > 0.05 {
			t.Fatalf("normal pixel %d not near unit length: %.4f", i/4, length)
		}
		if math.Abs(nr) > 0.08 || math.Abs(ng) > 0.08 {
			normalTiltCount++
		}
	}
	if normalTiltCount == 0 {
		t.Fatalf("expected non-flat tangent normals on coral relief")
	}
}

func TestGenerateCoralSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexCoralPresets() {
		preset, err := ParseTexCoralPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexCoralOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 1.35
		opts.RidgeFreq = 1.4
		opts.Seed = 42

		set, _, err := GenerateCoralSet(opts, true, false, false, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		p, err := tcrlResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve params %q: %v", pStr, err)
		}
		for i := 0; i < 32; i++ {
			tVal := (float64(i) + 0.5) / 32.0
			a := tcrlEvalPixel(p, 0.0, tVal)
			b := tcrlEvalPixel(p, 1.0, tVal)
			if math.Abs(a.height-b.height) > 1e-12 || math.Abs(a.roughness-b.roughness) > 1e-12 || math.Abs(a.ao-b.ao) > 1e-12 {
				t.Fatalf("preset %q not strictly periodic in U at v=%.4f: %+v vs %+v", pStr, tVal, a, b)
			}
			c := tcrlEvalPixel(p, tVal, 0.0)
			d := tcrlEvalPixel(p, tVal, 1.0)
			if math.Abs(c.height-d.height) > 1e-12 || math.Abs(c.roughness-d.roughness) > 1e-12 || math.Abs(c.ao-d.ao) > 1e-12 {
				t.Fatalf("preset %q not strictly periodic in V at u=%.4f: %+v vs %+v", pStr, tVal, c, d)
			}
		}

		for label, img := range map[string]*image.NRGBA{
			"albedo": set.Primary,
			"normal": set.Normal,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tcrlPixelDelta(img, 0, y, opts.Width-1, y)
				for x := 0; x < opts.Width-1; x++ {
					interiorXDiff += tcrlPixelDelta(img, x, y, x+1, y)
				}
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height * (opts.Width - 1))

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tcrlPixelDelta(img, x, 0, x, opts.Height-1)
				for y := 0; y < opts.Height-1; y++ {
					interiorYDiff += tcrlPixelDelta(img, x, y, x, y+1)
				}
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width * (opts.Height - 1))

			if seamXDiff > math.Max(interiorXDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, label, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, label, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateCoralParameters(t *testing.T) {
	base := DefaultTexCoralOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexCoralReef

	imgBase, _, err := GenerateCoral(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	hiScale := base
	hiScale.Scale = 2.5
	imgScale, repScale, err := GenerateCoral(hiScale)
	if err != nil {
		t.Fatalf("scale=2.5: %v", err)
	}
	if repScale.Scale != 2.5 || bytes.Equal(imgBase.Pix, imgScale.Pix) {
		t.Fatalf("expected scale=2.5 to change output")
	}

	hiRidge := base
	hiRidge.RidgeFreq = 2.5
	imgRidge, repRidge, err := GenerateCoral(hiRidge)
	if err != nil {
		t.Fatalf("ridgeFreq=2.5: %v", err)
	}
	if repRidge.RidgeFreq != 2.5 || bytes.Equal(imgBase.Pix, imgRidge.Pix) {
		t.Fatalf("expected ridgeFreq=2.5 to change output")
	}

	hiPore := base
	hiPore.PoreDepth = 0.95
	imgPore, repPore, err := GenerateCoral(hiPore)
	if err != nil {
		t.Fatalf("poreDepth=0.95: %v", err)
	}
	if repPore.PoreDepth != 0.95 || bytes.Equal(imgBase.Pix, imgPore.Pix) {
		t.Fatalf("expected poreDepth=0.95 to change output")
	}

	dry := base
	dry.Wetness = 0.0
	_, repDry, err := GenerateCoral(dry)
	if err != nil {
		t.Fatalf("wetness=0: %v", err)
	}
	wet := base
	wet.Wetness = 1.0
	_, repWet, err := GenerateCoral(wet)
	if err != nil {
		t.Fatalf("wetness=1: %v", err)
	}
	if repWet.MeanRoughness >= repDry.MeanRoughness {
		t.Fatalf("expected wetness=1 (%.4f) to produce lower roughness than wetness=0 (%.4f)",
			repWet.MeanRoughness, repDry.MeanRoughness)
	}

	lowVar := base
	lowVar.ColorVariation = 0.0
	imgLowVar, _, err := GenerateCoral(lowVar)
	if err != nil {
		t.Fatalf("colorVariation=0: %v", err)
	}
	hiVar := base
	hiVar.ColorVariation = 1.0
	imgHiVar, _, err := GenerateCoral(hiVar)
	if err != nil {
		t.Fatalf("colorVariation=1: %v", err)
	}
	if bytes.Equal(imgLowVar.Pix, imgHiVar.Pix) {
		t.Fatalf("expected colorVariation=0 vs 1 to produce distinct outputs")
	}
}

func TestGenerateCoralDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexCoralOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexCoralHoneycomb
	opts.Seed = 77

	img1, rep1, err := GenerateCoral(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateCoral(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateCoral(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateCoralFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "coral_albedo.png")
	normalPath := filepath.Join(dir, "sub", "coral_normal.png")
	roughPath := filepath.Join(dir, "sub", "coral_roughness.png")
	heightPath := filepath.Join(dir, "sub", "coral_height.png")
	aoPath := filepath.Join(dir, "sub", "coral_ao.png")

	opts := DefaultTexCoralOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexCoralBiolum
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateCoralFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateCoralFile: %v", err)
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

func TestGenerateCoralValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexCoralOptions)
	}{
		{"negative width", func(o *TexCoralOptions) { o.Width = -1 }},
		{"huge width", func(o *TexCoralOptions) { o.Width = MaxTexCoralDim + 1 }},
		{"negative height", func(o *TexCoralOptions) { o.Height = -4 }},
		{"huge height", func(o *TexCoralOptions) { o.Height = MaxTexCoralDim + 1 }},
		{"bad preset", func(o *TexCoralOptions) { o.Preset = "granite" }},
		{"bad mode", func(o *TexCoralOptions) { o.Mode = "specular" }},
		{"scale too low", func(o *TexCoralOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexCoralOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexCoralOptions) { o.Scale = math.NaN() }},
		{"ridgeFreq too low", func(o *TexCoralOptions) { o.RidgeFreq = 0.1 }},
		{"ridgeFreq too high", func(o *TexCoralOptions) { o.RidgeFreq = 5.0 }},
		{"poreDepth negative", func(o *TexCoralOptions) { o.PoreDepth = -0.1 }},
		{"poreDepth too high", func(o *TexCoralOptions) { o.PoreDepth = 1.2 }},
		{"wetness negative", func(o *TexCoralOptions) { o.Wetness = -0.1 }},
		{"wetness too high", func(o *TexCoralOptions) { o.Wetness = 1.2 }},
		{"colorVariation negative", func(o *TexCoralOptions) { o.ColorVariation = -0.1 }},
		{"colorVariation Inf", func(o *TexCoralOptions) { o.ColorVariation = math.Inf(1) }},
	}

	for _, tc := range cases {
		opts := DefaultTexCoralOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateCoral(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateCoralFile("", DefaultTexCoralOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tcrlPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
