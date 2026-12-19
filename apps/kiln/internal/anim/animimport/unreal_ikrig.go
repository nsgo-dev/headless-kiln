package animimport

import (
	_ "embed"
	"encoding/json"
	"math"
	"regexp"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// The rig profiles an Unreal IK Rig is written for.
const (
	IKRigHumanoid  = "humanoid"
	IKRigQuadruped = "quadruped"
)

// UnrealMannequinIKRig is the IK Rig of Unreal's UE5 Manny and Quinn, at the path the Third Person template installs it (https://dev.epicgames.com/documentation/en-us/unreal-engine/using-python-to-create-and-edit-ik-rigs-in-unreal-engine loads it from there), which a humanoid's IK Retargeter targets unless told otherwise.
const UnrealMannequinIKRig = "/Game/Characters/Mannequins/Rigs/IK_Mannequin"

// IKChain is one retarget chain of an IK Rig: its bones run from Start down to End, and Goal, when set, is the IK goal the chain's end is solved to.
type IKChain struct {
	Name  string `json:"name"`
	Start string `json:"start"`
	End   string `json:"end"`
	Goal  string `json:"goal,omitempty"`
}

// IKGoal is an IK goal placed on a bone.
type IKGoal struct {
	Name string `json:"name"`
	Bone string `json:"bone"`
}

// IKArm is one arm of a humanoid's rest pose: the chain it is, its bones from the upper arm to the hand, and how far the line from the upper arm to the hand points below level, in degrees.
type IKArm struct {
	Chain   string
	Bones   []string
	DropDeg float64
}

// IKRig is a rig's retarget chains, IK goals and retarget root as Unreal's IK Rig takes them, from Kiln's humanoid or NSGo Game's quadruped roles.
type IKRig struct {
	Profile      string
	RetargetRoot string
	Chains       []IKChain
	Goals        []IKGoal
	// Arms, for a humanoid, say how its rest pose holds the arms, which the retargeter matches to the target's.
	Arms []IKArm
}

// ikTPoseMaxDrop is how far, in degrees, an arm may point below level for the rest pose to count as a T-pose; lower arms make an A-pose.
const ikTPoseMaxDrop = 15

// RestPose is "t-pose" when both arms are within ikTPoseMaxDrop of level, else "a-pose".
func (r *IKRig) RestPose() string {
	for _, a := range r.Arms {
		if a.DropDeg > ikTPoseMaxDrop {
			return "a-pose"
		}
	}
	return "t-pose"
}

// ikRigNodes indexes doc's nodes by name, with their parents and rest world positions.
type ikRigNodes struct {
	doc   *gltf.Document
	index map[string]int
}

func newIKRigNodes(doc *gltf.Document) ikRigNodes {
	_ = doc.ComputeWorldMatrices()
	n := ikRigNodes{doc: doc, index: map[string]int{}}
	for i, nd := range doc.Nodes {
		if _, dup := n.index[nd.Name]; nd.Name != "" && !dup {
			n.index[nd.Name] = i
		}
	}
	return n
}

func (n ikRigNodes) pos(name string) math3d.Vec3 {
	m := n.doc.Nodes[n.index[name]].WorldMatrix
	return math3d.Vec3{X: m[12], Y: m[13], Z: m[14]}
}

// below reports whether bone lies on or under top in the hierarchy, which an IK Rig chain's end must.
func (n ikRigNodes) below(bone, top string) bool {
	t, ok := n.index[top]
	if !ok {
		return false
	}
	for p, ok := n.index[bone]; ok && p >= 0; p = n.doc.Nodes[p].Parent {
		if p == t {
			return true
		}
	}
	return false
}

// ikChainSpec is a chain by its roles: it starts at start, ends at the first of ends mapped under it, else at start, and solves the goal bone to the goal named goalName.
type ikChainSpec struct {
	name, start    string
	ends           []string
	goal, goalName string
}

// build adds the chains and goals of specs to r, skipping a chain whose start bone does not map.
func (n ikRigNodes) build(r *IKRig, bone func(string) string, specs []ikChainSpec) {
	for _, s := range specs {
		start := bone(s.start)
		if start == "" {
			continue
		}
		end := start
		for _, e := range s.ends {
			if b := bone(e); b != "" && n.below(b, start) {
				end = b
				break
			}
		}
		c := IKChain{Name: s.name, Start: start, End: end}
		if g := bone(s.goal); s.goal != "" && g != "" && n.below(g, start) && n.below(end, g) {
			c.Goal = s.goalName
			r.Goals = append(r.Goals, IKGoal{Name: c.Goal, Bone: g})
		}
		r.Chains = append(r.Chains, c)
	}
}

// humanoidIKChains are the chains of a humanoid, named as the UE5 mannequin's IK Rig names its own (Spine, Neck, Head, LeftArm, RightArm, LeftLeg, RightLeg, as https://dev.epicgames.com/documentation/en-us/unreal-engine/retargeting-bipeds-with-ik-rig-in-unreal-engine sets them up, with the clavicles and fingers IK_Mannequin adds) so the retargeter's auto-mapping pairs them; each ends at the first of its end slots the rig maps, and the arms and legs carry the hand and foot goals.
var humanoidIKChains = []ikChainSpec{
	{name: "Spine", start: "spine", ends: []string{"upper_chest", "chest"}},
	{name: "Neck", start: "neck"},
	{name: "Head", start: "head"},
	{name: "LeftClavicle", start: "shoulder_l"},
	{name: "LeftArm", start: "upper_arm_l", ends: []string{"hand_l"}, goal: "hand_l", goalName: "LeftHandGoal"},
	{name: "RightClavicle", start: "shoulder_r"},
	{name: "RightArm", start: "upper_arm_r", ends: []string{"hand_r"}, goal: "hand_r", goalName: "RightHandGoal"},
	{name: "LeftLeg", start: "upper_leg_l", ends: []string{"toe_l", "foot_l"}, goal: "foot_l", goalName: "LeftFootGoal"},
	{name: "RightLeg", start: "upper_leg_r", ends: []string{"toe_r", "foot_r"}, goal: "foot_r", goalName: "RightFootGoal"},
}

func init() {
	// The fingers follow the limbs, each from its proximal bone to its distal one, left hand first, as IK_Mannequin's LeftThumb to RightPinky chains run.
	for _, side := range []string{"Left", "Right"} {
		s := "_" + strings.ToLower(side[:1])
		for _, f := range []string{"thumb", "index", "middle", "ring", "pinky"} {
			humanoidIKChains = append(humanoidIKChains, ikChainSpec{name: side + strings.ToUpper(f[:1]) + f[1:], start: f + "_proximal" + s, ends: []string{f + "_distal" + s, f + "_intermediate" + s}})
		}
	}
}

// quadrupedIKChains are the chains of NSGo Game's quadruped roles (anim3d.QuadrupedBones); Unreal ships no quadruped rig to match names with, so they keep the roles' own names.
var quadrupedIKChains = []ikChainSpec{
	{name: "Spine", start: "Spine", ends: []string{"Chest"}},
	{name: "Neck", start: "Neck"},
	{name: "Head", start: "Head"},
	{name: "FrontLeftShoulder", start: "FrontLeftShoulder"},
	{name: "FrontLeftLeg", start: "FrontLeftUpperLeg", ends: []string{"FrontLeftToe", "FrontLeftFoot"}, goal: "FrontLeftFoot", goalName: "FrontLeftFootGoal"},
	{name: "FrontRightShoulder", start: "FrontRightShoulder"},
	{name: "FrontRightLeg", start: "FrontRightUpperLeg", ends: []string{"FrontRightToe", "FrontRightFoot"}, goal: "FrontRightFoot", goalName: "FrontRightFootGoal"},
	{name: "HindLeftLeg", start: "HindLeftUpperLeg", ends: []string{"HindLeftToe", "HindLeftFoot"}, goal: "HindLeftFoot", goalName: "HindLeftFootGoal"},
	{name: "HindRightLeg", start: "HindRightUpperLeg", ends: []string{"HindRightToe", "HindRightFoot"}, goal: "HindRightFoot", goalName: "HindRightFootGoal"},
}

// quadrupedIKRequired are the roles a quadruped IK Rig needs: the hips and every leg down to its foot.
var quadrupedIKRequired = []string{"Hips",
	"FrontLeftUpperLeg", "FrontLeftLowerLeg", "FrontLeftFoot", "FrontRightUpperLeg", "FrontRightLowerLeg", "FrontRightFoot",
	"HindLeftUpperLeg", "HindLeftLowerLeg", "HindLeftFoot", "HindRightUpperLeg", "HindRightLowerLeg", "HindRightFoot"}

// ikQuadrupedFeetSpread is how far apart in height, as a share of a hind leg's length, the front and hind feet of a quadruped may stand: a humanoid's hands, which the quadruped roles' aliases also take for front feet, hang far higher than its feet.
const ikQuadrupedFeetSpread = 0.25

// analyzeIKRig reads the IK Rig of doc's skin: a quadruped when NSGo Game's quadruped roles map its legs and its four feet stand at one height, else a humanoid when bm maps every bone Unity's avatar needs, else nil. rootBone, the ground root above the hips, becomes the Root chain that carries root motion.
func analyzeIKRig(doc *gltf.Document, bm *animcore.RigBoneMap, rootBone string) *IKRig {
	n := newIKRigNodes(doc)
	var names []string
	for _, s := range doc.Skins {
		for _, j := range s.Joints {
			if j >= 0 && j < len(doc.Nodes) && !slices.Contains(names, doc.Nodes[j].Name) {
				names = append(names, doc.Nodes[j].Name)
			}
		}
	}
	if len(names) == 0 {
		return nil
	}
	root := func(r *IKRig) {
		if _, ok := n.index[rootBone]; ok && rootBone != "" {
			r.Chains = append([]IKChain{{Name: "Root", Start: rootBone, End: rootBone}}, r.Chains...)
		}
	}
	p, _ := anim3d.BuiltinBoneProfile(anim3d.ProfileQuadruped)
	if qm, _ := anim3d.GuessProfileBoneMap(p, names); !slices.ContainsFunc(quadrupedIKRequired, func(r string) bool { return qm.Bones[r] == "" }) {
		front := (n.pos(qm.Bones["FrontLeftFoot"]).Y + n.pos(qm.Bones["FrontRightFoot"]).Y) / 2
		hind := (n.pos(qm.Bones["HindLeftFoot"]).Y + n.pos(qm.Bones["HindRightFoot"]).Y) / 2
		leg := n.pos(qm.Bones["HindLeftFoot"]).Sub(n.pos(qm.Bones["HindLeftUpperLeg"])).Len()
		if leg > 0 && math.Abs(float64(front-hind)) <= ikQuadrupedFeetSpread*float64(leg) {
			r := &IKRig{Profile: IKRigQuadruped, RetargetRoot: qm.Bones["Hips"]}
			n.build(r, func(role string) string { return qm.Bones[role] }, quadrupedIKChains)
			if tail := qm.Chains["Tail"]; len(tail) > 0 && n.below(tail[len(tail)-1], tail[0]) {
				r.Chains = append(r.Chains, IKChain{Name: "Tail", Start: tail[0], End: tail[len(tail)-1]})
			}
			root(r)
			return r
		}
	}
	if bm == nil || slices.ContainsFunc(unityRequiredHuman, func(slot string) bool { return bm.Bones[slot] == "" }) {
		return nil
	}
	r := &IKRig{Profile: IKRigHumanoid, RetargetRoot: bm.Bones["hips"]}
	n.build(r, func(slot string) string { return bm.Bones[slot] }, humanoidIKChains)
	for _, side := range []string{"l", "r"} {
		upper, hand := bm.Bones["upper_arm_"+side], bm.Bones["hand_"+side]
		d := n.pos(hand).Sub(n.pos(upper))
		arm := IKArm{Chain: map[string]string{"l": "LeftArm", "r": "RightArm"}[side], Bones: []string{upper}}
		if lower := bm.Bones["lower_arm_"+side]; lower != "" {
			arm.Bones = append(arm.Bones, lower)
		}
		arm.Bones = append(arm.Bones, hand)
		// Rounded to a tenth of a degree, so the drop reads the same on every architecture.
		arm.DropDeg = math.Round(math.Atan2(-float64(d.Y), math.Hypot(float64(d.X), float64(d.Z)))*1800/math.Pi) / 10
		r.Arms = append(r.Arms, arm)
	}
	root(r)
	return r
}

// unrealIKRigDoc is the sidecar the IK Rig editor script builds from.
type unrealIKRigDoc struct {
	Format       string           `json:"format"`
	Version      int              `json:"version"`
	Model        string           `json:"model"`
	SkeletalMesh string           `json:"skeletal_mesh"`
	Profile      string           `json:"profile"`
	IKRig        string           `json:"ik_rig"`
	Retargeter   string           `json:"retargeter,omitempty"`
	TargetIKRig  string           `json:"target_ik_rig,omitempty"`
	RetargetRoot string           `json:"retarget_root"`
	Chains       []IKChain        `json:"chains"`
	Goals        []IKGoal         `json:"goals"`
	Solver       unrealIKSolver   `json:"solver"`
	RestPose     *unrealIKRestPos `json:"rest_pose,omitempty"`
}

type unrealIKSolver struct {
	Type  string   `json:"type"`
	Start string   `json:"start"`
	Goals []string `json:"goals"`
}

type unrealIKRestPos struct {
	Pose string        `json:"pose"`
	Arms []unrealIKArm `json:"arms"`
}

type unrealIKArm struct {
	Chain   string      `json:"chain"`
	Bones   []string    `json:"bones"`
	DropDeg json.Number `json:"drop_degrees"`
}

// unrealAssetName is s with every character an Unreal asset name should not hold replaced by an underscore.
var unrealAssetName = regexp.MustCompile(`[^A-Za-z0-9_]`)

// EncodeUnrealIKRig writes the IK Rig sidecar of s for the model o names, nil when s has no IK Rig: the chains, goals and Full Body IK solver of an IK Rig named IK_<stem>, and with a target IK Rig (target, else the UE5 mannequin's for a humanoid) an IK Retargeter RTG_<stem> onto it, with the arms' rest pose for the script to match the target's. The output depends only on its inputs.
func EncodeUnrealIKRig(s ImportSettings, model, target string) ([]byte, error) {
	r := s.IKRig
	if r == nil {
		return nil, nil
	}
	stem := strings.TrimSuffix(model, pathExt(model))
	safe := unrealAssetName.ReplaceAllString(stem, "_")
	doc := unrealIKRigDoc{Format: "kiln-unreal-ikrig", Version: 1, Model: model, SkeletalMesh: stem, Profile: r.Profile, IKRig: "IK_" + safe,
		RetargetRoot: r.RetargetRoot, Chains: r.Chains, Goals: r.Goals, Solver: unrealIKSolver{Type: "full_body_ik", Start: r.RetargetRoot, Goals: []string{}}}
	if doc.Goals == nil {
		doc.Goals = []IKGoal{}
	}
	for _, g := range r.Goals {
		doc.Solver.Goals = append(doc.Solver.Goals, g.Name)
	}
	if target == "" && r.Profile == IKRigHumanoid {
		target = UnrealMannequinIKRig
	}
	if target != "" {
		doc.Retargeter, doc.TargetIKRig = "RTG_"+safe, target
	}
	if len(r.Arms) > 0 {
		doc.RestPose = &unrealIKRestPos{Pose: r.RestPose()}
		for _, a := range r.Arms {
			doc.RestPose.Arms = append(doc.RestPose.Arms, unrealIKArm{Chain: a.Chain, Bones: a.Bones, DropDeg: json.Number(engf(a.DropDeg))})
		}
	}
	raw, err := json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(raw, '\n'), nil
}

//go:embed unreal_ikrig.py
var unrealIKRigScript []byte

// UnrealIKRigScript is the editor script that builds the IK Rig and IK Retargeter from the sidecar with its stem.
func UnrealIKRigScript() []byte { return slices.Clone(unrealIKRigScript) }
