package mediatexsandstone

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func trotMakePattern(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, color.NRGBA{
				R: uint8((x * 255) / max(1, w-1)),
				G: uint8((y * 255) / max(1, h-1)),
				B: uint8(((x*3 + y*5) * 17) % 256),
				A: 255,
			})
		}
	}
	return img
}

func TestTexRotateIdentityZeroAnd360(t *testing.T) {
	src := trotMakePattern(16, 12)
	for _, angle := range []float64{0, 360, -360} {
		for _, filter := range []string{TexRotateFilterNearest, TexRotateFilterBilinear, TexRotateFilterBicubic} {
			opts := DefaultTexRotateOptions()
			opts.Angle = angle
			opts.Filter = filter
			out, rep, err := TexRotate(src, opts)
			if err != nil {
				t.Fatalf("angle=%v filter=%s: %v", angle, filter, err)
			}
			if rep.SrcWidth != 16 || rep.SrcHeight != 12 || rep.OutWidth != 16 || rep.OutHeight != 12 {
				t.Fatalf("unexpected report dims: %+v", rep)
			}
			if !bytes.Equal(out.Pix, src.Pix) {
				t.Fatalf("angle=%v filter=%s did not preserve image exactly", angle, filter)
			}
		}
	}
}

func TestTexRotateExpand90And45(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 16, 8))
	// Paint distinct quadrants so we can verify clockwise 90 deg placement.
	for y := range 8 {
		for x := range 16 {
			c := color.NRGBA{R: 20, G: 40, B: 60, A: 255}
			if x == 0 && y == 0 {
				c = color.NRGBA{R: 255, G: 0, B: 0, A: 255} // top-left -> top-right after 90° CW
			} else if x == 15 && y == 0 {
				c = color.NRGBA{R: 0, G: 255, B: 0, A: 255} // top-right -> bottom-right after 90° CW
			} else if x == 0 && y == 7 {
				c = color.NRGBA{R: 0, G: 0, B: 255, A: 255} // bottom-left -> top-left after 90° CW
			}
			src.SetNRGBA(x, y, c)
		}
	}

	opts := DefaultTexRotateOptions()
	opts.Angle = 90
	opts.Expand = true
	opts.Filter = TexRotateFilterNearest
	out, rep, err := TexRotate(src, opts)
	if err != nil {
		t.Fatalf("TexRotate 90 expand: %v", err)
	}
	if rep.SrcWidth != 16 || rep.SrcHeight != 8 || rep.OutWidth != 8 || rep.OutHeight != 16 {
		t.Fatalf("expected 16x8 -> 8x16, got %+v", rep)
	}
	if got := out.NRGBAAt(7, 0); got != (color.NRGBA{R: 255, G: 0, B: 0, A: 255}) {
		t.Fatalf("top-left should rotate CW to top-right (7,0), got %+v", got)
	}
	if got := out.NRGBAAt(7, 15); got != (color.NRGBA{R: 0, G: 255, B: 0, A: 255}) {
		t.Fatalf("top-right should rotate CW to bottom-right (7,15), got %+v", got)
	}
	if got := out.NRGBAAt(0, 0); got != (color.NRGBA{R: 0, G: 0, B: 255, A: 255}) {
		t.Fatalf("bottom-left should rotate CW to top-left (0,0), got %+v", got)
	}

	// 45 degrees on 16x16 expands to ceil(16*sqrt(2)) = 23x23.
	sq := trotMakePattern(16, 16)
	opts45 := DefaultTexRotateOptions()
	opts45.Angle = 45
	opts45.Expand = true
	out45, rep45, err := TexRotate(sq, opts45)
	if err != nil {
		t.Fatalf("TexRotate 45 expand: %v", err)
	}
	wantDim := int(math.Ceil(16.0 * math.Sqrt2))
	if rep45.OutWidth != wantDim || rep45.OutHeight != wantDim {
		t.Fatalf("expected 45 deg expanded size %dx%d, got %dx%d", wantDim, wantDim, rep45.OutWidth, rep45.OutHeight)
	}
	if out45.Bounds().Dx() != wantDim || out45.Bounds().Dy() != wantDim {
		t.Fatalf("image bounds mismatch: %v", out45.Bounds())
	}
	// Outer corner (0,0) should be transparent with default border="transparent".
	if got := out45.NRGBAAt(0, 0); got.A != 0 {
		t.Fatalf("expected transparent corner at (0,0), got %+v", got)
	}
	// Center pixel should be opaque.
	if got := out45.NRGBAAt(wantDim/2, wantDim/2); got.A != 255 {
		t.Fatalf("expected opaque center pixel, got %+v", got)
	}
}

