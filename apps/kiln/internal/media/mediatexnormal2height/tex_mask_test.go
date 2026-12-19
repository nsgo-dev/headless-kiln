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
	if len(modes) != 5 {
		t.Fatalf("got %d modes, want 5", len(modes))
	}
	for _, m := range modes {
		parsed, err := ParseTexMaskMode(string(m))
		if err != nil || parsed != m {
			t.Fatalf("ParseTexMaskMode(%q) = (%q, %v), want (%q, nil)", m, parsed, err, m)
		}
	}
	if _, err := ParseTexMaskMode("bogus"); err == nil {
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

func TestTexMaskThreshold(t *testing.T) {
	// 32x32 white square centered in 64x64 image -> exact 25% foreground.
	src := tmskCenteredSquare(64, 64, 16, 16, 32)
	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskThreshold

	out, rep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMask threshold: %v", err)
	}
	if rep.Mode != "threshold" || rep.Source != "luma" || rep.Width != 64 || rep.Height != 64 {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if math.Abs(rep.ForegroundPct-25.0) > 1e-9 {
		t.Fatalf("ForegroundPct = %.6f, want 25.0", rep.ForegroundPct)
	}
	if out.NRGBAAt(32, 32).R != 255 || out.NRGBAAt(0, 0).R != 0 || out.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("unexpected threshold pixels: center=%v corner=%v", out.NRGBAAt(32, 32), out.NRGBAAt(0, 0))
	}

	// Softness smoothstep on a horizontal gradient produces intermediate values.
	grad := image.NewNRGBA(image.Rect(0, 0, 256, 4))
	for y := range 4 {
		for x := range 256 {
			v := uint8(x)
			grad.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	opts.Softness = 0.2
	softOut, _, err := GenerateTextureMask(grad, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMask threshold soft: %v", err)
	}
	if softOut.NRGBAAt(0, 0).R != 0 || softOut.NRGBAAt(255, 0).R != 255 {
		t.Fatalf("expected gradient endpoints 0 and 255, got %d and %d", softOut.NRGBAAt(0, 0).R, softOut.NRGBAAt(255, 0).R)
	}
	mid := softOut.NRGBAAt(128, 0).R
	if mid < 120 || mid > 136 {
		t.Fatalf("expected midpoint near 128 with smoothstep, got %d", mid)
	}
	q1 := softOut.NRGBAAt(102, 0).R
	q3 := softOut.NRGBAAt(154, 0).R
	if !(0 < q1 && q1 < mid && mid < q3 && q3 < 255) {
		t.Fatalf("expected smooth monotonic transition, got q1=%d mid=%d q3=%d", q1, mid, q3)
	}
}

func TestTexMaskSDF(t *testing.T) {
	// 32x32 white square at [16..48) in 64x64 image.
	src := tmskCenteredSquare(64, 64, 16, 16, 32)
	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskSDF
	opts.Spread = 16.0

	out, rep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMask sdf: %v", err)
	}
	if rep.Mode != "sdf" {
		t.Fatalf("mode = %q, want sdf", rep.Mode)
	}

	center := out.NRGBAAt(32, 32).R
	insideEdge := out.NRGBAAt(47, 32).R
	outsideEdge := out.NRGBAAt(48, 32).R
	farOutside := out.NRGBAAt(63, 32).R

	if center <= 220 {
		t.Fatalf("expected SDF center well above 128, got %d", center)
	}
	if insideEdge <= 128 || insideEdge > 140 {
		t.Fatalf("expected inside boundary pixel just above 128, got %d", insideEdge)
	}
	if outsideEdge >= 128 || outsideEdge < 116 {
		t.Fatalf("expected outside boundary pixel just below 128, got %d", outsideEdge)
	}
	if farOutside >= 20 {
		t.Fatalf("expected far outside pixel near 0, got %d", farOutside)
	}

	// Monotonic radial falloff from center (32, 32) rightward to (63, 32).
	prev := out.NRGBAAt(32, 32).R
	for x := 33; x < 64; x++ {
		cur := out.NRGBAAt(x, 32).R
		if cur > prev {
			t.Fatalf("SDF not monotonically non-increasing at x=%d: prev=%d cur=%d", x, prev, cur)
		}
		prev = cur
	}
	// Monotonic diagonal falloff from center (32, 32) to corner (63, 63).
	prev = out.NRGBAAt(32, 32).R
	for d := 1; d < 32; d++ {
		cur := out.NRGBAAt(32+d, 32+d).R
		if cur > prev {
			t.Fatalf("SDF diagonal not monotonically non-increasing at d=%d: prev=%d cur=%d", d, prev, cur)
		}
		prev = cur
	}

	// All-white and all-black edge cases must not produce NaN or panic.
	allWhite := tmskCenteredSquare(16, 16, 0, 0, 16)
	wOut, _, err := GenerateTextureMask(allWhite, opts)
	if err != nil {
		t.Fatalf("all-white SDF: %v", err)
	}
	if wOut.NRGBAAt(8, 8).R != 255 {
		t.Fatalf("all-white SDF pixel = %d, want 255", wOut.NRGBAAt(8, 8).R)
	}
	allBlack := tmskCenteredSquare(16, 16, 0, 0, 0)
	bOut, _, err := GenerateTextureMask(allBlack, opts)
	if err != nil {
		t.Fatalf("all-black SDF: %v", err)
	}
	if bOut.NRGBAAt(8, 8).R != 0 {
		t.Fatalf("all-black SDF pixel = %d, want 0", bOut.NRGBAAt(8, 8).R)
	}
}

func TestTexMaskSobel(t *testing.T) {
	src := tmskCenteredSquare(64, 64, 16, 16, 32)
	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskSobel

	out, _, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("GenerateTextureMask sobel: %v", err)
	}
	// Interior and exterior away from the 1-pixel border must be 0.
	if v := out.NRGBAAt(32, 32).R; v != 0 {
		t.Fatalf("expected sobel interior = 0, got %d", v)
	}
	if v := out.NRGBAAt(4, 4).R; v != 0 {
		t.Fatalf("expected sobel exterior = 0, got %d", v)
	}
	// Perimeter pixels must peak at 255.
	if v := out.NRGBAAt(16, 32).R; v < 240 {
		t.Fatalf("expected sobel left edge peak, got %d", v)
	}
	if v := out.NRGBAAt(32, 16).R; v < 240 {
		t.Fatalf("expected sobel top edge peak, got %d", v)
	}
}

