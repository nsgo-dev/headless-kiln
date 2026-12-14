package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
)

// AddBoneOptions configures AddBone.
type AddBoneOptions struct {
	// Name is the required name of the new bone/socket node.
	Name string
	// Parent is the optional parent bone name; defaults to the skeleton root when empty.
	Parent string
	// Pos is the local translation (x, y, z) relative to the parent bone.
	Pos [3]float64
	// Rot is the local Euler XYZ rotation (rx, ry, rz) in degrees relative to the parent bone.
	Rot [3]float64
}

// AddBoneReport summarizes AddBone.
type AddBoneReport struct {
	Name          string     `json:"name"`
	Parent        string     `json:"parent,omitempty"`
	NodeIndex     int        `json:"nodeIndex"`
	JointIndex    int        `json:"jointIndex"`
	WorldPosition [3]float64 `json:"worldPosition"`
	AffectedSkins int        `json:"affectedSkins"`
	TotalBones    int        `json:"totalBones"`
}

// DeleteBoneOptions configures DeleteBone.
type DeleteBoneOptions struct {
	// Name is the required name of the bone to remove.
	Name string
}

// DeleteBoneReport summarizes DeleteBone.
type DeleteBoneReport struct {
	Deleted            string   `json:"deleted"`
	MergedInto         string   `json:"mergedInto,omitempty"`
	ReparentedChildren []string `json:"reparentedChildren,omitempty"`
	ReweightedVertices int      `json:"reweightedVertices"`
	RemovedChannels    int      `json:"removedChannels"`
	AffectedSkins      int      `json:"affectedSkins"`
	TotalBones         int      `json:"totalBones"`
}

// ReparentBoneOptions configures ReparentBone.
type ReparentBoneOptions struct {
	// Bone is the required name of the bone to reparent.
	Bone string
	// Parent is the required name of the new parent bone.
	Parent string
}

// ReparentBoneReport summarizes ReparentBone.
type ReparentBoneReport struct {
	Bone          string `json:"bone"`
	OldParent     string `json:"oldParent,omitempty"`
	NewParent     string `json:"newParent"`
	AffectedSkins int    `json:"affectedSkins"`
}

// SymmetrizeRigOptions configures SymmetrizeRig.
type SymmetrizeRigOptions struct {
	// Dir selects the mirror direction across X=0: "+to-" (default) or "-to+".
	Dir string
}

// SymmetrizeRigReport summarizes SymmetrizeRig.
type SymmetrizeRigReport struct {
	Dir           string   `json:"dir"`
	Created       []string `json:"created,omitempty"`
	Aligned       []string `json:"aligned,omitempty"`
	AffectedSkins int      `json:"affectedSkins"`
	TotalBones    int      `json:"totalBones"`
}

// AlignBoneRollOptions configures AlignBoneRoll.
type AlignBoneRollOptions struct {
	// Axis selects which local bone axis points along head->tail: "+y" (default) or "+z".
	Axis string
}

// AlignBoneRollReport summarizes AlignBoneRoll.
type AlignBoneRollReport struct {
	Axis          string   `json:"axis"`
	AlignedBones  []string `json:"alignedBones"`
	AffectedSkins int      `json:"affectedSkins"`
}

// AddBone inserts a new bone/socket node under opts.Parent (or the skeleton root if
// omitted), appends it to the skin's joints with its exact inverse bind matrix, and
// preserves all existing skin weights and animation clips.
func AddBone(glb []byte, opts AddBoneOptions) ([]byte, AddBoneReport, error) {
	var rep AddBoneReport
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return nil, rep, errors.New("pose add-bone: -name is required")
	}
	for _, v := range opts.Pos {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, rep, errors.New("pose add-bone: -pos values must be finite")
		}
	}
	for _, v := range opts.Rot {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil, rep, errors.New("pose add-bone: -rot values must be finite")
		}
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose add-bone: model has no skeleton skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}

	inSkin := ed.skinJointMask()
	for i := range ed.nodes {
		if inSkin[i] && ed.nodeName(i) == name {
			return nil, rep, fmt.Errorf("pose add-bone: bone %q already exists", name)
		}
	}

	// Resolve parent node index.
	parentIdx := -1
	if pName := strings.TrimSpace(opts.Parent); pName != "" {
		parentIdx = ed.findJointOrNodeByName(pName, inSkin)
		if parentIdx < 0 {
			return nil, rep, fmt.Errorf("pose add-bone: parent bone %q not found", pName)
		}
	} else {
		parentIdx = ed.defaultSkeletonRoot(inSkin)
		if parentIdx < 0 {
			return nil, rep, errors.New("pose add-bone: skeleton has no root joint")
		}
	}

	oldWorlds := ed.worldMatrices()

	// Append the new bone node at the end so no existing node index changes.
	localTr := math3d.Transform{
		Pos:   math3d.Vec3{X: float32(opts.Pos[0]), Y: float32(opts.Pos[1]), Z: float32(opts.Pos[2])},
		Rot:   eulerXYZDegToQuat(opts.Rot),
		Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
	}
	newNodeIdx := ed.appendNode(name, localTr)
	kids := ed.nodeChildren(parentIdx)
	kids = append(kids, newNodeIdx)
	ed.setNodeChildren(parentIdx, kids)

	newWorlds := ed.worldMatrices()
	worldPos := newWorlds[newNodeIdx].TransformPoint(math3d.Vec3{})

	// Determine target skins: every skin that contains parentIdx (or skin 0 if parent is outside skins).
	var targetSkins []int
	for si := range ed.skins {
		if slices.Contains(ed.skinJoints(si), parentIdx) {
			targetSkins = append(targetSkins, si)
		}
	}
	if len(targetSkins) == 0 {
		targetSkins = []int{0}
	}

	firstJointIdx := -1
	for _, si := range targetSkins {
		joints := ed.skinJoints(si)
		mBind := ed.skinBindBaseMatrix(si, oldWorlds, doc)
		var ibms []math3d.Mat4
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms = slices.Clone(doc.Skins[si].InverseBindMatrices)
		} else {
			ibms = make([]math3d.Mat4, len(joints))
			for k, j := range joints {
				inv, ok := oldWorlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("pose add-bone: joint %q matrix is not invertible", ed.nodeName(j))
				}
				ibms[k] = inv.Mul(mBind)
			}
		}

		newInv, ok := newWorlds[newNodeIdx].Inverse()
		if !ok {
			return nil, rep, fmt.Errorf("pose add-bone: new bone %q world matrix is not invertible", name)
		}
		if firstJointIdx < 0 {
			firstJointIdx = len(joints)
		}
		joints = append(joints, newNodeIdx)
		ibms = append(ibms, newInv.Mul(mBind))
		ed.setSkinJoints(si, joints)
		if err := ed.writeSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("pose add-bone: %w", err)
		}
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}

	rep = AddBoneReport{
		Name:          name,
		Parent:        ed.nodeName(parentIdx),
		NodeIndex:     newNodeIdx,
		JointIndex:    firstJointIdx,
		WorldPosition: [3]float64{poseRound6(float64(worldPos.X)), poseRound6(float64(worldPos.Y)), poseRound6(float64(worldPos.Z))},
		AffectedSkins: len(targetSkins),
		TotalBones:    ed.countSkinJoints(),
	}
	return out, rep, nil
}

