package mediatexwear

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexVignetteDefaultCircleAlpha(t *testing.T) {
	const w, h = 33, 33
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 110, B: 60, A: 240})
		}
	}

	out, rep, err := VignetteTex(src, TexVignetteOptions{})
	if err != nil {
		t.Fatalf("VignetteTex default: %v", err)
	}
	if rep.Width != w || rep.Height != h ||
		rep.Shape != TexVignetteShapeCircle ||
		rep.Mode != TexVignetteModeAlpha ||
		rep.Radius != tvigDefaultRadius ||
		rep.Softness != tvigDefaultSoftness ||
		rep.Strength != tvigDefaultStrength ||
		rep.Power != tvigDefaultPower ||
		rep.Roundness != tvigDefaultRoundness ||
		rep.CenterX != tvigDefaultCenterX ||
		rep.CenterY != tvigDefaultCenterY ||
		rep.Invert ||
		rep.Color != "" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.MaxBorderAlpha != 0 {
		t.Fatalf("MaxBorderAlpha = %d, want 0", rep.MaxBorderAlpha)
	}
	if rep.MeanFalloff <= 0 || rep.MeanFalloff >= 1 {
		t.Fatalf("MeanFalloff = %v, want in (0, 1)", rep.MeanFalloff)
	}

	// Center pixel must be completely untouched.
	center := out.NRGBAAt(w/2, h/2)
	if center != (color.NRGBA{R: 180, G: 110, B: 60, A: 240}) {
		t.Fatalf("center pixel = %+v, want (180,110,60,240)", center)
	}

	// All border pixels must have zero alpha while preserving RGB.
	for x := range w {
		for _, y := range []int{0, h - 1} {
			p := out.NRGBAAt(x, y)
			if p.R != 180 || p.G != 110 || p.B != 60 || p.A != 0 {
				t.Fatalf("border (%d,%d) = %+v, want (180,110,60,0)", x, y, p)
			}
		}
	}
	for y := range h {
		for _, x := range []int{0, w - 1} {
			p := out.NRGBAAt(x, y)
			if p.R != 180 || p.G != 110 || p.B != 60 || p.A != 0 {
				t.Fatalf("border (%d,%d) = %+v, want (180,110,60,0)", x, y, p)
			}
		}
	}

	// Alpha must decrease monotonically from center to right edge.
	prevA := out.NRGBAAt(w/2, h/2).A
	for x := w/2 + 1; x < w; x++ {
		curA := out.NRGBAAt(x, h/2).A
		if curA > prevA {
			t.Fatalf("non-monotonic alpha at x=%d: %d > %d", x, curA, prevA)
		}
		prevA = curA
	}
}

func TestTexVignetteShapes(t *testing.T) {
	const w, h = 33, 33
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}

	optsCircle := DefaultTexVignetteOptions()
	optsCircle.Shape = TexVignetteShapeCircle
	outCircle, repCircle, err := VignetteTex(src, optsCircle)
	if err != nil {
		t.Fatalf("circle: %v", err)
	}

	optsBox := DefaultTexVignetteOptions()
	optsBox.Shape = TexVignetteShapeBox
	outBox, repBox, err := VignetteTex(src, optsBox)
	if err != nil {
		t.Fatalf("box: %v", err)
	}

	optsSuper := DefaultTexVignetteOptions()
	optsSuper.Shape = TexVignetteShapeSuperellipse
	optsSuper.Roundness = 4.0
	outSuper, repSuper, err := VignetteTex(src, optsSuper)
	if err != nil {
		t.Fatalf("superellipse: %v", err)
	}

	if repCircle.MaxBorderAlpha != 0 || repBox.MaxBorderAlpha != 0 || repSuper.MaxBorderAlpha != 0 {
		t.Fatalf("expected zero border alpha across all shapes: circle=%d box=%d super=%d",
			repCircle.MaxBorderAlpha, repBox.MaxBorderAlpha, repSuper.MaxBorderAlpha)
	}

	// Box shape keeps diagonal interior pixels more opaque than superellipse,
	// which in turn keeps them more opaque than circle.
	// Pick diagonal point (6, 6): u=6/32=0.1875, |dx|=|dy|=0.625.
	// Box d=0.625 <= 0.65 (A=255), superellipse(4) d=0.625*2^(1/4)≈0.743 (mid fade),
	// circle d=0.625*sqrt(2)≈0.884 (stronger fade).
	aBox := outBox.NRGBAAt(6, 6).A
	aSuper := outSuper.NRGBAAt(6, 6).A
	aCircle := outCircle.NRGBAAt(6, 6).A
	if !(aBox > aSuper && aSuper > aCircle) {
		t.Fatalf("expected diagonal alpha ordering box(%d) > superellipse(%d) > circle(%d)",
			aBox, aSuper, aCircle)
	}

	// Superellipse with roundness=2.0 must match circle identically.
	optsSuper2 := DefaultTexVignetteOptions()
	optsSuper2.Shape = TexVignetteShapeSuperellipse
	optsSuper2.Roundness = 2.0
	outSuper2, _, err := VignetteTex(src, optsSuper2)
	if err != nil {
		t.Fatalf("superellipse p=2: %v", err)
	}
	for i := range outCircle.Pix {
		diff := int(outCircle.Pix[i]) - int(outSuper2.Pix[i])
		if diff < -1 || diff > 1 {
			t.Fatalf("superellipse p=2 diverged from circle at byte %d: %d vs %d", i, outSuper2.Pix[i], outCircle.Pix[i])
		}
	}
}

