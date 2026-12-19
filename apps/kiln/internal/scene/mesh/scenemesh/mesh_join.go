package scenemesh

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/core"
)

// joinedTargets shares budget, a triangle count for the whole of b's visible geometry, among its visible drawables in proportion to the triangles each has, the remainder going to the largest, so the targets sum to budget.
func JoinedTargets(b *scenemodel.Built, budget int) map[*scenemodel.Drawable]int {
	tris := map[*scenemodel.Drawable]int{}
	var order []*scenemodel.Drawable
	total := 0
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) {
			continue
		}
		n := 0
		for pi := range d.Parts {
			n += len(d.Parts[pi].Mesh.Indices) / 3
		}
		if n == 0 {
			continue
		}
		tris[d] = n
		order = append(order, d)
		total += n
	}
	out := make(map[*scenemodel.Drawable]int, len(order))
	if total == 0 {
		return out
	}
	given := 0
	var largest *scenemodel.Drawable
	for _, d := range order {
		out[d] = int(int64(budget) * int64(tris[d]) / int64(total))
		given += out[d]
		if largest == nil || tris[d] > tris[largest] {
			largest = d
		}
	}
	out[largest] += budget - given
	return out
}

// joinable reports whether d's parts can be decimated as one mesh: more than one part, all skinned or all not, with indices and the same vertex attributes but for vertex colours, which decimateJoined gives the parts without them as white, and none using Mesh.Colors, which carries each vertex's part through the decimation.
func Joinable(d *scenemodel.Drawable) bool {
	if len(d.Parts) < 2 || len(d.Parts) > 255 {
		return false
	}
	attrs := func(p *scenemodel.Part) [6]bool {
		m := &p.Mesh
		return [6]bool{len(m.Normals) > 0, len(m.UVs) > 0, len(m.UV2s) > 0, len(m.Tangents) > 0, len(m.LinearColors) > 0, scenecore2.PartSkinned(d, p)}
	}
	want := attrs(&d.Parts[0])
	for pi := range d.Parts {
		p := &d.Parts[pi]
		if len(p.Mesh.Indices) == 0 || len(p.Mesh.Colors) > 0 || !scenecore2.SkinLengthsMatch(p) || (len(p.VertexColors) > 0 && len(p.VertexColors) != len(p.Mesh.Positions)) || attrs(p) != want {
			return false
		}
	}
	return true
}

// decimateJoined QEM-decimates d's parts as one mesh, so the decimation spends its budget across them as across one surface, and splits the result back into the parts: each vertex carries its part as a Mesh.Colors tag, which makes the border between two parts an attribute seam the decimator keeps, both sides moving together, so the parts still meet without gaps. When some parts have vertex colours, such as the outline width masks -toon gives the face and hair, the others decimate as white and come back without colours. A part the decimation would leave with no triangles keeps the geometry it had.
func DecimateJoined(d *scenemodel.Drawable, sopts render3d.SimplifyOptions, mm *MeshMutator, label string) error {
	skinned := scenecore2.PartSkinned(d, &d.Parts[0])
	var in render3d.Mesh
	var vc []math3d.Vec4
	var skin *scenemodel.PartSkin
	if skinned {
		skin = &scenemodel.PartSkin{}
	}
	colored := false
	for pi := range d.Parts {
		colored = colored || len(d.Parts[pi].VertexColors) > 0
	}
	for pi := range d.Parts {
		p := &d.Parts[pi]
		m := &p.Mesh
		base := uint32(len(in.Positions))
		in.Positions = append(in.Positions, m.Positions...)
		in.Normals = append(in.Normals, m.Normals...)
		in.UVs = append(in.UVs, m.UVs...)
		in.UV2s = append(in.UV2s, m.UV2s...)
		in.Tangents = append(in.Tangents, m.Tangents...)
		in.LinearColors = append(in.LinearColors, m.LinearColors...)
		vc = append(vc, p.VertexColors...)
		if colored && len(p.VertexColors) == 0 {
			for range m.Positions {
				vc = append(vc, math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1})
			}
		}
		tag := partTag(pi)
		for range m.Positions {
			in.Colors = append(in.Colors, tag)
		}
		for _, i := range m.Indices {
			in.Indices = append(in.Indices, base+i)
		}
		if skinned {
			skin.Joints = append(skin.Joints, p.Skin.Joints...)
			skin.Weights = append(skin.Weights, p.Skin.Weights...)
		}
	}
	var (
		res    render3d.Mesh
		resVC  []math3d.Vec4
		resSk  *scenemodel.PartSkin
		simErr error
	)
	if skinned {
		res, resVC, resSk, simErr = SimplifySkinnedPart(in, skin, len(d.Skin.Joints), sopts, vc)
	} else {
		var ex VertexExtras
		res, ex, simErr = SimplifyWithExtras(in, sopts, VertexExtras{Colors: vc})
		resVC = ex.Colors
	}
	if simErr != nil {
		return simErr
	}
	triPart := make([]int, len(res.Indices)/3)
	for t := range triPart {
		triPart[t] = tagPart(res.Colors[res.Indices[3*t]])
	}
	joined := scenemodel.Part{Mesh: res, VertexColors: resVC, Skin: resSk}
	for pi := range d.Parts {
		sub, ok := scenefbx.ToonSubPart(&joined, triPart, pi, nil, false, nil)
		if !ok {
			continue
		}
		sub.Mesh.Colors = nil
		if len(d.Parts[pi].VertexColors) == 0 {
			sub.VertexColors = nil
		}
		if err := mm.Set(d, pi, sub.Mesh, sub.VertexColors, sub.Skin, label); err != nil {
			return err
		}
	}
	return nil
}

// partTag is the Mesh.Colors value decimateJoined marks part pi's vertices with, and tagPart reads it back.
func partTag(pi int) core.Color { return core.Color(uint32(pi+1)<<24 | 0xFF) }

func tagPart(c core.Color) int { return int(uint32(c)>>24) - 1 }
