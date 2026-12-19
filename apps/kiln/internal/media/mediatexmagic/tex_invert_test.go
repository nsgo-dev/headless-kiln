package mediatexmagic

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexInvertPresets(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 100, B: 200, A: 180})
		}
	}

	cases := []struct {
		name     string
		opts     TexInvertOptions
		wantPix  color.NRGBA
		wantCh   string
		wantPres string
	}{
		{
			name:     "default custom inverts rgb",
			opts:     TexInvertOptions{},
			wantPix:  color.NRGBA{R: 215, G: 155, B: 55, A: 180},
			wantCh:   "rgb",
			wantPres: TexInvertPresetCustom,
		},
		{
			name:     "normal-y flips G only",
			opts:     TexInvertOptions{Preset: TexInvertPresetNormalY},
			wantPix:  color.NRGBA{R: 40, G: 155, B: 200, A: 180},
			wantCh:   "g",
			wantPres: TexInvertPresetNormalY,
		},
		{
			name:     "rough-to-gloss inverts rgb preserves alpha",
			opts:     TexInvertOptions{Preset: TexInvertPresetRoughToGloss},
			wantPix:  color.NRGBA{R: 215, G: 155, B: 55, A: 180},
			wantCh:   "rgb",
			wantPres: TexInvertPresetRoughToGloss,
		},
		{
			name:     "gloss-to-rough inverts rgb preserves alpha",
			opts:     TexInvertOptions{Preset: TexInvertPresetGlossToRough},
			wantPix:  color.NRGBA{R: 215, G: 155, B: 55, A: 180},
			wantCh:   "rgb",
			wantPres: TexInvertPresetGlossToRough,
		},
		{
			name:     "alpha inverts A only",
			opts:     TexInvertOptions{Preset: TexInvertPresetAlpha},
			wantPix:  color.NRGBA{R: 40, G: 100, B: 200, A: 75},
			wantCh:   "a",
			wantPres: TexInvertPresetAlpha,
		},
		{
			name:     "rgb inverts RGB only",
			opts:     TexInvertOptions{Preset: TexInvertPresetRGB},
			wantPix:  color.NRGBA{R: 215, G: 155, B: 55, A: 180},
			wantCh:   "rgb",
			wantPres: TexInvertPresetRGB,
		},
		{
			name:     "rgba inverts all 4 channels",
			opts:     TexInvertOptions{Preset: TexInvertPresetRGBA},
			wantPix:  color.NRGBA{R: 215, G: 155, B: 55, A: 75},
			wantCh:   "rgba",
			wantPres: TexInvertPresetRGBA,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, err := InvertTex(src, tc.opts)
			if err != nil {
				t.Fatalf("InvertTex: %v", err)
			}
			got := out.NRGBAAt(2, 2)
			if got != tc.wantPix {
				t.Fatalf("pixel = %+v, want %+v", got, tc.wantPix)
			}
			if rep.Preset != tc.wantPres || rep.InvertedChannels != tc.wantCh || rep.Width != 4 || rep.Height != 4 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			wantMeanR := tinvRound6(float64(tc.wantPix.R) / 255.0)
			wantMeanG := tinvRound6(float64(tc.wantPix.G) / 255.0)
			wantMeanB := tinvRound6(float64(tc.wantPix.B) / 255.0)
			wantMeanA := tinvRound6(float64(tc.wantPix.A) / 255.0)
			if rep.MeanAfter.R != wantMeanR || rep.MeanAfter.G != wantMeanG ||
				rep.MeanAfter.B != wantMeanB || rep.MeanAfter.A != wantMeanA {
				t.Fatalf("MeanAfter = %+v, want (%v,%v,%v,%v)", rep.MeanAfter, wantMeanR, wantMeanG, wantMeanB, wantMeanA)
			}
		})
	}
}

func TestTexInvertChannelsAndSwizzle(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			src.SetNRGBA(x, y, color.NRGBA{R: 10, G: 60, B: 190, A: 240})
		}
	}

	// Custom channels subset (unordered -> canonicalized).
	out, rep, err := InvertTex(src, TexInvertOptions{Channels: "br"})
	if err != nil {
		t.Fatalf("InvertTex channels=br: %v", err)
	}
	if rep.InvertedChannels != "rb" {
		t.Fatalf("InvertedChannels = %q, want %q", rep.InvertedChannels, "rb")
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 245, G: 60, B: 65, A: 240}) {
		t.Fatalf("pixel = %+v, want (245,60,65,240)", got)
	}

	// Swizzle alone: rGb1 flips G and forces opaque alpha, without default RGB invert.
	out, rep, err = InvertTex(src, TexInvertOptions{Swizzle: "rGb1"})
	if err != nil {
		t.Fatalf("InvertTex swizzle=rGb1: %v", err)
	}
	if rep.InvertedChannels != "" || rep.Swizzle != "rGb1" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 10, G: 195, B: 190, A: 255}) {
		t.Fatalf("pixel = %+v, want (10,195,190,255)", got)
	}

	// Swizzle bgra swaps R and B.
	out, _, err = InvertTex(src, TexInvertOptions{Swizzle: "bgra"})
	if err != nil {
		t.Fatalf("InvertTex swizzle=bgra: %v", err)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 190, G: 60, B: 10, A: 240}) {
		t.Fatalf("pixel = %+v, want (190,60,10,240)", got)
	}

	// Swizzle rrr1 splats R to opaque grayscale; 0101 tests constants.
	out, _, err = InvertTex(src, TexInvertOptions{Swizzle: "rrr1"})
	if err != nil {
		t.Fatalf("InvertTex swizzle=rrr1: %v", err)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 10, G: 10, B: 10, A: 255}) {
		t.Fatalf("pixel = %+v, want (10,10,10,255)", got)
	}

	out, _, err = InvertTex(src, TexInvertOptions{Swizzle: "01A0"})
	if err != nil {
		t.Fatalf("InvertTex swizzle=01A0: %v", err)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 255, B: 15, A: 0}) {
		t.Fatalf("pixel = %+v, want (0,255,15,0)", got)
	}

	// Combining channels + swizzle: double inversion on R cancels cleanly.
	out, _, err = InvertTex(src, TexInvertOptions{Channels: "r", Swizzle: "Rgba"})
	if err != nil {
		t.Fatalf("InvertTex channels=r swizzle=Rgba: %v", err)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 10, G: 60, B: 190, A: 240}) {
		t.Fatalf("double invert R: got %+v, want original (10,60,190,240)", got)
	}
}

