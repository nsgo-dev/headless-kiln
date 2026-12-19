package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func thlfTestGradientImage(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / max(1, w-1))
			g := uint8((y * 255) / max(1, h-1))
			b := uint8(((x + y) * 255) / max(1, w+h-2))
			a := uint8(255)
			if x < 4 && y < 4 {
				a = 96
			} else if x >= w-4 && y >= h-4 {
				a = 0
			}
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}
	return img
}

func thlfSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexHalftoneModes(t *testing.T) {
	src := thlfTestGradientImage(48, 48)
	modes := []string{
		TexHalftoneModeMono,
		TexHalftoneModeCMYK,
		TexHalftoneModeColor,
	}

	outs := make(map[string]*image.NRGBA, len(modes))
	for _, mode := range modes {
		opts := DefaultTexHalftoneOptions()
		opts.Mode = mode
		opts.CellSize = 8
		out, rep, err := ApplyTexHalftone(src, opts)
		if err != nil {
			t.Fatalf("mode %q: unexpected error: %v", mode, err)
		}
		if rep.Width != 48 || rep.Height != 48 || rep.Mode != mode || rep.Shape != TexHalftoneShapeCircle {
			t.Fatalf("mode %q: unexpected report %+v", mode, rep)
		}
		if rep.MeanInkCoverage <= 0.05 || rep.MeanInkCoverage >= 0.95 {
			t.Fatalf("mode %q: expected intermediate mean ink coverage, got %v", mode, rep.MeanInkCoverage)
		}
		outs[mode] = out
	}

	if bytes.Equal(outs[TexHalftoneModeMono].Pix, outs[TexHalftoneModeCMYK].Pix) {
		t.Fatal("expected mono and cmyk outputs to differ")
	}
	if bytes.Equal(outs[TexHalftoneModeMono].Pix, outs[TexHalftoneModeColor].Pix) {
		t.Fatal("expected mono and color outputs to differ")
	}
	if bytes.Equal(outs[TexHalftoneModeCMYK].Pix, outs[TexHalftoneModeColor].Pix) {
		t.Fatal("expected cmyk and color outputs to differ")
	}
}

func TestTexHalftoneShapes(t *testing.T) {
	src := thlfSolidImage(48, 48, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	shapes := []string{
		TexHalftoneShapeCircle,
		TexHalftoneShapeDiamond,
		TexHalftoneShapeLine,
		TexHalftoneShapeSquare,
	}

	outs := make(map[string]*image.NRGBA, len(shapes))
	for _, shape := range shapes {
		opts := DefaultTexHalftoneOptions()
		opts.Shape = shape
		opts.CellSize = 10
		opts.Angle = 30
		out, rep, err := ApplyTexHalftone(src, opts)
		if err != nil {
			t.Fatalf("shape %q: unexpected error: %v", shape, err)
		}
		if rep.Shape != shape {
			t.Fatalf("shape %q: report shape=%q", shape, rep.Shape)
		}
		if rep.MeanInkCoverage <= 0.1 || rep.MeanInkCoverage >= 0.9 {
			t.Fatalf("shape %q: expected mid-gray coverage, got %v", shape, rep.MeanInkCoverage)
		}
		outs[shape] = out
	}

	for i := range shapes {
		for j := i + 1; j < len(shapes); j++ {
			a, b := shapes[i], shapes[j]
			if bytes.Equal(outs[a].Pix, outs[b].Pix) {
				t.Fatalf("expected shapes %q and %q to produce distinct patterns", a, b)
			}
		}
	}
}

func TestTexHalftoneInvert(t *testing.T) {
	bright := thlfSolidImage(32, 32, color.NRGBA{R: 230, G: 230, B: 230, A: 255})

	normalOpts := DefaultTexHalftoneOptions()
	_, normalRep, err := ApplyTexHalftone(bright, normalOpts)
	if err != nil {
		t.Fatalf("normal: %v", err)
	}

	invOpts := DefaultTexHalftoneOptions()
	invOpts.Invert = true
	_, invRep, err := ApplyTexHalftone(bright, invOpts)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}

	if normalRep.MeanInkCoverage >= 0.3 {
		t.Fatalf("expected low ink coverage on bright image without invert, got %v", normalRep.MeanInkCoverage)
	}
	if invRep.MeanInkCoverage <= 0.7 {
		t.Fatalf("expected high ink coverage on bright image with invert, got %v", invRep.MeanInkCoverage)
	}
}

func TestTexHalftoneMixZeroIdentity(t *testing.T) {
	src := thlfTestGradientImage(32, 32)
	opts := DefaultTexHalftoneOptions()
	opts.Mix = 0

	out, _, err := ApplyTexHalftone(src, opts)
	if err != nil {
		t.Fatalf("mix=0: %v", err)
	}
	if !bytes.Equal(src.Pix, out.Pix) {
		t.Fatal("expected mix=0 output to be bit-exact identical to input")
	}
}

