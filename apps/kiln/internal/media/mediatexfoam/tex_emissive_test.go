package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func TestTexEmissiveLuma(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 20, G: 22, B: 26, A: 255})
		}
	}
	// Bright white patch at (2..5, 2..5) and bright cyan patch at (10..13, 10..13).
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	for y := 10; y < 14; y++ {
		for x := 10; x < 14; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 255, A: 255})
		}
	}

	out, rep, err := TexEmissive(src, DefaultTexEmissiveOptions())
	if err != nil {
		t.Fatalf("TexEmissive luma: %v", err)
	}
	if rep.Width != w || rep.Height != h || rep.Mode != TexEmissiveModeLuma {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.EmissiveFraction <= 0 || rep.PeakLuminance < 0.99 || rep.MeanLuminance <= 0 {
		t.Fatalf("unexpected luma stats: %+v", rep)
	}

	// Dark background must be zeroed and opaque.
	bg := out.NRGBAAt(0, 0)
	if bg != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected black opaque background, got %+v", bg)
	}
	// Bright white patch preserved.
	wp := out.NRGBAAt(3, 3)
	if wp != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected white patch preserved, got %+v", wp)
	}
	// Bright cyan patch preserved (luma = 0.7874 >= 0.75).
	cp := out.NRGBAAt(11, 11)
	if cp != (color.NRGBA{R: 0, G: 255, B: 255, A: 255}) {
		t.Fatalf("expected cyan patch preserved, got %+v", cp)
	}
}

func TestTexEmissiveChromaRejectsWhite(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 15, G: 15, B: 18, A: 255})
		}
	}
	// Bright unsaturated matte white wall patch.
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 245, G: 245, B: 245, A: 255})
		}
	}
	// Bright saturated cyan neon patch.
	for y := 10; y < 14; y++ {
		for x := 10; x < 14; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 255, B: 255, A: 255})
		}
	}

	opts := DefaultTexEmissiveOptions()
	opts.Mode = TexEmissiveModeChroma
	out, rep, err := TexEmissive(src, opts)
	if err != nil {
		t.Fatalf("TexEmissive chroma: %v", err)
	}
	if rep.Mode != TexEmissiveModeChroma {
		t.Fatalf("expected chroma mode, got %q", rep.Mode)
	}

	whiteOut := out.NRGBAAt(3, 3)
	if whiteOut != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("chroma mode should reject bright unsaturated white, got %+v", whiteOut)
	}
	cyanOut := out.NRGBAAt(11, 11)
	if cyanOut != (color.NRGBA{R: 0, G: 255, B: 255, A: 255}) {
		t.Fatalf("chroma mode should keep bright saturated cyan, got %+v", cyanOut)
	}
}

func TestTexEmissiveColorTintGlowIntensity(t *testing.T) {
	const w, h = 24, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	// Blue water background.
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 15, G: 60, B: 200, A: 255})
		}
	}
	// Orange lava patch (#ff5500) in the center.
	for y := 10; y < 14; y++ {
		for x := 10; x < 14; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 85, B: 0, A: 255})
		}
	}

	// Color mode isolates lava from water.
	opts := DefaultTexEmissiveOptions()
	opts.Mode = TexEmissiveModeColor
	opts.Color = "#ff5500"
	opts.Tolerance = 0.25
	out, _, err := TexEmissive(src, opts)
	if err != nil {
		t.Fatalf("TexEmissive color: %v", err)
	}
	if water := out.NRGBAAt(2, 2); water != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
		t.Fatalf("expected blue water rejected, got %+v", water)
	}
	if lava := out.NRGBAAt(11, 11); lava != (color.NRGBA{R: 255, G: 85, B: 0, A: 255}) {
		t.Fatalf("expected orange lava preserved, got %+v", lava)
	}

	// Tint recolors output (multiply by #00ff00 zeros R and keeps G).
	tintOpts := opts
	tintOpts.Tint = "#00ff00"
	tinted, _, err := TexEmissive(src, tintOpts)
	if err != nil {
		t.Fatalf("TexEmissive tint: %v", err)
	}
	tp := tinted.NRGBAAt(11, 11)
	if tp.R != 0 || tp.G != 85 || tp.B != 0 || tp.A != 255 {
		t.Fatalf("expected green-tinted lava (0,85,0,255), got %+v", tp)
	}

	// Intensity scales brightness.
	dimOpts := opts
	dimOpts.Intensity = 0.5
	dimmed, _, err := TexEmissive(src, dimOpts)
	if err != nil {
		t.Fatalf("TexEmissive intensity 0.5: %v", err)
	}
	boostOpts := opts
	boostOpts.Intensity = 2.0
	boosted, _, err := TexEmissive(src, boostOpts)
	if err != nil {
		t.Fatalf("TexEmissive intensity 2.0: %v", err)
	}
	if dimmed.NRGBAAt(11, 11).G >= out.NRGBAAt(11, 11).G {
		t.Fatalf("expected intensity 0.5 to reduce brightness: dim=%+v base=%+v", dimmed.NRGBAAt(11, 11), out.NRGBAAt(11, 11))
	}
	if boosted.NRGBAAt(11, 11).G <= out.NRGBAAt(11, 11).G {
		t.Fatalf("expected intensity 2.0 to increase brightness: boost=%+v base=%+v", boosted.NRGBAAt(11, 11), out.NRGBAAt(11, 11))
	}

	// GlowRadius spreads non-zero glow halo into adjacent dark pixels.
	glowOpts := opts
	glowOpts.GlowRadius = 2.0
	glowOpts.GlowStrength = 0.8
	glowed, _, err := TexEmissive(src, glowOpts)
	if err != nil {
		t.Fatalf("TexEmissive glow: %v", err)
	}
	// Adjacent pixel (9, 11) was black without glow, should have non-zero R with glow.
	if out.NRGBAAt(9, 11).R != 0 {
		t.Fatalf("expected adjacent pixel black without glow, got %+v", out.NRGBAAt(9, 11))
	}
	if glowed.NRGBAAt(9, 11).R == 0 {
		t.Fatalf("expected non-zero glow halo at adjacent pixel (9,11), got %+v", glowed.NRGBAAt(9, 11))
	}
}