// DeleteBone removes a bone cleanly: re-parents its direct children to its parent
// while preserving their world rest transforms, merges its skin weights into its
// parent bone (renormalized to top-4), and removes/updates its IBM and animation channels.
func DeleteBone(glb []byte, opts DeleteBoneOptions) ([]byte, DeleteBoneReport, error) {
	var rep DeleteBoneReport
	name := strings.TrimSpace(opts.Name)
	if name == "" {
		return nil, rep, errors.New("pose delete-bone: -name is required")
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose delete-bone: model has no skeleton skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}

	inSkin := ed.skinJointMask()
	delNode := ed.findJointByName(name, inSkin)
	if delNode < 0 {
		return nil, rep, fmt.Errorf("pose delete-bone: bone %q not found in skeleton", name)
	}

	// Refuse to delete the last remaining joint of any skin.
	for si := range ed.skins {
		joints := ed.skinJoints(si)
		if slices.Contains(joints, delNode) && len(joints) <= 1 {
			return nil, rep, fmt.Errorf("pose delete-bone: cannot delete the only bone %q of skin %d", name, si)
		}
	}

	oldParents := ed.parentMap()
	oldLocals := ed.localTransforms()
	oldWorlds := ed.worldMatrices()

	parentNode := oldParents[delNode]
	children := slices.Clone(ed.nodeChildren(delNode))

	// Re-parent direct children to parentNode (or scene roots) preserving world rest transforms.
	var reparentedNames []string
	for _, c := range children {
		reparentedNames = append(reparentedNames, ed.nodeName(c))
		var newLocalMat math3d.Mat4
		if parentNode >= 0 {
			invP, ok := oldWorlds[parentNode].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("pose delete-bone: parent %q matrix is not invertible", ed.nodeName(parentNode))
			}
			newLocalMat = invP.Mul(oldWorlds[c])
		} else {
			newLocalMat = oldWorlds[c]
		}
		if pos, rot, scale, ok := newLocalMat.Decompose(); ok {
			ed.setNodeTRS(c, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		} else {
			ed.setNodeTRS(c, oldLocals[delNode].Mul(oldLocals[c]))
		}
	}

	// Update parent's children list (or scene roots).
	if parentNode >= 0 {
		pKids := ed.nodeChildren(parentNode)
		nextKids := make([]int, 0, len(pKids)-1+len(children))
		for _, k := range pKids {
			if k == delNode {
				nextKids = append(nextKids, children...)
			} else {
				nextKids = append(nextKids, k)
			}
		}
		ed.setNodeChildren(parentNode, nextKids)
	} else {
		for si := range ed.scenes {
			roots := ed.sceneNodes(si)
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
				ed.setSceneNodes(si, nextRoots)
			}
		}
	}
	ed.setNodeChildren(delNode, nil)

	// Update each skin containing delNode: merge weights into parent bone, update joints and IBMs.
	var mergedIntoName string
	affectedSkins := 0
	reweightedVerts := 0

	for si := range ed.skins {
		joints := ed.skinJoints(si)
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
			mergedIntoName = ed.nodeName(mergeNodeIdx)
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
		mBind := ed.skinBindBaseMatrix(si, oldWorlds, doc)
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
					return nil, rep, fmt.Errorf("pose delete-bone: joint %q matrix is not invertible", ed.nodeName(j))
				}
				newIBMs = append(newIBMs, inv.Mul(mBind))
			}
		}
		ed.setSkinJoints(si, newJoints)
		if err := ed.writeSkinIBMs(si, newIBMs); err != nil {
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

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose delete-bone: %w", err)
	}

	rep = DeleteBoneReport{
		Deleted:            name,
		MergedInto:         mergedIntoName,
		ReparentedChildren: reparentedNames,
		ReweightedVertices: reweightedVerts,
		RemovedChannels:    removedChannels,
		AffectedSkins:      affectedSkins,
		TotalBones:         ed.countSkinJoints(),
	}
	return out, rep, nil
}

