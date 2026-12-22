package mediatexspecaa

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

func tsmlTestGradient(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8(math.Round(float64(x) / float64(w-1) * 255.0))
			g := uint8(math.Round(float64(y) / float64(h-1) * 255.0))
			b := uint8(math.Round(float64(x+y) / float64(w+h-2) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: 255})
		}
	}
	return img
}

func TestTexSeamModesAndParse(t *testing.T) {
	modes := ListTexSeamModes()
	if len(modes) != 4 {
		t.Fatalf("expected 4 modes, got %d (%v)", len(modes), modes)
	}
	for _, m := range modes {
		parsed, err := ParseTexSeamMode(" " + string(m) + " ")
		if err != nil {
			t.Fatalf("ParseTexSeamMode(%q): %v", m, err)
		}
		if parsed != m {
			t.Fatalf("ParseTexSeamMode(%q) = %q, want %q", m, parsed, m)
		}
	}
	if _, err := ParseTexSeamMode("BLEND"); err != nil {
		t.Fatalf("expected case-insensitive parse, got %v", err)
	}
	if _, err := ParseTexSeamMode("bogus"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}
}

func TestTexSeamModesReduceGradientSeam(t *testing.T) {
	src := tsmlTestGradient(64, 64)

	for _, tc := range []struct {
		name           string
		mode           TexSeamMode
		maxAfterMAE    float64
		minReductionPc float64
	}{
		{name: "blend", mode: TexSeamBlend, maxAfterMAE: 0.03, minReductionPc: 95.0},
		{name: "mirror", mode: TexSeamMirror, maxAfterMAE: 0.0, minReductionPc: 100.0},
		{name: "edge", mode: TexSeamEdge, maxAfterMAE: 0.0, minReductionPc: 100.0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexSeamOptions()
			opts.Mode = tc.mode
			out, rep, err := MakeSeamlessImage(src, opts)
			if err != nil {
				t.Fatalf("MakeSeamlessImage(%s): %v", tc.mode, err)
			}
			if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 64 {
				t.Fatalf("unexpected dimensions %v", out.Bounds())
			}
			if rep.Before.HorizSeamMAE < 0.4 || rep.Before.VertSeamMAE < 0.4 {
				t.Fatalf("expected high initial seam MAE on gradient, got %+v", rep.Before)
			}
			if rep.After.OverallSeamMAE > tc.maxAfterMAE {
				t.Fatalf("%s: after OverallSeamMAE = %.6f, want <= %.6f", tc.mode, rep.After.OverallSeamMAE, tc.maxAfterMAE)
			}
			if rep.ReductionPct < tc.minReductionPc {
				t.Fatalf("%s: ReductionPct = %.2f, want >= %.2f", tc.mode, rep.ReductionPct, tc.minReductionPc)
			}
		})
	}
}

