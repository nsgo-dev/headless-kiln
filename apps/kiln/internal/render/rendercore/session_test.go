package rendercore

import (
	"image"
	"image/color"
	"testing"
)

func TestUniform(t *testing.T) {
	c := Rgba8(ClearColor)
	if c != (color.RGBA{0x10, 0x14, 0x1c, 0xff}) {
		t.Fatalf("rgba8(ClearColor) = %v", c)
	}
	img := image.NewRGBA(image.Rect(0, 0, 3, 2))
	for i := 0; i < len(img.Pix); i += 4 {
		copy(img.Pix[i:], []uint8{c.R, c.G, c.B, c.A})
	}
	if !Uniform(img, c) {
		t.Error("an image filled with the clear color is not uniform")
	}
	img.SetRGBA(2, 1, color.RGBA{0x10, 0x14, 0x1d, 0xff})
	if Uniform(img, c) {
		t.Error("an image with one different pixel is uniform")
	}
	if !Uniform(img.SubImage(image.Rect(0, 0, 2, 2)).(*image.RGBA), c) {
		t.Error("a sub-image of clear pixels is not uniform")
	}
}

func TestDownsample(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	// Left 2x2 block: 0, 1, 2, 2 -> 5/4 rounds to 1. Right block: 255, 254, 254, 254 -> 1017/4 = 254.25 rounds to 254.
	vals := [2][4]uint8{{0, 1, 255, 254}, {2, 2, 254, 254}}
	for y := range 2 {
		for x := range 4 {
			v := vals[y][x]
			src.SetRGBA(x, y, color.RGBA{v, v, v, 255})
		}
	}
	got := Downsample(src, 2)
	if got.Bounds() != image.Rect(0, 0, 2, 1) {
		t.Fatalf("bounds %v", got.Bounds())
	}
	if p := got.RGBAAt(0, 0); p != (color.RGBA{1, 1, 1, 255}) {
		t.Errorf("left block %v, want 1", p)
	}
	if p := got.RGBAAt(1, 0); p != (color.RGBA{254, 254, 254, 255}) {
		t.Errorf("right block %v, want 254", p)
	}
	// 3x3 blocks round to nearest: sum 4 over 9 -> 0.44 -> 0; sum 5 over 9 -> 0.56 -> 1.
	for _, tc := range []struct {
		ones int
		want uint8
	}{{4, 0}, {5, 1}} {
		src := image.NewRGBA(image.Rect(0, 0, 3, 3))
		for i := range tc.ones {
			src.SetRGBA(i%3, i/3, color.RGBA{1, 0, 0, 0})
		}
		if p := Downsample(src, 3).RGBAAt(0, 0); p.R != tc.want {
			t.Errorf("3x3 with %d ones: %d, want %d", tc.ones, p.R, tc.want)
		}
	}
	if Downsample(src, 1) != src {
		t.Error("downsample by 1 copied the image")
	}
}
