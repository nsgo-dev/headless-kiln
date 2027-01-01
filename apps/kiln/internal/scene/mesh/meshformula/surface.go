package meshformula

import (
	"fmt"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore5"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/meshfaces"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

type vec3 = [3]float64

func toVec(p math3d.Vec3) vec3 { return vec3{float64(p.X), float64(p.Y), float64(p.Z)} }
func fromVec(p vec3) math3d.Vec3 {
	return math3d.Vec3{X: float32(p[0]), Y: float32(p[1]), Z: float32(p[2])}
}
func add(a, b vec3) vec3 { return vec3{a[0] + b[0], a[1] + b[1], a[2] + b[2]} }
func sub(a, b vec3) vec3 { return vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]} }
func scale(a vec3, s float64) vec3 {
	return vec3{a[0] * s, a[1] * s, a[2] * s}
}
func dot(a, b vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
func cross(a, b vec3) vec3 {
	return vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
func length(a vec3) float64 { return math.Sqrt(dot(a, a)) }

// unit returns a at length 1, or zero when a has none.
func unit(a vec3) vec3 {
	if l := length(a); l > 1e-20 {
		return scale(a, 1/l)
	}
	return vec3{}
}

// surface is one mesh of a drawable at one detail level while formulas run on it: its vertices, or the corners of its triangles, with what each came from.
type surface struct {
	d *scenemodel.Drawable
	// part is the index of the part in the drawable, level its detail level, extra the index of the level's extra part, -1 for the level's own mesh, and ordinal the index of the part in the model.
	part, level, extra, ordinal int
	mesh                        render3d.Mesh
	colors                      []math3d.Vec4
	skin                        *scenemodel.PartSkin
	morphs                      []scenemodel.MorphTarget
	// src is the vertex of the original mesh each vertex came from, one per corner of each triangle when corners is set.
	src     []int
	corners bool
	// tris are the vertices of the triangles, and group the smooth group of each vertex.
	tris  [][3]int
	group []int
	// faces are the corner counts of the quads and n-gons the triangles make, nil without any.
	faces []uint32
	// mats take each vertex to its rest place in the world, where pos and normal are.
	mats        []math3d.Mat4
	pos, normal []vec3
	// point is the index of the place each vertex is at among the places of the drawable's level, which vertices split by a seam, a hard edge or a material share.
	point []int
	// first is the index of the first vertex among those of the model's level.
	first, firstFace int
}

// takeVerts returns m with the vertices src names, in that order, and no triangles.
func takeVerts(m render3d.Mesh, src []int) render3d.Mesh {
	n := len(m.Positions)
	out := render3d.Mesh{Positions: take(m.Positions, src, n), Normals: take(m.Normals, src, n), UVs: take(m.UVs, src, n), Colors: take(m.Colors, src, n), LinearColors: take(m.LinearColors, src, n), Tangents: take(m.Tangents, src, n), UV2s: take(m.UV2s, src, n)}
	for _, s := range m.ExtraUVs {
		out.ExtraUVs = append(out.ExtraUVs, take(s, src, n))
	}
	for _, s := range m.ExtraColors {
		out.ExtraColors = append(out.ExtraColors, take(s, src, n))
	}
	for name, a := range m.Custom {
		if out.Custom == nil {
			out.Custom = map[string]render3d.VertexAttribute{}
		}
		data := make([]float32, 0, len(src)*a.Components)
		for _, s := range src {
			data = append(data, a.Data[s*a.Components:(s+1)*a.Components]...)
		}
		a.Data = data
		out.Custom[name] = a
	}
	return out
}

// take returns the entries of vs src names, or nil when vs does not have one per vertex.
func take[T any](vs []T, src []int, n int) []T {
	if len(vs) != n || n == 0 {
		return nil
	}
	out := make([]T, len(src))
	for i, s := range src {
		out[i] = vs[s]
	}
	return out
}

func takeMorphs(ts []scenemodel.MorphTarget, src []int, n int) []scenemodel.MorphTarget {
	if ts == nil {
		return nil
	}
	out := make([]scenemodel.MorphTarget, len(ts))
	for i, t := range ts {
		o := scenemodel.MorphTarget{Name: t.Name, Positions: take(t.Positions, src, n), Normals: take(t.Normals, src, n), Tangents: take(t.Tangents, src, n)}
		for _, s := range t.TexCoords {
			o.TexCoords = append(o.TexCoords, take(s, src, n))
		}
		for _, s := range t.Colors {
			o.Colors = append(o.Colors, take(s, src, n))
		}
		out[i] = o
	}
	return out
}

// triangles returns the vertices of m's triangles, indexed or not.
func triangles(m *render3d.Mesh) [][3]int {
	if len(m.Indices) >= 3 {
		out := make([][3]int, len(m.Indices)/3)
		for t := range out {
			out[t] = [3]int{int(m.Indices[3*t]), int(m.Indices[3*t+1]), int(m.Indices[3*t+2])}
		}
		return out
	}
	out := make([][3]int, len(m.Positions)/3)
	for t := range out {
		out[t] = [3]int{3 * t, 3*t + 1, 3*t + 2}
	}
	return out
}

// lod returns the detail level s is the mesh of, nil for the part itself.
func (s *surface) lod() *scenemodel.PartLOD {
	if s.level == 0 {
		return nil
	}
	lv := &s.d.Parts[s.part].LODs[s.level]
	if s.extra >= 0 {
		return &lv.Extra[s.extra]
	}
	return lv
}

// newSurface reads the mesh part pi of d draws at level, or its extra part there, split into triangle corners when corners says so.
func newSurface(d *scenemodel.Drawable, pi, level, extra int, corners bool, jms map[*scenemodel.Skin][]math3d.Mat4) (*surface, error) {
	s := &surface{d: d, part: pi, level: level, extra: extra, corners: corners}
	view := d.Parts[pi]
	at := &scenemodel.Drawable{Node: d.Node, Skin: d.Skin}
	switch lv := s.lod(); {
	case lv == nil:
		s.morphs = d.MorphTargets(pi)
	case extra >= 0:
		s.morphs = d.LODExtraMorphTargets(pi, level, extra)
	default:
		s.morphs = d.LODMorphTargets(pi, level)
	}
	if lv := s.lod(); lv != nil {
		view.Mesh, view.VertexColors, view.Skin = lv.Mesh, lv.VertexColors, lv.Skin
		if level < len(d.LODNodes) && d.LODNodes[level].Node != nil {
			at.Node = d.LODNodes[level].Node
		}
	}
	n := len(view.Mesh.Positions)
	s.tris = triangles(&view.Mesh)
	s.faces = meshfaces.Read(&view.Mesh).Counts()
	for t, tri := range s.tris {
		if max(tri[0], tri[1], tri[2]) >= n {
			return nil, fmt.Errorf("%s part %d: triangle %d names a vertex the part does not have", d.Object, pi, t)
		}
	}
	for _, t := range s.morphs {
		if len(t.Positions) != n {
			return nil, fmt.Errorf("%s part %d: morph target %q has %d vertices, the part %d", d.Object, pi, t.Name, len(t.Positions), n)
		}
	}
	group, _ := scenemesh.SmoothGroups(view.Mesh)
	mat := scenecore5.RestVertexMatrices(at, &view, jms)
	s.src = make([]int, n)
	for v := range s.src {
		s.src[v] = v
	}
	if corners {
		s.src = make([]int, 0, 3*len(s.tris))
		for t, tri := range s.tris {
			s.src = append(s.src, tri[0], tri[1], tri[2])
			s.tris[t] = [3]int{3 * t, 3*t + 1, 3*t + 2}
		}
	}
	s.mesh = takeVerts(view.Mesh, s.src)
	s.mesh.Groups = slices.Clone(view.Mesh.Groups)
	if cols, ok := scenemesh.ReadPartLinearColors(&view, &view.Mesh); ok {
		s.colors = take(cols, s.src, n)
	}
	if view.Skin != nil && scenecore2.SkinLengthsMatch(&view) {
		s.skin = &scenemodel.PartSkin{Joints: take(view.Skin.Joints, s.src, n), Weights: take(view.Skin.Weights, s.src, n)}
	}
	s.morphs = takeMorphs(s.morphs, s.src, n)
	s.group = take(group, s.src, n)
	s.mats = make([]math3d.Mat4, len(s.src))
	s.pos = make([]vec3, len(s.src))
	s.normal = make([]vec3, len(s.src))
	for v, from := range s.src {
		m := mat(from)
		s.mats[v] = m
		s.pos[v] = toVec(m.TransformPoint(s.mesh.Positions[v]))
	}
	if s.mesh.Normals == nil {
		s.mesh.Normals = make([]math3d.Vec3, len(s.src))
		geo := s.groupNormals(s.pos, s.group)
		for v := range s.src {
			s.normal[v] = geo[s.group[v]]
			s.mesh.Normals[v] = fromVec(s.toLocalNormal(v, s.normal[v]))
		}
		return s, nil
	}
	for v := range s.src {
		s.normal[v] = s.toWorldNormal(v, toVec(s.mesh.Normals[v]))
	}
	return s, nil
}

// toWorldNormal takes a normal of vertex v's own space to the world.
func (s *surface) toWorldNormal(v int, n vec3) vec3 {
	inv, ok := s.mats[v].Mat3().Inverse()
	if !ok {
		return unit(n)
	}
	return unit(toVec(inv.Transpose().MulVec3(fromVec(n))))
}

// toLocalNormal takes a normal of the world to vertex v's own space.
func (s *surface) toLocalNormal(v int, n vec3) vec3 {
	return unit(toVec(s.mats[v].Mat3().Transpose().MulVec3(fromVec(n))))
}

// groupNormals returns the normal of each group of vertices over pos: the mean of its triangles' normals, by area.
func (s *surface) groupNormals(pos []vec3, group []int) []vec3 {
	n := 0
	for _, g := range group {
		n = max(n, g+1)
	}
	sum := make([]vec3, n)
	for _, t := range s.tris {
		f := cross(sub(pos[t[1]], pos[t[0]]), sub(pos[t[2]], pos[t[0]]))
		for _, v := range t {
			sum[group[v]] = add(sum[group[v]], f)
		}
	}
	for g := range sum {
		sum[g] = unit(sum[g])
	}
	return sum
}

// weld gives each vertex of the surfaces of one drawable at one level the index of its place, and returns how many places there are.
func weld(ss []*surface) int {
	index := map[scenecore3.QuantVert]int{}
	for _, s := range ss {
		s.point = make([]int, len(s.pos))
		for v, p := range s.pos {
			k := scenecore5.QuantizeWorld(fromVec(p))
			i, ok := index[k]
			if !ok {
				i = len(index)
				index[k] = i
			}
			s.point[v] = i
		}
	}
	return len(index)
}

// pointNormals returns the smooth normal of each place: the mean of the normals of the triangles that meet there, by the angle each has there, so that it does not depend on how a flat face is cut into triangles.
func pointNormals(ss []*surface, points int) []vec3 {
	sum := make([]vec3, points)
	for _, s := range ss {
		for _, t := range s.tris {
			f := unit(cross(sub(s.pos[t[1]], s.pos[t[0]]), sub(s.pos[t[2]], s.pos[t[0]])))
			for k := range 3 {
				a, b := unit(sub(s.pos[t[(k+1)%3]], s.pos[t[k]])), unit(sub(s.pos[t[(k+2)%3]], s.pos[t[k]]))
				ang := math.Acos(math.Max(-1, math.Min(1, dot(a, b))))
				p := s.point[t[k]]
				sum[p] = add(sum[p], scale(f, ang))
			}
		}
	}
	for i := range sum {
		sum[i] = unit(sum[i])
	}
	return sum
}

// islands returns the index of the connected piece each place belongs to, counted from first in the order of the pieces' first places, and how many there are.
func islands(ss []*surface, points, first int) ([]int, int) {
	parent := make([]int, points)
	for i := range parent {
		parent[i] = i
	}
	find := func(i int) int {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for _, s := range ss {
		for _, t := range s.tris {
			for k := 1; k < 3; k++ {
				a, b := find(s.point[t[0]]), find(s.point[t[k]])
				if a != b {
					parent[max(a, b)] = min(a, b)
				}
			}
		}
	}
	out := make([]int, points)
	ids := map[int]int{}
	for i := range out {
		r := find(i)
		id, ok := ids[r]
		if !ok {
			id = first + len(ids)
			ids[r] = id
		}
		out[i] = id
	}
	return out, len(ids)
}

// rotation returns the smallest rotation from unit vector a to unit vector b.
func rotation(a, b vec3) func(vec3) vec3 {
	c, w := dot(a, b), cross(a, b)
	if c < -0.999999 {
		// Opposite directions: half a turn about any axis at a right angle to a.
		axis := unit(cross(a, vec3{1, 0, 0}))
		if axis == (vec3{}) {
			axis = unit(cross(a, vec3{0, 1, 0}))
		}
		return func(p vec3) vec3 { return sub(scale(axis, 2*dot(axis, p)), p) }
	}
	k := 1 / (1 + c)
	return func(p vec3) vec3 {
		return add(add(scale(p, c), cross(w, p)), scale(w, dot(w, p)*k))
	}
}
