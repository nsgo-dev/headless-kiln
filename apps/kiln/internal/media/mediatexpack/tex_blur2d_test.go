package mediatexpack

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func tb2dTestCenterDot(size int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	c := size / 2
	img.SetNRGBA(c, c, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	return img
}

func TestTexBlur2DGaussianAndBoxSymmetry(t *testing.T) {
	const size = 33
	const c = size / 2
	src := tb2dTestCenterDot(size)

	for _, tc := range []struct {
		name string
		opts TexBlur2DOptions
	}{
		{
			name: "gaussian",
			opts: TexBlur2DOptions{Mode: TexBlur2DModeGaussian, Radius: 2.5, RadiusSet: true},
		},
		{
			name: "box-1iter",
			opts: TexBlur2DOptions{Mode: TexBlur2DModeBox, Radius: 2.0, RadiusSet: true, Iterations: 1, IterationsSet: true},
		},
		{
			name: "box-3iter",
			opts: TexBlur2DOptions{Mode: TexBlur2DModeBox, Radius: 2.0, RadiusSet: true, Iterations: 3, IterationsSet: true},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			out, rep, err := TexBlur2D(src, tc.opts)
			if err != nil {
				t.Fatalf("TexBlur2D(%s): %v", tc.name, err)
			}
			if rep.Width != size || rep.Height != size {
				t.Fatalf("unexpected dimensions %dx%d", rep.Width, rep.Height)
			}
			if rep.MeanDelta <= 0 {
				t.Fatalf("expected MeanDelta > 0, got %v", rep.MeanDelta)
			}
			peak := out.NRGBAAt(c, c).R
			if peak == 0 || peak >= 255 {
				t.Fatalf("expected blurred peak in (0, 255), got %d", peak)
			}
			// Check 4-way symmetry around center dot.
			for d := 1; d <= 3; d++ {
				pR := out.NRGBAAt(c+d, c).R
				pL := out.NRGBAAt(c-d, c).R
				pD := out.NRGBAAt(c, c+d).R
				pU := out.NRGBAAt(c, c-d).R
				if pR != pL || pR != pD || pR != pU {
					t.Fatalf("asymmetry at offset %d: R=%d L=%d D=%d U=%d", d, pR, pL, pD, pU)
				}
			}
			if out.NRGBAAt(c+1, c).R == 0 {
				t.Fatalf("expected energy to spread to neighbors")
			}
		})
	}
}

func TestTexBlur2DMotionHorizontalSharpVertical(t *testing.T) {
	const size = 33
	const c = size / 2
	src := tb2dTestCenterDot(size)

	opts := DefaultTexBlur2DOptions()
	opts.Mode = TexBlur2DModeMotion
	opts.Radius = 10.0
	opts.Angle = 0.0
	opts.Samples = 17

	out, rep, err := TexBlur2D(src, opts)
	if err != nil {
		t.Fatalf("TexBlur2D motion: %v", err)
	}
	if rep.Mode != TexBlur2DModeMotion || rep.MeanDelta <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Horizontal neighbors within radius/2 should pick up brightness.
	if out.NRGBAAt(c+2, c).R == 0 || out.NRGBAAt(c-2, c).R == 0 {
		t.Fatalf("expected horizontal smear at dx=+-2, got R(+2)=%d R(-2)=%d",
			out.NRGBAAt(c+2, c).R, out.NRGBAAt(c-2, c).R)
	}
	// Vertical cross-section must remain completely sharp (zero bleed vertically).
	for dy := 1; dy <= 4; dy++ {
		if v := out.NRGBAAt(c, c+dy).R; v != 0 {
			t.Fatalf("expected vertical cross-section sharp at dy=+%d, got %d", dy, v)
		}
		if v := out.NRGBAAt(c, c-dy).R; v != 0 {
			t.Fatalf("expected vertical cross-section sharp at dy=-%d, got %d", dy, v)
		}
	}
}

