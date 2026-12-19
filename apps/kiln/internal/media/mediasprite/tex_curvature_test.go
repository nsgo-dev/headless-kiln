package mediasprite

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

func tcrvMapFlatNormal(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	c := color.NRGBA{R: 128, G: 128, B: 255, A: 255}
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tcrvMapBumpNormal(size int, convex, directX bool) *image.NRGBA {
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
				nx = sign * dx * 0.85
				ny = sign * (-dy) * 0.85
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

func TestTexCurvatureFlatNormal(t *testing.T) {
	src := tcrvMapFlatNormal(16, 16)

	for _, tc := range []struct {
		mode string
		want uint8
	}{
		{TexCurvatureModeBoth, 128},
		{TexCurvatureModeConvex, 0},
		{TexCurvatureModeConcave, 0},
	} {
		opts := DefaultTexCurvatureOptions()
		opts.Mode = tc.mode
		out, rep, err := TexCurvature(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", tc.mode, err)
		}
		if rep.Width != 16 || rep.Height != 16 || rep.Mode != tc.mode {
			t.Fatalf("mode %s: unexpected report %+v", tc.mode, rep)
		}
		if rep.ConvexFraction != 0 || rep.ConcaveFraction != 0 {
			t.Fatalf("mode %s: flat normal should have 0 convex/concave fractions, got %+v", tc.mode, rep)
		}
		for y := range 16 {
			for x := range 16 {
				p := out.NRGBAAt(x, y)
				if p.R != tc.want || p.G != tc.want || p.B != tc.want || p.A != 255 {
					t.Fatalf("mode %s at (%d,%d): got %+v, want grayscale %d with A=255", tc.mode, x, y, p, tc.want)
				}
			}
		}
	}
}

func TestTexCurvatureConvexBump(t *testing.T) {
	src := tcrvMapBumpNormal(32, true, false)

	opts := DefaultTexCurvatureOptions()
	opts.Strength = 4.0
	opts.Radius = 2
	bothOut, bothRep, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("both: %v", err)
	}
	center := bothOut.NRGBAAt(16, 16)
	if center.R <= 150 || center.R != center.G || center.G != center.B || center.A != 255 {
		t.Fatalf("expected bright convex center in both mode, got %+v", center)
	}
	if bothRep.ConvexFraction <= 0 {
		t.Fatalf("expected positive convex fraction, got %+v", bothRep)
	}

	opts.Mode = TexCurvatureModeConvex
	convOut, _, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("convex: %v", err)
	}
	if convOut.NRGBAAt(16, 16).R < 50 {
		t.Fatalf("expected strong convex center, got %d", convOut.NRGBAAt(16, 16).R)
	}

	opts.Mode = TexCurvatureModeConcave
	concOut, _, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("concave: %v", err)
	}
	if concOut.NRGBAAt(16, 16).R != 0 {
		t.Fatalf("expected zero concave value at convex center, got %d", concOut.NRGBAAt(16, 16).R)
	}
}

func TestTexCurvatureConcavePit(t *testing.T) {
	src := tcrvMapBumpNormal(32, false, false)

	opts := DefaultTexCurvatureOptions()
	opts.Strength = 4.0
	opts.Radius = 2
	bothOut, bothRep, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("both: %v", err)
	}
	center := bothOut.NRGBAAt(16, 16)
	if center.R >= 105 {
		t.Fatalf("expected dark concave center in both mode, got %+v", center)
	}
	if bothRep.ConcaveFraction <= 0 {
		t.Fatalf("expected positive concave fraction, got %+v", bothRep)
	}

	opts.Mode = TexCurvatureModeConcave
	concOut, _, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("concave: %v", err)
	}
	if concOut.NRGBAAt(16, 16).R < 50 {
		t.Fatalf("expected strong concave center, got %d", concOut.NRGBAAt(16, 16).R)
	}

	opts.Mode = TexCurvatureModeConvex
	convOut, _, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("convex: %v", err)
	}
	if convOut.NRGBAAt(16, 16).R != 0 {
		t.Fatalf("expected zero convex value at concave center, got %d", convOut.NRGBAAt(16, 16).R)
	}
}

