package mediatexfoam

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tflpAsymmetric4x2() *image.NRGBA {
	// Asymmetric 4x2 pattern where every pixel has a unique RGBA value:
	// R = 10 + x*50, G = 20 + y*100, B = 30 + x*20 + y*5, A = 200 + x*10 + y*5.
	img := image.NewNRGBA(image.Rect(0, 0, 4, 2))
	for y := range 2 {
		for x := range 4 {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8(10 + x*50),
				G: uint8(20 + y*100),
				B: uint8(30 + x*20 + y*5),
				A: uint8(200 + x*10 + y*5),
			})
		}
	}
	return img
}

func TestTexFlipSpatialOperations(t *testing.T) {
	src := tflpAsymmetric4x2()
	tl := src.NRGBAAt(0, 0)
	tr := src.NRGBAAt(3, 0)
	bl := src.NRGBAAt(0, 1)
	br := src.NRGBAAt(3, 1)

	t.Run("horizontal", func(t *testing.T) {
		opts := DefaultTexFlipOptions()
		opts.Horizontal = true
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip horizontal: %v", err)
		}
		if rep.SrcWidth != 4 || rep.SrcHeight != 2 || rep.OutWidth != 4 || rep.OutHeight != 2 {
			t.Fatalf("unexpected dims: %+v", rep)
		}
		if out.NRGBAAt(3, 0) != tl || out.NRGBAAt(0, 0) != tr || out.NRGBAAt(3, 1) != bl || out.NRGBAAt(0, 1) != br {
			t.Fatalf("horizontal corner mismatch")
		}
	})

	t.Run("vertical", func(t *testing.T) {
		opts := DefaultTexFlipOptions()
		opts.Vertical = true
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip vertical: %v", err)
		}
		if rep.OutWidth != 4 || rep.OutHeight != 2 {
			t.Fatalf("unexpected dims: %+v", rep)
		}
		if out.NRGBAAt(0, 1) != tl || out.NRGBAAt(3, 1) != tr || out.NRGBAAt(0, 0) != bl || out.NRGBAAt(3, 0) != br {
			t.Fatalf("vertical corner mismatch")
		}
	})

	t.Run("rotate_90", func(t *testing.T) {
		opts := DefaultTexFlipOptions()
		opts.Rotate = 90
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip rotate 90: %v", err)
		}
		if rep.SrcWidth != 4 || rep.SrcHeight != 2 || rep.OutWidth != 2 || rep.OutHeight != 4 || rep.Rotate != 90 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		// 90 deg CW: (0,0)->(1,0), (3,0)->(1,3), (0,1)->(0,0), (3,1)->(0,3).
		if out.NRGBAAt(1, 0) != tl || out.NRGBAAt(1, 3) != tr || out.NRGBAAt(0, 0) != bl || out.NRGBAAt(0, 3) != br {
			t.Fatalf("rotate 90 corner mismatch")
		}
	})

	t.Run("rotate_180", func(t *testing.T) {
		opts := DefaultTexFlipOptions()
		opts.Rotate = 180
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip rotate 180: %v", err)
		}
		if rep.OutWidth != 4 || rep.OutHeight != 2 || rep.Rotate != 180 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		if out.NRGBAAt(3, 1) != tl || out.NRGBAAt(0, 1) != tr || out.NRGBAAt(3, 0) != bl || out.NRGBAAt(0, 0) != br {
			t.Fatalf("rotate 180 corner mismatch")
		}
	})

	t.Run("rotate_270_and_neg90", func(t *testing.T) {
		opts270 := DefaultTexFlipOptions()
		opts270.Rotate = 270
		out270, rep270, err := TexFlip(src, opts270)
		if err != nil {
			t.Fatalf("TexFlip rotate 270: %v", err)
		}
		if rep270.OutWidth != 2 || rep270.OutHeight != 4 || rep270.Rotate != 270 {
			t.Fatalf("unexpected report: %+v", rep270)
		}
		// 270 deg CW: (0,0)->(0,3), (3,0)->(0,0), (0,1)->(1,3), (3,1)->(1,0).
		if out270.NRGBAAt(0, 3) != tl || out270.NRGBAAt(0, 0) != tr || out270.NRGBAAt(1, 3) != bl || out270.NRGBAAt(1, 0) != br {
			t.Fatalf("rotate 270 corner mismatch")
		}

		optsNeg := DefaultTexFlipOptions()
		optsNeg.Rotate = -90
		outNeg, repNeg, err := TexFlip(src, optsNeg)
		if err != nil {
			t.Fatalf("TexFlip rotate -90: %v", err)
		}
		if repNeg.Rotate != 270 {
			t.Fatalf("expected -90 to normalize to 270, got %d", repNeg.Rotate)
		}
		if !bytes.Equal(out270.Pix, outNeg.Pix) {
			t.Fatalf("rotate -90 pixels differ from rotate 270")
		}
	})

	t.Run("transpose", func(t *testing.T) {
		opts := DefaultTexFlipOptions()
		opts.Transpose = true
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip transpose: %v", err)
		}
		if rep.OutWidth != 2 || rep.OutHeight != 4 {
			t.Fatalf("unexpected report: %+v", rep)
		}
		// Transpose (x,y)->(y,x): (0,0)->(0,0), (3,0)->(0,3), (0,1)->(1,0), (3,1)->(1,3).
		if out.NRGBAAt(0, 0) != tl || out.NRGBAAt(0, 3) != tr || out.NRGBAAt(1, 0) != bl || out.NRGBAAt(1, 3) != br {
			t.Fatalf("transpose corner mismatch")
		}
	})
}

