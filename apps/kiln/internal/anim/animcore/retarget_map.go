package animcore

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Rig naming conventions supported by DetectRigBoneMap and RenameRigGLB.
const (
	RigConventionMixamo = "mixamo"
	RigConventionUnreal = "unreal"
	RigConventionUnity  = "unity"
	RigConventionRigify = "rigify"
	RigConventionVRM    = "vrm"
	RigConventionCustom = "custom"
)

// StandardRigConventions lists the standard target conventions accepted by RenameRigGLB.
var StandardRigConventions = []string{
	RigConventionMixamo,
	RigConventionUnreal,
	RigConventionUnity,
	RigConventionRigify,
	RigConventionVRM,
}

// CoreHumanoidSlots lists the 22 canonical core humanoid bone slots in deterministic order.
var CoreHumanoidSlots = []string{
	"hips",
	"spine",
	"chest",
	"upper_chest",
	"neck",
	"head",
	"shoulder_l",
	"shoulder_r",
	"upper_arm_l",
	"upper_arm_r",
	"lower_arm_l",
	"lower_arm_r",
	"hand_l",
	"hand_r",
	"upper_leg_l",
	"upper_leg_r",
	"lower_leg_l",
	"lower_leg_r",
	"foot_l",
	"foot_r",
	"toe_l",
	"toe_r",
}

// FingerHumanoidSlots lists the 30 optional canonical finger bone slots in deterministic order.
var FingerHumanoidSlots = []string{
	"thumb_proximal_l", "thumb_intermediate_l", "thumb_distal_l",
	"index_proximal_l", "index_intermediate_l", "index_distal_l",
	"middle_proximal_l", "middle_intermediate_l", "middle_distal_l",
	"ring_proximal_l", "ring_intermediate_l", "ring_distal_l",
	"pinky_proximal_l", "pinky_intermediate_l", "pinky_distal_l",
	"thumb_proximal_r", "thumb_intermediate_r", "thumb_distal_r",
	"index_proximal_r", "index_intermediate_r", "index_distal_r",
	"middle_proximal_r", "middle_intermediate_r", "middle_distal_r",
	"ring_proximal_r", "ring_intermediate_r", "ring_distal_r",
	"pinky_proximal_r", "pinky_intermediate_r", "pinky_distal_r",
}

// AllHumanoidSlots is CoreHumanoidSlots followed by FingerHumanoidSlots.
var AllHumanoidSlots = append(slices.Clone(CoreHumanoidSlots), FingerHumanoidSlots...)

// FaceHumanoidSlots lists the optional face bone slots, the jaw and eyes Unity's and VRM's humanoids name. Retargeting pairs only AllHumanoidSlots; detection, renaming and engine import settings map these too.
var FaceHumanoidSlots = []string{"jaw", "eye_l", "eye_r"}

// mappedHumanoidSlots is every slot DetectRigBoneMap maps: AllHumanoidSlots followed by FaceHumanoidSlots.
var MappedHumanoidSlots = append(slices.Clone(AllHumanoidSlots), FaceHumanoidSlots...)

// RigBoneMap is the canonical humanoid bone mapping detected for a rigged glTF document.
type RigBoneMap struct {
	DetectedConvention string            `json:"detectedConvention"`
	Bones              map[string]string `json:"bones"`
	CoreMappedCount    int               `json:"coreMappedCount"`
	FingerMappedCount  int               `json:"fingerMappedCount,omitempty"`
	MappedCount        int               `json:"mappedCount"`
	TotalJoints        int               `json:"totalJoints"`
	MissingCoreBones   []string          `json:"missingCoreBones,omitempty"`
	UnmappedBones      []string          `json:"unmappedBones,omitempty"`
	Confidence         float64           `json:"confidence"`
}

// RigBoneRename records one joint node renamed during RenameRigGLB.
type RigBoneRename struct {
	Slot      string `json:"slot"`
	NodeIndex int    `json:"nodeIndex"`
	From      string `json:"from"`
	To        string `json:"to"`
}

// RigRenameReport summarizes a cross-engine skeleton rename operation.
type RigRenameReport struct {
	SourceConvention string          `json:"sourceConvention"`
	TargetConvention string          `json:"targetConvention"`
	RenamedCount     int             `json:"renamedCount"`
	UnchangedCount   int             `json:"unchangedCount"`
	Renames          []RigBoneRename `json:"renames,omitempty"`
	BoneMap          RigBoneMap      `json:"boneMap"`
}

// RigPairEntry is one matched canonical humanoid bone pair between a source and target rig.
type RigPairEntry struct {
	Slot   string `json:"slot"`
	Source string `json:"source"`
	Target string `json:"target"`
	Core   bool   `json:"core"`
}

// RigScaleRatios holds target-to-source rest-pose proportion ratios for retargeting.
type RigScaleRatios struct {
	HipsHeightRatio     float64 `json:"hipsHeightRatio"`
	LeftArmLengthRatio  float64 `json:"leftArmLengthRatio"`
	RightArmLengthRatio float64 `json:"rightArmLengthRatio"`
	ArmLengthRatio      float64 `json:"armLengthRatio"`
	LeftLegLengthRatio  float64 `json:"leftLegLengthRatio"`
	RightLegLengthRatio float64 `json:"rightLegLengthRatio"`
	LegLengthRatio      float64 `json:"legLengthRatio"`
	SpineLengthRatio    float64 `json:"spineLengthRatio"`
}

// RigPairMap is the direct source-to-target retargeting dictionary between two rigged glTF documents.
type RigPairMap struct {
	SourceConvention string            `json:"sourceConvention"`
	TargetConvention string            `json:"targetConvention"`
	MatchedCount     int               `json:"matchedCount"`
	CoreMatchedCount int               `json:"coreMatchedCount"`
	BoneMap          map[string]string `json:"boneMap"`
	Pairs            []RigPairEntry    `json:"pairs"`
	MissingInTarget  []string          `json:"missingInTarget,omitempty"`
	MissingInSource  []string          `json:"missingInSource,omitempty"`
	MissingCoreBones []string          `json:"missingCoreBones,omitempty"`
	ScaleRatios      RigScaleRatios    `json:"scaleRatios"`
	SourceConfidence float64           `json:"sourceConfidence"`
	TargetConfidence float64           `json:"targetConfidence"`
}

// ValidRigConvention validates and normalizes a standard target convention name.
func ValidRigConvention(name string) (string, bool) {
	c := strings.ToLower(strings.TrimSpace(name))
	if slices.Contains(StandardRigConventions, c) {
		return c, true
	}
	return "", false
}

// StandardBoneName returns the exact standard joint name for a canonical slot in convention.
func StandardBoneName(convention, slot string) (string, bool) {
	tbl, ok := conventionTables[strings.ToLower(strings.TrimSpace(convention))]
	if !ok {
		return "", false
	}
	name, ok := tbl[slot]
	return name, ok
}

