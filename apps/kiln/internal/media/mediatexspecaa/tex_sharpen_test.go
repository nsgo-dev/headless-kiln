package mediatexspecaa

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tshpFlatImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tshpSoftBarImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Soft vertical transition centered around x=w/2.
			dist := math.Abs(float64(x) - float64(w)*0.5)
			t := mediatexpack.Clamp01(1.0 - dist/4.0)
			v := mediatexpack.QuantizeU8(0.3 + 0.4*t)
			a := uint8(255)
			if x == 0 && y == 0 {
				a = 90
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func TestTexSharpenFlatSurfaceAllModes(t *testing.T) {
	albedo := color.NRGBA{R: 150, G: 90, B: 200, A: 173}
	src := tshpFlatImage(16, 16, albedo)

	for _, mode := range []string{TexSharpenModeUnsharp, TexSharpenModeHighPass, TexSharpenModeLaplacian} {
		opts := DefaultTexSharpenOptions()
		opts.Mode = mode
		out, rep, err := SharpenTex(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if rep.Mode != mode || rep.Width != 16 || rep.Height != 16 || !rep.Tileable {
			t.Fatalf("mode %s: unexpected report %+v", mode, rep)
		}
		if rep.MeanEdgeBefore != 0 || rep.MeanEdgeAfter != 0 {
			t.Fatalf("mode %s: expected zero edge energy on flat surface, got %+v", mode, rep)
		}
		for y := range 16 {
			for x := range 16 {
				c := out.NRGBAAt(x, y)
				if c.A != albedo.A {
					t.Fatalf("mode %s at (%d,%d): alpha=%d, want %d", mode, x, y, c.A, albedo.A)
				}
				if mode == TexSharpenModeHighPass {
					if c.R != 128 || c.G != 128 || c.B != 128 {
						t.Fatalf("highpass flat at (%d,%d): got %+v, want RGB=128", x, y, c)
					}
				} else if c != albedo {
					t.Fatalf("mode %s flat at (%d,%d): got %+v, want %+v", mode, x, y, c, albedo)
				}
			}
		}
	}
}

func TestTexSharpenUnsharpIncreasesEdgeEnergyAndMonotonicity(t *testing.T) {
	src := tshpSoftBarImage(32, 32)

	// Zero amount is an identity transform.
	optsZero := DefaultTexSharpenOptions()
	optsZero.Amount = 0
	outZero, repZero, err := SharpenTex(src, optsZero)
	if err != nil {
		t.Fatalf("unsharp amount=0: %v", err)
	}
	if !bytes.Equal(outZero.Pix, src.Pix) {
		t.Fatalf("expected amount=0 to preserve input pixels")
	}
	if repZero.MeanEdgeAfter != repZero.MeanEdgeBefore {
		t.Fatalf("expected unchanged edge energy for amount=0: %+v", repZero)
	}

	// Default zero-value options (Mode=unsharp, Radius=2, Amount=1.0).
	outMed, repMed, err := SharpenTex(src, TexSharpenOptions{})
	if err != nil {
		t.Fatalf("default unsharp: %v", err)
	}
	if repMed.Mode != TexSharpenModeUnsharp || repMed.Radius != 2 || repMed.Amount != 1.0 || !repMed.Tileable {
		t.Fatalf("unexpected default report: %+v", repMed)
	}
	if repMed.MeanEdgeAfter <= repMed.MeanEdgeBefore {
		t.Fatalf("expected sharpening to increase edge energy: before=%.6f after=%.6f",
			repMed.MeanEdgeBefore, repMed.MeanEdgeAfter)
	}
	if outMed.NRGBAAt(0, 0).A != 90 {
		t.Fatalf("expected alpha preserved at (0,0), got %d", outMed.NRGBAAt(0, 0).A)
	}

	// Higher amount yields stronger edge energy.
	optsHigh := DefaultTexSharpenOptions()
	optsHigh.Amount = 2.5
	_, repHigh, err := SharpenTex(src, optsHigh)
	if err != nil {
		t.Fatalf("high amount unsharp: %v", err)
	}
	if repHigh.MeanEdgeAfter <= repMed.MeanEdgeAfter {
		t.Fatalf("expected higher amount to yield higher edge energy: high=%.6f med=%.6f",
			repHigh.MeanEdgeAfter, repMed.MeanEdgeAfter)
	}
}

func TestTexSharpenThresholdGatesLowContrastNoise(t *testing.T) {
	src := tshpFlatImage(32, 32, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
	// Small noise bump at (6, 16) (+4/255 ≈ 0.0157) and strong feature at (24, 16) (+110/255 ≈ 0.431).
	src.SetNRGBA(6, 16, color.NRGBA{R: 124, G: 124, B: 124, A: 255})
	src.SetNRGBA(24, 16, color.NRGBA{R: 230, G: 230, B: 230, A: 255})

	opts := DefaultTexSharpenOptions()
	opts.Mode = TexSharpenModeUnsharp
	opts.Radius = 2
	opts.Amount = 2.0
	opts.Threshold = 0.05

	out, rep, err := SharpenTex(src, opts)
	if err != nil {
		t.Fatalf("threshold sharpen: %v", err)
	}
	if rep.Threshold != 0.05 {
		t.Fatalf("expected report threshold 0.05, got %v", rep.Threshold)
	}
	if got := out.NRGBAAt(6, 16).R; got != 124 {
		t.Fatalf("expected low-contrast noise pixel gated at 124, got %d", got)
	}
	if got := out.NRGBAAt(24, 16).R; got <= 230 {
		t.Fatalf("expected strong feature pixel sharpened above 230, got %d", got)
	}
}

func TestTexSharpenHighPassAndLumaOnly(t *testing.T) {
	src := tshpFlatImage(32, 32, color.NRGBA{R: 100, G: 60, B: 40, A: 210})
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 132, B: 88, A: 210})
		}
	}

	opts := DefaultTexSharpenOptions()
	opts.Mode = TexSharpenModeHighPass
	opts.Radius = 3
	opts.Amount = 1.5
	opts.LumaOnly = true

	out, rep, err := SharpenTex(src, opts)
	if err != nil {
		t.Fatalf("highpass luma-only: %v", err)
	}
	if !rep.LumaOnly || rep.Mode != TexSharpenModeHighPass {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Far background stays neutral 128, inner bright edge > 128, outer dark rim < 128, all grayscale.
	bg := out.NRGBAAt(2, 2)
	inner := out.NRGBAAt(12, 16)
	outer := out.NRGBAAt(11, 16)
	if bg.R != 128 || bg.G != 128 || bg.B != 128 || bg.A != 210 {
		t.Fatalf("expected neutral gray 128 background, got %+v", bg)
	}
	if inner.R != inner.G || inner.G != inner.B || inner.R <= 140 {
		t.Fatalf("expected bright grayscale inner edge, got %+v", inner)
	}
	if outer.R != outer.G || outer.G != outer.B || outer.R >= 116 {
		t.Fatalf("expected dark grayscale outer rim, got %+v", outer)
	}
}

