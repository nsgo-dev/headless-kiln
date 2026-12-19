package mediatexfoam

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexDirtAllStylesAndModes(t *testing.T) {
	styles := ListTexDirtStyles()
	modes := ListTexDirtModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByStyle := make(map[string][]byte, len(styles))
	for _, styleStr := range styles {
		style, err := ParseTexDirtStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexDirtMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexDirtOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Mode = mode
			opts.Scale = 6
			opts.Pebbles = 0.35
			opts.Seed = 7

			img, report, err := GenerateTexDirt(opts)
			if err != nil {
				t.Fatalf("generate style=%s mode=%s: %v", style, mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("style=%s mode=%s: unexpected bounds %v", style, mode, img.Bounds())
			}
			if report.Style != string(style) || report.Mode != string(mode) {
				t.Fatalf("style=%s mode=%s: unexpected report %+v", style, mode, report)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("style=%s mode=%s: expected non-flat contrast, got %v", style, mode, report.ContrastStdDev)
			}
			if report.MeanRoughness < 0.70 || report.MeanRoughness > 0.99 {
				t.Fatalf("style=%s mode=%s: expected matte dry roughness, got %v", style, mode, report.MeanRoughness)
			}

			if mode != TexDirtModeAlbedo {
				tdrtAssertGrayscale(t, img, styleStr+"/"+modeStr)
			} else {
				albedoByStyle[styleStr] = append([]byte(nil), img.Pix...)
			}
		}
	}

	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(albedoByStyle[styles[i]], albedoByStyle[styles[j]]) {
				t.Fatalf("styles %s and %s produced identical albedo images", styles[i], styles[j])
			}
		}
	}
}

