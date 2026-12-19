package mediatexnormal2height

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexMossAllStylesAndModes(t *testing.T) {
	styles := ListTexMossStyles()
	modes := ListTexMossModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByStyle := make(map[string][]byte, len(styles))
	for _, styleStr := range styles {
		style, err := ParseTexMossStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexMossMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexMossOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Mode = mode
			opts.Scale = 6
			opts.Coverage = 0.65
			opts.CoverageSet = true
			opts.Seed = 7

			img, report, err := GenerateTexMoss(opts)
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
			if report.MossFraction <= 0.05 || report.MossFraction >= 0.99 {
				t.Fatalf("style=%s mode=%s: expected partial moss coverage at 0.65, got %v", style, mode, report.MossFraction)
			}

			if mode != TexMossModeAlbedo {
				tmssAssertGrayscale(t, img, styleStr+"/"+modeStr)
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

func TestTexMossSeamlessWrapContinuity(t *testing.T) {
	for _, styleStr := range ListTexMossStyles() {
		style, err := ParseTexMossStyle(styleStr)
		if err != nil {
			t.Fatalf("parse style %q: %v", styleStr, err)
		}
		opts := DefaultTexMossOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Style = style
		opts.Scale = 8
		opts.Coverage = 0.72
		opts.CoverageSet = true
		opts.Seed = 13

		p, err := tmssResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", style, err)
		}

		// Exact mathematical periodicity on [0, 1)^2.
		for _, v := range []float64{0.03, 0.25, 0.5, 0.77, 0.97} {
			for _, u := range []float64{0.02, 0.31, 0.63, 0.94} {
				s0 := tmssEval(p, u, v)
				su := tmssEval(p, u+1.0, v)
				sv := tmssEval(p, u, v+1.0)
				suv := tmssEval(p, u-1.0, v+2.0)
				if !tmssSamplesClose(s0, su) || !tmssSamplesClose(s0, sv) || !tmssSamplesClose(s0, suv) {
					t.Fatalf("style=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", style, u, v, s0, su, sv, suv)
				}
			}
		}

		_, report, err := GenerateTexMoss(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", style, err)
		}
		if report.HorizSeamMAE > 0.20 || report.VertSeamMAE > 0.20 {
			t.Fatalf("style=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", style, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexMossCoverageScaling(t *testing.T) {
	for _, styleStr := range ListTexMossStyles() {
		style, _ := ParseTexMossStyle(styleStr)

		levels := []float64{0.0, 0.25, 0.5, 0.75, 1.0}
		fracs := make([]float64, len(levels))
		for i, cov := range levels {
			opts := DefaultTexMossOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Style = style
			opts.Mode = TexMossModeMask
			opts.Scale = 6
			opts.Coverage = cov
			opts.CoverageSet = true
			opts.Seed = 19

			_, rep, err := GenerateTexMoss(opts)
			if err != nil {
				t.Fatalf("style=%s cov=%v: %v", style, cov, err)
			}
			fracs[i] = rep.MossFraction
		}

		if fracs[0] != 0.0 {
			t.Fatalf("style=%s: expected 0 moss fraction at coverage=0, got %v", style, fracs[0])
		}
		if fracs[len(fracs)-1] != 1.0 {
			t.Fatalf("style=%s: expected 1 moss fraction at coverage=1, got %v", style, fracs[len(fracs)-1])
		}
		for i := 1; i < len(fracs); i++ {
			if fracs[i] < fracs[i-1] {
				t.Fatalf("style=%s: moss fraction not monotonic across coverage %v: %v", style, levels, fracs)
			}
		}
		if fracs[3] <= fracs[1] {
			t.Fatalf("style=%s: expected strictly higher moss fraction at cov=0.75 vs cov=0.25, got %v", style, fracs)
		}
	}
}

func TestTexMossDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexMossOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexMossStyleClover
	opts.Seed = 42

	img1, rep1, err := GenerateTexMoss(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	img2, rep2, err := GenerateTexMoss(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	img3, _, err := GenerateTexMoss(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexMossSwampRoughnessContrast(t *testing.T) {
	// Swamp with low coverage exposes wet bog pools, producing lower mean roughness than dry cushion moss.
	swampOpts := DefaultTexMossOptions()
	swampOpts.Width = 96
	swampOpts.Height = 96
	swampOpts.Style = TexMossStyleSwamp
	swampOpts.Mode = TexMossModeRoughness
	swampOpts.Coverage = 0.35
	swampOpts.CoverageSet = true
	swampOpts.Seed = 11

	_, swampRep, err := GenerateTexMoss(swampOpts)
	if err != nil {
		t.Fatalf("swamp roughness: %v", err)
	}

	cushionOpts := swampOpts
	cushionOpts.Style = TexMossStyleCushion
	cushionOpts.Coverage = 0.85
	_, cushionRep, err := GenerateTexMoss(cushionOpts)
	if err != nil {
		t.Fatalf("cushion roughness: %v", err)
	}

	if swampRep.MeanLuminance >= cushionRep.MeanLuminance {
		t.Fatalf("expected wet swamp roughness (%.4f) to be smoother than velvety cushion moss (%.4f)",
			swampRep.MeanLuminance, cushionRep.MeanLuminance)
	}
}

func TestTexMossMultiMapFileOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "moss_albedo.png")
	outHeight := filepath.Join(dir, "moss_height.png")
	outRough := filepath.Join(dir, "moss_rough.png")
	outMask := filepath.Join(dir, "moss_mask.png")

	opts := DefaultTexMossOptions()
	opts.Width = 64
	opts.Height = 48
	opts.Style = TexMossStyleRuin
	opts.Mode = TexMossModeAlbedo
	opts.Scale = 6
	opts.Coverage = 0.6
	opts.CoverageSet = true
	opts.Seed = 31
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexMossFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexMossFile: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}

	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		st, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat %s: %v", p, err)
		}
		if st.Size() == 0 {
			t.Fatalf("empty output file %s", p)
		}
	}

	// Verify auxiliary maps match standalone mode generation.
	maps, _, err := GenerateTexMossMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexMossMaps: %v", err)
	}
	singleOpts := opts
	singleOpts.OutHeight = ""
	singleOpts.OutRoughness = ""
	singleOpts.OutMask = ""

	singleOpts.Mode = TexMossModeHeight
	standaloneHeight, _, err := GenerateTexMoss(singleOpts)
	if err != nil {
		t.Fatalf("standalone height: %v", err)
	}
	if !bytes.Equal(standaloneHeight.Pix, maps.Height.Pix) {
		t.Fatalf("auxiliary height map does not match standalone height mode output")
	}

	singleOpts.Mode = TexMossModeRoughness
	standaloneRough, _, err := GenerateTexMoss(singleOpts)
	if err != nil {
		t.Fatalf("standalone roughness: %v", err)
	}
	if !bytes.Equal(standaloneRough.Pix, maps.Roughness.Pix) {
		t.Fatalf("auxiliary roughness map does not match standalone roughness mode output")
	}

	singleOpts.Mode = TexMossModeMask
	standaloneMask, _, err := GenerateTexMoss(singleOpts)
	if err != nil {
		t.Fatalf("standalone mask: %v", err)
	}
	if !bytes.Equal(standaloneMask.Pix, maps.Mask.Pix) {
		t.Fatalf("auxiliary mask map does not match standalone mask mode output")
	}
}

func TestTexMossValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		edit func(*TexMossOptions)
	}{
		{"bad-style", func(o *TexMossOptions) { o.Style = "jungle" }},
		{"bad-mode", func(o *TexMossOptions) { o.Mode = "specular" }},
		{"neg-width", func(o *TexMossOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexMossOptions) { o.Width = MaxTexMossDim + 1 }},
		{"neg-height", func(o *TexMossOptions) { o.Height = -4 }},
		{"huge-height", func(o *TexMossOptions) { o.Height = MaxTexMossDim + 1 }},
		{"low-scale", func(o *TexMossOptions) { o.Scale = 0.5 }},
		{"high-scale", func(o *TexMossOptions) { o.Scale = MaxTexMossScale + 1 }},
		{"nan-scale", func(o *TexMossOptions) { o.Scale = math.NaN() }},
		{"neg-coverage", func(o *TexMossOptions) { o.Coverage = -0.1; o.CoverageSet = true }},
		{"high-coverage", func(o *TexMossOptions) { o.Coverage = 1.2; o.CoverageSet = true }},
		{"bad-color1", func(o *TexMossOptions) { o.MossColor1 = "not-a-color" }},
		{"bad-color2", func(o *TexMossOptions) { o.MossColor2 = "#12" }},
		{"bad-base-color", func(o *TexMossOptions) { o.BaseColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMossOptions()
			opts.Width = 32
			opts.Height = 32
			tc.edit(&opts)
			if _, _, err := GenerateTexMoss(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexMossFile("", DefaultTexMossOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func tmssAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}

func tmssSamplesClose(a, b tmssSample) bool {
	const eps = 1e-9
	return math.Abs(a.albedo[0]-b.albedo[0]) < eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) < eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) < eps &&
		math.Abs(a.height-b.height) < eps &&
		math.Abs(a.roughness-b.roughness) < eps &&
		math.Abs(a.mask-b.mask) < eps
}
