package anim

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/importsettings"
)

// EngineNSGo names NSGo Game, whose import settings sidecar carries each clip's loop mode.
const EngineNSGo = "nsgo"

// ImportEngines lists the engines model import settings can be written for, in the order help text gives them.
var ImportEngines = []string{EngineUnity, EngineUnreal, EngineGodot, EngineNSGo}

// ClipImport is what an engine's importer needs to play a clip as it was authored: whether it loops, how its root moves and how its keys interpolate.
type ClipImport struct {
	// Loop is whether the clip's last pose is its first, travel and heading aside, as rootmotion's loop check or, without a hips bone, the loop seam check measures it.
	Loop bool `json:"loop"`
	// RootMotion is how the hips travel over the clip, nil when rootmotion finds no hips or root bone to follow.
	RootMotion *ClipRootMotion `json:"rootMotion,omitempty"`
	// Interpolation is STEP when every channel holds its keys, else LINEAR.
	Interpolation string `json:"interpolation"`
}

// ClipRootMotion is how the root travels over a clip, read from rootmotion's analysis of its hips.
type ClipRootMotion struct {
	// Bone is the hips or root bone rootmotion follows.
	Bone string `json:"bone"`
	// MovesXZ, MovesY and Turns say whether the clip ends away from where it starts on the ground, at another height, or facing another way.
	MovesXZ bool `json:"movesXZ"`
	MovesY  bool `json:"movesY"`
	Turns   bool `json:"turns"`
	// NetDisplacement is the hips' travel from the first frame to the last in metres, and TotalYawDeg their turn.
	NetDisplacement [3]float64 `json:"netDisplacement"`
	TotalYawDeg     float64    `json:"totalYawDeg"`
	AvgSpeedXZ      float64    `json:"avgSpeedXZ"`
	// OnRootBone is whether the clip keys the ground root bone above the hips, which then carries its travel, rather than leaving the travel on the hips.
	OnRootBone bool `json:"onRootBone,omitempty"`
}

// Moves is whether an engine has root motion to extract from the clip.
func (r *ClipRootMotion) Moves() bool { return r != nil && (r.MovesXZ || r.MovesY || r.Turns) }

// HumanBone maps one of Unity's humanoid bones (HumanTrait.BoneName, the humanName a .meta stores) to the model's bone.
type HumanBone struct {
	Human string `json:"human"`
	Bone  string `json:"bone"`
}

// SkeletonBone is one transform of the model's rest pose, in Unity's left-handed axes.
type SkeletonBone struct {
	Name     string
	Parent   string
	Position [3]float64
	Rotation [4]float64
	Scale    [3]float64
}

// ImportSettings is what AnalyzeImportSettings reads from a model for the engines' importers.
type ImportSettings struct {
	// Clips are the model's clips with their events and Import analysis, in file order.
	Clips []EngineClip
	// Humanoid maps Unity's humanoid bones to the model's, empty when retargetmap's humanoid detection does not find every bone Unity requires.
	Humanoid []HumanBone
	// Skeleton is every node of the model's scene in its rest pose, under a first entry for the model's own root object, for Unity's avatar.
	Skeleton []SkeletonBone
	// RootBone is a ground-level bone above the hips that carries the travel, as rootmotion -mode extract makes, empty when the hips are the skeleton's root.
	RootBone string
}

// unityRequiredHuman are the slots Unity's avatar cannot be built without.
var unityRequiredHuman = []string{"hips", "spine", "head", "upper_arm_l", "upper_arm_r", "lower_arm_l", "lower_arm_r", "hand_l", "hand_r", "upper_leg_l", "upper_leg_r", "lower_leg_l", "lower_leg_r", "foot_l", "foot_r"}

// unityHumanName is Unity's HumanTrait.BoneName for a slot: the unity convention's HumanBodyBones name, with the finger bones spelled with spaces as Unity stores them ("Left Index Proximal").
func unityHumanName(slot string) string {
	name, _ := StandardBoneName(RigConventionUnity, slot)
	for _, f := range []string{"Thumb", "Index", "Middle", "Ring", "Little"} {
		for _, side := range []string{"Left", "Right"} {
			if rest, ok := strings.CutPrefix(name, side+f); ok {
				return side + " " + f + " " + rest
			}
		}
	}
	return name
}

