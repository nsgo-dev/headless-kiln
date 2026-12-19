package mediatexsandstone

import (
	"bytes"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexSandstoneAllStyles(t *testing.T) {
	styles := ListTexSandstoneStyles()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d: %v", len(styles), styles)
	}

	seen := make(map[string][]byte, len(styles))
	for _, stStr := range styles {
		st, err := ParseTexSandstoneStyle(stStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", stStr, err)
		}
		opts := DefaultTexSandstoneOptions()
		opts.Width = 96
		opts.Height = 96
		opts.Style = st

		img, rep, err := GenerateTexSandstone(opts)
		if err != nil {
			t.Fatalf("style %q failed: %v", stStr, err)
		}
		if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
			t.Fatalf("style %q unexpected bounds: %v", stStr, img.Bounds())
		}
		if rep.Style != stStr || rep.Width != 96 || rep.Height != 96 {
			t.Fatalf("style %q unexpected report: %+v", stStr, rep)
		}
		if rep.RockFraction <= 0.10 || rep.RockFraction >= 0.99 {
			t.Fatalf("style %q expected balanced rock fraction, got %.4f", stStr, rep.RockFraction)
		}
		if rep.MeanHeight <= 0.15 || rep.MeanHeight >= 0.95 {
			t.Fatalf("style %q expected balanced mean height, got %.4f", stStr, rep.MeanHeight)
		}
		if rep.MeanRoughness < 0.60 || rep.MeanRoughness > 0.96 {
			t.Fatalf("style %q expected matte sandstone roughness, got %.4f", stStr, rep.MeanRoughness)
		}
		if rep.MeanLuminance <= 0.05 || rep.ContrastStdDev <= 0.015 {
			t.Fatalf("style %q expected rich luminance/contrast, got luma=%.4f contrast=%.4f", stStr, rep.MeanLuminance, rep.ContrastStdDev)
		}
		for prevName, prevPix := range seen {
			if bytes.Equal(prevPix, img.Pix) {
				t.Fatalf("style %q produced identical pixels to %q", stStr, prevName)
			}
		}
		seen[stStr] = append([]byte(nil), img.Pix...)
	}
}