func TestTexBlur2DZoomOutward(t *testing.T) {
	const size = 41
	const c = size / 2 // 20
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	// Place a bright 3x3 patch offset to the right of center at (c+8, c).
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			src.SetNRGBA(c+8+dx, c+dy, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	opts := DefaultTexBlur2DOptions()
	opts.Mode = TexBlur2DModeZoom
	opts.Strength = 0.4
	opts.Samples = 24
	opts.CenterX = 0.5
	opts.CenterY = 0.5

	out, rep, err := TexBlur2D(src, opts)
	if err != nil {
		t.Fatalf("TexBlur2D zoom: %v", err)
	}
	if rep.Mode != TexBlur2DModeZoom || rep.MeanDelta <= 0 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	// Pixels radially outward from the dot (e.g. c+12, c) should receive smear.
	outward := out.NRGBAAt(c+12, c).R
	// Pixels radially inward from the dot (e.g. c+4, c) should stay dark.
	inward := out.NRGBAAt(c+4, c).R
	if outward == 0 {
		t.Fatalf("expected outward radial smear at (c+12, c), got 0")
	}
	if inward != 0 {
		t.Fatalf("expected no inward smear at (c+4, c), got %d", inward)
	}
}

func TestTexBlur2DSpinTangential(t *testing.T) {
	const size = 41
	const c = size / 2 // 20
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	// Place a bright 3x3 patch at radius 12 to the right of center: (c+12, c).
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			src.SetNRGBA(c+12+dx, c+dy, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}

	// Also verify default spin angle=0 becomes 15 degrees.
	opts := DefaultTexBlur2DOptions()
	opts.Mode = TexBlur2DModeSpin
	opts.Angle = 0
	opts.Samples = 25

	out, rep, err := TexBlur2D(src, opts)
	if err != nil {
		t.Fatalf("TexBlur2D spin: %v", err)
	}
	if rep.Angle != 15.0 {
		t.Fatalf("expected default spin angle 15, got %v", rep.Angle)
	}
	if rep.MeanDelta <= 0 {
		t.Fatalf("expected MeanDelta > 0, got %v", rep.MeanDelta)
	}

	// Tangential pixels (above and below (c+12, c)) should pick up brightness symmetrically.
	above := out.NRGBAAt(c+12, c-2).R
	below := out.NRGBAAt(c+12, c+2).R
	if above == 0 || below == 0 {
		t.Fatalf("expected tangential smear above/below patch, got above=%d below=%d", above, below)
	}
	if math.Abs(float64(above)-float64(below)) > 1 {
		t.Fatalf("expected symmetric tangential smear, got above=%d below=%d", above, below)
	}
	// Radially inward and outward far from radius 12 should remain dark.
	if v := out.NRGBAAt(c+6, c).R; v != 0 {
		t.Fatalf("expected no radial inward smear at (c+6, c), got %d", v)
	}
	if v := out.NRGBAAt(c+18, c).R; v != 0 {
		t.Fatalf("expected no radial outward smear at (c+18, c), got %d", v)
	}
}

func TestTexBlur2DPremultipliedAlphaNoBlackFringe(t *testing.T) {
	const size = 24
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	// Background is transparent black (0, 0, 0, 0).
	// Draw a semi-transparent pure red square in the center.
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
		}
	}

	for _, mode := range []string{
		TexBlur2DModeGaussian,
		TexBlur2DModeBox,
		TexBlur2DModeMotion,
		TexBlur2DModeZoom,
		TexBlur2DModeSpin,
	} {
		opts := DefaultTexBlur2DOptions()
		opts.Mode = mode
		opts.Radius = 3.0
		opts.Strength = 0.25
		opts.Angle = 20.0
		opts.Samples = 16

		out, _, err := TexBlur2D(src, opts)
		if err != nil {
			t.Fatalf("mode %s: %v", mode, err)
		}
		nonZeroAlpha := 0
		for y := range size {
			for x := range size {
				px := out.NRGBAAt(x, y)
				if px.A > 0 {
					nonZeroAlpha++
					if px.R != 255 || px.G != 0 || px.B != 0 {
						t.Fatalf("mode %s at (%d,%d): black fringe detected! got RGBA(%d,%d,%d,%d), want (255,0,0,*)",
							mode, x, y, px.R, px.G, px.B, px.A)
					}
				}
			}
		}
		if nonZeroAlpha == 0 {
			t.Fatalf("mode %s: expected non-zero alpha pixels", mode)
		}
	}
}

