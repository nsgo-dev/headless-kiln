package scenecore8

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestModelCamera(t *testing.T) {
	// How many degrees above its middle a box of a size is seen from, how high in it the camera stands, and how many times its diagonal away.
	seen := func(size math3d.Vec3) (degrees, height, away float64) {
		box := math3d.AABB{Max: size}
		pos := ModelCamera(box, 1).Pos
		off := pos.Sub(box.Center())
		return math.Asin(float64(off.Y/off.Len())) * 180 / math.Pi, float64(pos.Y / size.Y), float64(off.Len() / size.Len())
	}
	low, _, lowAway := seen(math3d.Vec3{X: 2, Y: 0.5, Z: 1})
	cube, _, _ := seen(math3d.Vec3{X: 1, Y: 1, Z: 1})
	figure, eye, figureAway := seen(math3d.Vec3{X: 0.6, Y: 1.8, Z: 0.4})
	if low < 19 || low > 21 {
		t.Errorf("something low is seen from %.1f degrees above, want 20", low)
	}
	if math.Abs(cube-low) > 0.01 {
		t.Errorf("a cube is seen from %.1f degrees above and something low from %.1f", cube, low)
	}
	if figure >= cube || eye < 0.7 || eye > 0.95 {
		t.Errorf("a figure is seen from %.1f degrees above, %.2f of its height, want a little under its eyes", figure, eye)
	}
	if figureAway < 1.1*lowAway {
		t.Errorf("the lens of a figure stands %.2f of its diagonals away and that of something low %.2f, want it longer", figureAway, lowAway)
	}
	if wide, tall := 1/StageMargin(math3d.AABB{Max: math3d.Vec3{X: 1, Y: 1, Z: 1}}), 1/StageMargin(math3d.AABB{Max: math3d.Vec3{X: 0.6, Y: 1.8, Z: 0.4}}); wide < 0.8 || wide > 0.85 || tall < 0.88 || tall > 0.9 {
		t.Errorf("on the paper a cube fills %.2f of its frame and a figure %.2f, want 0.84 and 0.89", wide, tall)
	}
}
