package mediasprite

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateSatinAllPresets(t *testing.T) {
	presets := ListTexSatinPresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	for _, pStr := range presets {
		preset, err := ParseTexSatinPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexSatinOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = preset

		img, rep, err := GenerateSatin(opts)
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
		if rep.MeanRoughness < 0.10 || rep.MeanRoughness > 0.60 {
			t.Fatalf("preset %q expected lustrous satin roughness, got %.4f", pStr, rep.MeanRoughness)
		}
		if rep.MeanAO <= 0.40 || rep.MeanAO > 1.0 {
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

func TestGenerateSatinAllModes(t *testing.T) {
	opts := DefaultTexSatinOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexSatinQuilted

	set, _, err := GenerateSatinSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexSatinMode]*image.NRGBA{
		TexSatinAlbedo:    set.Primary,
		TexSatinNormal:    set.Normal,
		TexSatinRoughness: set.Roughness,
		TexSatinHeight:    set.Height,
		TexSatinAO:        set.AO,
	}

	for _, mStr := range ListTexSatinModes() {
		m, err := ParseTexSatinMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateSatin(o2)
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

	// Verify grayscale channels and tangent-space normal validity.
	var normalNonFlat int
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
			t.Fatalf("normal pixel %d invalid tangent-space value: (%d,%d,%d,%d)", i/4, nr, ng, nb, na)
		}
		if nr != 128 || ng != 128 {
			normalNonFlat++
		}
	}
	if normalNonFlat == 0 {
		t.Fatalf("expected non-flat tangent-space normal map")
	}
}

func TestGenerateSatinSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexSatinPresets() {
		preset, err := ParseTexSatinPreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexSatinOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = preset
		opts.Scale = 2.0
		opts.QuiltSize = 5
		opts.Seed = 42

		set, _, err := GenerateSatinSet(opts, true, false, true, false)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}

		for name, img := range map[string]*image.NRGBA{
			"albedo": set.Primary,
			"normal": set.Normal,
			"height": set.Height,
		} {
			var seamXDiff, interiorXDiff float64
			for y := 0; y < opts.Height; y++ {
				seamXDiff += tsatPixelDelta(img, 0, y, opts.Width-1, y)
				interiorXDiff += tsatPixelDelta(img, 32, y, 33, y)
			}
			seamXDiff /= float64(opts.Height)
			interiorXDiff /= float64(opts.Height)

			var seamYDiff, interiorYDiff float64
			for x := 0; x < opts.Width; x++ {
				seamYDiff += tsatPixelDelta(img, x, 0, x, opts.Height-1)
				interiorYDiff += tsatPixelDelta(img, x, 32, x, 33)
			}
			seamYDiff /= float64(opts.Width)
			interiorYDiff /= float64(opts.Width)

			if seamXDiff > math.Max(interiorXDiff*2.4, 22.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamXDiff, interiorXDiff)
			}
			if seamYDiff > math.Max(interiorYDiff*2.4, 22.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, name, seamYDiff, interiorYDiff)
			}
		}
	}
}

func TestGenerateSatinParameters(t *testing.T) {
	base := DefaultTexSatinOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexSatinQuilted

	imgBase, _, err := GenerateSatin(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	checks := []struct {
		name string
		edit func(*TexSatinOptions)
	}{
		{"scale", func(o *TexSatinOptions) { o.Scale = 2.0 }},
		{"threadDensity", func(o *TexSatinOptions) { o.ThreadDensity = 240 }},
		{"sheen", func(o *TexSatinOptions) { o.Sheen = 0.1 }},
		{"foldDepth", func(o *TexSatinOptions) { o.FoldDepth = 0.95 }},
		{"quiltSize", func(o *TexSatinOptions) { o.QuiltSize = 10 }},
		{"seed", func(o *TexSatinOptions) { o.Seed = 99 }},
	}

	for _, tc := range checks {
		o := base
		tc.edit(&o)
		img, _, err := GenerateSatin(o)
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if bytes.Equal(imgBase.Pix, img.Pix) {
			t.Fatalf("expected changing %s to alter output pixels", tc.name)
		}
	}
}

func TestGenerateSatinDeterminism(t *testing.T) {
	opts := DefaultTexSatinOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexSatinShotSilk
	opts.Seed = 77

	img1, rep1, err := GenerateSatin(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateSatin(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}
}

func TestGenerateSatinFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "satin_albedo.png")
	normalPath := filepath.Join(dir, "sub", "satin_normal.png")
	roughPath := filepath.Join(dir, "sub", "satin_roughness.png")
	heightPath := filepath.Join(dir, "sub", "satin_height.png")
	aoPath := filepath.Join(dir, "sub", "satin_ao.png")

	opts := DefaultTexSatinOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexSatinKimono
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateSatinFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateSatinFile: %v", err)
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

func TestGenerateSatinValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexSatinOptions)
	}{
		{"negative width", func(o *TexSatinOptions) { o.Width = -1 }},
		{"huge width", func(o *TexSatinOptions) { o.Width = MaxTexSatinDim + 1 }},
		{"negative height", func(o *TexSatinOptions) { o.Height = -4 }},
		{"huge height", func(o *TexSatinOptions) { o.Height = MaxTexSatinDim + 1 }},
		{"bad preset", func(o *TexSatinOptions) { o.Preset = "velvet" }},
		{"bad mode", func(o *TexSatinOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexSatinOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexSatinOptions) { o.Scale = 9.0 }},
		{"scale NaN", func(o *TexSatinOptions) { o.Scale = math.NaN() }},
		{"threadDensity too low", func(o *TexSatinOptions) { o.ThreadDensity = 8 }},
		{"threadDensity too high", func(o *TexSatinOptions) { o.ThreadDensity = 1024 }},
		{"sheen negative", func(o *TexSatinOptions) { o.Sheen = -0.1 }},
		{"sheen too high", func(o *TexSatinOptions) { o.Sheen = 1.2 }},
		{"sheen Inf", func(o *TexSatinOptions) { o.Sheen = math.Inf(1) }},
		{"foldDepth negative", func(o *TexSatinOptions) { o.FoldDepth = -0.1 }},
		{"foldDepth too high", func(o *TexSatinOptions) { o.FoldDepth = 1.5 }},
		{"quiltSize too low", func(o *TexSatinOptions) { o.QuiltSize = 1 }},
		{"quiltSize too high", func(o *TexSatinOptions) { o.QuiltSize = 32 }},
	}

	for _, tc := range cases {
		opts := DefaultTexSatinOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateSatin(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateSatinFile("", DefaultTexSatinOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tsatPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