var conventionTables = map[string]map[string]string{
	RigConventionMixamo: {
		"hips":                  "mixamorig:Hips",
		"spine":                 "mixamorig:Spine",
		"chest":                 "mixamorig:Spine1",
		"upper_chest":           "mixamorig:Spine2",
		"neck":                  "mixamorig:Neck",
		"head":                  "mixamorig:Head",
		"shoulder_l":            "mixamorig:LeftShoulder",
		"shoulder_r":            "mixamorig:RightShoulder",
		"upper_arm_l":           "mixamorig:LeftArm",
		"upper_arm_r":           "mixamorig:RightArm",
		"lower_arm_l":           "mixamorig:LeftForeArm",
		"lower_arm_r":           "mixamorig:RightForeArm",
		"hand_l":                "mixamorig:LeftHand",
		"hand_r":                "mixamorig:RightHand",
		"upper_leg_l":           "mixamorig:LeftUpLeg",
		"upper_leg_r":           "mixamorig:RightUpLeg",
		"lower_leg_l":           "mixamorig:LeftLeg",
		"lower_leg_r":           "mixamorig:RightLeg",
		"foot_l":                "mixamorig:LeftFoot",
		"foot_r":                "mixamorig:RightFoot",
		"toe_l":                 "mixamorig:LeftToeBase",
		"toe_r":                 "mixamorig:RightToeBase",
		"thumb_proximal_l":      "mixamorig:LeftHandThumb1",
		"thumb_intermediate_l":  "mixamorig:LeftHandThumb2",
		"thumb_distal_l":        "mixamorig:LeftHandThumb3",
		"index_proximal_l":      "mixamorig:LeftHandIndex1",
		"index_intermediate_l":  "mixamorig:LeftHandIndex2",
		"index_distal_l":        "mixamorig:LeftHandIndex3",
		"middle_proximal_l":     "mixamorig:LeftHandMiddle1",
		"middle_intermediate_l": "mixamorig:LeftHandMiddle2",
		"middle_distal_l":       "mixamorig:LeftHandMiddle3",
		"ring_proximal_l":       "mixamorig:LeftHandRing1",
		"ring_intermediate_l":   "mixamorig:LeftHandRing2",
		"ring_distal_l":         "mixamorig:LeftHandRing3",
		"pinky_proximal_l":      "mixamorig:LeftHandPinky1",
		"pinky_intermediate_l":  "mixamorig:LeftHandPinky2",
		"pinky_distal_l":        "mixamorig:LeftHandPinky3",
		"thumb_proximal_r":      "mixamorig:RightHandThumb1",
		"thumb_intermediate_r":  "mixamorig:RightHandThumb2",
		"thumb_distal_r":        "mixamorig:RightHandThumb3",
		"index_proximal_r":      "mixamorig:RightHandIndex1",
		"index_intermediate_r":  "mixamorig:RightHandIndex2",
		"index_distal_r":        "mixamorig:RightHandIndex3",
		"middle_proximal_r":     "mixamorig:RightHandMiddle1",
		"middle_intermediate_r": "mixamorig:RightHandMiddle2",
		"middle_distal_r":       "mixamorig:RightHandMiddle3",
		"ring_proximal_r":       "mixamorig:RightHandRing1",
		"ring_intermediate_r":   "mixamorig:RightHandRing2",
		"ring_distal_r":         "mixamorig:RightHandRing3",
		"pinky_proximal_r":      "mixamorig:RightHandPinky1",
		"pinky_intermediate_r":  "mixamorig:RightHandPinky2",
		"pinky_distal_r":        "mixamorig:RightHandPinky3",
	},
	RigConventionUnreal: {
		"hips":                  "pelvis",
		"spine":                 "spine_01",
		"chest":                 "spine_02",
		"upper_chest":           "spine_03",
		"neck":                  "neck_01",
		"head":                  "head",
		"shoulder_l":            "clavicle_l",
		"shoulder_r":            "clavicle_r",
		"upper_arm_l":           "upperarm_l",
		"upper_arm_r":           "upperarm_r",
		"lower_arm_l":           "lowerarm_l",
		"lower_arm_r":           "lowerarm_r",
		"hand_l":                "hand_l",
		"hand_r":                "hand_r",
		"upper_leg_l":           "thigh_l",
		"upper_leg_r":           "thigh_r",
		"lower_leg_l":           "calf_l",
		"lower_leg_r":           "calf_r",
		"foot_l":                "foot_l",
		"foot_r":                "foot_r",
		"toe_l":                 "ball_l",
		"toe_r":                 "ball_r",
		"thumb_proximal_l":      "thumb_01_l",
		"thumb_intermediate_l":  "thumb_02_l",
		"thumb_distal_l":        "thumb_03_l",
		"index_proximal_l":      "index_01_l",
		"index_intermediate_l":  "index_02_l",
		"index_distal_l":        "index_03_l",
		"middle_proximal_l":     "middle_01_l",
		"middle_intermediate_l": "middle_02_l",
		"middle_distal_l":       "middle_03_l",
		"ring_proximal_l":       "ring_01_l",
		"ring_intermediate_l":   "ring_02_l",
		"ring_distal_l":         "ring_03_l",
		"pinky_proximal_l":      "pinky_01_l",
		"pinky_intermediate_l":  "pinky_02_l",
		"pinky_distal_l":        "pinky_03_l",
		"thumb_proximal_r":      "thumb_01_r",
		"thumb_intermediate_r":  "thumb_02_r",
		"thumb_distal_r":        "thumb_03_r",
		"index_proximal_r":      "index_01_r",
		"index_intermediate_r":  "index_02_r",
		"index_distal_r":        "index_03_r",
		"middle_proximal_r":     "middle_01_r",
		"middle_intermediate_r": "middle_02_r",
		"middle_distal_r":       "middle_03_r",
		"ring_proximal_r":       "ring_01_r",
		"ring_intermediate_r":   "ring_02_r",
		"ring_distal_r":         "ring_03_r",
		"pinky_proximal_r":      "pinky_01_r",
		"pinky_intermediate_r":  "pinky_02_r",
		"pinky_distal_r":        "pinky_03_r",
		"jaw":                   "FACIAL_C_Jaw",
		"eye_l":                 "FACIAL_L_Eye",
		"eye_r":                 "FACIAL_R_Eye",
	},
	RigConventionUnity: {
		"hips":                  "Hips",
		"spine":                 "Spine",
		"chest":                 "Chest",
		"upper_chest":           "UpperChest",
		"neck":                  "Neck",
		"head":                  "Head",
		"shoulder_l":            "LeftShoulder",
		"shoulder_r":            "RightShoulder",
		"upper_arm_l":           "LeftUpperArm",
		"upper_arm_r":           "RightUpperArm",
		"lower_arm_l":           "LeftLowerArm",
		"lower_arm_r":           "RightLowerArm",
		"hand_l":                "LeftHand",
		"hand_r":                "RightHand",
		"upper_leg_l":           "LeftUpperLeg",
		"upper_leg_r":           "RightUpperLeg",
		"lower_leg_l":           "LeftLowerLeg",
		"lower_leg_r":           "RightLowerLeg",
		"foot_l":                "LeftFoot",
		"foot_r":                "RightFoot",
		"toe_l":                 "LeftToes",
		"toe_r":                 "RightToes",
		"thumb_proximal_l":      "LeftThumbProximal",
		"thumb_intermediate_l":  "LeftThumbIntermediate",
		"thumb_distal_l":        "LeftThumbDistal",
		"index_proximal_l":      "LeftIndexProximal",
		"index_intermediate_l":  "LeftIndexIntermediate",
		"index_distal_l":        "LeftIndexDistal",
		"middle_proximal_l":     "LeftMiddleProximal",
		"middle_intermediate_l": "LeftMiddleIntermediate",
		"middle_distal_l":       "LeftMiddleDistal",
		"ring_proximal_l":       "LeftRingProximal",
		"ring_intermediate_l":   "LeftRingIntermediate",
		"ring_distal_l":         "LeftRingDistal",
		"pinky_proximal_l":      "LeftLittleProximal",
		"pinky_intermediate_l":  "LeftLittleIntermediate",
		"pinky_distal_l":        "LeftLittleDistal",
		"thumb_proximal_r":      "RightThumbProximal",
		"thumb_intermediate_r":  "RightThumbIntermediate",
		"thumb_distal_r":        "RightThumbDistal",
		"index_proximal_r":      "RightIndexProximal",
		"index_intermediate_r":  "RightIndexIntermediate",
		"index_distal_r":        "RightIndexDistal",
		"middle_proximal_r":     "RightMiddleProximal",
		"middle_intermediate_r": "RightMiddleIntermediate",
		"middle_distal_r":       "RightMiddleDistal",
		"ring_proximal_r":       "RightRingProximal",
		"ring_intermediate_r":   "RightRingIntermediate",
		"ring_distal_r":         "RightRingDistal",
		"pinky_proximal_r":      "RightLittleProximal",
		"pinky_intermediate_r":  "RightLittleIntermediate",
		"pinky_distal_r":        "RightLittleDistal",
		"jaw":                   "Jaw",
		"eye_l":                 "LeftEye",
		"eye_r":                 "RightEye",
	},
	RigConventionRigify: {
		"hips":                  "DEF-spine",
		"spine":                 "DEF-spine.001",
		"chest":                 "DEF-spine.002",
		"upper_chest":           "DEF-spine.003",
		"neck":                  "DEF-spine.004",
		"head":                  "DEF-spine.006",
		"shoulder_l":            "DEF-shoulder.L",
		"shoulder_r":            "DEF-shoulder.R",
		"upper_arm_l":           "DEF-upper_arm.L",
		"upper_arm_r":           "DEF-upper_arm.R",
		"lower_arm_l":           "DEF-forearm.L",
		"lower_arm_r":           "DEF-forearm.R",
		"hand_l":                "DEF-hand.L",
		"hand_r":                "DEF-hand.R",
		"upper_leg_l":           "DEF-thigh.L",
		"upper_leg_r":           "DEF-thigh.R",
		"lower_leg_l":           "DEF-shin.L",
		"lower_leg_r":           "DEF-shin.R",
		"foot_l":                "DEF-foot.L",
		"foot_r":                "DEF-foot.R",
		"toe_l":                 "DEF-toe.L",
		"toe_r":                 "DEF-toe.R",
		"thumb_proximal_l":      "DEF-thumb.01.L",
		"thumb_intermediate_l":  "DEF-thumb.02.L",
		"thumb_distal_l":        "DEF-thumb.03.L",
		"index_proximal_l":      "DEF-f_index.01.L",
		"index_intermediate_l":  "DEF-f_index.02.L",
		"index_distal_l":        "DEF-f_index.03.L",
		"middle_proximal_l":     "DEF-f_middle.01.L",
		"middle_intermediate_l": "DEF-f_middle.02.L",
		"middle_distal_l":       "DEF-f_middle.03.L",
		"ring_proximal_l":       "DEF-f_ring.01.L",
		"ring_intermediate_l":   "DEF-f_ring.02.L",
		"ring_distal_l":         "DEF-f_ring.03.L",
		"pinky_proximal_l":      "DEF-f_pinky.01.L",
		"pinky_intermediate_l":  "DEF-f_pinky.02.L",
		"pinky_distal_l":        "DEF-f_pinky.03.L",
		"thumb_proximal_r":      "DEF-thumb.01.R",
		"thumb_intermediate_r":  "DEF-thumb.02.R",
		"thumb_distal_r":        "DEF-thumb.03.R",
		"index_proximal_r":      "DEF-f_index.01.R",
		"index_intermediate_r":  "DEF-f_index.02.R",
		"index_distal_r":        "DEF-f_index.03.R",
		"middle_proximal_r":     "DEF-f_middle.01.R",
		"middle_intermediate_r": "DEF-f_middle.02.R",
		"middle_distal_r":       "DEF-f_middle.03.R",
		"ring_proximal_r":       "DEF-f_ring.01.R",
		"ring_intermediate_r":   "DEF-f_ring.02.R",
		"ring_distal_r":         "DEF-f_ring.03.R",
		"pinky_proximal_r":      "DEF-f_pinky.01.R",
		"pinky_intermediate_r":  "DEF-f_pinky.02.R",
		"pinky_distal_r":        "DEF-f_pinky.03.R",
	},
	RigConventionVRM: {
		"hips":                  "J_Bip_C_Hips",
		"spine":                 "J_Bip_C_Spine",
		"chest":                 "J_Bip_C_Chest",
		"upper_chest":           "J_Bip_C_UpperChest",
		"neck":                  "J_Bip_C_Neck",
		"head":                  "J_Bip_C_Head",
		"shoulder_l":            "J_Bip_L_Shoulder",
		"shoulder_r":            "J_Bip_R_Shoulder",
		"upper_arm_l":           "J_Bip_L_UpperArm",
		"upper_arm_r":           "J_Bip_R_UpperArm",
		"lower_arm_l":           "J_Bip_L_LowerArm",
		"lower_arm_r":           "J_Bip_R_LowerArm",
		"hand_l":                "J_Bip_L_Hand",
		"hand_r":                "J_Bip_R_Hand",
		"upper_leg_l":           "J_Bip_L_UpperLeg",
		"upper_leg_r":           "J_Bip_R_UpperLeg",
		"lower_leg_l":           "J_Bip_L_LowerLeg",
		"lower_leg_r":           "J_Bip_R_LowerLeg",
		"foot_l":                "J_Bip_L_Foot",
		"foot_r":                "J_Bip_R_Foot",
		"toe_l":                 "J_Bip_L_ToeBase",
		"toe_r":                 "J_Bip_R_ToeBase",
		"thumb_proximal_l":      "J_Bip_L_Thumb1",
		"thumb_intermediate_l":  "J_Bip_L_Thumb2",
		"thumb_distal_l":        "J_Bip_L_Thumb3",
		"index_proximal_l":      "J_Bip_L_Index1",
		"index_intermediate_l":  "J_Bip_L_Index2",
		"index_distal_l":        "J_Bip_L_Index3",
		"middle_proximal_l":     "J_Bip_L_Middle1",
		"middle_intermediate_l": "J_Bip_L_Middle2",
		"middle_distal_l":       "J_Bip_L_Middle3",
		"ring_proximal_l":       "J_Bip_L_Ring1",
		"ring_intermediate_l":   "J_Bip_L_Ring2",
		"ring_distal_l":         "J_Bip_L_Ring3",
		"pinky_proximal_l":      "J_Bip_L_Little1",
		"pinky_intermediate_l":  "J_Bip_L_Little2",
		"pinky_distal_l":        "J_Bip_L_Little3",
		"thumb_proximal_r":      "J_Bip_R_Thumb1",
		"thumb_intermediate_r":  "J_Bip_R_Thumb2",
		"thumb_distal_r":        "J_Bip_R_Thumb3",
		"index_proximal_r":      "J_Bip_R_Index1",
		"index_intermediate_r":  "J_Bip_R_Index2",
		"index_distal_r":        "J_Bip_R_Index3",
		"middle_proximal_r":     "J_Bip_R_Middle1",
		"middle_intermediate_r": "J_Bip_R_Middle2",
		"middle_distal_r":       "J_Bip_R_Middle3",
		"ring_proximal_r":       "J_Bip_R_Ring1",
		"ring_intermediate_r":   "J_Bip_R_Ring2",
		"ring_distal_r":         "J_Bip_R_Ring3",
		"pinky_proximal_r":      "J_Bip_R_Little1",
		"pinky_intermediate_r":  "J_Bip_R_Little2",
		"pinky_distal_r":        "J_Bip_R_Little3",
		"eye_l":                 "J_Adj_L_FaceEye",
		"eye_r":                 "J_Adj_R_FaceEye",
	},
}

