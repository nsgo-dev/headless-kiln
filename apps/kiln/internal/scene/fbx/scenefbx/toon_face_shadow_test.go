package scenefbx

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestFaceShadowThresholds(t *testing.T) {
	h := ToonHeadShape{Center: math3d.Vec3{Y: 1.5}, Radii: math3d.Vec3{X: 0.1, Y: 0.12, Z: 0.1}, Facing: math3d.Vec3{Z: 1}}
	fw, rt := math3d.Vec3{Z: 1}, math3d.Vec3{X: -1}
	// Straight ahead of the head, shaded against N·L 0, a point falls into shadow as the light passes the side, from either side.
	r, l := h.FaceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.1}, fw, rt, 0)
	if math.Abs(float64(r-0.5)) > 1e-3 || math.Abs(float64(l-0.5)) > 1e-3 {
		t.Errorf("front thresholds %v %v, want 0.5", r, l)
	}
	// The head's right cheek stays lit longer under a light on the right than under one on the left, and the left cheek mirrors it.
	rr, rl := h.FaceShadowThresholds(math3d.Vec3{X: -0.07, Y: 1.5, Z: 0.07}, fw, rt, -0.3)
	lr, ll := h.FaceShadowThresholds(math3d.Vec3{X: 0.07, Y: 1.5, Z: 0.07}, fw, rt, -0.3)
	if rr <= rl || math.Abs(float64(rr-ll)) > 1e-5 || math.Abs(float64(rl-lr)) > 1e-5 {
		t.Errorf("right cheek %v %v, left cheek %v %v: want the right lit longer by a light on the right, and the sides mirrored", rr, rl, lr, ll)
	}
	// A nose standing out of the ellipsoid shades as the face around it: its threshold follows its place across the face, not its own normal.
	nr, _ := h.FaceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.13}, fw, rt, -0.3)
	fr, _ := h.FaceShadowThresholds(math3d.Vec3{Y: 1.5, Z: 0.1}, fw, rt, -0.3)
	if math.Abs(float64(nr-fr)) > 1e-5 {
		t.Errorf("nose threshold %v, face %v", nr, fr)
	}
}
