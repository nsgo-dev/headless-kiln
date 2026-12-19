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

func tcmcCountUniqueRGB(img *image.NRGBA) int {
	w, h := img.Bounds().Dx(), img.Bounds().Dy()
	seen := make(map[uint32]struct{}, 256)
	for y := range h {
		row := y * img.Stride
		for x := range w {
			po := row + x*4
			key := uint32(img.Pix[po+0])<<16 | uint32(img.Pix[po+1])<<8 | uint32(img.Pix[po+2])
			seen[key] = struct{}{}
		}
	}
	return len(seen)
}

func TestTexComicSobelContoursAndPerimeter(t *testing.T) {
	// 32x32 bright background with a centered 12x12 colored square [10..21, 10..21].
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x >= 10 && x <= 21 && y >= 10 && y <= 21 {
				src.SetNRGBA(x, y, color.NRGBA{R: 210, G: 45, B: 55, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 245, G: 245, B: 240, A: 255})
			}
		}
	}

	opts := DefaultTexComicOptions()
	opts.HalftoneSize = 0
	opts.InkColor = "#080810"
	opts.EdgeStrength = 1.0
	opts.EdgeThreshold = 0.2

	out, rep, err := StylizeComicImage(src, opts)
	if err != nil {
		t.Fatalf("StylizeComicImage: %v", err)
	}
	if rep.Width != w || rep.Height != h {
		t.Fatalf("unexpected dimensions: %dx%d", rep.Width, rep.Height)
	}
	if rep.EdgePixels <= 0 || rep.EdgeCoveragePct <= 0 {
		t.Fatalf("expected positive edge pixels, got %+v", rep)
	}

	// Perimeter pixels at the square border (e.g. (10,15) and (9,15)) must be inked dark.
	borderPx := out.NRGBAAt(10, 15)
	if borderPx.R > 60 || borderPx.G > 60 || borderPx.B > 60 {
		t.Fatalf("expected dark ink contour on square perimeter (10,15), got %+v", borderPx)
	}

	// Deep interior of the square (15,15) and far background (2,2) must remain un-inked.
	interiorPx := out.NRGBAAt(15, 15)
	if interiorPx.R < 160 {
		t.Fatalf("expected bright red interior at (15,15), got %+v", interiorPx)
	}
	bgPx := out.NRGBAAt(2, 2)
	if bgPx.R < 220 || bgPx.G < 220 || bgPx.B < 220 {
		t.Fatalf("expected bright background at (2,2), got %+v", bgPx)
	}
}

func TestTexComicPosterizationReducesTones(t *testing.T) {
	const w, h = 64, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(x * 255 / (w - 1))
			g := uint8((w - 1 - x) * 255 / (w - 1))
			b := uint8(y * 255 / (h - 1))
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	before := tcmcCountUniqueRGB(src)

	opts := DefaultTexComicOptions()
	opts.Levels = 4
	opts.EdgeStrength = 0
	opts.HalftoneSize = 0
	opts.Saturation = 1.0

	out, rep, err := StylizeComicImage(src, opts)
	if err != nil {
		t.Fatalf("StylizeComicImage: %v", err)
	}
	if rep.Levels != 4 {
		t.Fatalf("expected levels=4, got %d", rep.Levels)
	}
	after := tcmcCountUniqueRGB(out)
	if after >= before/2 {
		t.Fatalf("expected posterization to strongly reduce unique tones: before=%d after=%d", before, after)
	}
	// With 4 levels per channel, at most 4*4*4 = 64 unique RGB colors are possible.
	if after > 64 {
		t.Fatalf("expected at most 64 unique RGB tones for levels=4, got %d", after)
	}
}

func TestTexComicHalftoneScreening(t *testing.T) {
	// Uniform mid-dark shadow patch where halftone dots should visibly modulate pixels.
	const w, h = 48, 48
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 90, G: 100, B: 120, A: 255})
		}
	}

	// Halftone disabled (HalftoneSize = 0).
	offOpts := DefaultTexComicOptions()
	offOpts.HalftoneSize = 0
	offOpts.EdgeStrength = 0
	offImg, offRep, err := StylizeComicImage(src, offOpts)
	if err != nil {
		t.Fatalf("halftone off: %v", err)
	}
	if offRep.HalftoneSize != 0 {
		t.Fatalf("expected HalftoneSize=0, got %v", offRep.HalftoneSize)
	}
	if uniq := tcmcCountUniqueRGB(offImg); uniq != 1 {
		t.Fatalf("expected flat uniform output with halftone off, got %d unique colors", uniq)
	}

	// Halftone enabled (HalftoneSize = 6.0).
	onOpts := DefaultTexComicOptions()
	onOpts.HalftoneSize = 6.0
	onOpts.HalftoneAngleDeg = 45.0
	onOpts.HalftoneStrength = 0.6
	onOpts.EdgeStrength = 0
	onImg, onRep, err := StylizeComicImage(src, onOpts)
	if err != nil {
		t.Fatalf("halftone on: %v", err)
	}
	if onRep.HalftoneSize != 6.0 {
		t.Fatalf("expected HalftoneSize=6, got %v", onRep.HalftoneSize)
	}

	var minLuma, maxLuma float64 = 255, 0
	for y := range h {
		for x := range w {
			c := onImg.NRGBAAt(x, y)
			l := 0.2126*float64(c.R) + 0.7152*float64(c.G) + 0.0722*float64(c.B)
			if l < minLuma {
				minLuma = l
			}
			if l > maxLuma {
				maxLuma = l
			}
		}
	}
	if maxLuma-minLuma < 20.0 {
		t.Fatalf("expected halftone dots to modulate shadowed region, got luma range [%.1f, %.1f]", minLuma, maxLuma)
	}
}

