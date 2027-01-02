package rendercore

import (
	"bytes"
	"image"
	"image/color"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func makeTestPatternRGBA(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.SetRGBA(x, y, color.RGBA{R: 40, G: 60, B: 80, A: 255})
		}
	}
	// Bright square in the center for bloom / sharpen / CA tests.
	for y := h/2 - 2; y <= h/2+2; y++ {
		for x := w/2 - 2; x <= w/2+2; x++ {
			img.SetRGBA(x, y, color.RGBA{R: 255, G: 255, B: 255, A: 255})
		}
	}
	return img
}

func TestCompositorInactiveIsBitExactNoOp(t *testing.T) {
	img := makeTestPatternRGBA(16, 16)
	orig := append([]byte(nil), img.Pix...)
	if (CompositorOptions{}).Active() {
		t.Fatalf("zero CompositorOptions reported Active() == true")
	}
	ApplyCompositor(img, CompositorOptions{})
	if !bytes.Equal(img.Pix, orig) {
		t.Fatalf("inactive compositor modified pixels")
	}
}

func TestCompositorBloomGlowsIntoDarkNeighbors(t *testing.T) {
	img := makeTestPatternRGBA(24, 24)
	before := img.RGBAAt(12, 8).R
	ApplyCompositor(img, CompositorOptions{
		Bloom:             0.8,
		BloomThreshold:    0.7,
		BloomThresholdSet: true,
		BloomRadius:       6,
	})
	after := img.RGBAAt(12, 8).R
	if after <= before {
		t.Fatalf("expected bloom to brighten neighbor of bright square: before=%d after=%d", before, after)
	}
}

// TestBloomIsTheSameOnEveryProcessorCount holds the blurred rows to the same bits however they are shared out, with fewer rows than processors too.
func TestBloomIsTheSameOnEveryProcessorCount(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(0))
	for _, size := range []image.Point{{37, 29}, {24, 5}} {
		bloom := func(procs int) [][3]float64 {
			runtime.GOMAXPROCS(procs)
			buf := make([][3]float64, size.X*size.Y)
			for i := range buf {
				buf[i] = [3]float64{float64(i*7%97) / 96, float64(i*31%89) / 88, float64(i*13%101) / 100}
			}
			applyBloom(buf, size.X, size.Y, 0.6, 0.5, 4)
			return buf
		}
		one := bloom(1)
		for _, procs := range []int{2, 3, 7} {
			if !slices.Equal(bloom(procs), one) {
				t.Errorf("%v: the bloom of %d processors differs from that of one", size, procs)
			}
		}
	}
}

func TestCompositorVignetteDarkensCorners(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			img.SetRGBA(x, y, color.RGBA{R: 200, G: 200, B: 200, A: 255})
		}
	}
	ApplyCompositor(img, CompositorOptions{Vignette: 0.6})
	center := img.RGBAAt(12, 12).R
	corner := img.RGBAAt(0, 0).R
	if center != 200 {
		t.Fatalf("vignette altered center pixel: got %d, want 200", center)
	}
	if corner >= 100 {
		t.Fatalf("vignette did not darken corner enough: got %d", corner)
	}
}

func TestCompositorColorBalanceAndSaturation(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 2, 1))
	img.SetRGBA(0, 0, color.RGBA{R: 0, G: 0, B: 0, A: 255})
	img.SetRGBA(1, 0, color.RGBA{R: 200, G: 100, B: 50, A: 255})

	// Lift raises black shadows; Gain scales highlights.
	cp1 := image.NewRGBA(img.Bounds())
	copy(cp1.Pix, img.Pix)
	ApplyCompositor(cp1, CompositorOptions{
		Lift:    [3]float64{1.2, 1.0, 1.0},
		LiftSet: true,
		Gain:    [3]float64{1.0, 1.0, 1.0},
		GainSet: true,
	})
	if cp1.RGBAAt(0, 0).R == 0 || cp1.RGBAAt(0, 0).G != 0 {
		t.Fatalf("lift=(1.2,1,1) on black = %v, want R>0 G==0", cp1.RGBAAt(0, 0))
	}

	// Saturation 0 turns colored pixel into neutral grayscale.
	cp2 := image.NewRGBA(img.Bounds())
	copy(cp2.Pix, img.Pix)
	ApplyCompositor(cp2, CompositorOptions{Saturation: 0, SaturationSet: true})
	c := cp2.RGBAAt(1, 0)
	if c.R != c.G || c.G != c.B {
		t.Fatalf("saturation=0 produced non-grey pixel: %v", c)
	}
}

func TestCompositorSharpenEnhancesEdgeContrast(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 9, 9))
	for y := range 9 {
		for x := range 9 {
			v := uint8(80)
			if x >= 4 {
				v = 180
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	ApplyCompositor(img, CompositorOptions{Sharpen: 0.8})
	leftEdge := img.RGBAAt(3, 4).R
	rightEdge := img.RGBAAt(4, 4).R
	if !(leftEdge < 80 && rightEdge > 180) {
		t.Fatalf("sharpen did not enhance edge contrast: left=%d right=%d", leftEdge, rightEdge)
	}
}

func TestCompositorChromaticAberrationSplitsRBAtEdge(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 24, 24))
	for y := range 24 {
		for x := range 24 {
			v := uint8(0)
			if x == 20 {
				v = 255
			}
			img.SetRGBA(x, y, color.RGBA{R: v, G: v, B: v, A: 255})
		}
	}
	ApplyCompositor(img, CompositorOptions{ChromaticAberration: 2.0})
	// Just left of the bright vertical bar, R (sampled outward toward x=20) should exceed B (sampled inward).
	c := img.RGBAAt(19, 12)
	if c.R <= c.B {
		t.Fatalf("expected chromatic aberration R > B at (19,12), got %v", c)
	}
}

func TestCompositorDeterminismAndRGBA64(t *testing.T) {
	lut, err := ParseCubeLUT(strings.NewReader(buildIdentityCube(3)))
	if err != nil {
		t.Fatalf("ParseCubeLUT: %v", err)
	}
	opts := CompositorOptions{
		Look:                LookPunchy,
		Bloom:               0.4,
		Vignette:            0.3,
		Sharpen:             0.25,
		ChromaticAberration: 1.0,
		LUT:                 lut,
	}
	a := makeTestPatternRGBA(16, 16)
	b := makeTestPatternRGBA(16, 16)
	ApplyCompositor(a, opts)
	ApplyCompositor(b, opts)
	if !bytes.Equal(a.Pix, b.Pix) {
		t.Fatalf("compositor output is not deterministic")
	}

	// Verify RGBA64 path runs cleanly without panicking and alters pixels.
	im16 := image.NewRGBA64(image.Rect(0, 0, 8, 8))
	for y := range 8 {
		for x := range 8 {
			im16.SetRGBA64(x, y, color.RGBA64{R: 32768, G: 20000, B: 10000, A: 65535})
		}
	}
	orig16 := append([]byte(nil), im16.Pix...)
	ApplyCompositor(im16, CompositorOptions{Look: LookPunchy, Vignette: 0.5})
	if bytes.Equal(im16.Pix, orig16) {
		t.Fatalf("expected RGBA64 compositor to update pixels")
	}
}