func TestTexRotateNormalMapVectorRotation(t *testing.T) {
	// Right-pointing tangent-space normal: R=200 (+X), G=128 (0), B=200 (+Z).
	src := image.NewNRGBA(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			src.SetNRGBA(x, y, color.NRGBA{R: 200, G: 128, B: 200, A: 255})
		}
	}

	// OpenGL convention (DirectX=false): +X rotated 90° CW points down (-Y in OpenGL => G < 128).
	optsGL := DefaultTexRotateOptions()
	optsGL.Angle = 90
	optsGL.NormalMap = true
	optsGL.DirectX = false
	outGL, repGL, err := TexRotate(src, optsGL)
	if err != nil {
		t.Fatalf("TexRotate normal OpenGL: %v", err)
	}
	if !repGL.NormalMap {
		t.Fatalf("expected NormalMap=true in report")
	}
	cGL := outGL.NRGBAAt(4, 4)
	nxGL := float64(cGL.R)/255.0*2.0 - 1.0
	nyGL := float64(cGL.G)/255.0*2.0 - 1.0
	nzGL := float64(cGL.B)/255.0*2.0 - 1.0
	lenGL := math.Sqrt(nxGL*nxGL + nyGL*nyGL + nzGL*nzGL)
	if math.Abs(nxGL) > 0.03 {
		t.Fatalf("OpenGL 90 CW: expected nx ~ 0, got %.4f (pixel=%+v)", nxGL, cGL)
	}
	if nyGL > -0.6 {
		t.Fatalf("OpenGL 90 CW: expected ny < -0.6 (down), got %.4f (pixel=%+v)", nyGL, cGL)
	}
	if nzGL < 0.6 {
		t.Fatalf("OpenGL 90 CW: expected nz > 0.6, got %.4f (pixel=%+v)", nzGL, cGL)
	}
	if math.Abs(lenGL-1.0) > 0.02 {
		t.Fatalf("OpenGL 90 CW: expected unit length ~ 1.0, got %.4f", lenGL)
	}

	// DirectX convention (DirectX=true): +X rotated 90° CW points down (+G in DirectX => G > 128).
	optsDX := DefaultTexRotateOptions()
	optsDX.Angle = 90
	optsDX.NormalMap = true
	optsDX.DirectX = true
	outDX, _, err := TexRotate(src, optsDX)
	if err != nil {
		t.Fatalf("TexRotate normal DirectX: %v", err)
	}
	cDX := outDX.NRGBAAt(4, 4)
	nxDX := float64(cDX.R)/255.0*2.0 - 1.0
	nyDX := float64(cDX.G)/255.0*2.0 - 1.0
	nzDX := float64(cDX.B)/255.0*2.0 - 1.0
	lenDX := math.Sqrt(nxDX*nxDX + nyDX*nyDX + nzDX*nzDX)
	if math.Abs(nxDX) > 0.03 {
		t.Fatalf("DirectX 90 CW: expected nx ~ 0, got %.4f (pixel=%+v)", nxDX, cDX)
	}
	if nyDX < 0.6 {
		t.Fatalf("DirectX 90 CW: expected ny > 0.6 (down in DX), got %.4f (pixel=%+v)", nyDX, cDX)
	}
	if math.Abs(lenDX-1.0) > 0.02 {
		t.Fatalf("DirectX 90 CW: expected unit length ~ 1.0, got %.4f", lenDX)
	}
}

