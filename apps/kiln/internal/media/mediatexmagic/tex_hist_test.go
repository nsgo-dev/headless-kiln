package mediatexmagic

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func thstMakeSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexHistMidGrayAlbedoPass(t *testing.T) {
	src := thstMakeSolid(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	_, rep, err := AnalyzeTextureHistogram(src, TexHistOptions{})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogram: %v", err)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true for mid-gray albedo, got issues=%v", rep.Issues)
	}
	if rep.MapType != TexHistMapAlbedo {
		t.Fatalf("MapType = %q, want %q", rep.MapType, TexHistMapAlbedo)
	}
	if rep.DarkViolationPct != 0 || rep.BrightViolationPct != 0 {
		t.Fatalf("unexpected violations: dark=%.2f bright=%.2f", rep.DarkViolationPct, rep.BrightViolationPct)
	}
	if rep.Luma.Min != 128 || rep.Luma.Max != 128 || rep.Luma.P50 != 128 || rep.Luma.Mean != 128 || rep.Luma.StdDev != 0 {
		t.Fatalf("unexpected luma stats: %+v", rep.Luma)
	}
	if len(rep.Issues) != 0 {
		t.Fatalf("expected no issues, got %v", rep.Issues)
	}
}

func TestTexHistBlackWhiteAlbedoFailAndFixPBR(t *testing.T) {
	// Half pure black (0,0,0), half pure white (255,255,255).
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 200})
			}
		}
	}

	fixed, rep, err := AnalyzeTextureHistogram(src, TexHistOptions{FixPBR: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogram: %v", err)
	}
	if rep.Pass {
		t.Fatalf("expected Pass=false for pure-black/pure-white albedo")
	}
	if math.Abs(rep.DarkViolationPct-50.0) > 1e-6 {
		t.Fatalf("DarkViolationPct = %.4f, want 50.0", rep.DarkViolationPct)
	}
	if math.Abs(rep.BrightViolationPct-50.0) > 1e-6 {
		t.Fatalf("BrightViolationPct = %.4f, want 50.0", rep.BrightViolationPct)
	}
	if len(rep.Issues) != 2 {
		t.Fatalf("expected 2 issues (dark + bright), got %v", rep.Issues)
	}

	// Verify fixed pixels are clamped to [30, 240] and alpha is preserved.
	c0 := fixed.NRGBAAt(0, 0)
	if c0 != (color.NRGBA{R: 30, G: 30, B: 30, A: 255}) {
		t.Fatalf("fixed dark pixel = %+v, want {30 30 30 255}", c0)
	}
	c1 := fixed.NRGBAAt(15, 0)
	if c1 != (color.NRGBA{R: 240, G: 240, B: 240, A: 200}) {
		t.Fatalf("fixed bright pixel = %+v, want {240 240 240 200}", c1)
	}

	// Re-audit fixed image must pass with zero violations.
	_, reRep, err := AnalyzeTextureHistogram(fixed, TexHistOptions{})
	if err != nil {
		t.Fatalf("re-audit: %v", err)
	}
	if !reRep.Pass || reRep.DarkViolationPct != 0 || reRep.BrightViolationPct != 0 {
		t.Fatalf("expected re-audit to pass, got pass=%v dark=%.2f bright=%.2f issues=%v",
			reRep.Pass, reRep.DarkViolationPct, reRep.BrightViolationPct, reRep.Issues)
	}
}

func TestTexHistAutoLevelsExpandsLowContrast(t *testing.T) {
	// Gradient across [100..150].
	w, h := 51, 8
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(100 + x)
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	stretched, rep, err := AnalyzeTextureHistogram(src, TexHistOptions{AutoLevels: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogram: %v", err)
	}
	if rep.Luma.Min != 100 || rep.Luma.Max != 150 {
		t.Fatalf("input luma min/max = %d/%d, want 100/150", rep.Luma.Min, rep.Luma.Max)
	}

	_, afterRep, err := AnalyzeTextureHistogram(stretched, TexHistOptions{MapType: TexHistMapGeneric})
	if err != nil {
		t.Fatalf("re-analyze stretched: %v", err)
	}
	if afterRep.Luma.Min != 0 || afterRep.Luma.Max != 255 {
		t.Fatalf("auto-levels output min/max = %d/%d, want 0/255", afterRep.Luma.Min, afterRep.Luma.Max)
	}
	if afterRep.Luma.StdDev <= rep.Luma.StdDev*3.0 {
		t.Fatalf("expected auto-levels to expand stddev significantly: before=%.2f after=%.2f",
			rep.Luma.StdDev, afterRep.Luma.StdDev)
	}
}

func TestTexHistEqualizeSpreadsClusteredHistogram(t *testing.T) {
	// Clustered warm values in [110..125] with a few outliers.
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			idx := y*w + x
			v := uint8(110 + (idx % 16))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v - 10, B: v - 20, A: 255})
		}
	}

	eqImg, beforeRep, err := AnalyzeTextureHistogram(src, TexHistOptions{Equalize: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogram: %v", err)
	}
	_, afterRep, err := AnalyzeTextureHistogram(eqImg, TexHistOptions{MapType: TexHistMapGeneric})
	if err != nil {
		t.Fatalf("re-analyze equalized: %v", err)
	}
	if afterRep.Luma.StdDev <= beforeRep.Luma.StdDev*4.0 {
		t.Fatalf("expected equalize to spread histogram: before stddev=%.2f after=%.2f",
			beforeRep.Luma.StdDev, afterRep.Luma.StdDev)
	}
	if afterRep.Luma.Min > 10 || afterRep.Luma.Max < 245 {
		t.Fatalf("expected equalized luma to span near [0..255], got [%d..%d]",
			afterRep.Luma.Min, afterRep.Luma.Max)
	}
}

