package scenesurface

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// suits are the surfaces of the shells of a material of s: a piece of wood too broad to be one board is planks, and one of brick, masonry or tiles no larger than one of them is that one. Of a stone that walls are built of, a piece with the shape of a wall is masonry.
func (o *Options) suits(s Surface, quarried bool, e float64, pos []vec, tri []int, shells []shell) []Surface {
	out := make([]Surface, len(shells))
	var walls []bool
	if s == Stone && quarried {
		walls = builtWalls(pos, tri, shells)
	}
	for i := range shells {
		switch out[i] = s; {
		case s == Wood && shells[i].broad():
			out[i] = planks
		case coursed(s) && !shells[i].walled(s, o.repeat(s, e)):
			out[i] = loose[s]
		case walls != nil && walls[i] && shells[i].walled(Masonry, o.repeat(Masonry, e)):
			out[i] = Masonry
		}
	}
	return out
}

// mixed reports whether the pieces of a material of s can need two surfaces, and built is the one of them that is made of many boards or stones.
func mixed(s Surface, quarried bool) (built Surface, ok bool) {
	switch {
	case s == Wood:
		return planks, true
	case s == Stone:
		return Masonry, quarried
	}
	return s, coursed(s)
}

// split gives each piece of wood, brick and masonry the surface that suits its size, and returns surface for the parts b then has. A part of which only some pieces are broad becomes two, and where a material ends up on both the broad ones get one of their own, named after it. A part that bends stays whole, and is drawn as broad where any piece is.
func split(b *scenemodel.Built, surface map[*scenemodel.Part]Surface, o *Options, e float64, pick *picker, name func(*scenemodel.Part) string) map[*scenemodel.Part]Surface {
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
			built, ok := mixed(was[i], pick.quarried(name(p)))
			if !ok || len(p.Mesh.Positions) == 0 {
				continue
			}
			small := loose[built]
			world := math3d.Mat4Identity()
			if d.Node != nil {
				world = d.Node.WorldMatrix()
			}
			pos, tri, n := corners(p.Mesh, world)
			shells := layOut(pos, tri, n, 0)
			suits := o.suits(was[i], pick.quarried(name(p)), e, pos, tri, shells)
			var wide, rest []int
			for t, s := range tri {
				if suits[s] == built {
					wide = append(wide, t)
				} else {
					rest = append(rest, t)
				}
			}
			switch {
			case len(wide) == 0:
				was[i] = small
			case len(rest) == 0 || scenecore2.PartSkinned(d, p) || len(d.MorphTargets(i)) > 0 || len(p.LODs) > 0:
				was[i] = built
			default:
				w, _ := scenescatter.ExtractSubMeshRemap(*p, wide)
				r, _ := scenescatter.ExtractSubMeshRemap(*p, rest)
				w.MeshID, r.MeshID = mesh, mesh+1
				mesh += 2
				d.Parts[i] = r
				was[i] = small
				d.Parts, was = append(d.Parts, w), append(was, built)
			}
		}
		for i := range d.Parts {
			p := &d.Parts[i]
			out[p] = was[i]
			switch was[i] {
			case Wood, Stone, Terracotta, Paint:
				narrow[p.MaterialID] = true
			case planks, Brick, Masonry, Tiles, Roof, Slate, Shingle:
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
		suffix := "_courses"
		if out[p] == planks {
			suffix = "_planks"
		}
		p.Material.Name, p.MaterialID = name(p)+suffix, id
	}
	return out
}

// coursesOf finds the courses of the parts of b that are laid level in some.
func coursesOf(b *scenemodel.Built, surface map[*scenemodel.Part]Surface, o *Options, e float64, pick *picker, name func(*scenemodel.Part) string) map[*scenemodel.Part][]bond {
	var parts []*scenemodel.Part
	var of []*laying
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil {
			continue
		}
		world := d.Node.WorldMatrix()
		for i := range d.Parts {
			p := &d.Parts[i]
			s := surface[p]
			if g := pick.turn(name(p), s); !level(s) || g != "" && g != Level {
				continue
			}
			pos, tri, n := corners(p.Mesh, world)
			parts = append(parts, p)
			of = append(of, &laying{pos: pos, tri: tri, shells: layOut(pos, tri, n, 0), s: s, repeat: o.repeat(s, e)})
		}
	}
	out := map[*scenemodel.Part][]bond{}
	for i, bs := range bonds(of) {
		out[parts[i]] = bs
	}
	return out
}
