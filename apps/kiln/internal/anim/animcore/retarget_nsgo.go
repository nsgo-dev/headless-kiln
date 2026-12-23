package animcore

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// nsgoRoleSlots maps NSGo Game's humanoid roles, except Spine and Chest, to the canonical slot that fills each.
var nsgoRoleSlots = map[string]string{
	"Hips": "hips", "Neck": "neck", "Head": "head",
	"LeftUpperArm": "upper_arm_l", "LeftLowerArm": "lower_arm_l", "LeftHand": "hand_l",
	"RightUpperArm": "upper_arm_r", "RightLowerArm": "lower_arm_r", "RightHand": "hand_r",
	"LeftUpperLeg": "upper_leg_l", "LeftLowerLeg": "lower_leg_l", "LeftFoot": "foot_l",
	"RightUpperLeg": "upper_leg_r", "RightLowerLeg": "lower_leg_r", "RightFoot": "foot_r",
}

// nsgoChains names the anim3d chain each group of canonical slots without a humanoid role becomes, its slots from base to tip. Chains work around NSGo Game v0.7.0's humanoid profile having no shoulder, toe, finger, jaw or eye roles (pkg/anim3d/bonemap.go:22), which would leave those bones at rest; a one-bone chain carries its source bone's model-space turn without a rest correction (pkg/anim3d/retarget.go:283) (https://github.com/nsgo-dev/nsgo-game/issues/4236).
var nsgoChains = []struct {
	name  string
	slots []string
}{
	{"LeftShoulder", []string{"shoulder_l"}},
	{"RightShoulder", []string{"shoulder_r"}},
	{"LeftToes", []string{"toe_l"}},
	{"RightToes", []string{"toe_r"}},
	{"LeftThumb", []string{"thumb_proximal_l", "thumb_intermediate_l", "thumb_distal_l"}},
	{"LeftIndex", []string{"index_proximal_l", "index_intermediate_l", "index_distal_l"}},
	{"LeftMiddle", []string{"middle_proximal_l", "middle_intermediate_l", "middle_distal_l"}},
	{"LeftRing", []string{"ring_proximal_l", "ring_intermediate_l", "ring_distal_l"}},
	{"LeftPinky", []string{"pinky_proximal_l", "pinky_intermediate_l", "pinky_distal_l"}},
	{"RightThumb", []string{"thumb_proximal_r", "thumb_intermediate_r", "thumb_distal_r"}},
	{"RightIndex", []string{"index_proximal_r", "index_intermediate_r", "index_distal_r"}},
	{"RightMiddle", []string{"middle_proximal_r", "middle_intermediate_r", "middle_distal_r"}},
	{"RightRing", []string{"ring_proximal_r", "ring_intermediate_r", "ring_distal_r"}},
	{"RightPinky", []string{"pinky_proximal_r", "pinky_intermediate_r", "pinky_distal_r"}},
	{"Jaw", []string{"jaw"}},
	{"LeftEye", []string{"eye_l"}},
	{"RightEye", []string{"eye_r"}},
}

// NSGoBoneMap turns a rig's canonical slots (slot to bone name, as RigBoneMap.Bones holds them) into an NSGo Game humanoid bone map, and reports, in anim3d.HumanoidBones order, the roles it left unmapped that nearly every rig has, those outside anim3d.HumanoidOptionalBones.
//
// Chest is the topmost spine bone, the one the neck and arms hang from, as anim3d.GuessBoneMap picks it: upper_chest when the rig has one, else chest; Spine is spine, else chest under an upper_chest. Slots with no humanoid role, the shoulders, toes, fingers, jaw and eyes, become chains named after them (LeftShoulder, LeftToes, LeftThumb ... RightPinky, Jaw, LeftEye), which anim3d.Retarget transfers between two maps that both name them.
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
	for _, c := range nsgoChains {
		var bones []string
		for _, s := range c.slots {
			if b := slots[s]; b != "" {
				bones = append(bones, b)
			}
		}
		if len(bones) == 0 {
			continue
		}
		if m.Chains == nil {
			m.Chains = map[string][]string{}
		}
		m.Chains[c.name] = bones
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