func TestTexHistConstantChannelDetection(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			// R is constant 120, A is constant 255; G and B vary.
			src.SetNRGBA(x, y, color.NRGBA{
				R: 120,
				G: uint8(60 + x*5),
				B: uint8(80 + y*5),
				A: 255,
			})
		}
	}
	_, rep, err := AnalyzeTextureHistogram(src, TexHistOptions{})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogram: %v", err)
	}
	want := []string{"R", "A"}
	if !reflect.DeepEqual(rep.ConstantChannels, want) {
		t.Fatalf("ConstantChannels = %v, want %v", rep.ConstantChannels, want)
	}
	if !rep.Pass {
		t.Fatalf("expected Pass=true, got issues=%v", rep.Issues)
	}
}

func TestTexHistFileRoundTripPNGAndJPEG(t *testing.T) {
	dir := t.TempDir()
	inPNG := filepath.Join(dir, "in.png")
	outPNG := filepath.Join(dir, "out.png")
	inJPG := filepath.Join(dir, "in.jpg")
	outJPG := filepath.Join(dir, "out.jpg")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x < 8 {
				src.SetNRGBA(x, y, color.NRGBA{R: 10, G: 10, B: 10, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 250, G: 250, B: 250, A: 255})
			}
		}
	}
	if err := mediaexr.WritePNG(inPNG, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	jf, err := os.Create(inJPG)
	if err != nil {
		t.Fatalf("create jpg: %v", err)
	}
	if err := jpeg.Encode(jf, src, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("jpeg.Encode: %v", err)
	}
	jf.Close()

	// PNG round-trip with -fix-pbr.
	repPNG, err := AnalyzeTextureHistogramFile(inPNG, outPNG, TexHistOptions{FixPBR: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogramFile PNG: %v", err)
	}
	if repPNG.Pass || repPNG.Input != inPNG || repPNG.Output != outPNG {
		t.Fatalf("unexpected PNG report: %+v", repPNG)
	}
	rePNG, err := AnalyzeTextureHistogramFile(outPNG, "", TexHistOptions{})
	if err != nil {
		t.Fatalf("re-audit PNG: %v", err)
	}
	if !rePNG.Pass {
		t.Fatalf("expected fixed PNG to pass re-audit, got issues=%v", rePNG.Issues)
	}

	// JPEG round-trip with -fix-pbr.
	repJPG, err := AnalyzeTextureHistogramFile(inJPG, outJPG, TexHistOptions{FixPBR: true})
	if err != nil {
		t.Fatalf("AnalyzeTextureHistogramFile JPEG: %v", err)
	}
	if repJPG.Output != outJPG {
		t.Fatalf("expected Output=%q, got %q", outJPG, repJPG.Output)
	}
	if _, err := os.Stat(outJPG); err != nil {
		t.Fatalf("output JPEG missing: %v", err)
	}
}

func TestTexHistDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x*11 + y*7) % 256),
				G: uint8((x*5 + y*13) % 256),
				B: uint8((x*3 + y*17) % 256),
				A: 255,
			})
		}
	}

	opts := TexHistOptions{Equalize: true, FixPBR: true}
	out1, rep1, err := AnalyzeTextureHistogram(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := AnalyzeTextureHistogram(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("pixel outputs are not deterministic")
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("reports are not deterministic: %+v vs %+v", rep1, rep2)
	}
}

func TestTexHistValidationErrors(t *testing.T) {
	img := thstMakeSolid(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	if _, _, err := AnalyzeTextureHistogram(nil, TexHistOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := AnalyzeTextureHistogram(img, TexHistOptions{MapType: "bogus"}); err == nil {
		t.Fatalf("expected error for bogus map type")
	}
	if _, _, err := AnalyzeTextureHistogram(img, TexHistOptions{PBRMinSRGB: 200, PBRMaxSRGB: 100}); err == nil {
		t.Fatalf("expected error when pbrMin >= pbrMax")
	}
	if _, _, err := AnalyzeTextureHistogram(img, TexHistOptions{AutoLevels: true, Equalize: true}); err == nil {
		t.Fatalf("expected error when both AutoLevels and Equalize are set")
	}
	if _, err := AnalyzeTextureHistogramFile("", "", TexHistOptions{}); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := AnalyzeTextureHistogramFile("in.png", "out.bmp", TexHistOptions{}); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}
