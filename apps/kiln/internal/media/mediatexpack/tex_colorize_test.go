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

func TestTexColorizeHSVGlobalHueShift(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		}
	}

	opts := DefaultTexColorizeOptions()
	opts.Mode = TexColorizeModeHSV
	opts.HueShift = 120

	out, rep, err := TexColorize(src, opts)
	if err != nil {
		t.Fatalf("TexColorize: %v", err)
	}
	if rep.Width != 4 || rep.Height != 4 || rep.Mode != "hsv" || rep.ModifiedPixels != 16 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	got := out.NRGBAAt(2, 2)
	if got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("red shifted +120deg = %+v, want (0,255,0,255)", got)
	}
	if rep.MeanRGBBefore != ([3]float64{1, 0, 0}) || rep.MeanRGBAfter != ([3]float64{0, 1, 0}) {
		t.Fatalf("unexpected mean RGB: before=%v after=%v", rep.MeanRGBBefore, rep.MeanRGBAfter)
	}
}

func TestTexColorizeHSVSelectiveHueShift(t *testing.T) {
	// 3x1 image: pure red, pure green, neutral gray.
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 255, B: 0, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	opts := DefaultTexColorizeOptions()
	opts.Mode = TexColorizeModeHSV
	opts.TargetHue = 0
	opts.HueRange = 30
	opts.HueShift = 240
	opts.MinSat = 0.15

	out, rep, err := TexColorize(src, opts)
	if err != nil {
		t.Fatalf("TexColorize selective: %v", err)
	}
	if rep.ModifiedPixels != 1 {
		t.Fatalf("expected exactly 1 modified pixel, got %d", rep.ModifiedPixels)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("red pixel = %+v, want pure blue (0,0,255,255)", got)
	}
	if got := out.NRGBAAt(1, 0); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("green pixel was modified: got %+v, want (0,255,0,255)", got)
	}
	if got := out.NRGBAAt(2, 0); got != (color.NRGBA{R: 128, G: 128, B: 128, A: 255}) {
		t.Fatalf("neutral gray pixel was modified: got %+v, want (128,128,128,255)", got)
	}
}

func TestTexColorizeFixedHueColorize(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	opts := DefaultTexColorizeOptions()
	opts.Mode = TexColorizeModeColorize
	opts.TargetHue = 240 // blue
	opts.Saturation = 0.8

	out, rep, err := TexColorize(src, opts)
	if err != nil {
		t.Fatalf("TexColorize colorize: %v", err)
	}
	if rep.Mode != "colorize" {
		t.Fatalf("unexpected mode: %s", rep.Mode)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("black should remain black, got %+v", got)
	}
	if got := out.NRGBAAt(2, 0); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("white should remain white, got %+v", got)
	}
	mid := out.NRGBAAt(1, 0)
	if !(mid.B > mid.R && mid.B > mid.G && mid.R == mid.G) {
		t.Fatalf("expected blue tint on mid-gray, got %+v", mid)
	}
	// Lightness should be preserved near 128/255.
	gotL := 0.5 * (float64(mid.B)/255.0 + float64(mid.R)/255.0)
	if math.Abs(gotL-128.0/255.0) > 0.02 {
		t.Fatalf("expected preserved lightness ~0.502, got %.4f (%+v)", gotL, mid)
	}
}

func TestTexColorizeDuotoneAndTritone(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 3, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	src.SetNRGBA(2, 0, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	// Duotone: black -> shadow, white -> highlight.
	duoOpts := DefaultTexColorizeOptions()
	duoOpts.Mode = TexColorizeModeDuotone
	duoOpts.ShadowColor = "#1a1033"
	duoOpts.HighlightColor = "#ffdd88"

	duoOut, duoRep, err := TexColorize(src, duoOpts)
	if err != nil {
		t.Fatalf("duotone: %v", err)
	}
	if duoRep.Mode != "duotone" {
		t.Fatalf("unexpected mode: %s", duoRep.Mode)
	}
	if got := duoOut.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x1a, G: 0x10, B: 0x33, A: 255}) {
		t.Fatalf("duotone black = %+v, want #1a1033", got)
	}
	if got := duoOut.NRGBAAt(2, 0); got != (color.NRGBA{R: 0xff, G: 0xdd, B: 0x88, A: 255}) {
		t.Fatalf("duotone white = %+v, want #ffdd88", got)
	}

	// Tritone: black -> shadow, mid-gray -> midtone, white -> highlight.
	triOpts := DefaultTexColorizeOptions()
	triOpts.Mode = TexColorizeModeTritone
	triOpts.ShadowColor = "#102030"
	triOpts.MidtoneColor = "#cc4466"
	triOpts.HighlightColor = "#f0e0d0"

	triOut, triRep, err := TexColorize(src, triOpts)
	if err != nil {
		t.Fatalf("tritone: %v", err)
	}
	if triRep.Mode != "tritone" {
		t.Fatalf("unexpected mode: %s", triRep.Mode)
	}
	if got := triOut.NRGBAAt(0, 0); got != (color.NRGBA{R: 0x10, G: 0x20, B: 0x30, A: 255}) {
		t.Fatalf("tritone black = %+v, want #102030", got)
	}
	if got := triOut.NRGBAAt(2, 0); got != (color.NRGBA{R: 0xf0, G: 0xe0, B: 0xd0, A: 255}) {
		t.Fatalf("tritone white = %+v, want #f0e0d0", got)
	}
	mid := triOut.NRGBAAt(1, 0)
	if tclrAbsDiff(mid.R, 0xcc) > 2 || tclrAbsDiff(mid.G, 0x44) > 2 || tclrAbsDiff(mid.B, 0x66) > 2 {
		t.Fatalf("tritone mid-gray = %+v, want close to #cc4466", mid)
	}
}

