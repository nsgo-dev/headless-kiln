package renderpasses

import (
	"image"
	"testing"
)

func TestApplyHoldoutScalesPremultipliedChannels(t *testing.T) {
	cov := []float32{0, 0.5, 1}

	rgba := image.NewRGBA(image.Rect(0, 0, 3, 1))
	for i := range rgba.Pix {
		rgba.Pix[i] = 200
	}
	ApplyHoldout(rgba, cov)
	for px, want := range []uint8{200, 100, 0} {
		for c := range 4 {
			if got := rgba.Pix[px*4+c]; got != want {
				t.Fatalf("RGBA pixel %d channel %d = %d, want %d", px, c, got, want)
			}
		}
	}

	rgba64 := image.NewRGBA64(image.Rect(0, 0, 3, 1))
	for i := range rgba64.Pix {
		rgba64.Pix[i] = 0xff
	}
	ApplyHoldout(rgba64, cov)
	for px, want := range []uint32{0xffff, 0x8000, 0} {
		if r, _, _, a := rgba64.At(px, 0).RGBA(); r != want || a != want {
			t.Fatalf("RGBA64 pixel %d = r %#x a %#x, want %#x", px, r, a, want)
		}
	}

	lin := NewLinearImage(3, 1)
	for i := range lin.Pix {
		lin.Pix[i] = 2
	}
	ApplyHoldout(lin, cov)
	for px, want := range []float32{2, 1, 0} {
		if got := lin.Pix[px*4+3]; got != want {
			t.Fatalf("linear pixel %d alpha = %v, want %v", px, got, want)
		}
	}
}

func TestHoldoutCoverageWithoutRoots(t *testing.T) {
	cov := HoldoutCoverage(nil, nil, 4, 2, image.Rectangle{}, nil)
	if len(cov) != 8 {
		t.Fatalf("len(cov) = %d, want 8", len(cov))
	}
	for i, v := range cov {
		if v != 0 {
			t.Fatalf("cov[%d] = %v, want 0", i, v)
		}
	}
}