// vrmBoneToSlot maps VRM 1.0 / 0.x camelCase humanoid bone names to canonical slots.
var VrmBoneToSlot = map[string]string{
	"hips":                    "hips",
	"spine":                   "spine",
	"chest":                   "chest",
	"upperChest":              "upper_chest",
	"neck":                    "neck",
	"head":                    "head",
	"jaw":                     "jaw",
	"leftEye":                 "eye_l",
	"rightEye":                "eye_r",
	"leftShoulder":            "shoulder_l",
	"rightShoulder":           "shoulder_r",
	"leftUpperArm":            "upper_arm_l",
	"rightUpperArm":           "upper_arm_r",
	"leftLowerArm":            "lower_arm_l",
	"rightLowerArm":           "lower_arm_r",
	"leftHand":                "hand_l",
	"rightHand":               "hand_r",
	"leftUpperLeg":            "upper_leg_l",
	"rightUpperLeg":           "upper_leg_r",
	"leftLowerLeg":            "lower_leg_l",
	"rightLowerLeg":           "lower_leg_r",
	"leftFoot":                "foot_l",
	"rightFoot":               "foot_r",
	"leftToes":                "toe_l",
	"rightToes":               "toe_r",
	"leftThumbMetacarpal":     "thumb_proximal_l",
	"leftThumbProximal":       "thumb_proximal_l",
	"leftThumbIntermediate":   "thumb_intermediate_l",
	"leftThumbDistal":         "thumb_distal_l",
	"leftIndexProximal":       "index_proximal_l",
	"leftIndexIntermediate":   "index_intermediate_l",
	"leftIndexDistal":         "index_distal_l",
	"leftMiddleProximal":      "middle_proximal_l",
	"leftMiddleIntermediate":  "middle_intermediate_l",
	"leftMiddleDistal":        "middle_distal_l",
	"leftRingProximal":        "ring_proximal_l",
	"leftRingIntermediate":    "ring_intermediate_l",
	"leftRingDistal":          "ring_distal_l",
	"leftLittleProximal":      "pinky_proximal_l",
	"leftLittleIntermediate":  "pinky_intermediate_l",
	"leftLittleDistal":        "pinky_distal_l",
	"rightThumbMetacarpal":    "thumb_proximal_r",
	"rightThumbProximal":      "thumb_proximal_r",
	"rightThumbIntermediate":  "thumb_intermediate_r",
	"rightThumbDistal":        "thumb_distal_r",
	"rightIndexProximal":      "index_proximal_r",
	"rightIndexIntermediate":  "index_intermediate_r",
	"rightIndexDistal":        "index_distal_r",
	"rightMiddleProximal":     "middle_proximal_r",
	"rightMiddleIntermediate": "middle_intermediate_r",
	"rightMiddleDistal":       "middle_distal_r",
	"rightRingProximal":       "ring_proximal_r",
	"rightRingIntermediate":   "ring_intermediate_r",
	"rightRingDistal":         "ring_distal_r",
	"rightLittleProximal":     "pinky_proximal_r",
	"rightLittleIntermediate": "pinky_intermediate_r",
	"rightLittleDistal":       "pinky_distal_r",
}

