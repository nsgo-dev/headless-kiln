package scenelod

import (
	"math"
	"testing"
)

func TestPoseEulerQuatRoundTrip(t *testing.T) {
	cases := [][3]float64{
		{0, 0, 0},
		{30, 0, 0},
		{0, -45, 0},
		{0, 0, 60},
		{15, -25, 40},
		{-60, 20, -35},
	}
	for _, deg := range cases {
		q := EulerXYZDegToQuat(deg)
		got := QuatToEulerXYZDeg(q)
		for i := range 3 {
			if math.Abs(got[i]-deg[i]) > 1e-3 {
				t.Errorf("round-trip %v -> quat %v -> %v (axis %d diff %g)", deg, q, got, i, got[i]-deg[i])
			}
		}
	}
}
