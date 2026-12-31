package scenesurface

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// splitPlanks gives the pieces of wood too broad to be one board the surface planks, and returns surface for the parts b then has. A part of which only some pieces are that broad becomes two, and where a material ends up on both its planks get one of their own, named after it. A part that bends stays whole, and is planks where any piece is broad.
func splitPlanks(b *scenemodel.Built, surface map[*scenemodel.Part]Surface, name func(*scenemodel.Part) string) map[*scenemodel.Part]Surface {
	out := map[*scenemodel.Part]Surface{}
	var mesh, material uint32
	narrow := map[uint32]bool{}
	var boarded []*scenemodel.Part
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for i := range d.Parts {
			mesh, material = max(mesh, d.Parts[i].MeshID+1), max(material, d.Parts[i].MaterialID+1)
		}
	}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		was := make([]Surface, len(d.Parts))
		for i := range d.Parts {
			was[i] = surface[&d.Parts[i]]
		}
		for i := range was {
			p := &d.Parts[i]
			if was[i] != Wood || len(p.Mesh.Positions) == 0 {
				continue
			}
			world := math3d.Mat4Identity()
			if d.Node != nil {
				world = d.Node.WorldMatrix()
			}
			pos, tri, n := corners(p.Mesh, world)
			shells := layOut(pos, tri, n, 0)
			var wide, rest []int
			for t, s := range tri {
				if shells[s].broad() {
					wide = append(wide, t)
				} else {
					rest = append(rest, t)
				}
			}
			switch {
			case len(wide) == 0:
			case len(rest) == 0 || scenecore2.PartSkinned(d, p) || len(d.MorphTargets(i)) > 0 || len(p.LODs) > 0:
				was[i] = planks
			default:
				w, _ := scenescatter.ExtractSubMeshRemap(*p, wide)
				r, _ := scenescatter.ExtractSubMeshRemap(*p, rest)
				w.MeshID, r.MeshID = mesh, mesh+1
				mesh += 2
				d.Parts[i] = r
				d.Parts, was = append(d.Parts, w), append(was, planks)
			}
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			out[p] = was[i]
			switch was[i] {
			case Wood:
				narrow[p.MaterialID] = true
			case planks:
				boarded = append(boarded, p)
			}
		}
	}
	own := map[uint32]uint32{}
	for _, p := range boarded {
		if !narrow[p.MaterialID] {
			continue
		}
		id, ok := own[p.MaterialID]
		if !ok {
			id = material
			own[p.MaterialID] = id
			material++
		}
		p.Material.Name, p.MaterialID = name(p)+"_planks", id
	}
	return out
}
