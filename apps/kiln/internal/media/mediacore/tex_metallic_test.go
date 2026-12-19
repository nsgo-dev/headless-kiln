package mediacore

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func tmetMakeTestAlbedo(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			var c color.NRGBA
			switch {
			case x < w/2 && y < h/2:
				// Brushed steel (high luma, low saturation)
				c = color.NRGBA{R: 185, G: 190, B: 196, A: 255}
			case x >= w/2 && y < h/2:
				// Painted red dielectric (high saturation)
				c = color.NRGBA{R: 205, G: 38, B: 32, A: 255}
			case x < w/2 && y >= h/2:
				// Warm orange-brown rust (oxidized iron)
				c = color.NRGBA{R: 165, G: 105, B: 68, A: 255}
			default:
				// Dark matte rubber (low luma, low saturation)
				c = color.NRGBA{R: 28, G: 30, B: 32, A: 255}
			}
			if x < 2 && y < 2 {
				c.A = 75
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tmetMakePanelAlbedo(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			// Painted olive-green base with a bright raised center panel to create strong edges.
			c := color.NRGBA{R: 45, G: 72, B: 42, A: 255}
			if x >= w/4 && x < 3*w/4 && y >= h/4 && y < 3*h/4 {
				c = color.NRGBA{R: 150, G: 165, B: 145, A: 255}
			}
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexMetallicLumaSatAndAlpha(t *testing.T) {
	src := tmetMakeTestAlbedo(32, 32)
	out, rep, err := SynthesizeTexMetallic(src, TexMetallicOptions{})
	if err != nil {
		t.Fatalf("SynthesizeTexMetallic luma-sat: %v", err)
	}
	if rep.Width != 32 || rep.Height != 32 || rep.Mode != "luma-sat" || !rep.Tileable || rep.Binary || rep.Invert {
		t.Fatalf("unexpected default report: %+v", rep)
	}

	steel := out.NRGBAAt(8, 8)
	paint := out.NRGBAAt(24, 8)
	rubber := out.NRGBAAt(24, 24)

	if steel.R != steel.G || steel.G != steel.B {
		t.Fatalf("expected grayscale RGBA output, got %+v", steel)
	}
	if steel.R < 240 {
		t.Fatalf("expected brushed steel to be metallic (>=240), got %d", steel.R)
	}
	if paint.R > 15 {
		t.Fatalf("expected saturated red paint to be dielectric (<=15), got %d", paint.R)
	}
	if rubber.R > 15 {
		t.Fatalf("expected dark rubber to be dielectric (<=15), got %d", rubber.R)
	}
	if out.NRGBAAt(0, 0).A != 75 || out.NRGBAAt(8, 8).A != 255 {
		t.Fatalf("expected alpha preserved, got (0,0)=%d (8,8)=%d", out.NRGBAAt(0, 0).A, out.NRGBAAt(8, 8).A)
	}
	if rep.MetallicFraction <= 0.2 || rep.MetallicFraction >= 0.4 {
		t.Fatalf("expected ~0.25 metallic fraction (steel quadrant), got %v", rep.MetallicFraction)
	}
}

func TestTexMetallicEdgeWear(t *testing.T) {
	// Flat surface should have zero edge wear.
	flat := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			flat.SetNRGBA(x, y, color.NRGBA{R: 120, G: 80, B: 60, A: 255})
		}
	}
	opts := DefaultTexMetallicOptions()
	opts.Mode = TexMetallicEdgeWear
	opts.EdgeWear = 0.8
	_, flatRep, err := SynthesizeTexMetallic(flat, opts)
	if err != nil {
		t.Fatalf("edge-wear flat: %v", err)
	}
	if flatRep.MeanMetallic != 0 || flatRep.MetallicFraction != 0 {
		t.Fatalf("expected zero metallic on flat surface, got %+v", flatRep)
	}

	// Panel with sharp edges should produce bare-metal wear along edges.
	panel := tmetMakePanelAlbedo(48, 48)
	lowOpts := DefaultTexMetallicOptions()
	lowOpts.Mode = TexMetallicEdgeWear
	lowOpts.EdgeWear = 0.25
	lowOpts.Seed = 7
	_, lowRep, err := SynthesizeTexMetallic(panel, lowOpts)
	if err != nil {
		t.Fatalf("edge-wear low: %v", err)
	}

	highOpts := lowOpts
	highOpts.EdgeWear = 0.9
	highOut, highRep, err := SynthesizeTexMetallic(panel, highOpts)
	if err != nil {
		t.Fatalf("edge-wear high: %v", err)
	}
	if highRep.MeanMetallic <= lowRep.MeanMetallic {
		t.Fatalf("expected higher edge-wear to increase MeanMetallic: low=%v high=%v", lowRep.MeanMetallic, highRep.MeanMetallic)
	}
	// Interior flat region of the panel should remain 0.
	if v := highOut.NRGBAAt(24, 24).R; v != 0 {
		t.Fatalf("expected flat panel interior to have 0 edge-wear, got %d", v)
	}

	// Different seed changes the wear pattern.
	seedOpts := highOpts
	seedOpts.Seed = 42
	seedOut, _, err := SynthesizeTexMetallic(panel, seedOpts)
	if err != nil {
		t.Fatalf("edge-wear seed 42: %v", err)
	}
	if bytes.Equal(highOut.Pix, seedOut.Pix) {
		t.Fatalf("expected different seed to alter edge-wear pattern")
	}
}

func TestTexMetallicPaintedAndRustCut(t *testing.T) {
	// Construct an image with steel on the left and muted warm rust on the right.
	// Use a high satMax so muted rust would otherwise partially pass base metal
	// or edge wear, verifying that -rust-cut suppresses warm orange/brown rust.
	w, h := 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x < w/2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 185, B: 192, A: 255})
			} else {
				// Warm muted rust (H~24 deg, S~0.40, L~0.48)
				src.SetNRGBA(x, y, color.NRGBA{R: 168, G: 122, B: 96, A: 255})
			}
		}
	}

	noRustCut := DefaultTexMetallicOptions()
	noRustCut.Mode = TexMetallicPainted
	noRustCut.SatMax = 0.6
	noRustCut.RustCut = 0.0
	outNoCut, _, err := SynthesizeTexMetallic(src, noRustCut)
	if err != nil {
		t.Fatalf("painted no rust-cut: %v", err)
	}

	withRustCut := noRustCut
	withRustCut.RustCut = 1.0
	outCut, _, err := SynthesizeTexMetallic(src, withRustCut)
	if err != nil {
		t.Fatalf("painted with rust-cut: %v", err)
	}

	rustNoCut := outNoCut.NRGBAAt(24, 16).R
	rustWithCut := outCut.NRGBAAt(24, 16).R
	steelWithCut := outCut.NRGBAAt(8, 16).R

	if rustNoCut < 200 {
		t.Fatalf("expected rust pixel to be metallic when rustCut=0 & satMax=0.6, got %d", rustNoCut)
	}
	if rustWithCut > 15 {
		t.Fatalf("expected rust pixel suppressed to dielectric when rustCut=1, got %d", rustWithCut)
	}
	if steelWithCut < 240 {
		t.Fatalf("expected cool steel unaffected by rust-cut, got %d", steelWithCut)
	}
}