type skeletonGraph struct {
	joints    []int
	jointSet  map[int]bool
	parent    map[int]int   // joint nodeIndex -> nearest ancestor joint nodeIndex (-1 if root)
	children  map[int][]int // joint nodeIndex -> direct descendant joint nodeIndices
	positions map[int]math3d.Vec3
	names     map[int]string
}

func buildSkeletonGraph(doc *gltf.Document) (*skeletonGraph, error) {
	if doc == nil {
		return nil, errors.New("retargetmap: nil glTF document")
	}
	if len(doc.Skins) == 0 {
		return nil, errors.New("retargetmap: document has no skinned skeleton")
	}
	_ = doc.ComputeWorldMatrices()

	g := &skeletonGraph{
		jointSet:  make(map[int]bool),
		parent:    make(map[int]int),
		children:  make(map[int][]int),
		positions: make(map[int]math3d.Vec3),
		names:     make(map[int]string),
	}
	for _, skin := range doc.Skins {
		for _, j := range skin.Joints {
			if j < 0 || j >= len(doc.Nodes) || g.jointSet[j] {
				continue
			}
			g.jointSet[j] = true
			g.joints = append(g.joints, j)
		}
	}
	if len(g.joints) == 0 {
		return nil, errors.New("retargetmap: skeleton has no joints")
	}
	sort.Ints(g.joints)

	for _, j := range g.joints {
		n := doc.Nodes[j]
		g.names[j] = n.Name
		g.positions[j] = math3d.Vec3{X: n.WorldMatrix[12], Y: n.WorldMatrix[13], Z: n.WorldMatrix[14]}
		p := n.Parent
		for p >= 0 && p < len(doc.Nodes) && !g.jointSet[p] {
			p = doc.Nodes[p].Parent
		}
		if p >= 0 && g.jointSet[p] && p != j {
			g.parent[j] = p
			g.children[p] = append(g.children[p], j)
		} else {
			g.parent[j] = -1
		}
	}
	for _, j := range g.joints {
		sort.Ints(g.children[j])
	}
	return g, nil
}

func (g *skeletonGraph) isDescendant(ancestor, node int) bool {
	cur := g.parent[node]
	for steps := 0; cur >= 0 && steps <= len(g.joints); steps++ {
		if cur == ancestor {
			return true
		}
		cur = g.parent[cur]
	}
	return false
}

// DetectRigBoneMap inspects doc's skeleton, detects its naming convention, and maps its joints to canonical humanoid slots.
func DetectRigBoneMap(doc *gltf.Document) (RigBoneMap, error) {
	bm, _, err := detectRigBoneMapWithNodes(doc)
	return bm, err
}

func detectRigBoneMapWithNodes(doc *gltf.Document) (RigBoneMap, map[string]int, error) {
	g, err := buildSkeletonGraph(doc)
	if err != nil {
		return RigBoneMap{}, nil, err
	}

	slotToNode := make(map[string]int)
	nodeToSlot := make(map[int]string)

	assign := func(slot string, node int) bool {
		if _, exists := slotToNode[slot]; exists {
			return false
		}
		if _, used := nodeToSlot[node]; used {
			return false
		}
		slotToNode[slot] = node
		nodeToSlot[node] = slot
		return true
	}

	// Pass 1: VRM extension explicit humanoid bone bindings.
	hasVRMExt := applyVRMExtensionBindings(doc, g, assign)
	// Pass 1b: VRM 1.0 thumb names, which name the thumb's bones one step further out than Unity's and VRM 0.x's.
	applyVRM1ThumbNames(g, assign)

	// Score conventions from joint names.
	detectedConv, convScore := detectConvention(g, hasVRMExt)

	// Pass 2: Exact convention table matching (detected convention first, then others).
	convOrder := make([]string, 0, len(StandardRigConventions))
	if detectedConv != RigConventionCustom {
		convOrder = append(convOrder, detectedConv)
	}
	for _, c := range StandardRigConventions {
		if c != detectedConv {
			convOrder = append(convOrder, c)
		}
	}
	for _, conv := range convOrder {
		applyConventionExact(g, conv, assign)
	}

	// Pass 3: Normalized name heuristics for custom/mixed naming conventions.
	applyNameHeuristics(g, assign)

	// Pass 4: Hierarchy topology and spatial symmetry fallback for remaining unmapped core bones.
	applyTopologyFallback(g, slotToNode, assign)

	// Re-evaluate detected convention if VRM extension was not present and custom matched nothing.
	if detectedConv == RigConventionCustom && convScore == 0 && hasVRMExt {
		detectedConv = RigConventionVRM
	}

	bones := make(map[string]string, len(slotToNode))
	for _, slot := range MappedHumanoidSlots {
		if node, ok := slotToNode[slot]; ok {
			bones[slot] = g.names[node]
		}
	}

	var missingCore []string
	coreMapped := 0
	for _, slot := range CoreHumanoidSlots {
		if _, ok := slotToNode[slot]; ok {
			coreMapped++
		} else {
			missingCore = append(missingCore, slot)
		}
	}
	fingerMapped := 0
	for _, slot := range FingerHumanoidSlots {
		if _, ok := slotToNode[slot]; ok {
			fingerMapped++
		}
	}

	var unmapped []string
	for _, j := range g.joints {
		if _, ok := nodeToSlot[j]; !ok {
			name := g.names[j]
			if name == "" {
				name = fmt.Sprintf("node_%d", j)
			}
			unmapped = append(unmapped, name)
		}
	}

	confidence := computeRigConfidence(g, slotToNode, coreMapped, detectedConv)

	return RigBoneMap{
		DetectedConvention: detectedConv,
		Bones:              bones,
		CoreMappedCount:    coreMapped,
		FingerMappedCount:  fingerMapped,
		MappedCount:        len(bones),
		TotalJoints:        len(g.joints),
		MissingCoreBones:   missingCore,
		UnmappedBones:      unmapped,
		Confidence:         confidence,
	}, slotToNode, nil
}

func applyVRMExtensionBindings(doc *gltf.Document, g *skeletonGraph, assign func(string, int) bool) bool {
	if doc == nil || len(doc.Extensions) == 0 {
		return false
	}
	found := false
	if raw := doc.Extensions["VRMC_vrm"]; len(raw) > 0 {
		var ext struct {
			Humanoid struct {
				HumanBones map[string]struct {
					Node *int `json:"node"`
				} `json:"humanBones"`
			} `json:"humanoid"`
		}
		if json.Unmarshal(raw, &ext) == nil && len(ext.Humanoid.HumanBones) > 0 {
			found = true
			keys := make([]string, 0, len(ext.Humanoid.HumanBones))
			for k := range ext.Humanoid.HumanBones {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				entry := ext.Humanoid.HumanBones[k]
				if entry.Node == nil || !g.jointSet[*entry.Node] {
					continue
				}
				slot, ok := vrm1ThumbSlots[k]
				if !ok {
					slot, ok = VrmBoneToSlot[k]
				}
				if ok {
					assign(slot, *entry.Node)
				}
			}
		}
	}
	if raw := doc.Extensions["VRM"]; len(raw) > 0 {
		var ext struct {
			Humanoid struct {
				HumanBones []struct {
					Bone string `json:"bone"`
					Node int    `json:"node"`
				} `json:"humanBones"`
			} `json:"humanoid"`
		}
		if json.Unmarshal(raw, &ext) == nil && len(ext.Humanoid.HumanBones) > 0 {
			found = true
			for _, hb := range ext.Humanoid.HumanBones {
				if !g.jointSet[hb.Node] {
					continue
				}
				if slot, ok := VrmBoneToSlot[hb.Bone]; ok {
					assign(slot, hb.Node)
				}
			}
		}
	}
	return found
}

// vrm1ThumbSlots maps VRM 1.0's thumb bones to canonical slots. VRM 1.0 names the thumb's bones metacarpal, proximal and distal where VRM 0.x and Unity name them proximal, intermediate and distal, so its thumbProximal is the canonical intermediate bone, not the proximal one VrmBoneToSlot gives VRM 0.x's thumbProximal.
var vrm1ThumbSlots = map[string]string{
	"leftThumbMetacarpal":  "thumb_proximal_l",
	"leftThumbProximal":    "thumb_intermediate_l",
	"leftThumbDistal":      "thumb_distal_l",
	"rightThumbMetacarpal": "thumb_proximal_r",
	"rightThumbProximal":   "thumb_intermediate_r",
	"rightThumbDistal":     "thumb_distal_r",
}