func TestTexInvertLinearSpace(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 128, B: 255, A: 128})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 128})
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, G: 0, B: 64, A: 128})

	out, rep, err := InvertTex(src, TexInvertOptions{
		Preset: TexInvertPresetRGBA,
		Linear: true,
	})
	if err != nil {
		t.Fatalf("InvertTex linear: %v", err)
	}
	if !rep.Linear {
		t.Fatalf("expected report.Linear=true")
	}

	p0 := out.NRGBAAt(0, 0)
	// Endpoints map exactly 0->255 and 255->0.
	if p0.R != 255 || p0.B != 0 {
		t.Fatalf("endpoints: got R=%d B=%d, want R=255 B=0", p0.R, p0.B)
	}
	// sRGB 128 (~0.216 linear) inverted in linear (~0.784) encodes to ~229 in sRGB.
	if p0.G < 225 || p0.G > 233 {
		t.Fatalf("linear-inverted sRGB 128: got G=%d, want ~229", p0.G)
	}
	// Alpha stays linear (255 - 128 = 127).
	if p0.A != 127 {
		t.Fatalf("alpha should invert linearly: got A=%d, want 127", p0.A)
	}
}

func TestTexInvertRenormalizeNormal(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	// (0,0): flat normal (128, 128, 255)
	src.SetNRGBA(0, 0, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	// (1,0): non-unit tilted normal (200, 180, 200) -> after Y flip G=75, then renormalized
	src.SetNRGBA(1, 0, color.NRGBA{R: 200, G: 180, B: 200, A: 255})
	// (2,0): negative Z normal (128, 128, 20) -> Z reconstructed to +1 (255)
	src.SetNRGBA(2, 0, color.NRGBA{R: 128, G: 128, B: 20, A: 255})
	// (3,0): near-zero vector (128, 128, 128)
	src.SetNRGBA(3, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	out, rep, err := InvertTex(src, TexInvertOptions{
		Preset:            TexInvertPresetNormalY,
		RenormalizeNormal: true,
	})
	if err != nil {
		t.Fatalf("InvertTex normal-y renormalize: %v", err)
	}
	if !rep.RenormalizeNormal {
		t.Fatalf("expected report.RenormalizeNormal=true")
	}

	// Flat normal stays near (128, 128, 255).
	p0 := out.NRGBAAt(0, 0)
	if math.Abs(float64(p0.R)-128) > 1 || math.Abs(float64(p0.G)-128) > 1 || p0.B != 255 {
		t.Fatalf("flat normal = %+v, want ~(128,128,255)", p0)
	}

	// All pixels must be unit length (within 8-bit quantization tolerance) and have nz >= 0 (B >= 127).
	for x := range 4 {
		p := out.NRGBAAt(x, 0)
		nx := (float64(p.R)/255.0)*2.0 - 1.0
		ny := (float64(p.G)/255.0)*2.0 - 1.0
		nz := (float64(p.B)/255.0)*2.0 - 1.0
		length := math.Sqrt(nx*nx + ny*ny + nz*nz)
		if math.Abs(length-1.0) > 0.03 {
			t.Fatalf("pixel %d (%+v): non-unit length %.4f", x, p, length)
		}
		if nz < -0.01 {
			t.Fatalf("pixel %d (%+v): expected nz >= 0, got %.4f", x, p, nz)
		}
	}

	// Pixel 2 had negative Z with flat XY -> reconstructed to pointing up (B=255).
	if p2 := out.NRGBAAt(2, 0); p2.B < 254 {
		t.Fatalf("negative Z pixel = %+v, want B near 255", p2)
	}
}

func TestTexInvertDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 16),
				G: uint8(y * 16),
				B: uint8((x + y) * 8),
				A: uint8(100 + x*5),
			})
		}
	}

	opts := TexInvertOptions{
		Preset:            TexInvertPresetNormalY,
		Swizzle:           "rGb1",
		Linear:            true,
		RenormalizeNormal: true,
	}
	out1, rep1, err := InvertTex(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := InvertTex(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}
}

func TestTexInvertFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 200, B: 255, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := InvertTexFile(inPath, outPath, TexInvertOptions{Preset: TexInvertPresetNormalY})
	if err != nil {
		t.Fatalf("InvertTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 8 || rep.Height != 8 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, _, err := InvertTex(nil, DefaultTexInvertOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := InvertTexFile("", outPath, DefaultTexInvertOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := InvertTexFile(inPath, "", DefaultTexInvertOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := InvertTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexInvertOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexInvertOptions{
		{Preset: "invalid"},
		{Preset: TexInvertPresetNormalY, Channels: "r"},
		{Channels: "xyz"},
		{Channels: "rr"},
		{Swizzle: "rgb"},
		{Swizzle: "rgbax"},
		{Swizzle: "rgb2"},
	}
	for i, opts := range badOpts {
		if _, _, err := InvertTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
