package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tqntzTestGradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8(((x + y) * 255) / max(1, w+h-2))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func tqntzAssertAllOpaqueInPalette(t *testing.T, img *image.NRGBA, palette []string) {
	t.Helper()
	allowed := make(map[string]struct{}, len(palette))
	for _, hex := range palette {
		allowed[hex] = struct{}{}
	}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			c := img.NRGBAAt(x, y)
			if c.A == 0 {
				continue
			}
			hex := tqntzRGB{r: c.R, g: c.G, b: c.B}.hex()
			if _, ok := allowed[hex]; !ok {
				t.Fatalf("pixel (%d,%d) has color %s not in palette %v", x, y, hex, palette)
			}
		}
	}
}

func TestTexQuantizeMedianCutGradient(t *testing.T) {
	src := tqntzTestGradient(64, 64)
	opts := DefaultTexQuantizeOptions()
	opts.Preset = TexQuantizePresetMedianCut
	opts.Colors = 8

	out, rep, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("TexQuantize: %v", err)
	}
	if rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected dimensions %dx%d", rep.Width, rep.Height)
	}
	if rep.Preset != TexQuantizePresetMedianCut || rep.Dither != TexQuantizeDitherNone {
		t.Fatalf("unexpected preset/dither: %+v", rep)
	}
	if rep.RequestedColors != 8 {
		t.Fatalf("requestedColors = %d, want 8", rep.RequestedColors)
	}
	if rep.UniqueColorsBefore <= 8 {
		t.Fatalf("expected smooth gradient to have >8 unique colors before, got %d", rep.UniqueColorsBefore)
	}
	if rep.UniqueColorsAfter > 8 || rep.UniqueColorsAfter >= rep.UniqueColorsBefore {
		t.Fatalf("expected UniqueColorsAfter <= 8 and < UniqueColorsBefore (%d), got %d",
			rep.UniqueColorsBefore, rep.UniqueColorsAfter)
	}
	if len(rep.Palette) == 0 || len(rep.Palette) > 8 {
		t.Fatalf("unexpected palette length %d: %v", len(rep.Palette), rep.Palette)
	}
	if rep.MeanRGBError <= 0 {
		t.Fatalf("expected positive MeanRGBError on quantized gradient, got %v", rep.MeanRGBError)
	}
	tqntzAssertAllOpaqueInPalette(t, out, rep.Palette)
}

func TestTexQuantizeGameBoyPreset(t *testing.T) {
	src := tqntzTestGradient(64, 64)
	opts := DefaultTexQuantizeOptions()
	opts.Preset = TexQuantizePresetGameBoy

	out, rep, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("TexQuantize gameboy: %v", err)
	}
	if rep.UniqueColorsAfter > 4 {
		t.Fatalf("expected <=4 unique colors for gameboy, got %d", rep.UniqueColorsAfter)
	}
	wantPal := []string{"#0f380f", "#306230", "#8bac0f", "#9bbc0f"}
	if !reflect.DeepEqual(rep.Palette, wantPal) {
		t.Fatalf("gameboy palette = %v, want %v", rep.Palette, wantPal)
	}
	tqntzAssertAllOpaqueInPalette(t, out, wantPal)
}

func TestTexQuantizePico8Preset(t *testing.T) {
	src := tqntzTestGradient(64, 64)
	opts := DefaultTexQuantizeOptions()
	opts.Preset = TexQuantizePresetPico8

	out, rep, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("TexQuantize pico8: %v", err)
	}
	if rep.UniqueColorsAfter > 16 || len(rep.Palette) != 16 {
		t.Fatalf("unexpected pico8 counts: uniqueAfter=%d paletteLen=%d", rep.UniqueColorsAfter, len(rep.Palette))
	}
	tqntzAssertAllOpaqueInPalette(t, out, rep.Palette)
}

