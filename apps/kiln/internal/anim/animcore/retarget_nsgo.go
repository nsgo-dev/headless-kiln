package animcore

import (
	"fmt"
	"slices"
	"strings"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// nsgoRoleSlots maps NSGo Game's humanoid roles, except Spine and Chest, to the canonical slot that fills each.
var nsgoRoleSlots = func() map[string]string {
	m := map[string]string{
		"Hips": "hips", "Neck": "neck", "Head": "head", "Jaw": "jaw",
	}
	for side, s := range map[string]string{"Left": "l", "Right": "r"} {
		for role, slot := range map[string]string{
			"Shoulder": "shoulder", "UpperArm": "upper_arm", "LowerArm": "lower_arm", "Hand": "hand",
			"UpperLeg": "upper_leg", "LowerLeg": "lower_leg", "Foot": "foot", "Toes": "toe", "Eye": "eye",
		} {
			m[side+role] = slot + "_" + s
		}
		for finger, slot := range map[string]string{"Thumb": "thumb", "Index": "index", "Middle": "middle", "Ring": "ring", "Little": "pinky"} {
			for _, seg := range []string{"Proximal", "Intermediate", "Distal"} {
				m[side+finger+seg] = slot + "_" + strings.ToLower(seg) + "_" + s
			}
		}
	}
	return m
}()

// NSGoBoneMap turns a rig's canonical slots (slot to bone name, as RigBoneMap.Bones holds them) into an NSGo Game humanoid bone map, and reports, in anim3d.HumanoidBones order, the roles it left unmapped that nearly every rig has, those outside anim3d.HumanoidOptionalBones.
//
// Chest is the topmost spine bone, the one the neck and arms hang from, as anim3d.GuessBoneMap picks it: upper_chest when the rig has one, else chest; Spine is spine, else chest under an upper_chest. The shoulders, toes, fingers, jaw and eyes take the optional roles named after them (LeftShoulder, LeftToes, LeftThumbProximal ... RightLittleDistal, Jaw, LeftEye).
func NSGoBoneMap(slots map[string]string) (anim3d.BoneMap, []string, error) {
	m := anim3d.BoneMap{Type: "boneMap", Version: 1, Profile: anim3d.ProfileHumanoid, Bones: map[string]string{}}
	set := func(role, slot string) bool {
		if b := slots[slot]; b != "" {
			m.Bones[role] = b
			return true
		}
		return false
	}
	for role, slot := range nsgoRoleSlots {
		set(role, slot)
	}
	if set("Chest", "upper_chest") {
		if !set("Spine", "spine") {
			set("Spine", "chest")
		}
	} else {
		set("Chest", "chest")
		set("Spine", "spine")
	}
	var missing []string
	for _, r := range anim3d.HumanoidBones {
		if _, ok := m.Bones[r]; !ok && !slices.Contains(anim3d.HumanoidOptionalBones, r) {
			missing = append(missing, r)
		}
	}
	if err := m.Validate(); err != nil {
		return m, missing, fmt.Errorf("retargetmap: NSGo Game bone map: %w", err)
	}
	return m, missing, nil
}