func TestTexHalftoneAlphaPreservation(t *testing.T) {
	src := thlfTestGradientImage(32, 32)
	for _, mode := range []string{TexHalftoneModeMono, TexHalftoneModeCMYK, TexHalftoneModeColor} {
		opts := DefaultTexHalftoneOptions()
		opts.Mode = mode
		out, _, err := ApplyTexHalftone(src, opts)
		if err != nil {
			t.Fatalf("mode %q: %v", mode, err)
		}
		for y := range 32 {
			for x := range 32 {
				wantA := src.NRGBAAt(x, y).A
				gotA := out.NRGBAAt(x, y).A
				if gotA != wantA {
					t.Fatalf("mode %q pixel (%d,%d): alpha=%d, want %d", mode, x, y, gotA, wantA)
				}
			}
		}
	}
}

func TestTexHalftoneDeterminism(t *testing.T) {
	src := thlfTestGradientImage(40, 36)
	opts := TexHalftoneOptions{} // verify zero-value defaults too

	out1, rep1, err := ApplyTexHalftone(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	out2, rep2, err := ApplyTexHalftone(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatal("expected deterministic pixel output across runs")
	}
	if rep1 != rep2 {
		t.Fatalf("expected identical reports, got %+v vs %+v", rep1, rep2)
	}
	if rep1.Mode != TexHalftoneModeMono || rep1.Shape != TexHalftoneShapeCircle || rep1.CellSize != 8.0 || rep1.Angle != 45.0 {
		t.Fatalf("unexpected zero-value defaults report: %+v", rep1)
	}
}

func TestTexHalftoneInvalidOptions(t *testing.T) {
	src := thlfSolidImage(16, 16, color.NRGBA{R: 100, G: 150, B: 200, A: 255})

	if _, _, err := ApplyTexHalftone(nil, DefaultTexHalftoneOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	empty := image.NewNRGBA(image.Rect(0, 0, 0, 0))
	if _, _, err := ApplyTexHalftone(empty, DefaultTexHalftoneOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	cases := []struct {
		name string
		mut  func(*TexHalftoneOptions)
	}{
		{"bad mode", func(o *TexHalftoneOptions) { o.Mode = "duotone" }},
		{"bad shape", func(o *TexHalftoneOptions) { o.Shape = "triangle" }},
		{"cell too small", func(o *TexHalftoneOptions) { o.CellSize = 1.5 }},
		{"cell too large", func(o *TexHalftoneOptions) { o.CellSize = 200 }},
		{"cell NaN", func(o *TexHalftoneOptions) { o.CellSize = math.NaN() }},
		{"angle Inf", func(o *TexHalftoneOptions) { o.Angle = math.Inf(1) }},
		{"contrast too low", func(o *TexHalftoneOptions) { o.Contrast = 0.05 }},
		{"contrast too high", func(o *TexHalftoneOptions) { o.Contrast = 5.0 }},
		{"softness negative", func(o *TexHalftoneOptions) { o.Softness = -0.1 }},
		{"softness > 1", func(o *TexHalftoneOptions) { o.Softness = 1.2 }},
		{"mix negative", func(o *TexHalftoneOptions) { o.Mix = -0.1 }},
		{"mix > 1", func(o *TexHalftoneOptions) { o.Mix = 1.5 }},
		{"bad ink hex", func(o *TexHalftoneOptions) { o.InkColor = "#12345" }},
		{"bad paper hex", func(o *TexHalftoneOptions) { o.PaperColor = "zzzzzz" }},
	}

	for _, tc := range cases {
		opts := DefaultTexHalftoneOptions()
		tc.mut(&opts)
		if _, _, err := ApplyTexHalftone(src, opts); err == nil {
			t.Fatalf("case %q: expected error, got nil", tc.name)
		}
	}
}

func TestTexHalftoneFileRoundtripAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := thlfTestGradientImage(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	opts := DefaultTexHalftoneOptions()
	opts.Mode = TexHalftoneModeCMYK
	opts.Shape = TexHalftoneShapeDiamond
	rep, err := ApplyTexHalftoneFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ApplyTexHalftoneFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 32 || rep.Height != 32 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	if _, err := ApplyTexHalftoneFile("", outPath, opts); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := ApplyTexHalftoneFile(inPath, "", opts); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := ApplyTexHalftoneFile(inPath, filepath.Join(dir, "out.jpg"), opts); err == nil {
		t.Fatal("expected error for non-png output extension")
	}
}
