package sceneuvsets

import (
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Transform takes the coordinates of a UV set to those a map is read at.
type Transform struct {
	scale, offset [2]float64
	turned        bool
	m             [6]float64 // the rows of the whole transform, when turned
}

// TransformOf returns t in the form a sampler applies per texel.
func TransformOf(t render3d.UVTransform) Transform {
	t = t.Normalized()
	out := Transform{scale: [2]float64{float64(t.Scale[0]), float64(t.Scale[1])}, offset: [2]float64{float64(t.Offset[0]), float64(t.Offset[1])}}
	if out.turned = t.Rotation != 0 || t.Center != (math3d.Vec2{}); out.turned {
		for i, v := range t.Affine2x3() {
			out.m[i] = float64(v)
		}
	}
	return out
}

// Apply returns where the map is read for the coordinates (u, v) of its set.
func (t *Transform) Apply(u, v float64) (float64, float64) {
	if t.turned {
		return t.m[0]*u + t.m[1]*v + t.m[2], t.m[3]*u + t.m[4]*v + t.m[5]
	}
	return u*t.scale[0] + t.offset[0], v*t.scale[1] + t.offset[1]
}

// Mirrors reports which axes a negative scale mirrors, which turns the tangents a normal map is read in.
func (t *Transform) Mirrors() (u, v bool) { return t.scale[0] < 0, t.scale[1] < 0 }

// Raw returns the coordinates of mesh in the set m's map s reads, before its transform, and that transform, for a sampler that wraps or interpolates before it transforms. A mesh without the second set is read at the first.
func Raw(mesh *render3d.Mesh, m *scenemodel.Material, s Map) ([]math3d.Vec2, render3d.UVTransform) {
	uv := Resolve(m, s)
	return apply(mesh, render3d.TextureUV{UVSet: uv.UVSet}), uv.Transform
}

// At returns the coordinates uv reads of mesh, as Of does for a map.
func At(mesh *render3d.Mesh, uv render3d.TextureUV) []math3d.Vec2 { return apply(mesh, uv) }

// SwapToFirst makes the first UV set of b's parts and detail levels the one their materials' leading map reads, without its transform, for a tool that samples every map through its transform into an image over the unit square. The maps on the other set come out of the materials and are returned. Every map then reads the first set through the transform Resolve gives.
func SwapToFirst(b *scenemodel.Built) []Left {
	var left []Left
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			if !readsSecond(p) {
				continue
			}
			for _, g := range partGroups(p) {
				second := false
				for i, m := range g.mats {
					if fixed(m.Material) {
						continue
					}
					lead, ok := leading(m.Material)
					if i == 0 {
						second = ok && lead.UVSet == 1 && len(g.geoms[0].mesh.UV2s) == len(g.geoms[0].mesh.Positions)
					}
					if len(g.geoms[0].mesh.UV2s) == len(g.geoms[0].mesh.Positions) {
						for s := range numMaps {
							if s.used(m.Material) && (Resolve(m.Material, s).UVSet == 1) != second {
								leave(m.Material, s)
								left = append(left, Left{d.Object, m.name, s})
							}
						}
					}
					firstSet(m.Material)
				}
				for _, ge := range g.geoms {
					if second && len(ge.mesh.UV2s) == len(ge.mesh.Positions) {
						// The second set stays, as a lightmap may read it.
						ge.mesh.UVs, ge.mesh.Tangents = slices.Clone(ge.mesh.UV2s), nil
					}
				}
			}
			syncLevel0(p)
		}
	}
	return unique(left)
}

// readsSecond reports whether a material of p reads a map at the second UV set.
func readsSecond(p *scenemodel.Part) bool {
	return slices.ContainsFunc(partSurfaces(p), func(m surface) bool { return !fixed(m.Material) && onSecond(m.Material) })
}

// onSecond reports whether m has a map on the second UV set.
func onSecond(m *scenemodel.Material) bool {
	for s := range numMaps {
		if s.used(m) && Resolve(m, s).UVSet == 1 {
			return true
		}
	}
	return shared(m).UVSet == 1
}

// OnFirst makes the maps m reads at the second UV set read the first through the transform they have, for a tool that draws m on a mesh of its own with one set.
func OnFirst(m *scenemodel.Material) {
	if onSecond(m) {
		firstSet(m)
	}
}

// firstSet makes every map of m read the first UV set through the transform it has.
func firstSet(m *scenemodel.Material) {
	all := shared(m).Transform
	var uvs render3d.MaterialSlotUVs
	for s := range numMaps {
		if s.used(m) {
			*s.slot(&uvs) = render3d.TextureUV{Transform: Resolve(m, s).Transform}
		}
	}
	Clear(m)
	m.SlotUVs, m.UVTransform = uvs, all
}