func TestTexMaskErodeAndDilate(t *testing.T) {
	src := tmskCenteredSquare(64, 64, 16, 16, 32)

	baseOpts := DefaultTexMaskOptions()
	baseOpts.Mode = TexMaskThreshold
	_, baseRep, err := GenerateTextureMask(src, baseOpts)
	if err != nil {
		t.Fatalf("threshold: %v", err)
	}

	erodeOpts := DefaultTexMaskOptions()
	erodeOpts.Mode = TexMaskErode
	erodeOpts.Radius = 3
	_, erodeRep, err := GenerateTextureMask(src, erodeOpts)
	if err != nil {
		t.Fatalf("erode: %v", err)
	}
	if !(erodeRep.ForegroundPct > 0 && erodeRep.ForegroundPct < baseRep.ForegroundPct) {
		t.Fatalf("expected erode ForegroundPct (%.2f) < base (%.2f)", erodeRep.ForegroundPct, baseRep.ForegroundPct)
	}

	dilateOpts := DefaultTexMaskOptions()
	dilateOpts.Mode = TexMaskDilate
	dilateOpts.Radius = 3
	_, dilateRep, err := GenerateTextureMask(src, dilateOpts)
	if err != nil {
		t.Fatalf("dilate: %v", err)
	}
	if !(dilateRep.ForegroundPct > baseRep.ForegroundPct && dilateRep.ForegroundPct < 100.0) {
		t.Fatalf("expected dilate ForegroundPct (%.2f) > base (%.2f)", dilateRep.ForegroundPct, baseRep.ForegroundPct)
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
	opts.Mode = TexMaskThreshold
	opts.Source = "alpha"

	out, rep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("source alpha: %v", err)
	}
	if math.Abs(rep.ForegroundPct-50.0) > 1e-9 {
		t.Fatalf("alpha ForegroundPct = %.4f, want 50.0", rep.ForegroundPct)
	}
	if out.NRGBAAt(2, 8).R != 255 || out.NRGBAAt(12, 8).R != 0 {
		t.Fatalf("unexpected alpha mask pixels: left=%d right=%d", out.NRGBAAt(2, 8).R, out.NRGBAAt(12, 8).R)
	}

	opts.Invert = true
	invOut, invRep, err := GenerateTextureMask(src, opts)
	if err != nil {
		t.Fatalf("source alpha invert: %v", err)
	}
	if math.Abs(invRep.ForegroundPct-50.0) > 1e-9 {
		t.Fatalf("inverted alpha ForegroundPct = %.4f, want 50.0", invRep.ForegroundPct)
	}
	if invOut.NRGBAAt(2, 8).R != 0 || invOut.NRGBAAt(12, 8).R != 255 {
		t.Fatalf("expected inverted pixels: left=%d right=%d", invOut.NRGBAAt(2, 8).R, invOut.NRGBAAt(12, 8).R)
	}
}

func TestTexMaskFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "decal.png")
	outA := filepath.Join(dir, "sdf_a.png")
	outB := filepath.Join(dir, "sdf_b.png")

	src := tmskCenteredSquare(48, 48, 12, 12, 24)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexMaskOptions()
	opts.Mode = TexMaskSDF
	opts.Spread = 12.0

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
		{Mode: "invalid"},
		{Source: "invalid"},
		{Threshold: -0.1, ThresholdSet: true},
		{Threshold: 1.5, ThresholdSet: true},
		{Softness: -0.1},
		{Softness: 0.6},
		{Spread: 0.5, SpreadSet: true},
		{Spread: 200.0, SpreadSet: true},
		{Radius: -1, RadiusSet: true},
		{Radius: 64, RadiusSet: true},
	}
	for i, tc := range badCases {
		if _, _, err := GenerateTextureMask(src, tc); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, tc)
		}
	}
}
