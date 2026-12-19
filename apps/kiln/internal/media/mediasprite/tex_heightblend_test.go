package mediasprite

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

func thblTestSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexHeightBlendGrooveAndStone(t *testing.T) {
	const w, h = 16, 16
	imgA := thblTestSolid(w, h, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	imgB := thblTestSolid(w, h, color.NRGBA{R: 0, G: 0, B: 255, A: 255})

	// Left half is a low groove (0.1), right half is a high stone (0.9).
	heightA := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(0.9 * 255))
			if x < w/2 {
				v = uint8(math.Round(0.1 * 255))
			}
			heightA.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	// Uniform heightB = 0.5.
	hBVal := uint8(math.Round(0.5 * 255))
	heightB := thblTestSolid(w, h, color.NRGBA{R: hBVal, G: hBVal, B: hBVal, A: 255})

	opts := DefaultTexHeightBlendOptions()
	opts.Factor = 0.5
	opts.Contrast = 0.1

	out, blendMask, report, err := TexHeightBlend(imgA, imgB, heightA, heightB, nil, opts)
	if err != nil {
		t.Fatalf("TexHeightBlend: %v", err)
	}
	if report.Width != w || report.Height != h {
		t.Fatalf("unexpected dimensions: %dx%d", report.Width, report.Height)
	}
	if !report.UsedHeightA || !report.UsedHeightB || report.UsedMask {
		t.Fatalf("unexpected usage flags: %+v", report)
	}
	if math.Abs(report.MeanBlendB-0.5) > 0.01 || math.Abs(report.CoverageB-0.5) > 0.01 {
		t.Fatalf("expected ~0.5 blend and coverage, got mean=%.4f cov=%.4f", report.MeanBlendB, report.CoverageB)
	}

	// Groove pixels (left half) must be pure blue (Material B) with mask = 255.
	groovePx := out.NRGBAAt(2, 8)
	if groovePx != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("expected pure blue in groove, got %+v", groovePx)
	}
	grooveMask := blendMask.NRGBAAt(2, 8)
	if grooveMask != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected mask 255 in groove, got %+v", grooveMask)
	}

	// Stone top pixels (right half) must stay pure red (Material A) with mask = 0.
	stonePx := out.NRGBAAt(12, 8)
	if stonePx != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected pure red on stone top, got %+v", stonePx)
	}
	stoneMask := blendMask.NRGBAAt(12, 8)
	if stoneMask != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected mask 0 on stone top, got %+v", stoneMask)
	}
}

func TestTexHeightBlendFactorExtremes(t *testing.T) {
	const w, h = 16, 16
	imgA := thblTestSolid(w, h, color.NRGBA{R: 240, G: 20, B: 20, A: 255})
	imgB := thblTestSolid(w, h, color.NRGBA{R: 20, G: 40, B: 240, A: 255})
	heightA := thblTestSolid(w, h, color.NRGBA{R: 25, G: 25, B: 25, A: 255})
	heightB := thblTestSolid(w, h, color.NRGBA{R: 230, G: 230, B: 230, A: 255})

	// Factor=0 -> 100% Material A.
	opts0 := DefaultTexHeightBlendOptions()
	opts0.Factor = 0
	out0, _, rep0, err := TexHeightBlend(imgA, imgB, heightA, heightB, nil, opts0)
	if err != nil {
		t.Fatalf("Factor=0: %v", err)
	}
	if rep0.MeanBlendB >= 0.01 {
		t.Fatalf("Factor=0 expected MeanBlendB < 0.01, got %f", rep0.MeanBlendB)
	}
	if got := out0.NRGBAAt(8, 8); got != imgA.NRGBAAt(8, 8) {
		t.Fatalf("Factor=0 expected Material A pixel, got %+v", got)
	}

	// Factor=1 -> 100% Material B.
	opts1 := DefaultTexHeightBlendOptions()
	opts1.Factor = 1
	out1, _, rep1, err := TexHeightBlend(imgA, imgB, heightA, heightB, nil, opts1)
	if err != nil {
		t.Fatalf("Factor=1: %v", err)
	}
	if rep1.MeanBlendB <= 0.99 {
		t.Fatalf("Factor=1 expected MeanBlendB > 0.99, got %f", rep1.MeanBlendB)
	}
	if got := out1.NRGBAAt(8, 8); got != imgB.NRGBAAt(8, 8) {
		t.Fatalf("Factor=1 expected Material B pixel, got %+v", got)
	}
}

