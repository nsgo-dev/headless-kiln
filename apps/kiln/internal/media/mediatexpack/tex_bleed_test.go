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

func TestTexBleedFullFillRedSquare(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if x >= 6 && x < 10 && y >= 6 && y < 10 {
				src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}

	out, rep, err := BleedTextureAlpha(src, TexBleedOptions{})
	if err != nil {
		t.Fatalf("BleedTextureAlpha: %v", err)
	}
	if rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected dimensions: %+v", rep)
	}
	if rep.OpaquePixels != 16 || rep.TransparentPixels != 240 || rep.PixelsFilled != 240 {
		t.Fatalf("unexpected pixel counts: %+v", rep)
	}
	if rep.PassesRun != 6 {
		t.Fatalf("expected 6 passes to reach corner (6px Chebyshev distance), got %d", rep.PassesRun)
	}

	for y := range 16 {
		for x := range 16 {
			got := out.NRGBAAt(x, y)
			wantA := uint8(0)
			if x >= 6 && x < 10 && y >= 6 && y < 10 {
				wantA = 255
			}
			want := color.NRGBA{R: 255, G: 0, B: 0, A: wantA}
			if got != want {
				t.Fatalf("pixel (%d,%d) = %+v, want %+v", x, y, got, want)
			}
		}
	}

	// Verify source image was not mutated.
	if got := src.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 0, A: 0}) {
		t.Fatalf("source image was mutated at (0,0): %+v", got)
	}
}

func TestTexBleedRadiusTwoHalo(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 12, 12))
	for y := range 12 {
		for x := range 12 {
			if x >= 4 && x < 8 && y >= 4 && y < 8 {
				src.SetNRGBA(x, y, color.NRGBA{R: 20, G: 200, B: 40, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 0})
			}
		}
	}

	opts := DefaultTexBleedOptions()
	opts.Radius = 2
	out, rep, err := BleedTextureAlpha(src, opts)
	if err != nil {
		t.Fatalf("BleedTextureAlpha radius=2: %v", err)
	}
	if rep.PassesRun != 2 {
		t.Fatalf("expected PassesRun=2, got %d", rep.PassesRun)
	}
	// 8x8 outer box minus 4x4 opaque core = 48 filled halo pixels.
	if rep.PixelsFilled != 48 {
		t.Fatalf("expected PixelsFilled=48, got %d", rep.PixelsFilled)
	}

	for y := range 12 {
		for x := range 12 {
			got := out.NRGBAAt(x, y)
			inCore := x >= 4 && x < 8 && y >= 4 && y < 8
			inHalo := x >= 2 && x < 10 && y >= 2 && y < 10
			switch {
			case inCore:
				want := color.NRGBA{R: 20, G: 200, B: 40, A: 255}
				if got != want {
					t.Fatalf("core (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			case inHalo:
				want := color.NRGBA{R: 20, G: 200, B: 40, A: 0}
				if got != want {
					t.Fatalf("halo (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			default:
				want := color.NRGBA{R: 0, G: 0, B: 0, A: 0}
				if got != want {
					t.Fatalf("outside (%d,%d) = %+v, want %+v", x, y, got, want)
				}
			}
		}
	}
}

func TestTexBleedTwoColorMidpointBlend(t *testing.T) {
	// 9x5 image: column 0 is red, column 8 is blue, middle columns 1..7 are transparent.
	// Midpoint column x=4 is equidistant (4px) from both sides and must blend 50/50.
	src := image.NewNRGBA(image.Rect(0, 0, 9, 5))
	for y := range 5 {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 0, B: 0, A: 255})
		src.SetNRGBA(8, y, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	}

	out, rep, err := BleedTextureAlpha(src, DefaultTexBleedOptions())
	if err != nil {
		t.Fatalf("BleedTextureAlpha split: %v", err)
	}
	if rep.PixelsFilled != 35 {
		t.Fatalf("expected PixelsFilled=35, got %d", rep.PixelsFilled)
	}

	// Left side of midpoint should be pure red; right side pure blue; midpoint blended.
	left := out.NRGBAAt(2, 2)
	if left != (color.NRGBA{R: 255, G: 0, B: 0, A: 0}) {
		t.Fatalf("left side (2,2) = %+v, want pure red with A=0", left)
	}
	right := out.NRGBAAt(6, 2)
	if right != (color.NRGBA{R: 0, G: 0, B: 255, A: 0}) {
		t.Fatalf("right side (6,2) = %+v, want pure blue with A=0", right)
	}
	mid := out.NRGBAAt(4, 2)
	if mid.A != 0 || mid.G != 0 || mid.R < 126 || mid.R > 129 || mid.B < 126 || mid.B > 129 {
		t.Fatalf("midpoint (4,2) = %+v, want ~50/50 red/blue blend with A=0", mid)
	}
}

func TestTexBleedPreserveAlphaFalse(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 6, 6))
	src.SetNRGBA(3, 3, color.NRGBA{R: 100, G: 150, B: 200, A: 255})

	opts := DefaultTexBleedOptions()
	opts.PreserveAlpha = false
	opts.Radius = 1
	out, rep, err := BleedTextureAlpha(src, opts)
	if err != nil {
		t.Fatalf("BleedTextureAlpha preserve-alpha=false: %v", err)
	}
	if rep.PixelsFilled != 8 {
		t.Fatalf("expected 8 filled neighbors, got %d", rep.PixelsFilled)
	}
	if got := out.NRGBAAt(2, 2); got != (color.NRGBA{R: 100, G: 150, B: 200, A: 255}) {
		t.Fatalf("bled pixel (2,2) = %+v, want opaque debug color", got)
	}
	// Pixel beyond radius=1 stays transparent.
	if got := out.NRGBAAt(0, 0); got.A != 0 {
		t.Fatalf("unfilled pixel (0,0) should remain A=0, got %+v", got)
	}
}

