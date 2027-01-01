package scenecore8

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// DeleteBone removes a bone cleanly: re-parents its direct children to its parent
// while preserving their world rest transforms, merges its skin weights into its
// parent bone (renormalized to top-4), and removes/updates its IBM and animation channels.
func DeleteBone(glb []byte, opts scenecore1.DeleteBoneOptions) ([]byte, scenecore1.DeleteBoneReport, error) {
	var rep scenecore1.DeleteBoneReport
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return nil, rep, errors.New("pose delete-bone: -name is required")
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose delete-bone: model has no skeleton skins")
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}

	inSkin := ed.SkinJointMask()
	delNode := ed.FindJointByName(name, inSkin)
	if delNode < 0 {
		return nil, rep, fmt.Errorf("pose delete-bone: bone %q not found in skeleton", name)
	}

	// Refuse to delete the last remaining joint of any skin.
	for si := range ed.Skins {
		joints := ed.SkinJoints(si)
		if slices.Contains(joints, delNode) && len(joints) <= 1 {
			return nil, rep, fmt.Errorf("pose delete-bone: cannot delete the only bone %q of skin %d", name, si)
		}
	}

	oldParents := ed.ParentMap()
	oldLocals := ed.LocalTransforms()
	oldWorlds := ed.WorldMatrices()

	parentNode := oldParents[delNode]
	children := slices.Clone(ed.NodeChildren(delNode))

	// Re-parent direct children to parentNode (or scene roots) preserving world rest transforms.
	var reparentedNames []string
	for _, c := range children {
		reparentedNames = append(reparentedNames, ed.NodeName(c))
		var newLocalMat math3d.Mat4
		if parentNode >= 0 {
			invP, ok := oldWorlds[parentNode].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("pose delete-bone: parent %q matrix is not invertible", ed.NodeName(parentNode))
			}
			newLocalMat = invP.Mul(oldWorlds[c])
		} else {
			newLocalMat = oldWorlds[c]
		}
		if pos, rot, scale, ok := newLocalMat.Decompose(); ok {
			ed.SetNodeTRS(c, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		} else {
			ed.SetNodeTRS(c, oldLocals[delNode].Mul(oldLocals[c]))
		}
	}

	// Update parent's children list (or scene roots).
	if parentNode >= 0 {
		pKids := ed.NodeChildren(parentNode)
		nextKids := make([]int, 0, len(pKids)-1+len(children))
		for _, k := range pKids {
			if k == delNode {
				nextKids = append(nextKids, children...)
			} else {
				nextKids = append(nextKids, k)
			}
		}
		ed.SetNodeChildren(parentNode, nextKids)
	} else {
		for si := range ed.Scenes {
			roots := ed.SceneNodes(si)
			changed := false
			nextRoots := make([]int, 0, len(roots)+len(children))
			for _, r := range roots {
				if r == delNode {
					nextRoots = append(nextRoots, children...)
					changed = true
				} else {
					nextRoots = append(nextRoots, r)
				}
			}
			if changed {
				ed.SetSceneNodes(si, nextRoots)
			}
		}
	}
	ed.SetNodeChildren(delNode, nil)

	// Update each skin containing delNode: merge weights into parent bone, update joints and IBMs.
	var mergedIntoName string
	affectedSkins := 0
	reweightedVerts := 0

	for si := range ed.Skins {
		joints := ed.SkinJoints(si)
		delJointIdx := slices.Index(joints, delNode)
		if delJointIdx < 0 {
			continue
		}
		affectedSkins++

		// Find merge target joint in this skin: nearest ancestor in skin, else direct child in skin, else first other joint.
		mergeJointIdx := -1
		for p := parentNode; p >= 0; p = oldParents[p] {
			if idx := slices.Index(joints, p); idx >= 0 && idx != delJointIdx {
				mergeJointIdx = idx
				break
			}
		}
		if mergeJointIdx < 0 {
			for _, c := range children {
				if idx := slices.Index(joints, c); idx >= 0 && idx != delJointIdx {
					mergeJointIdx = idx
					break
				}
			}
		}
		if mergeJointIdx < 0 {
			for k := range joints {
				if k != delJointIdx {
					mergeJointIdx = k
					break
				}
			}
		}
		mergeNodeIdx := joints[mergeJointIdx]
		if mergedIntoName == "" {
			mergedIntoName = ed.NodeName(mergeNodeIdx)
		}

		// Merge weights for all meshes referencing this skin.
		nReweighted, err := ed.mergeSkinWeightsOnDelete(si, delJointIdx, mergeJointIdx)
		if err != nil {
			return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
		}
		reweightedVerts += nReweighted

		// Remove delJointIdx from joints and IBMs.
		newJoints := make([]int, 0, len(joints)-1)
		newIBMs := make([]math3d.Mat4, 0, len(joints)-1)
		mBind := ed.SkinBindBaseMatrix(si, oldWorlds, doc)
		hasDocIBMs := si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints)
		for k, j := range joints {
			if k == delJointIdx {
				continue
			}
			newJoints = append(newJoints, j)
			if hasDocIBMs {
				newIBMs = append(newIBMs, doc.Skins[si].InverseBindMatrices[k])
			} else {
				inv, ok := oldWorlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("pose delete-bone: joint %q matrix is not invertible", ed.NodeName(j))
				}
				newIBMs = append(newIBMs, inv.Mul(mBind))
			}
		}
		ed.SetSkinJoints(si, newJoints)
		if err := ed.WriteSkinIBMs(si, newIBMs); err != nil {
			return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
		}
		if ed.skinSkeleton(si) == delNode {
			ed.setSkinSkeleton(si, mergeNodeIdx)
		}
	}

	// Remove delNode from nodes[] and compact all node index references across scenes, nodes, skins and animations.
	removedChannels, err := ed.removeNodeAndRemap(delNode)
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}

	rep = scenecore1.DeleteBoneReport{
		Deleted:            name,
		MergedInto:         mergedIntoName,
		ReparentedChildren: reparentedNames,
		ReweightedVertices: reweightedVerts,
		RemovedChannels:    removedChannels,
		AffectedSkins:      affectedSkins,
		TotalBones:         ed.CountSkinJoints(),
	}
	return out, rep, nil
}

