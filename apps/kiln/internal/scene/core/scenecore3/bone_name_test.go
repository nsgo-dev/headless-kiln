package scenecore3

import (
	"testing"
)

func TestMirrorBoneName(t *testing.T) {
	cases := []struct {
		in   string
		want string
		ok   bool
	}{
		{"UpperArm.L", "UpperArm.R", true},
		{"UpperArm.R", "UpperArm.L", true},
		{"leg.l", "leg.r", true},
		{"Shoulder_L", "Shoulder_R", true},
		{"Shoulder-R", "Shoulder-L", true},
		{"L_Hand", "R_Hand", true},
		{"R.Foot", "L.Foot", true},
		{"l-toe", "r-toe", true},
		{"LeftUpperArm", "RightUpperArm", true},
		{"RightLowerLeg", "LeftLowerLeg", true},
		{"FrontLeftShoulder", "FrontRightShoulder", true},
		{"mixamorig:LeftHand", "mixamorig:RightHand", true},
		{"ArmLeft", "ArmRight", true},
		{"left_thigh", "right_thigh", true},
		{"RIGHT_FOOT", "LEFT_FOOT", true},
		{"Left1UpperLeg", "Right1UpperLeg", true},
		{"Hips", "", false},
		{"Spine", "", false},
		{"Head", "", false},
	}
	for _, tc := range cases {
		got, ok := MirrorBoneName(tc.in)
		if ok != tc.ok || got != tc.want {
			t.Errorf("MirrorBoneName(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}
