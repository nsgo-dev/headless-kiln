package mediatexthatch

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tstpSolid(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func TestTexStampBlendModes(t *testing.T) {
	if got := ListTexStampBlends(); len(got) != 5 {
		t.Fatalf("ListTexStampBlends len = %d, want 5", len(got))
	}
	for _, b := range ListTexStampBlends() {
		parsed, err := ParseTexStampBlend(string(b))
		if err != nil || parsed != b {
			t.Fatalf("ParseTexStampBlend(%q) = (%q, %v), want %q", b, parsed, err, b)
		}
	}
	if _, err := ParseTexStampBlend("bogus"); err == nil {
		t.Fatalf("expected error for unknown blend mode")
	}

	base := tstpSolid(32, 32, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	decal := tstpSolid(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	cases := []struct {
		blend TexStampBlend
		want  color.NRGBA
	}{
		{TexStampBlendNormal, color.NRGBA{R: 255, G: 0, B: 0, A: 255}},
		{TexStampBlendMultiply, color.NRGBA{R: 0, G: 0, B: 0, A: 255}},
		{TexStampBlendScreen, color.NRGBA{R: 255, G: 0, B: 255, A: 255}},
		{TexStampBlendOverlay, color.NRGBA{R: 0, G: 0, B: 255, A: 255}},
		{TexStampBlendAdd, color.NRGBA{R: 255, G: 0, B: 255, A: 255}},
	}

	for _, tc := range cases {
		t.Run(string(tc.blend), func(t *testing.T) {
			opts := DefaultTexStampOptions()
			opts.Blend = tc.blend
			out, rep, err := StampTextureImage(base, decal, opts)
			if err != nil {
				t.Fatalf("StampTextureImage(%s): %v", tc.blend, err)
			}
			if rep.BaseWidth != 32 || rep.BaseHeight != 32 || rep.DecalWidth != 8 || rep.DecalHeight != 8 {
				t.Fatalf("unexpected dimensions in report: %+v", rep)
			}
			if rep.CenterX != 16 || rep.CenterY != 16 || rep.PixelsTouched != 64 {
				t.Fatalf("unexpected placement/touched: %+v", rep)
			}
			if got := out.NRGBAAt(16, 16); got != tc.want {
				t.Fatalf("center pixel = %+v, want %+v", got, tc.want)
			}
			// Outside stamp must remain pure blue.
			if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
				t.Fatalf("corner pixel = %+v, want pure blue", got)
			}
			if got := out.NRGBAAt(11, 16); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
				t.Fatalf("adjacent outside pixel = %+v, want pure blue", got)
			}
		})
	}

	// Verify overlay on a mid-tone base (180, 60, 128) exercises both dark and bright branches.
	midBase := tstpSolid(32, 32, color.NRGBA{R: 180, G: 60, B: 128, A: 255})
	midDecal := tstpSolid(8, 8, color.NRGBA{R: 200, G: 200, B: 50, A: 255})
	opts := DefaultTexStampOptions()
	opts.Blend = TexStampBlendOverlay
	outMid, _, err := StampTextureImage(midBase, midDecal, opts)
	if err != nil {
		t.Fatalf("overlay midtone: %v", err)
	}
	c := outMid.NRGBAAt(16, 16)
	// R: 180/255 >= 0.5 -> bright branch (> 180); G: 60/255 < 0.5 -> dark branch (~94).
	if c.R <= 180 || c.G <= 60 || c.G >= 120 {
		t.Fatalf("unexpected overlay midtone pixel: %+v", c)
	}
}

func TestTexStampScaleRotateOpacity(t *testing.T) {
	base := tstpSolid(32, 32, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	decal := tstpSolid(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	// Scale 2.0 -> 16x16 = 256 pixels touched spanning [8..23].
	scaleOpts := DefaultTexStampOptions()
	scaleOpts.Scale = 2.0
	outScale, repScale, err := StampTextureImage(base, decal, scaleOpts)
	if err != nil {
		t.Fatalf("scale 2.0: %v", err)
	}
	if repScale.PixelsTouched != 256 {
		t.Fatalf("scale 2.0 PixelsTouched = %d, want 256", repScale.PixelsTouched)
	}
	if got := outScale.NRGBAAt(8, 8); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("scale 2.0 inner corner (8,8) = %+v, want red", got)
	}
	if got := outScale.NRGBAAt(7, 8); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("scale 2.0 outside (7,8) = %+v, want blue", got)
	}

	// Rotate 45 deg: diamond centered at (16,16) with half-diagonal 4*sqrt(2) ~= 5.65.
	rotOpts := DefaultTexStampOptions()
	rotOpts.RotateDeg = 45.0
	outRot, repRot, err := StampTextureImage(base, decal, rotOpts)
	if err != nil {
		t.Fatalf("rotate 45: %v", err)
	}
	if repRot.PixelsTouched < 56 || repRot.PixelsTouched > 72 {
		t.Fatalf("rotate 45 PixelsTouched = %d, expected near 64", repRot.PixelsTouched)
	}
	// Rotated diamond tip at (20, 16) extends past the unrotated [12..19] box -> red.
	if got := outRot.NRGBAAt(20, 16); got.R != 255 {
		t.Fatalf("rotate 45 diamond tip (20,16) = %+v, want red", got)
	}
	// Original unrotated corner (12, 12) is distance 3.5*sqrt(2) ~= 4.95 along diagonal,
	// which in rotated frame is (0, 4.95) > 4.0 -> outside -> blue.
	if got := outRot.NRGBAAt(12, 12); got.B != 255 || got.R != 0 {
		t.Fatalf("rotate 45 cut corner (12,12) = %+v, want blue", got)
	}
	// Verify interior 5x5 core around center has zero holes.
	for y := 14; y <= 18; y++ {
		for x := 14; x <= 18; x++ {
			if got := outRot.NRGBAAt(x, y); got.R != 255 {
				t.Fatalf("rotate 45 interior hole at (%d,%d): %+v", x, y, got)
			}
		}
	}

	// Opacity 0.5 -> red over blue produces ~128, 0, ~128.
	opOpts := DefaultTexStampOptions()
	opOpts.Opacity = 0.5
	outOp, repOp, err := StampTextureImage(base, decal, opOpts)
	if err != nil {
		t.Fatalf("opacity 0.5: %v", err)
	}
	if repOp.PixelsTouched != 64 {
		t.Fatalf("opacity 0.5 PixelsTouched = %d, want 64", repOp.PixelsTouched)
	}
	c := outOp.NRGBAAt(16, 16)
	if math.Abs(float64(c.R)-128) > 1 || c.G != 0 || math.Abs(float64(c.B)-128) > 1 || c.A != 255 {
		t.Fatalf("opacity 0.5 center = %+v, want ~(128,0,128,255)", c)
	}

	// Opacity 0.0 -> untouched.
	zeroOpts := DefaultTexStampOptions()
	zeroOpts.Opacity = 0.0
	outZero, repZero, err := StampTextureImage(base, decal, zeroOpts)
	if err != nil {
		t.Fatalf("opacity 0: %v", err)
	}
	if repZero.PixelsTouched != 0 || !bytes.Equal(outZero.Pix, base.Pix) {
		t.Fatalf("opacity 0 should leave base untouched, touched=%d", repZero.PixelsTouched)
	}
}

func TestTexStampTileWrapAndPixelPlacement(t *testing.T) {
	base := tstpSolid(32, 32, color.NRGBA{R: 0, G: 0, B: 255, A: 255})
	decal := tstpSolid(8, 8, color.NRGBA{R: 255, G: 0, B: 0, A: 255})

	// Stamp at u=0.0, v=0.5 with Tile=true wraps onto both x=0 and x=31 edges.
	tileOpts := DefaultTexStampOptions()
	tileOpts.U = 0.0
	tileOpts.V = 0.5
	tileOpts.Tile = true
	outTile, repTile, err := StampTextureImage(base, decal, tileOpts)
	if err != nil {
		t.Fatalf("tile wrap: %v", err)
	}
	if repTile.PixelsTouched != 64 {
		t.Fatalf("tile wrap PixelsTouched = %d, want 64", repTile.PixelsTouched)
	}
	if got := outTile.NRGBAAt(0, 16); got.R != 255 {
		t.Fatalf("tile wrap left edge (0,16) = %+v, want red", got)
	}
	if got := outTile.NRGBAAt(31, 16); got.R != 255 {
		t.Fatalf("tile wrap right edge (31,16) = %+v, want red", got)
	}
	if got := outTile.NRGBAAt(4, 16); got.B != 255 || got.R != 0 {
		t.Fatalf("tile wrap outside left (4,16) = %+v, want blue", got)
	}
	if got := outTile.NRGBAAt(27, 16); got.B != 255 || got.R != 0 {
		t.Fatalf("tile wrap outside right (27,16) = %+v, want blue", got)
	}

	// Same position with Tile=false clips the left half (only 32 pixels touched, x=31 untouched).
	clipOpts := tileOpts
	clipOpts.Tile = false
	outClip, repClip, err := StampTextureImage(base, decal, clipOpts)
	if err != nil {
		t.Fatalf("clipped stamp: %v", err)
	}
	if repClip.PixelsTouched != 32 {
		t.Fatalf("clipped PixelsTouched = %d, want 32", repClip.PixelsTouched)
	}
	if got := outClip.NRGBAAt(31, 16); got.B != 255 || got.R != 0 {
		t.Fatalf("clipped right edge (31,16) = %+v, want blue", got)
	}

	// Explicit pixel coordinates (-x, -y) with UseUV=false.
	pxOpts := DefaultTexStampOptions()
	pxOpts.UseUV = false
	pxOpts.X = 6
	pxOpts.Y = 10
	outPx, repPx, err := StampTextureImage(base, decal, pxOpts)
	if err != nil {
		t.Fatalf("pixel placement: %v", err)
	}
	if repPx.CenterX != 6 || repPx.CenterY != 10 || repPx.PixelsTouched != 64 {
		t.Fatalf("unexpected pixel placement report: %+v", repPx)
	}
	// Spans x in [2..9], y in [6..13].
	if got := outPx.NRGBAAt(2, 6); got.R != 255 {
		t.Fatalf("pixel placement top-left (2,6) = %+v, want red", got)
	}
	if got := outPx.NRGBAAt(9, 13); got.R != 255 {
		t.Fatalf("pixel placement bottom-right (9,13) = %+v, want red", got)
	}
	if got := outPx.NRGBAAt(1, 6); got.B != 255 || got.R != 0 {
		t.Fatalf("pixel placement outside (1,6) = %+v, want blue", got)
	}
}

func TestTexStampFileRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	basePath := filepath.Join(dir, "base.png")
	decalPath := filepath.Join(dir, "decal.png")
	jpgBasePath := filepath.Join(dir, "base.jpg")
	outPNG1 := filepath.Join(dir, "out1.png")
	outPNG2 := filepath.Join(dir, "out2.png")
	outJPG := filepath.Join(dir, "out.jpg")

	base := tstpSolid(32, 32, color.NRGBA{R: 20, G: 40, B: 200, A: 255})
	decal := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := 2; y < 6; y++ {
		for x := 2; x < 6; x++ {
			decal.SetNRGBA(x, y, color.NRGBA{R: 240, G: 50, B: 30, A: 255})
		}
	}

	if err := mediaexr.WritePNG(basePath, base); err != nil {
		t.Fatalf("write base png: %v", err)
	}
	if err := mediaexr.WritePNG(decalPath, decal); err != nil {
		t.Fatalf("write decal png: %v", err)
	}
	jf, err := os.Create(jpgBasePath)
	if err != nil {
		t.Fatalf("create base jpg: %v", err)
	}
	if err := jpeg.Encode(jf, base, &jpeg.Options{Quality: 95}); err != nil {
		jf.Close()
		t.Fatalf("encode base jpg: %v", err)
	}
	jf.Close()

	opts := DefaultTexStampOptions()
	opts.Scale = 1.5
	opts.RotateDeg = 30
	opts.Opacity = 0.85
	opts.Blend = TexStampBlendScreen
	opts.Tile = true

	rep1, err := StampTextureFile(basePath, decalPath, outPNG1, opts)
	if err != nil {
		t.Fatalf("StampTextureFile PNG 1: %v", err)
	}
	rep2, err := StampTextureFile(basePath, decalPath, outPNG2, opts)
	if err != nil {
		t.Fatalf("StampTextureFile PNG 2: %v", err)
	}
	if rep1.PixelsTouched == 0 || rep1.PixelsTouched != rep2.PixelsTouched {
		t.Fatalf("unexpected touched counts: %d vs %d", rep1.PixelsTouched, rep2.PixelsTouched)
	}
	b1, err := os.ReadFile(outPNG1)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	b2, err := os.ReadFile(outPNG2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("PNG output is not byte-deterministic")
	}

	// JPEG input and JPEG output round-trip.
	repJ, err := StampTextureFile(jpgBasePath, decalPath, outJPG, opts)
	if err != nil {
		t.Fatalf("StampTextureFile JPEG: %v", err)
	}
	if repJ.Output != outJPG || repJ.BaseWidth != 32 || repJ.BaseHeight != 32 {
		t.Fatalf("unexpected JPEG report: %+v", repJ)
	}
	if _, err := tstpDecodeFile(outJPG); err != nil {
		t.Fatalf("decode JPEG output: %v", err)
	}
}