func TestTexColorizeMixAlphaDeterminismAndFileRoundTrip(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 0, B: 0, A: 255})
	src.SetNRGBA(1, 0, color.NRGBA{R: 200, G: 0, B: 0, A: 128})
	src.SetNRGBA(2, 0, color.NRGBA{R: 200, G: 0, B: 0, A: 0})
	src.SetNRGBA(3, 0, color.NRGBA{R: 100, G: 150, B: 200, A: 64})
	for x := range 4 {
		src.SetNRGBA(x, 1, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
	}

	opts := DefaultTexColorizeOptions()
	opts.Mode = TexColorizeModeHSV
	opts.HueShift = 120
	opts.Mix = 0.5

	out1, rep1, err := TexColorize(src, opts)
	if err != nil {
		t.Fatalf("TexColorize run 1: %v", err)
	}
	out2, rep2, err := TexColorize(src, opts)
	if err != nil {
		t.Fatalf("TexColorize run 2: %v", err)
	}

	// Determinism.
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output")
	}

	// Mix = 0.5 blends (200,0,0) and (0,200,0) -> (100,100,0).
	if got := out1.NRGBAAt(0, 0); got != (color.NRGBA{R: 100, G: 100, B: 0, A: 255}) {
		t.Fatalf("mix=0.5 pixel = %+v, want (100,100,0,255)", got)
	}
	// Alpha preservation across opaque, semi-transparent, transparent.
	if out1.NRGBAAt(1, 0).A != 128 {
		t.Fatalf("semi-transparent alpha changed: got %d, want 128", out1.NRGBAAt(1, 0).A)
	}
	if out1.NRGBAAt(2, 0) != (color.NRGBA{R: 200, G: 0, B: 0, A: 0}) {
		t.Fatalf("transparent pixel changed: got %+v", out1.NRGBAAt(2, 0))
	}
	if out1.NRGBAAt(3, 0).A != 64 {
		t.Fatalf("alpha 64 changed: got %d", out1.NRGBAAt(3, 0).A)
	}

	// File round-trip.
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	fileRep, err := TexColorizeFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexColorizeFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.ModifiedPixels != rep1.ModifiedPixels {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexColorizeInvalidOptions(t *testing.T) {
	valid := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	valid.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	if _, _, err := TexColorize(nil, DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexColorize(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []func(*TexColorizeOptions){
		func(o *TexColorizeOptions) { o.Mode = "bogus" },
		func(o *TexColorizeOptions) { o.HueShift = 400 },
		func(o *TexColorizeOptions) { o.HueShift = -400 },
		func(o *TexColorizeOptions) { o.HueShift = math.NaN() },
		func(o *TexColorizeOptions) { o.TargetHue = -1 },
		func(o *TexColorizeOptions) { o.TargetHue = 360 },
		func(o *TexColorizeOptions) { o.HueRange = -1 },
		func(o *TexColorizeOptions) { o.HueRange = 181 },
		func(o *TexColorizeOptions) { o.MinSat = -0.1 },
		func(o *TexColorizeOptions) { o.MinSat = 1.1 },
		func(o *TexColorizeOptions) { o.SatScale = -0.1 },
		func(o *TexColorizeOptions) { o.SatScale = 4.5 },
		func(o *TexColorizeOptions) { o.ValScale = -0.1 },
		func(o *TexColorizeOptions) { o.ValScale = 5.0 },
		func(o *TexColorizeOptions) { o.Saturation = -0.1 },
		func(o *TexColorizeOptions) { o.Saturation = 1.5 },
		func(o *TexColorizeOptions) { o.Mix = -0.1 },
		func(o *TexColorizeOptions) { o.Mix = 1.2 },
		func(o *TexColorizeOptions) { o.ShadowColor = "1a1033" },
		func(o *TexColorizeOptions) { o.MidtoneColor = "#gggggg" },
		func(o *TexColorizeOptions) { o.HighlightColor = "#fff" },
	}

	for i, mutate := range badOpts {
		o := DefaultTexColorizeOptions()
		mutate(&o)
		if _, _, err := TexColorize(valid, o); err == nil {
			t.Fatalf("case %d: expected error for invalid options %+v", i, o)
		}
	}

	dir := t.TempDir()
	if _, err := TexColorizeFile("", filepath.Join(dir, "out.png"), DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexColorizeFile(filepath.Join(dir, "in.png"), "", DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexColorizeFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for non-png outPath")
	}
	if _, err := TexColorizeFile(filepath.Join(dir, "missing.png"), filepath.Join(dir, "out.png"), DefaultTexColorizeOptions()); err == nil {
		t.Fatalf("expected error for missing input file")
	}
}

func tclrAbsDiff(a, b uint8) uint8 {
	if a > b {
		return a - b
	}
	return b - a
}
