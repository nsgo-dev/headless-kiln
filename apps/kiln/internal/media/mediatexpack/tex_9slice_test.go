package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func t9slMakePanel16() *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	cTop := color.NRGBA{R: 220, G: 180, B: 40, A: 255}
	cBot := color.NRGBA{R: 40, G: 180, B: 220, A: 255}
	cLeft := color.NRGBA{R: 180, G: 60, B: 200, A: 255}
	cRight := color.NRGBA{R: 60, G: 200, B: 120, A: 255}
	cCenter := color.NRGBA{R: 35, G: 45, B: 65, A: 230}

	for y := range 16 {
		for x := range 16 {
			switch {
			case x < 4 && y < 4:
				// Top-left corner: unique per-pixel color + alpha.
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(200 + x*10), G: uint8(20 + y*15), B: 30, A: uint8(200 + x*10)})
			case x >= 12 && y < 4:
				// Top-right corner.
				img.SetNRGBA(x, y, color.NRGBA{R: 30, G: uint8(200 + (x-12)*10), B: uint8(20 + y*15), A: 255})
			case x < 4 && y >= 12:
				// Bottom-left corner.
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(20 + x*15), G: 30, B: uint8(200 + (y-12)*10), A: 255})
			case x >= 12 && y >= 12:
				// Bottom-right corner.
				img.SetNRGBA(x, y, color.NRGBA{R: uint8(180 + (x-12)*15), G: uint8(180 + (y-12)*15), B: 40, A: 255})
			case y < 4:
				img.SetNRGBA(x, y, cTop)
			case y >= 12:
				img.SetNRGBA(x, y, cBot)
			case x < 4:
				img.SetNRGBA(x, y, cLeft)
			case x >= 12:
				img.SetNRGBA(x, y, cRight)
			default:
				img.SetNRGBA(x, y, cCenter)
			}
		}
	}
	return img
}