func TestTexDirtSeamlessWrapContinuity(t *testing.T) {
	for _, styleStr := range ListTexDirtStyles() {
		style, err := ParseTexDirtStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		opts := DefaultTexDirtOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = style
		opts.Scale = 6
		opts.Pebbles = 0.45
		opts.Wet = 0.4
		opts.Seed = 13

		p, err := tdrtResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}

		// Exact mathematical periodicity on [0, 1)^2.
		for _, v := range []float64{0.03, 0.25, 0.5, 0.77, 0.97} {
			for _, u := range []float64{0.02, 0.31, 0.63, 0.94} {
				s0 := tdrtEval(p, u, v)
				su := tdrtEval(p, u+1.0, v)
				sv := tdrtEval(p, u, v+1.0)
				suv := tdrtEval(p, u-1.0, v+2.0)
				if !tdrtSamplesClose(s0, su) || !tdrtSamplesClose(s0, sv) || !tdrtSamplesClose(s0, suv) {
					t.Fatalf("style=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", style, u, v, s0, su, sv, suv)
				}
			}
		}

		_, report, err := GenerateTexDirt(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", style, err)
		}
		if report.HorizSeamMAE > 0.15 || report.VertSeamMAE > 0.15 {
			t.Fatalf("style=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", style, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexDirtWetnessAndPebblesEffects(t *testing.T) {
	// Wetness darkens albedo and significantly lowers roughness across styles.
	for _, styleStr := range ListTexDirtStyles() {
		style, _ := ParseTexDirtStyle(styleStr)

		dryOpts := DefaultTexDirtOptions()
		dryOpts.Width = 96
		dryOpts.Height = 96
		dryOpts.Style = style
		dryOpts.Wet = 0.0
		dryOpts.Seed = 11

		wetOpts := dryOpts
		wetOpts.Wet = 0.85

		dryImg, dryRep, err := GenerateTexDirt(dryOpts)
		if err != nil {
			t.Fatalf("dry %s: %v", style, err)
		}
		wetImg, wetRep, err := GenerateTexDirt(wetOpts)
		if err != nil {
			t.Fatalf("wet %s: %v", style, err)
		}

		if bytes.Equal(dryImg.Pix, wetImg.Pix) {
			t.Fatalf("style=%s expected -wet to modify albedo", style)
		}
		if wetRep.MeanLuminance >= dryRep.MeanLuminance*0.85 {
			t.Fatalf("style=%s expected wet albedo darker than dry: dry=%.4f wet=%.4f", style, dryRep.MeanLuminance, wetRep.MeanLuminance)
		}
		if wetRep.MeanRoughness >= dryRep.MeanRoughness-0.25 {
			t.Fatalf("style=%s expected wet roughness much lower than dry: dry=%.4f wet=%.4f", style, dryRep.MeanRoughness, wetRep.MeanRoughness)
		}
	}

	// Pebbles density changes albedo, height, and mask.
	noPeb := DefaultTexDirtOptions()
	noPeb.Width = 96
	noPeb.Height = 96
	noPeb.Style = TexDirtStyleLoam
	noPeb.Pebbles = 0.0
	noPeb.Seed = 19

	manyPeb := noPeb
	manyPeb.Pebbles = 0.85

	img0, _, err := GenerateTexDirt(noPeb)
	if err != nil {
		t.Fatalf("no pebbles: %v", err)
	}
	img1, _, err := GenerateTexDirt(manyPeb)
	if err != nil {
		t.Fatalf("many pebbles: %v", err)
	}
	if bytes.Equal(img0.Pix, img1.Pix) {
		t.Fatalf("expected pebbles=0.85 to differ from pebbles=0.0")
	}

	noPeb.Mode = TexDirtModeMask
	manyPeb.Mode = TexDirtModeMask
	_, rep0, err := GenerateTexDirt(noPeb)
	if err != nil {
		t.Fatalf("mask no pebbles: %v", err)
	}
	_, rep1, err := GenerateTexDirt(manyPeb)
	if err != nil {
		t.Fatalf("mask many pebbles: %v", err)
	}
	if rep1.MeanLuminance <= rep0.MeanLuminance {
		t.Fatalf("expected higher mask luminance with pebbles: none=%.4f many=%.4f", rep0.MeanLuminance, rep1.MeanLuminance)
	}
}

func TestTexDirtDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexDirtOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexDirtStyleCracked
	opts.Pebbles = 0.3
	opts.Wet = 0.2
	opts.Seed = 42

	imgA, repA, err := GenerateTexDirt(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	imgB, repB, err := GenerateTexDirt(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(imgA.Pix, imgB.Pix) {
		t.Fatalf("expected byte-identical deterministic output for same seed")
	}
	if repA != repB {
		t.Fatalf("expected identical reports: %+v vs %+v", repA, repB)
	}

	opts.Seed = 43
	imgC, _, err := GenerateTexDirt(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(imgA.Pix, imgC.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexDirtMultiMapFileOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "sub", "dirt_albedo.png")
	outHeight := filepath.Join(dir, "sub", "dirt_height.png")
	outRough := filepath.Join(dir, "sub", "dirt_rough.png")
	outMask := filepath.Join(dir, "sub", "dirt_mask.png")

	opts := DefaultTexDirtOptions()
	opts.Width = 64
	opts.Height = 48
	opts.Style = TexDirtStylePlowed
	opts.Mode = TexDirtModeAlbedo
	opts.Wet = 0.3
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexDirtFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexDirtFile: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}

	for _, path := range []string{outAlbedo, outHeight, outRough, outMask} {
		info, err := os.Stat(path)
		if err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty PNG at %s (err=%v)", path, err)
		}
	}

	maps, _, err := GenerateTexDirtMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexDirtMaps: %v", err)
	}
	if maps.Primary == nil || maps.Height == nil || maps.Roughness == nil || maps.Mask == nil {
		t.Fatalf("expected all 4 maps populated")
	}
	tdrtAssertGrayscale(t, maps.Height, "aux-height")
	tdrtAssertGrayscale(t, maps.Roughness, "aux-roughness")
	tdrtAssertGrayscale(t, maps.Mask, "aux-mask")
}

func TestTexDirtValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexDirtOptions)
	}{
		{"neg-width", func(o *TexDirtOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexDirtOptions) { o.Width = MaxTexDirtDim + 1 }},
		{"neg-height", func(o *TexDirtOptions) { o.Height = -4 }},
		{"huge-height", func(o *TexDirtOptions) { o.Height = MaxTexDirtDim + 1 }},
		{"bad-style", func(o *TexDirtOptions) { o.Style = "marsh" }},
		{"bad-mode", func(o *TexDirtOptions) { o.Mode = "specular" }},
		{"low-scale", func(o *TexDirtOptions) { o.Scale = 0.5 }},
		{"high-scale", func(o *TexDirtOptions) { o.Scale = 100 }},
		{"nan-scale", func(o *TexDirtOptions) { o.Scale = math.NaN() }},
		{"neg-pebbles", func(o *TexDirtOptions) { o.Pebbles = -0.1 }},
		{"high-pebbles", func(o *TexDirtOptions) { o.Pebbles = 1.2 }},
		{"neg-wet", func(o *TexDirtOptions) { o.Wet = -0.1 }},
		{"high-wet", func(o *TexDirtOptions) { o.Wet = 1.5 }},
		{"bad-color1", func(o *TexDirtOptions) { o.Color1 = "not-hex" }},
		{"bad-color2", func(o *TexDirtOptions) { o.Color2 = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexDirtOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexDirt(opts); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	if _, err := GenerateTexDirtFile("   ", DefaultTexDirtOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tdrtAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
		if img.Pix[i+3] != 255 {
			t.Fatalf("%s: expected opaque alpha 255, got %d", label, img.Pix[i+3])
		}
	}
}

func tdrtSamplesClose(a, b tdrtSample) bool {
	const eps = 1e-6
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.mask-b.mask) <= eps
}