func TestTexSharpenLumaOnlyPreservesChromaRatios(t *testing.T) {
	// Pure saturated red gradient: G and B are strictly 0 everywhere.
	src := tshpFlatImage(24, 24, color.NRGBA{R: 100, G: 0, B: 0, A: 255})
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 0, B: 0, A: 255})
		}
	}
	// Include a pure black pixel to verify zero-luma fallback produces no NaN/overflow.
	src.SetNRGBA(2, 2, color.NRGBA{R: 0, G: 0, B: 0, A: 255})

	opts := DefaultTexSharpenOptions()
	opts.Mode = TexSharpenModeUnsharp
	opts.Amount = 1.5
	opts.LumaOnly = true

	out, rep, err := SharpenTex(src, opts)
	if err != nil {
		t.Fatalf("luma-only unsharp: %v", err)
	}
	if rep.MeanEdgeAfter <= rep.MeanEdgeBefore {
		t.Fatalf("expected luma-only sharpening to increase edge energy: %+v", rep)
	}
	edge := out.NRGBAAt(8, 12)
	if edge.R <= 180 || edge.G != 0 || edge.B != 0 {
		t.Fatalf("expected pure red edge sharpened with G=B=0, got %+v", edge)
	}
}

func TestTexSharpenLaplacianMode(t *testing.T) {
	src := tshpSoftBarImage(32, 32)
	opts := DefaultTexSharpenOptions()
	opts.Mode = TexSharpenModeLaplacian
	opts.Amount = 1.0

	out, rep, err := SharpenTex(src, opts)
	if err != nil {
		t.Fatalf("laplacian sharpen: %v", err)
	}
	if rep.Mode != TexSharpenModeLaplacian {
		t.Fatalf("expected laplacian mode in report, got %q", rep.Mode)
	}
	if rep.MeanEdgeAfter <= rep.MeanEdgeBefore {
		t.Fatalf("expected laplacian to increase edge energy: before=%.6f after=%.6f",
			rep.MeanEdgeBefore, rep.MeanEdgeAfter)
	}
	if out.NRGBAAt(0, 0).A != 90 {
		t.Fatalf("expected alpha preserved at (0,0), got %d", out.NRGBAAt(0, 0).A)
	}
}

