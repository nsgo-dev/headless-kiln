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

func tsmlsGradientTestImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		v := float64(y) / float64(max(1, h-1))
		for x := range w {
			u := float64(x) / float64(max(1, w-1))
			r := mediatexpack.QuantizeU8(0.1 + 0.85*u)
			g := mediatexpack.QuantizeU8(0.1 + 0.85*v)
			b := mediatexpack.QuantizeU8(0.15 + 0.7*(0.5*u+0.5*v))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexSeamlessAllModesReduceSeam(t *testing.T) {
	src := tsmlsGradientTestImage(64, 48)

	for _, mode := range []string{"blend", "mirror", "edge"} {
		t.Run(mode, func(t *testing.T) {
			opts := DefaultTexSeamlessOptions()
			opts.Mode = mode
			out, rep, err := TexSeamless(src, opts)
			if err != nil {
				t.Fatalf("TexSeamless(%s): %v", mode, err)
			}
			if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 48 {
				t.Fatalf("mode %s: unexpected size %dx%d", mode, out.Bounds().Dx(), out.Bounds().Dy())
			}
			if rep.Width != 64 || rep.Height != 48 || rep.Mode != mode {
				t.Fatalf("mode %s: unexpected report %+v", mode, rep)
			}
			if rep.SeamErrorBefore <= 0.3 {
				t.Fatalf("mode %s: expected large SeamErrorBefore, got %v", mode, rep.SeamErrorBefore)
			}
			if rep.SeamErrorAfter >= rep.SeamErrorBefore {
				t.Fatalf("mode %s: expected SeamErrorAfter < SeamErrorBefore, got before=%.6f after=%.6f",
					mode, rep.SeamErrorBefore, rep.SeamErrorAfter)
			}
			if rep.SeamErrorAfter > 0.05 {
				t.Fatalf("mode %s: expected very low SeamErrorAfter, got %.6f", mode, rep.SeamErrorAfter)
			}
		})
	}
}

func TestTexSeamlessEdgePreservesCenter(t *testing.T) {
	src := tsmlsGradientTestImage(64, 64)
	opts := DefaultTexSeamlessOptions()
	opts.Mode = "edge"
	opts.Feather = 0.25
	out, rep, err := TexSeamless(src, opts)
	if err != nil {
		t.Fatalf("TexSeamless(edge): %v", err)
	}
	if rep.SeamErrorAfter != 0 {
		t.Fatalf("expected exact 0 seam error for edge mode, got %.6f", rep.SeamErrorAfter)
	}
	// band = round(0.25 * 64) = 16; pixels in [16, 48) x [16, 48) must be untouched.
	for y := 16; y < 48; y++ {
		for x := 16; x < 48; x++ {
			want := src.NRGBAAt(x, y)
			got := out.NRGBAAt(x, y)
			if got != want {
				t.Fatalf("center pixel (%d,%d) modified: got %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestTexSeamlessMirrorDoubleSize(t *testing.T) {
	src := tsmlsGradientTestImage(32, 24)
	opts := DefaultTexSeamlessOptions()
	opts.Mode = "mirror"
	opts.DoubleSize = true

	out, rep, err := TexSeamless(src, opts)
	if err != nil {
		t.Fatalf("TexSeamless(mirror double): %v", err)
	}
	if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 48 {
		t.Fatalf("expected 64x48, got %dx%d", out.Bounds().Dx(), out.Bounds().Dy())
	}
	if rep.Width != 64 || rep.Height != 48 || !rep.DoubleSize {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.SeamErrorAfter > 1e-6 {
		t.Fatalf("expected near-zero seam error for mirror double-size, got %.6f", rep.SeamErrorAfter)
	}
	// Verify quadrant symmetry: (0,0) == (63,0) == (0,47) == (63,47)
	tl := out.NRGBAAt(0, 0)
	if out.NRGBAAt(63, 0) != tl || out.NRGBAAt(0, 47) != tl || out.NRGBAAt(63, 47) != tl {
		t.Fatalf("expected 4-corner symmetry, got tl=%+v tr=%+v bl=%+v br=%+v",
			tl, out.NRGBAAt(63, 0), out.NRGBAAt(0, 47), out.NRGBAAt(63, 47))
	}
}

func TestTexSeamlessHighPassEqualizesLighting(t *testing.T) {
	// Horizontal illumination gradient with small high-frequency detail.
	const w, h = 64, 64
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			ramp := 0.2 + 0.6*float64(x)/float64(w-1)
			detail := 0.04
			if (x+y)%2 == 0 {
				detail = -0.04
			}
			v := mediatexpack.QuantizeU8(mediatexpack.Clamp01(ramp + detail))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	meanRange := func(img *image.NRGBA) float64 {
		leftMean := 0.0
		rightMean := 0.0
		for y := range h {
			for x := 8; x < 16; x++ {
				leftMean += float64(img.NRGBAAt(x, y).R) / 255.0
			}
			for x := w - 16; x < w-8; x++ {
				rightMean += float64(img.NRGBAAt(x, y).R) / 255.0
			}
		}
		n := float64(h * 8)
		return math.Abs(rightMean/n - leftMean/n)
	}

	origDiff := meanRange(src)

	for _, hp := range []float64{1.0, 12.0} {
		opts := DefaultTexSeamlessOptions()
		opts.Mode = "edge"
		opts.Feather = 0.1
		opts.HighPass = hp
		out, rep, err := TexSeamless(src, opts)
		if err != nil {
			t.Fatalf("TexSeamless(highPass=%v): %v", hp, err)
		}
		if rep.HighPass != hp {
			t.Fatalf("expected HighPass=%v in report, got %v", hp, rep.HighPass)
		}
		afterDiff := meanRange(out)
		if afterDiff >= origDiff*0.3 {
			t.Fatalf("highPass=%v did not equalize gradient enough: before=%.4f after=%.4f", hp, origDiff, afterDiff)
		}
	}
}

func TestTexSeamlessDeterministic(t *testing.T) {
	src := tsmlsGradientTestImage(48, 36)
	opts := DefaultTexSeamlessOptions()
	opts.Mode = "blend"
	opts.Feather = 0.3
	opts.Sharpness = 1.5
	opts.HighPass = 0.75

	out1, rep1, err := TexSeamless(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := TexSeamless(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if rep1 != rep2 {
		t.Fatalf("reports differ: %+v vs %+v", rep1, rep2)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("output pixels are not deterministic")
	}
}

func TestTexSeamlessFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	outPath := filepath.Join(dir, "sub", "seamless.png")

	src := tsmlsGradientTestImage(40, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexSeamlessOptions()
	opts.Mode = "blend"
	rep, err := TexSeamlessFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexSeamlessFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", rep)
	}
	if rep.SeamErrorAfter >= rep.SeamErrorBefore {
		t.Fatalf("expected seam reduction, got before=%.6f after=%.6f", rep.SeamErrorBefore, rep.SeamErrorAfter)
	}

	// Verify written PNG is valid and matches dimensions.
	rep2, err := TexSeamlessFile(outPath, filepath.Join(dir, "again.png"), opts)
	if err != nil {
		t.Fatalf("re-read output PNG: %v", err)
	}
	if rep2.Width != 40 || rep2.Height != 32 {
		t.Fatalf("unexpected round-trip dimensions: %dx%d", rep2.Width, rep2.Height)
	}
}

func TestTexSeamlessErrors(t *testing.T) {
	src := tsmlsGradientTestImage(16, 16)

	if _, _, err := TexSeamless(nil, DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := TexSeamless(empty, DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexSeamlessOptions{
		{Mode: "bogus"},
		{Mode: "blend", Feather: -0.1},
		{Mode: "blend", Feather: 0.6},
		{Mode: "blend", Feather: math.NaN()},
		{Mode: "blend", Sharpness: -1.0},
		{Mode: "blend", Sharpness: math.Inf(1)},
		{Mode: "blend", HighPass: -0.5},
		{Mode: "blend", HighPass: math.NaN()},
	}
	for i, opts := range badOpts {
		if _, _, err := TexSeamless(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexSeamlessFile("", filepath.Join(dir, "out.png"), DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexSeamlessFile(filepath.Join(dir, "in.png"), "", DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexSeamlessFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for non-.png outPath")
	}
	if _, err := TexSeamlessFile(filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.png"), DefaultTexSeamlessOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}