// ReparentBone re-parents opts.Bone under opts.Parent, rejecting cycles, while
// preserving the bone's exact world-space rest transform and updating IBMs.
func ReparentBone(glb []byte, opts scenecore1.ReparentBoneOptions) ([]byte, scenecore1.ReparentBoneReport, error) {
	var rep scenecore1.ReparentBoneReport
	boneName := strings.TrimSpace(opts.Bone)
	parentName := strings.TrimSpace(opts.Parent)
	if boneName == "" {
		return nil, rep, errors.New("pose reparent: -bone is required")
	}
	if parentName == "" {
		return nil, rep, errors.New("pose reparent: -parent is required")
	}

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose reparent: model has no skeleton skins")
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	inSkin := ed.SkinJointMask()
	boneIdx := ed.FindJointByName(boneName, inSkin)
	if boneIdx < 0 {
		return nil, rep, fmt.Errorf("pose reparent: bone %q not found in skeleton", boneName)
	}
	newParentIdx := ed.FindJointOrNodeByName(parentName, inSkin)
	if newParentIdx < 0 {
		return nil, rep, fmt.Errorf("pose reparent: parent %q not found", parentName)
	}
	if boneIdx == newParentIdx {
		return nil, rep, fmt.Errorf("pose reparent: cannot reparent bone %q to itself (cycle detected)", boneName)
	}

	parents := ed.ParentMap()
	// Cycle check: newParentIdx must not be a descendant of boneIdx.
	for cur := newParentIdx; cur >= 0; cur = parents[cur] {
		if cur == boneIdx {
			return nil, rep, fmt.Errorf("pose reparent: cannot reparent %q under its descendant %q (cycle detected)", boneName, parentName)
		}
	}
	if err := checkSocketParent(doc, parents, boneIdx, newParentIdx); err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	oldParentIdx := parents[boneIdx]
	oldParentName := ""
	if oldParentIdx >= 0 {
		oldParentName = ed.NodeName(oldParentIdx)
	}

	oldWorlds := ed.WorldMatrices()

	if oldParentIdx != newParentIdx {
		// Detach from old parent (or scene roots).
		if oldParentIdx >= 0 {
			kids := ed.NodeChildren(oldParentIdx)
			next := make([]int, 0, len(kids))
			for _, k := range kids {
				if k != boneIdx {
					next = append(next, k)
				}
			}
			ed.SetNodeChildren(oldParentIdx, next)
		} else {
			for si := range ed.Scenes {
				roots := ed.SceneNodes(si)
				next := make([]int, 0, len(roots))
				changed := false
				for _, r := range roots {
					if r == boneIdx {
						changed = true
						continue
					}
					next = append(next, r)
				}
				if changed {
					ed.SetSceneNodes(si, next)
				}
			}
		}

		// Attach to new parent.
		newKids := ed.NodeChildren(newParentIdx)
		if !slices.Contains(newKids, boneIdx) {
			newKids = append(newKids, boneIdx)
			ed.SetNodeChildren(newParentIdx, newKids)
		}

		// Compute local transform relative to newParentIdx so world rest transform is unchanged.
		invP, ok := oldWorlds[newParentIdx].Inverse()
		if !ok {
			return nil, rep, fmt.Errorf("pose reparent: parent %q world matrix is not invertible", parentName)
		}
		newLocalMat := invP.Mul(oldWorlds[boneIdx])
		pos, rot, scale, ok := newLocalMat.Decompose()
		if !ok {
			return nil, rep, fmt.Errorf("pose reparent: failed to decompose local transform for %q", boneName)
		}
		ed.SetNodeTRS(boneIdx, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
	}

	// Recompute IBMs for all skins from updated world transforms.
	newWorlds := ed.WorldMatrices()
	affectedSkins, err := ed.RecomputeAllSkinIBMs(doc, oldWorlds, newWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	rep = scenecore1.ReparentBoneReport{
		Bone:          boneName,
		OldParent:     oldParentName,
		NewParent:     ed.NodeName(newParentIdx),
		AffectedSkins: affectedSkins,
	}
	return out, rep, nil
}

// AlignBoneRoll standardizes every skin bone's local orientation so its primary axis
// (+y or +z) points along the bone's head-to-tail direction with consistent roll,
// preserving every bone's world position and the mesh's exact world rest pose by
// recomputing inverse bind matrices.
func AlignBoneRoll(glb []byte, opts scenecore1.AlignBoneRollOptions) ([]byte, scenecore1.AlignBoneRollReport, error) {
	var rep scenecore1.AlignBoneRollReport
	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = "+y"
	}
	if axis != "+y" && axis != "+z" {
		return nil, rep, fmt.Errorf("pose align-roll: -axis must be +y or +z, got %q", opts.Axis)
	}
	rep.Axis = axis

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose align-roll: model has no skeleton skins")
	}
	ed, err := NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	inSkin := ed.SkinJointMask()
	parents := ed.ParentMap()
	oldWorlds := ed.WorldMatrices()
	oldWorldTrs := ed.WorldTransforms()
	order := ed.TopoOrder()

	// Collect skin-only parent & children for each skin joint (same convention as InspectBones).
	skinChildren := make([][]int, len(ed.Nodes))
	skinParent := make([]int, len(ed.Nodes))
	for i := range skinParent {
		skinParent[i] = -1
	}
	for i := range ed.Nodes {
		if !inSkin[i] {
			continue
		}
		p := parents[i]
		for p >= 0 && !inSkin[p] {
			p = parents[p]
		}
		skinParent[i] = p
		if p >= 0 {
			skinChildren[p] = append(skinChildren[p], i)
		}
	}

	// Compute target world transform for every node (keeping non-skin nodes unchanged,
	// preserving every bone's exact world head position and scale).
	newWorlds := slices.Clone(oldWorlds)
	var alignedBones []string

	for _, j := range order {
		if !inSkin[j] {
			// If a non-skin node sits below a skin bone, keep its world transform unchanged too.
			p := parents[j]
			if p >= 0 && !newWorlds[p].ApproxEqual(oldWorlds[p], 1e-6) {
				if invP, ok := newWorlds[p].Inverse(); ok {
					localMat := invP.Mul(oldWorlds[j])
					if pos, rot, scale, ok := localMat.Decompose(); ok {
						ed.SetNodeTRS(j, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
					}
				}
			}
			continue
		}

		head := oldWorldTrs[j].Pos
		dir := scenecore1.BoneHeadToTailDir(j, head, skinParent[j], skinChildren[j], oldWorldTrs)
		worldRot := scenecore4.AlignedBoneWorldRot(dir, axis)

		targetWorldTr := math3d.Transform{
			Pos:   head,
			Rot:   worldRot,
			Scale: oldWorldTrs[j].Scale,
		}
		targetWorldMat := targetWorldTr.ToMat4()

		var localMat math3d.Mat4
		if p := parents[j]; p >= 0 {
			invP, ok := newWorlds[p].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("pose align-roll: parent %q matrix is not invertible", ed.NodeName(p))
			}
			localMat = invP.Mul(targetWorldMat)
		} else {
			localMat = targetWorldMat
		}
		pos, rot, scale, ok := localMat.Decompose()
		if !ok {
			return nil, rep, fmt.Errorf("pose align-roll: failed to decompose local transform for %q", ed.NodeName(j))
		}
		ed.SetNodeTRS(j, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		newWorlds[j] = targetWorldMat
		if name := ed.NodeName(j); name != "" {
			alignedBones = append(alignedBones, name)
		}
	}

	// Recompute IBMs from the new world matrices so the mesh world rest pose is preserved identically.
	finalWorlds := ed.WorldMatrices()
	affectedSkins, err := ed.RecomputeAllSkinIBMs(doc, oldWorlds, finalWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	rep = scenecore1.AlignBoneRollReport{
		Axis:          axis,
		AlignedBones:  alignedBones,
		AffectedSkins: affectedSkins,
	}
	return out, rep, nil
}

// --- GLB structural editor ---

type GlbEditor struct {
	rawDoc      map[string]json.RawMessage
	Bin         []byte                       `json:"-" yaml:"-" xml:"-"`
	Nodes       []map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	Skins       []map[string]json.RawMessage
	Scenes      []map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	Meshes      []map[string]json.RawMessage
	buffers     []map[string]json.RawMessage
	bufferViews []map[string]json.RawMessage
	Accessors   []map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	Animations  []map[string]json.RawMessage `json:"-" yaml:"-" xml:"-"`
	hasAnims    bool
}

func NewGLBEditor(glb []byte) (*GlbEditor, error) {
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		return nil, err
	}
	ed := &GlbEditor{rawDoc: rawDoc, Bin: bin}
	load := func(key string, dst any) error {
		raw, ok := rawDoc[key]
		if !ok {
			return nil
		}
		if err := json.Unmarshal(raw, dst); err != nil {
			return fmt.Errorf("%s: %w", key, err)
		}
		return nil
	}
	if err := load("nodes", &ed.Nodes); err != nil {
		return nil, err
	}
	if err := load("skins", &ed.Skins); err != nil {
		return nil, err
	}
	if err := load("scenes", &ed.Scenes); err != nil {
		return nil, err
	}
	if err := load("meshes", &ed.Meshes); err != nil {
		return nil, err
	}
	if err := load("buffers", &ed.buffers); err != nil {
		return nil, err
	}
	if err := load("bufferViews", &ed.bufferViews); err != nil {
		return nil, err
	}
	if err := load("accessors", &ed.Accessors); err != nil {
		return nil, err
	}
	if _, ok := rawDoc["animations"]; ok {
		ed.hasAnims = true
		if err := load("animations", &ed.Animations); err != nil {
			return nil, err
		}
	}
	if len(ed.buffers) == 0 {
		ed.buffers = []map[string]json.RawMessage{{}}
	} else if _, external := ed.buffers[0]["uri"]; external {
		return nil, errors.New("the first buffer has a uri, so it is not the GLB's BIN chunk")
	}
	return ed, nil
}

func (e *GlbEditor) Pack() ([]byte, error) {
	if len(e.buffers) > 0 {
		bl, _ := json.Marshal(len(e.Bin))
		e.buffers[0]["byteLength"] = bl
	}
	put := func(key string, v any, present bool) error {
		if !present {
			delete(e.rawDoc, key)
			return nil
		}
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		e.rawDoc[key] = b
		return nil
	}
	if err := put("nodes", e.Nodes, len(e.Nodes) > 0); err != nil {
		return nil, err
	}
	if err := put("skins", e.Skins, len(e.Skins) > 0); err != nil {
		return nil, err
	}
	if err := put("scenes", e.Scenes, len(e.Scenes) > 0); err != nil {
		return nil, err
	}
	if err := put("meshes", e.Meshes, len(e.Meshes) > 0); err != nil {
		return nil, err
	}
	if err := put("buffers", e.buffers, len(e.buffers) > 0); err != nil {
		return nil, err
	}
	if err := put("bufferViews", e.bufferViews, len(e.bufferViews) > 0); err != nil {
		return nil, err
	}
	if err := put("accessors", e.Accessors, len(e.Accessors) > 0); err != nil {
		return nil, err
	}
	if e.hasAnims {
		if err := put("animations", e.Animations, len(e.Animations) > 0); err != nil {
			return nil, err
		}
	}
	jb, err := json.Marshal(e.rawDoc)
	if err != nil {
		return nil, err
	}
	return scenecore1.PackGLB(jb, e.Bin), nil
}

func (e *GlbEditor) NodeName(i int) string {
	if i < 0 || i >= len(e.Nodes) {
		return ""
	}
	var name string
	if raw, ok := e.Nodes[i]["name"]; ok {
		_ = json.Unmarshal(raw, &name)
	}
	return name
}

func (e *GlbEditor) NodeChildren(i int) []int {
	if i < 0 || i >= len(e.Nodes) {
		return nil
	}
	var kids []int
	if raw, ok := e.Nodes[i]["children"]; ok {
		_ = json.Unmarshal(raw, &kids)
	}
	return kids
}

func (e *GlbEditor) SetNodeChildren(i int, kids []int) {
	if i < 0 || i >= len(e.Nodes) {
		return
	}
	if len(kids) == 0 {
		delete(e.Nodes[i], "children")
		return
	}
	b, _ := json.Marshal(kids)
	e.Nodes[i]["children"] = b
}

func (e *GlbEditor) SceneNodes(si int) []int {
	if si < 0 || si >= len(e.Scenes) {
		return nil
	}
	var roots []int
	if raw, ok := e.Scenes[si]["nodes"]; ok {
		_ = json.Unmarshal(raw, &roots)
	}
	return roots
}

func (e *GlbEditor) SetSceneNodes(si int, roots []int) {
	if si < 0 || si >= len(e.Scenes) {
		return
	}
	if len(roots) == 0 {
		delete(e.Scenes[si], "nodes")
		return
	}
	b, _ := json.Marshal(roots)
	e.Scenes[si]["nodes"] = b
}

func (e *GlbEditor) nodeLocalTransform(i int) math3d.Transform {
	tr := math3d.TransformIdentity()
	if i < 0 || i >= len(e.Nodes) {
		return tr
	}
	n := e.Nodes[i]
	if raw, ok := n["matrix"]; ok {
		var m [16]float32
		if err := json.Unmarshal(raw, &m); err == nil {
			if pos, rot, scale, ok := math3d.Mat4(m).Decompose(); ok {
				return math3d.Transform{Pos: pos, Rot: scenecore3.CanonicalQuat(rot), Scale: scale}
			}
		}
	}
	if raw, ok := n["translation"]; ok {
		var t [3]float32
		if err := json.Unmarshal(raw, &t); err == nil {
			tr.Pos = math3d.Vec3{X: t[0], Y: t[1], Z: t[2]}
		}
	}
	if raw, ok := n["rotation"]; ok {
		var r [4]float32
		if err := json.Unmarshal(raw, &r); err == nil {
			tr.Rot = scenecore3.CanonicalQuat(math3d.Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]})
		}
	}
	if raw, ok := n["scale"]; ok {
		var s [3]float32
		if err := json.Unmarshal(raw, &s); err == nil {
			tr.Scale = math3d.Vec3{X: s[0], Y: s[1], Z: s[2]}
		}
	}
	return tr
}

