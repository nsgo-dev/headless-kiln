package animimport

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The parameters an aim offset graph or blend space is driven by, in degrees.
const (
	AimOffsetParamYaw   = "aim_yaw"
	AimOffsetParamPitch = "aim_pitch"
)

// AimOffsetGraph is the NSGo Game animation graph that plays the grid in rep over model: the reference clip as its base layer, unless the reference is the rest pose, and a blend space of the aim clips on an additive layer driven by AimOffsetParamYaw and AimOffsetParamPitch.
func AimOffsetGraph(model string, rep AimOffsetReport) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "type: animgraph\nversion: 1\nname: aim offset\nmodel: %q\nparams:\n  - {name: %s, type: float}\n  - {name: %s, type: float}\nroot:\n  layers:\n", model, AimOffsetParamYaw, AimOffsetParamPitch)
	if rep.Ref != AimOffsetRest {
		fmt.Fprintf(&b, "    - name: base\n      clip: %q\n", rep.Ref)
	}
	fmt.Fprintf(&b, "    - name: aim\n      mode: additive\n      blend2d:\n        paramX: %s\n        paramY: %s\n        samples:\n", AimOffsetParamYaw, AimOffsetParamPitch)
	for _, s := range rep.Samples {
		fmt.Fprintf(&b, "          - {x: %s, y: %s, clip: %q}\n", engf(s.Yaw), engf(s.Pitch), s.Clip)
	}
	return []byte(b.String())
}

// AimOffsetGraphError plays g, an aim offset graph over doc, at yaw and pitch degrees and returns how far in degrees the aim bone of rep's chain points from the target: its forward with the parameters at 0 turned yaw further about the character's up axis and pitch further up, as AimOffsetClips aims.
func AimOffsetGraphError(g *anim3d.Graph, doc *gltf.Document, rep AimOffsetReport, yaw, pitch float64) (float64, error) {
	rig, err := anim3d.NewRigAllSkins(doc)
	if err != nil {
		return 0, err
	}
	rp := animclipedit.NewRigPose(rig)
	chain := make([]animbvh.RigIKAimBone, len(rep.Aim))
	for i, name := range rep.Aim {
		j, ok := rig.BoneIndex(name)
		if !ok {
			return 0, fmt.Errorf("aimoffset: the rig has no bone %q", name)
		}
		chain[i] = animbvh.RigIKAimBone{Joint: j}
	}
	aim := chain[len(chain)-1].Joint
	pose := func(y, p float64) []math3d.Transform {
		g.SetFloat(AimOffsetParamYaw, float32(y))
		g.SetFloat(AimOffsetParamPitch, float32(p))
		local := slices.Clone(rp.RestLocal)
		copy(local, g.Update(0).Joints)
		return rp.Globals(local)
	}
	forward := func(gl []math3d.Transform) math3d.Vec3 {
		return gl[aim].Rot.Mul(rp.RestG[aim].Rot.Inverse()).RotateVec3(math3d.Vec3{Z: 1}).Norm()
	}
	ref := pose(0, 0)
	const deg = math.Pi / 180
	f0 := forward(ref)
	target := aimOffsetTurn(animbvh.AimChainBase(rp, ref, chain), f0, yaw*deg, pitch*deg).RotateVec3(f0)
	got := forward(pose(yaw, pitch))
	return math.Acos(math.Max(-1, math.Min(1, float64(got.Dot(target))))) / deg, nil
}

//go:embed aim_offset_unreal.py
var aimOffsetUnrealScript string

// AimOffsetUnreal is the Unreal Editor Python script that sets the aim sequences of rep up as mesh-space additives on AimOffsetRefClip and builds an AimOffset blend space from them.
func AimOffsetUnreal(rep AimOffsetReport) []byte {
	type sample struct {
		Clip  string  `json:"clip"`
		Yaw   float64 `json:"yaw"`
		Pitch float64 `json:"pitch"`
	}
	var samples []sample
	for _, s := range rep.Samples {
		samples = append(samples, sample{s.Clip, s.Yaw, s.Pitch})
	}
	raw, _ := json.MarshalIndent(samples, "", "    ")
	axis := func(get func(AimOffsetSample) float64) (lo, hi float64, n int) {
		var vals []float64
		for _, s := range rep.Samples {
			if v := get(s); !slices.Contains(vals, v) {
				vals = append(vals, v)
			}
		}
		lo, hi = slices.Min(vals), slices.Max(vals)
		if lo == hi {
			lo, hi = lo-1, hi+1
		}
		return lo, hi, max(len(vals)-1, 1)
	}
	yLo, yHi, yN := axis(func(s AimOffsetSample) float64 { return s.Yaw })
	pLo, pHi, pN := axis(func(s AimOffsetSample) float64 { return s.Pitch })
	r := strings.NewReplacer(
		"__REF__", strconv.Quote(AimOffsetRefClip),
		"__SAMPLES__", string(raw),
		"__YAW_AXIS__", fmt.Sprintf("(%q, %s, %s, %d)", AimOffsetParamYaw, engf(yLo), engf(yHi), yN),
		"__PITCH_AXIS__", fmt.Sprintf("(%q, %s, %s, %d)", AimOffsetParamPitch, engf(pLo), engf(pHi), pN),
	)
	return []byte(r.Replace(aimOffsetUnrealScript))
}

