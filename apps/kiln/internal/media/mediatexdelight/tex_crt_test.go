package mediatexdelight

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

func tcrtNeutralOptions() TexCRTOptions {
	return TexCRTOptions{
		Curvature:     0,
		Scanlines:     0,
		ScanlinePitch: 2.0,
		Phosphor:      0,
		Chromatic:     0,
		Vignette:      0,
		Brightness:    1.0,
	}
}

func TestTexCRTNeutralPreservesPixels(t *testing.T) {
	const w, h = 32, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / (w - 1)),
				G: uint8((y * 255) / (h - 1)),
				B: uint8(((x + y) * 255) / (w + h - 2)),
				A: 128, // verify output becomes opaque A=255
			})
		}
	}

	out, rep, err := TexCRT(src, tcrtNeutralOptions())
	if err != nil {
		t.Fatalf("TexCRT neutral: %v", err)
	}
	if rep.Width != w || rep.Height != h {
		t.Fatalf("unexpected dimensions: %dx%d", rep.Width, rep.Height)
	}
	if rep.BezelPixels != 0 {
		t.Fatalf("expected BezelPixels=0, got %d", rep.BezelPixels)
	}
	if math.Abs(rep.MeanLumaBefore-rep.MeanLumaAfter) > 1e-6 {
		t.Fatalf("expected identical mean luma: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	for y := range h {
		for x := range w {
			got := out.NRGBAAt(x, y)
			want := src.NRGBAAt(x, y)
			if got.R != want.R || got.G != want.G || got.B != want.B || got.A != 255 {
				t.Fatalf("pixel (%d,%d): got %+v, want RGB=(%d,%d,%d) A=255", x, y, got, want.R, want.G, want.B)
			}
		}
	}
}

func TestTexCRTCurvatureBezelCorners(t *testing.T) {
	const w, h = 64, 48
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 180, B: 160, A: 255})
		}
	}

	opts := tcrtNeutralOptions()
	opts.Curvature = 0.3
	out, rep, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT curvature: %v", err)
	}
	if rep.BezelPixels <= 0 {
		t.Fatalf("expected BezelPixels > 0 for Curvature=0.3, got %d", rep.BezelPixels)
	}

	corners := [][2]int{{0, 0}, {w - 1, 0}, {0, h - 1}, {w - 1, h - 1}}
	for _, pt := range corners {
		c := out.NRGBAAt(pt[0], pt[1])
		if c != (color.NRGBA{R: 0, G: 0, B: 0, A: 255}) {
			t.Fatalf("corner (%d,%d) should be opaque black bezel, got %+v", pt[0], pt[1], c)
		}
	}
	center := out.NRGBAAt(w/2, h/2)
	if center.R < 190 || center.G < 170 || center.B < 150 || center.A != 255 {
		t.Fatalf("center should remain bright, got %+v", center)
	}
}

func TestTexCRTScanlinesAlternatingRows(t *testing.T) {
	const w, h = 16, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}

	opts := tcrtNeutralOptions()
	opts.Scanlines = 0.8
	opts.ScanlinePitch = 2.0
	out, rep, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT scanlines: %v", err)
	}
	if rep.MeanLumaAfter >= rep.MeanLumaBefore {
		t.Fatalf("expected scanlines to reduce mean luma: before=%v after=%v", rep.MeanLumaBefore, rep.MeanLumaAfter)
	}

	for y := 0; y < h; y += 2 {
		bright := out.NRGBAAt(w/2, y)
		dark := out.NRGBAAt(w/2, y+1)
		if bright.R < 190 {
			t.Fatalf("even row %d should stay bright (~200), got %+v", y, bright)
		}
		if dark.R > 50 {
			t.Fatalf("odd row %d should be darkened (~40), got %+v", y+1, dark)
		}
		if int(bright.R)-int(dark.R) < 140 {
			t.Fatalf("expected strong alternating scanline contrast at rows %d/%d: bright=%d dark=%d", y, y+1, bright.R, dark.R)
		}
	}
}

func TestTexCRTChromaticSeparation(t *testing.T) {
	const w, h = 64, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x >= 14 && x <= 19 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}

	opts := tcrtNeutralOptions()
	opts.Chromatic = 4.0
	out, _, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT chromatic: %v", err)
	}

	midY := h / 2
	// Left edge of the vertical white bar should show red fringe (R > B).
	leftEdge := out.NRGBAAt(12, midY)
	if leftEdge.R <= leftEdge.B+100 {
		t.Fatalf("expected red fringe left of white bar at (12,%d), got %+v", midY, leftEdge)
	}
	// Right edge of the vertical white bar should show blue fringe (B > R).
	rightEdge := out.NRGBAAt(21, midY)
	if rightEdge.B <= rightEdge.R+100 {
		t.Fatalf("expected blue fringe right of white bar at (21,%d), got %+v", midY, rightEdge)
	}
}