// applyVRM1ThumbNames maps the thumb joints of a side whose thumb has a metacarpal joint, named after VRM 1.0's bones in either case (leftThumbMetacarpal, LeftThumbMetacarpal), by vrm1ThumbSlots, before Unity's table would take its ThumbProximal for the proximal bone.
func applyVRM1ThumbNames(g *skeletonGraph, assign func(string, int) bool) {
	phalanx := map[string]string{"metacarpal": "proximal", "proximal": "intermediate", "distal": "distal"}
	type thumb struct {
		node    int
		side, p string
	}
	var thumbs []thumb
	metacarpal := map[string]bool{}
	for _, j := range g.joints {
		side, core := ExtractSide(TokenizeBoneName(g.names[j]))
		if side == "" || len(core) != 2 || core[0] != "thumb" || phalanx[core[1]] == "" {
			continue
		}
		thumbs = append(thumbs, thumb{j, side, core[1]})
		if core[1] == "metacarpal" {
			metacarpal[side] = true
		}
	}
	for _, th := range thumbs {
		if metacarpal[th.side] {
			assign("thumb_"+phalanx[th.p]+"_"+th.side, th.node)
		}
	}
}

func detectConvention(g *skeletonGraph, hasVRMExt bool) (string, int) {
	scores := map[string]int{
		RigConventionMixamo: 0,
		RigConventionUnreal: 0,
		RigConventionUnity:  0,
		RigConventionRigify: 0,
		RigConventionVRM:    0,
	}

	// Build lowercase lookup per convention.
	rev := make(map[string]map[string]string, len(StandardRigConventions))
	for _, conv := range StandardRigConventions {
		m := make(map[string]string, len(conventionTables[conv]))
		for slot, name := range conventionTables[conv] {
			m[strings.ToLower(name)] = slot
		}
		rev[conv] = m
	}

	for _, j := range g.joints {
		raw := g.names[j]
		low := strings.ToLower(strings.TrimSpace(raw))
		if low == "" {
			continue
		}
		// Exact table match (case-sensitive gets extra weight so Unity "Hips" beats Unreal "pelvis" ambiguities).
		for _, conv := range StandardRigConventions {
			if slot, ok := rev[conv][low]; ok {
				scores[conv] += 4
				if conventionTables[conv][slot] == raw {
					scores[conv] += 2
				}
			}
		}
		// Prefix & strong pattern signals.
		if hasMixamoPrefix(low) {
			scores[RigConventionMixamo] += 3
		}
		if strings.HasPrefix(low, "j_bip_") {
			scores[RigConventionVRM] += 3
		}
		if strings.HasPrefix(low, "def-") {
			scores[RigConventionRigify] += 3
		}
		if low == "pelvis" || low == "spine_01" || low == "clavicle_l" || low == "calf_l" || low == "ball_l" {
			scores[RigConventionUnreal] += 2
		}
	}

	if hasVRMExt {
		scores[RigConventionVRM] += 12
	}

	bestConv := RigConventionCustom
	bestScore := 0
	for _, conv := range StandardRigConventions {
		if scores[conv] > bestScore {
			bestScore = scores[conv]
			bestConv = conv
		}
	}

	// Require at least 3 matched bones (~12 points) to claim a standard convention.
	if bestScore < 12 {
		return RigConventionCustom, bestScore
	}
	return bestConv, bestScore
}

func hasMixamoPrefix(low string) bool {
	if !strings.HasPrefix(low, "mixamorig") {
		return false
	}
	rest := low[len("mixamorig"):]
	for len(rest) > 0 && rest[0] >= '0' && rest[0] <= '9' {
		rest = rest[1:]
	}
	return len(rest) > 0 && (rest[0] == ':' || rest[0] == '_' || rest[0] == '-' || (rest[0] >= 'a' && rest[0] <= 'z'))
}

func stripMixamoPrefix(name string) string {
	low := strings.ToLower(name)
	if !strings.HasPrefix(low, "mixamorig") {
		return name
	}
	i := len("mixamorig")
	for i < len(name) && name[i] >= '0' && name[i] <= '9' {
		i++
	}
	if i < len(name) && (name[i] == ':' || name[i] == '_' || name[i] == '-') {
		i++
	}
	return name[i:]
}

func applyConventionExact(g *skeletonGraph, conv string, assign func(string, int) bool) {
	tbl := conventionTables[conv]
	// Map lowercase target name -> slot.
	rev := make(map[string]string, len(tbl))
	for _, slot := range MappedHumanoidSlots {
		if name, ok := tbl[slot]; ok {
			rev[strings.ToLower(name)] = slot
		}
	}
	// First pass: exact match.
	for _, j := range g.joints {
		low := strings.ToLower(strings.TrimSpace(g.names[j]))
		if slot, ok := rev[low]; ok {
			assign(slot, j)
		}
	}
	// Second pass for Mixamo variant prefixes (mixamorig1:Hips, mixamorig_Hips, mixamorigHips).
	if conv == RigConventionMixamo {
		for _, j := range g.joints {
			raw := strings.TrimSpace(g.names[j])
			if !hasMixamoPrefix(strings.ToLower(raw)) {
				continue
			}
			stripped := "mixamorig:" + stripMixamoPrefix(raw)
			if slot, ok := rev[strings.ToLower(stripped)]; ok {
				assign(slot, j)
			}
		}
	}
}

// isAuxiliaryBone returns true for twist, corrective, IK, or control bones that should not be mapped as primary deform joints.
func IsAuxiliaryBone(tokens []string) bool {
	for _, t := range tokens {
		switch t {
		case "twist", "ik", "pole", "target", "ctrl", "control", "mch", "org", "wgt", "helper", "corrective", "end", "nub", "leaf":
			return true
		}
	}
	return false
}

func TokenizeBoneName(name string) []string {
	// Strip common rig prefixes before tokenizing.
	s := strings.TrimSpace(name)
	low := strings.ToLower(s)
	if hasMixamoPrefix(low) {
		s = stripMixamoPrefix(s)
	}
	for _, pfx := range []string{"def-", "def_", "j_bip_", "cc_base_", "bip01_", "bip001_", "bip01 ", "bip001 ", "character1_", "armature|", "valvebiped."} {
		if strings.HasPrefix(strings.ToLower(s), pfx) {
			s = s[len(pfx):]
			break
		}
	}

	var tokens []string
	var cur []rune
	flush := func() {
		if len(cur) > 0 {
			tokens = append(tokens, strings.ToLower(string(cur)))
			cur = cur[:0]
		}
	}

	runes := []rune(s)
	for i, r := range runes {
		if r == '_' || r == '-' || r == '.' || r == ':' || r == '/' || r == '|' || unicode.IsSpace(r) {
			flush()
			continue
		}
		if len(cur) > 0 {
			prev := cur[len(cur)-1]
			if unicode.IsLower(prev) && unicode.IsUpper(r) {
				flush()
			} else if unicode.IsLetter(prev) && unicode.IsDigit(r) {
				flush()
			} else if unicode.IsDigit(prev) && unicode.IsLetter(r) {
				flush()
			} else if i+1 < len(runes) && unicode.IsUpper(prev) && unicode.IsUpper(r) && unicode.IsLower(runes[i+1]) {
				flush()
			}
		}
		cur = append(cur, r)
	}
	flush()
	return tokens
}

func ExtractSide(tokens []string) (side string, core []string) {
	for i, t := range tokens {
		isBoundary := i == 0 || i == len(tokens)-1 || (i == len(tokens)-2 && isNumericToken(tokens[len(tokens)-1]))
		switch {
		case t == "left" || t == "lt" || (t == "l" && isBoundary):
			if side == "" {
				side = "l"
				continue
			}
		case t == "right" || t == "rt" || (t == "r" && isBoundary):
			if side == "" {
				side = "r"
				continue
			}
		case t == "c" && i == 0:
			continue
		}
		core = append(core, t)
	}
	return side, core
}

