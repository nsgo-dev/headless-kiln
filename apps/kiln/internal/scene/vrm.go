package scene

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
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
var vrmRequiredBones = []string{
	"hips", "spine", "head", "leftUpperLeg", "leftLowerLeg", "leftFoot", "rightUpperLeg", "rightLowerLeg", "rightFoot",
	"leftUpperArm", "leftLowerArm", "leftHand", "rightUpperArm", "rightLowerArm", "rightHand",
}

// VRMPresetExpressions are VRM 1.0's preset expressions.
var VRMPresetExpressions = []string{
	"happy", "angry", "sad", "relaxed", "surprised", "aa", "ih", "ou", "ee", "oh",
	"blink", "blinkLeft", "blinkRight", "lookUp", "lookDown", "lookLeft", "lookRight", "neutral",
}

// vrmFallbacks drive a preset expression from the ARKit or viseme shapes a model has when it has none named for the preset: each a weighted mix.
var vrmFallbacks = map[string][]struct {
	shape string
	w     float64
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

// lowerFirst lowers a name's first letter: LeftUpperArm becomes leftUpperArm.
func lowerFirst(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	r[0] = unicode.ToLower(r[0])
	return string(r)
}

func srgb3ToLinear(c [3]float64) []float64 {
	return []float64{r6s(srgbToLinear(c[0])), r6s(srgbToLinear(c[1])), r6s(srgbToLinear(c[2]))}
}

// EncodeVRM writes b, a humanoid kiln rig rigged and standing along +Y facing +Z, as a VRM 1.0 binary glTF: VRMC_vrm with o.Meta, the humanoid bones its skin's joints are named for and the preset expressions its morph targets drive, VRMC_springBone from o.Source, and VRMC_materials_mtoon on every material, from its toon shading when it has some and o.Look otherwise.
func EncodeVRM(b *scenemodel.Built, o VRMOptions) ([]byte, VRMReport, error) {
	rep := VRMReport{Bones: map[string]string{}, Expressions: map[string][]string{}}
	sk := humanoidSkin(b)
	if sk == nil {
		return nil, rep, errors.New("vrm: the model has no humanoid skin; rig it with kiln rig")
	}
	if len(o.Meta.Authors) == 0 || strings.TrimSpace(o.Meta.Name) == "" {
		return nil, rep, errors.New("vrm: the meta needs a name and at least one author")
	}
	// Materials by the name the exporter gives them, to read their toon shading back.
	toon := map[string]scenemodel.Material{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for _, p := range d.Parts {
			if p.Material.Name != "" {
				toon[p.Material.Name] = p.Material
			}
		}
	}
	glb, err := EncodeGLBFull(b, nil)
	if err != nil {
		return nil, rep, err
	}
	doc, bin, err := glbParts(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}
	nodes, err := glbNodeNames(doc)
	if err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}

	// Humanoid.
	human := map[string]any{}
	for _, j := range sk.Joints {
		if j == nil {
			continue
		}
		name := lowerFirst(j.Name)
		if !slices.Contains(VRMHumanBones, name) {
			continue
		}
		if _, dup := human[name]; dup {
			continue
		}
		ni, ok := nodes[j.Name]
		if !ok {
			return nil, rep, fmt.Errorf("vrm: joint %q is not a node of the file", j.Name)
		}
		human[name] = map[string]any{"node": ni}
		rep.Bones[name] = j.Name
	}
	var missing []string
	for _, r := range vrmRequiredBones {
		if _, ok := human[r]; !ok {
			missing = append(missing, r)
		}
	}
	if len(missing) > 0 {
		return nil, rep, fmt.Errorf("vrm: the skin has no joint for the required bones %s", strings.Join(missing, ", "))
	}

	// Expressions from the morph targets of each mesh node.
	var gmeshes []struct {
		Extras struct {
			TargetNames []string `json:"targetNames"`
		} `json:"extras"`
	}
	if raw, ok := doc["meshes"]; ok {
		if err := json.Unmarshal(raw, &gmeshes); err != nil {
			return nil, rep, fmt.Errorf("vrm: meshes: %w", err)
		}
	}
	var gnodes []struct {
		Mesh *int `json:"mesh"`
	}
	if err := json.Unmarshal(doc["nodes"], &gnodes); err != nil {
		return nil, rep, fmt.Errorf("vrm: nodes: %w", err)
	}
	type bind struct {
		node, index int
		w           float64
	}
	targets := map[string][]bind{}
	var meshNodes []int
	for ni, n := range gnodes {
		if n.Mesh == nil || *n.Mesh < 0 || *n.Mesh >= len(gmeshes) {
			continue
		}
		meshNodes = append(meshNodes, ni)
		for ti, name := range gmeshes[*n.Mesh].Extras.TargetNames {
			targets[name] = append(targets[name], bind{ni, ti, 1})
		}
	}
	preset := map[string]any{}
	for _, e := range VRMPresetExpressions {
		var binds []bind
		var used []string
		if bs, ok := targets[e]; ok {
			binds, used = bs, []string{e}
		} else {
			for _, fb := range vrmFallbacks[e] {
				for _, bd := range targets[fb.shape] {
					bd.w = fb.w
					binds = append(binds, bd)
				}
				if len(targets[fb.shape]) > 0 {
					used = append(used, fb.shape)
				}
			}
		}
		if len(binds) == 0 {
			if e != "neutral" {
				rep.Missing = append(rep.Missing, e)
			}
			continue
		}
		var mb []any
		for _, bd := range binds {
			mb = append(mb, map[string]any{"node": bd.node, "index": bd.index, "weight": bd.w})
		}
		ex := map[string]any{"morphTargetBinds": mb, "isBinary": false}
		switch e {
		case "happy", "angry", "sad", "relaxed", "surprised":
			// An emotion sets the eyes itself; a blink on top would fight it.
			ex["overrideBlink"] = "block"
		}
		preset[e] = ex
		rep.Expressions[e] = used
	}

	vrm := map[string]any{
		"specVersion": "1.0",
		"meta":        vrmMetaJSON(o.Meta),
		"humanoid":    map[string]any{"humanBones": human},
	}
	if len(preset) > 0 {
		vrm["expressions"] = map[string]any{"preset": preset}
	}
	if len(meshNodes) > 0 {
		var ann []any
		for _, ni := range meshNodes {
			ann = append(ann, map[string]any{"node": ni, "type": "auto"})
		}
		vrm["firstPerson"] = map[string]any{"meshAnnotations": ann}
	}
	if la := vrmLookAt(b, sk, preset); la != nil {
		vrm["lookAt"] = la
	}
	if err := setGLBExtension(doc, "VRMC_vrm", vrm); err != nil {
		return nil, rep, fmt.Errorf("vrm: %w", err)
	}
	if rep.Materials, err = addMToon(doc, toon, o.Look); err != nil {
		return nil, rep, err
	}
	jb, err := json.Marshal(doc)
	if err != nil {
		return nil, rep, err
	}
	out := packGLB(jb, bin)
	if o.Source != nil {
		var carried bool
		if out, carried, err = CarryGLBSpringBones(o.Source, out); err != nil {
			return nil, rep, fmt.Errorf("vrm: %w", err)
		}
		if carried {
			rep.Springs, rep.Colliders = springCounts(out)
		}
	}
	return out, rep, nil
}