func TestTexEmissiveDeterminismAndFileRoundTrip(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if (x-8)*(x-8)+(y-8)*(y-8) <= 9 {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 240, B: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 18, G: 20, B: 24, A: 255})
			}
		}
	}

	opts := DefaultTexEmissiveOptions()
	opts.Mode = TexEmissiveModeChroma
	opts.GlowRadius = 1.5
	opts.GlowStrength = 0.6

	a, repA, err := TexEmissive(src, opts)
	if err != nil {
		t.Fatalf("first TexEmissive: %v", err)
	}
	b, repB, err := TexEmissive(src, opts)
	if err != nil {
		t.Fatalf("second TexEmissive: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("TexEmissive is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input png: %v", err)
	}

	fileRep, err := TexEmissiveFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexEmissiveFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != w || fileRep.Height != h {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
	if fileRep.EmissiveFraction != repA.EmissiveFraction || fileRep.PeakLuminance != repA.PeakLuminance {
		t.Fatalf("file report mismatch: file=%+v mem=%+v", fileRep, repA)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output png: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, a.Pix) {
		t.Fatalf("round-trip PNG pixels differ from in-memory output")
	}
}

func TestTexEmissiveInvalidOptions(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, err := TexEmissive(nil, DefaultTexEmissiveOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexEmissive(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexEmissiveOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		edit func(*TexEmissiveOptions)
	}{
		{"bad mode", func(o *TexEmissiveOptions) { o.Mode = "neon" }},
		{"threshold < 0", func(o *TexEmissiveOptions) { o.Threshold = -0.1 }},
		{"threshold > 1", func(o *TexEmissiveOptions) { o.Threshold = 1.1 }},
		{"threshold NaN", func(o *TexEmissiveOptions) { o.Threshold = math.NaN() }},
		{"softness < 0", func(o *TexEmissiveOptions) { o.Softness = -0.05 }},
		{"softness > 1", func(o *TexEmissiveOptions) { o.Softness = 1.2 }},
		{"min-sat < 0", func(o *TexEmissiveOptions) { o.MinSat = -0.1 }},
		{"min-sat > 1", func(o *TexEmissiveOptions) { o.MinSat = 1.5 }},
		{"tolerance <= 0", func(o *TexEmissiveOptions) { o.Tolerance = 0 }},
		{"tolerance > 1.74", func(o *TexEmissiveOptions) { o.Tolerance = 1.75 }},
		{"bad color", func(o *TexEmissiveOptions) { o.Color = "cyan" }},
		{"bad tint", func(o *TexEmissiveOptions) { o.Tint = "#fff" }},
		{"intensity <= 0", func(o *TexEmissiveOptions) { o.Intensity = 0 }},
		{"glow-radius < 0", func(o *TexEmissiveOptions) { o.GlowRadius = -1 }},
		{"glow-strength < 0", func(o *TexEmissiveOptions) { o.GlowStrength = -0.1 }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexEmissiveOptions()
			tc.edit(&opts)
			if _, _, err := TexEmissive(img, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	dir := t.TempDir()
	if _, err := TexEmissiveFile("", filepath.Join(dir, "out.png"), DefaultTexEmissiveOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexEmissiveFile(filepath.Join(dir, "in.png"), "", DefaultTexEmissiveOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexEmissiveFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexEmissiveOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
