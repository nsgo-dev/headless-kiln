package animrootmotion

import (
	"math"
	"testing"
)

func TestDriverEulerAndSwingTwist(t *testing.T) {
	for _, order := range DriverRotationModes[1:7] {
		for _, e := range [][3]float64{{0.3, -1.1, 2.4}, {-2.9, 0.2, 0.7}, {0.4, math.Pi / 2, -0.8}, {1, -math.Pi / 2, 0.5}} {
			q := EulerToQuat(e, order)
			back := EulerToQuat(QuatToEuler(q, order), order)
			if math.Abs(math.Abs(q.Dot(back))-1) > 1e-9 {
				t.Errorf("%s %v: round trip gives %v, want %v", order, e, back, q)
			}
		}
	}
	q := QuatMul64(AxisQuat(0, 0.3), AxisQuat(1, 0.7))
	if tw := rotationChannel(q, "swing_twist_y", 1); math.Abs(tw-0.7) > 1e-9 {
		t.Errorf("twist = %v, want 0.7", tw)
	}
	if sw := rotationChannel(q, "swing_twist_y", 0); math.Abs(sw-0.3) > 1e-9 {
		t.Errorf("swing x = %v, want 0.3", sw)
	}
}