// AnalyzeImportSettings reads what engines need to import the model glb: each clip's loop and root motion, from rootmotion's analysis (or the loop seam check when it finds no hips), and for a humanoid the bone map and rest skeleton Unity builds an avatar from.
func AnalyzeImportSettings(glb []byte, model string) (ImportSettings, error) {
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return ImportSettings{}, err
	}
	clips, err := EngineClipsFromGLTF(doc)
	if err != nil {
		return ImportSettings{}, err
	}
	var s ImportSettings
	for i := range clips {
		a := doc.Animations[i]
		ci := ClipImport{Interpolation: "LINEAR"}
		if len(a.Channels) > 0 && !slices.ContainsFunc(a.Channels, func(ch gltf.AnimationChannel) bool { return ch.Interpolation != "STEP" }) {
			ci.Interpolation = "STEP"
		}
		if a.Name == "" || slices.IndexFunc(doc.Animations, func(o gltf.Animation) bool { return o.Name == a.Name }) != i {
			// rootmotion and the loop check find a clip by name, so an unnamed or repeated one keeps the engines' defaults.
			clips[i].Import = &ci
			continue
		}
		o := DefaultRootMotionExtOptions()
		o.Mode, o.Clip = RootMotionExtCurve, a.Name
		if _, m, err := ProcessGLBRootMotion(glb, o); err == nil {
			ci.Loop = m.IsCyclicLoop
			d := m.NetDisplacement
			ci.RootMotion = &ClipRootMotion{
				Bone:            m.RootBone,
				MovesXZ:         math.Hypot(d[0], d[2]) > rootMotionPosTol,
				MovesY:          math.Abs(d[1]) > rootMotionPosTol,
				Turns:           math.Abs(m.TotalYawDeg) > rootMotionRotTolDeg,
				NetDisplacement: d,
				TotalYawDeg:     m.TotalYawDeg,
				AvgSpeedXZ:      m.AvgSpeedXZ,
			}
		} else if rep, err := CheckAnimLoop(glb, AnimLoopOptions{Clip: a.Name}); err == nil {
			ci.Loop = rep.MaxPosSeamErrBefore <= aaudLoopPosErrTol && rep.MaxRotSeamDegBefore <= aaudLoopRotErrDegTol
		} else {
			return ImportSettings{}, fmt.Errorf("clip %q: %w", a.Name, err)
		}
		clips[i].Import = &ci
	}
	s.Clips = clips

	// The ground root is found above the hips rootmotion follows, by the name rootmotion -mode extract gives it.
	root := -1
	for _, c := range clips {
		if c.Import.RootMotion == nil {
			continue
		}
		if hips := slices.IndexFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == c.Import.RootMotion.Bone }); hips >= 0 {
			for p := doc.Nodes[hips].Parent; p >= 0; p = doc.Nodes[p].Parent {
				if strings.EqualFold(doc.Nodes[p].Name, DefaultRootMotionExtOptions().TargetRootBone) {
					root = p
					break
				}
			}
		}
		break
	}
	if root >= 0 {
		s.RootBone = doc.Nodes[root].Name
		for i, c := range clips {
			if r := c.Import.RootMotion; r != nil {
				r.OnRootBone = slices.ContainsFunc(doc.Animations[i].Channels, func(ch gltf.AnimationChannel) bool {
					return ch.TargetNode == root && (ch.Path == gltf.PathTranslation || ch.Path == gltf.PathRotation)
				})
			}
		}
	}

	if bm, err := DetectRigBoneMap(doc); err == nil && !slices.ContainsFunc(unityRequiredHuman, func(slot string) bool { return bm.Bones[slot] == "" }) {
		for _, slot := range mappedHumanoidSlots {
			if b := bm.Bones[slot]; b != "" {
				s.Humanoid = append(s.Humanoid, HumanBone{Human: unityHumanName(slot), Bone: b})
			}
		}
		s.Skeleton = unitySkeleton(doc, model)
	}
	return s, nil
}