func (e *GlbEditor) SetNodeTRS(i int, tr math3d.Transform) {
	if i < 0 || i >= len(e.Nodes) {
		return
	}
	q := scenecore3.CanonicalQuat(tr.Rot)
	delete(e.Nodes[i], "matrix")
	tb, _ := json.Marshal([3]float32{tr.Pos.X, tr.Pos.Y, tr.Pos.Z})
	rb, _ := json.Marshal([4]float32{q.X, q.Y, q.Z, q.W})
	sb, _ := json.Marshal([3]float32{tr.Scale.X, tr.Scale.Y, tr.Scale.Z})
	e.Nodes[i]["translation"] = tb
	e.Nodes[i]["rotation"] = rb
	e.Nodes[i]["scale"] = sb
}

func (e *GlbEditor) InternalAppendNode(name string, tr math3d.Transform) int {
	nb, _ := json.Marshal(name)
	node := map[string]json.RawMessage{"name": nb}
	e.Nodes = append(e.Nodes, node)
	idx := len(e.Nodes) - 1
	e.SetNodeTRS(idx, tr)
	return idx
}

func (e *GlbEditor) ParentMap() []int {
	parents := make([]int, len(e.Nodes))
	for i := range parents {
		parents[i] = -1
	}
	for p := range e.Nodes {
		for _, c := range e.NodeChildren(p) {
			if c >= 0 && c < len(parents) {
				parents[c] = p
			}
		}
	}
	return parents
}