func TestTexBlur2DWrapAcrossEdges(t *testing.T) {
	const size = 16
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			src.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: 255})
		}
	}
	// Bright vertical stripe at x = 0.
	for y := range size {
		src.SetNRGBA(0, y, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}

	optsClamp := DefaultTexBlur2DOptions()
	optsClamp.Mode = TexBlur2DModeGaussian
	optsClamp.Radius = 2.0
	optsClamp.Wrap = false
	outClamp, _, err := TexBlur2D(src, optsClamp)
	if err != nil {
		t.Fatalf("clamp blur: %v", err)
	}

	optsWrap := optsClamp
	optsWrap.Wrap = true
	outWrap, repWrap, err := TexBlur2D(src, optsWrap)
	if err != nil {
		t.Fatalf("wrap blur: %v", err)
	}
	if !repWrap.Wrap {
		t.Fatalf("expected Wrap=true in report")
	}

	// With clamp, opposite edge x=size-1 should stay dark.
	if v := outClamp.NRGBAAt(size-1, size/2).R; v != 0 {
		t.Fatalf("expected opposite edge dark with wrap=false, got %d", v)
	}
	// With wrap, stripe at x=0 must bleed onto opposite edge x=size-1.
	if v := outWrap.NRGBAAt(size-1, size/2).R; v == 0 {
		t.Fatalf("expected opposite edge bright with wrap=true, got 0")
	}
}

func TestTexBlur2DDeterminismAndFileRoundTrip(t *testing.T) {
	src := tb2dTestCenterDot(21)
	opts := DefaultTexBlur2DOptions()
	opts.Mode = TexBlur2DModeMotion
	opts.Radius = 6.0
	opts.Angle = 35.0
	opts.Samples = 12
	opts.Wrap = true

	out1, rep1, err := TexBlur2D(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	out2, rep2, err := TexBlur2D(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(out1.Pix, out2.Pix) || rep1 != rep2 {
		t.Fatalf("non-deterministic output")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	outPath := filepath.Join(dir, "out.png")
	if err := mediaexr.WritePNG(inPath, src); err != nil {
		t.Fatalf("WritePNG: %v", err)
	}

	fileRep, err := TexBlur2DFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexBlur2DFile: %v", err)
	}
	if fileRep.Input != inPath || fileRep.Output != outPath || fileRep.Width != 21 || fileRep.Height != 21 || fileRep.MeanDelta != rep1.MeanDelta {
		t.Fatalf("unexpected file report: %+v", fileRep)
	}
}

func TestTexBlur2DInvalidOptions(t *testing.T) {
	src := tb2dTestCenterDot(9)

	if _, _, err := TexBlur2D(nil, DefaultTexBlur2DOptions()); err == nil {
		t.Fatalf("expected error for nil image")
	}

	cases := []struct {
		name   string
		mutate func(*TexBlur2DOptions)
	}{
		{"bad-mode", func(o *TexBlur2DOptions) { o.Mode = "radial-nope" }},
		{"zero-radius", func(o *TexBlur2DOptions) { o.Radius = 0 }},
		{"neg-radius", func(o *TexBlur2DOptions) { o.Radius = -2 }},
		{"nan-radius", func(o *TexBlur2DOptions) { o.Radius = math.NaN() }},
		{"low-iter", func(o *TexBlur2DOptions) { o.Iterations = 0 }},
		{"high-iter", func(o *TexBlur2DOptions) { o.Iterations = 9 }},
		{"inf-angle", func(o *TexBlur2DOptions) { o.Angle = math.Inf(1) }},
		{"neg-strength", func(o *TexBlur2DOptions) { o.Strength = -0.1 }},
		{"high-strength", func(o *TexBlur2DOptions) { o.Strength = 1.5 }},
		{"zoom-zero-strength", func(o *TexBlur2DOptions) { o.Mode = TexBlur2DModeZoom; o.Strength = 0 }},
		{"low-samples", func(o *TexBlur2DOptions) { o.Samples = 1 }},
		{"high-samples", func(o *TexBlur2DOptions) { o.Samples = 200 }},
		{"nan-center-x", func(o *TexBlur2DOptions) { o.CenterX = math.NaN() }},
		{"inf-center-y", func(o *TexBlur2DOptions) { o.CenterY = math.Inf(-1) }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			opts := DefaultTexBlur2DOptions()
			tc.mutate(&opts)
			if _, _, err := TexBlur2D(src, opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}

	if _, err := TexBlur2DFile("", "out.png", DefaultTexBlur2DOptions()); err == nil {
		t.Fatalf("expected error for empty input path")
	}
	if _, err := TexBlur2DFile("in.png", "", DefaultTexBlur2DOptions()); err == nil {
		t.Fatalf("expected error for empty output path")
	}
	if _, err := TexBlur2DFile("in.png", "out.jpg", DefaultTexBlur2DOptions()); err == nil {
		t.Fatalf("expected error for non-png output")
	}
}