// ReparentBone re-parents opts.Bone under opts.Parent, rejecting cycles, while
// preserving the bone's exact world-space rest transform and updating IBMs.
func ReparentBone(glb []byte, opts ReparentBoneOptions) ([]byte, ReparentBoneReport, error) {
	var rep ReparentBoneReport
	boneName := strings.TrimSpace(opts.Bone)
	parentName := strings.TrimSpace(opts.Parent)
	if boneName == "" {
		return nil, rep, errors.New("pose reparent: -bone is required")
	}
	if parentName == "" {
		return nil, rep, errors.New("pose reparent: -parent is required")
	}

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose reparent: model has no skeleton skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	inSkin := ed.skinJointMask()
	boneIdx := ed.findJointByName(boneName, inSkin)
	if boneIdx < 0 {
		return nil, rep, fmt.Errorf("pose reparent: bone %q not found in skeleton", boneName)
	}
	newParentIdx := ed.findJointOrNodeByName(parentName, inSkin)
	if newParentIdx < 0 {
		return nil, rep, fmt.Errorf("pose reparent: parent %q not found", parentName)
	}
	if boneIdx == newParentIdx {
		return nil, rep, fmt.Errorf("pose reparent: cannot reparent bone %q to itself (cycle detected)", boneName)
	}

	parents := ed.parentMap()
	// Cycle check: newParentIdx must not be a descendant of boneIdx.
	for cur := newParentIdx; cur >= 0; cur = parents[cur] {
		if cur == boneIdx {
			return nil, rep, fmt.Errorf("pose reparent: cannot reparent %q under its descendant %q (cycle detected)", boneName, parentName)
		}
	}

	oldParentIdx := parents[boneIdx]
	oldParentName := ""
	if oldParentIdx >= 0 {
		oldParentName = ed.nodeName(oldParentIdx)
	}

	oldWorlds := ed.worldMatrices()

	if oldParentIdx != newParentIdx {
		// Detach from old parent (or scene roots).
		if oldParentIdx >= 0 {
			kids := ed.nodeChildren(oldParentIdx)
			next := make([]int, 0, len(kids))
			for _, k := range kids {
				if k != boneIdx {
					next = append(next, k)
				}
			}
			ed.setNodeChildren(oldParentIdx, next)
		} else {
			for si := range ed.scenes {
				roots := ed.sceneNodes(si)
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
					ed.setSceneNodes(si, next)
				}
			}
		}

		// Attach to new parent.
		newKids := ed.nodeChildren(newParentIdx)
		if !slices.Contains(newKids, boneIdx) {
			newKids = append(newKids, boneIdx)
			ed.setNodeChildren(newParentIdx, newKids)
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
		ed.setNodeTRS(boneIdx, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
	}

	// Recompute IBMs for all skins from updated world transforms.
	newWorlds := ed.worldMatrices()
	affectedSkins, err := ed.recomputeAllSkinIBMs(doc, oldWorlds, newWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose reparent: %w", err)
	}

	rep = ReparentBoneReport{
		Bone:          boneName,
		OldParent:     oldParentName,
		NewParent:     ed.nodeName(newParentIdx),
		AffectedSkins: affectedSkins,
	}
	return out, rep, nil
}

// SymmetrizeRig implements Blender's Armature -> Symmetrize: mirrors unilateral or
// paired .L/_L/Left <-> .R/_R/Right bones (position and orientation across X=0)
// from the source side to the target side, creating missing counterpart bones or
// aligning existing ones, and updates IBMs.
func SymmetrizeRig(glb []byte, opts SymmetrizeRigOptions) ([]byte, SymmetrizeRigReport, error) {
	var rep SymmetrizeRigReport
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		dir = "+to-"
	}
	var srcSign float32
	switch dir {
	case "+to-":
		srcSign = 1
	case "-to+":
		srcSign = -1
	default:
		return nil, rep, fmt.Errorf("pose symmetrize: -dir must be +to- or -to+, got %q", dir)
	}
	rep.Dir = dir

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose symmetrize: model has no skeleton skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	inSkin := ed.skinJointMask()
	oldParents := ed.parentMap()
	oldWorlds := ed.worldMatrices()
	oldWorldTrs := ed.worldTransforms()
	order := ed.topoOrder()

	// Map bone name -> node index among skin joints.
	byName := make(map[string]int, len(ed.nodes))
	for i := range ed.nodes {
		if inSkin[i] {
			if n := ed.nodeName(i); n != "" {
				if _, exists := byName[n]; !exists {
					byName[n] = i
				}
			}
		}
	}

	// Track live world transforms (updated as mirrored bones are created/aligned).
	liveWorldMat := slices.Clone(oldWorlds)
	liveParents := slices.Clone(oldParents)

	reflectQ := func(q math3d.Quat) math3d.Quat {
		return canonicalQuat(math3d.Quat{X: q.X, Y: -q.Y, Z: -q.Z, W: q.W})
	}

	const centerEps float32 = 1e-6
	var created, aligned []string
	// Track newly created nodes per skin so we append them to the same skins as their source bone.
	skinAdded := make([][]int, len(ed.skins))

	for _, srcIdx := range order {
		if !inSkin[srcIdx] {
			continue
		}
		srcName := ed.nodeName(srcIdx)
		mirrorName, hasSide := MirrorBoneName(srcName)
		if !hasSide || mirrorName == srcName {
			continue
		}

		srcTr := oldWorldTrs[srcIdx]
		// Determine whether srcIdx is on the source side for dir.
		onSource := false
		if srcTr.Pos.X*srcSign > centerEps {
			onSource = true
		} else if math.Abs(float64(srcTr.Pos.X)) <= float64(centerEps) {
			if dir == "+to-" && !isRightSideName(srcName) {
				onSource = true
			} else if dir == "-to+" && isRightSideName(srcName) {
				onSource = true
			}
		}
		if !onSource {
			continue
		}

		dstWorldTr := math3d.Transform{
			Pos:   math3d.Vec3{X: -srcTr.Pos.X, Y: srcTr.Pos.Y, Z: srcTr.Pos.Z},
			Rot:   reflectQ(srcTr.Rot),
			Scale: srcTr.Scale,
		}
		dstWorldMat := dstWorldTr.ToMat4()

		if dstIdx, exists := byName[mirrorName]; exists {
			// Align existing counterpart bone to exact mirrored world transform.
			dstParent := liveParents[dstIdx]
			var dstLocalMat math3d.Mat4
			if dstParent >= 0 {
				invP, ok := liveWorldMat[dstParent].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("pose symmetrize: parent %q matrix is not invertible", ed.nodeName(dstParent))
				}
				dstLocalMat = invP.Mul(dstWorldMat)
			} else {
				dstLocalMat = dstWorldMat
			}
			pos, rot, scale, ok := dstLocalMat.Decompose()
			if !ok {
				return nil, rep, fmt.Errorf("pose symmetrize: failed to decompose transform for %q", mirrorName)
			}
			ed.setNodeTRS(dstIdx, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
			liveWorldMat[dstIdx] = dstWorldMat
			aligned = append(aligned, mirrorName)
			continue
		}

		// Create missing counterpart bone under mirrored parent (or same center parent).
		srcParent := liveParents[srcIdx]
		dstParent := srcParent
		if srcParent >= 0 {
			if pMirror, ok := MirrorBoneName(ed.nodeName(srcParent)); ok {
				if mpIdx, found := byName[pMirror]; found {
					dstParent = mpIdx
				}
			}
		}

		var dstLocalTr math3d.Transform
		if dstParent >= 0 {
			invP, ok := liveWorldMat[dstParent].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("pose symmetrize: parent %q matrix is not invertible", ed.nodeName(dstParent))
			}
			dstLocalMat := invP.Mul(dstWorldMat)
			pos, rot, scale, ok := dstLocalMat.Decompose()
			if !ok {
				return nil, rep, fmt.Errorf("pose symmetrize: failed to decompose local transform for %q", mirrorName)
			}
			dstLocalTr = math3d.Transform{Pos: pos, Rot: rot, Scale: scale}
		} else {
			dstLocalTr = dstWorldTr
		}

		dstIdx := ed.appendNode(mirrorName, dstLocalTr)
		byName[mirrorName] = dstIdx
		liveWorldMat = append(liveWorldMat, dstWorldMat)
		liveParents = append(liveParents, dstParent)

		if dstParent >= 0 {
			kids := ed.nodeChildren(dstParent)
			kids = append(kids, dstIdx)
			ed.setNodeChildren(dstParent, kids)
		} else if len(ed.scenes) > 0 {
			roots := ed.sceneNodes(0)
			roots = append(roots, dstIdx)
			ed.setSceneNodes(0, roots)
		}

		for si := range ed.skins {
			if slices.Contains(ed.skinJoints(si), srcIdx) {
				skinAdded[si] = append(skinAdded[si], dstIdx)
			}
		}
		created = append(created, mirrorName)
	}

	// Append created joints to their skins.
	for si, added := range skinAdded {
		if len(added) == 0 {
			continue
		}
		joints := ed.skinJoints(si)
		joints = append(joints, added...)
		ed.setSkinJoints(si, joints)
	}

	// Recompute IBMs for all skins from updated world transforms.
	newWorlds := ed.worldMatrices()
	affectedSkins, err := ed.recomputeAllSkinIBMs(doc, oldWorlds, newWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	rep = SymmetrizeRigReport{
		Dir:           dir,
		Created:       created,
		Aligned:       aligned,
		AffectedSkins: affectedSkins,
		TotalBones:    ed.countSkinJoints(),
	}
	return out, rep, nil
}

