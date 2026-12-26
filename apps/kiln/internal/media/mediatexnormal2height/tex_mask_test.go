package mediatexnormal2height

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

func tmskCenteredSquare(w, h, x0, y0, size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			if x >= x0 && x < x0+size && y >= y0 && y < y0+size {
				img.SetNRGBA(x, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
			} else {
				img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
			}
		}
	}
	return img
}

func TestTexMaskModesAndParsing(t *testing.T) {
	modes := ListTexMaskModes()
	if len(modes) != 2 {
		t.Fatalf("got %d modes, want 2", len(modes))
	}
	for _, m := range modes {
		parsed, err := ParseTexMaskMode(string(m))
		if err != nil || parsed != m {
			t.Fatalf("ParseTexMaskMode(%q) = (%q, %v), want (%q, nil)", m, parsed, err, m)
		}
	}
	if _, err := ParseTexMaskMode("sdf"); err == nil {
		t.Fatalf("expected error for unknown mode")
	}

	for _, s := range []string{"", "luma", "alpha", "r", "g", "b", "ALPHA"} {
		if _, err := ParseTexMaskSource(s); err != nil {
			t.Fatalf("ParseTexMaskSource(%q) unexpected error: %v", s, err)
		}
	}
	if _, err := ParseTexMaskSource("cmyk"); err == nil {
		t.Fatalf("expected error for unknown source")
	}
}

func TestTexMaskErodeAndDilate(t *testing.T) {
	src := tmskCenteredSquare(64, 64, 16, 16, 32)

	const basePct = 25.0 // the 32x32 square of the 64x64 image

	erodeOpts := DefaultTexMaskOptions()
	erodeOpts.Mode = TexMaskErode
	erodeOpts.Radius = 3
	_, erodeRep, err := GenerateTextureMask(src, erodeOpts)
	if err != nil {
		t.Fatalf("erode: %v", err)
	}
	if !(erodeRep.ForegroundPct > 0 && erodeRep.ForegroundPct < basePct) {
		t.Fatalf("expected erode ForegroundPct (%.2f) < base (%.2f)", erodeRep.ForegroundPct, basePct)
	}

	dilateOpts := DefaultTexMaskOptions()
	dilateOpts.Mode = TexMaskDilate
	dilateOpts.Radius = 3
	_, dilateRep, err := GenerateTextureMask(src, dilateOpts)
	if err != nil {
		t.Fatalf("dilate: %v", err)
	}
	if !(dilateRep.ForegroundPct > basePct && dilateRep.ForegroundPct < 100.0) {
		t.Fatalf("expected dilate ForegroundPct (%.2f) > base (%.2f)", dilateRep.ForegroundPct, basePct)
	}
}

func TestTexMaskSourceAlphaAndInvert(t *testing.T) {
	// Black RGB everywhere, but alpha = 255 in the left half and 0 in the right half.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			a := uint8(0)
			if x < 8 {
				a = 255
			}
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: a})
		}
	}

	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskDilate
	opts.Radius = 1
	opts.Source = "alpha"

	const want = 100.0 * 9 / 16 // the left half and the column it grows by
	out, rep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("source alpha: %v", err)
	}
	if math.Abs(rep.ForegroundPct-want) > 1e-9 {
		t.Fatalf("alpha ForegroundPct = %.4f, want %.4f", rep.ForegroundPct, want)
	}
	if out.NRGBAAt(2, 8).R != 255 || out.NRGBAAt(12, 8).R != 0 {
		t.Fatalf("unexpected alpha mask pixels: left=%d right=%d", out.NRGBAAt(2, 8).R, out.NRGBAAt(12, 8).R)
	}

	opts.Invert = true
	invOut, invRep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("source alpha invert: %v", err)
	}
	if math.Abs(invRep.ForegroundPct-(100-want)) > 1e-9 {
		t.Fatalf("inverted alpha ForegroundPct = %.4f, want %.4f", invRep.ForegroundPct, 100-want)
	}
	if invOut.NRGBAAt(2, 8).R != 0 || invOut.NRGBAAt(12, 8).R != 255 {
		t.Fatalf("expected inverted pixels: left=%d right=%d", invOut.NRGBAAt(2, 8).R, invOut.NRGBAAt(12, 8).R)
	}
}

func TestTexMaskFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	outA := filepath.Join(dir, "a.png")
	outB := filepath.Join(dir, "b.png")

	src := tmskCenteredSquare(48, 48, 12, 12, 24)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskErode

	repA, err := GenerateTextureMaskFile(inPath, outA, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMaskFile A: %v", err)
	}
	repB, err := GenerateTextureMaskFile(inPath, outB, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMaskFile B: %v", err)
	}
	if repA.Input != inPath || repA.Output != outA || repA.Width != 48 || repA.Height != 48 {
		t.Fatalf("unexpected report: %+v", repA)
	}
	if repA.ForegroundPct != repB.ForegroundPct || repA.MeanValue != repB.MeanValue {
		t.Fatalf("non-deterministic reports: A=%+v B=%+v", repA, repB)
	}

	bytesA, err := os.ReadFile(outA)
	if err != nil {
		t.Fatalf("read A: %v", err)
	}
	bytesB, err := os.ReadFile(outB)
	if err != nil {
		t.Fatalf("read B: %v", err)
	}
	if !bytes.Equal(bytesA, bytesB) {
		t.Fatalf("non-deterministic PNG output bytes")
	}
}

func TestTexMaskValidationErrors(t *testing.T) {
	src := tmskCenteredSquare(8, 8, 2, 2, 4)

	if _, _, err := GenerateTextureMask(nil, DefaultTexMaskOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badCases := []TexMaskOptions{
		{},
		{Mode: "invalid"},
		{Mode: TexMaskErode, Source: "invalid"},
		{Mode: TexMaskErode, Threshold: -0.1, ThresholdSet: true},
		{Mode: TexMaskErode, Threshold: 1.5, ThresholdSet: true},
		{Mode: TexMaskErode, Radius: -1, RadiusSet: true},
		{Mode: TexMaskErode, Radius: 64, RadiusSet: true},
	}
	for i, tc := range badCases {
		if _, _, err := GenerateTextureMask(src, tc); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
