package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tblrTestVariance(img *image.NRGBA, x0, y0, x1, y1 int) float64 {
	var sum, sumSq float64
	n := 0
	for y := y0; y < y1; y++ {
		for x := x0; x < x1; x++ {
			c := img.NRGBAAt(x, y)
			v := tblrLuma(float64(c.R)/255.0, float64(c.G)/255.0, float64(c.B)/255.0)
			sum += v
			sumSq += v * v
			n++
		}
	}
	if n == 0 {
		return 0
	}
	mean := sum / float64(n)
	return sumSq/float64(n) - mean*mean
}

func TestTexBlurModeParseAndList(t *testing.T) {
	modes := ListTexBlurModes()
	if len(modes) != 10 {
		t.Fatalf("ListTexBlurModes len = %d, want 10", len(modes))
	}
	for _, m := range modes {
		got, err := ParseTexBlurMode(" " + string(m) + " ")
		if err != nil {
			t.Fatalf("ParseTexBlurMode(%q) error = %v", m, err)
		}
		if got != m {
			t.Fatalf("ParseTexBlurMode(%q) = %q, want %q", m, got, m)
		}
	}
	if _, err := ParseTexBlurMode("radial"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexBlurGaussianVarianceReduction(t *testing.T) {
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(40)
			if (x/2+y/2)%2 == 0 {
				v = 220
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	varBefore := tblrTestVariance(src, 0, 0, w, h)
	out, rep, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 3.0,
		Tile:   true,
	})
	if err != nil {
		t.Fatalf("BlurTextureImage gaussian: %v", err)
	}
	if rep.Mode != "gaussian" || rep.Width != w || rep.Height != h || !rep.Tile || rep.Radius != 3.0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	varAfter := tblrTestVariance(out, 0, 0, w, h)
	if varAfter >= varBefore*0.25 {
		t.Fatalf("expected strong variance reduction: before=%.4f after=%.4f", varBefore, varAfter)
	}
	if math.Abs(rep.MeanLumaBefore-rep.MeanLumaAfter) > 0.02 {
		t.Fatalf("mean luma drifted too much: before=%.4f after=%.4f", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	// Determinism check.
	out2, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 3.0,
		Tile:   true,
	})
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out.Pix, out2.Pix) {
		t.Fatalf("gaussian blur output is not deterministic")
	}
}

func TestTexBlurBox(t *testing.T) {
	w, h := 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	src.SetNRGBA(8, 8, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	out, rep, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurBox,
		Radius: 2.0,
	})
	if err != nil {
		t.Fatalf("BlurTextureImage box: %v", err)
	}
	if rep.Mode != "box" {
		t.Fatalf("report mode = %q, want box", rep.Mode)
	}
	// A 5x5 box around (8,8) should give uniform non-zero value 255/25 ≈ 10 across [6..10, 6..10] and 0 outside.
	center := out.NRGBAAt(8, 8).R
	corner := out.NRGBAAt(6, 6).R
	outside := out.NRGBAAt(5, 8).R
	if center < 9 || center > 11 || corner != center {
		t.Fatalf("box impulse values: center=%d corner=%d, want ~10 and equal", center, corner)
	}
	if outside != 0 {
		t.Fatalf("box outside kernel = %d, want 0", outside)
	}
}

func TestTexBlurBilateralEdgePreservation(t *testing.T) {
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Left half dark (~40) with +-10 ripple; right half bright (~215) with +-10 ripple.
			base := 40
			if x >= w/2 {
				base = 215
			}
			ripple := -10
			if (x+y)%2 == 0 {
				ripple = 10
			}
			v := uint8(base + ripple)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	flatVarBefore := tblrTestVariance(src, 2, 2, w/2-2, h-2)

	bilat, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:       TexBlurBilateral,
		Radius:     3.0,
		SigmaColor: 0.15,
	})
	if err != nil {
		t.Fatalf("bilateral: %v", err)
	}
	gauss, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 3.0,
	})
	if err != nil {
		t.Fatalf("gaussian: %v", err)
	}

	// Flat region noise should be smoothed substantially by bilateral.
	flatVarAfter := tblrTestVariance(bilat, 2, 2, w/2-2, h-2)
	if flatVarAfter >= flatVarBefore*0.35 {
		t.Fatalf("bilateral did not smooth flat region enough: before=%.6f after=%.6f", flatVarBefore, flatVarAfter)
	}

	// Step edge across x=15 -> x=16 should stay much sharper in bilateral than Gaussian.
	bilatEdge := int(bilat.NRGBAAt(w/2, h/2).R) - int(bilat.NRGBAAt(w/2-1, h/2).R)
	gaussEdge := int(gauss.NRGBAAt(w/2, h/2).R) - int(gauss.NRGBAAt(w/2-1, h/2).R)
	if bilatEdge < 140 {
		t.Fatalf("bilateral edge step = %d, want >= 140", bilatEdge)
	}
	if bilatEdge <= gaussEdge+60 {
		t.Fatalf("bilateral edge (%d) should be much sharper than gaussian edge (%d)", bilatEdge, gaussEdge)
	}
}