func TestTexQuantizeCGAGrayscaleAndCustom(t *testing.T) {
	src := tqntzTestGradient(48, 48)

	// CGA
	cgaOpts := DefaultTexQuantizeOptions()
	cgaOpts.Preset = TexQuantizePresetCGA
	cgaOut, cgaRep, err := TexQuantize(src, cgaOpts)
	if err != nil {
		t.Fatalf("TexQuantize cga: %v", err)
	}
	if len(cgaRep.Palette) != 4 || cgaRep.UniqueColorsAfter > 4 {
		t.Fatalf("unexpected cga report: %+v", cgaRep)
	}
	tqntzAssertAllOpaqueInPalette(t, cgaOut, cgaRep.Palette)

	// Grayscale
	grayOpts := DefaultTexQuantizeOptions()
	grayOpts.Preset = TexQuantizePresetGrayscale
	grayOpts.Colors = 5
	grayOut, grayRep, err := TexQuantize(src, grayOpts)
	if err != nil {
		t.Fatalf("TexQuantize grayscale: %v", err)
	}
	if len(grayRep.Palette) != 5 || grayRep.UniqueColorsAfter > 5 {
		t.Fatalf("unexpected grayscale report: %+v", grayRep)
	}
	tqntzAssertAllOpaqueInPalette(t, grayOut, grayRep.Palette)

	// Custom
	custOpts := DefaultTexQuantizeOptions()
	custOpts.Preset = TexQuantizePresetCustom
	custOpts.Palette = "#ff0000,#00ff00,#0000ff"
	custOut, custRep, err := TexQuantize(src, custOpts)
	if err != nil {
		t.Fatalf("TexQuantize custom: %v", err)
	}
	wantCust := []string{"#0000ff", "#00ff00", "#ff0000"}
	if !reflect.DeepEqual(custRep.Palette, wantCust) {
		t.Fatalf("custom palette = %v, want %v", custRep.Palette, wantCust)
	}
	if custRep.UniqueColorsAfter > 3 {
		t.Fatalf("expected <=3 unique colors, got %d", custRep.UniqueColorsAfter)
	}
	tqntzAssertAllOpaqueInPalette(t, custOut, wantCust)
}

func TestTexQuantizeDithering(t *testing.T) {
	src := tqntzTestGradient(64, 64)

	noneOpts := DefaultTexQuantizeOptions()
	noneOpts.Preset = TexQuantizePresetGameBoy
	noneOpts.Dither = TexQuantizeDitherNone
	noneOut, _, err := TexQuantize(src, noneOpts)
	if err != nil {
		t.Fatalf("none: %v", err)
	}

	bayerOpts := DefaultTexQuantizeOptions()
	bayerOpts.Preset = TexQuantizePresetGameBoy
	bayerOpts.Dither = TexQuantizeDitherBayer4
	bayerOpts.DitherStrength = 0.6
	bayerOut, bayerRep, err := TexQuantize(src, bayerOpts)
	if err != nil {
		t.Fatalf("bayer4: %v", err)
	}
	tqntzAssertAllOpaqueInPalette(t, bayerOut, bayerRep.Palette)
	if bytes.Equal(noneOut.Pix, bayerOut.Pix) {
		t.Fatalf("expected bayer4 dither output to differ from none on gradient")
	}

	floydOpts := DefaultTexQuantizeOptions()
	floydOpts.Preset = TexQuantizePresetGameBoy
	floydOpts.Dither = TexQuantizeDitherFloyd
	floydOpts.DitherStrength = 0.75
	floydOut, floydRep, err := TexQuantize(src, floydOpts)
	if err != nil {
		t.Fatalf("floyd: %v", err)
	}
	tqntzAssertAllOpaqueInPalette(t, floydOut, floydRep.Palette)
	if bytes.Equal(noneOut.Pix, floydOut.Pix) {
		t.Fatalf("expected floyd dither output to differ from none on gradient")
	}
}