// AimOffsetUnity is a Unity AnimatorController fragment: an additive layer (m_BlendingMode 1, AnimatorLayerBlendingMode.Additive) whose state plays a 2D Freeform Cartesian blend tree (m_BlendType 3, BlendTreeType.FreeformCartesian2D) of the aim clips, serialized as UnityCsReference's BlendTree and ChildMotion fields (https://github.com/Unity-Technologies/UnityCsReference/blob/master/Editor/Mono/BlendTree.bindings.cs). Each clip is referenced by modelGUID and its file ID from clipIDs, the model .meta's internalIDToNameTable, and by fileID 0 when either is unknown, for the Inspector to fill in.
func AimOffsetUnity(rep AimOffsetReport, modelGUID string, clipIDs map[string]string) []byte {
	var b strings.Builder
	b.WriteString("%YAML 1.1\n%TAG !u! tag:unity3d.com,2011:\n")
	b.WriteString("--- !u!91 &9100000\nAnimatorController:\n  m_ObjectHideFlags: 0\n  serializedVersion: 5\n  m_Name: AimOffset\n  m_AnimatorParameters:\n")
	for _, p := range []string{AimOffsetParamYaw, AimOffsetParamPitch} {
		fmt.Fprintf(&b, "  - m_Name: %s\n    m_Type: 1\n    m_DefaultFloat: 0\n    m_DefaultInt: 0\n    m_DefaultBool: 0\n    m_Controller: {fileID: 9100000}\n", p)
	}
	b.WriteString("  m_AnimatorLayers:\n  - serializedVersion: 5\n    m_Name: Aim\n    m_StateMachine: {fileID: 110700000}\n    m_Mask: {fileID: 0}\n    m_Motions: []\n    m_Behaviours: []\n    m_BlendingMode: 1\n    m_SyncedLayerIndex: -1\n    m_DefaultWeight: 1\n    m_IKPass: 0\n    m_SyncedLayerAffectsTiming: 0\n    m_Controller: {fileID: 9100000}\n")
	b.WriteString("--- !u!1107 &110700000\nAnimatorStateMachine:\n  serializedVersion: 6\n  m_ObjectHideFlags: 1\n  m_Name: Aim\n  m_ChildStates:\n  - serializedVersion: 1\n    m_State: {fileID: 110200000}\n    m_Position: {x: 300, y: 100, z: 0}\n  m_ChildStateMachines: []\n  m_AnyStateTransitions: []\n  m_EntryTransitions: []\n  m_StateMachineTransitions: {}\n  m_StateMachineBehaviours: []\n  m_AnyStatePosition: {x: 50, y: 20, z: 0}\n  m_EntryPosition: {x: 50, y: 120, z: 0}\n  m_ExitPosition: {x: 800, y: 120, z: 0}\n  m_ParentStateMachinePosition: {x: 800, y: 20, z: 0}\n  m_DefaultState: {fileID: 110200000}\n")
	b.WriteString("--- !u!1102 &110200000\nAnimatorState:\n  serializedVersion: 6\n  m_ObjectHideFlags: 1\n  m_Name: Aim\n  m_Speed: 1\n  m_CycleOffset: 0\n  m_Transitions: []\n  m_StateMachineBehaviours: []\n  m_Position: {x: 50, y: 50, z: 0}\n  m_IKOnFeet: 0\n  m_WriteDefaultValues: 1\n  m_Mirror: 0\n  m_SpeedParameterActive: 0\n  m_MirrorParameterActive: 0\n  m_CycleOffsetParameterActive: 0\n  m_TimeParameterActive: 0\n  m_Motion: {fileID: 20600000}\n  m_Tag: \n  m_SpeedParameter: \n  m_MirrorParameter: \n  m_CycleOffsetParameter: \n  m_TimeParameter: \n")
	fmt.Fprintf(&b, "--- !u!206 &20600000\nBlendTree:\n  m_ObjectHideFlags: 1\n  m_Name: AimOffset\n  m_Childs:\n")
	for _, s := range rep.Samples {
		motion := "{fileID: 0}"
		if id := clipIDs[s.Clip]; id != "" && modelGUID != "" {
			motion = fmt.Sprintf("{fileID: %s, guid: %s, type: 3}", id, modelGUID)
		}
		fmt.Fprintf(&b, "  - serializedVersion: 2\n    m_Motion: %s\n    m_Threshold: 0\n    m_Position: {x: %s, y: %s}\n    m_TimeScale: 1\n    m_CycleOffset: 0\n    m_DirectBlendParameter: %s\n    m_Mirror: 0\n", motion, engf(s.Yaw), engf(s.Pitch), AimOffsetParamYaw)
	}
	fmt.Fprintf(&b, "  m_BlendParameter: %s\n  m_BlendParameterY: %s\n  m_MinThreshold: 0\n  m_MaxThreshold: 1\n  m_UseAutomaticThresholds: 1\n  m_NormalizedBlendValues: 0\n  m_BlendType: 3\n", AimOffsetParamYaw, AimOffsetParamPitch)
	return []byte(b.String())
}

