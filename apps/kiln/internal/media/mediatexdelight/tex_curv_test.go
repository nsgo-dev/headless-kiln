package mediatexdelight

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexpack"
)

func tcrvFlatImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tcrvMakeDomeNormalMap(size int, convex, directX bool) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	cx, cy := float64(size-1)*0.5, float64(size-1)*0.5
	rad := float64(size) * 0.4
	sign := 1.0
	if !convex {
		sign = -1.0
	}
	for y := range size {
		for x := range size {
			dx := (float64(x) - cx) / rad
			dy := (float64(y) - cy) / rad
			r2 := dx*dx + dy*dy
			var nx, ny, nz float64
			if r2 < 1.0 {
				// Convex dome: normal points outward (+x on right, +y_gl on top where y < cy).
				nx = sign * dx * 0.8
				ny = sign * (-dy) * 0.8
				nz = math.Sqrt(math.Max(0.01, 1.0-nx*nx-ny*ny))
			} else {
				nx, ny, nz = 0, 0, 1
			}
			if directX {
				ny = -ny
			}
			img.SetNRGBA(x, y, color.NRGBA{
				R: mediatexpack.QuantizeU8(nx*0.5 + 0.5),
				G: mediatexpack.QuantizeU8(ny*0.5 + 0.5),
				B: mediatexpack.QuantizeU8(nz*0.5 + 0.5),
				A: 255,
			})
		}
	}
	return img
}

func TestTexCurvFlatHeightAllModes(t *testing.T) {
	src := tcrvFlatImage(16, 16, color.NRGBA{R: 120, G: 120, B: 120, A: 200})

	for _, tc := range []struct {
		mode string
		want uint8
	}{
		{TexCurvModeSigned, 128},
		{TexCurvModeConvex, 0},
		{TexCurvModeConcave, 0},
	} {
		opts := DefaultTexCurvOptions()
		opts.OutputMode = tc.mode
		out, rep, err := BakeTexCurv(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", tc.mode, err)
		}
		if rep.ConvexFraction != 0 || rep.ConcaveFraction != 0 {
			t.Fatalf("mode %s: expected zero fractions on flat surface, got %+v", tc.mode, rep)
		}
		for y := range 16 {
			for x := range 16 {
				c := out.NRGBAAt(x, y)
				if c.R != tc.want || c.G != tc.want || c.B != tc.want {
					t.Fatalf("mode %s at (%d,%d): got RGB=(%d,%d,%d), want %d", tc.mode, x, y, c.R, c.G, c.B, tc.want)
				}
				if c.A != 200 {
					t.Fatalf("mode %s at (%d,%d): alpha=%d, want 200", tc.mode, x, y, c.A)
				}
			}
		}
	}
}