// AlignBoneRoll standardizes every skin bone's local orientation so its primary axis
// (+y or +z) points along the bone's head-to-tail direction with consistent roll,
// preserving every bone's world position and the mesh's exact world rest pose by
// recomputing inverse bind matrices.
func AlignBoneRoll(glb []byte, opts AlignBoneRollOptions) ([]byte, AlignBoneRollReport, error) {
	var rep AlignBoneRollReport
	axis := strings.ToLower(strings.TrimSpace(opts.Axis))
	if axis == "" {
		axis = "+y"
	}
	if axis != "+y" && axis != "+z" {
		return nil, rep, fmt.Errorf("pose align-roll: -axis must be +y or +z, got %q", opts.Axis)
	}
	rep.Axis = axis

	doc, err := gltf.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose align-roll: model has no skeleton skins")
	}
	ed, err := newGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	inSkin := ed.skinJointMask()
	parents := ed.parentMap()
	oldWorlds := ed.worldMatrices()
	oldWorldTrs := ed.worldTransforms()
	order := ed.topoOrder()

	// Collect skin-only parent & children for each skin joint (same convention as InspectBones).
	skinChildren := make([][]int, len(ed.nodes))
	skinParent := make([]int, len(ed.nodes))
	for i := range skinParent {
		skinParent[i] = -1
	}
	for i := range ed.nodes {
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
						ed.setNodeTRS(j, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
					}
				}
			}
			continue
		}

		head := oldWorldTrs[j].Pos
		dir := boneHeadToTailDir(j, head, skinParent[j], skinChildren[j], oldWorldTrs)
		worldRot := alignedBoneWorldRot(dir, axis)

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
				return nil, rep, fmt.Errorf("pose align-roll: parent %q matrix is not invertible", ed.nodeName(p))
			}
			localMat = invP.Mul(targetWorldMat)
		} else {
			localMat = targetWorldMat
		}
		pos, rot, scale, ok := localMat.Decompose()
		if !ok {
			return nil, rep, fmt.Errorf("pose align-roll: failed to decompose local transform for %q", ed.nodeName(j))
		}
		ed.setNodeTRS(j, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
		newWorlds[j] = targetWorldMat
		if name := ed.nodeName(j); name != "" {
			alignedBones = append(alignedBones, name)
		}
	}

	// Recompute IBMs from the new world matrices so the mesh world rest pose is preserved identically.
	finalWorlds := ed.worldMatrices()
	affectedSkins, err := ed.recomputeAllSkinIBMs(doc, oldWorlds, finalWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	out, err := ed.pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose align-roll: %w", err)
	}

	rep = AlignBoneRollReport{
		Axis:          axis,
		AlignedBones:  alignedBones,
		AffectedSkins: affectedSkins,
	}
	return out, rep, nil
}