func TestTexSandstoneAllModes(t *testing.T) {
	opts := DefaultTexSandstoneOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexSandstoneCanyon

	set, _, err := GenerateTexSandstoneSet(opts, true, true, true)
	if err != nil {
		t.Fatalf("generate set: %v", err)
	}

	modeImgs := map[TexSandstoneMode]*image.NRGBA{
		TexSandstoneAlbedo:    set.Primary,
		TexSandstoneHeight:    set.Height,
		TexSandstoneRoughness: set.Roughness,
		TexSandstoneMask:      set.Mask,
	}
	for _, mStr := range ListTexSandstoneModes() {
		m, err := ParseTexSandstoneMode(mStr)
		if err != nil {
			t.Fatalf("parse mode %q: %v", mStr, err)
		}
		o2 := opts
		o2.Mode = m
		single, rep, err := GenerateTexSandstone(o2)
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

	// Verify height, roughness, and mask are strictly grayscale, and hard rock faces are
	// slightly smoother (lower roughness) than dusty crevices/cracks.
	var hardRoughSum, creviceRoughSum float64
	var hardCount, creviceCount int

	for i := 0; i < len(set.Mask.Pix); i += 4 {
		for name, img := range map[string]*image.NRGBA{
			"height":    set.Height,
			"roughness": set.Roughness,
			"mask":      set.Mask,
		} {
			r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
			if r != g || g != b || a != 255 {
				t.Fatalf("%s pixel %d not opaque grayscale: (%d,%d,%d,%d)", name, i/4, r, g, b, a)
			}
		}
		mv := set.Mask.Pix[i]
		rv := set.Roughness.Pix[i]
		if mv >= 220 {
			hardRoughSum += float64(rv)
			hardCount++
		} else if mv <= 40 {
			creviceRoughSum += float64(rv)
			creviceCount++
		}
	}
	if hardCount == 0 || creviceCount == 0 {
		t.Fatalf("expected both hard-rock (%d) and crevice (%d) pixels", hardCount, creviceCount)
	}
	meanHardRough := hardRoughSum / float64(hardCount)
	meanCreviceRough := creviceRoughSum / float64(creviceCount)
	if meanHardRough >= meanCreviceRough {
		t.Fatalf("expected hard strata faces to be smoother than crevices: hard=%.2f crevice=%.2f", meanHardRough, meanCreviceRough)
	}
}

func TestTexSandstoneSeamlessWrap(t *testing.T) {
	for _, stStr := range ListTexSandstoneStyles() {
		st, err := ParseTexSandstoneStyle(stStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", stStr, err)
		}
		opts := DefaultTexSandstoneOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = st
		opts.Strata = 9 // odd strata count also exercises vertical wrap on blocks & bands
		opts.Erosion = 0.5
		opts.Seed = 42

		img, _, err := GenerateTexSandstone(opts)
		if err != nil {
			t.Fatalf("style %q failed: %v", stStr, err)
		}

		var seamXDiff, interiorXDiff float64
		for y := 0; y < opts.Height; y++ {
			seamXDiff += tsndsPixelDelta(img, 0, y, opts.Width-1, y)
			interiorXDiff += tsndsPixelDelta(img, 32, y, 33, y)
		}
		seamXDiff /= float64(opts.Height)
		interiorXDiff /= float64(opts.Height)

		var seamYDiff, interiorYDiff float64
		for x := 0; x < opts.Width; x++ {
			seamYDiff += tsndsPixelDelta(img, x, 0, x, opts.Height-1)
			interiorYDiff += tsndsPixelDelta(img, x, 32, x, 33)
		}
		seamYDiff /= float64(opts.Width)
		interiorYDiff /= float64(opts.Width)

		if seamXDiff > math.Max(interiorXDiff*2.2, 20.0) {
			t.Fatalf("style %q X wrap discontinuity: seam=%.2f interior=%.2f", stStr, seamXDiff, interiorXDiff)
		}
		if seamYDiff > math.Max(interiorYDiff*2.2, 20.0) {
			t.Fatalf("style %q Y wrap discontinuity: seam=%.2f interior=%.2f", stStr, seamYDiff, interiorYDiff)
		}
	}
}

func TestTexSandstoneStrataErosionAndColors(t *testing.T) {
	base := DefaultTexSandstoneOptions()
	base.Width = 64
	base.Height = 64
	base.Style = TexSandstoneBadlands

	imgBase, _, err := GenerateTexSandstone(base)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	hiStrata := base
	hiStrata.Strata = 20
	imgStrata, repStrata, err := GenerateTexSandstone(hiStrata)
	if err != nil {
		t.Fatalf("strata=20: %v", err)
	}
	if repStrata.Strata != 20 || bytes.Equal(imgBase.Pix, imgStrata.Pix) {
		t.Fatalf("expected strata=20 to change output")
	}

	lowErosion := base
	lowErosion.Erosion = 0.0
	imgLowE, repLowE, err := GenerateTexSandstone(lowErosion)
	if err != nil {
		t.Fatalf("erosion=0: %v", err)
	}
	hiErosion := base
	hiErosion.Erosion = 0.95
	imgHiE, repHiE, err := GenerateTexSandstone(hiErosion)
	if err != nil {
		t.Fatalf("erosion=0.95: %v", err)
	}
	if repLowE.Erosion != 0 || repHiE.Erosion != 0.95 || bytes.Equal(imgLowE.Pix, imgHiE.Pix) {
		t.Fatalf("expected erosion=0 vs 0.95 to produce distinct outputs")
	}

	customCol := base
	customCol.Color1 = "#2a4d69"
	customCol.Color2 = "#e7eff6"
	imgCol, repCol, err := GenerateTexSandstone(customCol)
	if err != nil {
		t.Fatalf("custom colors: %v", err)
	}
	if repCol.Color1 != "#2a4d69" || repCol.Color2 != "#e7eff6" || bytes.Equal(imgBase.Pix, imgCol.Pix) {
		t.Fatalf("expected custom colors to shift output")
	}
}

func TestTexSandstoneDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexSandstoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexSandstoneCliff
	opts.Seed = 77

	img1, rep1, err := GenerateTexSandstone(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	img2, rep2, err := GenerateTexSandstone(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected byte-identical deterministic output")
	}

	opts.Seed = 78
	img3, _, err := GenerateTexSandstone(opts)
	if err != nil {
		t.Fatalf("third run: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce distinct output")
	}
}

func TestTexSandstoneFileMultiMap(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "sub", "sandstone_albedo.png")
	heightPath := filepath.Join(dir, "sub", "sandstone_height.png")
	roughPath := filepath.Join(dir, "sub", "sandstone_roughness.png")
	maskPath := filepath.Join(dir, "sub", "sandstone_mask.png")

	opts := DefaultTexSandstoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexSandstoneBlocks
	opts.OutHeight = heightPath
	opts.OutRoughness = roughPath
	opts.OutMask = maskPath

	rep, err := GenerateTexSandstoneFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("GenerateTexSandstoneFile: %v", err)
	}
	if rep.Output != albedoPath || rep.HeightOutput != heightPath ||
		rep.RoughnessOutput != roughPath || rep.MaskOutput != maskPath {
		t.Fatalf("unexpected report output paths: %+v", rep)
	}

	for _, p := range []string{albedoPath, heightPath, roughPath, maskPath} {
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

func TestTexSandstoneValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexSandstoneOptions)
	}{
		{"negative width", func(o *TexSandstoneOptions) { o.Width = -1 }},
		{"huge width", func(o *TexSandstoneOptions) { o.Width = MaxTexSandstoneDim + 1 }},
		{"negative height", func(o *TexSandstoneOptions) { o.Height = -4 }},
		{"huge height", func(o *TexSandstoneOptions) { o.Height = MaxTexSandstoneDim + 1 }},
		{"bad style", func(o *TexSandstoneOptions) { o.Style = "marble" }},
		{"bad mode", func(o *TexSandstoneOptions) { o.Mode = "normal" }},
		{"strata too low", func(o *TexSandstoneOptions) { o.Strata = 2 }},
		{"strata too high", func(o *TexSandstoneOptions) { o.Strata = 25 }},
		{"erosion negative", func(o *TexSandstoneOptions) { o.Erosion = -0.1 }},
		{"erosion too high", func(o *TexSandstoneOptions) { o.Erosion = 1.2 }},
		{"erosion NaN", func(o *TexSandstoneOptions) { o.Erosion = math.NaN() }},
		{"erosion Inf", func(o *TexSandstoneOptions) { o.Erosion = math.Inf(1) }},
		{"bad color1", func(o *TexSandstoneOptions) { o.Color1 = "not-hex" }},
		{"bad color2", func(o *TexSandstoneOptions) { o.Color2 = "#zzzzzz" }},
	}

	for _, tc := range cases {
		opts := DefaultTexSandstoneOptions()
		opts.Width = 32
		opts.Height = 32
		tc.edit(&opts)
		if _, _, err := GenerateTexSandstone(opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexSandstoneFile("", DefaultTexSandstoneOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tsndsPixelDelta(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	o0 := y0*img.Stride + x0*4
	o1 := y1*img.Stride + x1*4
	dr := math.Abs(float64(img.Pix[o0+0]) - float64(img.Pix[o1+0]))
	dg := math.Abs(float64(img.Pix[o0+1]) - float64(img.Pix[o1+1]))
	db := math.Abs(float64(img.Pix[o0+2]) - float64(img.Pix[o1+2]))
	return (dr + dg + db) / 3.0
}