func TestTexCurvatureFlipYDirectX(t *testing.T) {
	glNorm := tcrvMapBumpNormal(32, true, false)
	dxNorm := tcrvMapBumpNormal(32, true, true)

	optsGL := DefaultTexCurvatureOptions()
	optsGL.Strength = 3.0
	optsGL.Radius = 2
	outGL, _, err := TexCurvature(glNorm, optsGL)
	if err != nil {
		t.Fatalf("gl: %v", err)
	}

	optsDX := optsGL
	optsDX.FlipY = true
	outDX, repDX, err := TexCurvature(dxNorm, optsDX)
	if err != nil {
		t.Fatalf("dx: %v", err)
	}
	if !repDX.FlipY {
		t.Fatalf("expected FlipY=true in report")
	}

	// OpenGL and DirectX normal maps only differ by 1-LSB quantization rounding on G=128.
	maxDiff := 0
	for i := 0; i < len(outGL.Pix); i += 4 {
		d := int(outGL.Pix[i]) - int(outDX.Pix[i])
		if d < 0 {
			d = -d
		}
		if d > maxDiff {
			maxDiff = d
		}
	}
	if maxDiff > 2 {
		t.Fatalf("FlipY DirectX output diverged from OpenGL output: maxDiff=%d", maxDiff)
	}
}

func TestTexCurvatureMultiScaleBlurInvertWrap(t *testing.T) {
	src := tcrvMapBumpNormal(32, true, false)

	// MultiScale=true should average scales 1, 2, 4, 8 and differ from single-scale radius=8.
	optsSingle := DefaultTexCurvatureOptions()
	optsSingle.Strength = 2.0
	optsSingle.Radius = 8
	optsSingle.MultiScale = false
	outSingle, _, err := TexCurvature(src, optsSingle)
	if err != nil {
		t.Fatalf("single scale: %v", err)
	}

	optsMulti := optsSingle
	optsMulti.MultiScale = true
	outMulti, repMulti, err := TexCurvature(src, optsMulti)
	if err != nil {
		t.Fatalf("multi scale: %v", err)
	}
	if !repMulti.MultiScale {
		t.Fatalf("expected MultiScale=true in report")
	}
	if bytes.Equal(outSingle.Pix, outMulti.Pix) {
		t.Fatalf("expected multi-scale output to differ from single-scale radius=8")
	}

	// Invert=true should complement pixel intensities.
	optsInv := optsMulti
	optsInv.Invert = true
	outInv, repInv, err := TexCurvature(src, optsInv)
	if err != nil {
		t.Fatalf("invert: %v", err)
	}
	if !repInv.Invert {
		t.Fatalf("expected Invert=true in report")
	}
	for i := 0; i < len(outMulti.Pix); i += 4 {
		sum := int(outMulti.Pix[i]) + int(outInv.Pix[i])
		if sum < 254 || sum > 256 {
			t.Fatalf("pixel %d: expected complement sum ~255, got %d + %d = %d", i/4, outMulti.Pix[i], outInv.Pix[i], sum)
		}
	}

	// Blur should smooth a sharp normal impulse and reduce its peak.
	impulse := tcrvMapFlatNormal(16, 16)
	impulse.SetNRGBA(7, 8, color.NRGBA{R: 0, G: 128, B: 255, A: 255})
	impulse.SetNRGBA(9, 8, color.NRGBA{R: 255, G: 128, B: 255, A: 255})

	optsSharp := DefaultTexCurvatureOptions()
	optsSharp.Mode = TexCurvatureModeConvex
	optsSharp.Strength = 2.0
	outSharp, _, err := TexCurvature(impulse, optsSharp)
	if err != nil {
		t.Fatalf("sharp: %v", err)
	}

	optsBlur := optsSharp
	optsBlur.Blur = 1.5
	outBlur, repBlur, err := TexCurvature(impulse, optsBlur)
	if err != nil {
		t.Fatalf("blur: %v", err)
	}
	if repBlur.Blur != 1.5 {
		t.Fatalf("expected Blur=1.5 in report, got %v", repBlur.Blur)
	}
	if outBlur.NRGBAAt(8, 8).R >= outSharp.NRGBAAt(8, 8).R {
		t.Fatalf("expected blur to soften peak at (8,8): sharp=%d blur=%d", outSharp.NRGBAAt(8, 8).R, outBlur.NRGBAAt(8, 8).R)
	}
	if outBlur.NRGBAAt(8, 6).R <= outSharp.NRGBAAt(8, 6).R {
		t.Fatalf("expected blur to spread energy to (8,6): sharp=%d blur=%d", outSharp.NRGBAAt(8, 6).R, outBlur.NRGBAAt(8, 6).R)
	}

	// Wrap=false vs Wrap=true should differ at the border for a horizontal ramp normal map.
	ramp := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			r := uint8(x * 17)
			ramp.SetNRGBA(x, y, color.NRGBA{R: r, G: 128, B: 255, A: 255})
		}
	}
	optsWrap := DefaultTexCurvatureOptions()
	optsWrap.Wrap = true
	outWrap, _, err := TexCurvature(ramp, optsWrap)
	if err != nil {
		t.Fatalf("wrap=true: %v", err)
	}
	optsClamp := optsWrap
	optsClamp.Wrap = false
	outClamp, repClamp, err := TexCurvature(ramp, optsClamp)
	if err != nil {
		t.Fatalf("wrap=false: %v", err)
	}
	if repClamp.Wrap {
		t.Fatalf("expected Wrap=false in report")
	}
	if outWrap.NRGBAAt(0, 8).R == outClamp.NRGBAAt(0, 8).R {
		t.Fatalf("expected border pixel to differ between wrap=true (%d) and wrap=false (%d)",
			outWrap.NRGBAAt(0, 8).R, outClamp.NRGBAAt(0, 8).R)
	}
}

