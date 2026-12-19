package authormeshislands

import (
	"math"
	"testing"
)

func TestParseSocketSpec(t *testing.T) {
	cases := []struct {
		raw    string
		name   string
		parent string
		pos    [3]float64
		rot    [3]float64
		hasRot bool
	}{
		{"socket_muzzle", "socket_muzzle", "", [3]float64{}, [3]float64{}, false},
		{"socket_hand_r:RightHand", "socket_hand_r", "RightHand", [3]float64{}, [3]float64{}, false},
		{"socket_hand_r:RightHand:0,0.05,0.02", "socket_hand_r", "RightHand", [3]float64{0, 0.05, 0.02}, [3]float64{}, false},
		{"socket_hand_r:RightHand:0,0.05,0.02:0,90,0", "socket_hand_r", "RightHand", [3]float64{0, 0.05, 0.02}, [3]float64{0, 90, 0}, true},
		{"socket_muzzle::0,0.1,0.5", "socket_muzzle", "", [3]float64{0, 0.1, 0.5}, [3]float64{}, false},
		{"socket_muzzle::0,0.1,0.5:0,180,0", "socket_muzzle", "", [3]float64{0, 0.1, 0.5}, [3]float64{0, 180, 0}, true},
		{"socket_hand_r:mixamorig:RightHand:0.1,0.2,0.3", "socket_hand_r", "mixamorig:RightHand", [3]float64{0.1, 0.2, 0.3}, [3]float64{}, false},
		{"socket_hand_r:mixamorig:RightHand:0.1,0.2,0.3:10,20,30", "socket_hand_r", "mixamorig:RightHand", [3]float64{0.1, 0.2, 0.3}, [3]float64{10, 20, 30}, true},
	}
	for _, tc := range cases {
		got, err := ParseSocketSpec(tc.raw)
		if err != nil {
			t.Fatalf("ParseSocketSpec(%q) unexpected error: %v", tc.raw, err)
		}
		if got.Name != tc.name || got.Parent != tc.parent || got.LocalPosition != tc.pos || got.LocalEulerDeg != tc.rot || got.HasRotation != tc.hasRot {
			t.Errorf("ParseSocketSpec(%q) = %+v, want name=%q parent=%q pos=%v rot=%v hasRot=%v",
				tc.raw, got, tc.name, tc.parent, tc.pos, tc.rot, tc.hasRot)
		}
	}

	for _, bad := range []string{"", ":parent", "socket_a:root:1,2", "socket_a:root:a,b,c"} {
		if _, err := ParseSocketSpec(bad); err == nil {
			t.Errorf("ParseSocketSpec(%q) expected error, got nil", bad)
		}
	}
}

func TestEulerQuatRoundTrip(t *testing.T) {
	angles := [][3]float64{
		{0, 0, 0},
		{90, 0, 0},
		{0, 90, 0},
		{0, 0, 90},
		{0, 180, 0},
		{-45, 30, 60},
	}
	for _, a := range angles {
		q := EulerDegToQuat(a[0], a[1], a[2])
		back := QuatToEulerDeg(q)
		q2 := EulerDegToQuat(back[0], back[1], back[2])
		dot := math.Abs(q[0]*q2[0] + q[1]*q2[1] + q[2]*q2[2] + q[3]*q2[3])
		if math.Abs(dot-1) > 1e-6 {
			t.Errorf("EulerDegToQuat(%v) round-trip mismatch: q=%v back=%v q2=%v dot=%v", a, q, back, q2, dot)
		}
	}
}
