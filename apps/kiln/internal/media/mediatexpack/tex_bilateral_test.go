package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexBilateralDenoisesWhilePreservingSharpEdge(t *testing.T) {
	const w, h = 48, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Deterministic fine checkerboard noise (+/-12) on two flat regions
			// separated by a sharp vertical boundary at x = w/2.
			noise := 12
			if (x+y)%2 == 0 {
				noise = -12
			}
			var baseR, baseG, baseB int
			if x < w/2 {
				baseR, baseG, baseB = 50, 60, 70
			} else {
				baseR, baseG, baseB = 210, 195, 180
			}
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 96
			}
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(baseR + noise),
				G: uint8(baseG + noise),
				B: uint8(baseB + noise),
				A: a,
			})
		}
	}

	opts := DefaultTexBilateralOptions()
	opts.Radius = 3
	opts.SigmaSpace = 2.0
	opts.SigmaColor = 0.20
	opts.Iterations = 1
	opts.Tileable = false

	out, rep, err := BilateralTex(src, opts)
	if err != nil {
		t.Fatalf("BilateralTex: %v", err)
	}

	if rep.Width != w || rep.Height != h || rep.Radius != 3 || rep.SigmaSpace != 2.0 ||
		rep.SigmaColor != 0.20 || rep.Iterations != 1 || rep.Tileable || !rep.PreserveAlpha {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if rep.MeanDelta <= 0 {
		t.Fatalf("expected non-zero meanDelta on noisy input, got %v", rep.MeanDelta)
	}
	if rep.NoiseVarAfter >= rep.NoiseVarBefore*0.3 {
		t.Fatalf("expected strong smooth-region noise variance reduction: before=%.6f after=%.6f",
			rep.NoiseVarBefore, rep.NoiseVarAfter)
	}

	// Verify the sharp edge at x = w/2-1 vs x = w/2 remains razor sharp.
	left := out.NRGBAAt(w/2-1, h/2)
	right := out.NRGBAAt(w/2, h/2)
	if int(right.R)-int(left.R) < 130 {
		t.Fatalf("expected sharp edge preserved across x=%d..%d: left=%+v right=%+v", w/2-1, w/2, left, right)
	}

	// Verify alpha is preserved verbatim when PreserveAlpha is true.
	if got := out.NRGBAAt(2, 2).A; got != 96 {
		t.Fatalf("expected alpha=96 preserved at (2,2), got %d", got)
	}
	if got := out.NRGBAAt(20, 16).A; got != 255 {
		t.Fatalf("expected alpha=255 preserved at (20,16), got %d", got)
	}
}

func TestTexBilateralMultiIterationsSmoothFurther(t *testing.T) {
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Subtle multi-frequency grain on a split canvas.
			grain := ((x*7 + y*13) % 21) - 10
			base := 80
			if x >= w/2 {
				base = 200
			}
			v := uint8(base + grain)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts1 := DefaultTexBilateralOptions()
	opts1.Radius = 2
	opts1.SigmaSpace = 2.0
	opts1.SigmaColor = 0.15
	opts1.Iterations = 1
	opts1.Tileable = false

	opts4 := opts1
	opts4.Iterations = 4

	_, rep1, err := BilateralTex(src, opts1)
	if err != nil {
		t.Fatalf("BilateralTex 1 iter: %v", err)
	}
	out4, rep4, err := BilateralTex(src, opts4)
	if err != nil {
		t.Fatalf("BilateralTex 4 iter: %v", err)
	}

	if rep4.Iterations != 4 {
		t.Fatalf("expected Iterations=4, got %d", rep4.Iterations)
	}
	if rep4.NoiseVarAfter >= rep1.NoiseVarAfter {
		t.Fatalf("expected 4 iterations to reduce noise further than 1: iter1=%.6f iter4=%.6f",
			rep1.NoiseVarAfter, rep4.NoiseVarAfter)
	}
	// Edge should still be sharp after 4 iterations.
	left := out4.NRGBAAt(w/2-1, h/2)
	right := out4.NRGBAAt(w/2, h/2)
	if int(right.R)-int(left.R) < 90 {
		t.Fatalf("expected sharp edge after 4 iterations: left=%+v right=%+v", left, right)
	}
}