func TestTexRotateFiltersAndBorders(t *testing.T) {
	// Checkerboard image with distinct edge colors so transparent, clamp, and wrap differ at corners.
	src := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			if ((x/4)+(y/4))%2 == 0 {
				src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 40, B: 40, A: 255})
			} else {
				src.SetNRGBA(x, y, color.NRGBA{R: 40, G: 40, B: 220, A: 255})
			}
		}
	}

	// Verify all three filters produce valid deterministic outputs.
	outputs := make(map[string]*image.NRGBA)
	for _, filter := range []string{TexRotateFilterNearest, TexRotateFilterBilinear, TexRotateFilterBicubic} {
		opts := DefaultTexRotateOptions()
		opts.Angle = 30
		opts.Filter = filter
		opts.Border = TexRotateBorderWrap
		a, _, err := TexRotate(src, opts)
		if err != nil {
			t.Fatalf("filter=%s: %v", filter, err)
		}
		b, _, err := TexRotate(src, opts)
		if err != nil {
			t.Fatalf("filter=%s second run: %v", filter, err)
		}
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Fatalf("filter=%s output is not deterministic", filter)
		}
		outputs[filter] = a
	}
	if bytes.Equal(outputs[TexRotateFilterNearest].Pix, outputs[TexRotateFilterBilinear].Pix) {
		t.Fatalf("expected nearest and bilinear outputs to differ at 30 deg")
	}
	if bytes.Equal(outputs[TexRotateFilterBilinear].Pix, outputs[TexRotateFilterBicubic].Pix) {
		t.Fatalf("expected bilinear and bicubic outputs to differ at 30 deg")
	}

	// Verify border modes differ at corners on a 45 deg rotation without expand.
	optsTrans := DefaultTexRotateOptions()
	optsTrans.Angle = 45
	optsTrans.Border = TexRotateBorderTransparent
	outTrans, _, err := TexRotate(src, optsTrans)
	if err != nil {
		t.Fatalf("border transparent: %v", err)
	}
	if outTrans.NRGBAAt(0, 0).A != 0 {
		t.Fatalf("expected transparent corner at (0,0), got %+v", outTrans.NRGBAAt(0, 0))
	}

	optsClamp := DefaultTexRotateOptions()
	optsClamp.Angle = 45
	optsClamp.Border = TexRotateBorderClamp
	outClamp, _, err := TexRotate(src, optsClamp)
	if err != nil {
		t.Fatalf("border clamp: %v", err)
	}
	if outClamp.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("expected opaque clamped corner at (0,0), got %+v", outClamp.NRGBAAt(0, 0))
	}

	optsWrap := DefaultTexRotateOptions()
	optsWrap.Angle = 45
	optsWrap.Border = TexRotateBorderWrap
	outWrap, _, err := TexRotate(src, optsWrap)
	if err != nil {
		t.Fatalf("border wrap: %v", err)
	}
	if outWrap.NRGBAAt(0, 0).A != 255 {
		t.Fatalf("expected opaque wrapped corner at (0,0), got %+v", outWrap.NRGBAAt(0, 0))
	}
	if bytes.Equal(outClamp.Pix, outWrap.Pix) {
		t.Fatalf("expected clamp and wrap borders to produce different pixels")
	}
}

func TestTexRotateFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")

	src := trotMakePattern(12, 8)
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	opts := DefaultTexRotateOptions()
	opts.Angle = 90
	opts.Expand = true
	opts.Filter = TexRotateFilterBicubic
	rep, err := TexRotateFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexRotateFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.SrcWidth != 12 || rep.SrcHeight != 8 || rep.OutWidth != 8 || rep.OutHeight != 12 {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}

func TestTexRotateInvalidOptions(t *testing.T) {
	src := trotMakePattern(8, 8)

	if _, _, err := TexRotate(nil, DefaultTexRotateOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	badFilter := DefaultTexRotateOptions()
	badFilter.Filter = "lanczos"
	if _, _, err := TexRotate(src, badFilter); err == nil {
		t.Fatalf("expected error for invalid filter")
	}

	badBorder := DefaultTexRotateOptions()
	badBorder.Border = "mirror"
	if _, _, err := TexRotate(src, badBorder); err == nil {
		t.Fatalf("expected error for invalid border")
	}

	badAngle := DefaultTexRotateOptions()
	badAngle.Angle = math.NaN()
	if _, _, err := TexRotate(src, badAngle); err == nil {
		t.Fatalf("expected error for NaN angle")
	}

	badPivotX := DefaultTexRotateOptions()
	badPivotX.PivotX = 1.5
	if _, _, err := TexRotate(src, badPivotX); err == nil {
		t.Fatalf("expected error for out-of-range pivot-x")
	}

	badPivotY := DefaultTexRotateOptions()
	badPivotY.PivotY = -0.1
	if _, _, err := TexRotate(src, badPivotY); err == nil {
		t.Fatalf("expected error for out-of-range pivot-y")
	}

	if _, err := TexRotateFile("", "/tmp/out.png", DefaultTexRotateOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexRotateFile("/tmp/in.png", "", DefaultTexRotateOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexRotateFile("/tmp/in.png", "/tmp/out.jpg", DefaultTexRotateOptions()); err == nil {
		t.Fatalf("expected error for non-png output extension")
	}
}
