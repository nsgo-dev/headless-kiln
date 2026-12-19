package mediatexthatch

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexTerrazzoAllStylesAndSeamless(t *testing.T) {
	styles := []TexTerrazzoStyle{
		TexTerrazzoVenetian,
		TexTerrazzoModern,
		TexTerrazzoDark,
		TexTerrazzoPastel,
		TexTerrazzoBrass,
	}

	rendered := make(map[TexTerrazzoStyle][]byte, len(styles))
	for _, st := range styles {
		t.Run(string(st), func(t *testing.T) {
			opts := DefaultTexTerrazzoOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Style = st
			opts.Seed = 7

			img, rep, err := GenerateTexTerrazzo(opts)
			if err != nil {
				t.Fatalf("GenerateTexTerrazzo(%s): %v", st, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Style != string(st) || rep.Mode != string(TexTerrazzoAlbedo) {
				t.Fatalf("unexpected report style/mode: %+v", rep)
			}
			if rep.ChipCount < 20 {
				t.Fatalf("expected >= 20 chips for %s, got %d", st, rep.ChipCount)
			}
			if rep.ChipFraction <= 0.10 || rep.ChipFraction >= 0.90 {
				t.Fatalf("unexpected chip fraction for %s: %.4f", st, rep.ChipFraction)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.96 {
				t.Fatalf("unexpected mean luminance for %s: %.4f", st, rep.MeanLuminance)
			}
			if rep.HorizSeamMAE > 0.12 || rep.VertSeamMAE > 0.12 {
				t.Fatalf("seam MAE too high for %s: horiz=%.4f vert=%.4f", st, rep.HorizSeamMAE, rep.VertSeamMAE)
			}

			// Verify exact mathematical periodicity on the unit torus.
			p, err := ttrzResolve(opts)
			if err != nil {
				t.Fatalf("ttrzResolve: %v", err)
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.999, 0.61}, {0.13, 0.87}} {
				base := ttrzEval(p, uv[0], uv[1])
				wrapU := ttrzEval(p, uv[0]+1.0, uv[1])
				wrapV := ttrzEval(p, uv[0], uv[1]+1.0)
				if math.Abs(base.height-wrapU.height) > 1e-9 || math.Abs(base.height-wrapV.height) > 1e-9 {
					t.Fatalf("non-periodic height for %s at %v: base=%v wrapU=%v wrapV=%v", st, uv, base.height, wrapU.height, wrapV.height)
				}
				if math.Abs(base.mask-wrapU.mask) > 1e-9 || math.Abs(base.mask-wrapV.mask) > 1e-9 {
					t.Fatalf("non-periodic mask for %s at %v: base=%v wrapU=%v wrapV=%v", st, uv, base.mask, wrapU.mask, wrapV.mask)
				}
				if math.Abs(base.roughness-wrapU.roughness) > 1e-9 || math.Abs(base.roughness-wrapV.roughness) > 1e-9 {
					t.Fatalf("non-periodic roughness for %s at %v: base=%v wrapU=%v wrapV=%v", st, uv, base.roughness, wrapU.roughness, wrapV.roughness)
				}
			}

			rendered[st] = append([]byte(nil), img.Pix...)
		})
	}

	// Ensure every pair of styles produces visibly distinct pixel buffers.
	for i := 0; i < len(styles); i++ {
		for j := i + 1; j < len(styles); j++ {
			if bytes.Equal(rendered[styles[i]], rendered[styles[j]]) {
				t.Fatalf("styles %s and %s produced identical pixels", styles[i], styles[j])
			}
		}
	}
}

func TestTexTerrazzoModesAndMultiMapConsistency(t *testing.T) {
	opts := DefaultTexTerrazzoOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexTerrazzoBrass
	opts.Grid = 2
	opts.Seed = 42

	maps, repAll, err := GenerateTexTerrazzoMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexTerrazzoMaps: %v", err)
	}
	if maps.Albedo == nil || maps.Height == nil || maps.Roughness == nil || maps.Mask == nil {
		t.Fatalf("expected all 4 maps to be non-nil")
	}
	if repAll.Width != 64 || repAll.Height != 64 {
		t.Fatalf("unexpected report dimensions: %+v", repAll)
	}

	modes := []struct {
		mode      TexTerrazzoMode
		expected  []byte
		grayscale bool
	}{
		{TexTerrazzoAlbedo, maps.Albedo.Pix, false},
		{TexTerrazzoHeight, maps.Height.Pix, true},
		{TexTerrazzoRoughness, maps.Roughness.Pix, true},
		{TexTerrazzoMask, maps.Mask.Pix, true},
	}

	for _, tc := range modes {
		o := opts
		o.Mode = tc.mode
		img, rep, err := GenerateTexTerrazzo(o)
		if err != nil {
			t.Fatalf("GenerateTexTerrazzo(mode=%s): %v", tc.mode, err)
		}
		if rep.Mode != string(tc.mode) {
			t.Fatalf("report mode got %q, want %q", rep.Mode, tc.mode)
		}
		if !bytes.Equal(img.Pix, tc.expected) {
			t.Fatalf("mode %s single-pass output differs from GenerateTexTerrazzoMaps", tc.mode)
		}
		if tc.grayscale {
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i] != img.Pix[i+1] || img.Pix[i+1] != img.Pix[i+2] || img.Pix[i+3] != 255 {
					t.Fatalf("mode %s pixel at %d not opaque grayscale: (%d,%d,%d,%d)",
						tc.mode, i/4, img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3])
				}
			}
		}
	}

	// Verify polished chips have lower mean roughness than satin cement binder.
	var chipRoughSum, binderRoughSum float64
	var chipPx, binderPx int
	for i := 0; i < len(maps.Mask.Pix); i += 4 {
		m := maps.Mask.Pix[i]
		r := float64(maps.Roughness.Pix[i]) / 255.0
		if m >= 240 {
			chipRoughSum += r
			chipPx++
		} else if m <= 15 {
			binderRoughSum += r
			binderPx++
		}
	}
	if chipPx == 0 || binderPx == 0 {
		t.Fatalf("expected both chip and binder pixels, got chip=%d binder=%d", chipPx, binderPx)
	}
	meanChipR := chipRoughSum / float64(chipPx)
	meanBinderR := binderRoughSum / float64(binderPx)
	if meanChipR >= meanBinderR {
		t.Fatalf("expected polished chips to be smoother than binder: chip=%.3f binder=%.3f", meanChipR, meanBinderR)
	}
}