func TestTexBilateralUniformIsIdentity(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 120, G: 85, B: 200, A: 180})
		}
	}

	out, rep, err := BilateralTex(src, TexBilateralOptions{})
	if err != nil {
		t.Fatalf("BilateralTex: %v", err)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("expected uniform image to be exact identity")
	}
	if rep.MeanDelta != 0 || rep.NoiseVarBefore != 0 || rep.NoiseVarAfter != 0 {
		t.Fatalf("expected zero delta and noise variance on uniform image, got %+v", rep)
	}
}

func TestTexBilateralPreserveAlphaOption(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(180)
			if (x+y)%2 == 0 {
				a = 200
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: a})
		}
	}

	optsKeep := DefaultTexBilateralOptions()
	optsKeep.PreserveAlpha = true
	outKeep, repKeep, err := BilateralTex(src, optsKeep)
	if err != nil {
		t.Fatalf("BilateralTex preserveAlpha=true: %v", err)
	}
	if !repKeep.PreserveAlpha {
		t.Fatalf("expected report PreserveAlpha=true")
	}
	if outKeep.NRGBAAt(4, 4).A != 200 || outKeep.NRGBAAt(5, 4).A != 180 {
		t.Fatalf("expected alpha preserved verbatim, got (4,4)=%d (5,4)=%d",
			outKeep.NRGBAAt(4, 4).A, outKeep.NRGBAAt(5, 4).A)
	}

	optsFilter := DefaultTexBilateralOptions()
	optsFilter.PreserveAlpha = false
	optsFilter.SigmaColor = 0.25
	outFilter, repFilter, err := BilateralTex(src, optsFilter)
	if err != nil {
		t.Fatalf("BilateralTex preserveAlpha=false: %v", err)
	}
	if repFilter.PreserveAlpha {
		t.Fatalf("expected report PreserveAlpha=false")
	}
	a0 := outFilter.NRGBAAt(4, 4).A
	a1 := outFilter.NRGBAAt(5, 4).A
	if a0 == 200 && a1 == 180 {
		t.Fatalf("expected alpha channel to be smoothed when PreserveAlpha=false, got %d and %d", a0, a1)
	}
}

func TestTexBilateralDeterminismAndTileability(t *testing.T) {
	const w, h = 24, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Gentle gradient across X so border values differ between left and right
			// yet remain within sigmaColor for bilateral blending across the seam.
			v := uint8(100 + x*2)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	out1, rep1, err := BilateralTex(src, TexBilateralOptions{})
	if err != nil {
		t.Fatalf("BilateralTex run 1: %v", err)
	}
	out2, rep2, err := BilateralTex(src, TexBilateralOptions{})
	if err != nil {
		t.Fatalf("BilateralTex run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}

	optsClamp := DefaultTexBilateralOptions()
	optsClamp.Tileable = false
	outClamp, _, err := BilateralTex(src, optsClamp)
	if err != nil {
		t.Fatalf("BilateralTex non-tileable: %v", err)
	}
	if bytes.Equal(out1.Pix, outClamp.Pix) {
		t.Fatalf("expected tileable=true and tileable=false to differ on non-periodic gradient")
	}
}

func TestTexBilateralFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(100 + ((x+y)%2)*16)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := BilateralTexFile(inPath, outPath, DefaultTexBilateralOptions())
	if err != nil {
		t.Fatalf("BilateralTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, _, err := BilateralTex(nil, DefaultTexBilateralOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := BilateralTexFile("", outPath, DefaultTexBilateralOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BilateralTexFile(inPath, "", DefaultTexBilateralOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := BilateralTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexBilateralOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexBilateralOptions{
		{Radius: 0, RadiusSet: true},
		{Radius: 13, RadiusSet: true},
		{SigmaSpace: 0, SigmaSpaceSet: true},
		{SigmaSpace: -1.0, SigmaSpaceSet: true},
		{SigmaSpace: math.NaN(), SigmaSpaceSet: true},
		{SigmaSpace: math.Inf(1), SigmaSpaceSet: true},
		{SigmaColor: 0, SigmaColorSet: true},
		{SigmaColor: -0.1, SigmaColorSet: true},
		{SigmaColor: 1.1, SigmaColorSet: true},
		{SigmaColor: math.NaN(), SigmaColorSet: true},
		{Iterations: 0, IterationsSet: true},
		{Iterations: 9, IterationsSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := BilateralTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