func TestTexVignetteModesDarkenAndColor(t *testing.T) {
	const w, h = 17, 17
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 180})
		}
	}

	// Darken mode at strength=1.0: center untouched, border darkens to black, alpha preserved.
	optsDark := DefaultTexVignetteOptions()
	optsDark.Mode = TexVignetteModeDarken
	outDark, repDark, err := VignetteTex(src, optsDark)
	if err != nil {
		t.Fatalf("darken: %v", err)
	}
	if repDark.MaxBorderAlpha != 180 {
		t.Fatalf("darken MaxBorderAlpha = %d, want 180", repDark.MaxBorderAlpha)
	}
	if got := outDark.NRGBAAt(w/2, h/2); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 180}) {
		t.Fatalf("darken center = %+v, want (200,100,50,180)", got)
	}
	if got := outDark.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 180}) {
		t.Fatalf("darken corner = %+v, want (0,0,0,180)", got)
	}

	// Color mode blending toward #3366cc at strength=1.0 (tested via short hex #36c).
	optsColor := DefaultTexVignetteOptions()
	optsColor.Mode = TexVignetteModeColor
	optsColor.Color = "#36C"
	outColor, repColor, err := VignetteTex(src, optsColor)
	if err != nil {
		t.Fatalf("color: %v", err)
	}
	if repColor.Color != "#3366cc" || repColor.MaxBorderAlpha != 180 {
		t.Fatalf("unexpected color report: %+v", repColor)
	}
	if got := outColor.NRGBAAt(w/2, h/2); got != (color.NRGBA{R: 200, G: 100, B: 50, A: 180}) {
		t.Fatalf("color center = %+v, want (200,100,50,180)", got)
	}
	if got := outColor.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x33, G: 0x66, B: 0xcc, A: 180}) {
		t.Fatalf("color corner = %+v, want (51,102,204,180)", got)
	}

	// Partial strength=0.5 blends halfway at the border.
	optsHalf := DefaultTexVignetteOptions()
	optsHalf.Mode = TexVignetteModeDarken
	optsHalf.Strength = 0.5
	outHalf, _, err := VignetteTex(src, optsHalf)
	if err != nil {
		t.Fatalf("darken half: %v", err)
	}
	if got := outHalf.NRGBAAt(0, 0); got != (color.NRGBA{R: 100, G: 50, B: 25, A: 180}) {
		t.Fatalf("darken half corner = %+v, want (100,50,25,180)", got)
	}
}