// unitySkeleton lists the default scene's nodes depth first under the object Unity makes for the model, "<stem>(Clone)", each in its rest pose mirrored across X into Unity's left-handed axes, as Unity's model importers convert glTF and FBX.
func unitySkeleton(doc *gltf.Document, model string) []SkeletonBone {
	root := strings.TrimSuffix(model, pathExt(model)) + "(Clone)"
	out := []SkeletonBone{{Name: root, Rotation: [4]float64{0, 0, 0, 1}, Scale: [3]float64{1, 1, 1}}}
	var walk func(i int, parent string)
	walk = func(i int, parent string) {
		n := doc.Nodes[i]
		t := nodeRestTransform(n)
		name := n.Name
		if name == "" {
			name = fmt.Sprintf("node_%d", i)
		}
		q := t.Rot.Norm()
		out = append(out, SkeletonBone{
			Name:     name,
			Parent:   parent,
			Position: [3]float64{-float64(t.Pos.X), float64(t.Pos.Y), float64(t.Pos.Z)},
			Rotation: [4]float64{float64(q.X), -float64(q.Y), -float64(q.Z), float64(q.W)},
			Scale:    [3]float64{float64(t.Scale.X), float64(t.Scale.Y), float64(t.Scale.Z)},
		})
		for _, c := range n.Children {
			walk(c, name)
		}
	}
	var roots []int
	if sc := doc.Scene; sc >= 0 && sc < len(doc.Scenes) {
		roots = doc.Scenes[sc].Roots
	} else if len(doc.Scenes) > 0 {
		roots = doc.Scenes[0].Roots
	} else {
		for i, n := range doc.Nodes {
			if n.Parent < 0 {
				roots = append(roots, i)
			}
		}
	}
	for _, r := range roots {
		walk(r, root)
	}
	return out
}

