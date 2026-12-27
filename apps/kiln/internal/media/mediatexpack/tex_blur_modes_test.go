package mediatexpack

import (
	"image"
	"image/color"
	"math"
	"strings"
	"testing"
)

func tblrTestFill(size int, c color.NRGBA) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			img.SetNRGBA(x, y, c)
		}
	}
	return img
}

func tblrTestPatch(img *image.NRGBA, cx, cy int, c color.NRGBA) {
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			img.SetNRGBA(cx+dx, cy+dy, c)
		}
	}
}

func tblrTestBlur(t *testing.T, src image.Image, opts TexBlurOptions) (*image.NRGBA, TexBlurReport) {
	t.Helper()
	out, rep, err := BlurTextureImage(src, opts)
	if err != nil {
		t.Fatalf("BlurTextureImage(%+v): %v", opts, err)
	}
	return out, rep
}

func TestTexBlurZoomSmearsOutward(t *testing.T) {
	const size, c = 41, 20
	src := tblrTestFill(size, color.NRGBA{A: 255})
	tblrTestPatch(src, c+8, c, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurZoom
	opts.Strength, opts.StrengthSet = 0.4, true
	opts.Samples = 24
	out, rep := tblrTestBlur(t, src, opts)
	if rep.Samples != 24 || rep.Strength != 0.4 || len(rep.Center) != 2 || rep.Center[0] != 0.5 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if out.NRGBAAt(c+12, c).R == 0 {
		t.Fatal("expected an outward smear at (c+12, c)")
	}
	if v := out.NRGBAAt(c+4, c).R; v != 0 {
		t.Fatalf("expected no inward smear at (c+4, c), got %d", v)
	}
}

func TestTexBlurSpinSmearsAlongTheArc(t *testing.T) {
	const size, c = 41, 20
	src := tblrTestFill(size, color.NRGBA{A: 255})
	tblrTestPatch(src, c+12, c, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurSpin
	opts.Samples = 25
	// An angle of 0 spins 15 degrees.
	out, rep := tblrTestBlur(t, src, opts)
	if rep.Samples != 25 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	above, below := out.NRGBAAt(c+12, c-2).R, out.NRGBAAt(c+12, c+2).R
	if above == 0 || below == 0 || math.Abs(float64(above)-float64(below)) > 1 {
		t.Fatalf("expected a symmetric tangential smear, got above=%d below=%d", above, below)
	}
	if v := out.NRGBAAt(c+6, c).R; v != 0 {
		t.Fatalf("expected no radial smear at (c+6, c), got %d", v)
	}
	if v := out.NRGBAAt(c+18, c).R; v != 0 {
		t.Fatalf("expected no radial smear at (c+18, c), got %d", v)
	}

	opts.AngleDeg = 15
	explicit, _ := tblrTestBlur(t, src, opts)
	for i := range out.Pix {
		if out.Pix[i] != explicit.Pix[i] {
			t.Fatal("spin with -angle 0 differs from -angle 15")
		}
	}
}

func TestTexBlurPremultiplyLeavesNoBlackFringe(t *testing.T) {
	const size = 24
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 255, A: 128})
		}
	}
	for _, mode := range []TexBlurMode{TexBlurGaussian, TexBlurBox, TexBlurBilateral, TexBlurDirectional, TexBlurZoom, TexBlurSpin} {
		opts := DefaultTexBlurOptions()
		opts.Mode = mode
		opts.Radius = 3
		opts.AngleDeg = 20
		opts.Strength, opts.StrengthSet = 0.25, true
		opts.Premultiply = true
		opts.PreserveAlpha = false
		out, rep := tblrTestBlur(t, src, opts)
		if !rep.Premultiplied {
			t.Fatalf("%s: report does not say premultiplied", mode)
		}
		spread := 0
		for y := range size {
			for x := range size {
				px := out.NRGBAAt(x, y)
				if px.A == 0 {
					continue
				}
				if px.R != 255 || px.G != 0 || px.B != 0 {
					t.Fatalf("%s at (%d,%d): fringe colour %+v, want pure red", mode, x, y, px)
				}
				if x < 8 || x >= 16 || y < 8 || y >= 16 {
					spread++
				}
			}
		}
		if spread == 0 && mode != TexBlurBilateral {
			t.Fatalf("%s: alpha did not spread beyond the square", mode)
		}
	}

	// Without -premultiply, straight-alpha blurring pulls the transparent black into the square's rim.
	opts := DefaultTexBlurOptions()
	opts.Radius = 3
	out, _ := tblrTestBlur(t, src, opts)
	if out.NRGBAAt(8, 12).R == 255 {
		t.Fatal("expected straight-alpha blurring to darken the rim")
	}
	// With the alpha preserved, -premultiply keeps the rim's colour.
	opts.Premultiply = true
	out, _ = tblrTestBlur(t, src, opts)
	if px := out.NRGBAAt(8, 12); px.R != 255 || px.A != 128 {
		t.Fatalf("expected the rim red with its alpha kept, got %+v", px)
	}
}

