package mediaexr

import (
	"bytes"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestTexCobblestoneAllPatternsAndSeamless(t *testing.T) {
	patterns := []TexCobblestonePattern{
		TexCobblestoneCobble,
		TexCobblestoneFlagstone,
		TexCobblestoneFan,
		TexCobblestoneAshlar,
		TexCobblestoneRiverstone,
	}

	rendered := make(map[TexCobblestonePattern][]byte, len(patterns))
	for _, pat := range patterns {
		t.Run(string(pat), func(t *testing.T) {
			opts := DefaultTexCobblestoneOptions()
			opts.Width = 96
			opts.Height = 96
			opts.Pattern = pat
			opts.Scale = 6
			opts.Seed = 7

			img, rep, err := GenerateTexCobblestone(opts)
			if err != nil {
				t.Fatalf("GenerateTexCobblestone(%s): %v", pat, err)
			}
			if img.Bounds().Dx() != 96 || img.Bounds().Dy() != 96 {
				t.Fatalf("unexpected bounds: %v", img.Bounds())
			}
			if rep.Pattern != string(pat) || rep.Mode != string(TexCobblestoneAlbedo) {
				t.Fatalf("unexpected report pattern/mode: %+v", rep)
			}
			if rep.StoneFraction <= 0.20 || rep.StoneFraction >= 0.99 {
				t.Fatalf("unexpected stone fraction for %s: %.4f", pat, rep.StoneFraction)
			}
			if rep.MeanLuminance <= 0.05 || rep.MeanLuminance >= 0.95 {
				t.Fatalf("unexpected mean luminance for %s: %.4f", pat, rep.MeanLuminance)
			}
			// Adjacent wraparound edge MAE should stay low for strictly periodic 96x96 textures.
			if rep.HorizSeamMAE > 0.08 || rep.VertSeamMAE > 0.08 {
				t.Fatalf("seam MAE too high for %s: horiz=%.4f vert=%.4f", pat, rep.HorizSeamMAE, rep.VertSeamMAE)
			}

			// Verify exact mathematical periodicity on the unit torus.
			p, err := tcblsResolve(opts)
			if err != nil {
				t.Fatalf("tcblsResolve: %v", err)
			}
			for _, uv := range [][2]float64{{0.0, 0.25}, {0.37, 0.0}, {0.999, 0.61}, {0.13, 0.87}} {
				base := tcblsEval(p, uv[0], uv[1])
				wrapU := tcblsEval(p, uv[0]+1.0, uv[1])
				wrapV := tcblsEval(p, uv[0], uv[1]+1.0)
				if math.Abs(base.height-wrapU.height) > 1e-9 || math.Abs(base.height-wrapV.height) > 1e-9 {
					t.Fatalf("non-periodic height for %s at %v: base=%v wrapU=%v wrapV=%v", pat, uv, base.height, wrapU.height, wrapV.height)
				}
				if math.Abs(base.mask-wrapU.mask) > 1e-9 || math.Abs(base.mask-wrapV.mask) > 1e-9 {
					t.Fatalf("non-periodic mask for %s at %v: base=%v wrapU=%v wrapV=%v", pat, uv, base.mask, wrapU.mask, wrapV.mask)
				}
			}

			rendered[pat] = append([]byte(nil), img.Pix...)
		})
	}

	// Ensure every pair of patterns produces visibly distinct pixel buffers.
	for i := 0; i < len(patterns); i++ {
		for j := i + 1; j < len(patterns); j++ {
			if bytes.Equal(rendered[patterns[i]], rendered[patterns[j]]) {
				t.Fatalf("patterns %s and %s produced identical pixels", patterns[i], patterns[j])
			}
		}
	}
}

func TestTexCobblestoneModesAndMultiMapConsistency(t *testing.T) {
	opts := DefaultTexCobblestoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCobblestoneCobble
	opts.Scale = 5
	opts.Moss = 0.35
	opts.Seed = 42

	maps, repAll, err := GenerateTexCobblestoneMaps(opts)
	if err != nil {
		t.Fatalf("GenerateTexCobblestoneMaps: %v", err)
	}
	if maps.Albedo == nil || maps.Height == nil || maps.Roughness == nil || maps.Mask == nil {
		t.Fatalf("expected all 4 maps to be non-nil")
	}
	if repAll.Width != 64 || repAll.Height != 64 {
		t.Fatalf("unexpected report dimensions: %+v", repAll)
	}

	modes := []struct {
		mode      TexCobblestoneMode
		expected  []byte
		grayscale bool
	}{
		{TexCobblestoneAlbedo, maps.Albedo.Pix, false},
		{TexCobblestoneHeight, maps.Height.Pix, true},
		{TexCobblestoneRoughness, maps.Roughness.Pix, true},
		{TexCobblestoneMask, maps.Mask.Pix, true},
	}

	for _, tc := range modes {
		o := opts
		o.Mode = tc.mode
		img, rep, err := GenerateTexCobblestone(o)
		if err != nil {
			t.Fatalf("GenerateTexCobblestone(mode=%s): %v", tc.mode, err)
		}
		if rep.Mode != string(tc.mode) {
			t.Fatalf("report mode got %q, want %q", rep.Mode, tc.mode)
		}
		if !bytes.Equal(img.Pix, tc.expected) {
			t.Fatalf("mode %s single-pass output differs from GenerateTexCobblestoneMaps", tc.mode)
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
}

func TestTexCobblestoneMossToggle(t *testing.T) {
	baseOpts := DefaultTexCobblestoneOptions()
	baseOpts.Width = 64
	baseOpts.Height = 64
	baseOpts.Pattern = TexCobblestoneCobble
	baseOpts.Moss = 0.0
	baseOpts.Seed = 11

	imgDry, repDry, err := GenerateTexCobblestone(baseOpts)
	if err != nil {
		t.Fatalf("dry cobble: %v", err)
	}
	if repDry.MossFraction != 0 {
		t.Fatalf("expected 0 moss fraction when moss=0, got %v", repDry.MossFraction)
	}

	mossOpts := baseOpts
	mossOpts.Moss = 0.85
	imgMoss, repMoss, err := GenerateTexCobblestone(mossOpts)
	if err != nil {
		t.Fatalf("mossy cobble: %v", err)
	}
	if repMoss.MossFraction <= 0.02 {
		t.Fatalf("expected positive moss fraction when moss=0.85, got %v", repMoss.MossFraction)
	}
	if bytes.Equal(imgDry.Pix, imgMoss.Pix) {
		t.Fatalf("expected moss=0.85 to alter albedo pixels")
	}

	// Verify green channel dominance increases relative to red/blue on mossy pixels.
	var dryGreenBias, mossGreenBias float64
	for i := 0; i < len(imgDry.Pix); i += 4 {
		dryGreenBias += float64(imgDry.Pix[i+1]) - 0.5*(float64(imgDry.Pix[i])+float64(imgDry.Pix[i+2]))
		mossGreenBias += float64(imgMoss.Pix[i+1]) - 0.5*(float64(imgMoss.Pix[i])+float64(imgMoss.Pix[i+2]))
	}
	if mossGreenBias <= dryGreenBias {
		t.Fatalf("expected mossy texture to have stronger green bias: dry=%v moss=%v", dryGreenBias, mossGreenBias)
	}
}

func TestTexCobblestoneDeterminismAndSeed(t *testing.T) {
	opts := DefaultTexCobblestoneOptions()
	opts.Width = 64
	opts.Height = 64
	opts.Pattern = TexCobblestoneFlagstone
	opts.Seed = 123

	a, _, err := GenerateTexCobblestone(opts)
	if err != nil {
		t.Fatalf("first generate: %v", err)
	}
	b, _, err := GenerateTexCobblestone(opts)
	if err != nil {
		t.Fatalf("second generate: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("same seed produced non-deterministic output")
	}

	opts.Seed = 456
	c, _, err := GenerateTexCobblestone(opts)
	if err != nil {
		t.Fatalf("different seed generate: %v", err)
	}
	if bytes.Equal(a.Pix, c.Pix) {
		t.Fatalf("different seeds produced identical output")
	}
}

func TestTexCobblestoneFileMultiOutput(t *testing.T) {
	dir := t.TempDir()
	outAlbedo := filepath.Join(dir, "street_albedo.png")
	outHeight := filepath.Join(dir, "street_height.png")
	outRough := filepath.Join(dir, "street_rough.png")
	outMask := filepath.Join(dir, "street_mask.png")

	opts := DefaultTexCobblestoneOptions()
	opts.Width = 48
	opts.Height = 48
	opts.Pattern = TexCobblestoneFan
	opts.OutHeight = outHeight
	opts.OutRoughness = outRough
	opts.OutMask = outMask

	rep, err := GenerateTexCobblestoneFile(outAlbedo, opts)
	if err != nil {
		t.Fatalf("GenerateTexCobblestoneFile: %v", err)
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

func TestTexCobblestoneValidationErrors(t *testing.T) {
	base := DefaultTexCobblestoneOptions()
	base.Width = 32
	base.Height = 32

	cases := []struct {
		name   string
		mutate func(*TexCobblestoneOptions)
	}{
		{"bad pattern", func(o *TexCobblestoneOptions) { o.Pattern = "hex" }},
		{"bad mode", func(o *TexCobblestoneOptions) { o.Mode = "normal" }},
		{"zero width", func(o *TexCobblestoneOptions) { o.Width = 0 }},
		{"neg height", func(o *TexCobblestoneOptions) { o.Height = -16 }},
		{"huge width", func(o *TexCobblestoneOptions) { o.Width = 8192 }},
		{"neg scale", func(o *TexCobblestoneOptions) { o.Scale = -2 }},
		{"huge scale", func(o *TexCobblestoneOptions) { o.Scale = 100 }},
		{"bad jitter", func(o *TexCobblestoneOptions) { o.Jitter = 1.2 }},
		{"bad gap", func(o *TexCobblestoneOptions) { o.Gap = 0.5 }},
		{"bad roundness", func(o *TexCobblestoneOptions) { o.Roundness = -0.1 }},
		{"bad moss", func(o *TexCobblestoneOptions) { o.Moss = 1.5 }},
		{"bad color1", func(o *TexCobblestoneOptions) { o.Color1 = "zzzzzz" }},
		{"bad color2", func(o *TexCobblestoneOptions) { o.Color2 = "#12345" }},
		{"bad mortar color", func(o *TexCobblestoneOptions) { o.MortarColor = "red" }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			o := base
			tc.mutate(&o)
			if _, _, err := GenerateTexCobblestone(o); err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
		})
	}
	if _, err := GenerateTexCobblestoneFile("", base); err == nil {
		t.Fatalf("expected error for empty output path")
	}
}
