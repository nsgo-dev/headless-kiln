package mediatexheight2normal

import (
	"bytes"
	"image"
	"image/color"
	"math"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

func th2nSolidImage(w, h int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func th2nLinearXRamp(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			v := uint8(math.Round(float64(x) / float64(max(1, w-1)) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func th2nLinearXYRamp(w, h int) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			vx := float64(x) / float64(max(1, w-1))
			vy := float64(y) / float64(max(1, h-1))
			v := uint8(math.Round((0.5*vx + 0.5*vy) * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return img
}

func TestTexHeight2NormalFlat(t *testing.T) {
	src := th2nSolidImage(16, 16, color.NRGBA{R: 120, G: 120, B: 120, A: 255})
	out, rep, err := TexHeight2Normal(src, TexHeight2NormalOptions{})
	if err != nil {
		t.Fatalf("TexHeight2Normal flat: %v", err)
	}
	if rep.Width != 16 || rep.Height != 16 || rep.Filter != TexHeight2NormalFilterSobel ||
		rep.Channel != TexHeight2NormalChannelLuma || rep.Strength != 2.0 || rep.FlipY || !rep.Wrap {
		t.Fatalf("unexpected report defaults: %+v", rep)
	}
	if rep.AvgZ != 1.0 {
		t.Fatalf("expected AvgZ == 1.0 on flat heightmap, got %v", rep.AvgZ)
	}
	if rep.MaxSlope != 0 {
		t.Fatalf("expected MaxSlope == 0 on flat heightmap, got %v", rep.MaxSlope)
	}
	for y := range 16 {
		for x := range 16 {
			c := out.NRGBAAt(x, y)
			if math.Abs(float64(c.R)-128) > 1 || math.Abs(float64(c.G)-128) > 1 || c.B != 255 || c.A != 255 {
				t.Fatalf("pixel (%d,%d) = %v, want ~(128,128,255,255)", x, y, c)
			}
		}
	}
}

func TestTexHeight2NormalRampFlipYAndInvert(t *testing.T) {
	rampX := th2nLinearXRamp(32, 32)
	opts := DefaultTexHeight2NormalOptions()
	opts.Wrap = false
	opts.Strength = 8.0

	out, rep, err := TexHeight2Normal(rampX, opts)
	if err != nil {
		t.Fatalf("TexHeight2Normal rampX: %v", err)
	}
	if rep.AvgZ >= 1.0 || rep.AvgZ <= 0.0 || rep.MaxSlope <= 0 {
		t.Fatalf("unexpected rampX stats: %+v", rep)
	}
	mid := out.NRGBAAt(16, 16)
	if mid.R >= 128 {
		t.Fatalf("rising +X ramp should bias normal toward -X (R < 128), got R=%d", mid.R)
	}
	if math.Abs(float64(mid.G)-128) > 1 {
		t.Fatalf("pure X ramp should have neutral G (~128), got G=%d", mid.G)
	}

	// Diagonal XY ramp to test FlipY and Invert on both axes.
	rampXY := th2nLinearXYRamp(32, 32)
	outGL, _, err := TexHeight2Normal(rampXY, opts)
	if err != nil {
		t.Fatalf("TexHeight2Normal rampXY GL: %v", err)
	}
	midGL := outGL.NRGBAAt(16, 16)
	if midGL.R >= 128 || midGL.G <= 128 {
		t.Fatalf("OpenGL rising XY ramp expected R < 128 and G > 128, got %v", midGL)
	}

	optsDX := opts
	optsDX.FlipY = true
	outDX, repDX, err := TexHeight2Normal(rampXY, optsDX)
	if err != nil {
		t.Fatalf("TexHeight2Normal rampXY DX: %v", err)
	}
	if !repDX.FlipY {
		t.Fatalf("expected report FlipY=true")
	}
	midDX := outDX.NRGBAAt(16, 16)
	if midDX.R != midGL.R {
		t.Fatalf("FlipY should preserve R channel: GL=%d DX=%d", midGL.R, midDX.R)
	}
	if midDX.G >= 128 {
		t.Fatalf("FlipY should flip G below 128, got G=%d (GL was %d)", midDX.G, midGL.G)
	}
	// Check symmetry around 127.5 (sum of GL.G and DX.G should be 255 +- 1).
	if sumG := int(midGL.G) + int(midDX.G); sumG < 254 || sumG > 256 {
		t.Fatalf("FlipY G not symmetric around 128: GL=%d DX=%d sum=%d", midGL.G, midDX.G, sumG)
	}

	optsInv := opts
	optsInv.Invert = true
	outInv, _, err := TexHeight2Normal(rampXY, optsInv)
	if err != nil {
		t.Fatalf("TexHeight2Normal rampXY invert: %v", err)
	}
	midInv := outInv.NRGBAAt(16, 16)
	if midInv.R <= 128 || midInv.G >= 128 {
		t.Fatalf("Invert should flip both X and Y gradients (R > 128, G < 128), got %v", midInv)
	}
}

func TestTexHeight2NormalAllFilters(t *testing.T) {
	ramp := th2nLinearXYRamp(24, 24)
	filters := []string{
		TexHeight2NormalFilterSobel,
		TexHeight2NormalFilterScharr,
		TexHeight2NormalFilterPrewitt,
		TexHeight2NormalFilterCentral,
	}

	var ref color.NRGBA
	for i, f := range filters {
		opts := DefaultTexHeight2NormalOptions()
		opts.Filter = f
		opts.Wrap = false
		opts.Strength = 10.0

		out, rep, err := TexHeight2Normal(ramp, opts)
		if err != nil {
			t.Fatalf("filter %s: %v", f, err)
		}
		if rep.Filter != f {
			t.Fatalf("filter %s: report filter=%q", f, rep.Filter)
		}
		c := out.NRGBAAt(12, 12)
		if c.R >= 128 || c.G <= 128 || c.B <= 128 || c.A != 255 {
			t.Fatalf("filter %s: unexpected interior normal %v", f, c)
		}
		if i == 0 {
			ref = c
		} else {
			// On a linear ramp, all normalized filters should match within 1 LSB.
			if math.Abs(float64(c.R)-float64(ref.R)) > 1 ||
				math.Abs(float64(c.G)-float64(ref.G)) > 1 ||
				math.Abs(float64(c.B)-float64(ref.B)) > 1 {
				t.Fatalf("filter %s interior normal %v differs from sobel %v", f, c, ref)
			}
		}
	}
}

func TestTexHeight2NormalWrapVsClamp(t *testing.T) {
	ramp := th2nLinearXRamp(16, 16)

	optsWrap := DefaultTexHeight2NormalOptions()
	optsWrap.Wrap = true
	optsWrap.Strength = 8.0
	outWrap, repWrap, err := TexHeight2Normal(ramp, optsWrap)
	if err != nil {
		t.Fatalf("wrap: %v", err)
	}
	if !repWrap.Wrap {
		t.Fatal("expected repWrap.Wrap=true")
	}

	optsClamp := DefaultTexHeight2NormalOptions()
	optsClamp.Wrap = false
	optsClamp.Strength = 8.0
	outClamp, repClamp, err := TexHeight2Normal(ramp, optsClamp)
	if err != nil {
		t.Fatalf("clamp: %v", err)
	}
	if repClamp.Wrap {
		t.Fatal("expected repClamp.Wrap=false")
	}

	// At x=0, wrapping sees the jump from 255 (at x=15) to 0 (at x=0) -> strong positive R (> 128),
	// whereas clamping sees 0..17 -> negative R (< 128).
	wrapBorder := outWrap.NRGBAAt(0, 8)
	clampBorder := outClamp.NRGBAAt(0, 8)
	if wrapBorder.R <= 128 || clampBorder.R >= 128 {
		t.Fatalf("expected wrap border R > 128 and clamp border R < 128, got wrap=%d clamp=%d",
			wrapBorder.R, clampBorder.R)
	}
}

func TestTexHeight2NormalBlur(t *testing.T) {
	// Step edge heightmap.
	step := image.NewNRGBA(image.Rect(0, 0, 32, 32))
	for y := range 32 {
		for x := range 32 {
			v := uint8(0)
			if x >= 16 {
				v = 255
			}
			step.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}

	optsSharp := DefaultTexHeight2NormalOptions()
	optsSharp.Wrap = false
	optsSharp.Strength = 4.0
	_, repSharp, err := TexHeight2Normal(step, optsSharp)
	if err != nil {
		t.Fatalf("sharp: %v", err)
	}

	optsBlur := optsSharp
	optsBlur.Blur = 2.0
	_, repBlur, err := TexHeight2Normal(step, optsBlur)
	if err != nil {
		t.Fatalf("blur: %v", err)
	}
	if repBlur.MaxSlope >= repSharp.MaxSlope {
		t.Fatalf("expected Gaussian pre-blur to reduce peak slope: sharp=%v blur=%v",
			repSharp.MaxSlope, repBlur.MaxSlope)
	}
}

func TestTexHeight2NormalChannels(t *testing.T) {
	// Put a ramp only in the Green channel; R, B, A are constant.
	img := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			g := uint8(math.Round(float64(x) / 15.0 * 255.0))
			img.SetNRGBA(x, y, color.NRGBA{R: 100, G: g, B: 50, A: 200})
		}
	}

	for _, tc := range []struct {
		ch       string
		wantFlat bool
	}{
		{TexHeight2NormalChannelR, true},
		{TexHeight2NormalChannelG, false},
		{TexHeight2NormalChannelB, true},
		{TexHeight2NormalChannelA, true},
		{TexHeight2NormalChannelLuma, false},
	} {
		opts := DefaultTexHeight2NormalOptions()
		opts.Channel = tc.ch
		opts.Wrap = false
		_, rep, err := TexHeight2Normal(img, opts)
		if err != nil {
			t.Fatalf("channel %s: %v", tc.ch, err)
		}
		if tc.wantFlat && rep.MaxSlope != 0 {
			t.Fatalf("channel %s expected flat (MaxSlope=0), got %v", tc.ch, rep.MaxSlope)
		}
		if !tc.wantFlat && rep.MaxSlope <= 0 {
			t.Fatalf("channel %s expected non-flat (MaxSlope>0), got %v", tc.ch, rep.MaxSlope)
		}
	}
}

func TestTexHeight2NormalDeterminism(t *testing.T) {
	src := th2nLinearXYRamp(32, 32)
	opts := DefaultTexHeight2NormalOptions()
	opts.Filter = TexHeight2NormalFilterScharr
	opts.Blur = 1.25
	opts.Strength = 3.5

	a, repA, err := TexHeight2Normal(src, opts)
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	b, repB, err := TexHeight2Normal(src, opts)
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !bytes.Equal(a.Pix, b.Pix) || repA != repB {
		t.Fatalf("non-deterministic output: repA=%+v repB=%+v", repA, repB)
	}
}

func TestTexHeight2NormalErrors(t *testing.T) {
	valid := th2nSolidImage(8, 8, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	if _, _, err := TexHeight2Normal(nil, DefaultTexHeight2NormalOptions()); err == nil {
		t.Fatal("expected error for nil image")
	}
	if _, _, err := TexHeight2Normal(image.NewNRGBA(image.Rect(0, 0, 0, 0)), DefaultTexHeight2NormalOptions()); err == nil {
		t.Fatal("expected error for empty image")
	}

	badOpts := []TexHeight2NormalOptions{
		{Filter: "laplacian", Strength: 2.0, StrengthSet: true},
		{Channel: "alpha", Strength: 2.0, StrengthSet: true},
		{Strength: 0, StrengthSet: true},
		{Strength: -1.0, StrengthSet: true},
		{Strength: math.NaN(), StrengthSet: true},
		{Strength: math.Inf(1), StrengthSet: true},
		{Blur: -0.5},
		{Blur: math.NaN()},
		{Blur: math.Inf(1)},
	}
	for i, opts := range badOpts {
		if _, _, err := TexHeight2Normal(valid, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error", i, opts)
		}
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.png")
	if err := mediaexr.WritePNG(inPath, valid); err != nil {
		t.Fatalf("write input: %v", err)
	}
	if _, err := TexHeight2NormalFile("", filepath.Join(dir, "out.png"), DefaultTexHeight2NormalOptions()); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := TexHeight2NormalFile(inPath, "", DefaultTexHeight2NormalOptions()); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := TexHeight2NormalFile(inPath, filepath.Join(dir, "out.jpg"), DefaultTexHeight2NormalOptions()); err == nil {
		t.Fatal("expected error for non-.png output path")
	}
}

func TestTexHeight2NormalFile(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "height.png")
	outPath := filepath.Join(dir, "normal.png")
	if err := mediaexr.WritePNG(inPath, th2nLinearXYRamp(16, 16)); err != nil {
		t.Fatalf("write heightmap: %v", err)
	}

	opts := DefaultTexHeight2NormalOptions()
	opts.Filter = TexHeight2NormalFilterPrewitt
	opts.Wrap = false
	rep, err := TexHeight2NormalFile(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("TexHeight2NormalFile: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.Width != 16 || rep.Height != 16 || rep.Filter != TexHeight2NormalFilterPrewitt {
		t.Fatalf("unexpected file report: %+v", rep)
	}
}
