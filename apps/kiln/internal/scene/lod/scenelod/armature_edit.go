package scenelod

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/modelfile"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// AddBone inserts a new bone/socket node under opts.Parent (or the skeleton root if
// omitted), appends it to the skin's joints with its exact inverse bind matrix, and
// preserves all existing skin weights and animation clips.
func AddBone(glb []byte, opts scenecore1.AddBoneOptions) ([]byte, scenecore1.AddBoneReport, error) {
	var rep scenecore1.AddBoneReport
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

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose add-bone: model has no skeleton skins")
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}

	inSkin := ed.SkinJointMask()
	for i := range ed.Nodes {
		if inSkin[i] && ed.NodeName(i) == name {
			return nil, rep, fmt.Errorf("pose add-bone: bone %q already exists", name)
		}
	}

	// Resolve parent node index.
	parentIdx := -1
	if pName := strings.TrimSpace(opts.Parent); pName != "" {
		parentIdx = ed.FindJointOrNodeByName(pName, inSkin)
		if parentIdx < 0 {
			return nil, rep, fmt.Errorf("pose add-bone: parent bone %q not found", pName)
		}
	} else {
		parentIdx = ed.DefaultSkeletonRoot(inSkin)
		if parentIdx < 0 {
			return nil, rep, errors.New("pose add-bone: skeleton has no root joint")
		}
	}

	oldWorlds := ed.WorldMatrices()

	// Append the new bone node at the end so no existing node index changes.
	localTr := math3d.Transform{
		Pos:   math3d.Vec3{X: float32(opts.Pos[0]), Y: float32(opts.Pos[1]), Z: float32(opts.Pos[2])},
		Rot:   EulerXYZDegToQuat(opts.Rot),
		Scale: math3d.Vec3{X: 1, Y: 1, Z: 1},
	}
	newNodeIdx := ed.InternalAppendNode(name, localTr)
	kids := ed.NodeChildren(parentIdx)
	kids = append(kids, newNodeIdx)
	ed.SetNodeChildren(parentIdx, kids)

	newWorlds := ed.WorldMatrices()
	worldPos := newWorlds[newNodeIdx].TransformPoint(math3d.Vec3{})

	// Determine target skins: every skin that contains parentIdx (or skin 0 if parent is outside skins).
	var targetSkins []int
	for si := range ed.Skins {
		if slices.Contains(ed.SkinJoints(si), parentIdx) {
			targetSkins = append(targetSkins, si)
		}
	}
	if len(targetSkins) == 0 {
		targetSkins = []int{0}
	}

	firstJointIdx := -1
	for _, si := range targetSkins {
		joints := ed.SkinJoints(si)
		mBind := ed.SkinBindBaseMatrix(si, oldWorlds, doc)
		var ibms []math3d.Mat4
		if si < len(doc.Skins) && len(doc.Skins[si].InverseBindMatrices) == len(joints) {
			ibms = slices.Clone(doc.Skins[si].InverseBindMatrices)
		} else {
			ibms = make([]math3d.Mat4, len(joints))
			for k, j := range joints {
				inv, ok := oldWorlds[j].Inverse()
				if !ok {
					return nil, rep, fmt.Errorf("pose add-bone: joint %q matrix is not invertible", ed.NodeName(j))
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
		ed.SetSkinJoints(si, joints)
		if err := ed.WriteSkinIBMs(si, ibms); err != nil {
			return nil, rep, fmt.Errorf("pose add-bone: %w", err)
		}
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose add-bone: %w", err)
	}

	rep = scenecore1.AddBoneReport{
		Name:          name,
		Parent:        ed.NodeName(parentIdx),
		NodeIndex:     newNodeIdx,
		JointIndex:    firstJointIdx,
		WorldPosition: [3]float64{PoseRound6(float64(worldPos.X)), PoseRound6(float64(worldPos.Y)), PoseRound6(float64(worldPos.Z))},
		AffectedSkins: len(targetSkins),
		TotalBones:    ed.CountSkinJoints(),
	}
	return out, rep, nil
}

// SymmetrizeRig implements Blender's Armature -> Symmetrize: mirrors unilateral or
// paired .L/_L/Left <-> .R/_R/Right bones (position and orientation across X=0)
// from the source side to the target side, creating missing counterpart bones or
// aligning existing ones, and updates IBMs.
func SymmetrizeRig(glb []byte, opts scenecore1.SymmetrizeRigOptions) ([]byte, scenecore1.SymmetrizeRigReport, error) {
	var rep scenecore1.SymmetrizeRigReport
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

	doc, err := modelfile.Load(glb, nil)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}
	if len(doc.Skins) == 0 {
		return nil, rep, errors.New("pose symmetrize: model has no skeleton skins")
	}
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	inSkin := ed.SkinJointMask()
	oldParents := ed.ParentMap()
	oldWorlds := ed.WorldMatrices()
	oldWorldTrs := ed.WorldTransforms()
	order := ed.TopoOrder()

	// Map bone name -> node index among skin joints.
	byName := make(map[string]int, len(ed.Nodes))
	for i := range ed.Nodes {
		if inSkin[i] {
			if n := ed.NodeName(i); n != "" {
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
		return scenecore3.CanonicalQuat(math3d.Quat{X: q.X, Y: -q.Y, Z: -q.Z, W: q.W})
	}

	const centerEps float32 = 1e-6
	var created, aligned []string
	// Track newly created nodes per skin so we append them to the same skins as their source bone.
	skinAdded := make([][]int, len(ed.Skins))

	for _, srcIdx := range order {
		if !inSkin[srcIdx] {
			continue
		}
		srcName := ed.NodeName(srcIdx)
		mirrorName, hasSide := scenecore3.MirrorBoneName(srcName)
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
					return nil, rep, fmt.Errorf("pose symmetrize: parent %q matrix is not invertible", ed.NodeName(dstParent))
				}
				dstLocalMat = invP.Mul(dstWorldMat)
			} else {
				dstLocalMat = dstWorldMat
			}
			pos, rot, scale, ok := dstLocalMat.Decompose()
			if !ok {
				return nil, rep, fmt.Errorf("pose symmetrize: failed to decompose transform for %q", mirrorName)
			}
			ed.SetNodeTRS(dstIdx, math3d.Transform{Pos: pos, Rot: rot, Scale: scale})
			liveWorldMat[dstIdx] = dstWorldMat
			aligned = append(aligned, mirrorName)
			continue
		}

		// Create missing counterpart bone under mirrored parent (or same center parent).
		srcParent := liveParents[srcIdx]
		dstParent := srcParent
		if srcParent >= 0 {
			if pMirror, ok := scenecore3.MirrorBoneName(ed.NodeName(srcParent)); ok {
				if mpIdx, found := byName[pMirror]; found {
					dstParent = mpIdx
				}
			}
		}

		var dstLocalTr math3d.Transform
		if dstParent >= 0 {
			invP, ok := liveWorldMat[dstParent].Inverse()
			if !ok {
				return nil, rep, fmt.Errorf("pose symmetrize: parent %q matrix is not invertible", ed.NodeName(dstParent))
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

		dstIdx := ed.InternalAppendNode(mirrorName, dstLocalTr)
		byName[mirrorName] = dstIdx
		liveWorldMat = append(liveWorldMat, dstWorldMat)
		liveParents = append(liveParents, dstParent)

		if dstParent >= 0 {
			kids := ed.NodeChildren(dstParent)
			kids = append(kids, dstIdx)
			ed.SetNodeChildren(dstParent, kids)
		} else if len(ed.Scenes) > 0 {
			roots := ed.SceneNodes(0)
			roots = append(roots, dstIdx)
			ed.SetSceneNodes(0, roots)
		}

		for si := range ed.Skins {
			if slices.Contains(ed.SkinJoints(si), srcIdx) {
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
		joints := ed.SkinJoints(si)
		joints = append(joints, added...)
		ed.SetSkinJoints(si, joints)
	}

	// Recompute IBMs for all skins from updated world transforms.
	newWorlds := ed.WorldMatrices()
	affectedSkins, err := ed.RecomputeAllSkinIBMs(doc, oldWorlds, newWorlds)
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	out, err := ed.Pack()
	if err != nil {
		return nil, rep, fmt.Errorf("pose symmetrize: %w", err)
	}

	rep = scenecore1.SymmetrizeRigReport{
		Dir:           dir,
		Created:       created,
		Aligned:       aligned,
		AffectedSkins: affectedSkins,
		TotalBones:    ed.CountSkinJoints(),
	}
	return out, rep, nil
}