func TestTexStampValidationErrors(t *testing.T) {
	base := tstpSolid(8, 8, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
	decal := tstpSolid(4, 4, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	if _, _, err := StampTextureImage(nil, decal, DefaultTexStampOptions()); err == nil {
		t.Fatalf("expected error for nil base")
	}
	if _, _, err := StampTextureImage(base, nil, DefaultTexStampOptions()); err == nil {
		t.Fatalf("expected error for nil decal")
	}
	badScale := DefaultTexStampOptions()
	badScale.Scale = -1
	if _, _, err := StampTextureImage(base, decal, badScale); err == nil {
		t.Fatalf("expected error for negative scale")
	}
	badOp := DefaultTexStampOptions()
	badOp.Opacity = 1.5
	if _, _, err := StampTextureImage(base, decal, badOp); err == nil {
		t.Fatalf("expected error for opacity > 1")
	}
	badBlend := DefaultTexStampOptions()
	badBlend.Blend = "unknown"
	if _, _, err := StampTextureImage(base, decal, badBlend); err == nil {
		t.Fatalf("expected error for unknown blend")
	}
	if _, err := StampTextureFile("a.png", "b.png", "out.bmp", DefaultTexStampOptions()); err == nil {
		t.Fatalf("expected error for unsupported output extension")
	}
}
