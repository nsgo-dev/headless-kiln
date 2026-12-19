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

func TestGenerateSuedeAllPresets(t *testing.T) {
	presets := ListTexSuedePresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	lumaByPreset := make(map[string]float64, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexSuedePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexSuedeOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateSuede(opts)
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
		if rep.MeanRoughness < 0.55 || rep.MeanRoughness > 0.96 {
			t.Fatalf("preset %q expected matte suede roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO < 0.60 || rep.MeanAO > 0.99 {
			t.Fatalf("preset %q expected plausible AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.01 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}

		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
		lumaByPreset[pStr] = rep.MeanLuminance
	}

	// Alcantara charcoal should be clearly darker than warm tan buckskin.
	if lumaByPreset[string(TexSuedeAlcantara)] >= lumaByPreset[string(TexSuedeBuckskin)]*0.55 {
		t.Fatalf("expected charcoal alcantara (%.4f) much darker than camel buckskin (%.4f)",
			lumaByPreset[string(TexSuedeAlcantara)], lumaByPreset[string(TexSuedeBuckskin)])
	}
}

func TestGenerateSuedeAllModesAndMaps(t *testing.T) {
	opts := DefaultTexSuedeOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexSuedeStitched

	set, _, err := GenerateSuedeSet(opts)
	if err != nil {
		t.Fatalf("GenerateSuedeSet: %v", err)
	}

	modeImgs := map[TexSuedeMode]*image.NRGBA{
		TexSuedeAlbedo:    set.Albedo,
		TexSuedeNormal:    set.Normal,
		TexSuedeRoughness: set.Roughness,
		TexSuedeHeight:    set.Height,
		TexSuedeAO:        set.AO,
	}

	for _, mStr := range ListTexSuedeModes() {
		m, err := ParseTexSuedeMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateSuede(o2)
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

	// Verify roughness, height, and AO are opaque grayscale, and normal map has valid +Z tangent-space normals.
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
			t.Fatalf("normal pixel %d alpha=%d, want 255", i/4, na)
		}
		if nb < 128 {
			t.Fatalf("normal pixel %d has non-positive Z channel: (%d,%d,%d)", i/4, nr, ng, nb)
		}
		nx := float64(nr)/255.0*2.0 - 1.0
		ny := float64(ng)/255.0*2.0 - 1.0
		nz := float64(nb)/255.0*2.0 - 1.0
		length := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if math.Abs(length-1.0) > 0.06 {
			t.Fatalf("normal pixel %d not unit length (len=%.4f): (%d,%d,%d)", i/4, length, nr, ng, nb)
		}
	}
}

func TestGenerateSuedeSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexSuedePresets() {
		preset, err := ParseTexSuedePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexSuedeOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 3.5
		opts.Seed = 42

		set, _, err := GenerateSuedeSet(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		maps := map[string]*image.NRGBA{
			"albedo":    set.Albedo,
			"normal":    set.Normal,
			"roughness": set.Roughness,
			"height":    set.Height,
			"ao":        set.AO,
		}
		for mapName, img := range maps {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tsudPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tsudPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tsudPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tsudPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.2, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateSuedeParameters(t *testing.T) {
	base := DefaultTexSuedeOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexSuedeStitched

	imgBase, _, err := GenerateSuede(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	cases := []struct {
		name string
		edit func(*TexSuedeOptions)
	}{
		{"scale", func(o *TexSuedeOptions) { o.Scale = 8.0 }},
		{"napStrength", func(o *TexSuedeOptions) { o.NapStrength = 0.05 }},
		{"grainScale", func(o *TexSuedeOptions) { o.GrainScale = 2.5 }},
		{"scuffAmount", func(o *TexSuedeOptions) { o.ScuffAmount = 0.95 }},
		{"stitching", func(o *TexSuedeOptions) { o.Stitching = 0.0 }},
	}

	for _, tc := range cases {
		mod := base
		tc.edit(&mod)
		imgMod, _, err := GenerateSuede(mod)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if bytes.Equal(imgBase.Pix, imgMod.Pix) {
			t.Fatalf("expected changing %s to alter suede output", tc.name)
		}
	}
}

func TestGenerateSuedeDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexSuedeOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexSuedeDistressed
	opts.Seed = 77

	set1, rep1, err := GenerateSuedeSet(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	set2, rep2, err := GenerateSuedeSet(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(set1.Albedo.Pix, set2.Albedo.Pix) ||
		!bytes.Equal(set1.Normal.Pix, set2.Normal.Pix) ||
		!bytes.Equal(set1.Roughness.Pix, set2.Roughness.Pix) ||
		!bytes.Equal(set1.Height.Pix, set2.Height.Pix) ||
		!bytes.Equal(set1.AO.Pix, set2.AO.Pix) ||
		rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic PBR output")
	}

	opts.Seed = 78
	img3, _, err := GenerateSuede(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(set1.Albedo.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateSuedeFilesMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "suede_albedo.png")
	normalPath := filepath.Join(dir, "sub", "suede_normal.png")
	roughPath := filepath.Join(dir, "sub", "suede_roughness.png")
	heightPath := filepath.Join(dir, "sub", "suede_height.png")
	aoPath := filepath.Join(dir, "sub", "suede_ao.png")

	opts := DefaultTexSuedeOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexSuedeNubuck
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateSuedeFiles(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateSuedeFiles: %v", err)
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

func TestGenerateSuedeValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexSuedeOptions)
	}{
		{"negative width", func(o *TexSuedeOptions) { o.Width = -1 }},
		{"huge width", func(o *TexSuedeOptions) { o.Width = MaxTexSuedeDim + 1 }},
		{"negative height", func(o *TexSuedeOptions) { o.Height = -4 }},
		{"huge height", func(o *TexSuedeOptions) { o.Height = MaxTexSuedeDim + 1 }},
		{"bad preset", func(o *TexSuedeOptions) { o.Preset = "velvet" }},
		{"bad mode", func(o *TexSuedeOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexSuedeOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexSuedeOptions) { o.Scale = 32.0 }},
		{"scale NaN", func(o *TexSuedeOptions) { o.Scale = math.NaN() }},
		{"nap negative", func(o *TexSuedeOptions) { o.NapStrength = -0.1 }},
		{"nap too high", func(o *TexSuedeOptions) { o.NapStrength = 1.5 }},
		{"grain too low", func(o *TexSuedeOptions) { o.GrainScale = 0.1 }},
		{"grain too high", func(o *TexSuedeOptions) { o.GrainScale = 8.0 }},
		{"scuff negative", func(o *TexSuedeOptions) { o.ScuffAmount = -0.1 }},
		{"scuff Inf", func(o *TexSuedeOptions) { o.ScuffAmount = math.Inf(1) }},
		{"stitching negative", func(o *TexSuedeOptions) { o.Stitching = -0.2 }},
		{"stitching too high", func(o *TexSuedeOptions) { o.Stitching = 1.2 }},
	}

	for _, tc := range cases {
		opts := DefaultTexSuedeOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateSuede(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateSuedeFiles("", DefaultTexSuedeOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tsudPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