func TestTexMetallicThresholdInvertAndBinary(t *testing.T) {
	w, h := 32, 8
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			u := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			src.SetNRGBA(x, y, color.NRGBA{R: u, G: u, B: u, A: 255})
		}
	}

	opts := DefaultTexMetallicOptions()
	opts.Mode = TexMetallicThreshold
	opts.Threshold = 0.5
	opts.Softness = 0.1
	out, rep, err := SynthesizeTexMetallic(src, opts)
	if err != nil {
		t.Fatalf("threshold: %v", err)
	}
	if out.NRGBAAt(0, 0).R != 0 || out.NRGBAAt(w-1, 0).R != 255 {
		t.Fatalf("expected dark end 0 and bright end 255, got %d and %d", out.NRGBAAt(0, 0).R, out.NRGBAAt(w-1, 0).R)
	}
	if rep.MetallicFraction < 0.4 || rep.MetallicFraction > 0.6 {
		t.Fatalf("expected ~0.5 metallic fraction on linear ramp, got %v", rep.MetallicFraction)
	}

	// Invert flips bright and dark.
	invOpts := opts
	invOpts.Invert = true
	invOut, invRep, err := SynthesizeTexMetallic(src, invOpts)
	if err != nil {
		t.Fatalf("threshold invert: %v", err)
	}
	if !invRep.Invert || invOut.NRGBAAt(0, 0).R != 255 || invOut.NRGBAAt(w-1, 0).R != 0 {
		t.Fatalf("expected inverted ramp endpoints 255/0, got %d/%d", invOut.NRGBAAt(0, 0).R, invOut.NRGBAAt(w-1, 0).R)
	}

	// Binary snaps every pixel strictly to 0 or 255.
	binOpts := opts
	binOpts.Binary = true
	binOut, binRep, err := SynthesizeTexMetallic(src, binOpts)
	if err != nil {
		t.Fatalf("threshold binary: %v", err)
	}
	if !binRep.Binary {
		t.Fatalf("expected Binary=true in report")
	}
	for y := range h {
		for x := range w {
			v := binOut.NRGBAAt(x, y).R
			if v != 0 && v != 255 {
				t.Fatalf("binary mode produced mid-value %d at (%d,%d)", v, x, y)
			}
		}
	}
}

