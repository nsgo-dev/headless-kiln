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

func tcgdMakeTestImage() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(32 + x*28),
				G: uint8(48 + y*24),
				B: uint8(200 - x*18),
				A: uint8(60 + (x+y)*12),
			})
		}
	}
	return img
}

func tcgdSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexColorGradeIdentity(t *testing.T) {
	src := tcgdMakeTestImage()
	out, rep, err := TexColorGrade(src, DefaultTexColorGradeOptions())
	if err != nil {
		t.Fatalf("identity TexColorGrade: %v", err)
	}
	if rep.Width != 8 || rep.Height != 8 || rep.Preset != TexColorGradePresetNone {
		t.Fatalf("unexpected report header: %+v", rep)
	}
	if !bytes.Equal(src.Pix, out.Pix) {
		t.Fatalf("identity defaults modified pixels")
	}
	if math.Abs(rep.MeanLumaBefore-rep.MeanLumaAfter) > 1e-12 {
		t.Fatalf("identity luma changed: %.6f -> %.6f", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}
	if math.Abs(rep.MeanSatBefore-rep.MeanSatAfter) > 1e-12 {
		t.Fatalf("identity sat changed: %.6f -> %.6f", rep.MeanSatBefore, rep.MeanSatAfter)
	}
}

func TestTexColorGradeExposure(t *testing.T) {
	src := tcgdSolidImage(4, 4, color.NRGBA{R: 120, G: 110, B: 100, A: 200})

	upOpts := DefaultTexColorGradeOptions()
	upOpts.Exposure = 1.0
	upImg, upRep, err := TexColorGrade(src, upOpts)
	if err != nil {
		t.Fatalf("exposure +1: %v", err)
	}
	if upRep.MeanLumaAfter <= upRep.MeanLumaBefore {
		t.Fatalf("exposure +1 did not brighten: %.4f -> %.4f", upRep.MeanLumaBefore, upRep.MeanLumaAfter)
	}
	if upImg.NRGBAAt(0, 0).A != 200 {
		t.Fatalf("alpha not preserved: got %d, want 200", upImg.NRGBAAt(0, 0).A)
	}

	downOpts := DefaultTexColorGradeOptions()
	downOpts.Exposure = -1.0
	_, downRep, err := TexColorGrade(src, downOpts)
	if err != nil {
		t.Fatalf("exposure -1: %v", err)
	}
	if downRep.MeanLumaAfter >= downRep.MeanLumaBefore {
		t.Fatalf("exposure -1 did not darken: %.4f -> %.4f", downRep.MeanLumaBefore, downRep.MeanLumaAfter)
	}
}

func TestTexColorGradeTemperatureAndTint(t *testing.T) {
	src := tcgdSolidImage(4, 4, color.NRGBA{R: 140, G: 140, B: 140, A: 255})

	warmOpts := DefaultTexColorGradeOptions()
	warmOpts.Temperature = 0.5
	warmImg, _, err := TexColorGrade(src, warmOpts)
	if err != nil {
		t.Fatalf("warm temp: %v", err)
	}
	wp := warmImg.NRGBAAt(0, 0)
	if wp.R <= wp.B {
		t.Fatalf("temperature +0.5 should boost R over B, got %+v", wp)
	}

	coolOpts := DefaultTexColorGradeOptions()
	coolOpts.Temperature = -0.5
	coolImg, _, err := TexColorGrade(src, coolOpts)
	if err != nil {
		t.Fatalf("cool temp: %v", err)
	}
	cp := coolImg.NRGBAAt(0, 0)
	if cp.B <= cp.R {
		t.Fatalf("temperature -0.5 should boost B over R, got %+v", cp)
	}

	magentaOpts := DefaultTexColorGradeOptions()
	magentaOpts.Tint = 0.5
	magentaImg, _, err := TexColorGrade(src, magentaOpts)
	if err != nil {
		t.Fatalf("magenta tint: %v", err)
	}
	mp := magentaImg.NRGBAAt(0, 0)
	if mp.R <= mp.G || mp.B <= mp.G {
		t.Fatalf("tint +0.5 should boost R and B over G, got %+v", mp)
	}

	greenOpts := DefaultTexColorGradeOptions()
	greenOpts.Tint = -0.5
	greenImg, _, err := TexColorGrade(src, greenOpts)
	if err != nil {
		t.Fatalf("green tint: %v", err)
	}
	gp := greenImg.NRGBAAt(0, 0)
	if gp.G <= gp.R || gp.G <= gp.B {
		t.Fatalf("tint -0.5 should boost G over R and B, got %+v", gp)
	}
}

func TestTexColorGradeSaturationAndVibrance(t *testing.T) {
	src := tcgdMakeTestImage()

	satOpts := DefaultTexColorGradeOptions()
	satOpts.Saturation = 0
	grayImg, grayRep, err := TexColorGrade(src, satOpts)
	if err != nil {
		t.Fatalf("saturation 0: %v", err)
	}
	for y := range 8 {
		for x := range 8 {
			p := grayImg.NRGBAAt(x, y)
			if p.R != p.G || p.G != p.B {
				t.Fatalf("pixel (%d,%d) not grayscale: %+v", x, y, p)
			}
			if p.A != src.NRGBAAt(x, y).A {
				t.Fatalf("pixel (%d,%d) alpha mismatch: got %d, want %d", x, y, p.A, src.NRGBAAt(x, y).A)
			}
		}
	}
	if grayRep.MeanSatAfter != 0 {
		t.Fatalf("saturation 0 MeanSatAfter = %v, want 0", grayRep.MeanSatAfter)
	}

	// Vibrance +0.8 should increase saturation of a muted color more than an already-vivid color.
	muted := tcgdSolidImage(4, 4, color.NRGBA{R: 150, G: 120, B: 120, A: 255})
	vivid := tcgdSolidImage(4, 4, color.NRGBA{R: 235, G: 45, B: 45, A: 255})

	vibOpts := DefaultTexColorGradeOptions()
	vibOpts.Vibrance = 0.8

	_, mutedRep, err := TexColorGrade(muted, vibOpts)
	if err != nil {
		t.Fatalf("vibrance muted: %v", err)
	}
	_, vividRep, err := TexColorGrade(vivid, vibOpts)
	if err != nil {
		t.Fatalf("vibrance vivid: %v", err)
	}
	mutedDelta := mutedRep.MeanSatAfter - mutedRep.MeanSatBefore
	vividDelta := vividRep.MeanSatAfter - vividRep.MeanSatBefore
	if mutedDelta <= 0 {
		t.Fatalf("vibrance +0.8 did not increase muted saturation: %.4f -> %.4f", mutedRep.MeanSatBefore, mutedRep.MeanSatAfter)
	}
	if mutedDelta <= vividDelta {
		t.Fatalf("vibrance +0.8 should boost muted (delta=%.4f) more than vivid (delta=%.4f)", mutedDelta, vividDelta)
	}
}

func TestTexColorGradePresetsAndAlpha(t *testing.T) {
	src := tcgdMakeTestImage()
	presets := []string{
		TexColorGradePresetCinematic,
		TexColorGradePresetWarm,
		TexColorGradePresetCold,
		TexColorGradePresetNoir,
		TexColorGradePresetVintage,
		TexColorGradePresetCyberpunk,
	}

	for _, preset := range presets {
		opts := DefaultTexColorGradeOptions()
		opts.Preset = preset
		out, rep, err := TexColorGrade(src, opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", preset, err)
		}
		if rep.Preset != preset {
			t.Fatalf("preset %q report.Preset = %q", preset, rep.Preset)
		}
		if bytes.Equal(src.Pix, out.Pix) {
			t.Fatalf("preset %q had no effect on test image", preset)
		}
		for y := range 8 {
			for x := range 8 {
				if out.NRGBAAt(x, y).A != src.NRGBAAt(x, y).A {
					t.Fatalf("preset %q modified alpha at (%d,%d)", preset, x, y)
				}
			}
		}
		if preset == TexColorGradePresetNoir && rep.MeanSatAfter != 0 {
			t.Fatalf("noir preset MeanSatAfter = %v, want 0", rep.MeanSatAfter)
		}
	}

	// Preset options helper + explicit override back to identity saturation=1.0 on noir.
	noirOpts, err := TexColorGradePresetOptions(TexColorGradePresetNoir)
	if err != nil {
		t.Fatalf("TexColorGradePresetOptions(noir): %v", err)
	}
	noirOpts.Saturation = 1.0
	_, overrideRep, err := TexColorGrade(src, noirOpts)
	if err != nil {
		t.Fatalf("noir with saturation override: %v", err)
	}
	if overrideRep.MeanSatAfter <= 0 {
		t.Fatalf("expected non-zero saturation when overriding noir with saturation=1.0, got %v", overrideRep.MeanSatAfter)
	}
}

func TestTexColorGradeDeterminismAndFileRoundTrip(t *testing.T) {
	src := tcgdMakeTestImage()
	opts := DefaultTexColorGradeOptions()
	opts.Preset = TexColorGradePresetCinematic
	opts.Exposure = 0.25

	out1, rep1, err := TexColorGrade(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := TexColorGrade(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("TexColorGrade is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}
	fileRep, err := TexColorGradeFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexColorGradeFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 8 || fileRep.Height != 8 {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output png: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	if !bytes.Equal(InternalToNRGBA(decoded).Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory TexColorGrade")
	}
}

func TestTexColorGradeInvalidOptions(t *testing.T) {
	src := tcgdSolidImage(4, 4, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	if _, _, err := TexColorGrade(nil, DefaultTexColorGradeOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexColorGrade(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexColorGradeOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		mod  func(*TexColorGradeOptions)
	}{
		{"unknown preset", func(o *TexColorGradeOptions) { o.Preset = "sepia-magic" }},
		{"gamma zero", func(o *TexColorGradeOptions) { o.Gamma = [3]float64{0, 1, 1} }},
		{"gamma negative", func(o *TexColorGradeOptions) { o.Gamma = [3]float64{1, -0.5, 1} }},
		{"gain negative", func(o *TexColorGradeOptions) { o.Gain = [3]float64{1, 1, -0.1} }},
		{"lift out of range", func(o *TexColorGradeOptions) { o.Lift = [3]float64{1.5, 0, 0} }},
		{"exposure too high", func(o *TexColorGradeOptions) { o.Exposure = 6 }},
		{"exposure too low", func(o *TexColorGradeOptions) { o.Exposure = -6 }},
		{"temperature out of range", func(o *TexColorGradeOptions) { o.Temperature = 1.2 }},
		{"tint out of range", func(o *TexColorGradeOptions) { o.Tint = -1.2 }},
		{"contrast negative", func(o *TexColorGradeOptions) { o.Contrast = -0.1 }},
		{"contrast too high", func(o *TexColorGradeOptions) { o.Contrast = 4.5 }},
		{"saturation negative", func(o *TexColorGradeOptions) { o.Saturation = -0.1 }},
		{"saturation too high", func(o *TexColorGradeOptions) { o.Saturation = 4.5 }},
		{"vibrance out of range", func(o *TexColorGradeOptions) { o.Vibrance = 1.5 }},
		{"exposure NaN", func(o *TexColorGradeOptions) { o.Exposure = math.NaN() }},
	}

	for _, tc := range badCases {
		opts := DefaultTexColorGradeOptions()
		tc.mod(&opts)
		if _, _, err := TexColorGrade(src, opts); err == nil {
			t.Errorf("case %q: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := TexColorGradeFile(inPath, filepath.Join(dir, "out.bmp"), DefaultTexColorGradeOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}
	if _, err := TexColorGradeFile(filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.png"), DefaultTexColorGradeOptions()); err == nil {
		t.Fatalf("expected error for missing input")
	}
}