func TestTexBlurDirectionalAngleSelectivity(t *testing.T) {
	w, h := 32, 32
	// Vertical stripes: vary along X, constant along Y.
	vStripes := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(30)
			if (x/2)%2 == 0 {
				v = 230
			}
			vStripes.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	// Horizontal motion blur (angle=0) blurs across vertical stripes -> low variance.
	blurH, _, err := BlurTextureImage(vStripes, TexBlurOptions{
		Mode:     TexBlurDirectional,
		Radius:   4.0,
		AngleDeg: 0,
		Tile:     true,
	})
	if err != nil {
		t.Fatalf("directional 0deg: %v", err)
	}

	// Vertical motion blur (angle=90) blurs along vertical stripes -> preserves variance.
	blurV, _, err := BlurTextureImage(vStripes, TexBlurOptions{
		Mode:     TexBlurDirectional,
		Radius:   4.0,
		AngleDeg: 90,
		Tile:     true,
	})
	if err != nil {
		t.Fatalf("directional 90deg: %v", err)
	}

	varOrig := tblrTestVariance(vStripes, 0, 0, w, h)
	varH := tblrTestVariance(blurH, 0, 0, w, h)
	varV := tblrTestVariance(blurV, 0, 0, w, h)

	if varH >= varOrig*0.25 {
		t.Fatalf("angle=0 should blur vertical stripes: orig=%.4f h=%.4f", varOrig, varH)
	}
	if math.Abs(varV-varOrig) > 0.01 {
		t.Fatalf("angle=90 should preserve vertical stripes: orig=%.4f v=%.4f", varOrig, varV)
	}
}

func TestTexBlurUnsharpMaskAndThreshold(t *testing.T) {
	w, h := 24, 24
	// Soft step edge: left 90, transition 115/140, right 165.
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var v uint8
			switch {
			case x < 10:
				v = 90
			case x == 10:
				v = 115
			case x == 11:
				v = 140
			default:
				v = 165
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	sharp, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:      TexBlurUnsharp,
		Radius:    2.0,
		Amount:    2.0,
		AmountSet: true,
		Threshold: 0.0,
	})
	if err != nil {
		t.Fatalf("unsharp: %v", err)
	}

	origContrast := int(src.NRGBAAt(12, 12).R) - int(src.NRGBAAt(9, 12).R)
	sharpContrast := int(sharp.NRGBAAt(12, 12).R) - int(sharp.NRGBAAt(9, 12).R)
	if sharpContrast <= origContrast+10 {
		t.Fatalf("expected unsharp to increase edge contrast: orig=%d sharp=%d", origContrast, sharpContrast)
	}

	// High threshold should suppress sharpening completely on this moderate edge.
	suppressed, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:      TexBlurUnsharp,
		Radius:    2.0,
		Amount:    2.0,
		AmountSet: true,
		Threshold: 0.8,
	})
	if err != nil {
		t.Fatalf("unsharp high threshold: %v", err)
	}
	if !bytes.Equal(src.Pix, suppressed.Pix) {
		t.Fatalf("expected high threshold to leave moderate edge unchanged")
	}
}

func TestTexBlurTileWrapping(t *testing.T) {
	w, h := 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	// Bright vertical line at x=0.
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	tiled, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 2.0,
		Tile:   true,
	})
	if err != nil {
		t.Fatalf("tiled blur: %v", err)
	}
	clamped, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 2.0,
		Tile:   false,
	})
	if err != nil {
		t.Fatalf("clamped blur: %v", err)
	}

	// With Tile: true, x=w-1 is 1 pixel away from x=0 toroidally and must match x=1.
	leftWrap := tiled.NRGBAAt(w-1, 8).R
	rightNeighbor := tiled.NRGBAAt(1, 8).R
	if leftWrap == 0 || leftWrap != rightNeighbor {
		t.Fatalf("tiled border wrap mismatch: x=%d is %d, x=1 is %d", w-1, leftWrap, rightNeighbor)
	}

	// With Tile: false, x=w-1 is 15 pixels away from x=0 and must remain 0.
	if got := clamped.NRGBAAt(w-1, 8).R; got != 0 {
		t.Fatalf("clamped far border x=%d = %d, want 0", w-1, got)
	}
}