func boneHeadToTailDir(j int, head math3d.Vec3, parent int, kids []int, worldTrs []math3d.Transform) math3d.Vec3 {
	const eps = 1e-6
	if len(kids) == 1 {
		d := worldTrs[kids[0]].Pos.Sub(head)
		if d.Len() > eps {
			return d.Norm()
		}
	} else if len(kids) > 1 {
		var sum math3d.Vec3
		for _, c := range kids {
			sum = sum.Add(worldTrs[c].Pos)
		}
		tail := sum.Scale(1.0 / float32(len(kids)))
		d := tail.Sub(head)
		if d.Len() > eps {
			return d.Norm()
		}
	}
	if parent >= 0 {
		d := head.Sub(worldTrs[parent].Pos)
		if d.Len() > eps {
			return d.Norm()
		}
	}
	return math3d.Vec3{Y: 1}
}

// alignedBoneWorldRot builds a deterministic right-handed world rotation whose local
// +Y (axis == "+y") or +Z (axis == "+z") axis points along unit vector dir.
func alignedBoneWorldRot(dir math3d.Vec3, axis string) math3d.Quat {
	dir = dir.Norm()
	var xAxis, yAxis, zAxis math3d.Vec3
	switch axis {
	case "+z":
		zAxis = dir
		ref := math3d.Vec3{Y: 1}
		if math.Abs(float64(zAxis.Dot(ref))) > 0.999 {
			ref = math3d.Vec3{X: 1}
		}
		xAxis = ref.Cross(zAxis).Norm()
		yAxis = zAxis.Cross(xAxis).Norm()
	default: // "+y"
		yAxis = dir
		ref := math3d.Vec3{Z: 1}
		if math.Abs(float64(yAxis.Dot(ref))) > 0.999 {
			ref = math3d.Vec3{X: 1}
		}
		xAxis = yAxis.Cross(ref).Norm()
		zAxis = xAxis.Cross(yAxis).Norm()
	}
	m := math3d.Mat3FromCols(xAxis, yAxis, zAxis)
	return canonicalQuat(math3d.QuatFromMat3(m))
}

// --- GLB structural editor ---

type glbEditor struct {
	rawDoc      map[string]json.RawMessage
	bin         []byte
	nodes       []map[string]json.RawMessage
	skins       []map[string]json.RawMessage
	scenes      []map[string]json.RawMessage
	meshes      []map[string]json.RawMessage
	buffers     []map[string]json.RawMessage
	bufferViews []map[string]json.RawMessage
	accessors   []map[string]json.RawMessage
	animations  []map[string]json.RawMessage
	hasAnims    bool
}

