package sceneproject

import (
	"math"
	"testing"
)

// TestRegisterViewTranslate moves a mask by a known offset and scales it: translate-only registration finds the offset back and neither scales nor turns.
func TestRegisterViewTranslate(t *testing.T) {
	const w, h = 200, 240
	disc := func(cx, cy, r float64) []bool {
		m := make([]bool, w*h)
		for y := range h {
			for x := range w {
				dx, dy := float64(x)+0.5-cx, float64(y)+0.5-cy
				m[y*w+x] = dx*dx+dy*dy <= r*r
			}
		}
		return m
	}
	model := disc(100, 120, 60)
	img := disc(108, 113, 63)
	got, before, after := registerView(model, img, w, h, ProjectOptions{Register: ProjectRegisterTranslate}.WithDefaults())
	if got.s != 1 || got.theta != 0 || math.Abs(got.tx-8) > 1.5 || math.Abs(got.ty+7) > 1.5 {
		t.Errorf("registered %+v, want only the offset 8,-7", got)
	}
	if !(after > before) {
		t.Errorf("IoU %v -> %v", before, after)
	}
}