// UnityMetaClipIDs reads a Unity model .meta: its guid and, from internalIDToNameTable, the file ID of each AnimationClip (class 74) by name.
func UnityMetaClipIDs(meta []byte) (guid string, ids map[string]string) {
	ids = map[string]string{}
	lines := strings.Split(string(meta), "\n")
	for i, l := range lines {
		t := strings.TrimSpace(l)
		if g, ok := strings.CutPrefix(t, "guid: "); ok && guid == "" && !strings.HasPrefix(l, " ") {
			guid = strings.TrimSpace(g)
		}
		id, ok := strings.CutPrefix(t, "74: ")
		if !ok || i+1 >= len(lines) {
			continue
		}
		if name, ok := strings.CutPrefix(strings.TrimSpace(lines[i+1]), "second: "); ok {
			ids[strings.Trim(strings.TrimSpace(name), `'"`)] = strings.TrimSpace(id)
		}
	}
	return guid, ids
}

// AimOffsetGodot is a Godot AnimationNodeBlendSpace2D resource placing an AnimationNodeAnimation of each aim clip at its yaw and pitch, in the .tres text format (https://docs.godotengine.org/en/stable/classes/class_animationnodeblendspace2d.html), for the add input of an AnimationNodeAdd2 over the reference clip.
func AimOffsetGodot(rep AimOffsetReport) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "[gd_resource type=\"AnimationNodeBlendSpace2D\" load_steps=%d format=3]\n\n", len(rep.Samples)+1)
	for i, s := range rep.Samples {
		fmt.Fprintf(&b, "[sub_resource type=\"AnimationNodeAnimation\" id=\"aim_%d\"]\nanimation = &%s\n\n", i, godotStr(s.Clip))
	}
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, s := range rep.Samples {
		lo = [2]float64{math.Min(lo[0], s.Yaw), math.Min(lo[1], s.Pitch)}
		hi = [2]float64{math.Max(hi[0], s.Yaw), math.Max(hi[1], s.Pitch)}
	}
	for i := range lo {
		// Godot keeps max_space above min_space, so a one-angle axis gets a degree either side.
		if lo[i] == hi[i] {
			lo[i], hi[i] = lo[i]-1, hi[i]+1
		}
	}
	fmt.Fprintf(&b, "[resource]\nmin_space = Vector2(%s, %s)\nmax_space = Vector2(%s, %s)\nsnap = Vector2(1, 1)\nx_label = %s\ny_label = %s\n", godotFloat(lo[0]), godotFloat(lo[1]), godotFloat(hi[0]), godotFloat(hi[1]), godotStr(AimOffsetParamYaw), godotStr(AimOffsetParamPitch))
	for i, s := range rep.Samples {
		fmt.Fprintf(&b, "blend_point_%d/node = SubResource(\"aim_%d\")\nblend_point_%d/pos = Vector2(%s, %s)\n", i, i, i, godotFloat(s.Yaw), godotFloat(s.Pitch))
	}
	return []byte(b.String())
}
