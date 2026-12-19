package mediatrimsheet

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tgrmpGrayRamp(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(float64(x) * 255.0 / float64(w-1)))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func TestTexGradientMapCustomStopsAndShorthand(t *testing.T) {
	// Width 256 -> x=0 is 0, x=128 is 128/255 (~0.50196), x=255 is 1.0.
	// Use width 255 -> x=0 is 0, x=127 is 127/254=0.5 (exact 128? Wait: 127*255/254=127.5).
	// Use explicit pixel values 0, 128 (approx 0.5) and exact 0/255, plus 0.5 via 256-pixel ramp.
	// Wait: with 3-pixel ramp [0, 128, 255] or 256-pixel ramp, 128/255 = 0.50196 -> within 1 LSB of red.
	// Let's test both an exact 0..255 horizontal ramp and verify endpoints + midpoint!
	src := tgrmpGrayRamp(256, 8)
	// Also set x=127 to exact 128? No, x=128 is 128/255 = 0.50196078 -> at stop 0.5:#ff0000, u = 0.00392 -> (255, 1, 1).
	// Wait: with stop 0.5, 127/255 = 0.49804 -> (254, 0, 0). Let's check within <= 1 channel unit,
	// AND test exact stop at 0, 127/255, 1 with 0:#000000,0.5:#ff0000,1:#ffffff.
	opts := DefaultTexGradientMapOptions()
	opts.Stops = "0:#000000,0.5:#ff0000,1:#ffffff"

	out, report, err := TexGradientMap(src, opts)
	if err != nil {
		t.Fatalf("TexGradientMap: %v", err)
	}
	if report.Width != 256 || report.Height != 8 || report.StopCount != 3 ||
		report.Preset != TexGradientMapPresetCustom || report.Interp != TexGradientMapInterpLinear ||
		report.Source != TexGradientMapSourceLuma || report.Mix != 1 || report.Invert {
		t.Fatalf("unexpected report: %+v", report)
	}

	left := out.NRGBAAt(0, 0)
	if left != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("left pixel = %+v, want black (0,0,0,255)", left)
	}
	mid := out.NRGBAAt(128, 0)
	if mid.R != 255 || mid.G > 2 || mid.B > 2 || mid.A != 255 {
		t.Fatalf("middle pixel = %+v, want pure red (~255,0,0,255)", mid)
	}
	right := out.NRGBAAt(255, 0)
	if right != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("right pixel = %+v, want white (255,255,255,255)", right)
	}

	// Evenly spaced shorthand must produce byte-identical output.
	shortOpts := DefaultTexGradientMapOptions()
	shortOpts.Stops = "#000000,#ff0000,#ffffff"
	outShort, shortReport, err := TexGradientMap(src, shortOpts)
	if err != nil {
		t.Fatalf("TexGradientMap shorthand: %v", err)
	}
	if !bytes.Equal(out.Pix, outShort.Pix) || report != shortReport {
		t.Fatalf("shorthand output diverged from explicit stops")
	}
}

