package mediatrimsheet

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func TestTexWrapBlendEliminatesSeamAndKeepsCenter(t *testing.T) {
	const w, h = 64, 48
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			r := uint8((x * 255) / (w - 1))
			g := uint8((y * 255) / (h - 1))
			b := uint8(((x + y) * 255) / (w + h - 2))
			a := uint8(220)
			if x == w/2 && y == h/2 {
				r, g, b, a = 12, 240, 180, 144
			}
			src.SetNRGBA(x, y, color.NRGBA{R: r, G: g, B: b, A: a})
		}
	}

	opts := DefaultTexWrapOptions()
	out, rep, err := WrapTex(src, opts)
	if err != nil {
		t.Fatalf("WrapTex blend: %v", err)
	}
	if rep.Width != w || rep.Height != h || rep.Mode != TexWrapModeBlend || !rep.Unroll || rep.Feather != 0.25 {
		t.Fatalf("unexpected report metadata: %+v", rep)
	}
	if rep.SeamMAEBefore < 0.45 {
		t.Fatalf("expected high input seam MAE on non-tileable gradient, got %.6f", rep.SeamMAEBefore)
	}
	if rep.SeamMAEAfter > 0.03 {
		t.Fatalf("expected blend mode to eliminate outer seam, got before=%.6f after=%.6f", rep.SeamMAEBefore, rep.SeamMAEAfter)
	}

	// Center pixel must remain verbatim when Unroll=true.
	gotCenter := out.NRGBAAt(w/2, h/2)
	wantCenter := color.NRGBA{R: 12, G: 240, B: 180, A: 144}
	if gotCenter != wantCenter {
		t.Fatalf("center pixel changed with Unroll=true: got %+v, want %+v", gotCenter, wantCenter)
	}

	// Unroll=false keeps the rolled layout where the original center moves to (0, 0)
	// and outer borders remain seamless.
	optsRolled := DefaultTexWrapOptions()
	optsRolled.Unroll = false
	outRolled, repRolled, err := WrapTex(src, optsRolled)
	if err != nil {
		t.Fatalf("WrapTex blend unroll=false: %v", err)
	}
	if repRolled.Unroll {
		t.Fatalf("expected report Unroll=false")
	}
	if repRolled.SeamMAEAfter > 0.03 {
		t.Fatalf("expected unroll=false to remain seamless at outer borders, got %.6f", repRolled.SeamMAEAfter)
	}
	if got := outRolled.NRGBAAt(0, 0); got != wantCenter {
		t.Fatalf("expected original center at (0,0) when Unroll=false, got %+v, want %+v", got, wantCenter)
	}
}

func TestTexWrapOffsetFractionalAndPixels(t *testing.T) {
	const w, h = 32, 24
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 7) % 256),
				G: uint8((y * 11) % 256),
				B: uint8(((x + y) * 5) % 256),
				A: uint8(100 + (x+y)%155),
			})
		}
	}

	opts := DefaultTexWrapOptions()
	opts.Mode = TexWrapModeOffset
	rolled1, rep1, err := WrapTex(src, opts)
	if err != nil {
		t.Fatalf("WrapTex offset 1: %v", err)
	}
	if rep1.Mode != TexWrapModeOffset || rep1.PixelOffsetX != w/2 || rep1.PixelOffsetY != h/2 {
		t.Fatalf("unexpected offset report: %+v", rep1)
	}
	if got, want := rolled1.NRGBAAt(w/2, h/2), src.NRGBAAt(0, 0); got != want {
		t.Fatalf("offset (0.5, 0.5) did not move (0,0) to (w/2,h/2): got %+v, want %+v", got, want)
	}

	// Rolling by (0.5, 0.5) twice on even dimensions is an exact involution.
	rolled2, _, err := WrapTex(rolled1, opts)
	if err != nil {
		t.Fatalf("WrapTex offset 2: %v", err)
	}
	if !bytes.Equal(rolled2.Pix, src.Pix) {
		t.Fatalf("expected double (0.5, 0.5) offset to recover exact original image")
	}

	// Explicit pixel offsets (including negative) override fractional shifts.
	optsPx := DefaultTexWrapOptions()
	optsPx.Mode = TexWrapModeOffset
	optsPx.PxX = -5
	optsPx.PxXSet = true
	optsPx.PxY = 7
	optsPx.PxYSet = true
	outPx, repPx, err := WrapTex(src, optsPx)
	if err != nil {
		t.Fatalf("WrapTex pixel offset: %v", err)
	}
	if repPx.PixelOffsetX != -5 || repPx.PixelOffsetY != 7 {
		t.Fatalf("unexpected pixel offset report: %+v", repPx)
	}
	if got, want := outPx.NRGBAAt(0, 7), src.NRGBAAt(5, 0); got != want {
		t.Fatalf("pixel offset (-5, 7) mismatch at (0,7): got %+v, want %+v", got, want)
	}
}

