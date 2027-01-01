package authormeshchair

import (
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshrepair"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// sliverMinNormalLen is the length under which a blended normal has no direction to scale to 1.
const sliverMinNormalLen = 1e-6

// SliverSpace is where a part's vertices stand in the scene, whose metres a weld distance and a triangle's area are measured in.
type SliverSpace struct {
	// World places a vertex; nil is a mesh already in metres.
	World *math3d.Mat4
	// Edges counts, over the whole model, the triangles at each edge between two places, so a surface split into parts by material counts as closed where the parts meet; nil is a mesh of its own.
	Edges map[[2]scenecore3.QuantVert]int32
}

func (s SliverSpace) at(p math3d.Vec3) math3d.Vec3 {
	if s.World == nil {
		return p
	}
	return s.World.TransformPoint(p)
}

// Scale is how many metres a unit of the mesh is.
func (s SliverSpace) Scale() float64 {
	if s.World == nil {
		return 1
	}
	if k := math.Cbrt(math.Abs(float64(s.World.Det()))); k > 0 && !math.IsInf(k, 0) && math.Abs(k-1) > 1e-6 {
		return k
	}
	return 1
}

func placesEdge(a, b scenecore3.QuantVert) [2]scenecore3.QuantVert {
	if a.X > b.X || a.X == b.X && (a.Y > b.Y || a.Y == b.Y && a.Z > b.Z) {
		a, b = b, a
	}
	return [2]scenecore3.QuantVert{a, b}
}

// ModelEdges counts the triangles at each edge of b, its vertices, in the spaces ModelSpaces gives, welded by place as kiln check welds them.
func ModelEdges(b *scenemodel.Built, spaces func(d *scenemodel.Drawable) SliverSpace) map[[2]scenecore3.QuantVert]int32 {
	edges := map[[2]scenecore3.QuantVert]int32{}
	for _, d := range b.Drawables {
		if d == nil {
			continue
		}
		s := spaces(d)
		for pi := range d.Parts {
			addEdges(edges, &d.Parts[pi].Mesh, s)
		}
	}
	return edges
}

// addEdges adds the triangles of m, which stands in space, to edges.
func addEdges(edges map[[2]scenecore3.QuantVert]int32, m *render3d.Mesh, s SliverSpace) {
	q := make([]scenecore3.QuantVert, len(m.Positions))
	for i, p := range m.Positions {
		q[i] = scenecore5.QuantizeWorld(s.at(p))
	}
	tri := func(i0, i1, i2 int) {
		if n := len(q); i0 >= n || i1 >= n || i2 >= n || q[i0] == q[i1] || q[i1] == q[i2] || q[i2] == q[i0] {
			return
		}
		edges[placesEdge(q[i0], q[i1])]++
		edges[placesEdge(q[i1], q[i2])]++
		edges[placesEdge(q[i2], q[i0])]++
	}
	if len(m.Indices) >= 3 {
		for t := 0; t+2 < len(m.Indices); t += 3 {
			tri(int(m.Indices[t]), int(m.Indices[t+1]), int(m.Indices[t+2]))
		}
		return
	}
	for t := 0; t+2 < len(m.Positions); t += 3 {
		tri(t, t+1, t+2)
	}
}

// ModelSpaces returns the space, without the model's edges, of the parts of each of b's drawables. Where the node's rest scale is not the size the parts are drawn at they stay in the mesh's own units, or an object would lose triangles it shows: a skin or instances place them, the node flattens them, or an animation makes them larger, as one that pops up from scale 0.
func ModelSpaces(b *scenemodel.Built) func(d *scenemodel.Drawable) SliverSpace {
	grows := map[*scene3d.Node]bool{}
	for _, m := range b.Models {
		if m == nil || m.Doc == nil {
			continue
		}
		for ai := range m.Doc.Animations {
			for _, ch := range m.Doc.Animations[ai].Channels {
				if ch.Path != gltf.PathScale || ch.TargetNode < 0 || ch.TargetNode >= len(m.Nodes) || m.Nodes[ch.TargetNode] == nil {
					continue
				}
				n := m.Nodes[ch.TargetNode]
				rest := [3]float32{n.Local.Scale.X, n.Local.Scale.Y, n.Local.Scale.Z}
				for i, v := range ch.Values {
					if math.Abs(float64(v)) > 1.01*math.Abs(float64(rest[i%3])) {
						grows[n] = true
						break
					}
				}
			}
		}
	}
	return func(d *scenemodel.Drawable) SliverSpace {
		if d.Node == nil || d.Skin != nil || d.Instances != nil {
			return SliverSpace{}
		}
		for n := d.Node; n != nil; n = n.Parent() {
			if s := n.Local.Scale; grows[n] || s.X == 0 || s.Y == 0 || s.Z == 0 {
				return SliverSpace{}
			}
		}
		w := d.Node.WorldMatrix()
		return SliverSpace{World: &w}
	}
}

// WeldMesh is one mesh of those WeldPlaces welds together, with which of its vertices may become one.
type WeldMesh struct {
	Mesh  *render3d.Mesh
	Match func(a, b int) bool
}

// WeldPlaces brings places of the meshes, which share one space, together that lie within dist metres of each other and have vertices that match: the later place moves onto the earlier one with every vertex there, those too that a hard edge, a UV seam or another material keeps apart, since moving only some would tear the surface open along the seam. Where a dist within kiln check's grid would open or pinch a closed surface, as where a narrow triangle has a corner that near another's, nothing moves.
func WeldPlaces(meshes []WeldMesh, dist float64, space SliverSpace) {
	fine := dist <= DefaultSeamWeldEpsilon
	dist /= space.Scale()
	type vertex struct{ mesh, v int }
	ids := map[math3d.Vec3]int{}
	var pos []math3d.Vec3
	var at [][]vertex
	for mi := range meshes {
		for v, p := range meshes[mi].Mesh.Positions {
			id, ok := ids[p]
			if !ok {
				id = len(pos)
				ids[p] = id
				pos, at = append(pos, p), append(at, nil)
			}
			at[id] = append(at[id], vertex{mi, v})
		}
	}
	cell := func(p math3d.Vec3) [3]int64 {
		return [3]int64{int64(math.Floor(float64(p.X) / dist)), int64(math.Floor(float64(p.Y) / dist)), int64(math.Floor(float64(p.Z) / dist))}
	}
	matches := func(p, q int) bool {
		for _, a := range at[q] {
			for _, b := range at[p] {
				if a.mesh == b.mesh && meshes[a.mesh].Match(a.v, b.v) {
					return true
				}
			}
		}
		return false
	}
	kept := make(map[[3]int64][]int, len(pos))
	moved := make([]bool, len(meshes))
	before := make([][]math3d.Vec3, len(meshes))
	for id, p := range pos {
		c := cell(p)
		to := -1
		for dx := int64(-1); dx <= 1; dx++ {
			for dy := int64(-1); dy <= 1; dy++ {
				for dz := int64(-1); dz <= 1; dz++ {
					for _, q := range kept[[3]int64{c[0] + dx, c[1] + dy, c[2] + dz}] {
						if (to < 0 || q < to) && Vec3DistSq64(pos[q], p) <= dist*dist && matches(id, q) {
							to = q
						}
					}
				}
			}
		}
		if to < 0 {
			kept[c] = append(kept[c], id)
			continue
		}
		for _, a := range at[id] {
			m := meshes[a.mesh].Mesh
			if !moved[a.mesh] {
				// The positions may be another object's too.
				before[a.mesh] = m.Positions
				m.Positions = slices.Clone(m.Positions)
				moved[a.mesh] = true
			}
			m.Positions[a.v] = pos[to]
		}
	}
	if !fine || !slices.Contains(moved, true) {
		return
	}
	_, joined := edgeFaults(meshes, space)
	if joined == 0 {
		return
	}
	after := make([][]math3d.Vec3, len(meshes))
	for i := range meshes {
		after[i] = meshes[i].Mesh.Positions
		if moved[i] {
			meshes[i].Mesh.Positions = before[i]
		}
	}
	if open, apart := edgeFaults(meshes, space); open > 0 || joined <= apart {
		for i := range meshes {
			meshes[i].Mesh.Positions = after[i]
		}
	}
}

// edgeFaults counts the edges of the meshes together that an odd number of triangles meets at, which a closed surface has none of, and those that any number but two does, their vertices welded by place as kiln check welds them.
func edgeFaults(meshes []WeldMesh, space SliverSpace) (open, faults int) {
	edges := map[[2]scenecore3.QuantVert]int32{}
	for i := range meshes {
		addEdges(edges, meshes[i].Mesh, space)
	}
	for _, n := range edges {
		if n%2 != 0 {
			open++
		}
		if n != 2 {
			faults++
		}
	}
	return open, faults
}

// DissolveSlivers takes out the triangles of m under minArea in square metres, or with corners at one place, without opening the surface (meshrepair.Slivers), and returns how many went and how many had to stay. Corners at one place count as joined whatever their normals and UVs, as kiln check counts them, unless weld, the distance in metres the caller welds at, is finer.
func DissolveSlivers(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, minArea, weld float64, space SliverSpace) (removed, kept int) {
	// A weld distance finer than kiln check's grid, or none, keeps places that close apart.
	place := func(p math3d.Vec3) scenecore3.QuantVert { return scenecore5.QuantizeWorld(p) }
	fine := weld < DefaultSeamWeldEpsilon
	if fine {
		place = func(p math3d.Vec3) scenecore3.QuantVert {
			return scenecore3.QuantVert{X: int64(math.Float32bits(p.X + 0)), Y: int64(math.Float32bits(p.Y + 0)), Z: int64(math.Float32bits(p.Z + 0))}
		}
	}
	n := len(m.Positions)
	world := make([]math3d.Vec3, n)
	ids := make(map[scenecore3.QuantVert]int32, n)
	class := make([]int32, n)
	var rep []uint32
	s := meshrepair.Slivers{MinArea: minArea}
	for i, p := range m.Positions {
		world[i] = space.at(p)
		k := place(world[i])
		id, ok := ids[k]
		if !ok {
			id = int32(len(rep))
			ids[k] = id
			rep = append(rep, uint32(i))
			s.Pos = append(s.Pos, [3]float64{float64(world[i].X), float64(world[i].Y), float64(world[i].Z)})
		}
		class[i] = id
	}
	thin := false
	var from []int // the triangle of m each of s.Tris is
	for t := 0; t+2 < len(m.Indices); t += 3 {
		a, b, c := m.Indices[t], m.Indices[t+1], m.Indices[t+2]
		if int(a) >= n || int(b) >= n || int(c) >= n {
			removed++
			continue
		}
		area := TriArea64(world[a], world[b], world[c])
		if math.IsNaN(area) || math.IsInf(area, 0) {
			removed++
			continue
		}
		p := [3]int32{class[a], class[b], class[c]}
		thin = thin || area < minArea || p[0] == p[1] || p[1] == p[2] || p[2] == p[0]
		s.Tris = append(s.Tris, p)
		s.Verts = append(s.Verts, [3]int32{int32(a), int32(b), int32(c)})
		from = append(from, t/3)
	}
	if !thin {
		if removed > 0 {
			setTriangles(m, s.Verts, from)
		}
		return removed, 0
	}
	// The buffers may be another object's too, so what changes is a copy.
	cloneVertices(m, att)
	if space.Edges != nil && !fine {
		// Only the edges of the whole model tell where this part's surface goes on in another.
		s.Border = func(a, b int32) bool {
			at := func(p int32) scenecore3.QuantVert { return scenecore5.QuantizeWorld(world[rep[p]]) }
			return space.Edges[placesEdge(at(a), at(b))] == 2
		}
	}
	s.Split = func(a, b int32, f float64, p int32) int32 {
		return splitVertex(m, att, int(a), int(b), float32(f), m.Positions[rep[p]])
	}
	// Points that take in a corner or lose a triangle between two of their vertices are drawn together, so no crack is left where the triangle was.
	joined := make([]bool, len(rep))
	for t, p := range s.Tris {
		for k := range 3 {
			if v := s.Verts[t]; p[k] == p[(k+1)%3] && v[k] != v[(k+1)%3] {
				joined[p[k]] = true
			}
		}
	}
	r := s.Dissolve()
	for p, to := range r.Merged {
		if int32(p) != to {
			joined[to] = true
		}
	}
	for t, p := range r.Tris {
		for k := range 3 {
			if v := int(r.Verts[t][k]); joined[p[k]] && v != int(rep[p[k]]) {
				moveVertex(m, att, v, int(rep[p[k]]))
			}
		}
	}
	picked := make([]int, len(r.Verts))
	for i, t := range r.Src {
		picked[i] = from[t]
	}
	setTriangles(m, r.Verts, picked)
	return removed + r.Removed, r.Kept
}

// cloneVertices gives m and att buffers of their own.
func cloneVertices(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments) {
	m.Positions, m.Normals, m.Tangents = slices.Clone(m.Positions), slices.Clone(m.Normals), slices.Clone(m.Tangents)
	m.UVs, m.UV2s, m.Colors, m.LinearColors = slices.Clone(m.UVs), slices.Clone(m.UV2s), slices.Clone(m.Colors), slices.Clone(m.LinearColors)
	m.ExtraUVs, m.ExtraColors = slices.Clone(m.ExtraUVs), slices.Clone(m.ExtraColors)
	for i := range m.ExtraUVs {
		m.ExtraUVs[i] = slices.Clone(m.ExtraUVs[i])
	}
	for i := range m.ExtraColors {
		m.ExtraColors[i] = slices.Clone(m.ExtraColors[i])
	}
	if att == nil {
		return
	}
	att.VertexColors = slices.Clone(att.VertexColors)
	if att.Skin != nil {
		skin := *att.Skin
		skin.Joints, skin.Weights = slices.Clone(skin.Joints), slices.Clone(skin.Weights)
		att.Skin = &skin
	}
	att.MorphTargets = slices.Clone(att.MorphTargets)
	for i := range att.MorphTargets {
		t := &att.MorphTargets[i]
		t.Positions, t.Normals, t.Tangents = slices.Clone(t.Positions), slices.Clone(t.Normals), slices.Clone(t.Tangents)
		t.TexCoords, t.Colors = slices.Clone(t.TexCoords), slices.Clone(t.Colors)
		for k := range t.TexCoords {
			t.TexCoords[k] = slices.Clone(t.TexCoords[k])
		}
		for k := range t.Colors {
			t.Colors[k] = slices.Clone(t.Colors[k])
		}
	}
}

// setTriangles gives m the triangles tris, each lying on that of its own triangles from says.
func setTriangles(m *render3d.Mesh, tris [][3]int32, from []int) {
	m.Faces = meshfaces.Pick(m.Faces, len(m.Indices)/3, from)
	m.Indices = make([]uint32, 0, 3*len(tris))
	for _, v := range tris {
		m.Indices = append(m.Indices, uint32(v[0]), uint32(v[1]), uint32(v[2]))
	}
}

// moveVertex puts vertex v where vertex to is, at rest, skinned and morphed, and leaves its own normal, UVs and colour.
func moveVertex(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, v, to int) {
	n := len(m.Positions)
	m.Positions[v] = m.Positions[to]
	if att == nil {
		return
	}
	if att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n {
		att.Skin.Joints[v], att.Skin.Weights[v] = att.Skin.Joints[to], att.Skin.Weights[to]
	}
	for mi := range att.MorphTargets {
		if t := &att.MorphTargets[mi]; len(t.Positions) == n {
			t.Positions[v] = t.Positions[to]
		}
	}
}

// splitVertex appends a vertex at position at, a share f of the way from vertex a to vertex b, with everything but its position, and the skin of the nearer of the two, blended between theirs.
func splitVertex(m *render3d.Mesh, att *scenemesh.VertexFetchAttachments, a, b int, f float32, at math3d.Vec3) int32 {
	n := len(m.Positions)
	near := a
	if f > 0.5 {
		near = b
	}
	l2 := func(v []math3d.Vec2) []math3d.Vec2 {
		if len(v) != n {
			return v
		}
		return append(v, math3d.Vec2{X: v[a].X + (v[b].X-v[a].X)*f, Y: v[a].Y + (v[b].Y-v[a].Y)*f})
	}
	l3 := func(v []math3d.Vec3, unit bool) []math3d.Vec3 {
		if len(v) != n {
			return v
		}
		p := v[a].Add(v[b].Sub(v[a]).Scale(f))
		if l := p.Len(); unit && l > sliverMinNormalLen {
			p = p.Scale(1 / l)
		}
		return append(v, p)
	}
	l4 := func(v []math3d.Vec4) []math3d.Vec4 {
		if len(v) != n {
			return v
		}
		p, q := v[a], v[b]
		return append(v, math3d.Vec4{X: p.X + (q.X-p.X)*f, Y: p.Y + (q.Y-p.Y)*f, Z: p.Z + (q.Z-p.Z)*f, W: p.W + (q.W-p.W)*f})
	}
	m.Normals = l3(m.Normals, true)
	m.UVs, m.UV2s = l2(m.UVs), l2(m.UV2s)
	for i := range m.ExtraUVs {
		m.ExtraUVs[i] = l2(m.ExtraUVs[i])
	}
	for i := range m.ExtraColors {
		m.ExtraColors[i] = l4(m.ExtraColors[i])
	}
	if len(m.Colors) == n {
		m.Colors = append(m.Colors, m.Colors[near])
	}
	m.LinearColors = l4(m.LinearColors)
	if len(m.Tangents) == n {
		// A blend across mirrored UVs has no handedness, so the tangent is the nearer one.
		m.Tangents = append(m.Tangents, m.Tangents[near])
	}
	if att != nil {
		att.VertexColors = l4(att.VertexColors)
		if att.Skin != nil && len(att.Skin.Joints) == n && len(att.Skin.Weights) == n {
			att.Skin.Joints = append(att.Skin.Joints, att.Skin.Joints[near])
			att.Skin.Weights = append(att.Skin.Weights, att.Skin.Weights[near])
		}
		for mi := range att.MorphTargets {
			t := &att.MorphTargets[mi]
			t.Positions, t.Normals, t.Tangents = l3(t.Positions, false), l3(t.Normals, false), l3(t.Tangents, false)
			for i := range t.TexCoords {
				t.TexCoords[i] = l2(t.TexCoords[i])
			}
			for i := range t.Colors {
				t.Colors[i] = l4(t.Colors[i])
			}
		}
	}
	m.Positions = append(m.Positions, at)
	return int32(n)
}