func TestTexFlipNormalMapVectors(t *testing.T) {
	t.Run("horizontal_right_to_left", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		for y := range 2 {
			for x := range 2 {
				src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
			}
		}
		opts := DefaultTexFlipOptions()
		opts.Horizontal = true
		opts.NormalMap = true
		out, _, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip normal horizontal: %v", err)
		}
		got := out.NRGBAAt(0, 0)
		want := color.NRGBA{R: 55, G: 128, B: 200, A: 255}
		if got != want {
			t.Fatalf("horizontal normal flip: got %+v, want %+v", got, want)
		}
	})

	t.Run("rotate_90_opengl_vs_directx", func(t *testing.T) {
		// Right-leaning normal (R=200, G=128, B=200) and G-high normal (R=128, G=200, B=200).
		src := image.NewNRGBA(image.Rect(0, 0, 2, 1))
		src.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
		src.SetNRGBA(1, 0, color.NRGBA{R: 128, G: 200, B: 200, A: 255})

		// OpenGL (+Y up):
		// 90 CW: right (+X) -> down (-Y => G=55), up (+Y) -> right (+X => R=200).
		optsGL := DefaultTexFlipOptions()
		optsGL.Rotate = 90
		optsGL.NormalMap = true
		optsGL.DirectX = false
		outGL, _, err := TexFlip(src, optsGL)
		if err != nil {
			t.Fatalf("TexFlip normal rotate 90 OpenGL: %v", err)
		}
		// (0,0) -> (0,0), (1,0) -> (0,1) for 2x1 rotated 90 CW to 1x2.
		if got, want := outGL.NRGBAAt(0, 0), (color.NRGBA{R: 128, G: 55, B: 200, A: 255}); got != want {
			t.Fatalf("OpenGL rot90 right-leaning: got %+v, want %+v", got, want)
		}
		if got, want := outGL.NRGBAAt(0, 1), (color.NRGBA{R: 200, G: 127, B: 200, A: 255}); got != want {
			t.Fatalf("OpenGL rot90 up-leaning: got %+v, want %+v", got, want)
		}

		// DirectX (-Y green, so +G is down):
		// 90 CW: right (+X) -> down (+G => G=200), down (+G) -> left (-X => R=55).
		optsDX := DefaultTexFlipOptions()
		optsDX.Rotate = 90
		optsDX.NormalMap = true
		optsDX.DirectX = true
		outDX, _, err := TexFlip(src, optsDX)
		if err != nil {
			t.Fatalf("TexFlip normal rotate 90 DirectX: %v", err)
		}
		if got, want := outDX.NRGBAAt(0, 0), (color.NRGBA{R: 127, G: 200, B: 200, A: 255}); got != want {
			t.Fatalf("DirectX rot90 right-leaning: got %+v, want %+v", got, want)
		}
		if got, want := outDX.NRGBAAt(0, 1), (color.NRGBA{R: 55, G: 128, B: 200, A: 255}); got != want {
			t.Fatalf("DirectX rot90 down-leaning: got %+v, want %+v", got, want)
		}
	})

	t.Run("swap_normal_y", func(t *testing.T) {
		src := image.NewNRGBA(image.Rect(0, 0, 2, 2))
		src.SetNRGBA(0, 0, color.NRGBA{R: 140, G: 200, B: 250, A: 255})
		opts := DefaultTexFlipOptions()
		opts.SwapNormalY = true
		out, rep, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip swap-normal-y: %v", err)
		}
		if !rep.SwapNormalY {
			t.Fatalf("expected SwapNormalY=true in report")
		}
		if got, want := out.NRGBAAt(0, 0), (color.NRGBA{R: 140, G: 55, B: 250, A: 255}); got != want {
			t.Fatalf("SwapNormalY: got %+v, want %+v", got, want)
		}
	})
}

