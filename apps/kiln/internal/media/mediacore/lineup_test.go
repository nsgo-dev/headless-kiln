package mediacore

import (
	"image"
	"math"
	"testing"
)

// figureMask draws a stick figure s pixels a unit at (ox, oy): a head, a body, arms out to one side and two legs.
func figureMask(w, h int, s, ox, oy float64) Mask {
	m := NewMask(w, h)
	in := func(x, y float64) bool {
		switch {
		case math.Hypot(x-5, y-2) <= 1.5: // head
		case x >= 4 && x <= 6 && y >= 3.5 && y <= 10: // body
		case x >= 6 && x <= 11 && y >= 4.5 && y <= 5.5: // arm
		case x >= 3.5 && x <= 4.5 && y >= 10 && y <= 16: // leg
		case x >= 5.5 && x <= 6.5 && y >= 10 && y <= 16: // leg
		default:
			return false
		}
		return true
	}
	for y := range h {
		for x := range w {
			m.Bits[y*w+x] = in((float64(x)+0.5-ox)/s, (float64(y)+0.5-oy)/s)
		}
	}
	return m
}

// TestRadialProfileScaleInvariant holds the descriptor of a figure drawn at two sizes and positions to the same profile, and of a different figure to a distant one.
func TestRadialProfileScaleInvariant(t *testing.T) {
	small := figureMask(110, 160, 8, 10, 20)
	large := figureMask(230, 300, 16, 40, 30)
	a := RadialProfile(small, RadialBins)
	b := RadialProfile(large, RadialBins)
	if d := ProfileDistance(a, b); d > 0.02 {
		t.Errorf("the same figure at 8 and 16 px a unit differs by %.4f", d)
	}
	block := rectMask(110, 160, image.Rect(20, 20, 80, 140))
	if d := ProfileDistance(a, RadialProfile(block, RadialBins)); d < 0.05 {
		t.Errorf("a figure and a block differ by only %.4f", d)
	}
	if d := ProfileDistance(a, a); d != 0 {
		t.Errorf("a profile differs from itself by %v", d)
	}
	if p := RadialProfile(NewMask(4, 4), 8); len(p) != 8 || p[0] != 0 {
		t.Errorf("empty mask profile %v", p)
	}
}

// TestNormalizeAndAlign scales two sizes of one figure to the same height, puts their feet on one column, and finds them nearly the same.
func TestNormalizeAndAlign(t *testing.T) {
	small, fs := NormalizeSilhouette(figureMask(110, 160, 8, 10, 20), 128)
	large, fl := NormalizeSilhouette(figureMask(230, 300, 16, 40, 30), 128)
	if small.H != 128 || large.H != 128 {
		t.Fatalf("heights %d %d, want 128", small.H, large.H)
	}
	if math.Abs(float64(small.W-large.W)) > 1 {
		t.Errorf("widths %d and %d after normalising", small.W, large.W)
	}
	al := AlignOnFeet([]Mask{small, large}, []float64{fs, fl})
	if al[0].W != al[1].W || al[0].H != 128 {
		t.Fatalf("aligned sizes %dx%d and %dx%d", al[0].W, al[0].H, al[1].W, al[1].H)
	}
	if c := CompareMasks(al[0], al[1], 1); c.IoU < 0.85 {
		t.Errorf("IoU of one figure at two sizes %.3f, want at least 0.85", c.IoU)
	}
	if m, feet := NormalizeSilhouette(NewMask(3, 3), 8); m.W != 1 || m.H != 8 || feet != 0.5 {
		t.Errorf("empty mask normalises to %dx%d feet %v", m.W, m.H, feet)
	}
}
