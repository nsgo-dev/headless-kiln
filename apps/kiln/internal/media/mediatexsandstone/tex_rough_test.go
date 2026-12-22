package mediatexsandstone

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

func trghMakeGradientAlpha(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8((x * 255) / (w - 1))
			a := uint8(255)
			if x < 3 && y < 3 {
				a = 0
			} else if x < 6 && y < 6 {
				a = 128
			}
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: a})
		}
	}
	return img
}

func TestTexRoughDefaultsAndAlphaPreservation(t *testing.T) {
	src := trghMakeGradientAlpha(32, 32)

	outZero, repZero, err := SynthesizeTexRough(src, TexRoughOptions{})
	if err != nil {
		t.Fatalf("zero opts: %v", err)
	}
	outDef, repDef, err := SynthesizeTexRough(src, DefaultTexRoughOptions())
	if err != nil {
		t.Fatalf("default opts: %v", err)
	}
	if !bytes.Equal(outZero.Pix, outDef.Pix) {
		t.Fatalf("bare zero-value options should match DefaultTexRoughOptions")
	}
	if repZero != repDef {
		t.Fatalf("report mismatch: zero=%+v def=%+v", repZero, repDef)
	}
	if repDef.Width != 32 || repDef.Height != 32 || repDef.Min != 0.2 || repDef.Max != 0.85 || repDef.Gloss || !repDef.Tileable {
		t.Fatalf("unexpected report: %+v", repDef)
	}
	if repDef.MinValue < 0.2-1.0/255.0 || repDef.MaxValue > 0.85+1.0/255.0 {
		t.Fatalf("values out of [0.2, 0.85]: min=%v max=%v", repDef.MinValue, repDef.MaxValue)
	}
	if !(repDef.MinValue <= repDef.MeanValue && repDef.MeanValue <= repDef.MaxValue) {
		t.Fatalf("mean out of bounds: %+v", repDef)
	}

	for y := range 32 {
		for x := range 32 {
			sc := src.NRGBAAt(x, y)
			dc := outDef.NRGBAAt(x, y)
			if dc.R != dc.G || dc.G != dc.B {
				t.Fatalf("non-grayscale pixel at (%d,%d): %+v", x, y, dc)
			}
			if dc.A != sc.A {
				t.Fatalf("alpha mismatch at (%d,%d): got %d want %d", x, y, dc.A, sc.A)
			}
		}
	}
}

