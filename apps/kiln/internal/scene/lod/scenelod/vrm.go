package scenelod

import (
	"encoding/json"
	"unicode"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// VRMHumanBones are VRM 1.0's humanoid bones; a skin joint named for one, in upper camel case as kiln rig and NSGo Game's humanoid roles name them (Hips, LeftUpperArm), maps to it.
var VRMHumanBones = []string{
	"hips", "spine", "chest", "upperChest", "neck", "head", "leftEye", "rightEye", "jaw",
	"leftUpperLeg", "leftLowerLeg", "leftFoot", "leftToes", "rightUpperLeg", "rightLowerLeg", "rightFoot", "rightToes",
	"leftShoulder", "leftUpperArm", "leftLowerArm", "leftHand", "rightShoulder", "rightUpperArm", "rightLowerArm", "rightHand",
	"leftThumbMetacarpal", "leftThumbProximal", "leftThumbDistal", "leftIndexProximal", "leftIndexIntermediate", "leftIndexDistal",
	"leftMiddleProximal", "leftMiddleIntermediate", "leftMiddleDistal", "leftRingProximal", "leftRingIntermediate", "leftRingDistal",
	"leftLittleProximal", "leftLittleIntermediate", "leftLittleDistal",
	"rightThumbMetacarpal", "rightThumbProximal", "rightThumbDistal", "rightIndexProximal", "rightIndexIntermediate", "rightIndexDistal",
	"rightMiddleProximal", "rightMiddleIntermediate", "rightMiddleDistal", "rightRingProximal", "rightRingIntermediate", "rightRingDistal",
	"rightLittleProximal", "rightLittleIntermediate", "rightLittleDistal",
}

// vrmRequiredBones are the bones VRM 1.0 requires of every humanoid.
var VrmRequiredBones = []string{
	"hips", "spine", "head", "leftUpperLeg", "leftLowerLeg", "leftFoot", "rightUpperLeg", "rightLowerLeg", "rightFoot",
	"leftUpperArm", "leftLowerArm", "leftHand", "rightUpperArm", "rightLowerArm", "rightHand",
}

// VRMPresetExpressions are VRM 1.0's preset expressions.
var VRMPresetExpressions = []string{
	"happy", "angry", "sad", "relaxed", "surprised", "aa", "ih", "ou", "ee", "oh",
	"blink", "blinkLeft", "blinkRight", "lookUp", "lookDown", "lookLeft", "lookRight", "neutral",
}

// vrmFallbacks drive a preset expression from the ARKit or viseme shapes a model has when it has none named for the preset: each a weighted mix.
var VrmFallbacks = map[string][]struct {
	Shape string  `json:"-" yaml:"-" xml:"-"`
	W     float64 `json:"-" yaml:"-" xml:"-"`
}{
	"blink":      {{"eyeBlinkLeft", 1}, {"eyeBlinkRight", 1}},
	"blinkLeft":  {{"eyeBlinkLeft", 1}},
	"blinkRight": {{"eyeBlinkRight", 1}},
	"happy":      {{"mouthSmileLeft", 1}, {"mouthSmileRight", 1}, {"cheekSquintLeft", 0.6}, {"cheekSquintRight", 0.6}, {"eyeSquintLeft", 0.5}, {"eyeSquintRight", 0.5}},
	"angry":      {{"browDownLeft", 1}, {"browDownRight", 1}, {"mouthFrownLeft", 0.6}, {"mouthFrownRight", 0.6}, {"eyeSquintLeft", 0.4}, {"eyeSquintRight", 0.4}},
	"sad":        {{"browInnerUp", 1}, {"mouthFrownLeft", 0.8}, {"mouthFrownRight", 0.8}},
	"relaxed":    {{"eyeSquintLeft", 0.5}, {"eyeSquintRight", 0.5}, {"mouthSmileLeft", 0.3}, {"mouthSmileRight", 0.3}},
	"surprised":  {{"eyeWideLeft", 1}, {"eyeWideRight", 1}, {"browInnerUp", 0.8}, {"browOuterUpLeft", 0.8}, {"browOuterUpRight", 0.8}, {"jawOpen", 0.4}},
	"aa":         {{"viseme_aa", 1}},
	"ih":         {{"viseme_I", 1}},
	"ou":         {{"viseme_U", 1}},
	"ee":         {{"viseme_E", 1}},
	"oh":         {{"viseme_O", 1}},
	"lookUp":     {{"eyeLookUpLeft", 1}, {"eyeLookUpRight", 1}},
	"lookDown":   {{"eyeLookDownLeft", 1}, {"eyeLookDownRight", 1}},
	"lookLeft":   {{"eyeLookOutLeft", 1}, {"eyeLookInRight", 1}},
	"lookRight":  {{"eyeLookInLeft", 1}, {"eyeLookOutRight", 1}},
}

// VRMMeta is the avatar's VRM 1.0 meta: who made it and what others may do with it.
type VRMMeta struct {
	Name    string
	Version string
	Authors []string
	// Copyright and ContactInfo are free text; empty leaves them out.
	Copyright, ContactInfo string
	// AvatarPermission is onlyAuthor, onlySeparatelyLicensedPerson or everyone.
	AvatarPermission string
	// CommercialUsage is personalNonProfit, personalProfit or corporation.
	CommercialUsage     string
	AllowRedistribution bool
	// Modification is prohibited, allowModification or allowModificationRedistribution.
	Modification string
	// OtherLicenseURL is a licence the avatar is also under, such as the generator's terms.
	OtherLicenseURL string
}

// MToonLook is the VRMC_materials_mtoon look kiln vrm gives a material that is not toon-shaded already: colours are sRGB.
type MToonLook struct {
	// Shade is the colour lit surfaces fall to in shadow, multiplied with the base colour texture.
	Shade [3]float64
	// ShadingShift moves the light and shadow border, -1 to 1; ShadingToony is how hard it is, 0 to 1.
	ShadingShift, ShadingToony float64
	Rim                        [3]float64
	// Outline is the outline's width in metres; 0 draws none.
	Outline      float64
	OutlineColor [3]float64
}

// DefaultMToonLook matches kiln import -look toon: lilac shadow on two bands, a faint rim and a thin plum outline.
var DefaultMToonLook = MToonLook{
	Shade:        [3]float64{0.722, 0.651, 0.816},
	ShadingShift: -0.05, ShadingToony: 0.9,
	Rim:          [3]float64{0.15, 0.15, 0.15},
	Outline:      0.0012,
	OutlineColor: [3]float64{0.306, 0.255, 0.333},
}

// VRMOptions steer EncodeVRM.
type VRMOptions struct {
	Meta VRMMeta
	Look MToonLook
	// Source is the binary glTF the model was loaded from; its VRMC_springBone, which kiln rig -chains writes, goes into the VRM re-pointed at the joints of the same names, so the avatar swings with the springs kiln clip bakes.
	Source []byte
}

// VRMReport says what EncodeVRM wrote.
type VRMReport struct {
	// Bones maps each VRM human bone to the joint it took.
	Bones map[string]string `json:"bones"`
	// Expressions maps each preset expression to the morph targets it drives.
	Expressions map[string][]string `json:"expressions"`
	Springs     int                 `json:"springs"`
	Colliders   int                 `json:"colliders"`
	Materials   int                 `json:"materials"`
	// Missing names the preset expressions the model has no shapes for.
	Missing []string `json:"missing,omitempty"`
}

// VRMImportReport says what ImportVRM read from a VRM avatar and what it left out.
type VRMImportReport struct {
	// Version is the VRM version of the file: 0.x or 1.0.
	Version string `json:"version"`
	// Bones maps each VRM human bone to the name its node had, which now carries the bone's role name (Hips, LeftUpperArm).
	Bones map[string]string `json:"bones"`
	// Expressions lists the expressions read, each baked into a morph target of its name: the presets under their VRM 1.0 names, then the custom ones by name.
	Expressions []string `json:"expressions"`
	Springs     int      `json:"springs"`
	Colliders   int      `json:"colliders"`
	// Turned says the avatar was a VRM 0.x one facing -Z and was turned to face +Z, as VRM 1.0 has it.
	Turned bool `json:"turned,omitempty"`
	// Dropped lists what the import left out, such as an expression's material colour binds, which a morph target cannot hold.
	Dropped []VRMDropped `json:"dropped,omitempty"`
}

// VRMDropped is one thing ImportVRM left out: its kind, what it was on and why.
type VRMDropped struct {
	Kind   string `json:"kind"`
	Target string `json:"target"`
	Detail string `json:"detail"`
}

// lowerFirst lowers a name's first letter: LeftUpperArm becomes leftUpperArm.
func LowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func Srgb3ToLinear(c [3]float64) []float64 {
	return []float64{R6s(scenecore1.SrgbToLinear(c[0])), R6s(scenecore1.SrgbToLinear(c[1])), R6s(scenecore1.SrgbToLinear(c[2]))}
}

// springCounts is how many springs and colliders the VRMC_springBone extension of the binary glTF glb has.
func SpringCounts(glb []byte) (springs, colliders int) {
	doc, _, err := GlbParts(glb)
	if err != nil {
		return 0, 0
	}
	var exts struct {
		SpringBone struct {
			Springs   []json.RawMessage `json:"springs"`
			Colliders []json.RawMessage `json:"colliders"`
		} `json:"VRMC_springBone"`
	}
	if json.Unmarshal(doc["extensions"], &exts) != nil {
		return 0, 0
	}
	return len(exts.SpringBone.Springs), len(exts.SpringBone.Colliders)
}

func VrmMetaJSON(m VRMMeta) map[string]any {
	def := func(s, d string) string {
		if s == "" {
			return d
		}
		return s
	}
	out := map[string]any{
		"name":                           m.Name,
		"authors":                        m.Authors,
		"licenseUrl":                     "https://vrm.dev/licenses/1.0/",
		"avatarPermission":               def(m.AvatarPermission, "onlyAuthor"),
		"allowExcessivelyViolentUsage":   false,
		"allowExcessivelySexualUsage":    false,
		"commercialUsage":                def(m.CommercialUsage, "personalNonProfit"),
		"allowPoliticalOrReligiousUsage": false,
		"allowAntisocialOrHateUsage":     false,
		"creditNotation":                 "required",
		"allowRedistribution":            m.AllowRedistribution,
		"modification":                   def(m.Modification, "prohibited"),
	}
	for k, v := range map[string]string{"version": m.Version, "copyrightInformation": m.Copyright, "contactInformation": m.ContactInfo, "otherLicenseUrl": m.OtherLicenseURL} {
		if v != "" {
			out[k] = v
		}
	}
	return out
}

func SceneJointWorld(m math3d.Mat4) [3]float64 { return V3(m.TransformPoint(math3d.Vec3{})) }
