package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexGrayscalePureGreenModes(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
		}
	}

	cases := []struct {
		mode string
		want uint8
	}{
		{TexGrayscaleModeLuma709, 182},
		{TexGrayscaleModeLuma601, 150},
		{TexGrayscaleModeAverage, 85},
		{TexGrayscaleModeLightness, 128},
		{TexGrayscaleModeMax, 255},
		{TexGrayscaleModeMin, 0},
	}

	for _, tc := range cases {
		opts := DefaultTexGrayscaleOptions()
		opts.Mode = tc.mode
		out, rep, err := TexGrayscale(src, opts)
		if err != nil {
			t.Fatalf("mode %s: unexpected error: %v", tc.mode, err)
		}
		p := out.NRGBAAt(2, 2)
		if p.R != p.G || p.G != p.B {
			t.Fatalf("mode %s: expected monochrome RGB, got %+v", tc.mode, p)
		}
		if p.R != tc.want {
			t.Fatalf("mode %s: got %d, want %d", tc.mode, p.R, tc.want)
		}
		if p.A != 255 {
			t.Fatalf("mode %s: got alpha %d, want 255", tc.mode, p.A)
		}
		if rep.Mode != tc.mode || rep.Width != 4 || rep.Height != 4 {
			t.Fatalf("mode %s: unexpected report %+v", tc.mode, rep)
		}
	}
}

func TestTexGrayscaleWeightsRedChannel(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 40, G: 200, B: 100, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 123, G: 10, B: 250, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	opts := DefaultTexGrayscaleOptions()
	opts.Mode = TexGrayscaleModeWeights
	opts.Weights = [3]float64{1, 0, 0}

	out, rep, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("weights mode: %v", err)
	}
	wantR := []uint8{40, 123, 255}
	for x, want := range wantR {
		p := out.NRGBAAt(x, 0)
		if p.R != want || p.G != want || p.B != want {
			t.Fatalf("x=%d: got %+v, want gray %d", x, p, want)
		}
	}
	if rep.Mode != TexGrayscaleModeWeights {
		t.Fatalf("got mode %q, want weights", rep.Mode)
	}
}

func TestTexGrayscaleAutoNormalizeAndInvert(t *testing.T) {
	// Construct pixels at ~0.3 (77/255), ~0.5 (128/255), and ~0.7 (179/255).
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 77, G: 77, B: 77, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 179, G: 179, B: 179, A: 255})

	opts := DefaultTexGrayscaleOptions()
	opts.AutoNormalize = true
	out, rep, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("auto-normalize: %v", err)
	}
	if !rep.AutoNormalize || rep.Invert {
		t.Fatalf("unexpected flags in report: %+v", rep)
	}
	if math.Abs(rep.MinBefore-77.0/255.0) > 1e-4 || math.Abs(rep.MaxBefore-179.0/255.0) > 1e-4 {
		t.Fatalf("unexpected before range: %+v", rep)
	}
	if rep.MinAfter != 0 || rep.MaxAfter != 1 {
		t.Fatalf("expected after range [0, 1], got [%v, %v]", rep.MinAfter, rep.MaxAfter)
	}
	if out.NRGBAAt(0, 0).R != 0 || out.NRGBAAt(2, 0).R != 255 {
		t.Fatalf("expected endpoints 0 and 255, got %d and %d", out.NRGBAAt(0, 0).R, out.NRGBAAt(2, 0).R)
	}
	if mid := out.NRGBAAt(1, 0).R; mid < 126 || mid > 129 {
		t.Fatalf("expected midpoint ~128, got %d", mid)
	}

	// Invert flips the stretched values.
	opts.Invert = true
	outInv, repInv, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("auto-normalize+invert: %v", err)
	}
	if !repInv.Invert {
		t.Fatalf("expected Invert=true in report")
	}
	if outInv.NRGBAAt(0, 0).R != 255 || outInv.NRGBAAt(2, 0).R != 0 {
		t.Fatalf("expected inverted endpoints 255 and 0, got %d and %d", outInv.NRGBAAt(0, 0).R, outInv.NRGBAAt(2, 0).R)
	}

	// Constant image with AutoNormalize=true must not NaN or divide by zero.
	flat := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	for y := range 2 {
		for x := range 2 {
			flat.SetNRGBA(x, y, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
		}
	}
	flatOpts := DefaultTexGrayscaleOptions()
	flatOpts.AutoNormalize = true
	flatOut, _, err := TexGrayscale(flat, flatOpts)
	if err != nil {
		t.Fatalf("flat auto-normalize: %v", err)
	}
	if got := flatOut.NRGBAAt(0, 0).R; got != 100 {
		t.Fatalf("flat auto-normalize: got %d, want 100", got)
	}
}

func TestTexGrayscaleTintAndAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 80})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 0})

	// PreserveAlpha=true with sepia tint #c8a078 (200, 160, 120).
	opts := DefaultTexGrayscaleOptions()
	opts.Tint = "#c8a078"
	opts.PreserveAlpha = true
	out, _, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("tint preserve alpha: %v", err)
	}
	p0 := out.NRGBAAt(0, 0)
	if p0 != (color.NRGBA{R: 200, G: 160, B: 120, A: 80}) {
		t.Fatalf("white tinted pixel: got %+v, want {200 160 120 80}", p0)
	}
	p1 := out.NRGBAAt(1, 0)
	// 128/255 * {200, 160, 120} = {100.39, 80.31, 60.24} -> {100, 80, 60}
	if p1 != (color.NRGBA{R: 100, G: 80, B: 60, A: 0}) {
		t.Fatalf("mid tinted pixel: got %+v, want {100 80 60 0}", p1)
	}

	// PreserveAlpha=false forces opaque alpha 255.
	opts.PreserveAlpha = false
	outOpaque, _, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("tint opaque alpha: %v", err)
	}
	if outOpaque.NRGBAAt(0, 0).A != 255 || outOpaque.NRGBAAt(1, 0).A != 255 {
		t.Fatalf("expected opaque alpha 255, got %d and %d", outOpaque.NRGBAAt(0, 0).A, outOpaque.NRGBAAt(1, 0).A)
	}
}

func TestTexGrayscaleDeterminismAndFileRoundTrip(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 32),
				G: uint8(y * 32),
				B: uint8((x + y) * 16),
				A: uint8(128 + x*15),
			})
		}
	}

	opts := DefaultTexGrayscaleOptions()
	opts.Mode = TexGrayscaleModeLuma709
	opts.AutoNormalize = true
	opts.Tint = "#a0b0c0"

	out1, rep1, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := TexGrayscale(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output or report")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "nested", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	fileRep, err := TexGrayscaleFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexGrayscaleFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 8 || fileRep.Height != 8 {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory result")
	}
}

func TestTexGrayscaleInvalidOptions(t *testing.T) {
	validImg := image.NewNRGBA(image.Rect(0, 0, 2, 2))

	if _, _, err := TexGrayscale(nil, DefaultTexGrayscaleOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexGrayscale(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexGrayscaleOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badMode := DefaultTexGrayscaleOptions()
	badMode.Mode = "bogus"
	if _, _, err := TexGrayscale(validImg, badMode); err == nil {
		t.Fatalf("expected error for unknown mode")
	}

	badWeight := DefaultTexGrayscaleOptions()
	badWeight.Mode = TexGrayscaleModeWeights
	badWeight.Weights = [3]float64{math.NaN(), 0, 0}
	if _, _, err := TexGrayscale(validImg, badWeight); err == nil {
		t.Fatalf("expected error for NaN weight")
	}

	badTint := DefaultTexGrayscaleOptions()
	badTint.Tint = "123456"
	if _, _, err := TexGrayscale(validImg, badTint); err == nil {
		t.Fatalf("expected error for invalid tint")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, validImg); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := TexGrayscaleFile("", filepath.Join(dir, "out.png"), DefaultTexGrayscaleOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexGrayscaleFile(inPath, "", DefaultTexGrayscaleOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexGrayscaleFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexGrayscaleOptions()); err == nil {
		t.Fatalf("expected error for non-PNG extension")
	}
}