func (e *GlbEditor) TopoOrder() []int {
	parents := e.ParentMap()
	order := make([]int, 0, len(e.Nodes))
	visited := make([]bool, len(e.Nodes))
	var visit func(int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		visited[i] = true
		order = append(order, i)
		for _, c := range e.NodeChildren(i) {
			if c >= 0 && c < len(e.Nodes) {
				visit(c)
			}
		}
	}
	for i := range e.Nodes {
		if parents[i] < 0 {
			visit(i)
		}
	}
	for i := range e.Nodes {
		if !visited[i] {
			visit(i)
		}
	}
	return order
}

func (e *GlbEditor) LocalTransforms() []math3d.Transform {
	out := make([]math3d.Transform, len(e.Nodes))
	for i := range e.Nodes {
		out[i] = e.nodeLocalTransform(i)
	}
	return out
}

func (e *GlbEditor) WorldMatrices() []math3d.Mat4 {
	parents := e.ParentMap()
	order := e.TopoOrder()
	worlds := make([]math3d.Mat4, len(e.Nodes))
	for i := range worlds {
		worlds[i] = math3d.Mat4Identity()
	}
	for _, i := range order {
		local := e.nodeLocalTransform(i).ToMat4()
		if p := parents[i]; p >= 0 {
			worlds[i] = worlds[p].Mul(local)
		} else {
			worlds[i] = local
		}
	}
	return worlds
}

