package mediacore

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexDenimAllStylesAndModes(t *testing.T) {
	styles := []TexDenimStyle{
		TexDenimStyleDenim,
		TexDenimStyleCanvas,
		TexDenimStyleRipstop,
		TexDenimStyleTweed,
		TexDenimStyleBurlap,
	}
	modes := []TexDenimMode{
		TexDenimModeAlbedo,
		TexDenimModeHeight,
		TexDenimModeRoughness,
		TexDenimModeMask,
	}

	albedoByStyle := make(map[TexDenimStyle][]byte, len(styles))
	roughByStyle := make(map[TexDenimStyle]float64, len(styles))

	for _, style := range styles {
		for _, mode := range modes {
			opts := DefaultTexDenimOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Style = style
			opts.Mode = mode
			opts.Scale = 16
			opts.Seed = 11

			img, rep, err := GenerateTexDenim(opts)
			if err != nil {
				t.Fatalf("style=%s mode=%s: unexpected error: %v", style, mode, err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("style=%s mode=%s: got size %v, want 64x64", style, mode, img.Bounds())
			}
			if rep.Style != string(style) || rep.Mode != string(mode) || rep.Scale != 16 || rep.Seed != 11 {
				t.Fatalf("style=%s mode=%s: unexpected report %+v", style, mode, rep)
			}
			if rep.ContrastStdDev <= 0.005 {
				t.Fatalf("style=%s mode=%s: expected non-flat contrast, got %.6f", style, mode, rep.ContrastStdDev)
			}

			if mode != TexDenimModeAlbedo {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style=%s mode=%s: expected grayscale pixel, got (%d,%d,%d)",
							style, mode, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
					if img.Pix[i+3] != 255 {
						t.Fatalf("style=%s mode=%s: expected opaque alpha 255, got %d", style, mode, img.Pix[i+3])
					}
				}
			} else {
				cp := make([]byte, len(img.Pix))
				copy(cp, img.Pix)
				albedoByStyle[style] = cp
				roughByStyle[style] = rep.MeanRoughness
			}
		}
	}

	// Ensure every pair of styles produces visually distinct albedo textures.
	for i := range styles {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(albedoByStyle[styles[i]], albedoByStyle[styles[j]]) {
				t.Fatalf("styles %s and %s produced identical albedo", styles[i], styles[j])
			}
		}
	}

	// Verify nylon ripstop is noticeably smoother than matte cotton/wool/jute styles.
	ripRough := roughByStyle[TexDenimStyleRipstop]
	if ripRough < 0.50 || ripRough > 0.72 {
		t.Fatalf("expected ripstop mean roughness near 0.62, got %.4f", ripRough)
	}
	for _, matte := range []TexDenimStyle{TexDenimStyleDenim, TexDenimStyleCanvas, TexDenimStyleTweed, TexDenimStyleBurlap} {
		if roughByStyle[matte] < 0.80 {
			t.Fatalf("expected matte style %s mean roughness >= 0.80, got %.4f", matte, roughByStyle[matte])
		}
		if roughByStyle[matte]-ripRough < 0.15 {
			t.Fatalf("expected ripstop (%.4f) to be clearly smoother than %s (%.4f)", ripRough, matte, roughByStyle[matte])
		}
	}
}

func TestTexDenimSeamlessPeriodicity(t *testing.T) {
	styles := []TexDenimStyle{
		TexDenimStyleDenim,
		TexDenimStyleCanvas,
		TexDenimStyleRipstop,
		TexDenimStyleTweed,
		TexDenimStyleBurlap,
	}
	// Test both period-aligned and non-aligned scales.
	scales := []int{10, 16, 24}

	for _, style := range styles {
		for _, scale := range scales {
			opts := DefaultTexDenimOptions()
			opts.Width = 64
			opts.Height = 64
			opts.Style = style
			opts.Scale = scale
			opts.Wear = 0.35
			opts.Seed = 7

			p, err := tdnmResolveParams(opts)
			if err != nil {
				t.Fatalf("style=%s scale=%d resolve: %v", style, scale, err)
			}

			// Exact mathematical periodicity across u=0..1 and v=0..1 boundaries.
			for i := range 16 {
				c := (float64(i) + 0.37) / 16.0
				sU0 := tdnmEval(p, 0.0, c)
				sU1 := tdnmEval(p, 1.0, c)
				if math.Abs(sU0.height-sU1.height) > 1e-9 || math.Abs(sU0.mask-sU1.mask) > 1e-9 ||
					math.Abs(sU0.albedo[0]-sU1.albedo[0]) > 1e-9 {
					t.Fatalf("style=%s scale=%d horizontal wrap mismatch at v=%.3f: %+v vs %+v", style, scale, c, sU0, sU1)
				}

				sV0 := tdnmEval(p, c, 0.0)
				sV1 := tdnmEval(p, c, 1.0)
				if math.Abs(sV0.height-sV1.height) > 1e-9 || math.Abs(sV0.mask-sV1.mask) > 1e-9 ||
					math.Abs(sV0.albedo[0]-sV1.albedo[0]) > 1e-9 {
					t.Fatalf("style=%s scale=%d vertical wrap mismatch at u=%.3f: %+v vs %+v", style, scale, c, sV0, sV1)
				}
			}

			// Pixel-level border seam MAE on a higher-res tile should remain low.
			opts.Width = 128
			opts.Height = 128
			_, rep, err := GenerateTexDenim(opts)
			if err != nil {
				t.Fatalf("style=%s scale=%d generate: %v", style, scale, err)
			}
			if rep.HorizSeamMAE > 0.15 || rep.VertSeamMAE > 0.15 {
				t.Fatalf("style=%s scale=%d seam MAE too high: horiz=%.4f vert=%.4f", style, scale, rep.HorizSeamMAE, rep.VertSeamMAE)
			}
		}
	}
}