func TestTexBleedTileWrap(t *testing.T) {
	// Single opaque pixel at top-left (0,0); with Radius=1 and Tile=true,
	// opposite border pixels (w-1, 0), (0, h-1), and (w-1, h-1) must be filled!
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	src.SetNRGBA(0, 0, color.NRGBA{R: 240, G: 120, B: 60, A: 255})

	noTile := DefaultTexBleedOptions()
	noTile.Radius = 1
	noTile.Tile = false
	outNoTile, repNoTile, err := BleedTextureAlpha(src, noTile)
	if err != nil {
		t.Fatalf("no-tile: %v", err)
	}
	if repNoTile.PixelsFilled != 3 {
		t.Fatalf("no-tile expected 3 neighbors filled, got %d", repNoTile.PixelsFilled)
	}
	if got := outNoTile.NRGBAAt(7, 7); got != (color.NRGBA{}) {
		t.Fatalf("no-tile corner (7,7) should be untouched, got %+v", got)
	}

	withTile := DefaultTexBleedOptions()
	withTile.Radius = 1
	withTile.Tile = true
	outTile, repTile, err := BleedTextureAlpha(src, withTile)
	if err != nil {
		t.Fatalf("tile: %v", err)
	}
	if repTile.PixelsFilled != 8 {
		t.Fatalf("tile expected 8 wrapped neighbors filled, got %d", repTile.PixelsFilled)
	}
	want := color.NRGBA{R: 240, G: 120, B: 60, A: 0}
	for _, pt := range [][2]int{{7, 0}, {0, 7}, {7, 7}} {
		if got := outTile.NRGBAAt(pt[0], pt[1]); got != want {
			t.Fatalf("tile wrapped pixel (%d,%d) = %+v, want %+v", pt[0], pt[1], got, want)
		}
	}
}

func TestTexBleedAlphaCutoffPreservesOriginalAlpha(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 4, 1))
	src.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 10, B: 20, A: 200})
	src.SetNRGBA(1, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 10})
	src.SetNRGBA(2, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 5})
	src.SetNRGBA(3, 0, color.NRGBA{R: 0, G: 0, B: 0, A: 0})

	opts := DefaultTexBleedOptions()
	opts.AlphaCutoff = 10
	out, rep, err := BleedTextureAlpha(src, opts)
	if err != nil {
		t.Fatalf("BleedTextureAlpha cutoff: %v", err)
	}
	if rep.OpaquePixels != 1 || rep.TransparentPixels != 3 || rep.PixelsFilled != 3 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	wantAlphas := []uint8{200, 10, 5, 0}
	for x, wa := range wantAlphas {
		got := out.NRGBAAt(x, 0)
		want := color.NRGBA{R: 255, G: 10, B: 20, A: wa}
		if got != want {
			t.Fatalf("pixel (%d,0) = %+v, want %+v", x, got, want)
		}
	}
}

