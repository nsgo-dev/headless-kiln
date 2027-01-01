package animcore

import (
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// Unreal's mannequin carries unskinned IK bones beside its deforming skeleton: root > ik_foot_root > ik_foot_l and ik_foot_r, and root > ik_hand_root > ik_hand_gun > ik_hand_l and ik_hand_r, ik_hand_gun following the right hand. Epic's docs describe the pattern, a bone parented to the root that follows a hand or foot, in https://dev.epicgames.com/documentation/en-us/unreal-engine/virtual-bones-in-unreal-engine without listing the mannequin's names; the names and parenting are the mannequin asset's, as described in https://forums.unrealengine.com/t/explanation-of-the-mannequin-ik-bones/45166.

// unrealIKBakeFPS is the rate, besides every key of the clip, at which the IK bones' tracks are keyed.
const unrealIKBakeFPS = 30

// UnrealIKBone is one IK bone AddUnrealIKBones added, and the bone it follows when it has a track.
type UnrealIKBone struct {
	Name    string `json:"name"`
	Parent  string `json:"parent"`
	Follows string `json:"follows,omitempty"`
}

// UnrealIKBonesReport says what AddUnrealIKBones added.
type UnrealIKBonesReport struct {
	// Root is the skeleton root the IK roots hang from; InsertedRoot says AddUnrealIKBones added it above the hips, which had no parent joint.
	Root         string         `json:"root"`
	InsertedRoot bool           `json:"insertedRoot,omitempty"`
	Bones        []UnrealIKBone `json:"bones"`
	Clips        int            `json:"clips"`
}

// AddUnrealIKBones adds the Unreal mannequin's IK bone hierarchy to a humanoid GLB as unskinned joints under its skeleton root, inserting a joint named root above the hips when nothing is above them, and bakes into every clip tracks that keep ik_foot_l, ik_foot_r, ik_hand_l and ik_hand_r on the feet and hands and ik_hand_gun on the right hand, keyed at each of the clip's keys and 30 times a second.
func AddUnrealIKBones(glb []byte) ([]byte, UnrealIKBonesReport, error) {
	var rep UnrealIKBonesReport
	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("retargetmap: load glb: %w", err)
	}
	_, slots, err := detectRigBoneMapWithNodes(doc)
	if err != nil {
		return nil, rep, err
	}
	var eff [5]int
	for i, slot := range []string{"hips", "foot_l", "foot_r", "hand_l", "hand_r"} {
		n, ok := slots[slot]
		if !ok {
			return nil, rep, fmt.Errorf("retargetmap: -add-ik-bones needs the hips, both feet and both hands, and found no %s", slot)
		}
		eff[i] = n
	}
	hips, footL, footR, handL, handR := eff[0], eff[1], eff[2], eff[3], eff[4]
	for _, n := range doc.Nodes {
		if slices.Contains([]string{"ik_foot_root", "ik_foot_l", "ik_foot_r", "ik_hand_root", "ik_hand_gun", "ik_hand_l", "ik_hand_r"}, n.Name) {
			return nil, rep, fmt.Errorf("retargetmap: the model already has a node named %s", n.Name)
		}
	}
	isJoint := make([]bool, len(doc.Nodes))
	for _, s := range doc.Skins {
		for _, j := range s.Joints {
			isJoint[j] = true
		}
	}
	parent := make([]int, len(doc.Nodes))
	for i := range parent {
		parent[i] = -1
	}
	for i, n := range doc.Nodes {
		for _, c := range n.Children {
			parent[c] = i
		}
	}
	root := hips
	for parent[root] >= 0 && isJoint[parent[root]] {
		root = parent[root]
	}
	if err := doc.ComputeWorldMatrices(); err != nil {
		return nil, rep, fmt.Errorf("retargetmap: %w", err)
	}
	// local returns b's world in a's space, as a rest transform.
	local := func(a, b math3d.Mat4) (math3d.Transform, error) {
		inv, ok := a.Inverse()
		if !ok {
			return math3d.Transform{}, errors.New("retargetmap: a skeleton root or hand has a singular matrix")
		}
		pos, rot, scale, ok := inv.Mul(b).Decompose()
		if !ok {
			return math3d.Transform{}, errors.New("retargetmap: a foot or hand has a singular matrix")
		}
		return math3d.Transform{Pos: pos, Rot: rot.Norm(), Scale: scale}, nil
	}
	// world returns node n's world matrix, the identity for -1, the space above an inserted root with no parent.
	world := func(n int) math3d.Mat4 {
		if n < 0 {
			return math3d.Mat4Identity()
		}
		return doc.Nodes[n].WorldMatrix
	}
	base := len(doc.Nodes)
	var joints []scenecore1.NewJoint
	rootName, rootSpace := doc.Nodes[root].Name, root
	if root == hips {
		// The inserted root rests at its parent's origin, so its world is its parent's.
		rootName, rootSpace, rep.InsertedRoot = "root", parent[hips], true
		joints = append(joints, scenecore1.NewJoint{Name: rootName, Parent: parent[hips], Local: math3d.TransformIdentity(), Adopt: []int{hips}})
		root = base
	}
	rep.Root = rootName
	// Each IK bone: its parent's position in joints (-1 for the root), the effector it follows (-1 for none) and the effector its parent follows (-1 for the root's space).
	specs := []struct {
		name             string
		parent           int
		follows, inSpace int
	}{
		{"ik_foot_root", -1, -1, -1},
		{"ik_foot_l", 0, footL, -1},
		{"ik_foot_r", 0, footR, -1},
		{"ik_hand_root", -1, -1, -1},
		{"ik_hand_gun", 3, handR, -1},
		{"ik_hand_l", 4, handL, handR},
		{"ik_hand_r", 4, handR, handR},
	}
	first := base + len(joints)
	// space returns the world matrix an IK bone's local transform is taken in: the effector its parent follows, or the root's.
	space := func(inSpace int) math3d.Mat4 {
		if inSpace < 0 {
			return world(rootSpace)
		}
		return world(inSpace)
	}
	for _, s := range specs {
		nj := scenecore1.NewJoint{Name: s.name, Parent: root, Local: math3d.TransformIdentity()}
		parentName := rootName
		if s.parent >= 0 {
			nj.Parent = first + s.parent
			parentName = specs[s.parent].name
		}
		if s.follows >= 0 {
			if nj.Local, err = local(space(s.inSpace), world(s.follows)); err != nil {
				return nil, rep, err
			}
		}
		joints = append(joints, nj)
		b := UnrealIKBone{Name: s.name, Parent: parentName}
		if s.follows >= 0 {
			b.Follows = doc.Nodes[s.follows].Name
		}
		rep.Bones = append(rep.Bones, b)
	}
	out, err := scenecore8.AddJoints(glb, joints)
	if err != nil {
		return nil, rep, fmt.Errorf("retargetmap: %w", err)
	}

	rest := AtrjSnapshotRest(doc)
	defer AtrjRestoreRest(doc, rest)
	adds := make([]scenecore4.GLBNodeAnimation, len(doc.Animations))
	for ai := range doc.Animations {
		clip := &doc.Animations[ai]
		times := unrealIKBakeTimes(*clip)
		if len(times) == 0 {
			continue
		}
		add := scenecore4.GLBNodeAnimation{Times: times}
		tracks := make([][2]scenecore2.GLBNodeChannel, len(specs))
		for i := range specs {
			tracks[i] = [2]scenecore2.GLBNodeChannel{{Node: first + i, Path: "translation"}, {Node: first + i, Path: "rotation"}}
		}
		for _, t := range times {
			AtrjRestoreRest(doc, rest)
			clip.Apply(doc, t)
			if err := doc.ComputeWorldMatrices(); err != nil {
				return nil, rep, fmt.Errorf("retargetmap: pose %q at %gs: %w", clip.Name, t, err)
			}
			for i, s := range specs {
				if s.follows < 0 {
					continue
				}
				tr, err := local(space(s.inSpace), world(s.follows))
				if err != nil {
					return nil, rep, err
				}
				q := tr.Rot
				if v := tracks[i][1].Values; len(v) >= 4 && (math3d.Quat{X: v[len(v)-4], Y: v[len(v)-3], Z: v[len(v)-2], W: v[len(v)-1]}).Dot(q) < 0 {
					q = math3d.Quat{X: -q.X, Y: -q.Y, Z: -q.Z, W: -q.W}
				}
				tracks[i][0].Values = append(tracks[i][0].Values, tr.Pos.X, tr.Pos.Y, tr.Pos.Z)
				tracks[i][1].Values = append(tracks[i][1].Values, q.X, q.Y, q.Z, q.W)
			}
		}
		for i, s := range specs {
			if s.follows >= 0 {
				add.Channels = append(add.Channels, tracks[i][0], tracks[i][1])
			}
		}
		adds[ai] = add
		rep.Clips++
	}
	if out, err = scenecore8.AddGLBAnimationChannels(out, adds); err != nil {
		return nil, rep, fmt.Errorf("retargetmap: %w", err)
	}
	return out, rep, nil
}

// unrealIKBakeTimes returns every key time of clip and every 1/30 s up to its end, sorted, with times within 10 µs of the one before left out.
func unrealIKBakeTimes(clip gltf.Animation) []float32 {
	dur := AtrmAnimDuration(clip)
	var all []float32
	for _, ch := range clip.Channels {
		all = append(all, ch.Times...)
	}
	for k := 0; float64(k)/unrealIKBakeFPS < dur; k++ {
		all = append(all, float32(float64(k)/unrealIKBakeFPS))
	}
	if dur > 0 {
		all = append(all, float32(dur))
	}
	slices.Sort(all)
	var out []float32
	for _, t := range all {
		if t < 0 || math.IsNaN(float64(t)) {
			continue
		}
		if len(out) == 0 || t-out[len(out)-1] > 1e-5 {
			out = append(out, t)
		}
	}
	return out
}
