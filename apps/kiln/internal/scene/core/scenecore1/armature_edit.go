package scenecore1

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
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

func BoneHeadToTailDir(j int, head math3d.Vec3, parent int, kids []int, worldTrs []math3d.Transform) math3d.Vec3 {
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