func TestTexComicAlphaPreservation(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			a := uint8((x*20 + y*5) % 256)
			src.SetNRGBA(x, y, color.NRGBA{R: 180, G: 90, B: 60, A: a})
		}
	}

	// Default preserves alpha.
	preserved, _, err := StylizeComicImage(src, TexComicOptions{})
	if err != nil {
		t.Fatalf("default StylizeComicImage: %v", err)
	}
	for y := range 12 {
		for x := range 12 {
			if got, want := preserved.NRGBAAt(x, y).A, src.NRGBAAt(x, y).A; got != want {
				t.Fatalf("alpha mismatch at (%d,%d): got %d want %d", x, y, got, want)
			}
		}
	}

	// PreserveAlpha=false forces opaque alpha.
	opts := DefaultTexComicOptions()
	opts.PreserveAlpha = false
	opaque, _, err := StylizeComicImage(src, opts)
	if err != nil {
		t.Fatalf("opaque StylizeComicImage: %v", err)
	}
	for y := range 12 {
		for x := range 12 {
			if got := opaque.NRGBAAt(x, y).A; got != 255 {
				t.Fatalf("expected alpha=255 at (%d,%d), got %d", x, y, got)
			}
		}
	}
}

func TestTexComicFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	src := image.NewNRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			if x >= 6 && x <= 17 && y >= 6 && y <= 17 {
				src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 130, B: 220, A: 180})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 230, G: 220, B: 190, A: 255})
			}
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexComicOptions()
	pngOut1 := filepath.Join(dir, "out1.png")
	pngOut2 := filepath.Join(dir, "out2.png")
	rep1, err := StylizeComicFile(inPath, pngOut1, opts)
	if err != nil {
		t.Fatalf("StylizeComicFile png 1: %v", err)
	}
	rep2, err := StylizeComicFile(inPath, pngOut2, opts)
	if err != nil {
		t.Fatalf("StylizeComicFile png 2: %v", err)
	}
	if rep1.Input != inPath || rep1.Output != pngOut1 || rep1.EdgePixels != rep2.EdgePixels {
		t.Fatalf("unexpected reports: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(pngOut1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(pngOut2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("expected bit-exact deterministic PNG output across runs")
	}

	// JPEG round-trip.
	jpgOut := filepath.Join(dir, "out.jpg")
	jpgRep, err := StylizeComicFile(inPath, jpgOut, opts)
	if err != nil {
		t.Fatalf("StylizeComicFile jpg: %v", err)
	}
	if jpgRep.Width != 24 || jpgRep.Height != 24 || jpgRep.Output != jpgOut {
		t.Fatalf("unexpected jpg report: %+v", jpgRep)
	}
	f, err := os.Open(jpgOut)
	if err != nil {
		t.Fatalf("open jpg: %v", err)
	}
	defer f.Close()
	decoded, fmtName, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode jpg: %v", err)
	}
	if fmtName != "jpeg" || decoded.Bounds().Dx() != 24 || decoded.Bounds().Dy() != 24 {
		t.Fatalf("unexpected decoded jpeg: fmt=%s bounds=%v", fmtName, decoded.Bounds())
	}
}

func TestTexComicValidationErrors(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))

	if _, _, err := StylizeComicImage(nil, DefaultTexComicOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := StylizeComicImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexComicOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []TexComicOptions{
		func() TexComicOptions { o := DefaultTexComicOptions(); o.Levels = 1; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.Levels = 17; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.EdgeStrength = -0.1; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.EdgeStrength = 1.2; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.EdgeThreshold = 0.01; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.EdgeThreshold = 0.99; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.InkColor = "101014"; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.InkColor = "#GGGGGG"; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.HalftoneSize = 1.0; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.HalftoneSize = 64.0; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.HalftoneAngleDeg = math.NaN(); return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.HalftoneStrength = 1.5; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.Saturation = -0.5; return o }(),
		func() TexComicOptions { o := DefaultTexComicOptions(); o.Saturation = 3.0; return o }(),
	}
	for i, opts := range badCases {
		if _, _, err := StylizeComicImage(img, opts); err == nil {
			t.Fatalf("case %d: expected validation error for %+v", i, opts)
		}
	}

	if _, err := StylizeComicFile("in.png", "out.bmp", DefaultTexComicOptions()); err == nil {
		t.Fatalf("expected unsupported extension error")
	}
}