func TestTexRoughInvertLuma(t *testing.T) {
	// Left half dark (30), right half bright (225).
	src := image.NewNRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			v := uint8(30)
			if x >= 16 {
				v = 225
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	optsInv := DefaultTexRoughOptions()
	optsInv.VarianceWeight = 0
	optsInv.EdgePolish = 0
	optsInv.InvertLuma = true
	outInv, _, err := SynthesizeTexRough(src, optsInv)
	if err != nil {
		t.Fatalf("invert-luma=true: %v", err)
	}
	darkR := outInv.NRGBAAt(4, 8).R
	brightR := outInv.NRGBAAt(28, 8).R
	if darkR <= brightR {
		t.Fatalf("with invert-luma=true, expected dark (%d) rougher than bright (%d)", darkR, brightR)
	}

	optsNoInv := optsInv
	optsNoInv.InvertLuma = false
	outNoInv, _, err := SynthesizeTexRough(src, optsNoInv)
	if err != nil {
		t.Fatalf("invert-luma=false: %v", err)
	}
	darkR2 := outNoInv.NRGBAAt(4, 8).R
	brightR2 := outNoInv.NRGBAAt(28, 8).R
	if brightR2 <= darkR2 {
		t.Fatalf("with invert-luma=false, expected bright (%d) rougher than dark (%d)", brightR2, darkR2)
	}
}

func TestTexRoughMicroContrastIncreasesRoughness(t *testing.T) {
	// Flat 128 image vs checkerboard (64/192) with the same mean luminance 128.
	flat := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	noisy := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			flat.SetNRGBA(x, y, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
			v := uint8(64)
			if (x+y)%2 == 0 {
				v = 192
			}
			noisy.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	opts := DefaultTexRoughOptions()
	opts.VarianceWeight = 0.5
	opts.EdgePolish = 0
	opts.Radius = 2

	_, repFlat, err := SynthesizeTexRough(flat, opts)
	if err != nil {
		t.Fatalf("flat: %v", err)
	}
	_, repNoisy, err := SynthesizeTexRough(noisy, opts)
	if err != nil {
		t.Fatalf("noisy: %v", err)
	}
	if repNoisy.MeanValue <= repFlat.MeanValue+0.05 {
		t.Fatalf("expected micro-textured surface (mean=%.4f) rougher than flat (mean=%.4f)", repNoisy.MeanValue, repFlat.MeanValue)
	}
}

func TestTexRoughEdgePolishDirection(t *testing.T) {
	// Sharp vertical edge at x=16.
	src := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(80)
			if x >= 16 {
				v = 200
			}
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	baseOpts := DefaultTexRoughOptions()
	baseOpts.VarianceWeight = 0
	baseOpts.EdgePolish = 0
	baseOpts.Tileable = false
	outBase, _, err := SynthesizeTexRough(src, baseOpts)
	if err != nil {
		t.Fatalf("base: %v", err)
	}

	polishOpts := baseOpts
	polishOpts.EdgePolish = -0.4
	outPolish, _, err := SynthesizeTexRough(src, polishOpts)
	if err != nil {
		t.Fatalf("polish: %v", err)
	}

	chipOpts := baseOpts
	chipOpts.EdgePolish = 0.4
	outChip, _, err := SynthesizeTexRough(src, chipOpts)
	if err != nil {
		t.Fatalf("chip: %v", err)
	}

	// Compare pixel right on the step edge (15, 16).
	baseEdge := outBase.NRGBAAt(15, 16).R
	polishEdge := outPolish.NRGBAAt(15, 16).R
	chipEdge := outChip.NRGBAAt(15, 16).R
	if polishEdge >= baseEdge {
		t.Fatalf("negative edge-polish should smooth edge: got %d >= base %d", polishEdge, baseEdge)
	}
	if chipEdge <= baseEdge {
		t.Fatalf("positive edge-polish should roughen edge: got %d <= base %d", chipEdge, baseEdge)
	}
}

func TestTexRoughContrastGammaAndGloss(t *testing.T) {
	src := trghMakeGradientAlpha(32, 16)

	roughOpts := DefaultTexRoughOptions()
	roughOpts.Contrast = 1.4
	roughOpts.Gamma = 0.8
	roughOpts.Gloss = false
	outRough, repRough, err := SynthesizeTexRough(src, roughOpts)
	if err != nil {
		t.Fatalf("rough: %v", err)
	}

	glossOpts := roughOpts
	glossOpts.Gloss = true
	outGloss, repGloss, err := SynthesizeTexRough(src, glossOpts)
	if err != nil {
		t.Fatalf("gloss: %v", err)
	}
	if !repGloss.Gloss {
		t.Fatalf("expected Gloss=true in report")
	}

	for y := range 16 {
		for x := range 32 {
			r := outRough.NRGBAAt(x, y).R
			g := outGloss.NRGBAAt(x, y).R
			if diff := int(r) + int(g) - 255; diff < -1 || diff > 1 {
				t.Fatalf("gloss should invert roughness at (%d,%d): rough=%d gloss=%d", x, y, r, g)
			}
		}
	}
	if math.Abs((repRough.MeanValue+repGloss.MeanValue)-1.0) > 0.01 {
		t.Fatalf("expected rough+gloss means ~= 1.0, got %.4f + %.4f", repRough.MeanValue, repGloss.MeanValue)
	}
}

func TestTexRoughTileableShiftInvariance(t *testing.T) {
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u := 2.0 * math.Pi * float64(x) / float64(w)
			v := 2.0 * math.Pi * float64(y) / float64(h)
			val := 0.5 + 0.35*math.Sin(u)*math.Cos(v) + 0.15*math.Sin(3.0*u+2.0*v)
			q := mediatexpack.QuantizeU8(val)
			src.SetNRGBA(x, y, color.NRGBA{R: q, G: q, B: q, A: 255})
		}
	}

	const sx, sy = 7, 11
	shifted := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			shifted.SetNRGBA((x+sx)%w, (y+sy)%h, src.NRGBAAt(x, y))
		}
	}

	opts := DefaultTexRoughOptions()
	opts.Tileable = true
	outA, _, err := SynthesizeTexRough(src, opts)
	if err != nil {
		t.Fatalf("src: %v", err)
	}
	outB, _, err := SynthesizeTexRough(shifted, opts)
	if err != nil {
		t.Fatalf("shifted: %v", err)
	}

	for y := range h {
		for x := range w {
			a := outA.NRGBAAt(x, y)
			b := outB.NRGBAAt((x+sx)%w, (y+sy)%h)
			if a != b {
				t.Fatalf("tileable shift invariance failed at (%d,%d): got %+v want %+v", x, y, b, a)
			}
		}
	}
}

func TestTexRoughFileAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	outPath := filepath.Join(dir, "roughness.png")
	if err := mediaexr.WritePNG(inPath, trghMakeGradientAlpha(24, 24)); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := SynthesizeTexRoughFile(inPath, outPath, DefaultTexRoughOptions())
	if err != nil {
		t.Fatalf("SynthesizeTexRoughFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 24 || rep.Height != 24 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, _, err := SynthesizeTexRough(nil, DefaultTexRoughOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := SynthesizeTexRoughFile("", outPath, DefaultTexRoughOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := SynthesizeTexRoughFile(inPath, "", DefaultTexRoughOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := SynthesizeTexRoughFile(inPath, filepath.Join(dir, "out.bmp"), DefaultTexRoughOptions()); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}

	bad := []TexRoughOptions{
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Min = -0.1; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Max = 1.2; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Min = 0.9; o.Max = 0.2; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.VarianceWeight = 1.5; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.EdgePolish = -1.5; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Radius = 0; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Contrast = 0; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Gamma = -1; return o }(),
		func() TexRoughOptions { o := DefaultTexRoughOptions(); o.Contrast = math.NaN(); return o }(),
	}
	src := trghMakeGradientAlpha(8, 8)
	for i, opts := range bad {
		if _, _, err := SynthesizeTexRough(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}
}

func TestTexRoughPresetAndJPEG(t *testing.T) {
	src := trghMakeGradientAlpha(24, 24)
	for _, name := range ListTexRoughPresets() {
		pMin, pMax, pVar, ok := TexRoughPresetValues(name)
		if !ok {
			t.Fatalf("preset %s is not known", name)
		}
		_, rep, err := SynthesizeTexRough(src, TexRoughOptions{Preset: name})
		if err != nil {
			t.Fatalf("preset %s: %v", name, err)
		}
		if rep.Min != pMin || rep.Max != pMax || rep.Preset != name {
			t.Fatalf("preset %s: report %+v, want range [%v, %v]", name, rep, pMin, pMax)
		}
		if rep.MinValue < pMin-1.0/255 || rep.MaxValue > pMax+1.0/255 {
			t.Fatalf("preset %s: values [%v, %v] escape [%v, %v]", name, rep.MinValue, rep.MaxValue, pMin, pMax)
		}
		if pVar <= 0 {
			t.Fatalf("preset %s: variance weight %v", name, pVar)
		}
	}
	// An explicit bound wins over the preset's.
	_, rep, err := SynthesizeTexRough(src, TexRoughOptions{Preset: "metal", Max: 0.5, MaxSet: true})
	if err != nil || rep.Min != 0.12 || rep.Max != 0.5 {
		t.Fatalf("metal with -max 0.5: %+v, %v", rep, err)
	}
	if _, _, err := SynthesizeTexRough(src, TexRoughOptions{Preset: "glass"}); err == nil {
		t.Fatal("expected an error for an unknown preset")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatal(err)
	}
	outPath := filepath.Join(dir, "rough.jpg")
	if _, err := SynthesizeTexRoughFile(inPath, outPath, DefaultTexRoughOptions()); err != nil {
		t.Fatalf("SynthesizeTexRoughFile to JPEG: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil || !bytes.HasPrefix(data, []byte{0xFF, 0xD8}) {
		t.Fatalf("rough.jpg is not a JPEG: %v", err)
	}
}