func TestTexMetallicDeterminism(t *testing.T) {
	src := tmetMakePanelAlbedo(40, 40)
	opts := DefaultTexMetallicOptions()
	opts.Mode = TexMetallicPainted
	opts.Seed = 123

	out1, rep1, err := SynthesizeTexMetallic(src, opts)
	if err != nil {
		t.Fatalf("pass 1: %v", err)
	}
	out2, rep2, err := SynthesizeTexMetallic(src, opts)
	if err != nil {
		t.Fatalf("pass 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected bit-exact deterministic output")
	}
}

func TestTexMetallicValidationAndFileIO(t *testing.T) {
	if _, _, err := SynthesizeTexMetallic(nil, DefaultTexMetallicOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := ParseTexMetallicMode("invalid"); err == nil {
		t.Fatalf("expected error for invalid mode")
	}
	if len(TexMetallicModes()) != 4 {
		t.Fatalf("expected 4 modes, got %d", len(TexMetallicModes()))
	}

	src := tmetMakeTestAlbedo(16, 16)
	badOpts := []TexMetallicOptions{
		{Mode: "bogus"},
		{Threshold: -0.1, ThresholdSet: true},
		{Threshold: 1.1, ThresholdSet: true},
		{Softness: -0.1, SoftnessSet: true},
		{Softness: 1.5, SoftnessSet: true},
		{LumaMin: -0.1, LumaMinSet: true},
		{LumaMin: 1.2, LumaMinSet: true},
		{SatMax: -0.1, SatMaxSet: true},
		{SatMax: 1.2, SatMaxSet: true},
		{EdgeWear: -0.1, EdgeWearSet: true},
		{EdgeWear: 1.2, EdgeWearSet: true},
		{RustCut: -0.1, RustCutSet: true},
		{RustCut: 1.2, RustCutSet: true},
		{Scale: 0, ScaleSet: true},
		{Scale: -1, ScaleSet: true},
		{Scale: math.NaN(), ScaleSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := SynthesizeTexMetallic(src, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "albedo.png")
	f, err := os.Create(inPath)
	if err != nil {
		t.Fatalf("create input: %v", err)
	}
	if err := png.Encode(f, src); err != nil {
		t.Fatalf("encode input: %v", err)
	}
	_ = f.Close()

	if _, err := SynthesizeTexMetallicFile("", filepath.Join(dir, "m.png"), DefaultTexMetallicOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := SynthesizeTexMetallicFile(inPath, "", DefaultTexMetallicOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := SynthesizeTexMetallicFile(inPath, filepath.Join(dir, "m.bmp"), DefaultTexMetallicOptions()); err == nil {
		t.Fatalf("expected error for unsupported extension")
	}

	for _, ext := range []string{".png", ".jpg"} {
		outPath := filepath.Join(dir, "metallic"+ext)
		rep, err := SynthesizeTexMetallicFile(inPath, outPath, DefaultTexMetallicOptions())
		if err != nil {
			t.Fatalf("SynthesizeTexMetallicFile(%s): %v", ext, err)
		}
		if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
			t.Fatalf("unexpected file report: %+v", rep)
		}
		if _, err := os.Stat(outPath); err != nil {
			t.Fatalf("output file %s missing: %v", outPath, err)
		}
	}
}