func TestTexSharpenTileableWrappingAndDeterminism(t *testing.T) {
	// Bright vertical stripe at x=0 on a mid-gray background.
	// With tileable=true, x=w-1 is adjacent to x=0 and gets dark undershoot (<128).
	// With tileable=false, x=w-1 is far from x=0 and stays 128.
	w, h := 20, 20
	src := tshpFlatImage(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	optsTile := DefaultTexSharpenOptions()
	optsTile.Mode = TexSharpenModeUnsharp
	optsTile.Radius = 2
	optsTile.Amount = 1.5
	optsTile.Tileable = true

	out1, _, err := SharpenTex(src, optsTile)
	if err != nil {
		t.Fatalf("tile sharpen 1: %v", err)
	}
	out2, _, err := SharpenTex(src, optsTile)
	if err != nil {
		t.Fatalf("tile sharpen 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("expected deterministic output across repeated calls")
	}
	if got := out1.NRGBAAt(w-1, 10).R; got >= 128 {
		t.Fatalf("expected wrapped dark undershoot at x=%d when tileable=true, got %d", w-1, got)
	}

	optsClamp := optsTile
	optsClamp.Tileable = false
	outClamp, repClamp, err := SharpenTex(src, optsClamp)
	if err != nil {
		t.Fatalf("clamp sharpen: %v", err)
	}
	if repClamp.Tileable {
		t.Fatalf("expected report Tileable=false")
	}
	if got := outClamp.NRGBAAt(w-1, 10).R; got != 128 {
		t.Fatalf("expected untouched 128 at x=%d when tileable=false, got %d", w-1, got)
	}
}

func TestTexSharpenFileRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sharp.png")

	src := tshpSoftBarImage(16, 16)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := SharpenTexFile(inPath, outPath, DefaultTexSharpenOptions())
	if err != nil {
		t.Fatalf("SharpenTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.MeanEdgeAfter <= rep.MeanEdgeBefore {
		t.Fatalf("expected sharpened file edge energy > input: %+v", rep)
	}

	if _, _, err := SharpenTex(nil, DefaultTexSharpenOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := SharpenTexFile("", outPath, DefaultTexSharpenOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := SharpenTexFile(inPath, "", DefaultTexSharpenOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := SharpenTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexSharpenOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}

	badOpts := []TexSharpenOptions{
		{Mode: "sobel"},
		{Radius: 0, RadiusSet: true},
		{Radius: 33, RadiusSet: true},
		{Amount: -0.1, AmountSet: true},
		{Amount: math.NaN(), AmountSet: true},
		{Amount: math.Inf(1), AmountSet: true},
		{Threshold: -0.01, ThresholdSet: true},
		{Threshold: 1.01, ThresholdSet: true},
		{Threshold: math.NaN(), ThresholdSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := SharpenTex(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}
}
