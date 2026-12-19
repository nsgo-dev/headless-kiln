package mediatexdelight

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexAsphaltAllStylesAndModes(t *testing.T) {
	styles := ListTexAsphaltStyles()
	modes := ListTexAsphaltModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByStyle := make(map[string][]byte, len(styles))
	for _, styleStr := range styles {
		style, err := ParseTexAsphaltStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexAsphaltMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexAsphaltOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Mode = mode
			opts.Cracks = 0.35
			opts.Puddles = 0.25
			opts.Wear = 0.3
			opts.Seed = 7

			img, report, err := GenerateTexAsphalt(opts)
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

			if mode != TexAsphaltModeAlbedo {
				taspAssertGrayscale(t, img, styleStr+"/"+modeStr)
			} else {
				albedoByStyle[styleStr] = append([]byte(nil), img.Pix...)
			}

			switch style {
			case TexAsphaltHighway, TexAsphaltDashed, TexAsphaltCrosswalk:
				if report.PaintFraction <= 0.01 {
					t.Fatalf("style=%s: expected visible paint markings, got PaintFraction=%.6f", style, report.PaintFraction)
				}
			case TexAsphaltFresh, TexAsphaltWeathered:
				if report.PaintFraction != 0 {
					t.Fatalf("style=%s: expected no paint markings, got PaintFraction=%.6f", style, report.PaintFraction)
				}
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

func TestTexAsphaltSeamlessWrapContinuity(t *testing.T) {
	for _, styleStr := range ListTexAsphaltStyles() {
		style, err := ParseTexAsphaltStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		opts := DefaultTexAsphaltOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = style
		opts.Cracks = 0.5
		opts.Puddles = 0.4
		opts.Wear = 0.35
		opts.Seed = 13

		p, err := taspResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}

		// Exact mathematical periodicity on [0, 1)^2.
		for _, v := range []float64{0.03, 0.25, 0.5, 0.77, 0.97} {
			for _, u := range []float64{0.02, 0.31, 0.63, 0.94} {
				s0 := taspEval(p, u, v)
				su := taspEval(p, u+1.0, v)
				sv := taspEval(p, u, v+1.0)
				suv := taspEval(p, u-1.0, v+2.0)
				if !taspSamplesClose(s0, su) || !taspSamplesClose(s0, sv) || !taspSamplesClose(s0, suv) {
					t.Fatalf("style=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", style, u, v, s0, su, sv, suv)
				}
			}
		}

		// Pixel-level wrap MAE should stay bounded.
		_, report, err := GenerateTexAsphalt(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", style, err)
		}
		if report.HorizSeamMAE > 0.15 || report.VertSeamMAE > 0.15 {
			t.Fatalf("style=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", style, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexAsphaltPuddlesRoughnessDrop(t *testing.T) {
	dryOpts := DefaultTexAsphaltOptions()
	dryOpts.Width = 128
	dryOpts.Height = 128
	dryOpts.Style = TexAsphaltWeathered
	dryOpts.Mode = TexAsphaltModeRoughness
	dryOpts.Cracks = 0.2
	dryOpts.Puddles = 0.0
	dryOpts.Seed = 19

	dryImg, dryRep, err := GenerateTexAsphalt(dryOpts)
	if err != nil {
		t.Fatalf("dry generate: %v", err)
	}
	if dryRep.PuddleFraction != 0 {
		t.Fatalf("expected zero puddles when Puddles=0, got %.6f", dryRep.PuddleFraction)
	}
	if dryRep.MeanRoughness < 0.70 {
		t.Fatalf("expected rough dry asphalt (>=0.70), got %.4f", dryRep.MeanRoughness)
	}

	wetOpts := dryOpts
	wetOpts.Puddles = 0.65
	wetImg, wetRep, err := GenerateTexAsphalt(wetOpts)
	if err != nil {
		t.Fatalf("wet generate: %v", err)
	}
	if wetRep.PuddleFraction <= 0.15 {
		t.Fatalf("expected substantial puddle coverage for Puddles=0.65, got %.4f", wetRep.PuddleFraction)
	}
	if wetRep.MeanRoughness >= dryRep.MeanRoughness-0.15 {
		t.Fatalf("expected puddles to drop mean roughness significantly: dry=%.4f wet=%.4f", dryRep.MeanRoughness, wetRep.MeanRoughness)
	}
	if bytes.Equal(dryImg.Pix, wetImg.Pix) {
		t.Fatalf("expected wet roughness image to differ from dry roughness image")
	}

	// Verify mirror-smooth puddle pixels exist (roughness ~0.08 -> uint8 <= 28).
	minRoughU8 := uint8(255)
	for i := 0; i < len(wetImg.Pix); i += 4 {
		if wetImg.Pix[i] < minRoughU8 {
			minRoughU8 = wetImg.Pix[i]
		}
	}
	if minRoughU8 > 28 {
		t.Fatalf("expected mirror-smooth puddle pixels (<=28/255), got min=%d", minRoughU8)
	}
}

func TestTexAsphaltCracksAndWearToggles(t *testing.T) {
	noCrack := DefaultTexAsphaltOptions()
	noCrack.Width = 96
	noCrack.Height = 96
	noCrack.Style = TexAsphaltWeathered
	noCrack.Cracks = 0.0
	noCrack.Puddles = 0.0
	noCrack.Seed = 5

	imgNoCrack, repNoCrack, err := GenerateTexAsphalt(noCrack)
	if err != nil {
		t.Fatalf("no-crack generate: %v", err)
	}
	if repNoCrack.CrackFraction != 0 {
		t.Fatalf("expected zero CrackFraction when Cracks=0, got %.6f", repNoCrack.CrackFraction)
	}

	withCrack := noCrack
	withCrack.Cracks = 0.75
	imgCrack, repCrack, err := GenerateTexAsphalt(withCrack)
	if err != nil {
		t.Fatalf("with-crack generate: %v", err)
	}
	if repCrack.CrackFraction <= 0.01 {
		t.Fatalf("expected visible cracks for Cracks=0.75, got %.6f", repCrack.CrackFraction)
	}
	if bytes.Equal(imgNoCrack.Pix, imgCrack.Pix) {
		t.Fatalf("expected Cracks=0.75 to modify image pixels")
	}

	// Wear should chip road paint on marked styles.
	lowWear := DefaultTexAsphaltOptions()
	lowWear.Width = 96
	lowWear.Height = 96
	lowWear.Style = TexAsphaltHighway
	lowWear.Wear = 0.0
	lowWear.Cracks = 0.0
	lowWear.Seed = 9
	imgLowWear, repLowWear, err := GenerateTexAsphalt(lowWear)
	if err != nil {
		t.Fatalf("low wear generate: %v", err)
	}

	highWear := lowWear
	highWear.Wear = 0.95
	imgHighWear, repHighWear, err := GenerateTexAsphalt(highWear)
	if err != nil {
		t.Fatalf("high wear generate: %v", err)
	}
	if repHighWear.PaintFraction >= repLowWear.PaintFraction {
		t.Fatalf("expected high wear to chip paint: lowWear=%.4f highWear=%.4f", repLowWear.PaintFraction, repHighWear.PaintFraction)
	}
	if bytes.Equal(imgLowWear.Pix, imgHighWear.Pix) {
		t.Fatalf("expected wear toggle to change pixels")
	}
}

func TestTexAsphaltDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexAsphaltOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexAsphaltDashed
	opts.Cracks = 0.4
	opts.Puddles = 0.35
	opts.Seed = 42

	img1, rep1, err := GenerateTexAsphalt(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	img2, rep2, err := GenerateTexAsphalt(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	img3, _, err := GenerateTexAsphalt(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexAsphaltMultiMapOutputMatchesSingleModes(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "albedo.png")
	heightPath := filepath.Join(dir, "height.png")
	roughPath := filepath.Join(dir, "roughness.png")
	maskPath := filepath.Join(dir, "mask.png")

	opts := DefaultTexAsphaltOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexAsphaltCrosswalk
	opts.Mode = TexAsphaltModeAlbedo
	opts.Cracks = 0.3
	opts.Puddles = 0.3
	opts.OutHeight = heightPath
	opts.OutRoughness = roughPath
	opts.OutMask = maskPath
	opts.Seed = 11

	rep, err := GenerateTexAsphaltFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("multi-map generate: %v", err)
	}
	if rep.Output != albedoPath || rep.OutHeight != heightPath || rep.OutRoughness != roughPath || rep.OutMask != maskPath {
		t.Fatalf("unexpected multi-map report paths: %+v", rep)
	}

	maps, _, err := GenerateTexAsphaltMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexAsphaltMaps: %v", err)
	}

	singleOpts := opts
	singleOpts.OutHeight = ""
	singleOpts.OutRoughness = ""
	singleOpts.OutMask = ""

	singleOpts.Mode = TexAsphaltModeHeight
	hSolo, _, err := GenerateTexAsphalt(singleOpts)
	if err != nil {
		t.Fatalf("height solo: %v", err)
	}
	if !bytes.Equal(maps.Height.Pix, hSolo.Pix) {
		t.Fatalf("auxiliary height map differs from standalone height mode")
	}

	singleOpts.Mode = TexAsphaltModeRoughness
	rSolo, _, err := GenerateTexAsphalt(singleOpts)
	if err != nil {
		t.Fatalf("roughness solo: %v", err)
	}
	if !bytes.Equal(maps.Roughness.Pix, rSolo.Pix) {
		t.Fatalf("auxiliary roughness map differs from standalone roughness mode")
	}

	singleOpts.Mode = TexAsphaltModeMask
	mSolo, _, err := GenerateTexAsphalt(singleOpts)
	if err != nil {
		t.Fatalf("mask solo: %v", err)
	}
	if !bytes.Equal(maps.Mask.Pix, mSolo.Pix) {
		t.Fatalf("auxiliary mask map differs from standalone mask mode")
	}

	for _, p := range []string{albedoPath, heightPath, roughPath, maskPath} {
		if info, err := os.Stat(p); err != nil || info.Size() == 0 {
			t.Fatalf("expected non-empty PNG at %s: err=%v", p, err)
		}
	}
}

func TestTexAsphaltValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexAsphaltOptions)
	}{
		{"neg_width", func(o *TexAsphaltOptions) { o.Width = -1 }},
		{"huge_width", func(o *TexAsphaltOptions) { o.Width = MaxTexAsphaltDim + 1 }},
		{"neg_height", func(o *TexAsphaltOptions) { o.Height = -4 }},
		{"huge_height", func(o *TexAsphaltOptions) { o.Height = MaxTexAsphaltDim + 1 }},
		{"bad_style", func(o *TexAsphaltOptions) { o.Style = "cobble" }},
		{"bad_mode", func(o *TexAsphaltOptions) { o.Mode = "normal" }},
		{"neg_cracks", func(o *TexAsphaltOptions) { o.Cracks = -0.01 }},
		{"huge_cracks", func(o *TexAsphaltOptions) { o.Cracks = 1.2 }},
		{"nan_cracks", func(o *TexAsphaltOptions) { o.Cracks = math.NaN() }},
		{"neg_puddles", func(o *TexAsphaltOptions) { o.Puddles = -0.01 }},
		{"huge_puddles", func(o *TexAsphaltOptions) { o.Puddles = 1.5 }},
		{"neg_wear", func(o *TexAsphaltOptions) { o.Wear = -0.1 }},
		{"huge_wear", func(o *TexAsphaltOptions) { o.Wear = 1.1 }},
		{"bad_base_color", func(o *TexAsphaltOptions) { o.BaseColor = "not-a-color" }},
		{"bad_paint_color", func(o *TexAsphaltOptions) { o.PaintColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexAsphaltOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexAsphalt(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexAsphaltFile("", DefaultTexAsphaltOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func taspAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}

func taspSamplesClose(a, b taspSample) bool {
	const eps = 1e-9
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.mask-b.mask) <= eps
}