func TestTexQuantizeAlphaPreservationAndBinaryAlpha(t *testing.T) {
	src := tqntzTestGradient(32, 32)
	// Top-left quadrant: fully transparent (A=0)
	// Top-right quadrant: semi-transparent below threshold (A=64)
	// Bottom-left quadrant: semi-transparent above threshold (A=200)
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 255, A: 0})
		}
		for x := 16; x < 32; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 100, B: 50, A: 64})
		}
	}
	for y := 16; y < 32; y++ {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 50, G: 180, B: 220, A: 200})
		}
	}

	// Default preserves original alpha.
	opts := DefaultTexQuantizeOptions()
	opts.Preset = TexQuantizePresetMedianCut
	opts.Colors = 4
	opts.Dither = TexQuantizeDitherFloyd
	out, _, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("TexQuantize preserve alpha: %v", err)
	}
	if out.NRGBAAt(4, 4).A != 0 {
		t.Fatalf("expected transparent pixel A=0, got %d", out.NRGBAAt(4, 4).A)
	}
	if out.NRGBAAt(20, 4).A != 64 {
		t.Fatalf("expected semi-transparent pixel A=64 preserved, got %d", out.NRGBAAt(20, 4).A)
	}
	if out.NRGBAAt(4, 20).A != 200 {
		t.Fatalf("expected semi-transparent pixel A=200 preserved, got %d", out.NRGBAAt(4, 20).A)
	}

	// BinaryAlpha snaps at AlphaThreshold (128).
	opts.BinaryAlpha = true
	binOut, _, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("TexQuantize binary alpha: %v", err)
	}
	if binOut.NRGBAAt(4, 4).A != 0 || binOut.NRGBAAt(20, 4).A != 0 {
		t.Fatalf("expected pixels below threshold to snap to A=0")
	}
	if binOut.NRGBAAt(4, 20).A != 255 || binOut.NRGBAAt(20, 20).A != 255 {
		t.Fatalf("expected pixels >= threshold to snap to A=255")
	}
}

func TestTexQuantizeDeterminismAndFileRoundTrip(t *testing.T) {
	src := tqntzTestGradient(48, 48)
	opts := DefaultTexQuantizeOptions()
	opts.Preset = TexQuantizePresetMedianCut
	opts.Colors = 12
	opts.Dither = TexQuantizeDitherBayer4
	opts.DitherStrength = 0.5

	out1, rep1, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	out2, rep2, err := TexQuantize(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("expected deterministic pixel output")
	}
	if !reflect.DeepEqual(rep1, rep2) {
		t.Fatalf("expected deterministic report: %+v vs %+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	fileRep, err := TexQuantizeFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexQuantizeFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("unexpected paths in report: %+v", fileRep)
	}
	if fileRep.UniqueColorsAfter > 12 {
		t.Fatalf("expected <=12 unique colors, got %d", fileRep.UniqueColorsAfter)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output: %v", err)
	}
	got := mediatexpack.InternalToNRGBA(decoded)
	if !bytes.Equal(got.Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory TexQuantize")
	}
}

func TestTexQuantizeInvalidOptions(t *testing.T) {
	src := tqntzTestGradient(16, 16)

	if _, _, err := TexQuantize(nil, DefaultTexQuantizeOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexQuantize(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexQuantizeOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name string
		mod  func(*TexQuantizeOptions)
	}{
		{"colors too low", func(o *TexQuantizeOptions) { o.Colors = 1 }},
		{"colors too high", func(o *TexQuantizeOptions) { o.Colors = 257 }},
		{"unknown preset", func(o *TexQuantizeOptions) { o.Preset = "atari" }},
		{"custom empty palette", func(o *TexQuantizeOptions) { o.Preset = TexQuantizePresetCustom; o.Palette = "" }},
		{"custom bad hex", func(o *TexQuantizeOptions) { o.Preset = TexQuantizePresetCustom; o.Palette = "#zzzzzz" }},
		{"custom short hex", func(o *TexQuantizeOptions) { o.Preset = TexQuantizePresetCustom; o.Palette = "#fff" }},
		{"unknown dither", func(o *TexQuantizeOptions) { o.Dither = "stucki" }},
		{"negative dither strength", func(o *TexQuantizeOptions) { o.DitherStrength = -0.1 }},
		{"dither strength > 1", func(o *TexQuantizeOptions) { o.DitherStrength = 1.2 }},
		{"dither strength NaN", func(o *TexQuantizeOptions) { o.DitherStrength = math.NaN() }},
		{"alpha threshold < 0", func(o *TexQuantizeOptions) { o.AlphaThreshold = -1 }},
		{"alpha threshold > 255", func(o *TexQuantizeOptions) { o.AlphaThreshold = 256 }},
	}

	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexQuantizeOptions()
			tc.mod(&opts)
			if _, _, err := TexQuantize(src, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	dir := t.TempDir()
	if _, err := TexQuantizeFile("", filepath.Join(dir, "out.png"), DefaultTexQuantizeOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := TexQuantizeFile(filepath.Join(dir, "in.png"), "", DefaultTexQuantizeOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := TexQuantizeFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), DefaultTexQuantizeOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
