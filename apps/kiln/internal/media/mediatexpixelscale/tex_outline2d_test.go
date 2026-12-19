package mediatexpixelscale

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

func to2dMakeCenteredSquare(canvasW, canvasH, sqSize int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, canvasW, canvasH))
	x0 := (canvasW - sqSize) / 2
	y0 := (canvasH - sqSize) / 2
	for y := y0; y < y0+sqSize; y++ {
		for x := x0; x < x0+sqSize; x++ {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexOutline2DPixel4(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	src := to2dMakeCenteredSquare(24, 24, 8, red) // [8..15, 8..15]

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModePixel4
	opts.Thickness = 1
	opts.Color = "#00FF00"

	out, rep, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("TexOutline2D pixel4 failed: %v", err)
	}
	if rep.SrcWidth != 24 || rep.SrcHeight != 24 || rep.OutWidth != 24 || rep.OutHeight != 24 {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if rep.Mode != TexOutline2DModePixel4 || rep.Color != "#00ff00" {
		t.Fatalf("unexpected report fields: %+v", rep)
	}
	// 4 sides of length 8 = 32 pixels; diagonal corners excluded.
	if rep.OutlinePixels != 32 {
		t.Fatalf("expected 32 outline pixels for pixel4 thickness=1, got %d", rep.OutlinePixels)
	}

	green := color.NRGBA{R: 0, G: 255, B: 0, A: 255}
	// Check 4-connected edges are outlined.
	for i := 8; i <= 15; i++ {
		if got := out.NRGBAAt(i, 7); got != green {
			t.Fatalf("top edge (%d,7): got %+v, want %+v", i, got, green)
		}
		if got := out.NRGBAAt(i, 16); got != green {
			t.Fatalf("bottom edge (%d,16): got %+v, want %+v", i, got, green)
		}
		if got := out.NRGBAAt(7, i); got != green {
			t.Fatalf("left edge (7,%d): got %+v, want %+v", i, got, green)
		}
		if got := out.NRGBAAt(16, i); got != green {
			t.Fatalf("right edge (16,%d): got %+v, want %+v", i, got, green)
		}
	}
	// Diagonal corners must remain transparent.
	corners := [][2]int{{7, 7}, {16, 7}, {7, 16}, {16, 16}}
	for _, pt := range corners {
		if got := out.NRGBAAt(pt[0], pt[1]); got.A != 0 {
			t.Fatalf("corner (%d,%d) should be transparent in pixel4, got %+v", pt[0], pt[1], got)
		}
	}
	// Interior red square preserved.
	if got := out.NRGBAAt(11, 11); got != red {
		t.Fatalf("interior pixel mismatch: got %+v, want %+v", got, red)
	}
}

func TestTexOutline2DPixel8(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	src := to2dMakeCenteredSquare(24, 24, 8, red) // [8..15, 8..15]

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModePixel8
	opts.Thickness = 1
	opts.Color = "#0000FF"

	out, rep, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("TexOutline2D pixel8 failed: %v", err)
	}
	// 10x10 - 8x8 = 36 pixels including all 4 corners.
	if rep.OutlinePixels != 36 {
		t.Fatalf("expected 36 outline pixels for pixel8 thickness=1, got %d", rep.OutlinePixels)
	}

	blue := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
	corners := [][2]int{{7, 7}, {16, 7}, {7, 16}, {16, 16}}
	for _, pt := range corners {
		if got := out.NRGBAAt(pt[0], pt[1]); got != blue {
			t.Fatalf("corner (%d,%d) should be outlined in pixel8, got %+v", pt[0], pt[1], got)
		}
	}
	// Outside ring must stay transparent.
	if got := out.NRGBAAt(6, 11); got.A != 0 {
		t.Fatalf("outside pixel (6,11) should be transparent, got %+v", got)
	}
}

func TestTexOutline2DRound(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	src := to2dMakeCenteredSquare(24, 24, 8, red) // [8..15, 8..15]

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModeRound
	opts.Thickness = 2.0
	opts.Feather = 0.5
	opts.Color = "#ffffff"

	out, rep, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("TexOutline2D round failed: %v", err)
	}
	if rep.OutlinePixels == 0 {
		t.Fatalf("expected non-zero outline pixels")
	}

	// Distance from (8,8) to (7,7) is sqrt(2) ~= 1.414 <= 2.0 => full opacity.
	if got := out.NRGBAAt(7, 7); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("inner rounded corner (7,7): got %+v, want opaque white", got)
	}
	// Distance from (8,8) to (6,7) is sqrt(5) ~= 2.236 in (2.0, 2.5) => anti-aliased alpha.
	aaPx := out.NRGBAAt(6, 7)
	if aaPx.A == 0 || aaPx.A == 255 {
		t.Fatalf("expected smooth anti-aliased alpha at (6,7), got %+v", aaPx)
	}
	// Distance from (8,8) to (6,6) is sqrt(8) ~= 2.828 > 2.5 => transparent (rounded corner).
	if got := out.NRGBAAt(6, 6); got.A != 0 {
		t.Fatalf("far diagonal corner (6,6) should be transparent in round mode, got %+v", got)
	}
	// Direct side at distance 2: (11,6) => opaque white.
	if got := out.NRGBAAt(11, 6); got != (color.NRGBA{R: 255, G: 255, B: 255, A: 255}) {
		t.Fatalf("side pixel (11,6): got %+v, want opaque white", got)
	}
	// Hard edge (Feather = 0): (6,7) at dist sqrt(5) > 2.0 must be transparent.
	optsHard := opts
	optsHard.Feather = 0
	outHard, _, err := TexOutline2D(src, optsHard)
	if err != nil {
		t.Fatalf("TexOutline2D round hard failed: %v", err)
	}
	if got := outHard.NRGBAAt(6, 7); got.A != 0 {
		t.Fatalf("hard round mode should leave (6,7) transparent, got %+v", got)
	}
}

