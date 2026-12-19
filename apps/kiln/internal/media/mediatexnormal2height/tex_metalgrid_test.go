package mediatexnormal2height

import (
	"bytes"
	"math"
	"path/filepath"
	"testing"
)

func TestTexMetalGridStylesAndModes(t *testing.T) {
	styles := ListTexMetalGridStyles()
	modes := ListTexMetalGridModes()
	if len(styles) != 5 {
		t.Fatalf("expected 5 styles, got %d (%v)", len(styles), styles)
	}
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}

	for _, s := range styles {
		style, err := ParseTexMetalGridStyle(s)
		if err != nil {
			t.Fatalf("ParseTexMetalGridStyle(%q): %v", s, err)
		}
		for _, m := range modes {
			mode, err := ParseTexMetalGridMode(m)
			if err != nil {
				t.Fatalf("ParseTexMetalGridMode(%q): %v", m, err)
			}
			opts := DefaultTexMetalGridOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Style = style
			opts.Mode = mode
			opts.Scale = 6
			opts.Seed = 7

			img, rep, err := GenerateTexMetalGrid(opts)
			if err != nil {
				t.Fatalf("style=%s mode=%s: %v", style, mode, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("style=%s mode=%s: unexpected size %v", style, mode, img.Bounds())
			}
			if rep.Style != string(style) || rep.Mode != string(mode) || rep.Scale != 6 {
				t.Fatalf("style=%s mode=%s: unexpected report %+v", style, mode, rep)
			}
			if rep.OpenFraction <= 0.05 || rep.OpenFraction >= 0.95 {
				t.Fatalf("style=%s mode=%s: expected balanced open holes, got openFraction=%.4f", style, mode, rep.OpenFraction)
			}
			if rep.ContrastStdDev <= 0.01 {
				t.Fatalf("style=%s mode=%s: expected non-flat contrast, got %.4f", style, mode, rep.ContrastStdDev)
			}

			if mode != TexMetalGridModeAlbedo {
				for i := 0; i < len(img.Pix); i += 4 {
					if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] {
						t.Fatalf("style=%s mode=%s: expected grayscale pixel, got (%d,%d,%d)", style, mode, img.Pix[i], img.Pix[i+1], img.Pix[i+2])
					}
					if img.Pix[i+3] != 255 {
						t.Fatalf("style=%s mode=%s: expected opaque alpha 255, got %d", style, mode, img.Pix[i+3])
					}
				}
			}
		}
	}
}

func TestTexMetalGridSeamlessPeriodicity(t *testing.T) {
	// Test both even and odd integer scales across all 5 styles to verify exact periodicity.
	for _, scale := range []int{5, 8} {
		for _, s := range ListTexMetalGridStyles() {
			style, _ := ParseTexMetalGridStyle(s)
			opts := DefaultTexMetalGridOptions()
			opts.Width = 128
			opts.Height = 128
			opts.Style = style
			opts.Mode = TexMetalGridModeHeight
			opts.Scale = scale
			opts.Rust = 0.25
			opts.Seed = 19

			p, err := tmgrResolveParams(opts)
			if err != nil {
				t.Fatalf("resolve style=%s scale=%d: %v", style, scale, err)
			}
			// Exact mathematical periodicity at u=0 vs u=1 and v=0 vs v=1.
			const aa = 0.02
			for i := 0; i < 32; i++ {
				tCoord := (float64(i) + 0.37) / 32.0
				aU := tmgrEval(p, 0.0, tCoord, aa)
				bU := tmgrEval(p, 1.0, tCoord, aa)
				if math.Abs(aU.mask-bU.mask) > 1e-9 || math.Abs(aU.height-bU.height) > 1e-9 || math.Abs(aU.roughness-bU.roughness) > 1e-9 {
					t.Fatalf("style=%s scale=%d: horizontal wrap mismatch at v=%.4f: %+v vs %+v", style, scale, tCoord, aU, bU)
				}
				aV := tmgrEval(p, tCoord, 0.0, aa)
				bV := tmgrEval(p, tCoord, 1.0, aa)
				if math.Abs(aV.mask-bV.mask) > 1e-9 || math.Abs(aV.height-bV.height) > 1e-9 || math.Abs(aV.roughness-bV.roughness) > 1e-9 {
					t.Fatalf("style=%s scale=%d: vertical wrap mismatch at u=%.4f: %+v vs %+v", style, scale, tCoord, aV, bV)
				}
			}

			// Pixel-level seam MAE on rendered image should stay low.
			_, rep, err := GenerateTexMetalGrid(opts)
			if err != nil {
				t.Fatalf("generate style=%s scale=%d: %v", style, scale, err)
			}
			if rep.HorizSeamMAE > 0.12 || rep.VertSeamMAE > 0.12 {
				t.Fatalf("style=%s scale=%d: excessive seam MAE horiz=%.4f vert=%.4f", style, scale, rep.HorizSeamMAE, rep.VertSeamMAE)
			}
		}
	}
}

