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

func TestGenerateLaceAllPresets(t *testing.T) {
	presets := ListTexLacePresets()
	if len(presets) != 5 {
		t.Fatalf("expected 5 presets, got %d: %v", len(presets), presets)
	}

	seen := make(map[string][]byte, len(presets))
	reports := make(map[TexLacePreset]TexLaceReport, len(presets))

	for _, pStr := range presets {
		pr, err := ParseTexLacePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexLaceOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Preset = pr

		img, rep, err := GenerateTexLace(opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", pStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("preset %q unexpected bounds: %v", pStr, img.Bounds())
		}
		if rep.Preset != pStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("preset %q unexpected report: %+v", pStr, rep)
		}
		if rep.ThreadCoverage <= 0.08 || rep.ThreadCoverage >= 0.98 {
			t.Fatalf("preset %q expected balanced lace thread coverage, got %.4f", pStr, rep.ThreadCoverage)
		}
		if rep.MeanAlpha <= 0.10 || rep.MeanAlpha >= 0.98 {
			t.Fatalf("preset %q expected realistic cutout alpha, got %.4f", pStr, rep.MeanAlpha)
		}
		if rep.MeanHeight <= 0.05 || rep.MeanHeight >= 0.92 {
			t.Fatalf("preset %q expected balanced mean height, got %.4f", pStr, rep.MeanHeight)
		}
		if rep.MeanAO <= 0.40 || rep.MeanAO >= 0.999 {
			t.Fatalf("preset %q expected realistic mean AO, got %.4f", pStr, rep.MeanAO)
		}
		if rep.ContrastStdDev <= 0.01 {
			t.Fatalf("preset %q expected visible pattern contrast, got %.4f", pStr, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("preset %q produced identical pixels to %q", pStr, prevName)
			}
		}
		seen[pStr] = append([]byte(nil), img.Pix...)
		reports[pr] = rep
	}

	// Gothic mourning lace should be noticeably darker than ivory Chantilly lace.
	if reports[TexLaceGothic].MeanLuminance >= reports[TexLaceChantilly].MeanLuminance*0.5 {
		t.Fatalf("expected gothic lace to be darker than chantilly: gothic=%.4f chantilly=%.4f",
			reports[TexLaceGothic].MeanLuminance, reports[TexLaceChantilly].MeanLuminance)
	}
	// Royal metallic filigree should have lower mean roughness than matte cotton crochet.
	if reports[TexLaceFiligree].MeanRoughness >= reports[TexLaceCrochet].MeanRoughness {
		t.Fatalf("expected metallic filigree to be smoother than cotton crochet: filigree=%.4f crochet=%.4f",
			reports[TexLaceFiligree].MeanRoughness, reports[TexLaceCrochet].MeanRoughness)
	}
}

func TestGenerateLaceAllModesAndPBRMaps(t *testing.T) {
	opts := DefaultTexLaceOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Preset = TexLaceFiligree

	set, _, err := GenerateTexLaceSet(opts, true, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexLaceMode]*image.NRGBA{
		TexLaceAlbedo:    set.Albedo,
		TexLaceNormal:    set.Normal,
		TexLaceRoughness: set.Roughness,
		TexLaceHeight:    set.Height,
		TexLaceAO:        set.AO,
	}
	for _, mStr := range ListTexLaceModes() {
		m, err := ParseTexLaceMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexLace(o2)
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

	// Verify grayscale opaque maps, tangent-space normal Z > 0.5, and low-roughness gold bullion highlights.
	var lowRoughCount, minAlpha, maxAlpha int
	minAlpha = 255
	var normalBSum float64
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
		if set.Normal.Pix[i+3] != 255 {
			t.Fatalf("normal pixel %d alpha=%d, want 255", i/4, set.Normal.Pix[i+3])
		}
		normalBSum += float64(set.Normal.Pix[i+2])

		if set.Roughness.Pix[i] <= 110 {
			lowRoughCount++
		}
		a := int(set.Albedo.Pix[i+3])
		if a < minAlpha {
			minAlpha = a
		}
		if a > maxAlpha {
			maxAlpha = a
		}
	}
	meanNormalB := normalBSum / float64(opts.Width*opts.Height)
	if meanNormalB < 180 {
		t.Fatalf("expected tangent-space normal map Z-dominant blue channel, got mean B=%.2f", meanNormalB)
	}
	if lowRoughCount == 0 {
		t.Fatalf("expected low-roughness metallic bullion thread pixels in filigree preset")
	}
	if minAlpha >= 60 || maxAlpha <= 220 {
		t.Fatalf("expected realistic cutout alpha range in albedo, got [%d, %d]", minAlpha, maxAlpha)
	}
}

