package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tdtlSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tdtlGradientCheckerImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Periodic smooth macro gradient (wraps cleanly across tile seams)
			// plus high-frequency 1px checkerboard micro-detail.
			macroR := 0.5 + 0.25*math.Sin(2.0*math.Pi*float64(x)/float64(w))
			macroG := 0.5 + 0.20*math.Cos(2.0*math.Pi*float64(y)/float64(h))
			macroB := 0.5 + 0.15*math.Sin(2.0*math.Pi*float64(x+y)/float64(w))
			checker := -0.10
			if (x+y)%2 == 0 {
				checker = 0.10
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: tdtlToU8(macroR + checker),
				G: tdtlToU8(macroG + checker*0.5),
				B: tdtlToU8(macroB - checker*0.5),
				A: 255,
			})
		}
	}
	return img
}

func TestTexDetailFlatOverlayNeutralGray(t *testing.T) {
	src := tdtlSolidImage(16, 16, color.NRGBA{R: 210, G: 95, B: 40, A: 200})
	out, report, err := TexDetail(src, DefaultTexDetailOptions())
	if err != nil {
		t.Fatalf("TexDetail flat: %v", err)
	}
	if report.DetailRMS != 0 {
		t.Fatalf("expected DetailRMS == 0 for flat image, got %v", report.DetailRMS)
	}
	if report.Width != 16 || report.Height != 16 || report.Mode != TexDetailModeOverlay {
		t.Fatalf("unexpected report metadata: %+v", report)
	}
	for y := range 16 {
		for x := range 16 {
			got := out.NRGBAAt(x, y)
			if got.R != 128 || got.G != 128 || got.B != 128 || got.A != 200 {
				t.Fatalf("pixel (%d,%d) = %+v, want (128,128,128,200)", x, y, got)
			}
		}
	}
}

func TestTexDetailOverlayStripsMacroGradient(t *testing.T) {
	const w, h = 64, 64
	src := tdtlGradientCheckerImage(w, h)
	opts := DefaultTexDetailOptions()
	opts.Radius = 3.0
	opts.Strength = 1.0
	opts.Wrap = true

	out, report, err := TexDetail(src, opts)
	if err != nil {
		t.Fatalf("TexDetail overlay: %v", err)
	}
	if report.DetailRMS <= 0.03 {
		t.Fatalf("expected positive DetailRMS for checkerboard detail, got %v", report.DetailRMS)
	}
	for ch, mean := range report.MeanRGB {
		if math.Abs(mean-0.5) > 0.01 {
			t.Fatalf("channel %d mean = %.6f, want ≈ 0.5", ch, mean)
		}
	}

	// Verify macro gradient is stripped: left half and right half means should both be ≈ 0.5.
	var leftSum, rightSum float64
	for y := range h {
		for x := range w {
			v := float64(out.NRGBAAt(x, y).R) / 255.0
			if x < w/2 {
				leftSum += v
			} else {
				rightSum += v
			}
		}
	}
	halfN := float64(w * h / 2)
	if math.Abs(leftSum/halfN-rightSum/halfN) > 0.02 {
		t.Fatalf("expected macro gradient stripped: leftMean=%.4f rightMean=%.4f", leftSum/halfN, rightSum/halfN)
	}
}

func TestTexDetailEnhanceAndLowpass(t *testing.T) {
	const w, h = 48, 48
	src := tdtlGradientCheckerImage(w, h)

	// Measure adjacent-pixel local contrast of source.
	localContrast := func(img *image.NRGBA) float64 {
		var sum float64
		count := 0
		for y := range h {
			for x := range w - 1 {
				a := float64(img.NRGBAAt(x, y).R) / 255.0
				b := float64(img.NRGBAAt(x+1, y).R) / 255.0
				sum += math.Abs(a - b)
				count++
			}
		}
		return sum / float64(count)
	}
	srcContrast := localContrast(src)

	// Enhance should increase local contrast and report DetailRMS > 0.
	enhOpts := DefaultTexDetailOptions()
	enhOpts.Mode = TexDetailModeEnhance
	enhOpts.Radius = 3.0
	enhOpts.Strength = 1.5
	enhOut, enhReport, err := TexDetail(src, enhOpts)
	if err != nil {
		t.Fatalf("TexDetail enhance: %v", err)
	}
	if enhReport.DetailRMS <= 0 {
		t.Fatalf("expected DetailRMS > 0 in enhance mode, got %v", enhReport.DetailRMS)
	}
	enhContrast := localContrast(enhOut)
	if enhContrast <= srcContrast*1.2 {
		t.Fatalf("expected enhance to boost local contrast: src=%.4f enh=%.4f", srcContrast, enhContrast)
	}

	// Lowpass should smooth out the checkerboard.
	lpOpts := DefaultTexDetailOptions()
	lpOpts.Mode = TexDetailModeLowpass
	lpOpts.Radius = 3.0
	lpOut, lpReport, err := TexDetail(src, lpOpts)
	if err != nil {
		t.Fatalf("TexDetail lowpass: %v", err)
	}
	if lpReport.Mode != TexDetailModeLowpass {
		t.Fatalf("expected lowpass mode in report, got %q", lpReport.Mode)
	}
	lpContrast := localContrast(lpOut)
	if lpContrast >= srcContrast*0.25 {
		t.Fatalf("expected lowpass to strongly smooth checkerboard: src=%.4f lowpass=%.4f", srcContrast, lpContrast)
	}
}

