package mediasprite

import (
	"image"
	"image/color"
	"testing"
)

func fillRect(im *image.RGBA, r image.Rectangle, c color.RGBA) {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			im.SetRGBA(x, y, c)
		}
	}
}

func TestOnionSkinTransparent(t *testing.T) {
	w, h := 40, 20
	prev2 := image.NewRGBA(image.Rect(0, 0, w, h))
	prev1 := image.NewRGBA(image.Rect(0, 0, w, h))
	cur := image.NewRGBA(image.Rect(0, 0, w, h))
	next1 := image.NewRGBA(image.Rect(0, 0, w, h))
	next2 := image.NewRGBA(image.Rect(0, 0, w, h))

	white := color.RGBA{R: 220, G: 220, B: 220, A: 255}
	fillRect(prev2, image.Rect(2, 5, 8, 15), white)
	fillRect(prev1, image.Rect(10, 5, 16, 15), white)
	fillRect(cur, image.Rect(18, 5, 24, 15), color.RGBA{R: 255, G: 40, B: 40, A: 255})
	fillRect(next1, image.Rect(26, 5, 32, 15), white)
	fillRect(next2, image.Rect(34, 5, 39, 15), white)

	out := ComposeOnionSkin(cur, []*image.RGBA{prev1, prev2}, []*image.RGBA{next1, next2}, DefaultOnionSkinOptions())

	// Current frame stays intact on top.
	if got := out.RGBAAt(20, 10); got != (color.RGBA{R: 255, G: 40, B: 40, A: 255}) {
		t.Errorf("current pixel altered: got %v", got)
	}
	// Previous frames are blue-cyan tinted and prev1 is more opaque than prev2.
	p1 := out.RGBAAt(12, 10)
	p2 := out.RGBAAt(4, 10)
	if p1.B <= p1.R || p2.B <= p2.R {
		t.Errorf("expected blue-cyan tint for prev ghosts, got prev1=%v prev2=%v", p1, p2)
	}
	if p1.A <= p2.A {
		t.Errorf("expected exponential opacity falloff prev1.A (%d) > prev2.A (%d)", p1.A, p2.A)
	}
	// Next frames are green-orange tinted and next1 is more opaque than next2.
	n1 := out.RGBAAt(28, 10)
	n2 := out.RGBAAt(36, 10)
	if n1.G <= n1.B {
		t.Errorf("expected green tint for next1, got %v", n1)
	}
	if n2.R <= n2.B {
		t.Errorf("expected warm orange tint for next2, got %v", n2)
	}
	if n1.A <= n2.A {
		t.Errorf("expected exponential opacity falloff next1.A (%d) > next2.A (%d)", n1.A, n2.A)
	}
	// Empty background remains transparent.
	if bg := out.RGBAAt(0, 0); bg.A != 0 {
		t.Errorf("expected transparent background at (0,0), got %v", bg)
	}
}

func TestOnionSkinOpaque(t *testing.T) {
	w, h := 32, 16
	bg := color.RGBA{R: 30, G: 35, B: 45, A: 255}
	makeFrame := func(x0 int) *image.RGBA {
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		fillRect(im, im.Bounds(), bg)
		fillRect(im, image.Rect(x0, 4, x0+6, 12), color.RGBA{R: 230, G: 220, B: 210, A: 255})
		return im
	}
	prev1 := makeFrame(4)
	cur := makeFrame(13)
	next1 := makeFrame(22)

	out := ComposeOnionSkin(cur, []*image.RGBA{prev1}, []*image.RGBA{next1}, DefaultOnionSkinOptions())

	// Static background corner must be untouched.
	if got := out.RGBAAt(0, 0); got != bg {
		t.Errorf("static background altered: got %v, want %v", got, bg)
	}
	// Moving previous ghost region should be tinted blue-cyan (B > R).
	gp := out.RGBAAt(6, 8)
	if gp == bg || gp.B <= gp.R {
		t.Errorf("expected blue-cyan ghost at (6,8), got %v", gp)
	}
	// Moving next ghost region should be tinted green (G > B).
	gn := out.RGBAAt(24, 8)
	if gn == bg || gn.G <= gn.B {
		t.Errorf("expected green ghost at (24,8), got %v", gn)
	}
}