func TestTexFlipInvolutionAndDeterminism(t *testing.T) {
	src := tflpAsymmetric4x2()

	// Applying Horizontal twice returns identical bytes (both plain and NormalMap).
	for _, normalMap := range []bool{false, true} {
		opts := DefaultTexFlipOptions()
		opts.Horizontal = true
		opts.NormalMap = normalMap
		once, _, err := TexFlip(src, opts)
		if err != nil {
			t.Fatalf("TexFlip once (normalMap=%t): %v", normalMap, err)
		}
		twice, _, err := TexFlip(once, opts)
		if err != nil {
			t.Fatalf("TexFlip twice (normalMap=%t): %v", normalMap, err)
		}
		if !bytes.Equal(src.Pix, twice.Pix) {
			t.Fatalf("applying Horizontal twice (normalMap=%t) did not restore original bytes", normalMap)
		}
	}

	// Determinism across repeated runs.
	opts := TexFlipOptions{
		Transpose:   true,
		Rotate:      90,
		Horizontal:  true,
		Vertical:    true,
		NormalMap:   true,
		DirectX:     true,
		SwapNormalY: true,
	}
	a, repA, err := TexFlip(src, opts)
	if err != nil {
		t.Fatalf("TexFlip run A: %v", err)
	}
	b, repB, err := TexFlip(src, opts)
	if err != nil {
		t.Fatalf("TexFlip run B: %v", err)
	}
	if repA != repB || !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("TexFlip output is not deterministic")
	}
}

func TestTexFlipFileRoundTripAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "sub", "out.png")

	src := tflpAsymmetric4x2()
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := TexFlipOptions{
		Rotate:      90,
		Horizontal:  true,
		NormalMap:   true,
		SwapNormalY: true,
	}
	rep, err := TexFlipFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexFlipFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.SrcWidth != 4 || rep.SrcHeight != 2 || rep.OutWidth != 2 || rep.OutHeight != 4 {
		t.Fatalf("unexpected file report: %+v", rep)
	}

	f, err := os.Open(outPath)
	if err != nil {
		t.Fatalf("open output: %v", err)
	}
	defer f.Close()
	decoded, err := png.Decode(f)
	if err != nil {
		t.Fatalf("decode output png: %v", err)
	}
	wantImg, _, err := TexFlip(src, opts)
	if err != nil {
		t.Fatalf("TexFlip direct: %v", err)
	}
	if !bytes.Equal(mediatexpack.InternalToNRGBA(decoded).Pix, wantImg.Pix) {
		t.Fatalf("file round-trip pixels differ from in-memory TexFlip")
	}

	// Invalid rotate angle error.
	badOpts := DefaultTexFlipOptions()
	badOpts.Rotate = 45
	if _, _, err := TexFlip(src, badOpts); err == nil {
		t.Fatalf("expected error for rotate=45")
	}
	if _, err := TexFlipFile(inPath, outPath, badOpts); err == nil {
		t.Fatalf("expected TexFlipFile error for rotate=45")
	}
	if _, _, err := TexFlip(nil, DefaultTexFlipOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := TexFlipFile("", outPath, DefaultTexFlipOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexFlipFile(inPath, "", DefaultTexFlipOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexFlipFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexFlipOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