func TestTexGradientMapConstantAndSmoothInterp(t *testing.T) {
	src := tgrmpGrayRamp(64, 4)

	constOpts := DefaultTexGradientMapOptions()
	constOpts.Stops = "0:#000000,0.5:#ff0000,1:#ffffff"
	constOpts.Interp = TexGradientMapInterpConstant

	outConst, report, err := TexGradientMap(src, constOpts)
	if err != nil {
		t.Fatalf("constant interp: %v", err)
	}
	if report.Interp != TexGradientMapInterpConstant {
		t.Fatalf("expected constant interp in report, got %q", report.Interp)
	}

	black := color.NRGBA{R: 0, G: 0, B: 0, A: 255}
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	white := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	seenBlack, seenRed, seenWhite := 0, 0, 0
	for x := range 64 {
		p := outConst.NRGBAAt(x, 0)
		switch p {
		case black:
			seenBlack++
		case red:
			seenRed++
		case white:
			seenWhite++
		default:
			t.Fatalf("constant interp produced non-band color %+v at x=%d", p, x)
		}
	}
	if seenBlack == 0 || seenRed == 0 || seenWhite == 0 {
		t.Fatalf("expected all 3 stepped bands, counts=(%d,%d,%d)", seenBlack, seenRed, seenWhite)
	}

	// Smoothstep differs from linear at quarter points (u=0.25 -> smooth=0.15625 vs linear=0.25).
	linOpts := DefaultTexGradientMapOptions()
	linOpts.Stops = "0:#000000,1:#ffffff"
	linOpts.Interp = TexGradientMapInterpLinear
	outLin, _, err := TexGradientMap(src, linOpts)
	if err != nil {
		t.Fatalf("linear interp: %v", err)
	}

	smoothOpts := linOpts
	smoothOpts.Interp = TexGradientMapInterpSmooth
	outSmooth, _, err := TexGradientMap(src, smoothOpts)
	if err != nil {
		t.Fatalf("smooth interp: %v", err)
	}
	if outSmooth.NRGBAAt(16, 0).R >= outLin.NRGBAAt(16, 0).R {
		t.Fatalf("expected smoothstep darker than linear at 25%%: smooth=%d linear=%d",
			outSmooth.NRGBAAt(16, 0).R, outLin.NRGBAAt(16, 0).R)
	}
	if outSmooth.NRGBAAt(48, 0).R <= outLin.NRGBAAt(48, 0).R {
		t.Fatalf("expected smoothstep brighter than linear at 75%%: smooth=%d linear=%d",
			outSmooth.NRGBAAt(48, 0).R, outLin.NRGBAAt(48, 0).R)
	}
}

func TestTexGradientMapInvertMixLinearAndAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 42})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 137})
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 200})

	// Invert reverses endpoints and preserves alpha untouched.
	invOpts := DefaultTexGradientMapOptions()
	invOpts.Stops = "0:#000000,1:#00ff00"
	invOpts.Invert = true
	outInv, repInv, err := TexGradientMap(src, invOpts)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if !repInv.Invert {
		t.Fatalf("expected report.Invert=true")
	}
	if got := outInv.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 42}) {
		t.Fatalf("inverted left = %+v, want green with alpha 42", got)
	}
	if got := outInv.NRGBAAt(2, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 200}) {
		t.Fatalf("inverted right = %+v, want black with alpha 200", got)
	}
	if got := outInv.NRGBAAt(1, 0).A; got != 137 {
		t.Fatalf("alpha not preserved: got %d, want 137", got)
	}

	// Mix=0.5 blends halfway with original RGB.
	mixOpts := DefaultTexGradientMapOptions()
	mixOpts.Stops = "0:#ff0000,1:#ff0000"
	mixOpts.Mix = 0.5
	outMix, repMix, err := TexGradientMap(src, mixOpts)
	if err != nil {
		t.Fatalf("mix=0.5: %v", err)
	}
	if repMix.Mix != 0.5 {
		t.Fatalf("report.Mix = %v, want 0.5", repMix.Mix)
	}
	// Original (0,0,0) mixed 50% with (255,0,0) -> (128,0,0).
	if got := outMix.NRGBAAt(0, 0); got.R < 127 || got.R > 128 || got.G != 0 || got.B != 0 || got.A != 42 {
		t.Fatalf("mix=0.5 pixel 0 = %+v, want ~(128,0,0,42)", got)
	}

	// LinearLight=true makes sRGB midpoint between black and white brighter (~188) than sRGB lerp (~128).
	linOpts := DefaultTexGradientMapOptions()
	linOpts.Stops = "0:#000000,1:#ffffff"
	linOpts.LinearLight = true
	outLin, _, err := TexGradientMap(src, linOpts)
	if err != nil {
		t.Fatalf("linear light: %v", err)
	}
	if got := outLin.NRGBAAt(1, 0).R; got < 180 || got > 195 {
		t.Fatalf("linear-light midpoint R = %d, want ~188", got)
	}
}

func TestTexGradientMapPresets(t *testing.T) {
	src := tgrmpGrayRamp(64, 8)
	presets := []string{
		TexGradientMapPresetFire,
		TexGradientMapPresetIce,
		TexGradientMapPresetThermal,
		TexGradientMapPresetTerrain,
		TexGradientMapPresetGold,
		TexGradientMapPresetToxic,
		TexGradientMapPresetSunset,
	}
	for _, p := range presets {
		opts := DefaultTexGradientMapOptions()
		opts.Preset = p
		out, rep, err := TexGradientMap(src, opts)
		if err != nil {
			t.Fatalf("preset %q failed: %v", p, err)
		}
		if rep.Preset != p || rep.StopCount < 4 {
			t.Fatalf("preset %q unexpected report: %+v", p, rep)
		}
		if out.NRGBAAt(0, 0) == out.NRGBAAt(63, 0) {
			t.Fatalf("preset %q produced flat ramp", p)
		}
	}
}

func TestTexGradientMapSourceChannelsAndDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 0})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 255, A: 255})

	opts := DefaultTexGradientMapOptions()
	opts.Stops = "0:#000000,1:#ffffff"
	opts.Source = TexGradientMapSourceR
	outR, _, err := TexGradientMap(src, opts)
	if err != nil {
		t.Fatalf("source r: %v", err)
	}
	if outR.NRGBAAt(0, 0).R != 255 || outR.NRGBAAt(1, 0).R != 0 {
		t.Fatalf("source r mismatch: %+v, %+v", outR.NRGBAAt(0, 0), outR.NRGBAAt(1, 0))
	}

	opts.Source = TexGradientMapSourceA
	outA, _, err := TexGradientMap(src, opts)
	if err != nil {
		t.Fatalf("source a: %v", err)
	}
	if outA.NRGBAAt(0, 0).R != 0 || outA.NRGBAAt(1, 0).R != 255 {
		t.Fatalf("source a mismatch: %+v, %+v", outA.NRGBAAt(0, 0), outA.NRGBAAt(1, 0))
	}

	// Determinism check.
	optsDet := DefaultTexGradientMapOptions()
	optsDet.Preset = TexGradientMapPresetTerrain
	optsDet.Interp = TexGradientMapInterpSmooth
	ramp := tgrmpGrayRamp(32, 16)
	a, repA, err := TexGradientMap(ramp, optsDet)
	if err != nil {
		t.Fatalf("determinism run 1: %v", err)
	}
	b, repB, err := TexGradientMap(ramp, optsDet)
	if err != nil {
		t.Fatalf("determinism run 2: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("TexGradientMap is not deterministic")
	}
}

func TestTexGradientMapFileRoundTripAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	outPath := filepath.Join(dir, "terrain.png")
	if err := mediaexr.WritePNG(inPath, tgrmpGrayRamp(32, 16)); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexGradientMapOptions()
	opts.Preset = TexGradientMapPresetTerrain
	rep, err := TexGradientMapFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexGradientMapFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 16 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	// Error cases.
	if _, _, err := TexGradientMap(nil, opts); err == nil {
		t.Fatalf("expected error on nil image")
	}
	if _, _, err := TexGradientMap(image.NewNRGBA(image.Rect(0, 0, 0, 0)), opts); err == nil {
		t.Fatalf("expected error on empty image")
	}

	badCases := []TexGradientMapOptions{
		DefaultTexGradientMapOptions(), // custom with no stops
		{Preset: "bogus", Mix: 1},
		{Preset: "custom", Stops: "#000000", Mix: 1},
		{Preset: "custom", Stops: "0:#000000,#ffffff", Mix: 1},
		{Preset: "custom", Stops: "1.5:#000000,1:#ffffff", Mix: 1},
		{Preset: "custom", Stops: "0:#zzzzzz,1:#ffffff", Mix: 1},
		{Preset: "fire", Interp: "cubic", Mix: 1},
		{Preset: "fire", Source: "hsv", Mix: 1},
		{Preset: "fire", Mix: -0.1},
		{Preset: "fire", Mix: 1.1},
		{Preset: "fire", Mix: math.NaN()},
	}
	src := tgrmpGrayRamp(8, 8)
	for i, bc := range badCases {
		if _, _, err := TexGradientMap(src, bc); err == nil {
			t.Fatalf("bad case %d (%+v): expected error, got nil", i, bc)
		}
	}

	if _, err := TexGradientMapFile(inPath, filepath.Join(dir, "out.jpg"), opts); err == nil {
		t.Fatalf("expected error on non-png output")
	}
	if _, err := TexGradientMapFile(filepath.Join(dir, "missing.png"), outPath, opts); err == nil {
		t.Fatalf("expected error on missing input")
	}
}
