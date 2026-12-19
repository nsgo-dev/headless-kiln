package sceneproject

import (
	"math"
	"testing"
)

// TestRegisterViewRecoversOffset moves, scales and turns an ellipse's mask by a known similarity and checks registration finds it back.
func TestRegisterViewRecoversOffset(t *testing.T) {
	const w, h = 300, 400
	ellipse := func(r projectSimilarity) []bool {
		m := make([]bool, w*h)
		for y := range h {
			for x := range w {
				mx, my := r.Inverse(float64(x)+0.5, float64(y)+0.5)
				dx, dy := (mx-150)/70, (my-200)/130
				// A notch keeps the turn observable.
				m[y*w+x] = dx*dx+dy*dy <= 1 && !(mx > 170 && my < 120)
			}
		}
		return m
	}
	model := ellipse(projectSimilarity{s: 1, px: 150, py: 200})
	want := projectSimilarity{s: 1.06, theta: 2.5 * math.Pi / 180, tx: 9, ty: -6}
	pivot := newRegisterMask(model, w, h, 1)
	want.px, want.py = pivot.cx, pivot.cy
	img := ellipse(want)
	got, before, after := registerView(model, img, w, h, ProjectOptions{}.WithDefaults())
	if math.Abs(got.s-want.s) > 0.01 || math.Abs(got.theta-want.theta) > 0.6*math.Pi/180 || math.Abs(got.tx-want.tx) > 1.5 || math.Abs(got.ty-want.ty) > 1.5 {
		t.Errorf("registered %+v, want %+v", got, want)
	}
	if !(after > 0.97 && after > before) {
		t.Errorf("IoU %v -> %v", before, after)
	}
	opts := ProjectOptions{Register: ProjectRegisterNone}.WithDefaults()
	if id, b, a := registerView(model, img, w, h, opts); id.s != 1 || id.tx != 0 || a != b {
		t.Errorf("-register none moved the view: %+v %v %v", id, b, a)
	}
}

// TestProjectCamBicubicStaysInRange reads a view across a sharp black-to-white edge: bicubic reads never overshoot the neighbouring pixels' range, and a point inside a flat area reads its colour exactly.
func TestProjectCamBicubicStaysInRange(t *testing.T) {
	const w, h = 16, 16
	c := &ProjectCam{w: w, h: h, lin: make([]float32, 3*w*h), mask: make([]bool, w*h), feather: make([]float32, w*h)}
	for o := range w * h {
		c.mask[o], c.feather[o] = true, 1
		if o%w >= 8 {
			c.lin[3*o], c.lin[3*o+1], c.lin[3*o+2] = 1, 1, 1
		}
	}
	for x := 6.0; x <= 10; x += 0.1 {
		_, col, ok := c.Read(x, 8.3, GroupAll)
		if !ok || col[0] < 0 || col[0] > 1 {
			t.Fatalf("read at %.1f: %v %v", x, col, ok)
		}
	}
	if _, col, _ := c.Read(3.3, 8.6, GroupAll); col[0] != 0 {
		t.Errorf("flat black reads %v", col)
	}
}
