package scenemesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// MeetingGroups lists the parts of d that are pieces of one surface, split by material, and can be decimated as that surface (Joinable), each group in part order. Parts that meet no other are in no group.
func MeetingGroups(d *scenemodel.Drawable) [][]int {
	if len(d.Parts) < 2 {
		return nil
	}
	parts := make([]BorderPart, len(d.Parts))
	for pi := range d.Parts {
		m := &d.Parts[pi].Mesh
		parts[pi] = BorderPart{Positions: m.Positions, Indices: m.Indices}
	}
	borders := MeetingParts(parts)
	if !borders.Any() {
		return nil
	}
	members := make([][]int, len(d.Parts))
	for pi, g := range borders.Group {
		members[g] = append(members[g], pi)
	}
	var out [][]int
	for _, g := range members {
		if len(g) > 1 && Joinable(partsOf(d, g)) {
			out = append(out, g)
		}
	}
	return out
}

// partsOf is d with copies of its parts of group alone.
func partsOf(d *scenemodel.Drawable, group []int) *scenemodel.Drawable {
	sub := *d
	sub.Parts = make([]scenemodel.Part, len(group))
	for i, pi := range group {
		sub.Parts[i] = d.Parts[pi]
	}
	return &sub
}

// DecimateMeeting decimates the parts of group, one of MeetingGroups(d), as the one surface they are (DecimateJoined), so their borders stay closed. With freeSeams it decimates across their UV seams and maps the result back into the charts each part had, as decimating one part does.
func DecimateMeeting(d *scenemodel.Drawable, group []int, sopts render3d.SimplifyOptions, freeSeams bool, mm *MeshMutator, label string) error {
	sub := partsOf(d, group)
	for i := range sub.Parts {
		m := &sub.Parts[i].Mesh
		freeSeams = freeSeams && len(m.UVs) == len(m.Positions) && len(m.UV2s) == 0
	}
	if freeSeams {
		for i := range sub.Parts {
			m := scenecore2.CloneMesh(sub.Parts[i].Mesh)
			m.UVs, m.Tangents = nil, nil
			sub.Parts[i].Mesh = m
		}
	}
	scratch := &MeshMutator{Next: 1}
	for pi := range d.Parts {
		scratch.Next = max(scratch.Next, d.Parts[pi].MeshID+1)
	}
	if err := DecimateJoined(sub, sopts, scratch, label); err != nil {
		return err
	}
	for i, pi := range group {
		p := &sub.Parts[i]
		if p.MeshID == d.Parts[pi].MeshID {
			continue
		}
		m, vc, skin := p.Mesh, p.VertexColors, p.Skin
		if freeSeams {
			n := len(m.Positions)
			var from []int
			m, from = ReprojectUVs(d.Parts[pi].Mesh, m)
			vc = ExpandVec4(vc, from, n)
			if skin != nil && len(skin.Joints) == n {
				skin = ExpandSkin(skin, from)
			}
		}
		if err := mm.Set(d, pi, m, vc, skin, label); err != nil {
			return err
		}
	}
	return nil
}