func TestTexWrapMirrorSameSizeAndExpand(t *testing.T) {
	const w, h = 24, 16
	src := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			src.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / (w - 1)),
				G: uint8((y * 255) / (h - 1)),
				B: uint8(40 + ((x*3 + y*5) % 180)),
				A: uint8(120 + (x*4)%135),
			})
		}
	}

	// Default mirror preserves input dimensions and guarantees SeamMAEAfter == 0.
	optsSame := DefaultTexWrapOptions()
	optsSame.Mode = TexWrapModeMirror
	outSame, repSame, err := WrapTex(src, optsSame)
	if err != nil {
		t.Fatalf("WrapTex mirror same-size: %v", err)
	}
	if repSame.Width != w || repSame.Height != h || repSame.Expand {
		t.Fatalf("unexpected mirror same-size report: %+v", repSame)
	}
	if repSame.SeamMAEBefore < 0.35 {
		t.Fatalf("expected high input seam MAE, got %.6f", repSame.SeamMAEBefore)
	}
	if repSame.SeamMAEAfter != 0 {
		t.Fatalf("expected zero seam MAE for mirror mode, got %.6f", repSame.SeamMAEAfter)
	}
	for y := range h {
		if outSame.NRGBAAt(0, y) != outSame.NRGBAAt(w-1, y) {
			t.Fatalf("left/right border mismatch at y=%d", y)
		}
	}
	for x := range w {
		if outSame.NRGBAAt(x, 0) != outSame.NRGBAAt(x, h-1) {
			t.Fatalf("top/bottom border mismatch at x=%d", x)
		}
	}

	// Expanded mirror doubles dimensions with exact 2x2 mirrored quadrants.
	optsExp := DefaultTexWrapOptions()
	optsExp.Mode = TexWrapModeMirror
	optsExp.Expand = true
	outExp, repExp, err := WrapTex(src, optsExp)
	if err != nil {
		t.Fatalf("WrapTex mirror expand: %v", err)
	}
	if repExp.Width != w*2 || repExp.Height != h*2 || !repExp.Expand {
		t.Fatalf("unexpected mirror expand report: %+v", repExp)
	}
	if repExp.SeamMAEAfter != 0 {
		t.Fatalf("expected zero seam MAE for expanded mirror mode, got %.6f", repExp.SeamMAEAfter)
	}
	// Check all four corners equal src(0, 0) verbatim (including alpha).
	wantCorner := src.NRGBAAt(0, 0)
	for _, pt := range [][2]int{{0, 0}, {w*2 - 1, 0}, {0, h*2 - 1}, {w*2 - 1, h*2 - 1}} {
		if got := outExp.NRGBAAt(pt[0], pt[1]); got != wantCorner {
			t.Fatalf("expanded mirror corner (%d,%d): got %+v, want %+v", pt[0], pt[1], got, wantCorner)
		}
	}
	// Check center seam mirrors src(w-1, h-1) across all four center pixels.
	wantInner := src.NRGBAAt(w-1, h-1)
	for _, pt := range [][2]int{{w - 1, h - 1}, {w, h - 1}, {w - 1, h}, {w, h}} {
		if got := outExp.NRGBAAt(pt[0], pt[1]); got != wantInner {
			t.Fatalf("expanded mirror center (%d,%d): got %+v, want %+v", pt[0], pt[1], got, wantInner)
		}
	}
}

func TestTexWrapUniformAndDeterminism(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: 90, G: 140, B: 210, A: 175})
		}
	}

	for _, mode := range []string{TexWrapModeOffset, TexWrapModeBlend, TexWrapModeMirror} {
		opts := DefaultTexWrapOptions()
		opts.Mode = mode
		out1, rep1, err := WrapTex(src, opts)
		if err != nil {
			t.Fatalf("WrapTex %s run 1: %v", mode, err)
		}
		out2, rep2, err := WrapTex(src, opts)
		if err != nil {
			t.Fatalf("WrapTex %s run 2: %v", mode, err)
		}
		if !bytes.Equal(out1.Pix, src.Pix) {
			t.Fatalf("mode %s: expected uniform image to be exact identity", mode)
		}
		if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
			t.Fatalf("mode %s: expected deterministic output", mode)
		}
		if rep1.SeamMAEBefore != 0 || rep1.SeamMAEAfter != 0 {
			t.Fatalf("mode %s: expected zero seam MAE on uniform image, got %+v", mode, rep1)
		}
	}
}

func TestTexWrapFileAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 17), G: uint8(y * 17), B: 128, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep, err := WrapTexFile(inPath, outPath, TexWrapOptions{})
	if err != nil {
		t.Fatalf("WrapTexFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 || rep.Mode != TexWrapModeBlend {
		t.Fatalf("unexpected file report: %+v", rep)
	}
	if rep.SeamMAEAfter >= rep.SeamMAEBefore {
		t.Fatalf("expected seam reduction in file report: before=%.6f after=%.6f", rep.SeamMAEBefore, rep.SeamMAEAfter)
	}

	if _, _, err := WrapTex(nil, DefaultTexWrapOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := WrapTexFile("", outPath, DefaultTexWrapOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := WrapTexFile(inPath, "", DefaultTexWrapOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := WrapTexFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexWrapOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}

	badOpts := []TexWrapOptions{
		{Mode: "invalid"},
		{ShiftX: -0.1, ShiftXSet: true},
		{ShiftX: 1.0, ShiftXSet: true},
		{ShiftX: math.NaN(), ShiftXSet: true},
		{ShiftY: -0.1, ShiftYSet: true},
		{ShiftY: 1.0, ShiftYSet: true},
		{ShiftY: math.Inf(1), ShiftYSet: true},
		{Feather: 0, FeatherSet: true},
		{Feather: -0.1, FeatherSet: true},
		{Feather: 0.6, FeatherSet: true},
		{Feather: math.NaN(), FeatherSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := WrapTex(src, opts); err == nil {
			t.Fatalf("badOpts[%d] (%+v): expected validation error", i, opts)
		}
	}
}