func TestGenerateLaceSeamlessWrap(t *testing.T) {
	for _, pStr := range ListTexLacePresets() {
		pr, err := ParseTexLacePreset(pStr)
		if err != nil {
			t.Fatalf("parse preset %q: %v", pStr, err)
		}
		opts := DefaultTexLaceOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Preset = pr
		opts.Scale = 1.5
		opts.Seed = 42

		set, _, err := GenerateTexLaceSet(opts, true, true, true, true)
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
			var seamX, intX float64
			for y := 0; y < opts.Height; y++ {
				seamX += tlcePixelDelta(img, 0, y, opts.Width-1, y)
				intX += tlcePixelDelta(img, 32, y, 33, y)
			}
			seamX /= float64(opts.Height)
			intX /= float64(opts.Height)

			var seamY, intY float64
			for x := 0; x < opts.Width; x++ {
				seamY += tlcePixelDelta(img, x, 0, x, opts.Height-1)
				intY += tlcePixelDelta(img, x, 32, x, 33)
			}
			seamY /= float64(opts.Width)
			intY /= float64(opts.Width)

			if seamX > math.Max(intX*2.4, 24.0) {
				t.Fatalf("preset %q %s X wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamX, intX)
			}
			if seamY > math.Max(intY*2.4, 24.0) {
				t.Fatalf("preset %q %s Y wrap discontinuity: seam=%.2f interior=%.2f", pStr, mapName, seamY, intY)
			}
		}
	}
}

func TestGenerateLaceParametersAndDeterminism(t *testing.T) {
	base := DefaultTexLaceOptions()
	base.Width = 64
	base.Height = 64
	base.Preset = TexLaceChantilly
	base.Seed = 77

	img1, rep1, err := GenerateTexLace(base)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexLace(base)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	variants := []struct {
		name string
		edit func(*TexLaceOptions)
	}{
		{"seed", func(o *TexLaceOptions) { o.Seed = 78 }},
		{"scale", func(o *TexLaceOptions) { o.Scale = 2.0 }},
		{"threadThickness", func(o *TexLaceOptions) { o.ThreadThickness = 0.9 }},
		{"motifDensity", func(o *TexLaceOptions) { o.MotifDensity = 0.9 }},
		{"netDensity", func(o *TexLaceOptions) { o.NetDensity = 0.95 }},
		{"wear", func(o *TexLaceOptions) { o.Wear = 0.85 }},
	}
	for _, tc := range variants {
		o := base
		tc.edit(&o)
		imgV, _, err := GenerateTexLace(o)
		if err != nil {
			t.Fatalf("variant %q failed: %v", tc.name, err)
		}
		if bytes.Equal(img1.Pix, imgV.Pix) {
			t.Fatalf("expected variant %q to change output pixels", tc.name)
		}
	}
}

func TestGenerateLaceFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "lace_albedo.png")
	normalPath := filepath.Join(dir, "sub", "lace_normal.png")
	roughPath := filepath.Join(dir, "sub", "lace_roughness.png")
	heightPath := filepath.Join(dir, "sub", "lace_height.png")
	aoPath := filepath.Join(dir, "sub", "lace_ao.png")

	opts := DefaultTexLaceOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Preset = TexLaceCrochet
	opts.OutNormal = normalPath
	opts.OutRoughness = roughPath
	opts.OutHeight = heightPath
	opts.OutAO = aoPath

	rep, err := GenerateTexLaceFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexLaceFile: %v", err)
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

func TestGenerateLaceValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexLaceOptions)
	}{
		{"negative width", func(o *TexLaceOptions) { o.Width = -1 }},
		{"huge width", func(o *TexLaceOptions) { o.Width = MaxTexLaceDim + 1 }},
		{"negative height", func(o *TexLaceOptions) { o.Height = -4 }},
		{"huge height", func(o *TexLaceOptions) { o.Height = MaxTexLaceDim + 1 }},
		{"bad preset", func(o *TexLaceOptions) { o.Preset = "velvet" }},
		{"bad mode", func(o *TexLaceOptions) { o.Mode = "metallic" }},
		{"scale too low", func(o *TexLaceOptions) { o.Scale = 0.1 }},
		{"scale too high", func(o *TexLaceOptions) { o.Scale = 12.0 }},
		{"scale NaN", func(o *TexLaceOptions) { o.Scale = math.NaN() }},
		{"threadThickness too low", func(o *TexLaceOptions) { o.ThreadThickness = 0.05 }},
		{"threadThickness too high", func(o *TexLaceOptions) { o.ThreadThickness = 1.5 }},
		{"motifDensity negative", func(o *TexLaceOptions) { o.MotifDensity = -0.1 }},
		{"motifDensity too high", func(o *TexLaceOptions) { o.MotifDensity = 1.2 }},
		{"netDensity negative", func(o *TexLaceOptions) { o.NetDensity = -0.1 }},
		{"netDensity too high", func(o *TexLaceOptions) { o.NetDensity = 1.2 }},
		{"wear negative", func(o *TexLaceOptions) { o.Wear = -0.1 }},
		{"wear too high", func(o *TexLaceOptions) { o.Wear = 1.5 }},
		{"wear Inf", func(o *TexLaceOptions) { o.Wear = math.Inf(1) }},
	}

	for _, tc := range cases {
		opts := DefaultTexLaceOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexLace(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexLaceFile("", DefaultTexLaceOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tlcePixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	da := math.Abs(float64(img.Pix[o0+3]) - float64(img.Pix[o1+3]))
	return (dr + dg + db + da) / 4.0
}