func newGLBEditor(glb []byte) (*glbEditor, error) {
	rawDoc, bin, err := unpackGLB(glb)
	if err != nil {
		return nil, err
	}
	ed := &glbEditor{rawDoc: rawDoc, bin: bin}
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
	if err := load("nodes", &ed.nodes); err != nil {
		return nil, err
	}
	if err := load("skins", &ed.skins); err != nil {
		return nil, err
	}
	if err := load("scenes", &ed.scenes); err != nil {
		return nil, err
	}
	if err := load("meshes", &ed.meshes); err != nil {
		return nil, err
	}
	if err := load("buffers", &ed.buffers); err != nil {
		return nil, err
	}
	if err := load("bufferViews", &ed.bufferViews); err != nil {
		return nil, err
	}
	if err := load("accessors", &ed.accessors); err != nil {
		return nil, err
	}
	if _, ok := rawDoc["animations"]; ok {
		ed.hasAnims = true
		if err := load("animations", &ed.animations); err != nil {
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

func (e *glbEditor) pack() ([]byte, error) {
	if len(e.buffers) > 0 {
		bl, _ := json.Marshal(len(e.bin))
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
	if err := put("nodes", e.nodes, len(e.nodes) > 0); err != nil {
		return nil, err
	}
	if err := put("skins", e.skins, len(e.skins) > 0); err != nil {
		return nil, err
	}
	if err := put("scenes", e.scenes, len(e.scenes) > 0); err != nil {
		return nil, err
	}
	if err := put("meshes", e.meshes, len(e.meshes) > 0); err != nil {
		return nil, err
	}
	if err := put("buffers", e.buffers, len(e.buffers) > 0); err != nil {
		return nil, err
	}
	if err := put("bufferViews", e.bufferViews, len(e.bufferViews) > 0); err != nil {
		return nil, err
	}
	if err := put("accessors", e.accessors, len(e.accessors) > 0); err != nil {
		return nil, err
	}
	if e.hasAnims {
		if err := put("animations", e.animations, len(e.animations) > 0); err != nil {
			return nil, err
		}
	}
	jb, err := json.Marshal(e.rawDoc)
	if err != nil {
		return nil, err
	}
	return packGLB(jb, e.bin), nil
}

func (e *glbEditor) nodeName(i int) string {
	if i < 0 || i >= len(e.nodes) {
		return ""
	}
	var name string
	if raw, ok := e.nodes[i]["name"]; ok {
		_ = json.Unmarshal(raw, &name)
	}
	return name
}

func (e *glbEditor) nodeChildren(i int) []int {
	if i < 0 || i >= len(e.nodes) {
		return nil
	}
	var kids []int
	if raw, ok := e.nodes[i]["children"]; ok {
		_ = json.Unmarshal(raw, &kids)
	}
	return kids
}

func (e *glbEditor) setNodeChildren(i int, kids []int) {
	if i < 0 || i >= len(e.nodes) {
		return
	}
	if len(kids) == 0 {
		delete(e.nodes[i], "children")
		return
	}
	b, _ := json.Marshal(kids)
	e.nodes[i]["children"] = b
}

func (e *glbEditor) sceneNodes(si int) []int {
	if si < 0 || si >= len(e.scenes) {
		return nil
	}
	var roots []int
	if raw, ok := e.scenes[si]["nodes"]; ok {
		_ = json.Unmarshal(raw, &roots)
	}
	return roots
}

func (e *glbEditor) setSceneNodes(si int, roots []int) {
	if si < 0 || si >= len(e.scenes) {
		return
	}
	if len(roots) == 0 {
		delete(e.scenes[si], "nodes")
		return
	}
	b, _ := json.Marshal(roots)
	e.scenes[si]["nodes"] = b
}

func (e *glbEditor) nodeLocalTransform(i int) math3d.Transform {
	tr := math3d.TransformIdentity()
	if i < 0 || i >= len(e.nodes) {
		return tr
	}
	n := e.nodes[i]
	if raw, ok := n["matrix"]; ok {
		var m [16]float32
		if err := json.Unmarshal(raw, &m); err == nil {
			if pos, rot, scale, ok := math3d.Mat4(m).Decompose(); ok {
				return math3d.Transform{Pos: pos, Rot: canonicalQuat(rot), Scale: scale}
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
			tr.Rot = canonicalQuat(math3d.Quat{X: r[0], Y: r[1], Z: r[2], W: r[3]})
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

func (e *glbEditor) setNodeTRS(i int, tr math3d.Transform) {
	if i < 0 || i >= len(e.nodes) {
		return
	}
	q := canonicalQuat(tr.Rot)
	delete(e.nodes[i], "matrix")
	tb, _ := json.Marshal([3]float32{tr.Pos.X, tr.Pos.Y, tr.Pos.Z})
	rb, _ := json.Marshal([4]float32{q.X, q.Y, q.Z, q.W})
	sb, _ := json.Marshal([3]float32{tr.Scale.X, tr.Scale.Y, tr.Scale.Z})
	e.nodes[i]["translation"] = tb
	e.nodes[i]["rotation"] = rb
	e.nodes[i]["scale"] = sb
}

func (e *glbEditor) appendNode(name string, tr math3d.Transform) int {
	nb, _ := json.Marshal(name)
	node := map[string]json.RawMessage{"name": nb}
	e.nodes = append(e.nodes, node)
	idx := len(e.nodes) - 1
	e.setNodeTRS(idx, tr)
	return idx
}

func (e *glbEditor) parentMap() []int {
	parents := make([]int, len(e.nodes))
	for i := range parents {
		parents[i] = -1
	}
	for p := range e.nodes {
		for _, c := range e.nodeChildren(p) {
			if c >= 0 && c < len(parents) {
				parents[c] = p
			}
		}
	}
	return parents
}

func (e *glbEditor) topoOrder() []int {
	parents := e.parentMap()
	order := make([]int, 0, len(e.nodes))
	visited := make([]bool, len(e.nodes))
	var visit func(int)
	visit = func(i int) {
		if visited[i] {
			return
		}
		visited[i] = true
		order = append(order, i)
		for _, c := range e.nodeChildren(i) {
			if c >= 0 && c < len(e.nodes) {
				visit(c)
			}
		}
	}
	for i := range e.nodes {
		if parents[i] < 0 {
			visit(i)
		}
	}
	for i := range e.nodes {
		if !visited[i] {
			visit(i)
		}
	}
	return order
}

func (e *glbEditor) localTransforms() []math3d.Transform {
	out := make([]math3d.Transform, len(e.nodes))
	for i := range e.nodes {
		out[i] = e.nodeLocalTransform(i)
	}
	return out
}

func (e *glbEditor) worldMatrices() []math3d.Mat4 {
	parents := e.parentMap()
	order := e.topoOrder()
	worlds := make([]math3d.Mat4, len(e.nodes))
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

func (e *glbEditor) worldTransforms() []math3d.Transform {
	worlds := e.worldMatrices()
	out := make([]math3d.Transform, len(worlds))
	for i, w := range worlds {
		if pos, rot, scale, ok := w.Decompose(); ok {
			out[i] = math3d.Transform{Pos: pos, Rot: canonicalQuat(rot), Scale: scale}
		} else {
			out[i] = math3d.TransformIdentity()
		}
	}
	return out
}

func (e *glbEditor) skinJoints(si int) []int {
	if si < 0 || si >= len(e.skins) {
		return nil
	}
	var joints []int
	if raw, ok := e.skins[si]["joints"]; ok {
		_ = json.Unmarshal(raw, &joints)
	}
	return joints
}

func (e *glbEditor) setSkinJoints(si int, joints []int) {
	if si < 0 || si >= len(e.skins) {
		return
	}
	b, _ := json.Marshal(joints)
	e.skins[si]["joints"] = b
}

func (e *glbEditor) skinSkeleton(si int) int {
	if si < 0 || si >= len(e.skins) {
		return -1
	}
	raw, ok := e.skins[si]["skeleton"]
	if !ok {
		return -1
	}
	var idx int
	if err := json.Unmarshal(raw, &idx); err != nil {
		return -1
	}
	return idx
}

func (e *glbEditor) setSkinSkeleton(si int, idx int) {
	if si < 0 || si >= len(e.skins) {
		return
	}
	if idx < 0 {
		delete(e.skins[si], "skeleton")
		return
	}
	b, _ := json.Marshal(idx)
	e.skins[si]["skeleton"] = b
}

func (e *glbEditor) skinJointMask() []bool {
	inSkin := make([]bool, len(e.nodes))
	for si := range e.skins {
		for _, j := range e.skinJoints(si) {
			if j >= 0 && j < len(inSkin) {
				inSkin[j] = true
			}
		}
	}
	return inSkin
}

func (e *glbEditor) countSkinJoints() int {
	inSkin := e.skinJointMask()
	n := 0
	for _, ok := range inSkin {
		if ok {
			n++
		}
	}
	return n
}

func (e *glbEditor) findJointByName(name string, inSkin []bool) int {
	for i := range e.nodes {
		if inSkin[i] && e.nodeName(i) == name {
			return i
		}
	}
	return -1
}

func (e *glbEditor) findJointOrNodeByName(name string, inSkin []bool) int {
	if idx := e.findJointByName(name, inSkin); idx >= 0 {
		return idx
	}
	for i := range e.nodes {
		if e.nodeName(i) == name {
			return i
		}
	}
	return -1
}

func (e *glbEditor) defaultSkeletonRoot(inSkin []bool) int {
	for si := range e.skins {
		if sk := e.skinSkeleton(si); sk >= 0 && sk < len(e.nodes) {
			return sk
		}
	}
	parents := e.parentMap()
	for si := range e.skins {
		for _, j := range e.skinJoints(si) {
			if j < 0 || j >= len(e.nodes) {
				continue
			}
			p := parents[j]
			if p < 0 || !inSkin[p] {
				return j
			}
		}
	}
	for si := range e.skins {
		if js := e.skinJoints(si); len(js) > 0 {
			return js[0]
		}
	}
	return -1
}

// skinBindBaseMatrix recovers the constant mesh bind transform M_bind such that
// oldWorld[j] * oldIBM[j] = M_bind (identity for standard glTF rigs).
func (e *glbEditor) skinBindBaseMatrix(si int, oldWorlds []math3d.Mat4, doc *gltf.Document) math3d.Mat4 {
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

func (e *glbEditor) appendAccessorBytes(raw []byte, componentType int, typ string, count int) int {
	for len(e.bin)%4 != 0 {
		e.bin = append(e.bin, 0)
	}
	off := len(e.bin)
	e.bin = append(e.bin, raw...)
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
	e.accessors = append(e.accessors, acc)
	return len(e.accessors) - 1
}

func (e *glbEditor) writeSkinIBMs(si int, ibms []math3d.Mat4) error {
	if si < 0 || si >= len(e.skins) {
		return fmt.Errorf("skin %d out of range", si)
	}
	raw := make([]byte, 0, len(ibms)*16*4)
	for _, m := range ibms {
		for _, f := range m {
			raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(f))
		}
	}
	accIdx := e.appendAccessorBytes(raw, 5126, "MAT4", len(ibms))
	b, _ := json.Marshal(accIdx)
	e.skins[si]["inverseBindMatrices"] = b
	return nil
}

func (e *glbEditor) recomputeAllSkinIBMs(doc *gltf.Document, oldWorlds, newWorlds []math3d.Mat4) (int, error) {
	affected := 0
	for si := range e.skins {
		joints := e.skinJoints(si)
		if len(joints) == 0 {
			continue
		}
		mBind := e.skinBindBaseMatrix(si, oldWorlds, doc)
		ibms := make([]math3d.Mat4, len(joints))
		for k, j := range joints {
			if j < 0 || j >= len(newWorlds) {
				return affected, fmt.Errorf("skin %d joint index %d out of range", si, j)
			}
			inv, ok := newWorlds[j].Inverse()
			if !ok {
				return affected, fmt.Errorf("joint %q world matrix is not invertible", e.nodeName(j))
			}
			ibms[k] = inv.Mul(mBind)
		}
		if err := e.writeSkinIBMs(si, ibms); err != nil {
			return affected, err
		}
		affected++
	}
	return affected, nil
}

func (e *glbEditor) accessorLayout(accIdx int) (offset, stride, count, compType int, err error) {
	if accIdx < 0 || accIdx >= len(e.accessors) {
		return 0, 0, 0, 0, fmt.Errorf("accessor %d out of range", accIdx)
	}
	var acc struct {
		BufferView    *int   `json:"bufferView"`
		ByteOffset    int    `json:"byteOffset"`
		ComponentType int    `json:"componentType"`
		Count         int    `json:"count"`
		Type          string `json:"type"`
	}
	accRaw, _ := json.Marshal(e.accessors[accIdx])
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

func (e *glbEditor) readJointsAccessor(accIdx int) ([][4]uint16, int, error) {
	off, stride, count, compType, err := e.accessorLayout(accIdx)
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
	if count > 0 && off+(count-1)*stride+elemSize > len(e.bin) {
		return nil, 0, fmt.Errorf("JOINTS_0 accessor %d exceeds BIN chunk", accIdx)
	}
	out := make([][4]uint16, count)
	for i := range count {
		p := off + i*stride
		if compType == 5121 {
			out[i] = [4]uint16{uint16(e.bin[p]), uint16(e.bin[p+1]), uint16(e.bin[p+2]), uint16(e.bin[p+3])}
		} else {
			out[i] = [4]uint16{
				binary.LittleEndian.Uint16(e.bin[p : p+2]),
				binary.LittleEndian.Uint16(e.bin[p+2 : p+4]),
				binary.LittleEndian.Uint16(e.bin[p+4 : p+6]),
				binary.LittleEndian.Uint16(e.bin[p+6 : p+8]),
			}
		}
	}
	return out, compType, nil
}

func (e *glbEditor) readWeightsAccessor(accIdx int) ([]math3d.Vec4, error) {
	off, stride, count, compType, err := e.accessorLayout(accIdx)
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
	if count > 0 && off+(count-1)*stride+elemSize > len(e.bin) {
		return nil, fmt.Errorf("WEIGHTS_0 accessor %d exceeds BIN chunk", accIdx)
	}
	out := make([]math3d.Vec4, count)
	for i := range count {
		p := off + i*stride
		switch compType {
		case 5126:
			out[i] = math3d.Vec4{
				X: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p : p+4])),
				Y: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p+4 : p+8])),
				Z: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p+8 : p+12])),
				W: math.Float32frombits(binary.LittleEndian.Uint32(e.bin[p+12 : p+16])),
			}
		case 5121:
			out[i] = math3d.Vec4{
				X: float32(e.bin[p]) / 255.0,
				Y: float32(e.bin[p+1]) / 255.0,
				Z: float32(e.bin[p+2]) / 255.0,
				W: float32(e.bin[p+3]) / 255.0,
			}
		case 5123:
			out[i] = math3d.Vec4{
				X: float32(binary.LittleEndian.Uint16(e.bin[p:p+2])) / 65535.0,
				Y: float32(binary.LittleEndian.Uint16(e.bin[p+2:p+4])) / 65535.0,
				Z: float32(binary.LittleEndian.Uint16(e.bin[p+4:p+6])) / 65535.0,
				W: float32(binary.LittleEndian.Uint16(e.bin[p+6:p+8])) / 65535.0,
			}
		}
	}
	return out, nil
}

func (e *glbEditor) writeJointsAccessor(joints [][4]uint16, preferByte bool) int {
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
		return e.appendAccessorBytes(raw, 5121, "VEC4", len(joints))
	}
	raw := make([]byte, 0, len(joints)*8)
	for _, j4 := range joints {
		for _, j := range j4 {
			raw = binary.LittleEndian.AppendUint16(raw, j)
		}
	}
	return e.appendAccessorBytes(raw, 5123, "VEC4", len(joints))
}

