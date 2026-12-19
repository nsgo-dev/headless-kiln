package mediatexnormal2height

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tmscGradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8(((x + y) * 127) / max(1, w+h-2))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexMosaicAllShapes(t *testing.T) {
	src := tmscGradientImage(64, 64)
	shapes := []string{
		TexMosaicShapeVoronoi,
		TexMosaicShapeHex,
		TexMosaicShapeTriangle,
		TexMosaicShapeDiamond,
	}

	outputs := make(map[string][]byte, len(shapes))
	for _, shape := range shapes {
		opts := DefaultTexMosaicOptions()
		opts.Shape = shape
		opts.CellSize = 12.0
		opts.BorderWidth = 1.5
		opts.Bevel = 0.25

		out, rep, err := ApplyTexMosaic(src, opts)
		if err != nil {
			t.Fatalf("shape %q: ApplyTexMosaic error: %v", shape, err)
		}
		if rep.Width != 64 || rep.Height != 64 {
			t.Fatalf("shape %q: report size = %dx%d, want 64x64", shape, rep.Width, rep.Height)
		}
		if rep.Shape != shape {
			t.Fatalf("shape %q: report shape = %q", shape, rep.Shape)
		}
		if rep.CellCount <= 4 {
			t.Fatalf("shape %q: CellCount = %d, want > 4", shape, rep.CellCount)
		}
		if rep.BorderPixelFraction <= 0 || rep.BorderPixelFraction >= 0.8 {
			t.Fatalf("shape %q: BorderPixelFraction = %v, want in (0, 0.8)", shape, rep.BorderPixelFraction)
		}
		if bytes.Equal(out.Pix, src.Pix) {
			t.Fatalf("shape %q: output unexpectedly equals source", shape)
		}
		outputs[shape] = append([]byte(nil), out.Pix...)
	}

	// Each shape should produce a visually distinct result.
	for i := range shapes {
		for j := i + 1; j < len(shapes); j++ {
			if bytes.Equal(outputs[shapes[i]], outputs[shapes[j]]) {
				t.Fatalf("shapes %q and %q produced identical pixels", shapes[i], shapes[j])
			}
		}
	}
}

func TestTexMosaicBorderZeroVsNonZero(t *testing.T) {
	src := tmscGradientImage(48, 48)

	noBorder := DefaultTexMosaicOptions()
	noBorder.Shape = TexMosaicShapeHex
	noBorder.CellSize = 12.0
	noBorder.BorderWidth = 0.0
	out0, rep0, err := ApplyTexMosaic(src, noBorder)
	if err != nil {
		t.Fatalf("border=0 error: %v", err)
	}
	if rep0.BorderPixelFraction != 0 {
		t.Fatalf("border=0: BorderPixelFraction = %v, want 0", rep0.BorderPixelFraction)
	}

	withBorder := DefaultTexMosaicOptions()
	withBorder.Shape = TexMosaicShapeHex
	withBorder.CellSize = 12.0
	withBorder.BorderWidth = 2.0
	withBorder.BorderColor = "#FF00FF"
	out2, rep2, err := ApplyTexMosaic(src, withBorder)
	if err != nil {
		t.Fatalf("border=2 error: %v", err)
	}
	if rep2.BorderPixelFraction <= 0 {
		t.Fatalf("border=2: BorderPixelFraction = %v, want > 0", rep2.BorderPixelFraction)
	}
	if bytes.Equal(out0.Pix, out2.Pix) {
		t.Fatalf("border=0 and border=2 produced identical outputs")
	}
}

func TestTexMosaicSampleAverageVsCenter(t *testing.T) {
	// Checkerboard-like high-frequency source where center pixels are bright
	// white and surrounding pixels are dark.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			src.SetNRGBA(x, y, color.NRGBA{R: 20, G: 20, B: 20, A: 255})
		}
	}
	// With jitter=0 and cellSize=16, cell centers sit at (8,8), (24,8), (8,24), (24,24).
	for _, cy := range []int{8, 24} {
		for _, cx := range []int{8, 24} {
			src.SetNRGBA(cx, cy, color.NRGBA{R: 250, G: 250, B: 250, A: 255})
		}
	}

	avgOpts := DefaultTexMosaicOptions()
	avgOpts.Shape = TexMosaicShapeVoronoi
	avgOpts.CellSize = 16.0
	avgOpts.Jitter = 0.0
	avgOpts.BorderWidth = 0.0
	avgOpts.Bevel = 0.0
	avgOpts.SampleMode = TexMosaicSampleAverage

	ctrOpts := avgOpts
	ctrOpts.SampleMode = TexMosaicSampleCenter

	outAvg, _, err := ApplyTexMosaic(src, avgOpts)
	if err != nil {
		t.Fatalf("average error: %v", err)
	}
	outCtr, _, err := ApplyTexMosaic(src, ctrOpts)
	if err != nil {
		t.Fatalf("center error: %v", err)
	}

	pAvg := outAvg.NRGBAAt(4, 4)
	pCtr := outCtr.NRGBAAt(4, 4)
	if pCtr.R != 250 {
		t.Fatalf("center sample pixel (4,4) R = %d, want 250", pCtr.R)
	}
	if pAvg.R >= 30 {
		t.Fatalf("average sample pixel (4,4) R = %d, want < 30", pAvg.R)
	}
}