// springCounts is how many springs and colliders the VRMC_springBone extension of the binary glTF glb has.
func springCounts(glb []byte) (springs, colliders int) {
	doc, _, err := glbParts(glb)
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

func vrmMetaJSON(m VRMMeta) map[string]any {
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

// vrmLookAt aims the eyes by the eye joints when the model has both, else by the look expressions from a point between the eyes: forward of the head joint and up from it by the share of the head's height anime eyes sit at. It is nil when the model has neither.
func vrmLookAt(b *scenemodel.Built, sk *scenemodel.Skin, preset map[string]any) map[string]any {
	var head, neck [3]float64
	for _, j := range sk.Joints {
		if j != nil && j.Name == "Head" {
			head = sceneJointWorld(j.WorldMatrix())
		}
		if j != nil && j.Name == "Neck" {
			neck = sceneJointWorld(j.WorldMatrix())
		}
	}
	// Eyes with joints of their own turn by those joints.
	var eyes [2][3]float64
	found := 0
	for _, j := range sk.Joints {
		if j != nil && (j.Name == rightEyeJoint || j.Name == leftEyeJoint) {
			k := 0
			if j.Name == leftEyeJoint {
				k = 1
			}
			eyes[k] = sceneJointWorld(j.WorldMatrix())
			found |= 1 << k
		}
	}
	if found == 3 {
		turn := func(deg float64) map[string]any { return map[string]any{"inputMaxValue": 90.0, "outputScale": deg} }
		mid := [3]float64{(eyes[0][0]+eyes[1][0])/2 - head[0], (eyes[0][1]+eyes[1][1])/2 - head[1], (eyes[0][2]+eyes[1][2])/2 - head[2]}
		// A face parts template's flat eyes need only a few degrees to turn the iris across the opening; a round eyeball turns as far as a person's comfortably do before the head follows, less toward the nose than away from it.
		inner, outer, down, up := 20.0, 25.0, 20.0, 15.0
		if slices.ContainsFunc(b.Drawables, func(d *scenemodel.Drawable) bool { return d != nil && d.Node != nil && isFacePartsName(d.Node.Name) }) {
			inner, outer, down, up = 8, 8, 6, 6
		}
		return map[string]any{
			"type":                    "bone",
			"offsetFromHeadBone":      []float64{r6s(mid[0]), r6s(mid[1]), r6s(mid[2])},
			"rangeMapHorizontalInner": turn(inner),
			"rangeMapHorizontalOuter": turn(outer),
			"rangeMapVerticalDown":    turn(down),
			"rangeMapVerticalUp":      turn(up),
		}
	}
	if preset["lookLeft"] == nil && preset["lookUp"] == nil {
		return nil
	}
	box, ok := RestWorldBounds(b)
	if !ok {
		return nil
	}
	top := float64(box.Max.Y)
	up := 0.25 * (top - neck[1])
	if head[1] > neck[1] {
		up = math.Max(0, neck[1]+0.5*(top-neck[1])-head[1])
	}
	rng := func(deg float64) map[string]any { return map[string]any{"inputMaxValue": deg, "outputScale": 1.0} }
	return map[string]any{
		"type":                    "expression",
		"offsetFromHeadBone":      []float64{0, r6s(up), r6s(0.25 * (top - neck[1]))},
		"rangeMapHorizontalInner": rng(90),
		"rangeMapHorizontalOuter": rng(90),
		"rangeMapVerticalDown":    rng(90),
		"rangeMapVerticalUp":      rng(90),
	}
}

func sceneJointWorld(m math3d.Mat4) [3]float64 { return v3(m.TransformPoint(math3d.Vec3{})) }

// addMToon gives every material of doc a VRMC_materials_mtoon extension: from the toon shading of the scene material of the same name when it has some, else from look; the face decals' material gets no outline. It returns how many materials it wrote.
func addMToon(doc map[string]json.RawMessage, scene map[string]scenemodel.Material, look MToonLook) (int, error) {
	var mats []map[string]json.RawMessage
	if raw, ok := doc["materials"]; ok {
		if err := json.Unmarshal(raw, &mats); err != nil {
			return 0, fmt.Errorf("vrm: materials: %w", err)
		}
	}
	for i, m := range mats {
		var name string
		_ = json.Unmarshal(m["name"], &name)
		var pbr struct {
			BaseColorTexture json.RawMessage `json:"baseColorTexture"`
		}
		_ = json.Unmarshal(m["pbrMetallicRoughness"], &pbr)
		l := look
		width, mode := l.Outline, "worldCoordinates"
		toony := l.ShadingToony
		rimMix := 1.0
		if sm, ok := scene[name]; ok {
			if sm.Shading == scenemodel.MaterialToon {
				bands := sm.Toon.Bands
				if bands < render3d.MinToonBands || bands > render3d.MaxToonBands {
					bands = render3d.DefaultToonBands
				}
				// Two bands are a hard cel edge; more soften it.
				toony = math.Max(0.5, 1-0.1*float64(bands-2))
				l.Rim = [3]float64{float64(sm.Toon.Rim), float64(sm.Toon.Rim), float64(sm.Toon.Rim)}
			}
			if sm.HasOutline() {
				l.OutlineColor = [3]float64{linearToSRGB(float64(sm.OutlineColor.X)), linearToSRGB(float64(sm.OutlineColor.Y)), linearToSRGB(float64(sm.OutlineColor.Z))}
				width = float64(sm.OutlineWidth)
				if sm.OutlineScreen {
					// MToon's screen width is a share of the screen's height; NSGo Game's is pixels, taken at 1080.
					mode, width = "screenCoordinates", float64(sm.OutlineWidth)/1080
				}
			}
		}
		if isCodeFaceMaterial(name) {
			// The lids and the mouth lie on the face; an outline would ring them on it.
			mode, width = "none", 0
		}
		if width <= 0 {
			mode = "none"
		}
		mt := map[string]any{
			"specVersion":                     "1.0",
			"transparentWithZWrite":           false,
			"renderQueueOffsetNumber":         0,
			"shadeColorFactor":                srgb3ToLinear(l.Shade),
			"shadingShiftFactor":              l.ShadingShift,
			"shadingToonyFactor":              r6s(toony),
			"giEqualizationFactor":            0.9,
			"matcapFactor":                    []float64{0, 0, 0},
			"parametricRimColorFactor":        srgb3ToLinear(l.Rim),
			"parametricRimFresnelPowerFactor": 5.0,
			"parametricRimLiftFactor":         0.0,
			"rimLightingMixFactor":            rimMix,
			"outlineWidthMode":                mode,
			"outlineWidthFactor":              r6s(width),
			"outlineColorFactor":              srgb3ToLinear(l.OutlineColor),
			"outlineLightingMixFactor":        1.0,
		}
		if len(pbr.BaseColorTexture) > 0 {
			mt["shadeMultiplyTexture"] = pbr.BaseColorTexture
		}
		exts := map[string]json.RawMessage{}
		if raw, ok := m["extensions"]; ok {
			if err := json.Unmarshal(raw, &exts); err != nil {
				return 0, fmt.Errorf("vrm: material %d extensions: %w", i, err)
			}
		}
		raw, _ := json.Marshal(mt)
		exts["VRMC_materials_mtoon"] = raw
		m["extensions"], _ = json.Marshal(exts)
		mats[i] = m
	}
	if len(mats) > 0 {
		if err := useGLBExtension(doc, "VRMC_materials_mtoon"); err != nil {
			return 0, err
		}
		raw, err := json.Marshal(mats)
		if err != nil {
			return 0, err
		}
		doc["materials"] = raw
	}
	return len(mats), nil
}