func TestTexBlurDirectionalSamples(t *testing.T) {
	const size, c = 33, 16
	src := tblrTestFill(size, color.NRGBA{A: 255})
	src.SetNRGBA(c, c, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurDirectional
	opts.Radius = 4
	opts.Samples = 9
	out, rep := tblrTestBlur(t, src, opts)
	if rep.Samples != 9 {
		t.Fatalf("expected samples in the report, got %+v", rep)
	}
	// Nine taps one pixel apart over [-4, 4] spread the dot evenly along the row.
	for dx := -4; dx <= 4; dx++ {
		if v := out.NRGBAAt(c+dx, c).R; v != 28 {
			t.Fatalf("at dx=%d got %d, want 255/9", dx, v)
		}
	}
	if v := out.NRGBAAt(c, c+1).R; v != 0 {
		t.Fatalf("expected no vertical smear, got %d", v)
	}

	opts.Samples = 0
	_, rep = tblrTestBlur(t, src, opts)
	if rep.Samples != 0 {
		t.Fatalf("default directional taps should leave samples out of the report, got %d", rep.Samples)
	}
}

func tblrTestGrain() *image.NRGBA {
	const size = 32
	src := image.NewNRGBA(image.Rect(0, 0, size, size))
	for y := range size {
		for x := range size {
			base := 80
			if x >= size/2 {
				base = 200
			}
			v := uint8(base + ((x*7+y*13)%21 - 10))
			src.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	return src
}

func tblrTestColumnVariance(img *image.NRGBA, x0, x1 int) float64 {
	var sum, sum2, n float64
	for y := range img.Bounds().Dy() {
		for x := x0; x < x1; x++ {
			v := float64(img.NRGBAAt(x, y).R)
			sum += v
			sum2 += v * v
			n++
		}
	}
	m := sum / n
	return sum2/n - m*m
}

func TestTexBlurBilateralSigmaSpaceAndIterations(t *testing.T) {
	src := tblrTestGrain()
	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurBilateral
	opts.Radius = 2
	opts.SigmaSpace = 2
	opts.SigmaColor = 0.1
	one, rep1 := tblrTestBlur(t, src, opts)
	if rep1.SigmaSpace != 2 || rep1.Iterations != 0 {
		t.Fatalf("unexpected report: %+v", rep1)
	}
	opts.Iterations = 4
	four, rep4 := tblrTestBlur(t, src, opts)
	if rep4.Iterations != 4 {
		t.Fatalf("expected 4 iterations in the report, got %+v", rep4)
	}
	before, after1, after4 := tblrTestColumnVariance(src, 2, 14), tblrTestColumnVariance(one, 2, 14), tblrTestColumnVariance(four, 2, 14)
	if after1 >= before || after4 >= after1 {
		t.Fatalf("expected each pass to smooth the grain further: before %.2f, 1 pass %.2f, 4 passes %.2f", before, after1, after4)
	}
	if left, right := four.NRGBAAt(15, 16).R, four.NRGBAAt(16, 16).R; int(right)-int(left) < 90 {
		t.Fatalf("expected the edge kept sharp after 4 passes: %d -> %d", left, right)
	}

	// A wider spatial sigma inside the same window smooths more than the default sigma of -radius over twice the window.
	opts.Iterations = 1
	opts.Radius = 1
	opts.SigmaSpace = 0
	narrow, _ := tblrTestBlur(t, src, opts)
	opts.SigmaSpace = 8
	wide, _ := tblrTestBlur(t, src, opts)
	if a, b := tblrTestColumnVariance(narrow, 2, 14), tblrTestColumnVariance(wide, 2, 14); a == b {
		t.Fatalf("-sigma-space had no effect: %.4f", a)
	}
}

func TestTexBlurIterationsRepeatTheBox(t *testing.T) {
	const size, c = 21, 10
	src := tblrTestFill(size, color.NRGBA{A: 255})
	src.SetNRGBA(c, c, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurBox
	opts.Radius = 1
	once, _ := tblrTestBlur(t, src, opts)
	opts.Iterations = 2
	twice, _ := tblrTestBlur(t, src, opts)
	if once.NRGBAAt(c+2, c).R != 0 || twice.NRGBAAt(c+2, c).R == 0 {
		t.Fatalf("expected a second box pass to reach 2 pixels: once %d, twice %d", once.NRGBAAt(c+2, c).R, twice.NRGBAAt(c+2, c).R)
	}
}

func TestTexBlurHighPassLumaOnly(t *testing.T) {
	src := tblrTestFill(32, color.NRGBA{R: 100, G: 60, B: 40, A: 210})
	for y := 12; y < 20; y++ {
		for x := 12; x < 20; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 220, G: 132, B: 88, A: 210})
		}
	}
	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurHighPass
	opts.Radius = 1.5
	opts.Amount = 1.5
	opts.LumaOnly = true
	out, rep := tblrTestBlur(t, src, opts)
	if rep.Mode != "highpass" || !rep.LumaOnly {
		t.Fatalf("unexpected report: %+v", rep)
	}
	bg, inner, outer := out.NRGBAAt(2, 2), out.NRGBAAt(12, 16), out.NRGBAAt(11, 16)
	if bg.R != 128 || bg.G != 128 || bg.B != 128 || bg.A != 210 {
		t.Fatalf("expected a neutral 128 background, got %+v", bg)
	}
	if inner.R != inner.G || inner.G != inner.B || inner.R <= 140 {
		t.Fatalf("expected a bright grey inner edge, got %+v", inner)
	}
	if outer.R != outer.G || outer.G != outer.B || outer.R >= 116 {
		t.Fatalf("expected a dark grey outer rim, got %+v", outer)
	}

	// Per channel, the detail layer keeps colour: red moves further from 128 than blue at the inner edge.
	opts.LumaOnly = false
	out, _ = tblrTestBlur(t, src, opts)
	if px := out.NRGBAAt(12, 16); px.R <= px.B || px.B <= 128 {
		t.Fatalf("expected a coloured detail layer, got %+v", px)
	}
}

func TestTexBlurLumaOnlyKeepsChroma(t *testing.T) {
	src := tblrTestFill(24, color.NRGBA{R: 100, A: 255})
	for y := 8; y < 16; y++ {
		for x := 8; x < 16; x++ {
			src.SetNRGBA(x, y, color.NRGBA{R: 180, A: 255})
		}
	}
	src.SetNRGBA(2, 2, color.NRGBA{A: 255})
	for _, mode := range []TexBlurMode{TexBlurUnsharp, TexBlurLaplacian} {
		opts := DefaultTexBlurOptions()
		opts.Mode = mode
		opts.Amount = 1.5
		opts.LumaOnly = true
		out, _ := tblrTestBlur(t, src, opts)
		if edge := out.NRGBAAt(8, 12); edge.R <= 180 || edge.G != 0 || edge.B != 0 {
			t.Fatalf("%s: expected the red edge sharpened with G=B=0, got %+v", mode, edge)
		}
	}
}

func TestTexBlurLaplacianSharpensAndKeepsAlpha(t *testing.T) {
	src := tblrTestFill(16, color.NRGBA{R: 100, G: 100, B: 100, A: 255})
	src.SetNRGBA(8, 8, color.NRGBA{R: 140, G: 140, B: 140, A: 255})
	src.SetNRGBA(0, 0, color.NRGBA{R: 100, G: 100, B: 100, A: 90})
	opts := DefaultTexBlurOptions()
	opts.Mode = TexBlurLaplacian
	opts.Radius = 10 // ignored: the Laplacian reads the 8 neighbours only.
	out, _ := tblrTestBlur(t, src, opts)
	// The dot gains its difference from the neighbours' mean, 40, and each neighbour loses an eighth of it.
	if v := out.NRGBAAt(8, 8).R; v != 180 {
		t.Fatalf("dot = %d, want 180", v)
	}
	if v := out.NRGBAAt(9, 8).R; v != 95 {
		t.Fatalf("neighbour = %d, want 95", v)
	}
	if v := out.NRGBAAt(11, 8).R; v != 100 {
		t.Fatalf("flat pixel = %d, want 100", v)
	}
	if a := out.NRGBAAt(0, 0).A; a != 90 {
		t.Fatalf("alpha = %d, want 90 kept", a)
	}
}

func TestTexBlurRejectsOptionsOfOtherModes(t *testing.T) {
	cases := []struct {
		opts TexBlurOptions
		want string
	}{
		{TexBlurOptions{Mode: TexBlurGaussian, SigmaSpace: 2}, "sigma-space"},
		{TexBlurOptions{Mode: TexBlurBilateral, SigmaSpace: 100}, "sigma-space"},
		{TexBlurOptions{Mode: TexBlurUnsharp, Iterations: 2}, "iterations"},
		{TexBlurOptions{Mode: TexBlurBox, Iterations: 9}, "iterations"},
		{TexBlurOptions{Mode: TexBlurGaussian, Samples: 8}, "samples"},
		{TexBlurOptions{Mode: TexBlurZoom, Samples: 1}, "samples"},
		{TexBlurOptions{Mode: TexBlurZoom, Strength: 0, StrengthSet: true}, "strength"},
		{TexBlurOptions{Mode: TexBlurSpin, CenterX: math.NaN(), CenterSet: true}, "center"},
		{TexBlurOptions{Mode: TexBlurHighPass, Premultiply: true}, "premultiply"},
		{TexBlurOptions{Mode: TexBlurBox, LumaOnly: true}, "luma-only"},
		{TexBlurOptions{Mode: TexBlurNormal, LumaOnly: true}, "luma-only"},
		{TexBlurOptions{Mode: TexBlurNormal, Grayscale: true}, "grayscale"},
		{TexBlurOptions{Mode: TexBlurUnsharp, Amount: 101, AmountSet: true}, "amount"},
	}
	for _, tc := range cases {
		err := CheckTexBlurOptions(tc.opts)
		if err == nil || !strings.Contains(err.Error(), tc.want) || strings.HasPrefix(err.Error(), "media:") {
			t.Errorf("CheckTexBlurOptions(%+v) = %v, want an error naming %s", tc.opts, err, tc.want)
		}
	}
	if err := CheckTexBlurOptions(TexBlurOptions{Mode: TexBlurUnsharp, Amount: 20, AmountSet: true}); err != nil {
		t.Errorf("amount 20: %v", err)
	}
}

// TestTexBlurNormalKeepsTheFineBumps blurs a normal map whose left and right halves lean apart: the lean goes, a bump of one pixel stays and the alpha is the input's.
func TestTexBlurNormalKeepsTheFineBumps(t *testing.T) {
	lean := tblrTestFill(32, color.NRGBA{R: 190, G: 160, B: 220, A: 90})
	opts := DefaultTexBlurOptions()
	opts.Mode, opts.Radius, opts.Tile, opts.PreserveAlpha = TexBlurNormal, 3, true, false
	out, _ := tblrTestBlur(t, lean, opts)
	if px := out.NRGBAAt(16, 16); px != (color.NRGBA{R: 128, G: 128, B: 255, A: 90}) {
		t.Fatalf("an even lean became %+v, want flat", px)
	}
	for y := range 32 {
		for x := range 32 {
			c := color.NRGBA{R: 150, G: 160, B: 220, A: 255}
			if (x+y)%2 == 0 {
				c.R = 210
			}
			lean.SetNRGBA(x, y, c)
		}
	}
	out, _ = tblrTestBlur(t, lean, opts)
	a, b := out.NRGBAAt(10, 10), out.NRGBAAt(11, 10)
	if int(a.R)-int(b.R) < 40 || max(a.G, 128)-min(a.G, 128) > 8 || (int(a.R)+int(b.R))/2 < 122 || (int(a.R)+int(b.R))/2 > 134 {
		t.Fatalf("the bumps became %+v and %+v, want them kept about 128", a, b)
	}
}

// TestTexBlurGrayscale writes every mode's colour as grey, a high-pass layer about the same neutral 128.
func TestTexBlurGrayscale(t *testing.T) {
	src := tblrTestFill(24, color.NRGBA{R: 210, G: 95, B: 40, A: 200})
	src.SetNRGBA(12, 12, color.NRGBA{R: 20, G: 220, B: 90, A: 200})
	for _, mode := range []TexBlurMode{TexBlurGaussian, TexBlurUnsharp, TexBlurHighPass} {
		opts := DefaultTexBlurOptions()
		opts.Mode, opts.Grayscale = mode, true
		out, rep := tblrTestBlur(t, src, opts)
		if !rep.Grayscale {
			t.Fatalf("%s report: %+v", mode, rep)
		}
		for _, p := range [][2]int{{0, 0}, {12, 12}, {13, 12}} {
			if px := out.NRGBAAt(p[0], p[1]); px.R != px.G || px.G != px.B || px.A != 200 {
				t.Errorf("%s at %v is %+v, want grey", mode, p, px)
			}
		}
		if px := out.NRGBAAt(0, 0); mode == TexBlurHighPass && px.R != 128 {
			t.Errorf("flat high-pass area is %+v, want 128", px)
		}
	}
}