func TestTexSeamPreservesInteriorDetail(t *testing.T) {
	src := tsmlTestGradient(64, 64)
	cx, cy := 32, 32
	orig := src.NRGBAAt(cx, cy)

	for _, mode := range []TexSeamMode{TexSeamBlend, TexSeamEdge} {
		opts := DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Overlap = 0.2
		out, _, err := MakeSeamlessImage(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		if got := out.NRGBAAt(cx, cy); got != orig {
			t.Fatalf("mode %s modified interior pixel (%d,%d): got %v, want %v", mode, cx, cy, got, orig)
		}
	}
}

func TestTexSeamAxisIsolation(t *testing.T) {
	src := tsmlTestGradient(64, 64)

	// Horizontal-only (-axis x): horizontal seam drops dramatically, vertical seam untouched.
	for _, mode := range []TexSeamMode{TexSeamBlend, TexSeamMirror, TexSeamEdge} {
		opts := DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Axis = "x"
		_, rep, err := MakeSeamlessImage(src, opts)
		if err != nil {
			t.Fatalf("axis x (%s): %v", mode, err)
		}
		if rep.After.HorizSeamMAE > 0.03 {
			t.Fatalf("axis x (%s): expected low HorizSeamMAE, got %.6f", mode, rep.After.HorizSeamMAE)
		}
		if math.Abs(rep.After.VertSeamMAE-rep.Before.VertSeamMAE) > 0.02 {
			t.Fatalf("axis x (%s): vertical seam changed unexpectedly: before=%.6f after=%.6f",
				mode, rep.Before.VertSeamMAE, rep.After.VertSeamMAE)
		}
	}

	// Vertical-only (-axis y): vertical seam drops dramatically, horizontal seam untouched.
	for _, mode := range []TexSeamMode{TexSeamBlend, TexSeamMirror, TexSeamEdge} {
		opts := DefaultTexSeamOptions()
		opts.Mode = mode
		opts.Axis = "y"
		_, rep, err := MakeSeamlessImage(src, opts)
		if err != nil {
			t.Fatalf("axis y (%s): %v", mode, err)
		}
		if rep.After.VertSeamMAE > 0.03 {
			t.Fatalf("axis y (%s): expected low VertSeamMAE, got %.6f", mode, rep.After.VertSeamMAE)
		}
		if math.Abs(rep.After.HorizSeamMAE-rep.Before.HorizSeamMAE) > 0.02 {
			t.Fatalf("axis y (%s): horizontal seam changed unexpectedly: before=%.6f after=%.6f",
				mode, rep.Before.HorizSeamMAE, rep.After.HorizSeamMAE)
		}
	}
}

func TestTexSeamAuditOnly(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	src := tsmlTestGradient(32, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexSeamOptions()
	opts.AuditOnly = true
	out, rep, err := MakeSeamlessImage(src, opts)
	if err != nil {
		t.Fatalf("MakeSeamlessImage audit: %v", err)
	}
	if !bytes.Equal(out.Pix, src.Pix) {
		t.Fatalf("audit mode modified pixels")
	}
	if rep.After != rep.Before || rep.ReductionPct != 0 {
		t.Fatalf("unexpected audit report: %+v", rep)
	}

	// File audit must not require or write an output file.
	unusedOut := filepath.Join(dir, "should_not_exist.png")
	frep, err := MakeSeamlessFile(inPath, unusedOut, opts)
	if err != nil {
		t.Fatalf("MakeSeamlessFile audit: %v", err)
	}
	if frep.Output != "" {
		t.Fatalf("expected empty Output in audit mode, got %q", frep.Output)
	}
	if _, err := os.Stat(unusedOut); !os.IsNotExist(err) {
		t.Fatalf("audit mode wrote output file %s", unusedOut)
	}
}

func TestTexSeamFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "grad.png")
	src := tsmlTestGradient(48, 32)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	// PNG round-trip.
	pngOut := filepath.Join(dir, "seamless.png")
	repPNG, err := MakeSeamlessFile(inPath, pngOut, TexSeamOptions{})
	if err != nil {
		t.Fatalf("MakeSeamlessFile PNG: %v", err)
	}
	if repPNG.Input != inPath || repPNG.Output != pngOut || repPNG.Mode != "blend" || repPNG.Axis != "xy" {
		t.Fatalf("unexpected PNG report: %+v", repPNG)
	}
	if repPNG.After.OverallSeamMAE >= repPNG.Before.OverallSeamMAE*0.1 {
		t.Fatalf("expected large seam reduction on PNG, got %+v", repPNG)
	}

	// JPEG round-trip.
	jpgOut := filepath.Join(dir, "seamless.jpg")
	optsJPG := DefaultTexSeamOptions()
	optsJPG.Mode = TexSeamMirror
	repJPG, err := MakeSeamlessFile(inPath, jpgOut, optsJPG)
	if err != nil {
		t.Fatalf("MakeSeamlessFile JPG: %v", err)
	}
	if repJPG.Output != jpgOut || repJPG.After.OverallSeamMAE != 0 {
		t.Fatalf("unexpected JPG report: %+v", repJPG)
	}

	// Byte-exact determinism across repeated runs.
	for _, mode := range ListTexSeamModes() {
		opts := DefaultTexSeamOptions()
		opts.Mode = mode
		a, repA, err := MakeSeamlessImage(src, opts)
		if err != nil {
			t.Fatalf("run 1 (%s): %v", mode, err)
		}
		b, repB, err := MakeSeamlessImage(src, opts)
		if err != nil {
			t.Fatalf("run 2 (%s): %v", mode, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("mode %s is not byte-deterministic", mode)
		}
		if repA != repB {
			t.Fatalf("mode %s reports differ: %+v vs %+v", mode, repA, repB)
		}
	}
}

func TestTexSeamValidationErrors(t *testing.T) {
	src := tsmlTestGradient(16, 16)

	if _, _, err := MakeSeamlessImage(nil, TexSeamOptions{}); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := MakeSeamlessImage(image.NewNRGBA(image.Rect(0, 0, 0, 0)), TexSeamOptions{}); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badOpts := []TexSeamOptions{
		{Mode: "invalid"},
		{Overlap: 0.01, OverlapSet: true},
		{Overlap: 0.6, OverlapSet: true},
		{Overlap: math.NaN(), OverlapSet: true},
		{Overlap: math.Inf(1), OverlapSet: true},
		{Axis: "z"},
	}
	for i, opts := range badOpts {
		if _, _, err := MakeSeamlessImage(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}
	if _, err := MakeSeamlessFile("", filepath.Join(dir, "out.png"), TexSeamOptions{}); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := MakeSeamlessFile(inPath, "", TexSeamOptions{}); err == nil {
		t.Fatalf("expected error for empty output path without audit")
	}
	if _, err := MakeSeamlessFile(inPath, filepath.Join(dir, "out.bmp"), TexSeamOptions{}); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}

func TestTexSeamOffsetRollsWithoutBlending(t *testing.T) {
	src := tsmlTestGradient(16, 8)
	opts := DefaultTexSeamOptions()
	opts.Mode = TexSeamOffset
	opts.Axis = "x"
	out, rep, err := MakeSeamlessImage(src, opts)
	if err != nil {
		t.Fatal(err)
	}
	// -axis x rolls by half the width only.
	if rep.OffsetX != 8 || rep.OffsetY != 0 {
		t.Fatalf("unexpected offsets: %+v", rep)
	}
	for y := range 8 {
		for x := range 16 {
			if out.NRGBAAt(x, y) != src.NRGBAAt((x+8)%16, y) {
				t.Fatalf("pixel (%d, %d) is not the rolled source", x, y)
			}
		}
	}
}