func TestTexVignetteInvertPowerStrengthAndCenter(t *testing.T) {
	const w, h = 21, 21
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 240, G: 120, B: 60, A: 255})
		}
	}

	// Invert in alpha mode: center is cut out (A=0), border stays opaque (A=255).
	optsInv := DefaultTexVignetteOptions()
	optsInv.Invert = true
	outInv, repInv, err := VignetteTex(src, optsInv)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if !repInv.Invert || repInv.MaxBorderAlpha != 255 {
		t.Fatalf("unexpected invert report: %+v", repInv)
	}
	if got := outInv.NRGBAAt(w/2, h/2).A; got != 0 {
		t.Fatalf("invert center alpha = %d, want 0", got)
	}
	if got := outInv.NRGBAAt(0, 0).A; got != 255 {
		t.Fatalf("invert corner alpha = %d, want 255", got)
	}

	// Higher power delays outer fade -> lower MeanFalloff.
	optsLowP := DefaultTexVignetteOptions()
	optsLowP.Radius = 0.0
	optsLowP.Softness = 1.0
	optsLowP.Power = 0.5
	_, repLowP, err := VignetteTex(src, optsLowP)
	if err != nil {
		t.Fatalf("power 0.5: %v", err)
	}
	optsHighP := optsLowP
	optsHighP.Power = 3.0
	_, repHighP, err := VignetteTex(src, optsHighP)
	if err != nil {
		t.Fatalf("power 3.0: %v", err)
	}
	if !(repLowP.MeanFalloff > repHighP.MeanFalloff) {
		t.Fatalf("expected power=0.5 meanFalloff (%v) > power=3.0 (%v)", repLowP.MeanFalloff, repHighP.MeanFalloff)
	}

	// Strength=0 leaves image completely untouched.
	optsZero := DefaultTexVignetteOptions()
	optsZero.Strength = 0
	outZero, repZero, err := VignetteTex(src, optsZero)
	if err != nil {
		t.Fatalf("strength=0: %v", err)
	}
	if repZero.MeanFalloff != 0 || !bytes.Equal(outZero.Pix, src.Pix) {
		t.Fatalf("strength=0 should leave image unchanged, meanFalloff=%v", repZero.MeanFalloff)
	}

	// Off-center shifts untouched region to (0, 0).
	optsShift := DefaultTexVignetteOptions()
	optsShift.CenterX = 0.0
	optsShift.CenterY = 0.0
	optsShift.Radius = 0.2
	optsShift.Softness = 0.3
	outShift, _, err := VignetteTex(src, optsShift)
	if err != nil {
		t.Fatalf("off-center: %v", err)
	}
	if got := outShift.NRGBAAt(0, 0).A; got != 255 {
		t.Fatalf("off-center (0,0) alpha = %d, want 255", got)
	}
	if got := outShift.NRGBAAt(w-1, h-1).A; got != 0 {
		t.Fatalf("off-center (w-1,h-1) alpha = %d, want 0", got)
	}
}

func TestTexVignetteDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8(x * 10),
				G: uint8(y * 10),
				B: uint8((x + y) * 5),
				A: uint8(150 + x*4),
			})
		}
	}

	opts := DefaultTexVignetteOptions()
	opts.Shape = TexVignetteShapeSuperellipse
	opts.Mode = TexVignetteModeColor
	opts.Color = "#1a2b3c"
	opts.Power = 1.5
	opts.Roundness = 3.5

	out1, rep1, err := VignetteTex(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, rep2, err := VignetteTex(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("expected deterministic output across identical runs")
	}
}

func TestTexVignetteFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	outPath := filepath.Join(dir, "decal_fade.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 128, G: 200, B: 255, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := VignetteTexFile(inPath, outPath, DefaultTexVignetteOptions())
	if err != nil {
		t.Fatalf("VignetteTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 || rep.MaxBorderAlpha != 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, _, err := VignetteTex(nil, DefaultTexVignetteOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := VignetteTexFile("", outPath, DefaultTexVignetteOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := VignetteTexFile(inPath, "", DefaultTexVignetteOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := VignetteTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexVignetteOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexVignetteOptions{
		{Shape: "triangle"},
		{Mode: "multiply"},
		{Radius: -0.1, RadiusSet: true},
		{Radius: 1.1, RadiusSet: true},
		{Radius: math.NaN(), RadiusSet: true},
		{Softness: 0, SoftnessSet: true},
		{Softness: 1.2, SoftnessSet: true},
		{Strength: -0.1, StrengthSet: true},
		{Strength: 1.5, StrengthSet: true},
		{Power: 0, PowerSet: true},
		{Power: -1, PowerSet: true},
		{Roundness: 0.5, RoundnessSet: true},
		{CenterX: -0.1, CenterXSet: true},
		{CenterX: 1.1, CenterXSet: true},
		{CenterY: -0.1, CenterYSet: true},
		{CenterY: 1.1, CenterYSet: true},
		{Color: "#12345"},
		{Color: "#zzzzzz"},
	}
	for i, opts := range badOpts {
		if _, _, err := VignetteTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
