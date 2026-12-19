package sceneassembly

import (
	"image/color"
	"math"
	"testing"
)

// The collar's texture is the outside's colour below the edge and the collar's above it, the stripes in trim at their distances from the edge.
func TestCollarTextureStripes(t *testing.T) {
	outside, collar, trim := color.NRGBA{R: 240, G: 240, B: 245, A: 255}, color.NRGBA{R: 120, G: 200, B: 220, A: 255}, color.NRGBA{R: 255, G: 255, B: 255, A: 255}
	img := CollarTexture(outside, collar, trim, CollarStripesDefault)
	w := img.Bounds().Dx()
	at := func(d float64) color.NRGBA {
		return img.At(int(float64(CollarU(d))*float64(w)), 0).(color.NRGBA)
	}
	for _, c := range []struct {
		d    float64
		want color.NRGBA
	}{{-0.008, outside}, {0.004, collar}, {0.013, trim}, {0.019, collar}, {0.025, trim}, {0.045, collar}} {
		if got := at(c.d); got != c.want {
			t.Errorf("%.3f m from the edge: %v, want %v", c.d, got, c.want)
		}
	}
	if u := CollarU(1); u >= 1 {
		t.Errorf("U %v far past the band wraps", u)
	}
}

func TestDistanceTransform(t *testing.T) {
	const w, h = 7, 5
	seed := make([]bool, w*h)
	seed[2*w+1] = true
	d := DistanceTransform(seed, w, h)
	for y := range h {
		for x := range w {
			want := math.Hypot(float64(x-1), float64(y-2))
			if math.Abs(d[y*w+x]-want) > 1e-9 {
				t.Fatalf("(%d,%d): %v, want %v", x, y, d[y*w+x], want)
			}
		}
	}
	if d := DistanceTransform(make([]bool, 4), 2, 2); !math.IsInf(d[0], 1) {
		t.Errorf("no seed: %v, want +Inf", d[0])
	}
}