func (e *GlbEditor) WorldTransforms() []math3d.Transform {
	worlds := e.WorldMatrices()
	out := make([]math3d.Transform, len(worlds))
	for i, w := range worlds {
		if pos, rot, scale, ok := w.Decompose(); ok {
			out[i] = math3d.Transform{Pos: pos, Rot: scenecore3.CanonicalQuat(rot), Scale: scale}
		} else {
			out[i] = math3d.TransformIdentity()
		}
	}
	return out
}

func (e *GlbEditor) SkinJoints(si int) []int {
	if si < 0 || si >= len(e.Skins) {
		return nil
	}
	var joints []int
	if raw, ok := e.Skins[si]["joints"]; ok {
		_ = json.Unmarshal(raw, &joints)
	}
	return joints
}

func (e *GlbEditor) SetSkinJoints(si int, joints []int) {
	if si < 0 || si >= len(e.Skins) {
		return
	}
	b, _ := json.Marshal(joints)
	e.Skins[si]["joints"] = b
}

func (e *GlbEditor) SkinSkeleton(si int) int { return e.skinSkeleton(si) }

func (e *GlbEditor) SetSkinSkeleton(si int, idx int) { e.setSkinSkeleton(si, idx) }

func (e *GlbEditor) skinSkeleton(si int) int {
	if si < 0 || si >= len(e.Skins) {
		return -1
	}
	raw, ok := e.Skins[si]["skeleton"]
	if !ok {
		return -1
	}
	var idx int
	if err := json.Unmarshal(raw, &idx); err != nil {
		return -1
	}
	return idx
}

func (e *GlbEditor) setSkinSkeleton(si int, idx int) {
	if si < 0 || si >= len(e.Skins) {
		return
	}
	if idx < 0 {
		delete(e.Skins[si], "skeleton")
		return
	}
	b, _ := json.Marshal(idx)
	e.Skins[si]["skeleton"] = b
}

func (e *GlbEditor) SkinJointMask() []bool {
	inSkin := make([]bool, len(e.Nodes))
	for si := range e.Skins {
		for _, j := range e.SkinJoints(si) {
			if j >= 0 && j < len(inSkin) {
				inSkin[j] = true
			}
		}
	}
	return inSkin
}

func (e *GlbEditor) CountSkinJoints() int {
	inSkin := e.SkinJointMask()
	n := 0
	for _, ok := range inSkin {
		if ok {
			n++
		}
	}
	return n
}

func (e *GlbEditor) FindJointByName(name string, inSkin []bool) int {
	for i := range e.Nodes {
		if inSkin[i] && e.NodeName(i) == name {
			return i
		}
	}
	return -1
}

func (e *GlbEditor) FindJointOrNodeByName(name string, inSkin []bool) int {
	if idx := e.FindJointByName(name, inSkin); idx >= 0 {
		return idx
	}
	for i := range e.Nodes {
		if e.NodeName(i) == name {
			return i
		}
	}
	return -1
}

func (e *GlbEditor) DefaultSkeletonRoot(inSkin []bool) int {
	for si := range e.Skins {
		if sk := e.skinSkeleton(si); sk >= 0 && sk < len(e.Nodes) {
			return sk
		}
	}
	parents := e.ParentMap()
	for si := range e.Skins {
		for _, j := range e.SkinJoints(si) {
			if j < 0 || j >= len(e.Nodes) {
				continue
			}
			p := parents[j]
			if p < 0 || !inSkin[p] {
				return j
			}
		}
	}
	for si := range e.Skins {
		if js := e.SkinJoints(si); len(js) > 0 {
			return js[0]
		}
	}
	return -1
}

// skinBindBaseMatrix recovers the constant mesh bind transform M_bind such that
// oldWorld[j] * oldIBM[j] = M_bind (identity for standard glTF rigs).
func (e *GlbEditor) SkinBindBaseMatrix(si int, oldWorlds []math3d.Mat4, doc *gltf.Document) math3d.Mat4 {
	if doc == nil || si < 0 || si >= len(doc.Skins) {
		return math3d.Mat4Identity()
	}
	sk := doc.Skins[si]
	if len(sk.Joints) == 0 || len(sk.InverseBindMatrices) == 0 {
		return math3d.Mat4Identity()
	}
	j0 := sk.Joints[0]
	if j0 < 0 || j0 >= len(oldWorlds) {
		return math3d.Mat4Identity()
	}
	mBind := oldWorlds[j0].Mul(sk.InverseBindMatrices[0])
	if mBind.ApproxEqual(math3d.Mat4Identity(), 1e-4) {
		return math3d.Mat4Identity()
	}
	return mBind
}

func (e *GlbEditor) InternalAppendAccessorBytes(raw []byte, componentType int, typ string, count int) int {
	for len(e.Bin)%4 != 0 {
		e.Bin = append(e.Bin, 0)
	}
	off := len(e.Bin)
	e.Bin = append(e.Bin, raw...)
	bv := map[string]json.RawMessage{}
	bv["buffer"], _ = json.Marshal(0)
	bv["byteOffset"], _ = json.Marshal(off)
	bv["byteLength"], _ = json.Marshal(len(raw))
	e.bufferViews = append(e.bufferViews, bv)

	acc := map[string]json.RawMessage{}
	acc["bufferView"], _ = json.Marshal(len(e.bufferViews) - 1)
	acc["componentType"], _ = json.Marshal(componentType)
	acc["count"], _ = json.Marshal(count)
	acc["type"], _ = json.Marshal(typ)
	e.Accessors = append(e.Accessors, acc)
	return len(e.Accessors) - 1
}

func (e *GlbEditor) WriteSkinIBMs(si int, ibms []math3d.Mat4) error {
	if si < 0 || si >= len(e.Skins) {
		return fmt.Errorf("skin %d out of range", si)
	}
	raw := make([]byte, 0, len(ibms)*16*4)
	for _, m := range ibms {
		for _, f := range m {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(f))
		}
	}
	accIdx := e.InternalAppendAccessorBytes(raw, 5126, "MAT4", len(ibms))
	b, _ := json.Marshal(accIdx)
	e.Skins[si]["inverseBindMatrices"] = b
	return nil
}