func TestTexCurvatureDeterminismAndFile(t *testing.T) {
	src := tcrvMapBumpNormal(24, true, false)
	opts := DefaultTexCurvatureOptions()
	opts.Strength = 2.5
	opts.Radius = 4
	opts.MultiScale = true
	opts.Blur = 1.0

	a, repA, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, repB, err := TexCurvature(src, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("non-deterministic output")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "normal.png")
	outPath := filepath.Join(dir, "curv.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("write input: %v", err)
	}
	fileRep, err := TexCurvatureFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexCurvatureFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 24 || fileRep.Height != 24 {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexCurvatureInvalidOptions(t *testing.T) {
	src := tcrvMapFlatNormal(8, 8)
	valid := DefaultTexCurvatureOptions()

	if _, _, err := TexCurvature(nil, valid); err == nil {
		t.Fatalf("expected error for nil image")
	}
	if _, _, err := TexCurvature(image.NewNRGBA(image.Rect(0, 0, 0, 0)), valid); err == nil {
		t.Fatalf("expected error for empty image")
	}

	badModes := []TexCurvatureOptions{
		{Mode: "invalid", Strength: 1, Radius: 1},
		{Mode: "both", Strength: 0, Radius: 1},
		{Mode: "both", Strength: -1, Radius: 1},
		{Mode: "both", Strength: math.NaN(), Radius: 1},
		{Mode: "both", Strength: math.Inf(1), Radius: 1},
		{Mode: "both", Strength: 1, Radius: 0},
		{Mode: "both", Strength: 1, Radius: 17},
		{Mode: "both", Strength: 1, Radius: 1, Blur: -0.5},
		{Mode: "both", Strength: 1, Radius: 1, Blur: math.NaN()},
		{Mode: "both", Strength: 1, Radius: 1, Blur: math.Inf(1)},
	}
	for i, opts := range badModes {
		if _, _, err := TexCurvature(src, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}

	dir := t.TempDir()
	if _, err := TexCurvatureFile("", filepath.Join(dir, "out.png"), valid); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexCurvatureFile(filepath.Join(dir, "in.png"), "", valid); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexCurvatureFile(filepath.Join(dir, "in.png"), filepath.Join(dir, "out.jpg"), valid); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