func TestTexBlurAlphaPreservation(t *testing.T) {
	w, h := 12, 12
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			a := uint8(0)
			if x < w/2 {
				a = 200
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 40, A: a})
		}
	}

	// Default (PreserveAlpha: true) keeps alpha bit-exact.
	kept, _, err := BlurTextureImage(src, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 2.0,
	})
	if err != nil {
		t.Fatalf("preserve alpha: %v", err)
	}
	for y := range h {
		for x := range w {
			if kept.NRGBAAt(x, y).A != src.NRGBAAt(x, y).A {
				t.Fatalf("alpha modified at (%d,%d): got %d, want %d", x, y, kept.NRGBAAt(x, y).A, src.NRGBAAt(x, y).A)
			}
		}
	}

	// PreserveAlpha: false blurs the alpha step edge.
	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurGaussian
	opts.Radius = 2.0
	opts.PreserveAlpha = false
	blurredAlpha, _, err := BlurTextureImage(src, opts)
	if err != nil {
		t.Fatalf("blur alpha: %v", err)
	}
	aEdge := blurredAlpha.NRGBAAt(w/2, h/2).A
	if aEdge == 0 || aEdge == 200 {
		t.Fatalf("expected blurred alpha at boundary, got %d", aEdge)
	}
}

func TestTexBlurValidationErrors(t *testing.T) {
	valid := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, err := BlurTextureImage(nil, DefaultTexBlurOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := BlurTextureImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexBlurOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexBlurOptions{
		{Mode: "bogus"},
		{Radius: 0.1, RadiusSet: true},
		{Radius: 65.0, RadiusSet: true},
		{SigmaColor: 0.005, SigmaColorSet: true},
		{SigmaColor: 1.5, SigmaColorSet: true},
		{AngleDeg: math.NaN()},
		{AngleDeg: math.Inf(1)},
		{Amount: -0.1, AmountSet: true},
		{Amount: 100.5, AmountSet: true},
		{Threshold: -0.1},
		{Threshold: 1.2},
	}
	for i, opts := range badOpts {
		if _, _, err := BlurTextureImage(valid, opts); err == nil {
			t.Fatalf("case %d (%+v): expected validation error", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := BlurTextureFile("", filepath.Join(dir, "out.png"), DefaultTexBlurOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BlurTextureFile(filepath.Join(dir, "in.png"), "", DefaultTexBlurOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := BlurTextureFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.bmp"), DefaultTexBlurOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
}

func TestTexBlurFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(50)
			if (x+y)%2 == 0 {
				v = 200
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v / 2, B: 255 - v, A: 230})
		}
	}
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	pngOut := filepath.Join(dir, "out.png")
	repPNG, err := BlurTextureFile(inPath, pngOut, TexBlurOptions{
		Mode:   TexBlurGaussian,
		Radius: 2.0,
		Tile:   true,
	})
	if err != nil {
		t.Fatalf("BlurTextureFile PNG: %v", err)
	}
	if repPNG.Input != inPath || repPNG.Output != pngOut || repPNG.Width != 16 || repPNG.Height != 16 {
		t.Fatalf("unexpected PNG report: %+v", repPNG)
	}
	if _, err := os.Stat(pngOut); err != nil {
		t.Fatalf("stat png output: %v", err)
	}

	jpgOut := filepath.Join(dir, "nested", "out.jpg")
	repJPG, err := BlurTextureFile(inPath, jpgOut, TexBlurOptions{
		Mode:      TexBlurUnsharp,
		Radius:    1.5,
		Amount:    1.2,
		AmountSet: true,
	})
	if err != nil {
		t.Fatalf("BlurTextureFile JPG: %v", err)
	}
	if repJPG.Output != jpgOut || repJPG.Mode != "unsharp" {
		t.Fatalf("unexpected JPG report: %+v", repJPG)
	}
	f, err := os.Open(jpgOut)
	if err != nil {
		t.Fatalf("open jpg output: %v", err)
	}
	defer f.Close()
	decoded, format, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode jpg output: %v", err)
	}
	if format != "jpeg" || decoded.Bounds().Dx() != 16 || decoded.Bounds().Dy() != 16 {
		t.Fatalf("decoded jpg format=%q bounds=%v", format, decoded.Bounds())
	}
}