func isNumericToken(t string) bool {
	if t == "" {
		return false
	}
	for _, r := range t {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return true
}

func ClassifyTokens(tokens []string) string {
	if len(tokens) == 0 || IsAuxiliaryBone(tokens) {
		return ""
	}
	side, core := ExtractSide(tokens)
	if len(core) == 0 {
		return ""
	}
	joined := strings.Join(core, "_")

	// Finger classification first (when sided).
	if side == "l" || side == "r" {
		if slot := ClassifyFinger(core, side); slot != "" {
			return slot
		}
	}

	// Center bones (no side).
	if side == "" {
		switch joined {
		case "hips", "hip", "pelvis", "cog", "root_hips", "spine_base":
			return "hips"
		case "spine", "spine_0", "spine_00", "spine_1", "spine_01", "waist", "abdomen", "lower_spine":
			return "spine"
		case "chest", "spine_2", "spine_02", "thorax", "ribcage", "torso", "mid_spine":
			return "chest"
		case "upper_chest", "upperchest", "spine_3", "spine_03", "chest_2", "chest_02", "chest_upper", "upper_torso":
			return "upper_chest"
		case "neck", "neck_1", "neck_01", "spine_4", "spine_04":
			return "neck"
		case "head", "skull", "cranium", "spine_6", "spine_06":
			return "head"
		case "jaw", "jaw_01", "lower_jaw", "mandible":
			return "jaw"
		}
		return ""
	}

	// Sided limb bones.
	switch joined {
	case "shoulder", "clavicle", "collar", "collarbone":
		return "shoulder_" + side
	case "upper_arm", "upperarm", "up_arm", "uparm", "arm", "humerus", "bicep":
		return "upper_arm_" + side
	case "lower_arm", "lowerarm", "fore_arm", "forearm", "elbow", "ulna", "radius":
		return "lower_arm_" + side
	case "hand", "wrist", "palm":
		return "hand_" + side
	case "upper_leg", "upperleg", "up_leg", "upleg", "thigh", "femur", "hip":
		return "upper_leg_" + side
	case "lower_leg", "lowerleg", "calf", "shin", "knee", "tibia", "leg":
		return "lower_leg_" + side
	case "foot", "ankle":
		return "foot_" + side
	case "toe", "toes", "toe_base", "toebase", "ball", "foot_toe", "foot_ball":
		return "toe_" + side
	case "eye", "eyeball", "eye_ball":
		return "eye_" + side
	}
	return ""
}

func ClassifyFinger(core []string, side string) string {
	finger := ""
	phalanx := ""
	for _, t := range core {
		switch t {
		case "thumb":
			finger = "thumb"
		case "index":
			finger = "index"
		case "middle", "mid":
			if finger == "" {
				finger = "middle"
			} else {
				phalanx = "intermediate"
			}
		case "ring":
			finger = "ring"
		case "pinky", "little":
			finger = "pinky"
		case "1", "01", "proximal", "prox", "metacarpal":
			phalanx = "proximal"
		case "2", "02", "intermediate", "inter", "medial":
			phalanx = "intermediate"
		case "3", "03", "distal", "dist", "tip":
			phalanx = "distal"
		}
	}
	if finger == "" || phalanx == "" {
		return ""
	}
	return finger + "_" + phalanx + "_" + side
}

func applyNameHeuristics(g *skeletonGraph, assign func(string, int) bool) {
	for _, j := range g.joints {
		tokens := TokenizeBoneName(g.names[j])
		if slot := ClassifyTokens(tokens); slot != "" {
			assign(slot, j)
		}
	}
}

// applyTopologyFallback infers unmapped core slots from skeleton hierarchy and 3D rest positions.
func applyTopologyFallback(g *skeletonGraph, slotToNode map[string]int, assign func(string, int) bool) {
	// 1. Find hips if unmapped: prefer a branching joint with >= 3 children (spine + 2 legs), else highest-degree root.
	hips, hasHips := slotToNode["hips"]
	if !hasHips {
		best := -1
		bestScore := -1
		for _, j := range g.joints {
			kids := g.children[j]
			if len(kids) >= 3 {
				score := 10 + len(kids)
				if g.parent[j] < 0 {
					score += 5
				}
				if score > bestScore {
					bestScore = score
					best = j
				}
			}
		}
		if best < 0 {
			// Fallback to root with most descendants.
			for _, j := range g.joints {
				if g.parent[j] < 0 {
					d := countDescendants(g, j)
					if d > bestScore {
						bestScore = d
						best = j
					}
				}
			}
		}
		if best >= 0 && assign("hips", best) {
			hips = best
			hasHips = true
		}
	}
	if !hasHips {
		return
	}

	hipsPos := g.positions[hips]

	// Determine left X sign from already-mapped sided joints (default +X is left in glTF +Z-forward).
	leftSign := float32(1)
	for _, pair := range [][2]string{{"upper_arm_l", "upper_arm_r"}, {"upper_leg_l", "upper_leg_r"}, {"hand_l", "hand_r"}, {"foot_l", "foot_r"}} {
		lNode, okL := slotToNode[pair[0]]
		rNode, okR := slotToNode[pair[1]]
		if okL && okR {
			if g.positions[lNode].X < g.positions[rNode].X {
				leftSign = -1
			} else {
				leftSign = 1
			}
			break
		}
	}

	// 2. Partition hips' children into upward spine branch and downward/lateral leg branches.
	var legRoots []int
	spineStart := -1
	bestSpineY := float32(-math.MaxFloat32)
	for _, c := range g.children[hips] {
		cp := g.positions[c]
		dx := math.Abs(float64(cp.X - hipsPos.X))
		dy := float64(cp.Y - hipsPos.Y)
		if dy >= -0.02 && dx <= 0.08 {
			if cp.Y > bestSpineY {
				bestSpineY = cp.Y
				spineStart = c
			}
		} else if dx > 0.02 || dy < -0.02 {
			legRoots = append(legRoots, c)
		}
	}

	// 3. Walk central spine chain upward from spineStart, skipping auxiliary bones (IK/twist/control).
	var spineChain []int
	cur := spineStart
	for cur >= 0 {
		spineChain = append(spineChain, cur)
		next := -1
		bestY := float32(-math.MaxFloat32)
		for _, c := range g.children[cur] {
			if IsAuxiliaryBone(TokenizeBoneName(g.names[c])) {
				continue
			}
			cp := g.positions[c]
			dx := math.Abs(float64(cp.X - hipsPos.X))
			if dx <= 0.08 && cp.Y >= g.positions[cur].Y-0.02 {
				if cp.Y > bestY {
					bestY = cp.Y
					next = c
				}
			}
		}
		cur = next
	}

	// Map spine chain nodes to spine, chest, upper_chest, neck, head.
	if len(spineChain) > 0 {
		switch len(spineChain) {
		case 1:
			assign("spine", spineChain[0])
		case 2:
			assign("spine", spineChain[0])
			assign("head", spineChain[1])
		case 3:
			assign("spine", spineChain[0])
			assign("chest", spineChain[1])
			assign("head", spineChain[2])
		case 4:
			assign("spine", spineChain[0])
			assign("chest", spineChain[1])
			assign("neck", spineChain[2])
			assign("head", spineChain[3])
		default:
			assign("spine", spineChain[0])
			assign("chest", spineChain[1])
			assign("upper_chest", spineChain[2])
			assign("neck", spineChain[len(spineChain)-2])
			assign("head", spineChain[len(spineChain)-1])
		}
	}

	// 4. Find arm roots branching laterally off upper_chest, chest, or spine.
	var armParent int = -1
	for _, s := range []string{"upper_chest", "chest", "spine"} {
		if n, ok := slotToNode[s]; ok {
			if lateralChildren(g, n, hipsPos.X) >= 2 {
				armParent = n
				break
			}
		}
	}
	if armParent >= 0 {
		var armRoots []int
		for _, c := range g.children[armParent] {
			if math.Abs(float64(g.positions[c].X-hipsPos.X)) > 0.04 {
				armRoots = append(armRoots, c)
			}
		}
		if len(armRoots) >= 2 {
			leftRoot, rightRoot := pickLeftRight(g, armRoots, hipsPos.X, leftSign)
			assignArmChain(g, leftRoot, "l", assign)
			assignArmChain(g, rightRoot, "r", assign)
		}
	}

	// 5. Assign leg chains from hips' leg roots, or from the legs already known: a skirt's chains also hang from the hips, farther out than the legs.
	if len(legRoots) >= 2 {
		leftLeg, rightLeg := pickLeftRight(g, legRoots, hipsPos.X, leftSign)
		if n, ok := slotToNode["upper_leg_l"]; ok {
			leftLeg = n
		}
		if n, ok := slotToNode["upper_leg_r"]; ok {
			rightLeg = n
		}
		assignLegChain(g, leftLeg, "l", assign)
		assignLegChain(g, rightLeg, "r", assign)
	}
}

func countDescendants(g *skeletonGraph, root int) int {
	n := 0
	stack := slices.Clone(g.children[root])
	for len(stack) > 0 {
		top := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		n++
		stack = append(stack, g.children[top]...)
	}
	return n
}

func lateralChildren(g *skeletonGraph, node int, centerX float32) int {
	count := 0
	for _, c := range g.children[node] {
		if math.Abs(float64(g.positions[c].X-centerX)) > 0.04 {
			count++
		}
	}
	return count
}

func pickLeftRight(g *skeletonGraph, nodes []int, centerX, leftSign float32) (leftNode, rightNode int) {
	leftNode, rightNode = -1, -1
	bestL, bestR := float32(-math.MaxFloat32), float32(-math.MaxFloat32)
	for _, n := range nodes {
		dx := (g.positions[n].X - centerX) * leftSign
		if dx > bestL {
			bestL = dx
			leftNode = n
		}
		if -dx > bestR {
			bestR = -dx
			rightNode = n
		}
	}
	if leftNode == rightNode {
		return -1, -1
	}
	return leftNode, rightNode
}

func longestChain(g *skeletonGraph, start int, maxLen int) []int {
	if start < 0 || maxLen <= 0 {
		return nil
	}
	chain := []int{start}
	cur := start
	for len(chain) < maxLen {
		kids := g.children[cur]
		if len(kids) == 0 {
			break
		}
		best := kids[0]
		bestDepth := countDescendants(g, best)
		for _, k := range kids[1:] {
			if d := countDescendants(g, k); d > bestDepth {
				bestDepth = d
				best = k
			}
		}
		chain = append(chain, best)
		cur = best
	}
	return chain
}

func assignArmChain(g *skeletonGraph, root int, side string, assign func(string, int) bool) {
	if root < 0 {
		return
	}
	chain := longestChain(g, root, 4)
	switch len(chain) {
	case 4:
		assign("shoulder_"+side, chain[0])
		assign("upper_arm_"+side, chain[1])
		assign("lower_arm_"+side, chain[2])
		assign("hand_"+side, chain[3])
	case 3:
		assign("upper_arm_"+side, chain[0])
		assign("lower_arm_"+side, chain[1])
		assign("hand_"+side, chain[2])
	case 2:
		assign("upper_arm_"+side, chain[0])
		assign("lower_arm_"+side, chain[1])
	case 1:
		assign("upper_arm_"+side, chain[0])
	}
}

func assignLegChain(g *skeletonGraph, root int, side string, assign func(string, int) bool) {
	if root < 0 {
		return
	}
	chain := longestChain(g, root, 4)
	slots := []string{"upper_leg_" + side, "lower_leg_" + side, "foot_" + side, "toe_" + side}
	for i := 0; i < len(chain) && i < len(slots); i++ {
		assign(slots[i], chain[i])
	}
}

func computeRigConfidence(g *skeletonGraph, slotToNode map[string]int, coreMapped int, detectedConv string) float64 {
	if len(CoreHumanoidSlots) == 0 {
		return 0
	}
	coreFrac := float64(coreMapped) / float64(len(CoreHumanoidSlots))

	// Check expected ancestor-descendant topology pairs.
	checks := [][2]string{
		{"hips", "spine"},
		{"spine", "chest"},
		{"chest", "head"},
		{"hips", "head"},
		{"upper_arm_l", "lower_arm_l"},
		{"lower_arm_l", "hand_l"},
		{"upper_arm_r", "lower_arm_r"},
		{"lower_arm_r", "hand_r"},
		{"hips", "upper_leg_l"},
		{"upper_leg_l", "lower_leg_l"},
		{"lower_leg_l", "foot_l"},
		{"hips", "upper_leg_r"},
		{"upper_leg_r", "lower_leg_r"},
		{"lower_leg_r", "foot_r"},
	}
	topoTotal, topoPass := 0, 0
	for _, pair := range checks {
		a, okA := slotToNode[pair[0]]
		b, okB := slotToNode[pair[1]]
		if okA && okB {
			topoTotal++
			if g.isDescendant(a, b) {
				topoPass++
			}
		}
	}
	topoFrac := 1.0
	if topoTotal > 0 {
		topoFrac = float64(topoPass) / float64(topoTotal)
	} else if coreMapped == 0 {
		topoFrac = 0
	}

	convBonus := 0.0
	if detectedConv != RigConventionCustom && coreMapped > 0 {
		convBonus = 0.05
	}

	score := 0.70*coreFrac + 0.25*topoFrac + convBonus
	if coreMapped == 0 {
		score = 0
	}
	if score > 1 {
		score = 1
	}
	if score < 0 {
		score = 0
	}
	return Round4(score)
}

// RenameRigGLB detects the humanoid skeleton in glb and renames all mapped joint nodes to targetConvention, preserving all meshes, skins, inverse-bind matrices, animations, weights, and unmapped bones.
func RenameRigGLB(glb []byte, targetConvention string) ([]byte, RigRenameReport, error) {
	conv, ok := ValidRigConvention(targetConvention)
	if !ok {
		return nil, RigRenameReport{}, fmt.Errorf("retargetmap: unknown target convention %q (want one of %s)", targetConvention, strings.Join(StandardRigConventions, ", "))
	}
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, RigRenameReport{}, fmt.Errorf("retargetmap: load glb: %w", err)
	}
	bm, slotToNode, err := detectRigBoneMapWithNodes(doc)
	if err != nil {
		return nil, RigRenameReport{}, err
	}
	if bm.MappedCount == 0 {
		return nil, RigRenameReport{}, errors.New("retargetmap: no humanoid bones detected to rename")
	}

	nodeRenames := make(map[int]string, len(slotToNode))
	var renames []RigBoneRename
	unchanged := 0
	for _, slot := range MappedHumanoidSlots {
		nodeIdx, mapped := slotToNode[slot]
		if !mapped {
			continue
		}
		targetName, ok := StandardBoneName(conv, slot)
		if !ok {
			continue
		}
		oldName := doc.Nodes[nodeIdx].Name
		if oldName == targetName {
			unchanged++
			continue
		}
		nodeRenames[nodeIdx] = targetName
		renames = append(renames, RigBoneRename{
			Slot:      slot,
			NodeIndex: nodeIdx,
			From:      oldName,
			To:        targetName,
		})
	}

	outGLB, err := RenameGLBNodes(glb, nodeRenames)
	if err != nil {
		return nil, RigRenameReport{}, err
	}

	rep := RigRenameReport{
		SourceConvention: bm.DetectedConvention,
		TargetConvention: conv,
		RenamedCount:     len(renames),
		UnchangedCount:   unchanged,
		Renames:          renames,
		BoneMap:          bm,
	}
	return outGLB, rep, nil
}

