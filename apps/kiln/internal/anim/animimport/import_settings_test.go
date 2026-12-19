package animimport

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"flag"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
)

var update = flag.Bool("update", false, "rewrite the Unreal IK Rig goldens in testdata")

func imstClips() ImportSettings {
	return ImportSettings{Clips: []EngineClip{
		{Name: "walk", Duration: 1, Import: &animcore.ClipImport{Loop: true, Interpolation: "LINEAR"}},
		{Name: "die", Duration: 2, Import: &animcore.ClipImport{Interpolation: "LINEAR"}},
	}}
}

// An events fragment, which has no analysis, keeps the flags clip events -export has always written.
func TestUnityEventsFlagsUnchanged(t *testing.T) {
	raw, err := EncodeEngineEvents(EngineUnity, []EngineClip{{Name: "idle", Duration: 1}}, EngineEventsOptions{Model: "a.glb", FPS: 30})
	if err != nil {
		t.Fatal(err)
	}
	want := "      wrapMode: 0\n      orientationOffsetY: 0\n      level: 0\n      cycleOffset: 0\n      loop: 0\n      hasAdditiveReferencePose: 0\n      loopTime: 0\n      loopBlend: 0\n      loopBlendOrientation: 0\n      loopBlendPositionY: 0\n      loopBlendPositionXZ: 0\n      keepOriginalOrientation: 0\n      keepOriginalPositionY: 1\n      keepOriginalPositionXZ: 0\n      heightFromFeet: 0\n      mirror: 0\n"
	if !strings.Contains(string(raw), want) || strings.Contains(string(raw), "humanDescription") || !strings.HasPrefix(string(raw), "# Kiln clip events for a.glb") {
		t.Fatalf("events fragment changed:\n%s", raw)
	}
}

func TestGodotImportMergeKeepsGodotsSettings(t *testing.T) {
	existing := `[remap]

importer="scene"
importer_type="PackedScene"
uid="uid://b7x"
path="res://.godot/imported/hero.glb-abc.scn"

[deps]

source_file="res://hero.glb"

[params]

nodes/root_type=""
import_script/path="res://mine.gd"
_subresources={
"animations": {
"walk": {
"save_to_file/enabled": true,
"save_to_file/path": "res://walk, \"fast\".res",
"settings/loop_mode": 0
}
},
"nodes": {
"PATH:Skeleton3D": {
"retarget/bone_map": Object(BoneMap,"resource_local_to_scene":false)
}
}
}
gltf/embedded_image_handling=1
`
	got, err := EncodeGodotImport([]byte(existing), imstClips(), "res://hero.import.gd")
	if err != nil {
		t.Fatal(err)
	}
	text := string(got)
	for _, keep := range []string{`uid="uid://b7x"`, "[deps]", `nodes/root_type=""`, `import_script/path="res://mine.gd"`, `"save_to_file/path": "res://walk, \"fast\".res"`, `"retarget/bone_map": Object(BoneMap,"resource_local_to_scene":false)`, "gltf/embedded_image_handling=1"} {
		if !strings.Contains(text, keep) {
			t.Errorf("merge lost %s:\n%s", keep, text)
		}
	}
	if !strings.Contains(text, "\"settings/loop_mode\": 1\n}") || !strings.Contains(text, "\"die\": {\n\"settings/loop_mode\": 0\n}") || strings.Contains(text, "hero.import.gd") {
		t.Fatalf("merge did not set the loops, or replaced the project's own import script:\n%s", text)
	}
	again, err := EncodeGodotImport(got, imstClips(), "res://hero.import.gd")
	if err != nil || string(again) != text {
		t.Fatalf("a second merge changed the file (%v):\n%s", err, again)
	}
	if _, err := EncodeGodotImport([]byte("[params]\n_subresources={\n\"animations\": {\n"), imstClips(), ""); err == nil {
		t.Errorf("an unclosed _subresources merged")
	}
}