func TestTexHeightBlendSpatialMaskAndLinear(t *testing.T) {
	const w, h = 32, 8
	imgA := thblTestSolid(w, h, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	imgB := thblTestSolid(w, h, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	heightUniform := thblTestSolid(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	// Horizontal gradient mask: 0 on left, 255 on right.
	mask := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(float64(x) / float64(w-1) * 255))
			mask.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexHeightBlendOptions()
	opts.Factor = 0.5
	opts.Contrast = 0.2
	out, blendMask, rep, err := TexHeightBlend(imgA, imgB, heightUniform, heightUniform, mask, opts)
	if err != nil {
		t.Fatalf("spatial mask: %v", err)
	}
	if !rep.UsedMask {
		t.Fatalf("expected UsedMask=true")
	}
	// Left edge should be Material A (red), right edge Material B (blue).
	if got := out.NRGBAAt(0, 4); got.R < 240 || got.B > 15 {
		t.Fatalf("left edge should be Material A (red), got %+v", got)
	}
	if got := out.NRGBAAt(w-1, 4); got.B < 240 || got.R > 15 {
		t.Fatalf("right edge should be Material B (blue), got %+v", got)
	}
	// Mask weight must increase monotonically across X.
	if blendMask.NRGBAAt(0, 4).R >= blendMask.NRGBAAt(w/2, 4).R ||
		blendMask.NRGBAAt(w/2, 4).R >= blendMask.NRGBAAt(w-1, 4).R {
		t.Fatalf("expected mask to increase across X: left=%d mid=%d right=%d",
			blendMask.NRGBAAt(0, 4).R, blendMask.NRGBAAt(w/2, 4).R, blendMask.NRGBAAt(w-1, 4).R)
	}

	// Compare Linear=false vs Linear=true at an exact 50/50 blend.
	srgbOpts := DefaultTexHeightBlendOptions()
	srgbOpts.Factor = 0.5
	srgbOpts.Linear = false
	outSRGB, _, _, err := TexHeightBlend(imgA, imgB, heightUniform, heightUniform, nil, srgbOpts)
	if err != nil {
		t.Fatalf("srgb blend: %v", err)
	}
	linOpts := DefaultTexHeightBlendOptions()
	linOpts.Factor = 0.5
	linOpts.Linear = true
	outLin, _, repLin, err := TexHeightBlend(imgA, imgB, heightUniform, heightUniform, nil, linOpts)
	if err != nil {
		t.Fatalf("linear blend: %v", err)
	}
	if !repLin.Linear {
		t.Fatalf("expected Linear=true in report")
	}
	pxSRGB := outSRGB.NRGBAAt(4, 4)
	pxLin := outLin.NRGBAAt(4, 4)
	// Linear blend of 255 and 0 at t=0.5 encodes back to ~188 in sRGB vs 128 in sRGB lerp.
	if pxLin.R <= pxSRGB.R+40 || pxLin.B <= pxSRGB.B+40 {
		t.Fatalf("expected linear light 50/50 blend to be brighter than sRGB lerp: linear=%+v srgb=%+v", pxLin, pxSRGB)
	}
}

func TestTexHeightBlendDeterminismAndResample(t *testing.T) {
	imgA := thblTestSolid(16, 12, color.NRGBA{R: 200, G: 80, B: 40, A: 255})
	// Different dimensions for imgB, heightA, heightB, mask to exercise bilinear resampling.
	imgB := thblTestSolid(8, 6, color.NRGBA{R: 30, G: 120, B: 210, A: 255})
	hA := thblTestSolid(4, 4, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	hB := thblTestSolid(5, 7, color.NRGBA{R: 160, G: 160, B: 160, A: 255})
	mask := thblTestSolid(6, 3, color.NRGBA{R: 150, G: 150, B: 150, A: 255})

	opts := DefaultTexHeightBlendOptions()
	out1, m1, rep1, err := TexHeightBlend(imgA, imgB, hA, hB, mask, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, m2, rep2, err := TexHeightBlend(imgA, imgB, hA, hB, mask, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || !bytes.Equal(m1.Pix, m2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output")
	}

	// Luminance fallback when heightmaps are nil.
	_, _, repFallback, err := TexHeightBlend(imgA, imgB, nil, nil, nil, TexHeightBlendOptions{})
	if err != nil {
		t.Fatalf("luminance fallback: %v", err)
	}
	if repFallback.UsedHeightA || repFallback.UsedHeightB || repFallback.UsedMask {
		t.Fatalf("expected UsedHeightA/B/Mask false on fallback, got %+v", repFallback)
	}
}

func TestTexHeightBlendFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	aPath := filepath.Join(dir, "a.png")
	bPath := filepath.Join(dir, "b.png")
	haPath := filepath.Join(dir, "ha.png")
	hbPath := filepath.Join(dir, "hb.png")
	outPath := filepath.Join(dir, "out.png")
	maskOutPath := filepath.Join(dir, "mask_out.png")

	const w, h = 12, 12
	if err := mediaexr.WritePNG(aPath, thblTestSolid(w, h, color.NRGBA{R: 255, G: 0, B: 0, A: 255})); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(bPath, thblTestSolid(w, h, color.NRGBA{R: 0, G: 0, B: 255, A: 255})); err != nil {
		t.Fatal(err)
	}
	ha := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(230)
			if x < w/2 {
				v = 25
			}
			ha.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	if err := mediaexr.WritePNG(haPath, ha); err != nil {
		t.Fatal(err)
	}
	if err := mediaexr.WritePNG(hbPath, thblTestSolid(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255})); err != nil {
		t.Fatal(err)
	}

	opts := DefaultTexHeightBlendOptions()
	opts.Contrast = 0.1
	opts.HeightAPath = haPath
	opts.HeightBPath = hbPath
	opts.MaskOut = maskOutPath

	rep, err := TexHeightBlendFile(aPath, bPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexHeightBlendFile: %v", err)
	}
	if rep.Output != outPath || rep.MaskOut != maskOutPath || !rep.UsedHeightA || !rep.UsedHeightB {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// Verify both output PNG and mask-out PNG exist and match expected pixels.
	outImg, err := thblDecodeFile(outPath)
	if err != nil {
		t.Fatalf("decode out: %v", err)
	}
	outNRGBA := mediatexpack.InternalToNRGBA(outImg)
	if got := outNRGBA.NRGBAAt(1, 6); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("groove pixel mismatch: %+v", got)
	}
	if got := outNRGBA.NRGBAAt(10, 6); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("stone pixel mismatch: %+v", got)
	}

	if _, err := os.Stat(maskOutPath); err != nil {
		t.Fatalf("mask-out missing: %v", err)
	}
	maskImg, err := thblDecodeFile(maskOutPath)
	if err != nil {
		t.Fatalf("decode mask-out: %v", err)
	}
	maskNRGBA := mediatexpack.InternalToNRGBA(maskImg)
	if got := maskNRGBA.NRGBAAt(1, 6); got.R != 255 {
		t.Fatalf("groove mask pixel expected 255, got %+v", got)
	}
	if got := maskNRGBA.NRGBAAt(10, 6); got.R != 0 {
		t.Fatalf("stone mask pixel expected 0, got %+v", got)
	}
}

func TestTexHeightBlendInvalidOptions(t *testing.T) {
	imgA := thblTestSolid(8, 8, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
	imgB := thblTestSolid(8, 8, color.NRGBA{R: 0, G: 0, B: 200, A: 255})

	badOpts := []TexHeightBlendOptions{
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Contrast = 0; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Contrast = -0.1; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Contrast = 1.5; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Factor = -0.01; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Factor = 1.01; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Offset = -1.5; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Offset = 1.5; return o }(),
		func() TexHeightBlendOptions { o := DefaultTexHeightBlendOptions(); o.Contrast = math.NaN(); return o }(),
	}
	for i, opts := range badOpts {
		if _, _, _, err := TexHeightBlend(imgA, imgB, nil, nil, nil, opts); err == nil {
			t.Errorf("case %d: expected error for invalid options %+v", i, opts)
		}
	}

	if _, _, _, err := TexHeightBlend(nil, imgB, nil, nil, nil, DefaultTexHeightBlendOptions()); err == nil {
		t.Errorf("expected error for nil imgA")
	}
	if _, _, _, err := TexHeightBlend(imgA, nil, nil, nil, nil, DefaultTexHeightBlendOptions()); err == nil {
		t.Errorf("expected error for nil imgB")
	}
}