func (e *GlbEditor) RecomputeAllSkinIBMs(doc *gltf.Document, oldWorlds, newWorlds []math3d.Mat4) (int, error) {
	affected := 0
	for si := range e.Skins {
		joints := e.SkinJoints(si)
		if len(joints) == 0 {
			continue
		}
		mBind := e.SkinBindBaseMatrix(si, oldWorlds, doc)
		ibms := make([]math3d.Mat4, len(joints))
		for k, j := range joints {
			if j < 0 || j >= len(newWorlds) {
				return affected, fmt.Errorf("skin %d joint index %d out of range", si, j)
			}
			inv, ok := newWorlds[j].Inverse()
			if !ok {
				return affected, fmt.Errorf("joint %q world matrix is not invertible", e.NodeName(j))
			}
			ibms[k] = inv.Mul(mBind)
		}
		if err := e.WriteSkinIBMs(si, ibms); err != nil {
			return affected, err
		}
		affected++
	}
	return affected, nil
}

func (e *GlbEditor) AccessorLayout(accIdx int) (offset, stride, count, compType int, err error) {
	if accIdx < 0 || accIdx >= len(e.Accessors) {
		return 0, 0, 0, 0, fmt.Errorf("accessor %d out of range", accIdx)
	}
	var acc struct {
		BufferView    *int   `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	}
	accRaw, _ := json.Marshal(e.Accessors[accIdx])
	if err := json.Unmarshal(accRaw, &acc); err != nil {
		return 0, 0, 0, 0, err
	}
	if acc.BufferView == nil || *acc.BufferView < 0 || *acc.BufferView >= len(e.bufferViews) {
		return 0, 0, 0, 0, fmt.Errorf("accessor %d has no valid bufferView", accIdx)
	}
	var bv struct {
		ByteOffset int `json:"byteOffset"`
		ByteLength int `json:"byteLength"`
		ByteStride int `json:"byteStride"`
	}
	bvRaw, _ := json.Marshal(e.bufferViews[*acc.BufferView])
	if err := json.Unmarshal(bvRaw, &bv); err != nil {
		return 0, 0, 0, 0, err
	}
	return bv.ByteOffset + acc.ByteOffset, bv.ByteStride, acc.Count, acc.ComponentType, nil
}

func (e *GlbEditor) ReadJointsAccessor(accIdx int) ([][4]uint16, int, error) {
	off, stride, count, compType, err := e.AccessorLayout(accIdx)
	if err != nil {
		return nil, 0, err
	}
	var elemSize int
	switch compType {
	case 5121: // UNSIGNED_BYTE
		elemSize = 4
	case 5123: // UNSIGNED_SHORT
		elemSize = 8
	default:
		return nil, 0, fmt.Errorf("unsupported JOINTS_0 componentType %d", compType)
	}
	if stride == 0 {
		stride = elemSize
	}
	if count > 0 && off+(count-1)*stride+elemSize > len(e.Bin) {
		return nil, 0, fmt.Errorf("JOINTS_0 accessor %d exceeds BIN chunk", accIdx)
	}
	out := make([][4]uint16, count)
	for i := range count {
		p := off + i*stride
		if compType == 5121 {
			out[i] = [4]uint16{uint16(e.Bin[p]), uint16(e.Bin[p+1]), uint16(e.Bin[p+2]), uint16(e.Bin[p+3])}
		} else {
			out[i] = [4]uint16{
				binary.LittleEndian.Uint16(e.Bin[p : p+2]),
				binary.LittleEndian.Uint16(e.Bin[p+2 : p+4]),
				binary.LittleEndian.Uint16(e.Bin[p+4 : p+6]),
				binary.LittleEndian.Uint16(e.Bin[p+6 : p+8]),
			}
		}
	}
	return out, compType, nil
}

func (e *GlbEditor) ReadWeightsAccessor(accIdx int) ([]math3d.Vec4, error) {
	off, stride, count, compType, err := e.AccessorLayout(accIdx)
	if err != nil {
		return nil, err
	}
	var elemSize int
	switch compType {
	case 5126: // FLOAT
		elemSize = 16
	case 5121: // UNSIGNED_BYTE normalized
		elemSize = 4
	case 5123: // UNSIGNED_SHORT normalized
		elemSize = 8
	default:
		return nil, fmt.Errorf("unsupported WEIGHTS_0 componentType %d", compType)
	}
	if stride == 0 {
		stride = elemSize
	}
	if count > 0 && off+(count-1)*stride+elemSize > len(e.Bin) {
		return nil, fmt.Errorf("WEIGHTS_0 accessor %d exceeds BIN chunk", accIdx)
	}
	out := make([]math3d.Vec4, count)
	for i := range count {
		p := off + i*stride
		switch compType {
		case 5126:
			out[i] = math3d.Vec4{
				X: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p : p+4])),
				Y: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+4 : p+8])),
				Z: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+8 : p+12])),
				W: math.Float32frombits(binary.LittleEndian.Uint32(e.Bin[p+12 : p+16])),
			}
		case 5121:
			out[i] = math3d.Vec4{
				X: float32(e.Bin[p]) / 255.0,
				Y: float32(e.Bin[p+1]) / 255.0,
				Z: float32(e.Bin[p+2]) / 255.0,
				W: float32(e.Bin[p+3]) / 255.0,
			}
		case 5123:
			out[i] = math3d.Vec4{
				X: float32(binary.LittleEndian.Uint16(e.Bin[p:p+2])) / 65535.0,
				Y: float32(binary.LittleEndian.Uint16(e.Bin[p+2:p+4])) / 65535.0,
				Z: float32(binary.LittleEndian.Uint16(e.Bin[p+4:p+6])) / 65535.0,
				W: float32(binary.LittleEndian.Uint16(e.Bin[p+6:p+8])) / 65535.0,
			}
		}
	}
	return out, nil
}

func (e *GlbEditor) WriteJointsAccessor(joints [][4]uint16, preferByte bool) int {
	useByte := preferByte
	if useByte {
		for _, j4 := range joints {
			for _, j := range j4 {
				if j > 255 {
					useByte = false
					break
				}
			}
			if !useByte {
				break
			}
		}
	}
	if useByte {
		raw := make([]byte, 0, len(joints)*4)
		for _, j4 := range joints {
			raw = append(raw, byte(j4[0]), byte(j4[1]), byte(j4[2]), byte(j4[3]))
		}
		return e.InternalAppendAccessorBytes(raw, 5121, "VEC4", len(joints))
	}
	raw := make([]byte, 0, len(joints)*8)
	for _, j4 := range joints {
		for _, j := range j4 {
			raw = binary.LittleEndian.AppendUint16(raw, j)
		}
	}
	return e.InternalAppendAccessorBytes(raw, 5123, "VEC4", len(joints))
}

func (e *GlbEditor) WriteWeightsAccessor(weights []math3d.Vec4) int {
	raw := make([]byte, 0, len(weights)*16)
	for _, w := range weights {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.X))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.Y))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.Z))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.W))
	}
	return e.InternalAppendAccessorBytes(raw, 5126, "VEC4", len(weights))
}

func (e *GlbEditor) mergeSkinWeightsOnDelete(skinIdx, delJointIdx, mergeJointIdx int) (int, error) {
	// Collect unique mesh indices referenced by nodes using skinIdx.
	meshSet := map[int]bool{}
	for _, n := range e.Nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var sk, mi int
		if json.Unmarshal(skRaw, &sk) == nil && sk == skinIdx && json.Unmarshal(mRaw, &mi) == nil {
			if mi >= 0 && mi < len(e.Meshes) {
				meshSet[mi] = true
			}
		}
	}
	if len(meshSet) == 0 {
		return 0, nil
	}
	meshIDs := make([]int, 0, len(meshSet))
	for mi := range meshSet {
		meshIDs = append(meshIDs, mi)
	}
	slices.Sort(meshIDs)

	reweighted := 0
	delU16 := uint16(delJointIdx)
	mergeU16 := uint16(mergeJointIdx)
	remapJoint := func(j uint16) uint16 {
		if j > delU16 {
			return j - 1
		}
		return j
	}

	for _, mi := range meshIDs {
		rawPrims, ok := e.Meshes[mi]["primitives"]
		if !ok {
			continue
		}
		var prims []map[string]json.RawMessage
		if err := json.Unmarshal(rawPrims, &prims); err != nil {
			return reweighted, err
		}
		meshChanged := false
		for pi := range prims {
			rawAttrs, ok := prims[pi]["attributes"]
			if !ok {
				continue
			}
			var attrs map[string]int
			if err := json.Unmarshal(rawAttrs, &attrs); err != nil {
				return reweighted, err
			}
			jAcc, hasJ := attrs["JOINTS_0"]
			wAcc, hasW := attrs["WEIGHTS_0"]
			if !hasJ || !hasW {
				continue
			}
			joints, origCompType, err := e.ReadJointsAccessor(jAcc)
			if err != nil {
				return reweighted, err
			}
			weights, err := e.ReadWeightsAccessor(wAcc)
			if err != nil {
				return reweighted, err
			}
			if len(joints) != len(weights) {
				continue
			}
			for v := range joints {
				infl := scenecore6.UnpackInfluences(joints[v], weights[v])
				hitDel := false
				for k := range infl {
					if infl[k].Joint == delU16 {
						infl[k].Joint = mergeU16
						hitDel = true
					}
				}
				if hitDel {
					reweighted++
				}
				j4, w4, n := scenecore7.PackInfluences(infl, 4, mergeU16)
				for s := range 4 {
					if s < n {
						j4[s] = remapJoint(j4[s])
					} else {
						j4[s] = 0
					}
				}
				joints[v] = j4
				weights[v] = w4
			}
			attrs["JOINTS_0"] = e.WriteJointsAccessor(joints, origCompType == 5121)
			attrs["WEIGHTS_0"] = e.WriteWeightsAccessor(weights)
			prims[pi]["attributes"], _ = json.Marshal(attrs)
			meshChanged = true
		}
		if meshChanged {
			e.Meshes[mi]["primitives"], _ = json.Marshal(prims)
		}
	}
	return reweighted, nil
}

// removeNodeAndRemap removes delNode from e.nodes and updates every node index
// reference in scenes, nodes, skins and animations.
func (e *GlbEditor) removeNodeAndRemap(delNode int) (int, error) {
	remap := func(idx int) int {
		if idx > delNode {
			return idx - 1
		}
		return idx
	}

	// Remove node from nodes[].
	e.Nodes = append(e.Nodes[:delNode], e.Nodes[delNode+1:]...)

	// Remap node.children.
	for i := range e.Nodes {
		kids := e.NodeChildren(i)
		if len(kids) == 0 {
			continue
		}
		next := make([]int, 0, len(kids))
		for _, k := range kids {
			if k == delNode {
				continue
			}
			next = append(next, remap(k))
		}
		e.SetNodeChildren(i, next)
	}

	// Remap scenes[*].nodes.
	for si := range e.Scenes {
		roots := e.SceneNodes(si)
		if len(roots) == 0 {
			continue
		}
		next := make([]int, 0, len(roots))
		for _, r := range roots {
			if r == delNode {
				continue
			}
			next = append(next, remap(r))
		}
		e.SetSceneNodes(si, next)
	}

	// Remap skins[*].joints and skins[*].skeleton.
	for si := range e.Skins {
		joints := e.SkinJoints(si)
		next := make([]int, 0, len(joints))
		for _, j := range joints {
			if j == delNode {
				continue
			}
			next = append(next, remap(j))
		}
		e.SetSkinJoints(si, next)
		if sk := e.skinSkeleton(si); sk >= 0 {
			if sk == delNode {
				e.setSkinSkeleton(si, -1)
			} else {
				e.setSkinSkeleton(si, remap(sk))
			}
		}
	}

	// Filter and remap animations[*].channels[*].target.node.
	removedChannels := 0
	if len(e.Animations) > 0 {
		keptAnims := make([]map[string]json.RawMessage, 0, len(e.Animations))
		for _, anim := range e.Animations {
			rawCh, ok := anim["channels"]
			if !ok {
				keptAnims = append(keptAnims, anim)
				continue
			}
			var channels []map[string]json.RawMessage
			if err := json.Unmarshal(rawCh, &channels); err != nil {
				return removedChannels, err
			}
			keptCh := make([]map[string]json.RawMessage, 0, len(channels))
			for _, ch := range channels {
				rawTarget, ok := ch["target"]
				if !ok {
					keptCh = append(keptCh, ch)
					continue
				}
				var target map[string]json.RawMessage
				if err := json.Unmarshal(rawTarget, &target); err != nil {
					return removedChannels, err
				}
				if rawNode, hasNode := target["node"]; hasNode {
					var ni int
					if err := json.Unmarshal(rawNode, &ni); err == nil {
						if ni == delNode {
							removedChannels++
							continue
						}
						if ni > delNode {
							target["node"], _ = json.Marshal(ni - 1)
							ch["target"], _ = json.Marshal(target)
						}
					}
				}
				keptCh = append(keptCh, ch)
			}
			// glTF requires every animation to have at least one channel.
			if len(keptCh) == 0 {
				continue
			}
			anim["channels"], _ = json.Marshal(keptCh)
			keptAnims = append(keptAnims, anim)
		}
		e.Animations = keptAnims
	}

	return removedChannels, nil
}

// RemoveNodesAndRemap removes every node index present in remove from e.Nodes
// and remaps all node references across nodes, scenes, skins and animations in a single pass.
func (e *GlbEditor) RemoveNodesAndRemap(remove map[int]bool) (int, error) {
	if len(remove) == 0 {
		return 0, nil
	}
	n := len(e.Nodes)
	newIdx := make([]int, n)
	kept := make([]map[string]json.RawMessage, 0, n)
	for i := range n {
		if remove[i] {
			newIdx[i] = -1
			continue
		}
		newIdx[i] = len(kept)
		kept = append(kept, e.Nodes[i])
	}
	e.Nodes = kept

	remapSlice := func(xs []int) []int {
		next := make([]int, 0, len(xs))
		for _, idx := range xs {
			if idx >= 0 && idx < n && newIdx[idx] >= 0 {
				next = append(next, newIdx[idx])
			}
		}
		return next
	}

	for i := range e.Nodes {
		if kids := e.NodeChildren(i); len(kids) > 0 {
			e.SetNodeChildren(i, remapSlice(kids))
		}
	}
	for si := range e.Scenes {
		if roots := e.SceneNodes(si); len(roots) > 0 {
			e.SetSceneNodes(si, remapSlice(roots))
		}
	}
	for si := range e.Skins {
		if joints := e.SkinJoints(si); len(joints) > 0 {
			e.SetSkinJoints(si, remapSlice(joints))
		}
		if sk := e.skinSkeleton(si); sk >= 0 {
			if sk < n && newIdx[sk] >= 0 {
				e.setSkinSkeleton(si, newIdx[sk])
			} else {
				e.setSkinSkeleton(si, -1)
			}
		}
	}

	removedChannels := 0
	if len(e.Animations) > 0 {
		keptAnims := make([]map[string]json.RawMessage, 0, len(e.Animations))
		for _, anim := range e.Animations {
			rawCh, ok := anim["channels"]
			if !ok {
				keptAnims = append(keptAnims, anim)
				continue
			}
			var channels []map[string]json.RawMessage
			if err := json.Unmarshal(rawCh, &channels); err != nil {
				return removedChannels, err
			}
			keptCh := make([]map[string]json.RawMessage, 0, len(channels))
			for _, ch := range channels {
				rawTarget, ok := ch["target"]
				if !ok {
					keptCh = append(keptCh, ch)
					continue
				}
				var target map[string]json.RawMessage
				if err := json.Unmarshal(rawTarget, &target); err != nil {
					return removedChannels, err
				}
				if rawNode, hasNode := target["node"]; hasNode {
					var ni int
					if err := json.Unmarshal(rawNode, &ni); err == nil {
						if ni < 0 || ni >= n || newIdx[ni] < 0 {
							removedChannels++
							continue
						}
						if newIdx[ni] != ni {
							target["node"], _ = json.Marshal(newIdx[ni])
							ch["target"], _ = json.Marshal(target)
						}
					}
				}
				keptCh = append(keptCh, ch)
			}
			if len(keptCh) == 0 {
				continue
			}
			anim["channels"], _ = json.Marshal(keptCh)
			keptAnims = append(keptAnims, anim)
		}
		e.Animations = keptAnims
	}
	return removedChannels, nil
}

// DeleteRootExtension removes a top-level glTF extension and its entries in extensionsUsed/extensionsRequired.
func (e *GlbEditor) DeleteRootExtension(name string) {
	if raw, ok := e.rawDoc["extensions"]; ok {
		var exts map[string]json.RawMessage
		if json.Unmarshal(raw, &exts) == nil {
			delete(exts, name)
			if len(exts) == 0 {
				delete(e.rawDoc, "extensions")
			} else if b, err := json.Marshal(exts); err == nil {
				e.rawDoc["extensions"] = b
			}
		}
	}
	for _, key := range []string{"extensionsUsed", "extensionsRequired"} {
		raw, ok := e.rawDoc[key]
		if !ok {
			continue
		}
		var list []string
		if json.Unmarshal(raw, &list) != nil {
			continue
		}
		filtered := slices.DeleteFunc(list, func(s string) bool { return s == name })
		if len(filtered) == 0 {
			delete(e.rawDoc, key)
		} else if b, err := json.Marshal(filtered); err == nil {
			e.rawDoc[key] = b
		}
	}
}
