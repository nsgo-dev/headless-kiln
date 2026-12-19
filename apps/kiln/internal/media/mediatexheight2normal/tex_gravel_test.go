package mediatexheight2normal

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexGravelAllStylesAndModes(t *testing.T) {
	styles := ListTexGravelStyles()
	modes := ListTexGravelModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByStyle := make(map[string][]byte, len(styles))
	for _, styleStr := range styles {
		style, err := ParseTexGravelStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexGravelMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexGravelOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Scale = 8
			opts.Style = style
			opts.Mode = mode
			opts.Seed = 7

			img, report, err := GenerateTexGravel(opts)
			if err != nil {
				t.Fatalf("generate style=%s mode=%s: %v", style, mode, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("style=%s mode=%s: unexpected bounds %v", style, mode, img.Bounds())
			}
			if report.Style != string(style) || report.Mode != string(mode) || report.Scale != 8 {
				t.Fatalf("style=%s mode=%s: unexpected report %+v", style, mode, report)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("style=%s mode=%s: expected non-flat contrast, got %v", style, mode, report.ContrastStdDev)
			}
			if report.StoneFraction <= 0.1 || report.StoneFraction >= 0.999 {
				t.Fatalf("style=%s mode=%s: unexpected stone fraction %v", style, mode, report.StoneFraction)
			}

			if mode != TexGravelModeAlbedo {
				tgrvAssertGrayscale(t, img, styleStr+"/"+modeStr)
			} else {
				albedoByStyle[styleStr] = append([]byte(nil), img.Pix...)
			}
		}
	}

	// Ensure all 5 styles produce distinct albedo outputs.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(albedoByStyle[styles[i]], albedoByStyle[styles[j]]) {
				t.Fatalf("styles %s and %s produced identical images", styles[i], styles[j])
			}
		}
	}
}