func TestApplyNSGoImportSettingsKeepsSlicesAndNames(t *testing.T) {
	yes := true
	f := &importsettings.File{Version: importsettings.MinVersion, Model: &importsettings.Model{
		Scale: 0.01,
		Clips: []importsettings.ModelClip{
			{From: "die", Name: "death", Loop: &yes},
			{From: "walk", Slices: []importsettings.ModelSlice{{Name: "step", Start: 0, End: 10}}},
		},
	}}
	s := imstClips()
	s.Clips = append(s.Clips, EngineClip{Name: "run", Import: &animcore.ClipImport{Loop: true}})
	ApplyNSGoImportSettings(f, s)
	raw, err := importsettings.Encode(f)
	if err != nil {
		t.Fatal(err)
	}
	back, err := importsettings.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	c := back.Model.Clips
	if back.Model.Scale != 0.01 || len(c) != 3 || c[0].Name != "death" || *c[0].Loop || c[1].Loop != nil || len(c[1].Slices) != 1 || c[2].From != "run" || !*c[2].Loop {
		t.Fatalf("clips %+v", c)
	}
}

func TestUnityHumanName(t *testing.T) {
	for slot, want := range map[string]string{"hips": "Hips", "upper_chest": "UpperChest", "toe_r": "RightToes", "pinky_distal_l": "Left Little Distal", "thumb_proximal_r": "Right Thumb Proximal"} {
		if got := unityHumanName(slot); got != want {
			t.Errorf("%s: %q, want %q", slot, got, want)
		}
	}
}

// ikrtNode is one joint of a test skeleton: its parent and its translation from it, in metres, glTF's +Y up and the character's left along +X.
type ikrtNode struct {
	name, parent string
	t            [3]float64
}

// ikrtGLB is a .glb of nodes, in order, as one skin's joints, with no mesh.
func ikrtGLB(t *testing.T, nodes []ikrtNode) []byte {
	t.Helper()
	idx := map[string]int{}
	for i, n := range nodes {
		idx[n.name] = i
	}
	jn := make([]map[string]any, len(nodes))
	joints := make([]int, len(nodes))
	var roots []int
	for i, n := range nodes {
		jn[i] = map[string]any{"name": n.name, "translation": n.t}
		joints[i] = i
		if n.parent == "" {
			roots = append(roots, i)
		}
	}
	for i, n := range nodes {
		if n.parent != "" {
			p := jn[idx[n.parent]]
			c, _ := p["children"].([]int)
			p["children"] = append(c, i)
		}
	}
	raw, err := json.Marshal(map[string]any{"asset": map[string]any{"version": "2.0"}, "scene": 0, "scenes": []any{map[string]any{"nodes": roots}}, "nodes": jn, "skins": []any{map[string]any{"joints": joints}}})
	if err != nil {
		t.Fatal(err)
	}
	for len(raw)%4 != 0 {
		raw = append(raw, ' ')
	}
	var b bytes.Buffer
	b.WriteString("glTF")
	_ = binary.Write(&b, binary.LittleEndian, []uint32{2, uint32(12 + 8 + len(raw)), uint32(len(raw)), 0x4E4F534A})
	b.Write(raw)
	return b.Bytes()
}

