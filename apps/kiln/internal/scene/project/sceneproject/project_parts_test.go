package sceneproject

import (
	"math"
	"testing"
)

// TestRegisterRefineRecoversPartOffset moves one part of a view by a few pixels: registerRefine finds the move within its bounds and leaves a part already in place where it is, to within a pixel.
func TestRegisterRefineRecoversPartOffset(t *testing.T) {
	const w, h = 200, 200
	disc := func(cx, cy, r float64) []bool {
		m := make([]bool, w*h)
		for y := range h {
			for x := range w {
				if math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) < r {
					m[y*w+x] = true
				}
			}
		}
		return m
	}
	model := disc(100, 80, 30)
	id := projectSimilarity{s: 1, px: 100, py: 100}
	reg, before, after := registerRefine(model, disc(103, 76, 30), w, h, id, 0.04, 2*math.Pi/180, 6)
	if !(after > before) || math.Abs(reg.tx-3) > 0.75 || math.Abs(reg.ty+4) > 0.75 {
		t.Errorf("fit %+v, IoU %.3f -> %.3f, want an offset of (3, -4)", reg, before, after)
	}
	reg, _, _ = registerRefine(model, disc(100, 80, 30), w, h, id, 0.04, 2*math.Pi/180, 6)
	if math.Abs(reg.s-1) > 0.015 || math.Abs(reg.tx) > 0.75 || math.Abs(reg.ty) > 0.75 || math.Abs(reg.theta) > 0.01 {
		t.Errorf("a part in place moved to %+v", reg)
	}
	// Bounds hold: a part 20 pixels off moves only as far as maxShift.
	reg, _, _ = registerRefine(model, disc(120, 80, 30), w, h, id, 0.04, 2*math.Pi/180, 6)
	if reg.tx > 6+1e-9 {
		t.Errorf("offset %.2f passes the 6-pixel bound", reg.tx)
	}
}