func (e *glbEditor) writeWeightsAccessor(weights []math3d.Vec4) int {
	raw := make([]byte, 0, len(weights)*16)
	for _, w := range weights {
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.X))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.Y))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.Z))
		raw = binary.LittleEndian.AppendUint32(raw, math.Float32bits(w.W))
	}
	return e.appendAccessorBytes(raw, 5126, "VEC4", len(weights))
}

func (e *glbEditor) mergeSkinWeightsOnDelete(skinIdx, delJointIdx, mergeJointIdx int) (int, error) {
	// Collect unique mesh indices referenced by nodes using skinIdx.
	meshSet := map[int]bool{}
	for _, n := range e.nodes {
		skRaw, hasSkin := n["skin"]
		mRaw, hasMesh := n["mesh"]
		if !hasSkin || !hasMesh {
			continue
		}
		var sk, mi int
		if json.Unmarshal(skRaw, &sk) == nil && sk == skinIdx && json.Unmarshal(mRaw, &mi) == nil {
			if mi >= 0 && mi < len(e.meshes) {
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
		rawPrims, ok := e.meshes[mi]["primitives"]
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
			joints, origCompType, err := e.readJointsAccessor(jAcc)
			if err != nil {
				return reweighted, err
			}
			weights, err := e.readWeightsAccessor(wAcc)
			if err != nil {
				return reweighted, err
			}
			if len(joints) != len(weights) {
				continue
			}
			for v := range joints {
				infl := unpackInfluences(joints[v], weights[v])
				hitDel := false
				for k := range infl {
					if infl[k].joint == delU16 {
						infl[k].joint = mergeU16
						hitDel = true
					}
				}
				if hitDel {
					reweighted++
				}
				j4, w4, n := packInfluences(infl, 4, mergeU16)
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
			attrs["JOINTS_0"] = e.writeJointsAccessor(joints, origCompType == 5121)
			attrs["WEIGHTS_0"] = e.writeWeightsAccessor(weights)
			prims[pi]["attributes"], _ = json.Marshal(attrs)
			meshChanged = true
		}
		if meshChanged {
			e.meshes[mi]["primitives"], _ = json.Marshal(prims)
		}
	}
	return reweighted, nil
}

// removeNodeAndRemap removes delNode from e.nodes and updates every node index
// reference in scenes, nodes, skins and animations.
func (e *glbEditor) removeNodeAndRemap(delNode int) (int, error) {
	remap := func(idx int) int {
		if idx > delNode {
			return idx - 1
		}
		return idx
	}

	// Remove node from nodes[].
	e.nodes = append(e.nodes[:delNode], e.nodes[delNode+1:]...)

	// Remap node.children.
	for i := range e.nodes {
		kids := e.nodeChildren(i)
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
		e.setNodeChildren(i, next)
	}

	// Remap scenes[*].nodes.
	for si := range e.scenes {
		roots := e.sceneNodes(si)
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
		e.setSceneNodes(si, next)
	}

	// Remap skins[*].joints and skins[*].skeleton.
	for si := range e.skins {
		joints := e.skinJoints(si)
		next := make([]int, 0, len(joints))
		for _, j := range joints {
			if j == delNode {
				continue
			}
			next = append(next, remap(j))
		}
		e.setSkinJoints(si, next)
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
	if len(e.animations) > 0 {
		keptAnims := make([]map[string]json.RawMessage, 0, len(e.animations))
		for _, anim := range e.animations {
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
		e.animations = keptAnims
	}

	return removedChannels, nil
}