func TestTexOutline2DInner(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	src := to2dMakeCenteredSquare(24, 24, 8, red) // [8..15, 8..15]

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModeInner
	opts.Thickness = 1.0
	opts.Feather = 0.0
	opts.Color = "#ffff00"

	out, rep, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("TexOutline2D inner failed: %v", err)
	}
	// 8x8 - 6x6 = 28 interior perimeter pixels.
	if rep.OutlinePixels != 28 {
		t.Fatalf("expected 28 inner rim pixels, got %d", rep.OutlinePixels)
	}

	yellow := color.NRGBA{R: 255, G: 255, B: 0, A: 255}
	// Every pixel outside [8..15, 8..15] must remain transparent.
	for y := range 24 {
		for x := range 24 {
			inside := x >= 8 && x <= 15 && y >= 8 && y <= 15
			got := out.NRGBAAt(x, y)
			if !inside {
				if got.A != 0 {
					t.Fatalf("outside pixel (%d,%d) modified in inner mode: %+v", x, y, got)
				}
				continue
			}
			onEdge := x == 8 || x == 15 || y == 8 || y == 15
			if onEdge {
				if got != yellow {
					t.Fatalf("inner edge (%d,%d): got %+v, want %+v", x, y, got, yellow)
				}
			} else if got != red {
				t.Fatalf("deep interior (%d,%d): got %+v, want %+v", x, y, got, red)
			}
		}
	}
}

func TestTexOutline2DExpandAndOutlineOnly(t *testing.T) {
	red := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	// Fill an 8x8 sprite completely so outer stroke would be clipped without Expand.
	src := to2dMakeCenteredSquare(8, 8, 8, red)

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModeRound
	opts.Thickness = 2.0
	opts.Feather = 0.5
	opts.Color = "#112233cc"
	opts.Expand = true
	opts.OutlineOnly = true

	out, rep, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("TexOutline2D expand+outline-only failed: %v", err)
	}

	// ceil(2.0 + 0.5) = 3 pixels on each side => 8 + 6 = 14.
	if rep.SrcWidth != 8 || rep.SrcHeight != 8 || rep.OutWidth != 14 || rep.OutHeight != 14 {
		t.Fatalf("unexpected expanded dimensions: %+v", rep)
	}
	if !rep.Expand || !rep.OutlineOnly || rep.Color != "#112233cc" {
		t.Fatalf("unexpected report flags/color: %+v", rep)
	}
	if out.Bounds().Dx() != 14 || out.Bounds().Dy() != 14 {
		t.Fatalf("output bounds mismatch: %v", out.Bounds())
	}

	// Original sprite interior now sits at [3..10, 3..10] and must be transparent in OutlineOnly mode.
	for y := 3; y <= 10; y++ {
		for x := 3; x <= 10; x++ {
			if got := out.NRGBAAt(x, y); got.A != 0 {
				t.Fatalf("center pixel (%d,%d) should be transparent with OutlineOnly=true, got %+v", x, y, got)
			}
		}
	}
	// Stroke ring right outside the centered sprite (e.g. (6, 2)) must have stroke color with alpha 0xcc.
	if got := out.NRGBAAt(6, 2); got != (color.NRGBA{R: 0x11, G: 0x22, B: 0x33, A: 0xcc}) {
		t.Fatalf("expected stroke pixel at (6,2), got %+v", got)
	}
}

