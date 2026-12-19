package animimport

import (
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

func TestBoneInGroup(t *testing.T) {
	for _, tc := range []struct {
		name  string
		group string
		want  bool
	}{
		{"mixamorig:LeftHandIndex1", BoneGroupFingers, true},
		{"index_02_r", BoneGroupFingers, true},
		{"f_middle.01.L", BoneGroupFingers, true},
		{"thumb_03_l", BoneGroupFingers, true},
		{"CC_Base_R_Pinky2", BoneGroupFingers, true},
		{"hand_l", BoneGroupFingers, false},
		{"mixamorig:LeftHand", BoneGroupFingers, false},
		{"jaw", BoneGroupFace, true},
		{"J_Adj_L_FaceEye", BoneGroupFace, true},
		{"brow_inner_l", BoneGroupFace, true},
		{"head", BoneGroupFace, false},
		{"neck_01", BoneGroupFace, false},
		{"upperarm_twist_01_l", BoneGroupTwist, true},
		{"CC_Base_L_UpperarmTwist01", BoneGroupTwist, true},
		{"LeftForeArmRoll", BoneGroupTwist, true},
		{"lowerarm_l", BoneGroupTwist, false},
		{"ik_foot_root", BoneGroupHelpers, true},
		{"mixamorig:HeadTop_End", BoneGroupHelpers, true},
		{"Bip01 L Finger0Nub", BoneGroupHelpers, true},
		{"MCH-thigh_parent.L", BoneGroupHelpers, true},
		{"spine_02", BoneGroupHelpers, false},
		{"jaw", "unknown", false},
	} {
		if got := BoneInGroup(tc.name, tc.group); got != tc.want {
			t.Errorf("BoneInGroup(%q, %q) = %v, want %v (tokens %v)", tc.name, tc.group, got, tc.want, animcore.TokenizeBoneName(tc.name))
		}
	}
}
