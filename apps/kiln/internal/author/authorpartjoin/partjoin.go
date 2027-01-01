// Package authorpartjoin joins the parts of an object, one for each of its materials, into one mesh, so that a mesh edit sees the edges where two materials meet as the inner edges they are and not as open borders.
package authorpartjoin

import (
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshchair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorseamrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// Layout is which attributes a part's mesh has.
type Layout struct{ Normals, UVs, UV2s, Colors, LinearColors, Tangents, VertexColors, Skin bool }

// Joined is some parts of a drawable as one mesh.
type Joined struct {
	// Mesh is the joined mesh. Its Parts say which of Of each vertex belongs to, and are nil when there is only one.
	Mesh authormeshchair.SeamMesh
	// Of is the index in the drawable of each part joined, and Starts each one's first vertex as joined, nil when there is only one.
	Of     []int
	Starts []int
	// Tags is each triangle's index in Of, for an edit that does not keep Mesh.Parts; nil takes the part of the triangle's vertices.
	Tags []int32
	// Layouts is what each part had before it took zero values of the attributes the others have, which Write drops again.
	Layouts []Layout
}

// Groups splits the parts pis of d into those that make up one surface, each group and the groups themselves in the order of pis: two parts do when an open edge of one runs along an open edge of the other. Parts that only touch, such as a closed box standing on another, stay apart.
func Groups(d *scenemodel.Drawable, pis []int) [][]int {
	if len(pis) < 2 {
		if len(pis) == 0 {
			return nil
		}
		return [][]int{pis}
	}
	var positions []math3d.Vec3
	starts := make([]int, len(pis))
	for i, pi := range pis {
		starts[i] = len(positions)
		positions = append(positions, d.Parts[pi].Mesh.Positions...)
	}
	posID := authormeshchair.BuildPositionIDs(positions)

	root := make([]int, len(pis))
	for i := range root {
		root[i] = i
	}
	find := func(i int) int {
		for root[i] != i {
			i = root[i]
		}
		return i
	}
	// side is an open edge of a part, up when the part's face runs it from the lower position.
	type side struct {
		part int
		up   bool
	}
	open := make(map[[2]uint32][]side)
	for i, pi := range pis {
		ids := posID[starts[i]:]
		m := &d.Parts[pi].Mesh
		tris := authorseamrepair.NewSeamMesh(render3d.Mesh{Positions: m.Positions, Indices: m.Indices}, nil, nil).Tris
		uses := make(map[[2]uint32]int, len(tris)*3/2)
		each := func(f func(a, b uint32)) {
			for _, t := range tris {
				for k := range 3 {
					if a, b := ids[t[k]], ids[t[(k+1)%3]]; a != b {
						f(a, b)
					}
				}
			}
		}
		each(func(a, b uint32) { uses[authormeshchair.U32EdgeKey(a, b)]++ })
		each(func(a, b uint32) {
			key := authormeshchair.U32EdgeKey(a, b)
			if uses[key] != 1 {
				return
			}
			for _, s := range open[key] {
				if s.up != (a < b) {
					// The lower index leads, so a group is known by its first part.
					x, y := find(s.part), find(i)
					root[max(x, y)] = min(x, y)
				}
			}
			open[key] = append(open[key], side{part: i, up: a < b})
		})
	}

	at := make(map[int]int, len(pis))
	var groups [][]int
	for i, pi := range pis {
		r := find(i)
		g, ok := at[r]
		if !ok {
			g = len(groups)
			at[r] = g
			groups = append(groups, nil)
		}
		groups[g] = append(groups[g], pi)
	}
	return groups
}

// Join joins the parts pis of d, giving those without an attribute another has zero values of it.
func Join(d *scenemodel.Drawable, pis []int) *Joined {
	j := &Joined{Of: pis, Layouts: make([]Layout, len(pis))}
	parts := make([]authormeshchair.SeamMesh, len(pis))
	var union Layout
	for i, pi := range pis {
		p := &d.Parts[pi]
		parts[i] = authorseamrepair.NewSeamMesh(p.Mesh, p.VertexColors, p.Skin)
		ps := &parts[i]
		n := len(ps.Positions)
		l := Layout{len(ps.Normals) == n, len(ps.Uvs) == n, len(ps.Uv2s) == n, len(ps.Colors) == n, len(ps.LinearColors) == n, len(ps.Tangents) == n, len(ps.VertexColors) == n, ps.Skin != nil}
		j.Layouts[i] = l
		union = Layout{union.Normals || l.Normals, union.UVs || l.UVs, union.UV2s || l.UV2s, union.Colors || l.Colors, union.LinearColors || l.LinearColors, union.Tangents || l.Tangents, union.VertexColors || l.VertexColors, union.Skin || l.Skin}
	}
	if len(pis) == 1 {
		j.Mesh = parts[0]
		return j
	}
	sm := &j.Mesh
	if union.Skin {
		sm.Skin = &scenemodel.PartSkin{}
	}
	j.Starts = make([]int, len(pis))
	for i := range pis {
		ps := &parts[i]
		n := len(ps.Positions)
		l := j.Layouts[i]
		start := len(sm.Positions)
		j.Starts[i] = start
		sm.Positions = append(sm.Positions, ps.Positions...)
		sm.Normals = appendOrZero(sm.Normals, ps.Normals, union.Normals, l.Normals, n)
		sm.Uvs = appendOrZero(sm.Uvs, ps.Uvs, union.UVs, l.UVs, n)
		sm.Uv2s = appendOrZero(sm.Uv2s, ps.Uv2s, union.UV2s, l.UV2s, n)
		sm.Colors = appendOrZero(sm.Colors, ps.Colors, union.Colors, l.Colors, n)
		sm.LinearColors = appendOrZero(sm.LinearColors, ps.LinearColors, union.LinearColors, l.LinearColors, n)
		sm.Tangents = appendOrZero(sm.Tangents, ps.Tangents, union.Tangents, l.Tangents, n)
		sm.VertexColors = appendOrZero(sm.VertexColors, ps.VertexColors, union.VertexColors, l.VertexColors, n)
		if union.Skin {
			var js [][4]uint16
			var ws []math3d.Vec4
			if l.Skin {
				js, ws = ps.Skin.Joints, ps.Skin.Weights
			}
			sm.Skin.Joints = appendOrZero(sm.Skin.Joints, js, true, l.Skin, n)
			sm.Skin.Weights = appendOrZero(sm.Skin.Weights, ws, true, l.Skin, n)
		}
		for range n {
			sm.Parts = append(sm.Parts, int32(i))
		}
		for _, t := range ps.Tris {
			sm.Tris = append(sm.Tris, [3]uint32{t[0] + uint32(start), t[1] + uint32(start), t[2] + uint32(start)})
		}
		sm.Faces = meshfaces.Append(sm.Faces, len(sm.Tris)-len(ps.Tris), ps.Faces, len(ps.Tris))
	}
	return j
}

// TriangleParts is each triangle's index in Of.
func (j *Joined) TriangleParts() []int32 {
	if j.Tags != nil {
		return j.Tags
	}
	tags := make([]int32, len(j.Mesh.Tris))
	if j.Mesh.Parts != nil {
		for i, t := range j.Mesh.Tris {
			tags[i] = j.Mesh.Parts[t[0]]
		}
	}
	return tags
}

// Write splits the mesh back into the parts of d it was joined from.
func (j *Joined) Write(d *scenemodel.Drawable) {
	for i := range j.Of {
		j.WritePart(d, i)
	}
}

// WritePart writes the triangles of part Of[i] back to d with only the vertices they use, and returns which vertices of Mesh those are; a part joined with no other, and not tagged, is written as it is and returns nil.
func (j *Joined) WritePart(d *scenemodel.Drawable, i int) []uint32 {
	sub, keep := j.Mesh, []uint32(nil)
	if len(j.Of) > 1 || j.Tags != nil {
		sub, keep = split(&j.Mesh, j.TriangleParts(), int32(i))
		drop(&sub, j.Layouts[i])
	}
	p := &d.Parts[j.Of[i]]
	p.Mesh, p.VertexColors, p.Skin = sub.ToMesh()
	return keep
}

// drop removes from sm, a part that had the attributes l, those it only got to join the others; normals and tangents the edit computed stay.
func drop(sm *authormeshchair.SeamMesh, l Layout) {
	if !l.Normals && !computed(sm.Normals) {
		sm.Normals = nil
	}
	if !l.Tangents && (!l.UVs || !computed(sm.Tangents)) {
		sm.Tangents = nil
	}
	if !l.UVs {
		sm.Uvs = nil
	}
	if !l.UV2s {
		sm.Uv2s = nil
	}
	if !l.Colors {
		sm.Colors = nil
	}
	if !l.LinearColors {
		sm.LinearColors = nil
	}
	if !l.VertexColors {
		sm.VertexColors = nil
	}
	if !l.Skin {
		sm.Skin = nil
	}
}

// computed says every one of v has a value.
func computed[T comparable](v []T) bool {
	var zero T
	for _, x := range v {
		if x == zero {
			return false
		}
	}
	return true
}

// appendOrZero appends src to dst when the joined mesh carries the attribute (want), or n zero values when this part lacks it.
func appendOrZero[T any](dst, src []T, want, has bool, n int) []T {
	if !want {
		return dst
	}
	if has {
		return append(dst, src...)
	}
	return append(dst, make([]T, n)...)
}

// split is the triangles of sm tagged tag with only the vertices they use, and which vertices of sm those are.
func split(sm *authormeshchair.SeamMesh, tags []int32, tag int32) (authormeshchair.SeamMesh, []uint32) {
	sub := *sm
	if sm.Skin != nil {
		sub.Skin = &scenemodel.PartSkin{Joints: sm.Skin.Joints, Weights: sm.Skin.Weights}
	}
	sub.Tris = nil
	var picked []int
	used := make([]bool, len(sm.Positions))
	for ti, t := range sm.Tris {
		if tags[ti] != tag {
			continue
		}
		sub.Tris = append(sub.Tris, t)
		picked = append(picked, ti)
		used[t[0]], used[t[1]], used[t[2]] = true, true, true
	}
	sub.Faces = meshfaces.Pick(sm.Faces, len(sm.Tris), picked)
	remap := make([]uint32, len(sm.Positions))
	keep := make([]uint32, 0, len(sm.Positions))
	for i, u := range used {
		if u {
			remap[i] = uint32(len(keep))
			keep = append(keep, uint32(i))
		}
	}
	sub.RemapVertices(keep)
	for i, t := range sub.Tris {
		sub.Tris[i] = [3]uint32{remap[t[0]], remap[t[1]], remap[t[2]]}
	}
	return sub, keep
}
