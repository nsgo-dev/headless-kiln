package authormeshchair

import (
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animclipedit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MirrorBones selects whether a mirror binds the mirrored copy of a skinned part to the opposite-side bones, as Blender's Mirror modifier Vertex Groups option; a mirrored left arm bound to the left bones would follow them instead of the right arm's.
type MirrorBones int

const (
	// MirrorBonesAuto rebinds copies mirrored across the X plane, the left/right plane of glTF and Blender characters, and leaves copies mirrored across Y or Z on their bones.
	MirrorBonesAuto MirrorBones = iota
	// MirrorBonesOn rebinds copies mirrored across any plane, for a model whose left/right axis is Y or Z.
	MirrorBonesOn
	// MirrorBonesOff keeps every copy bound to the original bones.
	MirrorBonesOff
)

// remaps reports whether a reflection across axis (0 = X, 1 = Y, 2 = Z) rebinds the copy; a copy reflected several times is rebound once per such reflection, so an even count lands back on the original bones.
func (m MirrorBones) remaps(axis int) bool {
	switch m {
	case MirrorBonesOn:
		return true
	case MirrorBonesOff:
		return false
	default:
		return axis == 0
	}
}

// Remaps reports whether a reflection across axis (0 = X, 1 = Y, 2 = Z) rebinds the mirrored copy to the opposite-side bones.
func (m MirrorBones) Remaps(axis int) bool {
	return m.remaps(axis)
}

// MirrorBonesReport summarizes how a mirror bound the mirrored copies of skinned parts; every field is empty for rigid input.
type MirrorBonesReport struct {
	// MirrorGroups says the mirrored copies of skinned parts were bound to the opposite-side bones.
	MirrorGroups bool `json:"mirrorGroups,omitempty"`
	// SkinnedParts counts the mirrored parts that carry joint influences.
	SkinnedParts int `json:"skinnedParts,omitempty"`
	// BonePairs counts the left/right joint pairs found across the distinct skins of the mirrored parts when MirrorGroups is set.
	BonePairs int `json:"bonePairs,omitempty"`
	// RemappedVertices counts the mirrored vertices whose influences moved to opposite-side joints.
	RemappedVertices int `json:"remappedVertices,omitempty"`
	// UnpairedSkins names the skins in which no left/right joint pair was found, so the mirrored copies of their parts stay bound to the original side's bones.
	UnpairedSkins []string `json:"unpairedSkins,omitempty"`
}

// mirrorBoneMaps caches the opposite-side joint map of each skin a mirror meets and records it in rep.
type mirrorBoneMaps struct {
	mode MirrorBones
	maps map[*scenemodel.Skin][]uint16
	rep  *MirrorBonesReport
}

func NewMirrorBoneMaps(mode MirrorBones, rep *MirrorBonesReport) *mirrorBoneMaps {
	return &mirrorBoneMaps{mode: mode, maps: map[*scenemodel.Skin][]uint16{}, rep: rep}
}

// part counts p when it is skinned to d's skin and, when a mirror across one of axes rebinds copies, returns the skin's opposite-side joint map, or nil for a rigid part, axes that rebind nothing or a skin without pairs; the caller applies it on the axes that rebind.
func (b *mirrorBoneMaps) Part(d *scenemodel.Drawable, p *scenemodel.Part, axes ...int) []uint16 {
	if p.Skin == nil || len(p.Skin.Joints) == 0 {
		return nil
	}
	b.rep.SkinnedParts++
	if d == nil || d.Skin == nil || !slices.ContainsFunc(axes, b.mode.remaps) {
		return nil
	}
	b.rep.MirrorGroups = true
	jm, ok := b.maps[d.Skin]
	if !ok {
		var pairs int
		jm, pairs = scenelod.MirrorJointMap(d.Skin, mirrorJointPartners)
		b.rep.BonePairs += pairs
		if pairs == 0 {
			jm = nil
			b.rep.UnpairedSkins = append(b.rep.UnpairedSkins, mirrorSkinLabel(d))
		}
		b.maps[d.Skin] = jm
	}
	return jm
}

// mirrorSkinLabel names d's skin for a report: the skin's name, else the drawing node's, else the object's.
func mirrorSkinLabel(d *scenemodel.Drawable) string {
	if d.Skin.Name != "" {
		return d.Skin.Name
	}
	if d.Node != nil && d.Node.Name != "" {
		return d.Node.Name
	}
	return d.Object
}

// mirrorJointPartners pairs a skin's joints by humanoid role before scene.MirrorJointMap falls back to side markers in their names.
func mirrorJointPartners(names []string) []int {
	p, _ := animclipedit.MirrorJointPartners(names)
	return p
}

// mirrorRemapJoints moves the weighted influences of j to their opposite-side joints and reports whether any moved; zero-weight slots and joints outside jointMap stay as they are.
func MirrorRemapJoints(j *[4]uint16, w math3d.Vec4, jointMap []uint16) bool {
	ws := [4]float32{w.X, w.Y, w.Z, w.W}
	moved := false
	for k, ji := range j {
		if ws[k] == 0 || int(ji) >= len(jointMap) || jointMap[ji] == ji {
			continue
		}
		j[k] = jointMap[ji]
		moved = true
	}
	return moved
}

// mirrorLODPart returns a part holding lod's mesh and private copies of its vertex colors and skin, to mirror like base. A level that shares base's skin object, as level 0 does, gets no skin: mirroring base already changed that object in place, and mirroring it again would double its influences. Copying the other skins and the colors keeps a mirror from writing into an object or backing array that another level or the base part shares.
func mirrorLODPart(base *scenemodel.Part, lod *scenemodel.PartLOD) scenemodel.Part {
	lp := scenemodel.Part{Mesh: lod.Mesh, VertexColors: slices.Clone(lod.VertexColors)}
	if s := lod.Skin; s != nil && s != base.Skin {
		lp.Skin = &scenemodel.PartSkin{Joints: slices.Clone(s.Joints), Weights: slices.Clone(s.Weights)}
	}
	return lp
}

// setMirroredLOD stores the mirrored lp back into lod, keeping a skin lod shares with its base part.
func setMirroredLOD(lod *scenemodel.PartLOD, lp *scenemodel.Part) {
	skin := lod.Skin
	if lp.Skin != nil {
		skin = lp.Skin
	}
	SetLODLevel(lod, lp.Mesh, lp.VertexColors, skin)
}

// setLODLevel stores a mirrored level's mesh, vertex colors and skin in lod and recounts its geometry as Build counts a level, so renderers that pick levels by size see the mirrored mesh.
func SetLODLevel(lod *scenemodel.PartLOD, m render3d.Mesh, colors []math3d.Vec4, skin *scenemodel.PartSkin) {
	lod.Mesh, lod.VertexColors, lod.Skin = m, colors, skin
	lod.Vertices = uint32(len(m.Positions))
	if len(m.Indices) > 0 {
		lod.Triangles = uint32(len(m.Indices) / 3)
	} else {
		lod.Triangles = uint32(len(m.Positions) / 3)
	}
}