// renameGLBNodes rewrites only nodes[idx].name in the GLB JSON chunk, keeping all other JSON fields and the BIN chunk verbatim.
func RenameGLBNodes(glb []byte, renames map[int]string) ([]byte, error) {
	const (
		glbMagic     = 0x46546C67 // "glTF"
		chunkJSON    = 0x4E4F534A // "JSON"
		chunkBIN     = 0x004E4942 // "BIN\0"
		headerLength = 12
	)
	if len(glb) < 20 || binary.LittleEndian.Uint32(glb[0:4]) != glbMagic || binary.LittleEndian.Uint32(glb[16:20]) != chunkJSON {
		return nil, errors.New("retargetmap: not a valid binary glTF (.glb) with a JSON chunk")
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	if 20+jLen > len(glb) {
		return nil, errors.New("retargetmap: truncated GLB JSON chunk")
	}
	var bin []byte
	hasBin := false
	if rest := glb[20+jLen:]; len(rest) >= 8 {
		bLen := int(binary.LittleEndian.Uint32(rest[0:4]))
		if 8+bLen > len(rest) || binary.LittleEndian.Uint32(rest[4:8]) != chunkBIN {
			return nil, errors.New("retargetmap: malformed GLB BIN chunk")
		}
		bin = rest[8 : 8+bLen]
		hasBin = true
	}

	if len(renames) == 0 {
		return slices.Clone(glb), nil
	}

	var root map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &root); err != nil {
		return nil, fmt.Errorf("retargetmap: decode GLB JSON: %w", err)
	}
	rawNodes, ok := root["nodes"]
	if !ok {
		return nil, errors.New("retargetmap: GLB JSON has no nodes array")
	}
	var nodes []map[string]json.RawMessage
	if err := json.Unmarshal(rawNodes, &nodes); err != nil {
		return nil, fmt.Errorf("retargetmap: decode GLB nodes: %w", err)
	}

	for idx, newName := range renames {
		if idx < 0 || idx >= len(nodes) {
			return nil, fmt.Errorf("retargetmap: node index %d out of range", idx)
		}
		encoded, err := json.Marshal(newName)
		if err != nil {
			return nil, err
		}
		nodes[idx]["name"] = encoded
	}

	encodedNodes, err := json.Marshal(nodes)
	if err != nil {
		return nil, err
	}
	root["nodes"] = encodedNodes
	jb, err := json.Marshal(root)
	if err != nil {
		return nil, err
	}

	// Pad JSON chunk to 4-byte boundary with spaces (0x20).
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	var binPadded []byte
	if hasBin {
		binPadded = slices.Clone(bin)
		for len(binPadded)%4 != 0 {
			binPadded = append(binPadded, 0)
		}
	}

	totalLen := headerLength + 8 + len(jb)
	if hasBin {
		totalLen += 8 + len(binPadded)
	}
	var out bytes.Buffer
	out.Grow(totalLen)
	_ = binary.Write(&out, binary.LittleEndian, uint32(glbMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(chunkJSON))
	out.Write(jb)
	if hasBin {
		_ = binary.Write(&out, binary.LittleEndian, uint32(len(binPadded)))
		_ = binary.Write(&out, binary.LittleEndian, uint32(chunkBIN))
		out.Write(binPadded)
	}
	return out.Bytes(), nil
}

// BuildRigPairMap computes a direct bone-to-bone retargeting dictionary and proportion scale ratios between src and dst.
func BuildRigPairMap(src, dst *gltf.Document) (RigPairMap, error) {
	srcMap, srcNodes, err := detectRigBoneMapWithNodes(src)
	if err != nil {
		return RigPairMap{}, fmt.Errorf("source: %w", err)
	}
	dstMap, dstNodes, err := detectRigBoneMapWithNodes(dst)
	if err != nil {
		return RigPairMap{}, fmt.Errorf("target: %w", err)
	}

	coreSet := make(map[string]bool, len(CoreHumanoidSlots))
	for _, s := range CoreHumanoidSlots {
		coreSet[s] = true
	}

	boneMap := make(map[string]string)
	var pairs []RigPairEntry
	var missingInTarget, missingInSource, missingCore []string
	coreMatched := 0

	for _, slot := range AllHumanoidSlots {
		sName, okS := srcMap.Bones[slot]
		tName, okT := dstMap.Bones[slot]
		isCore := coreSet[slot]
		switch {
		case okS && okT:
			boneMap[sName] = tName
			pairs = append(pairs, RigPairEntry{
				Slot:   slot,
				Source: sName,
				Target: tName,
				Core:   isCore,
			})
			if isCore {
				coreMatched++
			}
		case okS:
			missingInTarget = append(missingInTarget, slot)
			if isCore {
				missingCore = append(missingCore, slot)
			}
		case okT:
			missingInSource = append(missingInSource, slot)
			if isCore {
				missingCore = append(missingCore, slot)
			}
		default:
			if isCore {
				missingCore = append(missingCore, slot)
			}
		}
	}

	ratios := computeScaleRatios(src, srcNodes, dst, dstNodes)

	return RigPairMap{
		SourceConvention: srcMap.DetectedConvention,
		TargetConvention: dstMap.DetectedConvention,
		MatchedCount:     len(pairs),
		CoreMatchedCount: coreMatched,
		BoneMap:          boneMap,
		Pairs:            pairs,
		MissingInTarget:  missingInTarget,
		MissingInSource:  missingInSource,
		MissingCoreBones: missingCore,
		ScaleRatios:      ratios,
		SourceConfidence: srcMap.Confidence,
		TargetConfidence: dstMap.Confidence,
	}, nil
}

func computeScaleRatios(src *gltf.Document, srcNodes map[string]int, dst *gltf.Document, dstNodes map[string]int) RigScaleRatios {
	_ = src.ComputeWorldMatrices()
	_ = dst.ComputeWorldMatrices()

	pos := func(doc *gltf.Document, nodes map[string]int, slot string) (math3d.Vec3, bool) {
		idx, ok := nodes[slot]
		if !ok || idx < 0 || idx >= len(doc.Nodes) {
			return math3d.Vec3{}, false
		}
		m := doc.Nodes[idx].WorldMatrix
		return math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}, true
	}

	chainLen := func(doc *gltf.Document, nodes map[string]int, slots ...string) (float64, bool) {
		var pts []math3d.Vec3
		for _, s := range slots {
			if p, ok := pos(doc, nodes, s); ok {
				pts = append(pts, p)
			}
		}
		if len(pts) < 2 {
			return 0, false
		}
		total := 0.0
		for i := 1; i < len(pts); i++ {
			dx := float64(pts[i].X - pts[i-1].X)
			dy := float64(pts[i].Y - pts[i-1].Y)
			dz := float64(pts[i].Z - pts[i-1].Z)
			total += math.Sqrt(dx*dx + dy*dy + dz*dz)
		}
		return total, total > 1e-5
	}

	ratio := func(srcVal, dstVal float64, okS, okD bool) (float64, bool) {
		if !okS || !okD || srcVal <= 1e-5 || dstVal <= 1e-5 {
			return 1, false
		}
		return Round4(dstVal / srcVal), true
	}

	hipsHeight := func(doc *gltf.Document, nodes map[string]int) (float64, bool) {
		hp, ok := pos(doc, nodes, "hips")
		if !ok {
			return 0, false
		}
		if hp.Y > 1e-5 {
			return float64(hp.Y), true
		}
		minY := math.Inf(1)
		for _, idx := range nodes {
			if idx >= 0 && idx < len(doc.Nodes) {
				y := float64(doc.Nodes[idx].WorldMatrix[13])
				if y < minY {
					minY = y
				}
			}
		}
		if math.IsInf(minY, 1) {
			return 0, false
		}
		h := float64(hp.Y) - minY
		return h, h > 1e-5
	}

	sHips, okSH := hipsHeight(src, srcNodes)
	dHips, okDH := hipsHeight(dst, dstNodes)
	hipsRatio, _ := ratio(sHips, dHips, okSH, okDH)

	sLA, okSLA := chainLen(src, srcNodes, "upper_arm_l", "lower_arm_l", "hand_l")
	dLA, okDLA := chainLen(dst, dstNodes, "upper_arm_l", "lower_arm_l", "hand_l")
	lArmRatio, okLA := ratio(sLA, dLA, okSLA, okDLA)

	sRA, okSRA := chainLen(src, srcNodes, "upper_arm_r", "lower_arm_r", "hand_r")
	dRA, okDRA := chainLen(dst, dstNodes, "upper_arm_r", "lower_arm_r", "hand_r")
	rArmRatio, okRA := ratio(sRA, dRA, okSRA, okDRA)

	armRatio := averageRatio(lArmRatio, okLA, rArmRatio, okRA)

	sLL, okSLL := chainLen(src, srcNodes, "upper_leg_l", "lower_leg_l", "foot_l")
	dLL, okDLL := chainLen(dst, dstNodes, "upper_leg_l", "lower_leg_l", "foot_l")
	lLegRatio, okLL := ratio(sLL, dLL, okSLL, okDLL)

	sRL, okSRL := chainLen(src, srcNodes, "upper_leg_r", "lower_leg_r", "foot_r")
	dRL, okDRL := chainLen(dst, dstNodes, "upper_leg_r", "lower_leg_r", "foot_r")
	rLegRatio, okRL := ratio(sRL, dRL, okSRL, okDRL)

	legRatio := averageRatio(lLegRatio, okLL, rLegRatio, okRL)

	sSpine, okSS := chainLen(src, srcNodes, "hips", "spine", "chest", "upper_chest", "neck", "head")
	dSpine, okDS := chainLen(dst, dstNodes, "hips", "spine", "chest", "upper_chest", "neck", "head")
	spineRatio, _ := ratio(sSpine, dSpine, okSS, okDS)

	return RigScaleRatios{
		HipsHeightRatio:     hipsRatio,
		LeftArmLengthRatio:  lArmRatio,
		RightArmLengthRatio: rArmRatio,
		ArmLengthRatio:      armRatio,
		LeftLegLengthRatio:  lLegRatio,
		RightLegLengthRatio: rLegRatio,
		LegLengthRatio:      legRatio,
		SpineLengthRatio:    spineRatio,
	}
}

func averageRatio(a float64, okA bool, b float64, okB bool) float64 {
	switch {
	case okA && okB:
		return Round4((a + b) / 2)
	case okA:
		return a
	case okB:
		return b
	default:
		return 1
	}
}

func Round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