func TestTexMetalGridTransparentCutoutToggle(t *testing.T) {
	opts := DefaultTexMetalGridOptions()
	opts.Width = 96
	opts.Height = 96
	opts.Style = TexMetalGridChainlink
	opts.Mode = TexMetalGridModeAlbedo
	opts.Scale = 6
	opts.Transparent = true

	imgTrans, repTrans, err := GenerateTexMetalGrid(opts)
	if err != nil {
		t.Fatalf("transparent generate: %v", err)
	}
	if !repTrans.Transparent {
		t.Fatalf("expected report.Transparent=true")
	}

	zeroAlpha := 0
	fullAlpha := 0
	for i := 0; i < len(imgTrans.Pix); i += 4 {
		switch imgTrans.Pix[i+3] {
		case 0:
			zeroAlpha++
		case 255:
			fullAlpha++
		}
	}
	if zeroAlpha == 0 || fullAlpha == 0 {
		t.Fatalf("expected both transparent holes (A=0) and solid metal (A=255), got zero=%d full=%d", zeroAlpha, fullAlpha)
	}

	opts.Transparent = false
	imgOpaque, repOpaque, err := GenerateTexMetalGrid(opts)
	if err != nil {
		t.Fatalf("opaque generate: %v", err)
	}
	if repOpaque.Transparent {
		t.Fatalf("expected report.Transparent=false")
	}
	for i := 0; i < len(imgOpaque.Pix); i += 4 {
		if imgOpaque.Pix[i+3] != 255 {
			t.Fatalf("opaque mode expected A=255 everywhere, got %d at pixel %d", imgOpaque.Pix[i+3], i/4)
		}
	}
}

func TestTexMetalGridRustWeatheringToggle(t *testing.T) {
	base := DefaultTexMetalGridOptions()
	base.Width = 96
	base.Height = 96
	base.Style = TexMetalGridPerforated
	base.Mode = TexMetalGridModeRoughness
	base.Scale = 6
	base.Seed = 11

	base.Rust = 0.0
	imgClean, repClean, err := GenerateTexMetalGrid(base)
	if err != nil {
		t.Fatalf("clean generate: %v", err)
	}

	base.Rust = 0.85
	imgRusty, repRusty, err := GenerateTexMetalGrid(base)
	if err != nil {
		t.Fatalf("rusty generate: %v", err)
	}

	if bytes.Equal(imgClean.Pix, imgRusty.Pix) {
		t.Fatalf("expected rust=0.85 to differ from rust=0.0")
	}
	if repRusty.MeanLuminance <= repClean.MeanLuminance+0.05 {
		t.Fatalf("expected rusty roughness mean (%.4f) to be significantly higher than clean steel (%.4f)", repRusty.MeanLuminance, repClean.MeanLuminance)
	}
}

func TestTexMetalGridDeterminismAndMultiMaps(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "grid_albedo.png")
	outHeight := filepath.Join(dir, "grid_height.png")
	outRough := filepath.Join(dir, "grid_roughness.png")
	outMask := filepath.Join(dir, "grid_mask.png")

	opts := DefaultTexMetalGridOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexMetalGridGrating
	opts.Mode = TexMetalGridModeAlbedo
	opts.Scale = 6
	opts.Rust = 0.35
	opts.Seed = 42
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	maps1, rep1, err := GenerateTexMetalGridMaps(opts)
	if err != nil {
		t.Fatalf("first pass: %v", err)
	}
	maps2, rep2, err := GenerateTexMetalGridMaps(opts)
	if err != nil {
		t.Fatalf("second pass: %v", err)
	}
	if !bytes.Equal(maps1.Primary.Pix, maps2.Primary.Pix) ||
		!bytes.Equal(maps1.Height.Pix, maps2.Height.Pix) ||
		!bytes.Equal(maps1.Roughness.Pix, maps2.Roughness.Pix) ||
		!bytes.Equal(maps1.Mask.Pix, maps2.Mask.Pix) {
		t.Fatalf("expected deterministic identical pixel buffers across runs")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports: %+v vs %+v", rep1, rep2)
	}

	optsDiffSeed := opts
	optsDiffSeed.Seed = 99
	maps3, _, err := GenerateTexMetalGridMaps(optsDiffSeed)
	if err != nil {
		t.Fatalf("diff seed pass: %v", err)
	}
	if bytes.Equal(maps1.Primary.Pix, maps3.Primary.Pix) {
		t.Fatalf("expected different seed to change weathering output")
	}

	fileRep, err := GenerateTexMetalGridFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexMetalGridFile: %v", err)
	}
	if fileRep.Output != outAlbedo || fileRep.OutHeight != outHeight || fileRep.OutRoughness != outRough || fileRep.OutMask != outMask {
		t.Fatalf("unexpected file report paths: %+v", fileRep)
	}
}

func TestTexMetalGridValidationErrors(t *testing.T) {
	badCases := []struct {
		name string
		edit func(*TexMetalGridOptions)
	}{
		{"negative width", func(o *TexMetalGridOptions) { o.Width = -1 }},
		{"huge width", func(o *TexMetalGridOptions) { o.Width = MaxTexMetalGridDim + 1 }},
		{"negative height", func(o *TexMetalGridOptions) { o.Height = -4 }},
		{"unknown style", func(o *TexMetalGridOptions) { o.Style = "barbedwire" }},
		{"unknown mode", func(o *TexMetalGridOptions) { o.Mode = "specular" }},
		{"negative scale", func(o *TexMetalGridOptions) { o.Scale = -2 }},
		{"huge scale", func(o *TexMetalGridOptions) { o.Scale = MaxTexMetalGridScale + 1 }},
		{"thin thickness", func(o *TexMetalGridOptions) { o.Thickness = 0.02 }},
		{"thick thickness", func(o *TexMetalGridOptions) { o.Thickness = 0.8 }},
		{"negative rust", func(o *TexMetalGridOptions) { o.Rust = -0.1 }},
		{"excess rust", func(o *TexMetalGridOptions) { o.Rust = 1.5 }},
		{"bad metal color", func(o *TexMetalGridOptions) { o.MetalColor = "not-a-color" }},
		{"bad rust color", func(o *TexMetalGridOptions) { o.RustColor = "#12345" }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexMetalGridOptions()
			tc.edit(&opts)
			if _, _, err := GenerateTexMetalGrid(opts); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}

	if _, err := GenerateTexMetalGridFile("", DefaultTexMetalGridOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