func TestTexDenimWearAndDeterminism(t *testing.T) {
	base := DefaultTexDenimOptions()
	base.Width = 64
	base.Height = 64
	base.Style = TexDenimStyleDenim
	base.Scale = 16
	base.Wear = 0.0
	base.Seed = 42

	raw1, repRaw, err := GenerateTexDenim(base)
	if err != nil {
		t.Fatalf("raw1: %v", err)
	}
	raw2, _, err := GenerateTexDenim(base)
	if err != nil {
		t.Fatalf("raw2: %v", err)
	}
	if !bytes.Equal(raw1.Pix, raw2.Pix) {
		t.Fatalf("expected deterministic identical pixels for same options and seed")
	}

	diffSeed := base
	diffSeed.Seed = 99
	rawDiffSeed, _, err := GenerateTexDenim(diffSeed)
	if err != nil {
		t.Fatalf("diffSeed: %v", err)
	}
	if bytes.Equal(raw1.Pix, rawDiffSeed.Pix) {
		t.Fatalf("expected different seed to change yarn slubbing/variation")
	}

	worn := base
	worn.Wear = 0.85
	wornImg, repWorn, err := GenerateTexDenim(worn)
	if err != nil {
		t.Fatalf("worn: %v", err)
	}
	if bytes.Equal(raw1.Pix, wornImg.Pix) {
		t.Fatalf("expected high wear to visibly modify denim albedo")
	}
	if repWorn.MeanLuminance <= repRaw.MeanLuminance+0.03 {
		t.Fatalf("expected stone-washed denim (wear=0.85, luma=%.4f) to be brighter than raw denim (wear=0, luma=%.4f)",
			repWorn.MeanLuminance, repRaw.MeanLuminance)
	}
}

func TestTexDenimMultiMapFiles(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "denim_albedo.png")
	outHeight := filepath.Join(dir, "denim_height.png")
	outRough := filepath.Join(dir, "denim_rough.png")
	outMask := filepath.Join(dir, "denim_mask.png")

	opts := DefaultTexDenimOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = TexDenimStyleBurlap
	opts.Mode = TexDenimModeAlbedo
	opts.Scale = 12
	opts.Wear = 0.25
	opts.WarpColor = "#a8824e"
	opts.WeftColor = "#8a683a"
	opts.Seed = 17
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexDenimFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexDenimFile: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected report paths: %+v", rep)
	}
	if rep.WarpColor != "#a8824e" || rep.WeftColor != "#8a683a" {
		t.Fatalf("unexpected colors in report: warp=%s weft=%s", rep.WarpColor, rep.WeftColor)
	}

	maps, _, err := GenerateTexDenimMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexDenimMaps: %v", err)
	}
	if maps.Primary == nil || maps.Height == nil || maps.Roughness == nil || maps.Mask == nil {
		t.Fatalf("expected all 4 maps to be populated")
	}

	// Single-mode height generation should match auxiliary Height map byte-for-byte.
	hOpts := opts
	hOpts.Mode = TexDenimModeHeight
	hOpts.OutHeight = ""
	hOpts.OutRoughness = ""
	hOpts.OutMask = ""
	hSingle, _, err := GenerateTexDenim(hOpts)
	if err != nil {
		t.Fatalf("single height: %v", err)
	}
	if !bytes.Equal(maps.Height.Pix, hSingle.Pix) {
		t.Fatalf("auxiliary height map does not match single-mode height output")
	}
}

func TestTexDenimValidationErrors(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*TexDenimOptions)
	}{
		{"bad-style", func(o *TexDenimOptions) { o.Style = "silk" }},
		{"bad-mode", func(o *TexDenimOptions) { o.Mode = "normal" }},
		{"neg-width", func(o *TexDenimOptions) { o.Width = -1 }},
		{"huge-width", func(o *TexDenimOptions) { o.Width = MaxTexDenimDim + 1 }},
		{"neg-height", func(o *TexDenimOptions) { o.Height = -1 }},
		{"huge-height", func(o *TexDenimOptions) { o.Height = MaxTexDenimDim + 1 }},
		{"low-scale", func(o *TexDenimOptions) { o.Scale = MinTexDenimScale - 1 }},
		{"high-scale", func(o *TexDenimOptions) { o.Scale = MaxTexDenimScale + 1 }},
		{"neg-wear", func(o *TexDenimOptions) { o.Wear = -0.1 }},
		{"high-wear", func(o *TexDenimOptions) { o.Wear = 1.5 }},
		{"nan-wear", func(o *TexDenimOptions) { o.Wear = math.NaN() }},
		{"bad-warp-color", func(o *TexDenimOptions) { o.WarpColor = "not-a-color" }},
		{"bad-weft-color", func(o *TexDenimOptions) { o.WeftColor = "#123" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexDenimOptions()
			opts.Width = 32
			opts.Height = 32
			tc.mod(&opts)
			if _, _, err := GenerateTexDenim(opts); err == nil {
				t.Fatalf("expected validation error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexDenimFile("", DefaultTexDenimOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
