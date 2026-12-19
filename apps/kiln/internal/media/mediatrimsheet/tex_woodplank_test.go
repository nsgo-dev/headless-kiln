package mediatrimsheet

import (
	"bytes"
	"image"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexWoodPlankAllPatternsAndModes(t *testing.T) {
	patterns := ListTexWoodPlankPatterns()
	modes := ListTexWoodPlankModes()
	if len(patterns) != 5 {
		t.Fatalf("expected 5 patterns, got %d (%v)", len(patterns), patterns)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	albedoByPattern := make(map[string][]byte, len(patterns))
	for _, patStr := range patterns {
		pat, err := ParseTexWoodPlankPattern(patStr)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patStr, err)
		}
		for _, modeStr := range modes {
			mode, err := ParseTexWoodPlankMode(modeStr)
			if err != nil {
				t.Fatalf("parse mode %q: %v", modeStr, err)
			}
			opts := DefaultTexWoodPlankOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Rows = 4
			opts.Pattern = pat
			opts.Mode = mode
			opts.Seed = 7

			img, report, err := GenerateTexWoodPlank(opts)
			if err != nil {
				t.Fatalf("generate pattern=%s mode=%s: %v", pat, mode, err)
			}
			if img.Bounds().Dx() != 128 || img.Bounds().Dy() != 128 {
				t.Fatalf("pattern=%s mode=%s: unexpected bounds %v", pat, mode, img.Bounds())
			}
			if report.Pattern != string(pat) || report.Mode != string(mode) {
				t.Fatalf("pattern=%s mode=%s: unexpected report %+v", pat, mode, report)
			}
			if report.ContrastStdDev <= 0.005 {
				t.Fatalf("pattern=%s mode=%s: expected non-flat contrast, got %v", pat, mode, report.ContrastStdDev)
			}
			if report.SeamFraction <= 0 || report.SeamFraction >= 0.5 {
				t.Fatalf("pattern=%s mode=%s: unexpected seam fraction %v", pat, mode, report.SeamFraction)
			}

			if mode != TexWoodPlankModeAlbedo {
				twdpAssertGrayscale(t, img, patStr+"/"+modeStr)
			} else {
				albedoByPattern[patStr] = append([]byte(nil), img.Pix...)
			}
		}
	}

	// Ensure all 5 patterns produce distinct albedo outputs.
	for i := 0; i < len(patterns); i++ {
		for j := i + 1; j < len(patterns); j++ {
			if bytes.Equal(albedoByPattern[patterns[i]], albedoByPattern[patterns[j]]) {
				t.Fatalf("patterns %s and %s produced identical images", patterns[i], patterns[j])
			}
		}
	}
}

func TestTexWoodPlankSeamlessWrapContinuity(t *testing.T) {
	for _, patStr := range ListTexWoodPlankPatterns() {
		pat, err := ParseTexWoodPlankPattern(patStr)
		if err != nil {
			t.Fatalf("parse pattern %q: %v", patStr, err)
		}
		opts := DefaultTexWoodPlankOptions()
		opts.Width = 128
		opts.Height = 128
		opts.Pattern = pat
		opts.Nails = true
		opts.Knots = 0.6
		opts.Seed = 13

		p, err := twdpResolveParams(opts)
		if err != nil {
			t.Fatalf("resolve %s: %v", pat, err)
		}

		// Exact mathematical periodicity on [0, 1)^2.
		for _, v := range []float64{0.03, 0.25, 0.5, 0.77, 0.97} {
			for _, u := range []float64{0.02, 0.31, 0.63, 0.94} {
				s0 := twdpEval(p, u, v)
				su := twdpEval(p, u+1.0, v)
				sv := twdpEval(p, u, v+1.0)
				suv := twdpEval(p, u-1.0, v+2.0)
				if !twdpSamplesClose(s0, su) || !twdpSamplesClose(s0, sv) || !twdpSamplesClose(s0, suv) {
					t.Fatalf("pattern=%s periodicity mismatch at (%.2f,%.2f): %+v vs %+v / %+v / %+v", pat, u, v, s0, su, sv, suv)
				}
			}
		}

		// Pixel-level wrap MAE should stay bounded (exact periodicity is verified above).
		_, report, err := GenerateTexWoodPlank(opts)
		if err != nil {
			t.Fatalf("generate %s: %v", pat, err)
		}
		if report.HorizSeamMAE > 0.20 || report.VertSeamMAE > 0.20 {
			t.Fatalf("pattern=%s excessive wrap seam MAE: horiz=%.4f vert=%.4f", pat, report.HorizSeamMAE, report.VertSeamMAE)
		}
	}
}