func TestTexGravelSeamlessWrapContinuity(t *testing.T) {
	for _, styleStr := range ListTexGravelStyles() {
		style, err := ParseTexGravelStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		opts := DefaultTexGravelOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Scale = 10
		opts.Style = style
		opts.Wet = 0.35
		opts.Seed = 13

		p, err := tgrvResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}

		// Exact mathematical periodicity on [0, 1)^2.
		for _, v := range []float64{0.03, 0.25, 0.5, 0.77, 0.97} {
			for _, u := range []float64{0.02, 0.31, 0.63, 0.94} {
				s0 := tgrvEval(p, u, v)
				su := tgrvEval(p, u+1.0, v)
				sv := tgrvEval(p, u, v+1.0)
				suv := tgrvEval(p, u-1.0, v+2.0)
				if !tgrvSamplesClose(s0, su) || !tgrvSamplesClose(s0, sv) || !tgrvSamplesClose(s0, suv) {
					t.Fatalf("style=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", style, u, v, s0, su, sv, suv)
				}
			}
		}

		// Pixel-level wrap MAE should stay bounded.
		_, report, err := GenerateTexGravel(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", style, err)
		}
		if report.HorizSeamMAE > 0.20 || report.VertSeamMAE > 0.20 {
			t.Fatalf("style=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", style, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexGravelWetnessAndStyleRoughness(t *testing.T) {
	// Dry river pebbles should be noticeably smoother than dry crushed quarry gravel.
	crushedOpts := DefaultTexGravelOptions()
	crushedOpts.Width = 96
	crushedOpts.Height = 96
	crushedOpts.Style = TexGravelCrushed
	crushedOpts.Mode = TexGravelModeRoughness
	crushedOpts.Wet = 0.0
	_, crushedRough, err := GenerateTexGravel(crushedOpts)
	if err != nil {
		t.Fatalf("crushed roughness: %v", err)
	}

	riverOpts := crushedOpts
	riverOpts.Style = TexGravelRiver
	_, riverDryRough, err := GenerateTexGravel(riverOpts)
	if err != nil {
		t.Fatalf("river dry roughness: %v", err)
	}
	if riverDryRough.MeanLuminance >= crushedRough.MeanLuminance-0.10 {
		t.Fatalf("expected river pebbles smoother than crushed gravel: river=%.4f crushed=%.4f",
			riverDryRough.MeanLuminance, crushedRough.MeanLuminance)
	}

	// Wetness should darken albedo AND substantially lower roughness across styles.
	for _, style := range []TexGravelStyle{TexGravelCrushed, TexGravelRiver, TexGravelShingle} {
		dryAlbedoOpts := DefaultTexGravelOptions()
		dryAlbedoOpts.Width = 64
		dryAlbedoOpts.Height = 64
		dryAlbedoOpts.Style = style
		dryAlbedoOpts.Mode = TexGravelModeAlbedo
		dryAlbedoOpts.Wet = 0.0
		_, dryAlbedoRep, err := GenerateTexGravel(dryAlbedoOpts)
		if err != nil {
			t.Fatalf("%s dry albedo: %v", style, err)
		}

		wetAlbedoOpts := dryAlbedoOpts
		wetAlbedoOpts.Wet = 0.85
		_, wetAlbedoRep, err := GenerateTexGravel(wetAlbedoOpts)
		if err != nil {
			t.Fatalf("%s wet albedo: %v", style, err)
		}
		if wetAlbedoRep.MeanLuminance >= dryAlbedoRep.MeanLuminance*0.75 {
			t.Fatalf("%s: expected wet albedo darker than dry: wet=%.4f dry=%.4f",
				style, wetAlbedoRep.MeanLuminance, dryAlbedoRep.MeanLuminance)
		}

		dryRoughOpts := dryAlbedoOpts
		dryRoughOpts.Mode = TexGravelModeRoughness
		_, dryRoughRep, err := GenerateTexGravel(dryRoughOpts)
		if err != nil {
			t.Fatalf("%s dry roughness: %v", style, err)
		}

		wetRoughOpts := dryRoughOpts
		wetRoughOpts.Wet = 0.85
		_, wetRoughRep, err := GenerateTexGravel(wetRoughOpts)
		if err != nil {
			t.Fatalf("%s wet roughness: %v", style, err)
		}
		if wetRoughRep.MeanLuminance >= dryRoughRep.MeanLuminance*0.65 {
			t.Fatalf("%s: expected wet roughness lower than dry: wet=%.4f dry=%.4f",
				style, wetRoughRep.MeanLuminance, dryRoughRep.MeanLuminance)
		}
	}
}

func TestTexGravelDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexGravelOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexGravelBallast
	opts.Wet = 0.25
	opts.Seed = 42

	img1, rep1, err := GenerateTexGravel(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	img2, rep2, err := GenerateTexGravel(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	img3, _, err := GenerateTexGravel(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexGravelColorOverrides(t *testing.T) {
	opts := DefaultTexGravelOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexGravelCrushed
	opts.Seed = 5

	defImg, _, err := GenerateTexGravel(opts)
	if err != nil {
		t.Fatalf("default colors: %v", err)
	}

	opts.Color1 = "#d9c2a3"
	opts.Color2 = "#8a6d4b"
	opts.SoilColor = "#3a2818"
	customImg, _, err := GenerateTexGravel(opts)
	if err != nil {
		t.Fatalf("custom colors: %v", err)
	}
	if bytes.Equal(defImg.Pix, customImg.Pix) {
		t.Fatalf("expected custom hex colors to alter albedo output")
	}
}

func TestTexGravelMultiMapFileOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "gravel_albedo.png")
	outHeight := filepath.Join(dir, "gravel_height.png")
	outRough := filepath.Join(dir, "gravel_roughness.png")
	outMask := filepath.Join(dir, "gravel_mask.png")

	opts := DefaultTexGravelOptions()
	opts.Width = 64
	opts.Height = 48
	opts.Style = TexGravelRiver
	opts.Mode = TexGravelModeAlbedo
	opts.Scale = 10
	opts.Wet = 0.5
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	report, err := GenerateTexGravelFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexGravelFile: %v", err)
	}
	if report.Output != outAlbedo || report.OutHeight != outHeight || report.OutRoughness != outRough || report.OutMask != outMask {
		t.Fatalf("unexpected file paths in report: %+v", report)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		info, err := os.Stat(p)
		if err != nil {
			t.Fatalf("expected output file %s: %v", p, err)
		}
		if info.Size() == 0 {
			t.Fatalf("expected non-empty output file %s", p)
		}
	}
}

func TestTexGravelValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		mut  func(*TexGravelOptions)
	}{
		{"width too small", func(o *TexGravelOptions) { o.Width = -1 }},
		{"width too large", func(o *TexGravelOptions) { o.Width = MaxTexGravelDim + 1 }},
		{"height too small", func(o *TexGravelOptions) { o.Height = -1 }},
		{"height too large", func(o *TexGravelOptions) { o.Height = MaxTexGravelDim + 1 }},
		{"bad style", func(o *TexGravelOptions) { o.Style = "cobble" }},
		{"bad mode", func(o *TexGravelOptions) { o.Mode = "normal" }},
		{"scale too small", func(o *TexGravelOptions) { o.Scale = 1 }},
		{"scale too large", func(o *TexGravelOptions) { o.Scale = MaxTexGravelScale + 1 }},
		{"wet negative", func(o *TexGravelOptions) { o.Wet = -0.1 }},
		{"wet too large", func(o *TexGravelOptions) { o.Wet = 1.1 }},
		{"wet NaN", func(o *TexGravelOptions) { o.Wet = math.NaN() }},
		{"bad color1", func(o *TexGravelOptions) { o.Color1 = "not-a-color" }},
		{"bad color2", func(o *TexGravelOptions) { o.Color2 = "#12345" }},
		{"bad soil-color", func(o *TexGravelOptions) { o.SoilColor = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		opts := DefaultTexGravelOptions()
		opts.Width = 32
		opts.Height = 32
		tc.mut(&opts)
		if _, _, err := GenerateTexGravel(opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	if _, err := GenerateTexGravelFile("", DefaultTexGravelOptions()); err == nil {
		t.Fatalf("empty output path: expected error, got nil")
	}
}

func tgrvAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		r, g, b, a := img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3]
		if r != g || g != b || a != 255 {
			t.Fatalf("%s: expected opaque grayscale pixel, got (%d,%d,%d,%d)", label, r, g, b, a)
		}
	}
}

func tgrvSamplesClose(a, b tgrvSample) bool {
	const eps = 1e-9
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.mask-b.mask) <= eps
}