func TestTexCurvHeightRidgeAndGroove(t *testing.T) {
	w, h := 32, 32
	src := tcrvFlatImage(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	// Bright vertical ridge at x=8, dark vertical groove at x=24.
	for y := range h {
		src.SetNRGBA(8, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		src.SetNRGBA(24, y, color.NRGBA{R: 0, G: 0, B: 0, A: 123})
	}

	// Signed mode.
	signedOut, signedRep, err := BakeTexCurv(src, TexCurvOptions{})
	if err != nil {
		t.Fatalf("signed bake: %v", err)
	}
	if signedRep.InputMode != TexCurvInputHeight || signedRep.OutputMode != TexCurvModeSigned {
		t.Fatalf("unexpected default modes: %+v", signedRep)
	}
	if signedRep.ConvexFraction <= 0 || signedRep.ConcaveFraction <= 0 {
		t.Fatalf("expected positive convex & concave fractions, got %+v", signedRep)
	}
	ridgeSigned := signedOut.NRGBAAt(8, 16)
	grooveSigned := signedOut.NRGBAAt(24, 16)
	flatSigned := signedOut.NRGBAAt(16, 16)
	if ridgeSigned.R <= 180 {
		t.Fatalf("expected bright convex ridge in signed mode, got %d", ridgeSigned.R)
	}
	if grooveSigned.R >= 80 {
		t.Fatalf("expected dark concave groove in signed mode, got %d", grooveSigned.R)
	}
	if grooveSigned.A != 123 {
		t.Fatalf("expected preserved alpha 123, got %d", grooveSigned.A)
	}
	if flatSigned.R != 128 {
		t.Fatalf("expected neutral 128 on flat midpoint, got %d", flatSigned.R)
	}

	// Convex mode.
	optsConvex := DefaultTexCurvOptions()
	optsConvex.OutputMode = TexCurvModeConvex
	convexOut, _, err := BakeTexCurv(src, optsConvex)
	if err != nil {
		t.Fatalf("convex bake: %v", err)
	}
	if convexOut.NRGBAAt(8, 16).R < 150 {
		t.Fatalf("expected strong convex mask on ridge, got %d", convexOut.NRGBAAt(8, 16).R)
	}
	if convexOut.NRGBAAt(24, 16).R != 0 {
		t.Fatalf("expected zero convex mask on groove, got %d", convexOut.NRGBAAt(24, 16).R)
	}

	// Concave mode.
	optsConcave := DefaultTexCurvOptions()
	optsConcave.OutputMode = TexCurvModeConcave
	concaveOut, _, err := BakeTexCurv(src, optsConcave)
	if err != nil {
		t.Fatalf("concave bake: %v", err)
	}
	if concaveOut.NRGBAAt(24, 16).R < 150 {
		t.Fatalf("expected strong concave mask on groove, got %d", concaveOut.NRGBAAt(24, 16).R)
	}
	if concaveOut.NRGBAAt(8, 16).R != 0 {
		t.Fatalf("expected zero concave mask on ridge, got %d", concaveOut.NRGBAAt(8, 16).R)
	}
}

func TestTexCurvNormalDomeBowlAndDirectX(t *testing.T) {
	// Flat normal map -> 128 everywhere.
	flatNorm := tcrvFlatImage(16, 16, color.NRGBA{R: 128, G: 128, B: 255, A: 255})
	optsFlat := DefaultTexCurvOptions()
	optsFlat.InputMode = TexCurvInputNormal
	outFlat, repFlat, err := BakeTexCurv(flatNorm, optsFlat)
	if err != nil {
		t.Fatalf("flat normal bake: %v", err)
	}
	if outFlat.NRGBAAt(8, 8).R != 128 || repFlat.ConvexFraction != 0 || repFlat.ConcaveFraction != 0 {
		t.Fatalf("expected neutral curvature for flat normal, got pix=%v rep=%+v", outFlat.NRGBAAt(8, 8), repFlat)
	}

	// Convex dome (OpenGL).
	domeGL := tcrvMakeDomeNormalMap(33, true, false)
	optsGL := DefaultTexCurvOptions()
	optsGL.InputMode = TexCurvInputNormal
	optsGL.Radius = 2
	optsGL.Strength = 4.0
	outDomeGL, repDomeGL, err := BakeTexCurv(domeGL, optsGL)
	if err != nil {
		t.Fatalf("dome GL bake: %v", err)
	}
	if outDomeGL.NRGBAAt(16, 16).R <= 160 {
		t.Fatalf("expected convex dome center > 160, got %d", outDomeGL.NRGBAAt(16, 16).R)
	}
	if repDomeGL.ConvexFraction <= 0 {
		t.Fatalf("expected convex fraction > 0, got %+v", repDomeGL)
	}

	// Concave bowl (OpenGL).
	bowlGL := tcrvMakeDomeNormalMap(33, false, false)
	outBowlGL, repBowlGL, err := BakeTexCurv(bowlGL, optsGL)
	if err != nil {
		t.Fatalf("bowl GL bake: %v", err)
	}
	if outBowlGL.NRGBAAt(16, 16).R >= 96 {
		t.Fatalf("expected concave bowl center < 96, got %d", outBowlGL.NRGBAAt(16, 16).R)
	}
	if repBowlGL.ConcaveFraction <= 0 {
		t.Fatalf("expected concave fraction > 0, got %+v", repBowlGL)
	}

	// DirectX dome with DirectX=true matches OpenGL dome with DirectX=false.
	domeDX := tcrvMakeDomeNormalMap(33, true, true)
	optsDX := optsGL
	optsDX.DirectX = true
	outDomeDX, repDomeDX, err := BakeTexCurv(domeDX, optsDX)
	if err != nil {
		t.Fatalf("dome DX bake: %v", err)
	}
	if !repDomeDX.DirectX {
		t.Fatalf("expected report DirectX=true")
	}
	for y := range 33 {
		for x := range 33 {
			a := int(outDomeGL.NRGBAAt(x, y).R)
			b := int(outDomeDX.NRGBAAt(x, y).R)
			if a-b > 1 || b-a > 1 {
				t.Fatalf("GL vs DX mismatch at (%d,%d): gl=%d dx=%d", x, y, a, b)
			}
		}
	}
}

func TestTexCurvTileableWrappingAndDeterminism(t *testing.T) {
	// Place a bright ridge along x=0. With tileable=true, x=w-1 sees the ridge
	// across the periodic boundary and gets a concave rim (< 128). With tileable=false,
	// x=w-1 is far from x=0 and stays neutral (128).
	w, h := 16, 16
	src := tcrvFlatImage(w, h, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	for y := range h {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	optsTile := DefaultTexCurvOptions()
	optsTile.Tileable = true
	outTile1, _, err := BakeTexCurv(src, optsTile)
	if err != nil {
		t.Fatalf("tile bake 1: %v", err)
	}
	outTile2, _, err := BakeTexCurv(src, optsTile)
	if err != nil {
		t.Fatalf("tile bake 2: %v", err)
	}
	if !bytes.Equal(outTile1.Pix, outTile2.Pix) {
		t.Fatalf("expected deterministic output across repeated calls")
	}
	if outTile1.NRGBAAt(w-1, 8).R >= 128 {
		t.Fatalf("expected wrapped concave halo at x=%d when tileable=true, got %d", w-1, outTile1.NRGBAAt(w-1, 8).R)
	}

	optsClamp := DefaultTexCurvOptions()
	optsClamp.Tileable = false
	outClamp, repClamp, err := BakeTexCurv(src, optsClamp)
	if err != nil {
		t.Fatalf("clamp bake: %v", err)
	}
	if repClamp.Tileable {
		t.Fatalf("expected report Tileable=false")
	}
	if outClamp.NRGBAAt(w-1, 8).R != 128 {
		t.Fatalf("expected neutral 128 at x=%d when tileable=false, got %d", w-1, outClamp.NRGBAAt(w-1, 8).R)
	}
}

func TestTexCurvStrengthAndContrastMonotonicity(t *testing.T) {
	src := tcrvFlatImage(16, 16, color.NRGBA{R: 128, G: 128, B: 128, A: 255})
	src.SetNRGBA(8, 8, color.NRGBA{R: 180, G: 180, B: 180, A: 255})

	optsLow := DefaultTexCurvOptions()
	optsLow.Strength = 1.0
	optsLow.Contrast = 1.0
	outLow, _, err := BakeTexCurv(src, optsLow)
	if err != nil {
		t.Fatalf("low bake: %v", err)
	}

	optsHigh := DefaultTexCurvOptions()
	optsHigh.Strength = 4.0
	optsHigh.Contrast = 1.5
	outHigh, _, err := BakeTexCurv(src, optsHigh)
	if err != nil {
		t.Fatalf("high bake: %v", err)
	}

	if outHigh.NRGBAAt(8, 8).R <= outLow.NRGBAAt(8, 8).R {
		t.Fatalf("expected higher strength/contrast peak > low peak: high=%d low=%d",
			outHigh.NRGBAAt(8, 8).R, outLow.NRGBAAt(8, 8).R)
	}
}

func TestTexCurvFileRoundTripAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	outPath := filepath.Join(dir, "curv.png")

	src := tcrvFlatImage(16, 16, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	src.SetNRGBA(8, 8, color.NRGBA{R: 220, G: 220, B: 220, A: 255})
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}

	rep, err := BakeTexCurvFile(inPath, outPath, DefaultTexCurvOptions())
	if err != nil {
		t.Fatalf("BakeTexCurvFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 {
		t.Fatalf("unexpected report: %+v", rep)
	}

	if _, _, err := BakeTexCurv(nil, DefaultTexCurvOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, err := BakeTexCurvFile("", outPath, DefaultTexCurvOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := BakeTexCurvFile(inPath, "", DefaultTexCurvOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := BakeTexCurvFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexCurvOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}

	badOpts := []TexCurvOptions{
		{InputMode: "albedo"},
		{OutputMode: "mask"},
		{Radius: 0, RadiusSet: true},
		{Radius: 17, RadiusSet: true},
		{Strength: -1, StrengthSet: true},
		{Contrast: 0, ContrastSet: true},
	}
	for i, opts := range badOpts {
		if _, _, err := BakeTexCurv(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}
}