func TestTex9SliceStretchCornersEdgesCenter(t *testing.T) {
	src := t9slMakePanel16()
	opts := DefaultTex9SliceOptions()
	opts.Width = 64
	opts.Height = 32
	opts.Border = 4

	out, rep, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("Tex9Slice failed: %v", err)
	}
	if rep.SrcWidth != 16 || rep.SrcHeight != 16 || rep.OutWidth != 64 || rep.OutHeight != 32 ||
		rep.Left != 4 || rep.Right != 4 || rep.Top != 4 || rep.Bottom != 4 ||
		rep.FillMode != Tex9SliceFillStretch || rep.Filter != Tex9SliceFilterBilinear || rep.CornerScale != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if out.Bounds().Dx() != 64 || out.Bounds().Dy() != 32 {
		t.Fatalf("unexpected output size: %v", out.Bounds())
	}

	// Verify all 4 corners are 100% pixel-identical to source.
	for y := range 4 {
		for x := range 4 {
			if got, want := out.NRGBAAt(x, y), src.NRGBAAt(x, y); got != want {
				t.Fatalf("TL corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(60+x, y), src.NRGBAAt(12+x, y); got != want {
				t.Fatalf("TR corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(x, 28+y), src.NRGBAAt(x, 12+y); got != want {
				t.Fatalf("BL corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(60+x, 28+y), src.NRGBAAt(12+x, 12+y); got != want {
				t.Fatalf("BR corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}

	// Verify edges and center match their expected colors cleanly.
	wantTop := src.NRGBAAt(5, 1)
	wantBot := src.NRGBAAt(5, 14)
	wantLeft := src.NRGBAAt(1, 5)
	wantRight := src.NRGBAAt(14, 5)
	wantCenter := src.NRGBAAt(8, 8)

	for y := range 32 {
		for x := range 64 {
			switch {
			case (x < 4 || x >= 60) && (y < 4 || y >= 28):
				continue // corners checked above
			case y < 4:
				if got := out.NRGBAAt(x, y); got != wantTop {
					t.Fatalf("top edge (%d,%d): got %+v, want %+v", x, y, got, wantTop)
				}
			case y >= 28:
				if got := out.NRGBAAt(x, y); got != wantBot {
					t.Fatalf("bottom edge (%d,%d): got %+v, want %+v", x, y, got, wantBot)
				}
			case x < 4:
				if got := out.NRGBAAt(x, y); got != wantLeft {
					t.Fatalf("left edge (%d,%d): got %+v, want %+v", x, y, got, wantLeft)
				}
			case x >= 60:
				if got := out.NRGBAAt(x, y); got != wantRight {
					t.Fatalf("right edge (%d,%d): got %+v, want %+v", x, y, got, wantRight)
				}
			default:
				if got := out.NRGBAAt(x, y); got != wantCenter {
					t.Fatalf("center (%d,%d): got %+v, want %+v", x, y, got, wantCenter)
				}
			}
		}
	}
}

func TestTex9SliceTileCheckerboardNoBlur(t *testing.T) {
	// 8x8 source with border=2; center 4x4 and edges have crisp 2-color checkerboards.
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	cA := color.NRGBA{R: 255, G: 0, B: 0, A: 255}
	cB := color.NRGBA{R: 0, G: 0, B: 255, A: 255}
	cCorner := color.NRGBA{R: 255, G: 255, B: 255, A: 255}

	for y := range 8 {
		for x := range 8 {
			if (x < 2 || x >= 6) && (y < 2 || y >= 6) {
				src.SetNRGBA(x, y, cCorner)
			} else if (x+y)%2 == 0 {
				src.SetNRGBA(x, y, cA)
			} else {
				src.SetNRGBA(x, y, cB)
			}
		}
	}

	opts := DefaultTex9SliceOptions()
	opts.Width = 20
	opts.Height = 16
	opts.Border = 2
	opts.FillMode = Tex9SliceFillTile

	out, rep, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("Tex9Slice tile failed: %v", err)
	}
	if rep.FillMode != Tex9SliceFillTile {
		t.Fatalf("expected fillMode=tile, got %q", rep.FillMode)
	}

	// Center region is [2, 18) x [2, 14), repeating 4x4 source center [2, 6) x [2, 6).
	for y := 2; y < 14; y++ {
		for x := 2; x < 18; x++ {
			sx := 2 + (x-2)%4
			sy := 2 + (y-2)%4
			want := src.NRGBAAt(sx, sy)
			got := out.NRGBAAt(x, y)
			if got != want {
				t.Fatalf("tiled center (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got != cA && got != cB {
				t.Fatalf("tiled center (%d,%d) blurred to %+v", x, y, got)
			}
		}
	}

	// Top edge [2, 18) x [0, 2) repeats [2, 6) x [0, 2).
	for y := range 2 {
		for x := 2; x < 18; x++ {
			sx := 2 + (x-2)%4
			want := src.NRGBAAt(sx, y)
			if got := out.NRGBAAt(x, y); got != want {
				t.Fatalf("tiled top edge (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestTex9SliceCornerScale(t *testing.T) {
	src := t9slMakePanel16()
	opts := DefaultTex9SliceOptions()
	opts.Width = 48
	opts.Height = 32
	opts.Border = 4
	opts.CornerScale = 2
	opts.Filter = Tex9SliceFilterNearest

	out, rep, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("Tex9Slice corner-scale=2 failed: %v", err)
	}
	if rep.CornerScale != 2 || rep.OutWidth != 48 || rep.OutHeight != 32 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	// 4x4 corners must become crisp 8x8 corners with each source pixel magnified to 2x2.
	for y := range 8 {
		for x := range 8 {
			if got, want := out.NRGBAAt(x, y), src.NRGBAAt(x/2, y/2); got != want {
				t.Fatalf("TL 2x corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(40+x, y), src.NRGBAAt(12+x/2, y/2); got != want {
				t.Fatalf("TR 2x corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(x, 24+y), src.NRGBAAt(x/2, 12+y/2); got != want {
				t.Fatalf("BL 2x corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
			if got, want := out.NRGBAAt(40+x, 24+y), src.NRGBAAt(12+x/2, 12+y/2); got != want {
				t.Fatalf("BR 2x corner (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestTex9SliceAsymmetricMargins(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			src.SetNRGBA(x, y, color.NRGBA{R: uint8(x * 16), G: uint8(y * 16), B: 100, A: 255})
		}
	}

	opts := DefaultTex9SliceOptions()
	opts.Width = 40
	opts.Height = 30
	opts.Left = 3
	opts.Right = 5
	opts.Top = 2
	opts.Bottom = 6

	out, rep, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("Tex9Slice asymmetric failed: %v", err)
	}
	if rep.Left != 3 || rep.Right != 5 || rep.Top != 2 || rep.Bottom != 6 {
		t.Fatalf("unexpected asymmetric report: %+v", rep)
	}

	// Verify TL (3x2), TR (5x2), BL (3x6), BR (5x6) corners are exact.
	for y := range 2 {
		for x := range 3 {
			if got, want := out.NRGBAAt(x, y), src.NRGBAAt(x, y); got != want {
				t.Fatalf("TL (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
		for x := range 5 {
			if got, want := out.NRGBAAt(35+x, y), src.NRGBAAt(11+x, y); got != want {
				t.Fatalf("TR (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}
	for y := range 6 {
		for x := range 3 {
			if got, want := out.NRGBAAt(x, 24+y), src.NRGBAAt(x, 10+y); got != want {
				t.Fatalf("BL (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
		for x := range 5 {
			if got, want := out.NRGBAAt(35+x, 24+y), src.NRGBAAt(11+x, 10+y); got != want {
				t.Fatalf("BR (%d,%d): got %+v, want %+v", x, y, got, want)
			}
		}
	}
}

func TestTex9SliceDeterminismAndFileRoundTrip(t *testing.T) {
	src := t9slMakePanel16()
	opts := DefaultTex9SliceOptions()
	opts.Width = 48
	opts.Height = 28
	opts.Border = 4

	out1, _, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("first Tex9Slice: %v", err)
	}
	out2, _, err := Tex9Slice(src, opts)
	if err != nil {
		t.Fatalf("second Tex9Slice: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) {
		t.Fatalf("Tex9Slice output is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "panel.png")
	outPath := filepath.Join(dir, "panel_out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input PNG: %v", err)
	}

	rep, err := Tex9SliceFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("Tex9SliceFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.OutWidth != 48 || rep.OutHeight != 28 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output PNG: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode output PNG: %v", err)
	}
	got := InternalToNRGBA(decoded)
	if !bytes.Equal(got.Pix, out1.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory Tex9Slice")
	}
}

func TestTex9SliceErrors(t *testing.T) {
	src := t9slMakePanel16()

	if _, _, err := Tex9Slice(nil, Tex9SliceOptions{Width: 16, Height: 16}); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badCases := []struct {
		name string
		opts Tex9SliceOptions
	}{
		{"zero width", Tex9SliceOptions{Width: 0, Height: 16}},
		{"zero height", Tex9SliceOptions{Width: 16, Height: 0}},
		{"negative border", Tex9SliceOptions{Width: 16, Height: 16, Border: -1}},
		{"negative left", Tex9SliceOptions{Width: 16, Height: 16, Left: -1}},
		{"left+right >= srcW", Tex9SliceOptions{Width: 32, Height: 32, Left: 8, Right: 8}},
		{"top+bottom >= srcH", Tex9SliceOptions{Width: 32, Height: 32, Top: 10, Bottom: 6}},
		{"width < left+right", Tex9SliceOptions{Width: 7, Height: 32, Left: 4, Right: 4}},
		{"height < top+bottom", Tex9SliceOptions{Width: 32, Height: 7, Top: 4, Bottom: 4}},
		{"scaled corners exceed width", Tex9SliceOptions{Width: 15, Height: 32, Border: 4, CornerScale: 2}},
		{"invalid fill-mode", Tex9SliceOptions{Width: 32, Height: 32, FillMode: "mirror"}},
		{"invalid filter", Tex9SliceOptions{Width: 32, Height: 32, Filter: "bicubic"}},
		{"corner-scale too large", Tex9SliceOptions{Width: 32, Height: 32, CornerScale: 9}},
		{"corner-scale zero explicit", Tex9SliceOptions{Width: 32, Height: 32, CornerScale: 0, CornerScaleSet: true}},
	}

	for _, tc := range badCases {
		if _, _, err := Tex9Slice(src, tc.opts); err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := Tex9SliceFile(inPath, filepath.Join(dir, "out.jpg"), Tex9SliceOptions{Width: 32, Height: 32}); err == nil {
		t.Fatalf("expected error for non-.png output extension")
	}
}