func TestTexMosaicMixZeroIdentity(t *testing.T) {
	src := tmscGradientImage(32, 32)
	opts := DefaultTexMosaicOptions()
	opts.Mix = 0.0

	out, _, err := ApplyTexMosaic(src, opts)
	if err != nil {
		t.Fatalf("mix=0 error: %v", err)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("mix=0 did not preserve source pixels identically")
	}
}

func TestTexMosaicAlphaPreservation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	alphas := []uint8{0, 64, 128, 255}
	for y := range 32 {
		for x := range 32 {
			a := alphas[(x/8+y/8)%len(alphas)]
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 45, A: a})
		}
	}

	opts := DefaultTexMosaicOptions()
	opts.CellSize = 8.0
	out, _, err := ApplyTexMosaic(src, opts)
	if err != nil {
		t.Fatalf("alpha test error: %v", err)
	}
	for y := range 32 {
		for x := range 32 {
			got := out.NRGBAAt(x, y).A
			want := src.NRGBAAt(x, y).A
			if got != want {
				t.Fatalf("alpha at (%d,%d) = %d, want %d", x, y, got, want)
			}
		}
	}
}

func TestTexMosaicDeterminismAndWrap(t *testing.T) {
	src := tmscGradientImage(48, 48)
	opts := DefaultTexMosaicOptions()
	opts.Shape = TexMosaicShapeVoronoi
	opts.CellSize = 12.0
	opts.Seed = 42
	opts.Wrap = true

	out1, rep1, err := ApplyTexMosaic(src, opts)
	if err != nil {
		t.Fatalf("run 1 error: %v", err)
	}
	out2, rep2, err := ApplyTexMosaic(src, opts)
	if err != nil {
		t.Fatalf("run 2 error: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("same-seed runs were not deterministic")
	}

	optsDiff := opts
	optsDiff.Seed = 99
	out3, _, err := ApplyTexMosaic(src, optsDiff)
	if err != nil {
		t.Fatalf("diff seed error: %v", err)
	}
	if bytes.Equal(out1.Pix, out3.Pix) {
		t.Fatalf("different Voronoi seeds produced identical output")
	}

	// Ensure wrap works for every shape.
	for _, shape := range []string{TexMosaicShapeHex, TexMosaicShapeTriangle, TexMosaicShapeDiamond} {
		wOpts := DefaultTexMosaicOptions()
		wOpts.Shape = shape
		wOpts.CellSize = 12.0
		wOpts.Wrap = true
		if _, rep, err := ApplyTexMosaic(src, wOpts); err != nil {
			t.Fatalf("wrap shape %q error: %v", shape, err)
		} else if rep.CellCount <= 0 {
			t.Fatalf("wrap shape %q CellCount = %d, want > 0", shape, rep.CellCount)
		}
	}
}

func TestTexMosaicInvalidOptions(t *testing.T) {
	src := tmscGradientImage(16, 16)

	if _, _, err := ApplyTexMosaic(nil, DefaultTexMosaicOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := ApplyTexMosaic(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexMosaicOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		mod  func(*TexMosaicOptions)
	}{
		{"bad shape", func(o *TexMosaicOptions) { o.Shape = "octagon" }},
		{"cellSize too small", func(o *TexMosaicOptions) { o.CellSize = 2.0 }},
		{"cellSize too large", func(o *TexMosaicOptions) { o.CellSize = 300.0 }},
		{"cellSize NaN", func(o *TexMosaicOptions) { o.CellSize = math.NaN() }},
		{"jitter negative", func(o *TexMosaicOptions) { o.Jitter = -0.1 }},
		{"jitter > 1", func(o *TexMosaicOptions) { o.Jitter = 1.1 }},
		{"border negative", func(o *TexMosaicOptions) { o.BorderWidth = -1.0 }},
		{"border > 16", func(o *TexMosaicOptions) { o.BorderWidth = 20.0 }},
		{"bad borderColor", func(o *TexMosaicOptions) { o.BorderColor = "zzzzzz" }},
		{"bevel negative", func(o *TexMosaicOptions) { o.Bevel = -0.1 }},
		{"bevel > 1", func(o *TexMosaicOptions) { o.Bevel = 1.5 }},
		{"bad sampleMode", func(o *TexMosaicOptions) { o.SampleMode = "median" }},
		{"mix negative", func(o *TexMosaicOptions) { o.Mix = -0.1 }},
		{"mix > 1", func(o *TexMosaicOptions) { o.Mix = 1.5 }},
	}

	for _, tc := range badCases {
		opts := DefaultTexMosaicOptions()
		tc.mod(&opts)
		if _, _, err := ApplyTexMosaic(src, opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	// File helper validation.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := ApplyTexMosaicFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexMosaicOptions()); err == nil {
		t.Fatalf("expected error for non-.png output extension")
	}
	if _, err := ApplyTexMosaicFile(filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.png"), DefaultTexMosaicOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