func TestTexTerrazzoDensityChipScaleAndBaseColor(t *testing.T) {
	lowDens := DefaultTexTerrazzoOptions()
	lowDens.Width = 64
	lowDens.Height = 64
	lowDens.Style = TexTerrazzoModern
	lowDens.Density = 0.35
	lowDens.Seed = 19

	highDens := lowDens
	highDens.Density = 1.8

	_, repLow, err := GenerateTexTerrazzo(lowDens)
	if err != nil {
		t.Fatalf("low density: %v", err)
	}
	_, repHigh, err := GenerateTexTerrazzo(highDens)
	if err != nil {
		t.Fatalf("high density: %v", err)
	}
	if repHigh.ChipCount <= repLow.ChipCount || repHigh.ChipFraction <= repLow.ChipFraction {
		t.Fatalf("expected higher density to increase chips: low=(%d, %.3f) high=(%d, %.3f)",
			repLow.ChipCount, repLow.ChipFraction, repHigh.ChipCount, repHigh.ChipFraction)
	}

	smallChip := lowDens
	smallChip.Density = 0.8
	smallChip.ChipScale = 0.5
	largeChip := smallChip
	largeChip.ChipScale = 1.8

	imgSmall, repSmall, err := GenerateTexTerrazzo(smallChip)
	if err != nil {
		t.Fatalf("small chip: %v", err)
	}
	imgLarge, repLarge, err := GenerateTexTerrazzo(largeChip)
	if err != nil {
		t.Fatalf("large chip: %v", err)
	}
	if repLarge.ChipFraction <= repSmall.ChipFraction {
		t.Fatalf("expected larger chip scale to cover more area: small=%.3f large=%.3f",
			repSmall.ChipFraction, repLarge.ChipFraction)
	}
	if bytes.Equal(imgSmall.Pix, imgLarge.Pix) {
		t.Fatalf("expected chip-scale change to alter pixels")
	}

	// Verify base-color override alters binder luminance.
	darkBase := lowDens
	darkBase.BaseColor = "#111418"
	lightBase := lowDens
	lightBase.BaseColor = "#f6f4ef"
	_, repDarkBase, err := GenerateTexTerrazzo(darkBase)
	if err != nil {
		t.Fatalf("dark base color: %v", err)
	}
	_, repLightBase, err := GenerateTexTerrazzo(lightBase)
	if err != nil {
		t.Fatalf("light base color: %v", err)
	}
	if repLightBase.MeanLuminance <= repDarkBase.MeanLuminance+0.15 {
		t.Fatalf("expected base-color override to shift luminance: dark=%.3f light=%.3f",
			repDarkBase.MeanLuminance, repLightBase.MeanLuminance)
	}
}

func TestTexTerrazzoDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexTerrazzoOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Style = TexTerrazzoPastel
	opts.Seed = 123

	a, _, err := GenerateTexTerrazzo(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	b, _, err := GenerateTexTerrazzo(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 456
	c, _, err := GenerateTexTerrazzo(opts)
	if err != nil {
		t.Fatalf("different seed generate: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestTexTerrazzoFileMultiOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "lobby_albedo.png")
	outHeight := filepath.Join(dir, "lobby_height.png")
	outRough := filepath.Join(dir, "lobby_rough.png")
	outMask := filepath.Join(dir, "lobby_mask.png")

	opts := DefaultTexTerrazzoOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Style = TexTerrazzoBrass
	opts.Grid = 3
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexTerrazzoFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexTerrazzoFile: %v", err)
	}
	if rep.Output != outAlbedo || rep.OutHeight != outHeight || rep.OutRoughness != outRough || rep.OutMask != outMask {
		t.Fatalf("unexpected file paths in report: %+v", rep)
	}
	for _, p := range []string{outAlbedo, outHeight, outRough, outMask} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("png.Decode(%s): %v", p, err)
		}
		if img.Bounds().Dx() != 48 || img.Bounds().Dy() != 48 {
			t.Fatalf("unexpected dimensions for %s: %v", p, img.Bounds())
		}
	}
}

func TestTexTerrazzoValidationErrors(t *testing.T) {
	base := DefaultTexTerrazzoOptions()
	base.Width = 32
	base.Height = 32

	cases := []struct {
		name   string
		mutate func(*TexTerrazzoOptions)
	}{
		{"bad style", func(o *TexTerrazzoOptions) { o.Style = "marble" }},
		{"bad mode", func(o *TexTerrazzoOptions) { o.Mode = "normal" }},
		{"zero width", func(o *TexTerrazzoOptions) { o.Width = 0 }},
		{"neg height", func(o *TexTerrazzoOptions) { o.Height = -16 }},
		{"huge width", func(o *TexTerrazzoOptions) { o.Width = 8192 }},
		{"low density", func(o *TexTerrazzoOptions) { o.Density = 0.1 }},
		{"high density", func(o *TexTerrazzoOptions) { o.Density = 2.5 }},
		{"low chip scale", func(o *TexTerrazzoOptions) { o.ChipScale = 0.2 }},
		{"high chip scale", func(o *TexTerrazzoOptions) { o.ChipScale = 3.0 }},
		{"zero grid", func(o *TexTerrazzoOptions) { o.Grid = 0 }},
		{"huge grid", func(o *TexTerrazzoOptions) { o.Grid = 32 }},
		{"bad base color", func(o *TexTerrazzoOptions) { o.BaseColor = "zzzzzz" }},
		{"short base color", func(o *TexTerrazzoOptions) { o.BaseColor = "#12345" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := GenerateTexTerrazzo(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := GenerateTexTerrazzoFile("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