func TestTexDetailNormalMode(t *testing.T) {
	const w, h = 48, 48

	// 1. Uniformly macro-tilted normal map should flatten to neutral (128, 128, 255).
	tilted := tdtlSolidImage(w, h, color.NRGBA{R: 190, G: 160, B: 220, A: 255})
	normOpts := DefaultTexDetailOptions()
	normOpts.Mode = TexDetailModeNormal
	normOpts.Radius = 3.0
	flatOut, flatRep, err := TexDetail(tilted, normOpts)
	if err != nil {
		t.Fatalf("TexDetail normal flat: %v", err)
	}
	if flatRep.DetailRMS != 0 {
		t.Fatalf("expected DetailRMS == 0 for uniformly tilted normal, got %v", flatRep.DetailRMS)
	}
	p := flatOut.NRGBAAt(w/2, h/2)
	if p.R != 128 || p.G != 128 || p.B != 255 {
		t.Fatalf("expected neutral normal (128,128,255), got %+v", p)
	}

	// 2. Macro-tilted normal map + micro-bumps should strip macro tilt while keeping micro-bumps.
	bumpy := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Macro tilt +X, plus alternating micro-bump in X.
			macroX := 0.35 + 0.15*math.Sin(2.0*math.Pi*float64(x)/float64(w))
			microX := -0.15
			if (x+y)%2 == 0 {
				microX = 0.15
			}
			n := tdtlNormalizeVec3([3]float64{macroX + microX, 0.2, 0.85})
			bumpy.SetNRGBA(x, y, color.NRGBA{
				R: tdtlToU8(n[0]*0.5 + 0.5),
				G: tdtlToU8(n[1]*0.5 + 0.5),
				B: tdtlToU8(n[2]*0.5 + 0.5),
				A: 255,
			})
		}
	}
	bumpOut, bumpRep, err := TexDetail(bumpy, normOpts)
	if err != nil {
		t.Fatalf("TexDetail normal bumpy: %v", err)
	}
	if bumpRep.DetailRMS <= 0.05 {
		t.Fatalf("expected DetailRMS > 0.05 for micro-bumped normal map, got %v", bumpRep.DetailRMS)
	}
	// Mean R and G should be near 0.5 (macro tilt removed), Mean B near 1.0 (outward +Z).
	if math.Abs(bumpRep.MeanRGB[0]-0.5) > 0.03 || math.Abs(bumpRep.MeanRGB[1]-0.5) > 0.03 || bumpRep.MeanRGB[2] < 0.95 {
		t.Fatalf("expected macro tilt stripped toward neutral normal, got MeanRGB=%v", bumpRep.MeanRGB)
	}
	// Adjacent checkerboard pixels must differ in R (micro-bumps preserved).
	p0 := bumpOut.NRGBAAt(10, 10)
	p1 := bumpOut.NRGBAAt(11, 10)
	if math.Abs(float64(int(p0.R)-int(p1.R))) < 20 {
		t.Fatalf("expected micro-bump contrast preserved in normal R: p0=%+v p1=%+v", p0, p1)
	}
}

func TestTexDetailGrayscaleAndDeterminism(t *testing.T) {
	src := tdtlGradientCheckerImage(32, 32)
	opts := DefaultTexDetailOptions()
	opts.Grayscale = true
	opts.Wrap = false

	out1, rep1, err := TexDetail(src, opts)
	if err != nil {
		t.Fatalf("TexDetail grayscale 1: %v", err)
	}
	out2, rep2, err := TexDetail(src, opts)
	if err != nil {
		t.Fatalf("TexDetail grayscale 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across repeated calls")
	}
	if !rep1.Grayscale || rep1.Wrap {
		t.Fatalf("unexpected report flags: %+v", rep1)
	}
	for y := range 32 {
		for x := range 32 {
			p := out1.NRGBAAt(x, y)
			if p.R != p.G || p.G != p.B {
				t.Fatalf("expected grayscale pixel at (%d,%d), got %+v", x, y, p)
			}
		}
	}
}

func TestTexDetailFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")

	src := tdtlGradientCheckerImage(32, 24)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexDetailOptions()
	opts.Radius = 2.5
	opts.Strength = 1.2
	rep, err := TexDetailFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexDetailFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 24 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
	decoded, err := tdtlDecodeFile(outPath)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	if decoded.Bounds().Dx() != 32 || decoded.Bounds().Dy() != 24 {
		t.Fatalf("unexpected decoded bounds: %v", decoded.Bounds())
	}
}

func TestTexDetailInvalidOptions(t *testing.T) {
	src := tdtlSolidImage(8, 8, color.NRGBA{R: 100, G: 100, B: 100, A: 255})

	if _, _, err := TexDetail(nil, DefaultTexDetailOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexDetail(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexDetailOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexDetailOptions{
		{Mode: "bogus", Radius: 4, Strength: 1},
		{Mode: TexDetailModeOverlay, Radius: 0, Strength: 1},
		{Mode: TexDetailModeOverlay, Radius: -2, Strength: 1},
		{Mode: TexDetailModeOverlay, Radius: math.NaN(), Strength: 1},
		{Mode: TexDetailModeOverlay, Radius: math.Inf(1), Strength: 1},
		{Mode: TexDetailModeOverlay, Radius: 4, Strength: 0},
		{Mode: TexDetailModeOverlay, Radius: 4, Strength: -1},
		{Mode: TexDetailModeOverlay, Radius: 4, Strength: math.NaN()},
	}
	for i, opts := range badOpts {
		if _, _, err := TexDetail(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexDetailFile("", filepath.Join(dir, "out.png"), DefaultTexDetailOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexDetailFile(inPath, "", DefaultTexDetailOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexDetailFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexDetailOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
