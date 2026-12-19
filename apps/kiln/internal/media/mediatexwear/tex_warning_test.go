package mediatexwear

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWarningAllStylesAndModes(t *testing.T) {
	styles := ListTexWarningStyles()
	modes := ListTexWarningModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	stylePixels := make(map[string][]byte, len(styles))

	for _, stName := range styles {
		st, err := ParseTexWarningStyle(stName)
		if err != nil {
			t.Fatalf("ParseTexWarningStyle(%q): %v", stName, err)
		}
		for _, mName := range modes {
			m, err := ParseTexWarningMode(mName)
			if err != nil {
				t.Fatalf("ParseTexWarningMode(%q): %v", mName, err)
			}
			opts := DefaultTexWarningOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Style = st
			opts.Mode = m
			opts.Stripes = 6
			opts.Wear = 0.35
			opts.Seed = 7

			img, rep, err := GenerateTexWarning(opts)
			if err != nil {
				t.Fatalf("GenerateTexWarning(style=%s, mode=%s): %v", st, m, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("unexpected bounds %v for style=%s mode=%s", img.Bounds(), st, m)
			}
			if rep.Style != stName || rep.Mode != mName || rep.Width != 64 || rep.Height != 64 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if rep.MaskCoverage <= 0.02 || rep.MaskCoverage >= 0.98 {
				t.Fatalf("style=%s mode=%s: unexpected maskCoverage %.4f", st, m, rep.MaskCoverage)
			}
			if rep.ContrastStdDev <= 0.01 {
				t.Fatalf("style=%s mode=%s: expected non-trivial contrast, got %.6f", st, m, rep.ContrastStdDev)
			}

			// Grayscale modes must have R == G == B and A == 255.
			if m != TexWarningModeAlbedo {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
						t.Fatalf("style=%s mode=%s: expected opaque grayscale pixel, got (%d,%d,%d,%d)",
							st, m, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
					}
				}
			}
			if m == TexWarningModeAlbedo {
				stylePixels[stName] = append([]byte(nil), img.Pix...)
			}
		}
	}

	// Ensure all 5 styles produce distinct albedo outputs.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(stylePixels[styles[i]], stylePixels[styles[j]]) {
				t.Fatalf("styles %q and %q produced identical albedo pixels", styles[i], styles[j])
			}
		}
	}
}

func TestTexWarningSeamlessWrap(t *testing.T) {
	for _, st := range []TexWarningStyle{TexWarningStripes, TexWarningChevron, TexWarningBorder, TexWarningAirlock} {
		opts := DefaultTexWarningOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = st
		opts.Mode = TexWarningModeAlbedo
		opts.Stripes = 6
		opts.Wear = 0.35
		opts.Seed = 19

		_, rep, err := GenerateTexWarning(opts)
		if err != nil {
			t.Fatalf("style=%s: %v", st, err)
		}
		if rep.HorizSeamMAE > 0.08 {
			t.Fatalf("style=%s: expected seamless horizontal wrap (HorizSeamMAE <= 0.08), got %.4f", st, rep.HorizSeamMAE)
		}
		if rep.VertSeamMAE > 0.08 {
			t.Fatalf("style=%s: expected seamless vertical wrap (VertSeamMAE <= 0.08), got %.4f", st, rep.VertSeamMAE)
		}
	}
}

func TestTexWarningWearChippingEffect(t *testing.T) {
	cleanOpts := DefaultTexWarningOptions()
	cleanOpts.Width = 96
	cleanOpts.Height = 96
	cleanOpts.Style = TexWarningStripes
	cleanOpts.Mode = TexWarningModeAlbedo
	cleanOpts.Wear = 0.0
	cleanOpts.Seed = 42
	cleanOpts.OutRoughness = "r.png"
	cleanOpts.OutMetallic = "m.png"
	cleanOpts.OutMask = "k.png"

	cleanMaps, cleanRep, err := GenerateTexWarningMaps(cleanOpts)
	if err != nil {
		t.Fatalf("clean GenerateTexWarningMaps: %v", err)
	}
	if cleanRep.WearFraction != 0 {
		t.Fatalf("expected WearFraction=0 when wear=0, got %.6f", cleanRep.WearFraction)
	}
	cleanMetalMean := twrnMeanChannel(cleanMaps.Metallic)
	if cleanMetalMean > 0.01 {
		t.Fatalf("expected dielectric paint metallic ~0 when wear=0, got %.4f", cleanMetalMean)
	}

	wornOpts := cleanOpts
	wornOpts.Wear = 0.8
	wornMaps, wornRep, err := GenerateTexWarningMaps(wornOpts)
	if err != nil {
		t.Fatalf("worn GenerateTexWarningMaps: %v", err)
	}
	if wornRep.WearFraction <= 0.05 {
		t.Fatalf("expected noticeable WearFraction when wear=0.8, got %.6f", wornRep.WearFraction)
	}
	wornMetalMean := twrnMeanChannel(wornMaps.Metallic)
	if wornMetalMean <= cleanMetalMean+0.05 {
		t.Fatalf("expected exposed steel to raise metallic mean: clean=%.4f worn=%.4f", cleanMetalMean, wornMetalMean)
	}
	if bytes.Equal(cleanMaps.Primary.Pix, wornMaps.Primary.Pix) {
		t.Fatalf("expected wear=0.8 to alter albedo pixels")
	}
	if bytes.Equal(cleanMaps.Roughness.Pix, wornMaps.Roughness.Pix) {
		t.Fatalf("expected wear=0.8 to alter roughness pixels")
	}
	// Clean stripe mask should remain invariant under wear.
	if !bytes.Equal(cleanMaps.Mask.Pix, wornMaps.Mask.Pix) {
		t.Fatalf("expected clean stripe mask to remain unchanged by wear")
	}
}

func TestTexWarningDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexWarningOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexWarningChevron
	opts.Wear = 0.5
	opts.Seed = 123

	imgA, repA, err := GenerateTexWarning(opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	imgB, repB, err := GenerateTexWarning(opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) || repA != repB {
		t.Fatalf("expected deterministic output across identical runs")
	}

	opts.Seed = 456
	imgC, _, err := GenerateTexWarning(opts)
	if err != nil {
		t.Fatalf("different seed run: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to change worn pattern")
	}
}

func TestTexWarningMultiMapFileOutput(t *testing.T) {
	dir := t.TempDir()
	outPrimary := filepath.Join(dir, "hazard_albedo.png")
	outRough := filepath.Join(dir, "hazard_rough.png")
	outMetal := filepath.Join(dir, "hazard_metal.png")
	outMask := filepath.Join(dir, "hazard_mask.png")

	opts := DefaultTexWarningOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexWarningBorder
	opts.Mode = TexWarningModeAlbedo
	opts.Wear = 0.4
	opts.Seed = 9
	opts.OutRoughness = outRough
	opts.OutMetallic = outMetal
	opts.OutMask = outMask

	rep, err := GenerateTexWarningFile(outPrimary, opts)
	if err != nil {
		t.Fatalf("GenerateTexWarningFile: %v", err)
	}
	if rep.Output != outPrimary || rep.OutRoughness != outRough || rep.OutMetallic != outMetal || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}

	for _, p := range []string{outPrimary, outRough, outMetal, outMask} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, _, err := image.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: unexpected bounds %v", p, img.Bounds())
		}
	}

	// Verify auxiliary roughness matches direct roughness mode.
	directOpts := opts
	directOpts.Mode = TexWarningModeRoughness
	directOpts.OutRoughness = ""
	directOpts.OutMetallic = ""
	directOpts.OutMask = ""
	directRough, _, err := GenerateTexWarning(directOpts)
	if err != nil {
		t.Fatalf("direct roughness: %v", err)
	}
	maps, _, err := GenerateTexWarningMaps(opts)
	if err != nil {
		t.Fatalf("maps: %v", err)
	}
	if !bytes.Equal(directRough.Pix, maps.Roughness.Pix) {
		t.Fatalf("auxiliary roughness map did not match direct roughness mode")
	}
}

func TestTexWarningValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexWarningOptions)
	}{
		{"negative width", func(o *TexWarningOptions) { o.Width = -1 }},
		{"huge width", func(o *TexWarningOptions) { o.Width = MaxTexWarningDim + 1 }},
		{"negative height", func(o *TexWarningOptions) { o.Height = -4 }},
		{"bad style", func(o *TexWarningOptions) { o.Style = "biohazard" }},
		{"bad mode", func(o *TexWarningOptions) { o.Mode = "normal" }},
		{"stripes too small", func(o *TexWarningOptions) { o.Stripes = 1 }},
		{"stripes too large", func(o *TexWarningOptions) { o.Stripes = 25 }},
		{"wear negative", func(o *TexWarningOptions) { o.Wear = -0.1 }},
		{"wear above 1", func(o *TexWarningOptions) { o.Wear = 1.2 }},
		{"wear NaN", func(o *TexWarningOptions) { o.Wear = math.NaN() }},
		{"bad color1", func(o *TexWarningOptions) { o.Color1 = "nothex" }},
		{"bad color2", func(o *TexWarningOptions) { o.Color2 = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWarningOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexWarning(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexWarningFile("", DefaultTexWarningOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func twrnMeanChannel(img *image.NRGBA) float64 {
	sum := 0.0
	n := len(img.Pix) / 4
	for i := 0; i < len(img.Pix); i += 4 {
		sum += float64(img.Pix[i]) / 255.0
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}
