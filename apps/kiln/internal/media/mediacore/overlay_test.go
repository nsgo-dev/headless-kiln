package mediacore

import (
	"image"
	"image/color"
	"testing"
)

func TestDrawMotionPathsLoopBehindAndClip(t *testing.T) {
	col := MotionPathColor(0)

	// Open vs closed polyline: 3 points forming a triangle; midpoint of p2->p0 is (30, 10).
	pts := []MotionPathPoint{
		{X: 10, Y: 10, InFront: true},
		{X: 10, Y: 50, InFront: true},
		{X: 50, Y: 10, InFront: true},
	}

	openImg := image.NewRGBA(image.Rect(0, 0, 64, 64))
	DrawMotionPaths(openImg, []MotionPath{{ID: "a", Points: pts}}, MotionPathOptions{FPS: 12, Loop: false, CurrentFrame: 2})
	if got := openImg.RGBAAt(30, 10); got == col {
		t.Errorf("open path drew closing segment at (30,10): %v", got)
	}
	if got := openImg.RGBAAt(10, 30); got != col {
		t.Errorf("open path missed p0->p1 segment at (10,30): got %v want %v", got, col)
	}

	loopImg := image.NewRGBA(image.Rect(0, 0, 64, 64))
	DrawMotionPaths(loopImg, []MotionPath{{ID: "a", Points: pts}}, MotionPathOptions{FPS: 12, Loop: true, CurrentFrame: 2})
	if got := loopImg.RGBAAt(30, 10); got != col {
		t.Errorf("loop path missed closing segment at (30,10): got %v want %v", got, col)
	}

	// Current-frame ring around (10, 50) radius 5 (white).
	if got := loopImg.RGBAAt(15, 50); got != motionPathWhite {
		t.Errorf("current-frame ring pixel at (15,50) = %v, want white", got)
	}

	// Behind-camera points and far-offscreen points must not panic or draw invalid segments.
	behindImg := image.NewRGBA(image.Rect(0, 0, 32, 32))
	DrawMotionPaths(behindImg, []MotionPath{{
		ID: "b",
		Points: []MotionPathPoint{
			{X: 5, Y: 5, InFront: false},
			{X: 25, Y: 25, InFront: true},
			{X: 1000000, Y: 1000000, InFront: true},
		},
	}}, MotionPathOptions{FPS: 12, Loop: true, CurrentFrame: 1})
	if got := behindImg.RGBAAt(15, 15); got == col {
		t.Error("behind-camera segment should not be drawn")
	}
	if got := behindImg.RGBAAt(25, 25); got != col {
		t.Error("in-front point tick at (25,25) should still be drawn")
	}

	// 16-bit RGBA64 target works and paints scaled colour.
	img16 := image.NewRGBA64(image.Rect(0, 0, 64, 64))
	DrawMotionPaths(img16, []MotionPath{{ID: "a", Points: pts}}, MotionPathOptions{FPS: 12, Loop: true, CurrentFrame: 1})
	want16 := color.RGBA64{R: uint16(col.R) * 257, G: uint16(col.G) * 257, B: uint16(col.B) * 257, A: 65535}
	if got := img16.RGBA64At(30, 10); got != want16 {
		t.Errorf("RGBA64 closing pixel = %v, want %v", got, want16)
	}
}