// pathExt is the extension of a slash- or backslash-separated file name.
func pathExt(name string) string {
	i := strings.LastIndexAny(name, `./\`)
	if i < 0 || name[i] != '.' {
		return ""
	}
	return name[i:]
}

// ImportSettingsOptions describes the model the settings are for.
type ImportSettingsOptions struct {
	EngineEventsOptions
	// GodotScript is the res:// path of the post-import script a Godot .import names, which sets the AnimationPlayer's root motion track; empty when the model has no ground root bone with travel to extract.
	GodotScript string
}

// GodotRootMotionScript is the EditorScenePostImport script that points every imported AnimationPlayer's root_motion_track at the model's root bone, nil when s has no ground root bone or no clip that travels on it.
func GodotRootMotionScript(s ImportSettings) []byte {
	if s.RootBone == "" || !slices.ContainsFunc(s.Clips, func(c EngineClip) bool {
		return c.Import != nil && c.Import.RootMotion.Moves() && c.Import.RootMotion.OnRootBone
	}) {
		return nil
	}
	return []byte(strings.ReplaceAll(godotRootMotionScript, "__ROOT_BONE__", godotStr(s.RootBone)))
}

// godotRootMotionScript sets AnimationMixer.root_motion_track (https://docs.godotengine.org/en/stable/classes/class_animationmixer.html#class-animationmixer-property-root-motion-track), a property of the player rather than an import option, from the scene import's import_script/path hook.
const godotRootMotionScript = `@tool
extends EditorScenePostImport

# Written by Kiln: extracts root motion from the model's ground root bone, as rootmotion -mode extract made it.
const ROOT_BONE := __ROOT_BONE__


func _post_import(scene: Node) -> Object:
	var skeletons := scene.find_children("*", "Skeleton3D", true, false)
	if skeletons.is_empty():
		return scene
	var skeleton: Skeleton3D = skeletons[0]
	if skeleton.find_bone(ROOT_BONE) < 0:
		push_warning("kiln: no bone %s in %s" % [ROOT_BONE, skeleton.name])
		return scene
	for player in scene.find_children("*", "AnimationPlayer", true, false):
		var root: Node = player.get_node(player.root_node)
		player.root_motion_track = NodePath(str(root.get_path_to(skeleton)) + ":" + ROOT_BONE)
	return scene
`

// EncodeImportSettings writes s in the import format of engine: a Unity ModelImporter fragment with each clip's loop and root motion flags beside its events and the humanoid avatar, the Unreal sidecar JSON its editor script applies, or a Godot scene .import. NSGo's settings go through importsidecar instead (see ApplyNSGoImportSettings). The output depends only on its inputs.
func EncodeImportSettings(engine string, s ImportSettings, o ImportSettingsOptions) ([]byte, error) {
	switch engine {
	case EngineUnity, EngineUnreal:
		norm, err := normalizeEngineClips(s.Clips)
		if err != nil {
			return nil, err
		}
		if engine == EngineUnity {
			return encodeUnity(norm, o.EngineEventsOptions, &s), nil
		}
		return encodeUnrealSidecar(norm, o.EngineEventsOptions, s.RootBone, true)
	case EngineGodot:
		return EncodeGodotImport(nil, s, o.GodotScript)
	}
	return nil, fmt.Errorf("unknown engine %q: want %s", engine, strings.Join(ImportEngines[:3], ", "))
}

// ApplyNSGoImportSettings sets each analyzed clip's loop in the model section of an NSGo Game import sidecar, keeping what else it holds: a clip already listed keeps its name and has its loop set, unless it is sliced, whose slices keep theirs; the rest are appended in file order.
func ApplyNSGoImportSettings(f *importsettings.File, s ImportSettings) {
	if f.Model == nil {
		f.Model = &importsettings.Model{}
	}
	for _, c := range s.Clips {
		if c.Import == nil || c.Name == "" {
			continue
		}
		loop := c.Import.Loop
		i := slices.IndexFunc(f.Model.Clips, func(mc importsettings.ModelClip) bool { return mc.From == c.Name })
		switch {
		case i < 0:
			f.Model.Clips = append(f.Model.Clips, importsettings.ModelClip{From: c.Name, Loop: &loop})
		case len(f.Model.Clips[i].Slices) == 0:
			f.Model.Clips[i].Loop = &loop
		}
	}
}

// unityClipFlags is the root motion and loop block of one clipAnimations entry. Each line is a serialized field of Unity's ClipAnimationInfo (https://github.com/Unity-Technologies/UnityCsReference/blob/master/Editor/Mono/ImportSettings/AnimationClipInfoProperties.cs); ModelImporterClipAnimation exposes them as loopTime, loopPose (loopBlend), lockRootRotation (loopBlendOrientation), lockRootHeightY (loopBlendPositionY), lockRootPositionXZ (loopBlendPositionXZ), keepOriginalOrientation, keepOriginalPositionY, keepOriginalPositionXZ and cycleOffset (https://docs.unity3d.com/ScriptReference/ModelImporterClipAnimation.html). Without analysis it is Unity's default for a new clip, which clip events -export has always written.
func unityClipFlags(ci *ClipImport) string {
	if ci == nil {
		return "      cycleOffset: 0\n      loop: 0\n      hasAdditiveReferencePose: 0\n      loopTime: 0\n      loopBlend: 0\n      loopBlendOrientation: 0\n      loopBlendPositionY: 0\n      loopBlendPositionXZ: 0\n      keepOriginalOrientation: 0\n      keepOriginalPositionY: 1\n      keepOriginalPositionXZ: 0\n"
	}
	b := func(v bool) int {
		if v {
			return 1
		}
		return 0
	}
	// A loop plays again from its start (Loop Time) with its seam matched (Loop Pose). Root motion an engine should not carry is baked into the pose: none on the ground for an in-place clip, no climb when it ends at its starting height, no turn when it keeps its heading; each is measured from the original root, as Kiln keyed it, rather than Unity's body centre.
	bakeXZ, bakeY, bakeRot, keep := 0, 0, 0, 0
	if r := ci.RootMotion; r != nil {
		bakeXZ, bakeY, bakeRot, keep = b(!r.MovesXZ), b(!r.MovesY), b(!r.Turns), 1
	}
	return fmt.Sprintf("      cycleOffset: 0\n      loop: 0\n      hasAdditiveReferencePose: 0\n      loopTime: %d\n      loopBlend: %d\n      loopBlendOrientation: %d\n      loopBlendPositionY: %d\n      loopBlendPositionXZ: %d\n      keepOriginalOrientation: %d\n      keepOriginalPositionY: 1\n      keepOriginalPositionXZ: %d\n",
		b(ci.Loop), b(ci.Loop), bakeRot, bakeY, bakeXZ, keep, keep)
}

// writeUnityHuman writes the ModelImporter fields after animations: file scale, and with a humanoid the avatar Unity builds from humanDescription (serialized as HumanDescription: https://docs.unity3d.com/ScriptReference/HumanDescription.html) with animationType Human (3, ModelImporterAnimationType.Human), else Generic (2) rooted at the ground root bone.
func writeUnityHuman(b *strings.Builder, s *ImportSettings) {
	// glTF is in metres and Kiln's FBX states its unit, so the file's own scale is the right one.
	b.WriteString("  meshes:\n    globalScale: 1\n    useFileScale: 1\n")
	if len(s.Humanoid) == 0 {
		fmt.Fprintf(b, "  humanDescription:\n    serializedVersion: 3\n    human: []\n    skeleton: []\n    rootMotionBoneName: %s\n    hasTranslationDoF: 0\n  animationType: 2\n", unityYAMLStr(s.RootBone))
		return
	}
	b.WriteString("  humanDescription:\n    serializedVersion: 3\n    human:\n")
	for _, h := range s.Humanoid {
		fmt.Fprintf(b, "    - boneName: %s\n      humanName: %s\n      limit:\n        min: {x: 0, y: 0, z: 0}\n        max: {x: 0, y: 0, z: 0}\n        value: {x: 0, y: 0, z: 0}\n        length: 0\n        modified: 0\n", unityStr(h.Bone), unityStr(h.Human))
	}
	b.WriteString("    skeleton:\n")
	for _, k := range s.Skeleton {
		fmt.Fprintf(b, "    - name: %s\n      parentName: %s\n      position: {x: %s, y: %s, z: %s}\n      rotation: {x: %s, y: %s, z: %s, w: %s}\n      scale: {x: %s, y: %s, z: %s}\n",
			unityStr(k.Name), unityYAMLStr(k.Parent), engf(k.Position[0]), engf(k.Position[1]), engf(k.Position[2]),
			engf(k.Rotation[0]), engf(k.Rotation[1]), engf(k.Rotation[2]), engf(k.Rotation[3]), engf(k.Scale[0]), engf(k.Scale[1]), engf(k.Scale[2]))
	}
	b.WriteString("    armTwist: 0.5\n    foreArmTwist: 0.5\n    upperLegTwist: 0.5\n    legTwist: 0.5\n    armStretch: 0.05\n    legStretch: 0.05\n    feetSpacing: 0\n    globalScale: 1\n    rootMotionBoneName: \n    hasTranslationDoF: 0\n    hasExtraRoot: 0\n    skeletonHasParents: 1\n")
	b.WriteString("  lastHumanDescriptionAvatarSource: {instanceID: 0}\n  autoGenerateAvatarMappingIfUnspecified: 1\n  animationType: 3\n  avatarSetup: 1\n")
}

// unityYAMLStr is unityStr that leaves an empty value empty, as Unity writes an unset name.
func unityYAMLStr(s string) string {
	if s == "" {
		return ""
	}
	return unityStr(s)
}

// unrealRootMotion is how the Unreal script sets a sequence's root motion (https://dev.epicgames.com/documentation/en-us/unreal-engine/python-api/class/AnimSequence): Unreal moves the capsule by the skeleton's root bone, so root motion is enabled only for a clip that keys a ground root bone and travels, locked at its first frame (RootMotionRootLock.ANIM_FIRST_FRAME); an in-place clip on such a root has it forced still (force_root_lock). With the hips as root, or a clip that leaves its travel on the hips, extracting would carry their bounce into the capsule or find nothing, so both stay off.
func unrealRootMotion(ci *ClipImport, rootBone string) (enable, force bool) {
	if ci == nil || ci.RootMotion == nil || rootBone == "" || !ci.RootMotion.OnRootBone {
		return false, false
	}
	moves := ci.RootMotion.Moves()
	return moves, !moves
}