func TestTexOutline2DDeterminismAndFileRoundTrip(t *testing.T) {
	red := color.NRGBA{R: 220, G: 40, B: 40, A: 255}
	src := to2dMakeCenteredSquare(24, 24, 8, red)

	opts := DefaultTexOutline2DOptions()
	opts.Mode = TexOutline2DModeRound
	opts.Thickness = 2.5
	opts.Feather = 0.75
	opts.Color = "#00aaff"
	opts.Expand = true

	img1, rep1, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("first run failed: %v", err)
	}
	img2, rep2, err := TexOutline2D(src, opts)
	if err != nil {
		t.Fatalf("second run failed: %v", err)
	}
	if !bytes.Equal(img1.Pix, img2.Pix) || rep1 != rep2 {
		t.Fatalf("TexOutline2D is non-deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "sprite.png")
	outPath := filepath.Join(dir, "out", "outlined.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG input: %v", err)
	}

	fileRep, err := TexOutline2DFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexOutline2DFile failed: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath {
		t.Fatalf("unexpected file paths in report: %+v", fileRep)
	}
	if fileRep.OutWidth != rep1.OutWidth || fileRep.OutHeight != rep1.OutHeight || fileRep.OutlinePixels != rep1.OutlinePixels {
		t.Fatalf("file report mismatch: got %+v, want %+v", fileRep, rep1)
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
	got := mediatexpack.InternalToNRGBA(decoded)
	if !bytes.Equal(got.Pix, img1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory result")
	}
}

func TestTexOutline2DInvalidOptions(t *testing.T) {
	src := to2dMakeCenteredSquare(16, 16, 6, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	if _, _, err := TexOutline2D(nil, DefaultTexOutline2DOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexOutline2D(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexOutline2DOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badCases := []struct {
		name   string
		mutate func(*TexOutline2DOptions)
	}{
		{"bad mode", func(o *TexOutline2DOptions) { o.Mode = "dashed" }},
		{"zero thickness", func(o *TexOutline2DOptions) { o.Thickness = 0 }},
		{"negative thickness", func(o *TexOutline2DOptions) { o.Thickness = -1 }},
		{"nan thickness", func(o *TexOutline2DOptions) { o.Thickness = math.NaN() }},
		{"inf thickness", func(o *TexOutline2DOptions) { o.Thickness = math.Inf(1) }},
		{"low alpha threshold", func(o *TexOutline2DOptions) { o.AlphaThreshold = 0 }},
		{"high alpha threshold", func(o *TexOutline2DOptions) { o.AlphaThreshold = 256 }},
		{"negative feather", func(o *TexOutline2DOptions) { o.Feather = -0.1 }},
		{"high feather", func(o *TexOutline2DOptions) { o.Feather = 8.5 }},
		{"nan feather", func(o *TexOutline2DOptions) { o.Feather = math.NaN() }},
		{"bad color no hash", func(o *TexOutline2DOptions) { o.Color = "000000" }},
		{"bad color short", func(o *TexOutline2DOptions) { o.Color = "#fff" }},
		{"bad color hex", func(o *TexOutline2DOptions) { o.Color = "#zzzzzz" }},
	}

	for _, tc := range badCases {
		opts := DefaultTexOutline2DOptions()
		tc.mutate(&opts)
		if _, _, err := TexOutline2D(src, opts); err == nil {
			t.Errorf("%s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	_ = mediaexr.WritePNG(inPath, src)
	if _, err := TexOutline2DFile("", filepath.Join(dir, "out.png"), DefaultTexOutline2DOptions()); err == nil {
		t.Errorf("expected error for empty inPath")
	}
	if _, err := TexOutline2DFile(inPath, "", DefaultTexOutline2DOptions()); err == nil {
		t.Errorf("expected error for empty outPath")
	}
	if _, err := TexOutline2DFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexOutline2DOptions()); err == nil {
		t.Errorf("expected error for non-png outPath")
	}
}
