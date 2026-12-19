package animimport

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

// Bone groups a skeleton LOD drops by name (kiln lodgen -bone-lod): small joints a distant character does not need posed.
const (
	BoneGroupFingers = "fingers"
	BoneGroupFace    = "face"
	BoneGroupTwist   = "twist"
	BoneGroupHelpers = "helpers"
)

// BoneGroups lists the bone groups BoneInGroup knows, in the order kiln names them.
var BoneGroups = []string{BoneGroupFingers, BoneGroupFace, BoneGroupTwist, BoneGroupHelpers}

// BoneInGroup reports whether the joint named name belongs to group, read from the name's tokens as DetectRigBoneMap reads them, so Mixamo, Unreal, Rigify, 3ds Max Biped, Character Creator and VRM names classify alike.
func BoneInGroup(name, group string) bool {
	tokens := animcore.TokenizeBoneName(name)
	has := func(words ...string) bool {
		return slices.ContainsFunc(tokens, func(t string) bool { return slices.Contains(words, t) })
	}
	switch group {
	case BoneGroupFingers:
		side, core := animcore.ExtractSide(tokens)
		return animcore.ClassifyFinger(core, side) != "" || has("finger", "fingers", "thumb", "index", "pinky", "pinkie")
	case BoneGroupFace:
		return has("face", "facial", "jaw", "chin", "eye", "eyes", "eyeball", "eyelid", "lid", "lids", "brow", "brows", "eyebrow", "lash", "lashes", "lip", "lips", "mouth", "tongue", "teeth", "tooth", "cheek", "cheeks", "nose", "nostril", "ear", "ears", "squint", "blink")
	case BoneGroupTwist:
		// HumanIK and MotionBuilder name their twist joints roll joints (LeftForeArmRoll).
		return has("twist", "roll")
	case BoneGroupHelpers:
		return has("ik", "pole", "target", "ctrl", "control", "mch", "org", "wgt", "helper", "aux", "corrective", "end", "nub", "leaf")
	}
	return false
}