func TestTexWoodPlankDeterminismAndSeedVariation(t *testing.T) {
	opts := DefaultTexWoodPlankOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexWoodPlankShipdeck
	opts.Nails = true
	opts.Seed = 42

	img1, rep1, err := GenerateTexWoodPlank(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	img2, rep2, err := GenerateTexWoodPlank(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output for identical seed")
	}

	opts.Seed = 99
	img3, _, err := GenerateTexWoodPlank(opts)
	if err != nil {
		t.Fatalf("third generate: %v", err)
	}
	if bytes.Equal(img1.Pix, img3.Pix) {
		t.Fatalf("expected different seed to produce different output")
	}
}

func TestTexWoodPlankNailsAndKnotsToggles(t *testing.T) {
	for _, patStr := range ListTexWoodPlankPatterns() {
		pat, _ := ParseTexWoodPlankPattern(patStr)

		base := DefaultTexWoodPlankOptions()
		base.Width = 96
		base.Height = 96
		base.Pattern = pat
		base.Nails = false
		base.Knots = 0.0
		base.Seed = 5

		imgBase, _, err := GenerateTexWoodPlank(base)
		if err != nil {
			t.Fatalf("%s base: %v", pat, err)
		}

		withNails := base
		withNails.Nails = true
		imgNails, _, err := GenerateTexWoodPlank(withNails)
		if err != nil {
			t.Fatalf("%s nails: %v", pat, err)
		}
		if bytes.Equal(imgBase.Pix, imgNails.Pix) {
			t.Fatalf("pattern=%s: enabling -nails produced no pixel changes", pat)
		}

		withKnots := base
		withKnots.Knots = 0.9
		imgKnots, _, err := GenerateTexWoodPlank(withKnots)
		if err != nil {
			t.Fatalf("%s knots: %v", pat, err)
		}
		if bytes.Equal(imgBase.Pix, imgKnots.Pix) {
			t.Fatalf("pattern=%s: enabling -knots produced no pixel changes", pat)
		}
	}
}

func TestTexWoodPlankMultiMapOutputMatchesSingleModes(t *testing.T) {
	dir := t.TempDir()
	albedoPath := filepath.Join(dir, "albedo.png")
	heightPath := filepath.Join(dir, "height.png")
	roughPath := filepath.Join(dir, "roughness.png")
	maskPath := filepath.Join(dir, "mask.png")

	opts := DefaultTexWoodPlankOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexWoodPlankChevron
	opts.Mode = TexWoodPlankModeAlbedo
	opts.Nails = true
	opts.OutHeight = heightPath
	opts.OutRoughness = roughPath
	opts.OutMask = maskPath
	opts.Seed = 11

	rep, err := GenerateTexWoodPlankFile(albedoPath, opts)
	if err != nil {
		t.Fatalf("multi-map generate: %v", err)
	}
	if rep.Output != albedoPath || rep.OutHeight != heightPath || rep.OutRoughness != roughPath || rep.OutMask != maskPath {
		t.Fatalf("unexpected multi-map report paths: %+v", rep)
	}

	maps, _, err := GenerateTexWoodPlankMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexWoodPlankMaps: %v", err)
	}

	singleOpts := opts
	singleOpts.OutHeight = ""
	singleOpts.OutRoughness = ""
	singleOpts.OutMask = ""

	singleOpts.Mode = TexWoodPlankModeHeight
	hSolo, _, err := GenerateTexWoodPlank(singleOpts)
	if err != nil {
		t.Fatalf("height solo: %v", err)
	}
	if !bytes.Equal(maps.Height.Pix, hSolo.Pix) {
		t.Fatalf("auxiliary height map differs from standalone height mode")
	}

	singleOpts.Mode = TexWoodPlankModeRoughness
	rSolo, _, err := GenerateTexWoodPlank(singleOpts)
	if err != nil {
		t.Fatalf("roughness solo: %v", err)
	}
	if !bytes.Equal(maps.Roughness.Pix, rSolo.Pix) {
		t.Fatalf("auxiliary roughness map differs from standalone roughness mode")
	}

	singleOpts.Mode = TexWoodPlankModeMask
	mSolo, _, err := GenerateTexWoodPlank(singleOpts)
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

func TestTexWoodPlankValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexWoodPlankOptions)
	}{
		{"neg_width", func(o *TexWoodPlankOptions) { o.Width = -1 }},
		{"huge_width", func(o *TexWoodPlankOptions) { o.Width = MaxTexWoodPlankDim + 1 }},
		{"neg_height", func(o *TexWoodPlankOptions) { o.Height = -4 }},
		{"bad_pattern", func(o *TexWoodPlankOptions) { o.Pattern = "invalid" }},
		{"bad_mode", func(o *TexWoodPlankOptions) { o.Mode = "normal" }},
		{"neg_rows", func(o *TexWoodPlankOptions) { o.Rows = -1 }},
		{"huge_rows", func(o *TexWoodPlankOptions) { o.Rows = MaxTexWoodPlankRows + 1 }},
		{"neg_cols", func(o *TexWoodPlankOptions) { o.Cols = -2 }},
		{"huge_cols", func(o *TexWoodPlankOptions) { o.Cols = MaxTexWoodPlankCols + 1 }},
		{"neg_gap", func(o *TexWoodPlankOptions) { o.Gap = -0.01 }},
		{"huge_gap", func(o *TexWoodPlankOptions) { o.Gap = 0.2 }},
		{"neg_bevel", func(o *TexWoodPlankOptions) { o.Bevel = -0.01 }},
		{"huge_bevel", func(o *TexWoodPlankOptions) { o.Bevel = 0.2 }},
		{"neg_grain", func(o *TexWoodPlankOptions) { o.Grain = -0.1 }},
		{"huge_grain", func(o *TexWoodPlankOptions) { o.Grain = 2.5 }},
		{"neg_knots", func(o *TexWoodPlankOptions) { o.Knots = -0.1 }},
		{"huge_knots", func(o *TexWoodPlankOptions) { o.Knots = 1.5 }},
		{"bad_color1", func(o *TexWoodPlankOptions) { o.Color1 = "not-a-color" }},
		{"bad_color2", func(o *TexWoodPlankOptions) { o.Color2 = "#12345" }},
		{"bad_gap_color", func(o *TexWoodPlankOptions) { o.GapColor = "#zzzzzz" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexWoodPlankOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexWoodPlank(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexWoodPlankFile("", DefaultTexWoodPlankOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}

func twdpAssertGrayscale(t *testing.T, img *image.NRGBA, label string) {
	t.Helper()
	for i := 0; i < len(img.Pix); i += 4 {
		if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
			t.Fatalf("%s: expected grayscale pixel, got (%d,%d,%d)", label, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
		}
	}
}

func twdpSamplesClose(a, b twdpSample) bool {
	const eps = 1e-9
	return math.Abs(a.albedo[0]-b.albedo[0]) <= eps &&
		math.Abs(a.albedo[1]-b.albedo[1]) <= eps &&
		math.Abs(a.albedo[2]-b.albedo[2]) <= eps &&
		math.Abs(a.height-b.height) <= eps &&
		math.Abs(a.roughness-b.roughness) <= eps &&
		math.Abs(a.mask-b.mask) <= eps
}
