package rig2d

import "slices"

// Bone roles the procedural clips of kiln rig2d -clips animate, as a skeleton file's roles name them. A limb's _l is the character's left, or Spine's front; tail, hair and cape mark spring chains, and none keeps a bone in its setup pose.
const (
	RoleRoot  = "root"
	RoleHips  = "hips"
	RoleSpine = "spine"
	RoleNeck  = "neck"
	RoleHead  = "head"
	RoleTail  = "tail"
	RoleHair  = "hair"
	RoleCape  = "cape"
	RoleNone  = "none"
)

// BoneRoles lists every role a skeleton file may give a bone.
var BoneRoles = []string{
	RoleRoot, RoleHips, RoleSpine, RoleNeck, RoleHead,
	"shoulder_l", "shoulder_r", "upper_arm_l", "upper_arm_r", "lower_arm_l", "lower_arm_r", "hand_l", "hand_r",
	"upper_leg_l", "upper_leg_r", "lower_leg_l", "lower_leg_r", "foot_l", "foot_r", "toe_l", "toe_r",
	RoleTail, RoleHair, RoleCape, RoleNone,
}

// ChainRoles are the roles of spring chains, whose bones follow through behind their parent.
var ChainRoles = []string{RoleTail, RoleHair, RoleCape}

// ValidRole reports whether role is one of BoneRoles.
func ValidRole(role string) bool { return slices.Contains(BoneRoles, role) }