// ikrtHumanoid is a humanoid skeleton named as Unity's HumanBodyBones, its arms dropDeg below level from shoulder to hand, with toes and, when fingers is set, three bones of every finger.
func ikrtHumanoid(fingers bool, dropDeg float64) []ikrtNode {
	n := func(slot string) string {
		s, _ := animcore.StandardBoneName(animcore.RigConventionUnity, slot)
		return s
	}
	out := []ikrtNode{
		{n("hips"), "", [3]float64{0, 1, 0}},
		{n("spine"), n("hips"), [3]float64{0, 0.1, 0}},
		{n("chest"), n("spine"), [3]float64{0, 0.15, 0}},
		{n("upper_chest"), n("chest"), [3]float64{0, 0.15, 0}},
		{n("neck"), n("upper_chest"), [3]float64{0, 0.1, 0}},
		{n("head"), n("neck"), [3]float64{0, 0.1, 0}},
	}
	c, s := 0.25*math.Cos(dropDeg*math.Pi/180), -0.25*math.Sin(dropDeg*math.Pi/180)
	for _, side := range []struct {
		k string
		x float64
	}{{"l", 1}, {"r", -1}} {
		k := "_" + side.k
		out = append(out,
			ikrtNode{n("shoulder" + k), n("upper_chest"), [3]float64{0.05 * side.x, 0.05, 0}},
			ikrtNode{n("upper_arm" + k), n("shoulder" + k), [3]float64{0.1 * side.x, 0, 0}},
			ikrtNode{n("lower_arm" + k), n("upper_arm" + k), [3]float64{c * side.x, s, 0}},
			ikrtNode{n("hand" + k), n("lower_arm" + k), [3]float64{c * side.x, s, 0}})
		if fingers {
			for i, f := range []string{"thumb", "index", "middle", "ring", "pinky"} {
				parent := n("hand" + k)
				for _, seg := range []string{"proximal", "intermediate", "distal"} {
					b := n(f + "_" + seg + k)
					out = append(out, ikrtNode{b, parent, [3]float64{0.03 * side.x, 0, 0.02 * float64(i-2)}})
					parent = b
				}
			}
		}
		out = append(out,
			ikrtNode{n("upper_leg" + k), n("hips"), [3]float64{0.1 * side.x, -0.05, 0}},
			ikrtNode{n("lower_leg" + k), n("upper_leg" + k), [3]float64{0, -0.45, 0}},
			ikrtNode{n("foot" + k), n("lower_leg" + k), [3]float64{0, -0.45, 0}},
			ikrtNode{n("toe" + k), n("foot" + k), [3]float64{0, -0.05, 0.1}})
	}
	return out
}

