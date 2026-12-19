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

func TestGenerateFeltAllPresets(t *testing.T) {
	presets := ListTexFeltPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	roughByPreset := make(map[string]float64, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexFeltPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexFeltOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateTexFelt(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.92 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanRoughness < 0.55 || rep.MeanRoughness > 0.98 {
			t.Fatalf("preset %q expected realistic felt roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO < 0.55 || rep.MeanAO > 0.99 {
			t.Fatalf("preset %q expected realistic felt AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.008 {
			t.Fatalf("preset %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", pStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
		roughByPreset[pStr] = rep.MeanRoughness

		// Spot-check signature color character of baize (emerald green dominant).
		if preset == TexFeltBaize {
			var rSum, gSum, bSum float64
			for i := 0; i < len(img.Pix); i += 4 {
				rSum += float64(img.Pix[i+0])
				gSum += float64(img.Pix[i+1])
				bSum += float64(img.Pix[i+2])
			}
			if gSum <= rSum*2.0 || gSum <= bSum*1.2 {
				t.Fatalf("baize preset should be emerald-green dominant, got R=%.0f G=%.0f B=%.0f", rSum, gSum, bSum)
			}
		}
	}

	// Pressed fur-felt hat should be noticeably smoother than coarse boiled yurt wool.
	if roughByPreset["hat"] >= roughByPreset["yurt"] {
		t.Fatalf("expected hat roughness (%.4f) < yurt roughness (%.4f)", roughByPreset["hat"], roughByPreset["yurt"])
	}
}

func TestGenerateFeltAllModes(t *testing.T) {
	opts := DefaultTexFeltOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexFeltAcoustic

	set, _, err := GenerateTexFeltSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexFeltMode]*image.NRGBA{
		TexFeltAlbedo:    set.Primary,
		TexFeltNormal:    set.Normal,
		TexFeltRoughness: set.Roughness,
		TexFeltHeight:    set.Height,
		TexFeltAO:        set.AO,
	}
	for _, mStr := range ListTexFeltModes() {
		m, err := ParseTexFeltMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexFelt(o2)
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

	// Verify roughness, height, and AO are opaque grayscale, and normal map encodes upward tangent-space vectors.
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
			t.Fatalf("normal pixel %d expected opaque +Z tangent vector, got (%d,%d,%d,%d)", i/4, nr, ng, nb, na)
		}
	}
}

func TestGenerateFeltSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexFeltPresets() {
		preset, err := ParseTexFeltPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexFeltOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 1.5
		opts.Pilling = 0.45
		opts.Wear = 0.5
		opts.Seed = 42

		set, _, err := GenerateTexFeltSet(opts, true, false, false, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for label, img := range map[string]*image.NRGBA{"albedo": set.Primary, "normal": set.Normal} {
			var seamXDiff, interiorXDiff float64
			for y := range opts.Height {
				seamXDiff += tfltPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tfltPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := range opts.Width {
				seamYDiff += tfltPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tfltPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, label, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.2, 20.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, label, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateFeltParameters(t *testing.T) {
	base := DefaultTexFeltOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexFeltCraft

	imgBase, _, err := GenerateTexFelt(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	cases := []struct {
		name string
		edit func(*TexFeltOptions)
	}{
		{"scale", func(o *TexFeltOptions) { o.Scale = 2.5 }},
		{"fiberDensity", func(o *TexFeltOptions) { o.FiberDensity = 0.1 }},
		{"fuzz", func(o *TexFeltOptions) { o.Fuzz = 0.0 }},
		{"pilling", func(o *TexFeltOptions) { o.Pilling = 0.95 }},
		{"wear", func(o *TexFeltOptions) { o.Wear = 0.95 }},
	}

	for _, tc := range cases {
		o := base
		tc.edit(&o)
		img, _, err := GenerateTexFelt(o)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if bytes.Equal(imgBase.Pix, img.Pix) {
			t.Fatalf("expected changing %s to produce distinct output", tc.name)
		}
	}
}

func TestGenerateFeltDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexFeltOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFeltYurt
	opts.Seed = 77

	img1, rep1, err := GenerateTexFelt(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexFelt(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexFelt(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestGenerateFeltFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "felt_albedo.png")
	normalPath := filepath.Join(dir, "sub", "felt_normal.png")
	roughPath := filepath.Join(dir, "sub", "felt_roughness.png")
	heightPath := filepath.Join(dir, "sub", "felt_height.png")
	aoPath := filepath.Join(dir, "sub", "felt_ao.png")

	opts := DefaultTexFeltOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexFeltBaize
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexFeltFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexFeltFile: %v", err)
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

func TestGenerateFeltValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexFeltOptions)
	}{
		{"negative width", func(o *TexFeltOptions) { o.Width = -1 }},
		{"huge width", func(o *TexFeltOptions) { o.Width = MaxTexFeltDim + 1 }},
		{"negative height", func(o *TexFeltOptions) { o.Height = -4 }},
		{"huge height", func(o *TexFeltOptions) { o.Height = MaxTexFeltDim + 1 }},
		{"bad preset", func(o *TexFeltOptions) { o.Preset = "velvet" }},
		{"bad mode", func(o *TexFeltOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexFeltOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexFeltOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexFeltOptions) { o.Scale = math.NaN() }},
		{"fiberDensity negative", func(o *TexFeltOptions) { o.FiberDensity = -0.1 }},
		{"fiberDensity too high", func(o *TexFeltOptions) { o.FiberDensity = 1.2 }},
		{"fuzz negative", func(o *TexFeltOptions) { o.Fuzz = -0.1 }},
		{"fuzz Inf", func(o *TexFeltOptions) { o.Fuzz = math.Inf(1) }},
		{"pilling negative", func(o *TexFeltOptions) { o.Pilling = -0.1 }},
		{"pilling too high", func(o *TexFeltOptions) { o.Pilling = 1.5 }},
		{"wear negative", func(o *TexFeltOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexFeltOptions) { o.Wear = 1.1 }},
	}

	for _, tc := range cases {
		opts := DefaultTexFeltOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexFelt(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexFeltFile("", DefaultTexFeltOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tfltPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