func TestTexCRTPhosphorColumns(t *testing.T) {
	const w, h = 18, 12
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}

	opts := tcrtNeutralOptions()
	opts.Phosphor = 0.6
	out, _, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT phosphor: %v", err)
	}

	y := h / 2
	c0 := out.NRGBAAt(0, y)
	c1 := out.NRGBAAt(1, y)
	c2 := out.NRGBAAt(2, y)

	if !(c0.R > c0.G && c0.R > c0.B) {
		t.Fatalf("col 0 should emphasize R, got %+v", c0)
	}
	if !(c1.G > c1.R && c1.G > c1.B) {
		t.Fatalf("col 1 should emphasize G, got %+v", c1)
	}
	if !(c2.B > c2.R && c2.B > c2.G) {
		t.Fatalf("col 2 should emphasize B, got %+v", c2)
	}
}

func TestTexCRTVignetteDarkensCorners(t *testing.T) {
	const w, h = 32, 32
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}

	opts := tcrtNeutralOptions()
	opts.Vignette = 0.6
	out, _, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT vignette: %v", err)
	}

	center := out.NRGBAAt(w/2, h/2)
	corner := out.NRGBAAt(0, 0)
	if int(center.R)-int(corner.R) < 100 {
		t.Fatalf("expected corner to be significantly darker than center: center=%+v corner=%+v", center, corner)
	}
}

func TestTexCRTDeterminismAndFileRoundTrip(t *testing.T) {
	const w, h = 40, 30
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 7) % 256),
				G: uint8((y * 11) % 256),
				B: uint8(((x + y) * 5) % 256),
				A: 255,
			})
		}
	}

	opts := DefaultTexCRTOptions()
	out1, rep1, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT run 1: %v", err)
	}
	out2, rep2, err := TexCRT(src, opts)
	if err != nil {
		t.Fatalf("TexCRT run 2: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("TexCRT is not deterministic")
	}
	if rep1 != rep2 {
		t.Fatalf("TexCRT reports differ: %+v vs %+v", rep1, rep2)
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "screen.png")
	outPath := filepath.Join(dir, "sub", "crt.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	frep, err := TexCRTFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexCRTFile: %v", err)
	}
	if frep.Input != inPath || frep.Output != outPath || frep.Width != w || frep.Height != h {
		t.Fatalf("unexpected file report: %+v", frep)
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
		t.Fatalf("file round-trip output differs from in-memory TexCRT")
	}
}

func TestTexCRTInvalidOptions(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	if _, _, err := TexCRT(nil, DefaultTexCRTOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := TexCRT(empty, DefaultTexCRTOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	bad := []func(*TexCRTOptions){
		func(o *TexCRTOptions) { o.Curvature = -0.1 },
		func(o *TexCRTOptions) { o.Curvature = 1.1 },
		func(o *TexCRTOptions) { o.Curvature = math.NaN() },
		func(o *TexCRTOptions) { o.Scanlines = -0.1 },
		func(o *TexCRTOptions) { o.Scanlines = 1.1 },
		func(o *TexCRTOptions) { o.ScanlinePitch = 0.5 },
		func(o *TexCRTOptions) { o.ScanlinePitch = math.Inf(1) },
		func(o *TexCRTOptions) { o.Phosphor = -0.1 },
		func(o *TexCRTOptions) { o.Phosphor = 1.1 },
		func(o *TexCRTOptions) { o.Chromatic = -0.1 },
		func(o *TexCRTOptions) { o.Chromatic = 16.5 },
		func(o *TexCRTOptions) { o.Vignette = -0.1 },
		func(o *TexCRTOptions) { o.Vignette = 1.1 },
		func(o *TexCRTOptions) { o.Brightness = 0 },
		func(o *TexCRTOptions) { o.Brightness = -1 },
		func(o *TexCRTOptions) { o.Brightness = 4.1 },
	}
	for i, mutate := range bad {
		opts := DefaultTexCRTOptions()
		mutate(&opts)
		if _, _, err := TexCRT(img, opts); err == nil {
			t.Fatalf("case %d: expected error for invalid opts %+v", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, img); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := TexCRTFile("", filepath.Join(dir, "out.png"), DefaultTexCRTOptions()); err == nil {
		t.Fatal("expected error for empty inPath")
	}
	if _, err := TexCRTFile(inPath, "", DefaultTexCRTOptions()); err == nil {
		t.Fatal("expected error for empty outPath")
	}
	if _, err := TexCRTFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexCRTOptions()); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}