func ikrtAnalyze(t *testing.T, nodes []ikrtNode) ImportSettings {
	t.Helper()
	s, err := AnalyzeImportSettings(ikrtGLB(t, nodes), "hero.glb")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ikrtEncode(t *testing.T, s ImportSettings, target string) (raw []byte, doc unrealIKRigDoc) {
	t.Helper()
	raw, err := EncodeUnrealIKRig(s, "hero.glb", target)
	if err != nil || raw == nil {
		t.Fatalf("EncodeUnrealIKRig: %v (%d bytes)", err, len(raw))
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	return raw, doc
}

// ikrtGolden compares got with testdata/name, rewriting it with -update.
func ikrtGolden(t *testing.T, name string, got []byte) {
	t.Helper()
	p := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, got, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(p)
	if err != nil {
		t.Fatalf("%v (run with -update to write it)", err)
	}
	if !bytes.Equal(got, want) {
		t.Errorf("%s differs from its golden (run with -update if the change is meant):\n%s", name, got)
	}
}

// A humanoid's IK Rig has the UE5 mannequin's chains from its own bones, the limbs' goals on hands and feet, the hips as retarget root and its A-pose arms, and retargets onto IK_Mannequin.
func TestUnrealIKRigHumanoid(t *testing.T) {
	s := ikrtAnalyze(t, ikrtHumanoid(true, 45))
	raw, doc := ikrtEncode(t, s, "")
	want := []IKChain{
		{"Spine", "Spine", "UpperChest", ""}, {"Neck", "Neck", "Neck", ""}, {"Head", "Head", "Head", ""},
		{"LeftClavicle", "LeftShoulder", "LeftShoulder", ""}, {"LeftArm", "LeftUpperArm", "LeftHand", "LeftHandGoal"},
		{"RightClavicle", "RightShoulder", "RightShoulder", ""}, {"RightArm", "RightUpperArm", "RightHand", "RightHandGoal"},
		{"LeftLeg", "LeftUpperLeg", "LeftToes", "LeftFootGoal"}, {"RightLeg", "RightUpperLeg", "RightToes", "RightFootGoal"},
	}
	for _, side := range []string{"Left", "Right"} {
		for _, f := range []string{"Thumb", "Index", "Middle", "Ring", "Little"} {
			chain := strings.Replace(side+f, "Little", "Pinky", 1)
			want = append(want, IKChain{chain, side + f + "Proximal", side + f + "Distal", ""})
		}
	}
	if !slices.Equal(doc.Chains, want) {
		t.Errorf("chains\n%+v\nwant\n%+v", doc.Chains, want)
	}
	goals := []IKGoal{{"LeftHandGoal", "LeftHand"}, {"RightHandGoal", "RightHand"}, {"LeftFootGoal", "LeftFoot"}, {"RightFootGoal", "RightFoot"}}
	if !slices.Equal(doc.Goals, goals) || !slices.Equal(doc.Solver.Goals, []string{"LeftHandGoal", "RightHandGoal", "LeftFootGoal", "RightFootGoal"}) || doc.Solver.Start != "Hips" || doc.Solver.Type != "full_body_ik" {
		t.Errorf("goals %+v, solver %+v: want a Full Body IK solver from the hips to the hands and feet", doc.Goals, doc.Solver)
	}
	if doc.RetargetRoot != "Hips" || doc.Profile != IKRigHumanoid || doc.IKRig != "IK_hero" || doc.Retargeter != "RTG_hero" || doc.TargetIKRig != UnrealMannequinIKRig || doc.SkeletalMesh != "hero" {
		t.Errorf("sidecar %+v", doc)
	}
	if r := doc.RestPose; r == nil || r.Pose != "a-pose" || len(r.Arms) != 2 || r.Arms[0].DropDeg != "45" || r.Arms[1].Chain != "RightArm" || !slices.Equal(r.Arms[1].Bones, []string{"RightUpperArm", "RightLowerArm", "RightHand"}) {
		t.Errorf("rest pose %+v, want both arms 45 degrees down", doc.RestPose)
	}
	ikrtGolden(t, "hero.ikrig.unreal.json", raw)
	ikrtGolden(t, "hero.ikrig.unreal.py", UnrealIKRigScript())
	if again, _ := ikrtEncode(t, ikrtAnalyze(t, ikrtHumanoid(true, 45)), ""); !bytes.Equal(again, raw) {
		t.Error("a second analysis wrote another sidecar")
	}
}

// A humanoid without fingers gets no finger chains, its level arms read as a T-pose, a ground root becomes the Root chain, and a target replaces the mannequin's.
func TestUnrealIKRigNoFingers(t *testing.T) {
	nodes := append([]ikrtNode{{"Root", "", [3]float64{}}}, ikrtHumanoid(false, 0)...)
	nodes[1].parent = "Root"
	s := ikrtAnalyze(t, nodes)
	doc0, err := gltf.Load(ikrtGLB(t, nodes), nil)
	if err != nil {
		t.Fatal(err)
	}
	bm, err := animcore.DetectRigBoneMap(doc0)
	if err != nil {
		t.Fatal(err)
	}
	s.IKRig = analyzeIKRig(doc0, &bm, "Root")
	_, doc := ikrtEncode(t, s, "/Game/Rigs/IK_Hero2")
	var names []string
	for _, c := range doc.Chains {
		names = append(names, c.Name)
	}
	if want := []string{"Root", "Spine", "Neck", "Head", "LeftClavicle", "LeftArm", "RightClavicle", "RightArm", "LeftLeg", "RightLeg"}; !slices.Equal(names, want) {
		t.Errorf("chains %v, want %v", names, want)
	}
	if doc.Chains[0].Start != "Root" || doc.Chains[0].End != "Root" || doc.RetargetRoot != "Hips" {
		t.Errorf("root chain %+v, retarget root %s", doc.Chains[0], doc.RetargetRoot)
	}
	if doc.TargetIKRig != "/Game/Rigs/IK_Hero2" || doc.RestPose == nil || doc.RestPose.Pose != "t-pose" || doc.RestPose.Arms[0].DropDeg != "0" {
		t.Errorf("target %s, rest pose %+v: want the given target and a T-pose", doc.TargetIKRig, doc.RestPose)
	}
}

// ikrtQuadruped is a dog-sized skeleton named for NSGo Game's quadruped roles, facing +Z, with a three-bone tail.
func ikrtQuadruped() []ikrtNode {
	out := []ikrtNode{
		{"Hips", "", [3]float64{0, 0.5, -0.3}},
		{"Spine", "Hips", [3]float64{0, 0, 0.2}},
		{"Chest", "Spine", [3]float64{0, 0, 0.2}},
		{"Neck", "Chest", [3]float64{0, 0.1, 0.15}},
		{"Head", "Neck", [3]float64{0, 0.1, 0.1}},
		{"Tail1", "Hips", [3]float64{0, 0, -0.1}},
		{"Tail2", "Tail1", [3]float64{0, 0, -0.1}},
		{"Tail3", "Tail2", [3]float64{0, 0, -0.1}},
	}
	for _, side := range []struct {
		k string
		x float64
	}{{"Left", 1}, {"Right", -1}} {
		f, h := "Front"+side.k, "Hind"+side.k
		out = append(out,
			ikrtNode{f + "Shoulder", "Chest", [3]float64{0.08 * side.x, 0, 0}},
			ikrtNode{f + "UpperLeg", f + "Shoulder", [3]float64{0, -0.1, 0}},
			ikrtNode{f + "LowerLeg", f + "UpperLeg", [3]float64{0, -0.18, 0}},
			ikrtNode{f + "Foot", f + "LowerLeg", [3]float64{0, -0.17, 0}},
			ikrtNode{f + "Toe", f + "Foot", [3]float64{0, -0.03, 0.04}},
			ikrtNode{h + "UpperLeg", "Hips", [3]float64{0.08 * side.x, -0.05, 0}},
			ikrtNode{h + "LowerLeg", h + "UpperLeg", [3]float64{0, -0.2, 0}},
			ikrtNode{h + "Foot", h + "LowerLeg", [3]float64{0, -0.2, 0}},
			ikrtNode{h + "Toe", h + "Foot", [3]float64{0, -0.03, 0.04}})
	}
	return out
}

// A quadruped's IK Rig has its spine, legs and tail as chains and goals on its four feet; Unreal has no quadruped to retarget to, so only a given target makes a retargeter.
func TestUnrealIKRigQuadruped(t *testing.T) {
	s := ikrtAnalyze(t, ikrtQuadruped())
	_, doc := ikrtEncode(t, s, "")
	want := []IKChain{
		{"Spine", "Spine", "Chest", ""}, {"Neck", "Neck", "Neck", ""}, {"Head", "Head", "Head", ""},
		{"FrontLeftShoulder", "FrontLeftShoulder", "FrontLeftShoulder", ""}, {"FrontLeftLeg", "FrontLeftUpperLeg", "FrontLeftToe", "FrontLeftFootGoal"},
		{"FrontRightShoulder", "FrontRightShoulder", "FrontRightShoulder", ""}, {"FrontRightLeg", "FrontRightUpperLeg", "FrontRightToe", "FrontRightFootGoal"},
		{"HindLeftLeg", "HindLeftUpperLeg", "HindLeftToe", "HindLeftFootGoal"}, {"HindRightLeg", "HindRightUpperLeg", "HindRightToe", "HindRightFootGoal"},
		{"Tail", "Tail1", "Tail3", ""},
	}
	if doc.Profile != IKRigQuadruped || !slices.Equal(doc.Chains, want) || doc.RetargetRoot != "Hips" {
		t.Errorf("profile %s chains\n%+v\nwant\n%+v", doc.Profile, doc.Chains, want)
	}
	if len(doc.Goals) != 4 || doc.Goals[3] != (IKGoal{"HindRightFootGoal", "HindRightFoot"}) || doc.RestPose != nil || doc.Retargeter != "" || doc.TargetIKRig != "" {
		t.Errorf("goals %+v, rest pose %+v, retargeter %q onto %q: want four paw goals and no retargeter", doc.Goals, doc.RestPose, doc.Retargeter, doc.TargetIKRig)
	}
	if _, doc := ikrtEncode(t, s, "/Game/Dog/IK_Dog"); doc.Retargeter != "RTG_hero" || doc.TargetIKRig != "/Game/Dog/IK_Dog" {
		t.Errorf("with a target: retargeter %q onto %q", doc.Retargeter, doc.TargetIKRig)
	}
}

// A rig that is neither a humanoid nor a quadruped gets no IK Rig.
func TestUnrealIKRigNone(t *testing.T) {
	s := ikrtAnalyze(t, []ikrtNode{{"Base", "", [3]float64{}}, {"Arm", "Base", [3]float64{0, 1, 0}}})
	if raw, err := EncodeUnrealIKRig(s, "crane.glb", ""); s.IKRig != nil || raw != nil || err != nil {
		t.Fatalf("IK Rig %+v, sidecar %s, %v", s.IKRig, raw, err)
	}
}

// ikrtStub is a stand-in for the editor's unreal module, as much of it as the IK Rig script calls, with the signatures of the 5.3 Python API; it records every call that changes an asset.
const ikrtStub = `import atexit, json, os
CALLS = []
POSE = json.load(open(os.environ["KILN_STUB_POSE"]))
def _rec(*a): CALLS.append([str(x) for x in a])
atexit.register(lambda: json.dump(CALLS, open(os.environ["KILN_STUB_OUT"], "w")))
def log(m): _rec("log", m)
def log_warning(m): _rec("warning", m)
class _E:
    def __init__(self, n): self.n = n
    def __str__(self): return self.n
class RetargetSourceOrTarget: SOURCE, TARGET = _E("SOURCE"), _E("TARGET")
class AutoMapChainType: EXACT, FUZZY = _E("EXACT"), _E("FUZZY")
class RetargetAutoAlignMethod: CHAIN_TO_CHAIN = _E("CHAIN_TO_CHAIN")
class Vector:
    def __init__(self, x, y, z): self.x, self.y, self.z = x, y, z
class Quat:
    def __init__(self, x=0.0, y=0.0, z=0.0, w=1.0): self.x, self.y, self.z, self.w = x, y, z, w
    def __str__(self): return "%.4f %.4f %.4f %.4f" % (self.x, self.y, self.z, self.w)
class Transform:
    def __init__(self, t, r): self.translation, self.rotation = t, r
class _Asset:
    def __init__(self, path): self.path = path
    def get_path_name(self): return self.path + "." + self.get_name()
    def get_name(self): return self.path.rsplit("/", 1)[-1]
class SkeletalMesh(_Asset): pass
class IKRigDefinition(_Asset): pass
class IKRetargeter(_Asset): pass
class IKRigDefinitionFactory: pass
class IKRetargetFactory: pass
class IKRigFBIKSolver: pass
MANNY = "/Game/Characters/Mannequins/Rigs/IK_Mannequin"
ASSETS = {"/Game/Hero/SKM_hero": SkeletalMesh("/Game/Hero/SKM_hero"), "/Game/Hero/T_hero": _Asset("/Game/Hero/T_hero"), MANNY: IKRigDefinition(MANNY)}
class EditorAssetLibrary:
    @staticmethod
    def list_assets(folder, recursive=True, include_folder=False): return [p + "." + p.rsplit("/", 1)[-1] for p in ASSETS if p.startswith(folder + "/")]
    @staticmethod
    def does_asset_exist(p): return p.split(".")[0] in ASSETS
    @staticmethod
    def load_asset(p): return ASSETS.get(p.split(".")[0])
    @staticmethod
    def save_loaded_asset(a): _rec("save", a.path)
def load_asset(p): return ASSETS.get(p)
class _Tools:
    def create_asset(self, name, folder, cls, factory):
        a = ASSETS[folder + "/" + name] = cls(folder + "/" + name)
        _rec("create_asset", a.path, cls.__name__, type(factory).__name__)
        return a
class AssetToolsHelpers:
    @staticmethod
    def get_asset_tools(): return _Tools()
class _Named:
    def __init__(self, key, name, **kw): self.key, self.name, self.kw = key, name, kw
    def get_editor_property(self, k):
        assert k == self.key, k
        return self.name
class IKRigController:
    _all = {}
    @classmethod
    def get_controller(cls, rig):
        if rig.path not in cls._all:
            cls._all[rig.path] = cls(rig)
        return cls._all[rig.path]
    def __init__(self, rig):
        self.rig, self.solvers, self.goals, self.chains = rig, [], [], []
        self.pose = POSE["target" if rig.path == MANNY else "source"]
        if rig.path == MANNY:
            for n, s, e in POSE["target_chains"]:
                self.chains.append(_Named("chain_name", n, start=s, end=e))
    def set_skeletal_mesh(self, m): _rec("set_skeletal_mesh", self.rig.path, m.path); return True
    def get_num_solvers(self): return len(self.solvers)
    def remove_solver(self, i): self.solvers.pop(i)
    def get_all_goals(self): return list(self.goals)
    def remove_goal(self, g): self.goals = [x for x in self.goals if x.name != g]
    def get_retarget_chains(self): return list(self.chains)
    def remove_retarget_chain(self, c): self.chains = [x for x in self.chains if x.name != c]
    def set_retarget_root(self, b): _rec("set_retarget_root", b)
    def add_new_goal(self, g, b): _rec("add_new_goal", g, b); self.goals.append(_Named("goal_name", g)); return g
    def add_solver(self, c): _rec("add_solver", c.__name__); self.solvers.append(c); return len(self.solvers) - 1
    def set_root_bone(self, b, i): _rec("set_root_bone", b, i)
    def connect_goal_to_solver(self, g, i): _rec("connect_goal_to_solver", g, i); return True
    def add_retarget_chain(self, n, s, e, g): _rec("add_retarget_chain", n, s, e, g); self.chains.append(_Named("chain_name", n, start=s, end=e)); return n
    def get_retarget_chain_start_bone(self, n): return [c for c in self.chains if c.name == n][0].kw["start"]
    def get_retarget_chain_end_bone(self, n): return [c for c in self.chains if c.name == n][0].kw["end"]
    def get_ref_pose_transform_of_bone(self, b): return Transform(Vector(*self.pose[b]), Quat())
class IKRetargeterController:
    @classmethod
    def get_controller(cls, rtg): return cls()
    def set_ik_rig(self, side, rig): _rec("set_ik_rig", side, rig.path)
    def auto_map_chains(self, t, force): _rec("auto_map_chains", t, force)
    def set_source_chain(self, s, t): _rec("set_source_chain", s, t); return True
    def get_retarget_poses(self, side): return {}
    def create_retarget_pose(self, n, side): _rec("create_retarget_pose", n, side); return n
    def set_current_retarget_pose(self, n, side): _rec("set_current_retarget_pose", n, side); return True
    def set_rotation_offset_for_retarget_pose_bone(self, b, q, side): _rec("set_rotation_offset_for_retarget_pose_bone", b, q, side)
if os.environ.get("KILN_STUB_ALIGN") == "1":
    IKRetargeterController.auto_align_bones = lambda self, bones, method, side: _rec("auto_align_bones", ",".join(bones), method, side)
`

// The IK Rig script, run against a stand-in for the editor's unreal module, adds every chain and goal of the sidecar to the IK Rig, maps every chain the target shares onto it, and turns the A-pose arms of the source to the target's T-pose: by auto-alignment where the engine has it (5.4), else by an offset that turns each arm 45 degrees up (5.3).
func TestUnrealIKRigScriptRuns(t *testing.T) {
	py, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("no python3 to run the script with")
	}
	dir := t.TempDir()
	raw, doc := ikrtEncode(t, ikrtAnalyze(t, ikrtHumanoid(true, 45)), "")
	script := filepath.Join(dir, "hero.ikrig.unreal.py")
	stub := filepath.Join(dir, "stub")
	pose, _ := json.Marshal(map[string]any{
		"source": map[string][3]float64{"LeftUpperArm": {10, 0, 150}, "LeftHand": {45.3553, 0, 114.6447}, "RightUpperArm": {-10, 0, 150}, "RightHand": {-45.3553, 0, 114.6447}},
		"target": map[string][3]float64{"upperarm_l": {15, 0, 150}, "hand_l": {65, 0, 150}, "upperarm_r": {-15, 0, 150}, "hand_r": {-65, 0, 150}},
		"target_chains": [][3]string{{"Root", "root", "root"}, {"Spine", "spine_01", "spine_05"}, {"Neck", "neck_01", "neck_02"}, {"Head", "head", "head"}, {"LeftClavicle", "clavicle_l", "clavicle_l"}, {"RightClavicle", "clavicle_r", "clavicle_r"},
			{"LeftArm", "upperarm_l", "hand_l"}, {"RightArm", "upperarm_r", "hand_r"}, {"LeftLeg", "thigh_l", "ball_l"}, {"RightLeg", "thigh_r", "ball_r"}, {"LeftIndex", "index_metacarpal_l", "index_03_l"}, {"LeftHandIK", "ik_hand_l", "ik_hand_l"}},
	})
	for p, data := range map[string][]byte{script: UnrealIKRigScript(), strings.TrimSuffix(script, ".py") + ".json": raw, filepath.Join(stub, "unreal.py"): []byte(ikrtStub), filepath.Join(dir, "pose.json"): pose} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(align string) [][]string {
		t.Helper()
		out := filepath.Join(dir, "calls"+align+".json")
		cmd := exec.Command(py, "-c", "import runpy, sys; sys.path.insert(0, sys.argv[1]); sys.argv = sys.argv[2:]; runpy.run_path(sys.argv[0], run_name='__main__')", stub, script, "/Game/Hero")
		cmd.Env = append(os.Environ(), "KILN_STUB_POSE="+filepath.Join(dir, "pose.json"), "KILN_STUB_OUT="+out, "KILN_STUB_ALIGN="+align)
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("script: %v\n%s", err, msg)
		}
		var calls [][]string
		if err := json.Unmarshal(ikrtRead(t, out), &calls); err != nil {
			t.Fatal(err)
		}
		return calls
	}
	has := func(calls [][]string, want ...string) bool {
		return slices.ContainsFunc(calls, func(c []string) bool { return slices.Equal(c, want) })
	}
	for _, align := range []string{"1", "0"} {
		calls := run(align)
		for _, want := range [][]string{
			{"create_asset", "/Game/Hero/IK_hero", "IKRigDefinition", "IKRigDefinitionFactory"},
			{"set_skeletal_mesh", "/Game/Hero/IK_hero", "/Game/Hero/SKM_hero"},
			{"set_retarget_root", "Hips"}, {"add_solver", "IKRigFBIKSolver"}, {"set_root_bone", "Hips", "0"},
			{"create_asset", "/Game/Hero/RTG_hero", "IKRetargeter", "IKRetargetFactory"},
			{"set_ik_rig", "SOURCE", "/Game/Hero/IK_hero"}, {"set_ik_rig", "TARGET", UnrealMannequinIKRig}, {"auto_map_chains", "FUZZY", "True"},
			{"create_retarget_pose", "Kiln_a_pose_aligned", "SOURCE"}, {"set_current_retarget_pose", "Kiln_a_pose_aligned", "SOURCE"},
		} {
			if !has(calls, want...) {
				t.Errorf("align %s: no call %v in\n%v", align, want, calls)
			}
		}
		for _, g := range doc.Goals {
			if !has(calls, "add_new_goal", g.Name, g.Bone) || !has(calls, "connect_goal_to_solver", g.Name, "0") {
				t.Errorf("align %s: goal %s not added and connected", align, g.Name)
			}
		}
		for _, c := range doc.Chains {
			if !has(calls, "add_retarget_chain", c.Name, c.Start, c.End, c.Goal) {
				t.Errorf("align %s: chain %+v not added", align, c)
			}
			if shared := c.Name != "RightIndex" && !strings.HasSuffix(c.Name, "Thumb") && !strings.HasSuffix(c.Name, "Middle") && !strings.HasSuffix(c.Name, "Ring") && !strings.HasSuffix(c.Name, "Pinky"); shared != has(calls, "set_source_chain", c.Name, c.Name) {
				t.Errorf("align %s: chain %s mapped %v, want %v (as the target has it)", align, c.Name, !shared, shared)
			}
		}
		if align == "1" {
			if !has(calls, "auto_align_bones", "LeftUpperArm,LeftLowerArm,LeftHand,RightUpperArm,RightLowerArm,RightHand", "CHAIN_TO_CHAIN", "SOURCE") {
				t.Errorf("no auto-alignment of the arms in\n%v", calls)
			}
			continue
		}
		// Turning (1, 0, -1) onto (1, 0, 0) is 45 degrees about -Y, and the right arm's mirror about +Y.
		if !has(calls, "set_rotation_offset_for_retarget_pose_bone", "LeftUpperArm", "0.0000 -0.3827 0.0000 0.9239", "SOURCE") || !has(calls, "set_rotation_offset_for_retarget_pose_bone", "RightUpperArm", "0.0000 0.3827 0.0000 0.9239", "SOURCE") {
			t.Errorf("no arm offsets in\n%v", calls)
		}
	}
}

func ikrtRead(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