func TestTexBleedNoOpOpaqueAndTransparent(t *testing.T) {
	opaque := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			opaque.SetNRGBA(x, y, color.NRGBA{R: 12, G: 34, B: 56, A: 255})
		}
	}
	outOp, repOp, err := BleedTextureAlpha(opaque, DefaultTexBleedOptions())
	if err != nil {
		t.Fatalf("fully opaque: %v", err)
	}
	if repOp.PassesRun != 0 || repOp.PixelsFilled != 0 || repOp.OpaquePixels != 16 || repOp.TransparentPixels != 0 {
		t.Fatalf("unexpected opaque report: %+v", repOp)
	}
	if !bytes.Equal(outOp.Pix, opaque.Pix) {
		t.Fatalf("fully opaque output differs from input")
	}

	trans := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	outTr, repTr, err := BleedTextureAlpha(trans, DefaultTexBleedOptions())
	if err != nil {
		t.Fatalf("fully transparent: %v", err)
	}
	if repTr.PassesRun != 0 || repTr.PixelsFilled != 0 || repTr.OpaquePixels != 0 || repTr.TransparentPixels != 16 {
		t.Fatalf("unexpected transparent report: %+v", repTr)
	}
	if !bytes.Equal(outTr.Pix, trans.Pix) {
		t.Fatalf("fully transparent output differs from input")
	}
}

func TestTexBleedPNGFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath1 := filepath.Join(dir, "out1.png")
	outPath2 := filepath.Join(dir, "out2.png")

	src := image.NewNRGBA(image.Rect(0, 0, 10, 10))
	for y := 3; y < 7; y++ {
		for x := 3; x < 7; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 40, B: 80, A: 255})
		}
	}
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	rep1, err := BleedTextureAlphaFile(inPath, outPath1, DefaultTexBleedOptions())
	if err != nil {
		t.Fatalf("BleedTextureAlphaFile 1: %v", err)
	}
	rep2, err := BleedTextureAlphaFile(inPath, outPath2, DefaultTexBleedOptions())
	if err != nil {
		t.Fatalf("BleedTextureAlphaFile 2: %v", err)
	}
	if rep1.PixelsFilled != 84 || rep1.Input != inPath || rep1.Output != outPath1 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	if rep2.PixelsFilled != rep1.PixelsFilled || rep2.PassesRun != rep1.PassesRun {
		t.Fatalf("non-deterministic report: %+v vs %+v", rep1, rep2)
	}

	raw1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	raw2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(raw1, raw2) {
		t.Fatalf("PNG outputs are not byte-identical")
	}

	f, err := os.Open(outPath1)
	if err != nil {
		t.Fatalf("open out1: %v", err)
	}
	defer f.Close()
	decoded, _, err := image.Decode(f)
	if err != nil {
		t.Fatalf("decode out1: %v", err)
	}
	nrgba := InternalToNRGBA(decoded)
	if got := nrgba.NRGBAAt(0, 0); got != (color.NRGBA{R: 220, G: 40, B: 80, A: 0}) {
		t.Fatalf("decoded corner (0,0) = %+v, want bled RGB with A=0", got)
	}
	if got := nrgba.NRGBAAt(5, 5); got != (color.NRGBA{R: 220, G: 40, B: 80, A: 255}) {
		t.Fatalf("decoded center (5,5) = %+v, want opaque core", got)
	}
}

func TestTexBleedValidationErrors(t *testing.T) {
	if _, _, err := BleedTextureAlpha(nil, DefaultTexBleedOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := BleedTextureAlpha(image.NewNRGBA(image.Rectangle{}), DefaultTexBleedOptions()); err == nil {
		t.Fatalf("expected error for empty image")
	}
	img := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	if _, _, err := BleedTextureAlpha(img, TexBleedOptions{AlphaCutoff: 255}); err == nil {
		t.Fatalf("expected error for AlphaCutoff=255")
	}
	if _, _, err := BleedTextureAlpha(img, TexBleedOptions{Radius: -1}); err == nil {
		t.Fatalf("expected error for negative Radius")
	}
	if _, err := BleedTextureAlphaFile("", "out.png", DefaultTexBleedOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := BleedTextureAlphaFile("in.png", "", DefaultTexBleedOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
	if _, err := BleedTextureAlphaFile("in.png", "out.jpg", DefaultTexBleedOptions()); err == nil {
		t.Fatalf("expected error for non-PNG output")
	}
}
