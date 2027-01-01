// Package review looks at a finished model the way an art reviewer does and measures the faults that make it look unfinished: machined edges without a bevel, visible facets, parts a reduction tore or dropped, a flat ground with a repeating texture and materials that burn out. It only reports what it can measure well enough to be trusted; how to show the findings is up to kiln review.
package review

import (
	"cmp"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// surface is a model's triangles in world space with vertices at the same place taken as one, so that edges and shells are those a viewer sees rather than those that UV and normal seams split.
type surface struct {
	pos    []math3d.Vec3
	faces  []face
	edges  []edge
	shells []shell
	parts  []part
	bounds math3d.AABB
	// diag is the length of the bounds' diagonal, and area the sum of the faces' areas.
	diag, area float64
	// skinned is set when a skeleton moves any of it.
	skinned bool
}

type face struct {
	v      [3]int32
	normal math3d.Vec3
	area   float64
	part   int32
	shell  int32
	// corner indexes the part's own mesh vertices.
	corner [3]uint32
}

// part is one mesh with one material.
type part struct {
	object   string
	material *scenemodel.Material
	name     string
	mesh     *render3d.Mesh
	colors   []math3d.Vec4
	area     float64
}

// edge joins two vertices and borders faces f[0] and f[1]; n counts all the faces at it, so 1 is an open border and more than 2 a junction.
type edge struct {
	a, b int32
	f    [2]int32
	n    int32
	// length is in world units, angle the turn between the two faces in degrees, 0 when they lie in one plane.
	length, angle float64
	// convex is an outer edge and split one whose faces are shaded apart, so that it shows as a line.
	convex, split bool
}

// shell is a set of faces joined by vertices.
type shell struct {
	bounds math3d.AABB
	area   float64
	faces  int
	open   int
	part   int32
}

func (e *edge) mid(s *surface) math3d.Vec3 { return s.pos[e.a].Add(s.pos[e.b]).Scale(0.5) }

// size is the length of the shell's bounding diagonal.
func (s *shell) size() float64 { return float64(s.bounds.Size().Len()) }

// materials counts the triangles of each material, the most first and by name where they have as many.
func (s *surface) materials() []MaterialTriangles {
	count := map[string]int{}
	for i := range s.faces {
		p := &s.parts[s.faces[i].part]
		count[cmp.Or(p.name, p.object)]++
	}
	out := make([]MaterialTriangles, 0, len(count))
	for name, n := range count {
		out = append(out, MaterialTriangles{name, n})
	}
	slices.SortFunc(out, func(a, b MaterialTriangles) int {
		return cmp.Or(b.Triangles-a.Triangles, cmp.Compare(a.Material, b.Material))
	})
	return out
}

// newSurface reads the finest level of what b draws at its current pose, or level of a chain of levels when it is above 0. Hidden nodes are left out.
func newSurface(b *scenemodel.Built, level int) *surface {
	s := &surface{}
	first := true
	type src struct {
		pos []math3d.Vec3
		p   int
	}
	var srcs []src
	var jm []math3d.Mat4
	var skin *scenemodel.Skin
	for _, d := range b.Drawables {
		if d == nil || d.Node == nil || !scenecore4.NodeChainVisible(d.Node) || d.LODLevel() > 0 {
			continue
		}
		s.skinned = s.skinned || d.Skin != nil
		if d.Skin != skin {
			jm, skin = nil, d.Skin
		}
		for pi := range d.Parts {
			p := &d.Parts[pi]
			q := part{object: d.Object, material: &p.Material, name: p.SourceMaterialName(), mesh: &p.Mesh, colors: p.VertexColors}
			var wp []math3d.Vec3
			if level > 0 {
				if level >= len(p.LODs) || len(p.LODs[level].Mesh.Positions) == 0 {
					continue
				}
				l := &p.LODs[level]
				q.mesh, q.colors = &l.Mesh, l.VertexColors
				if l.Material != nil {
					q.material = l.Material
				}
				world := d.Node.WorldMatrix()
				wp = make([]math3d.Vec3, len(l.Mesh.Positions))
				for i, v := range l.Mesh.Positions {
					wp[i] = world.TransformPoint(v)
				}
			} else {
				wp = scenecore6.PartWorldPositions(d, pi, &jm)
			}
			for _, v := range wp {
				if first {
					s.bounds, first = math3d.AABB{Min: v, Max: v}, false
				} else {
					s.bounds = s.bounds.ExpandPoint(v)
				}
			}
			s.parts = append(s.parts, q)
			srcs = append(srcs, src{wp, len(s.parts) - 1})
		}
	}
	s.diag = float64(s.bounds.Size().Len())
	if s.diag <= 0 {
		return s
	}
	weld := newWelder(s.diag * 1e-5)
	for _, c := range srcs {
		ids := make([]int32, len(c.pos))
		for i, v := range c.pos {
			ids[i] = weld.id(v, int32(c.p))
		}
		m := s.parts[c.p].mesh
		n := len(m.Indices)
		if n == 0 {
			n = len(c.pos)
		}
		for i := 0; i+2 < n; i += 3 {
			k := [3]uint32{uint32(i), uint32(i + 1), uint32(i + 2)}
			if len(m.Indices) > 0 {
				k = [3]uint32{m.Indices[i], m.Indices[i+1], m.Indices[i+2]}
			}
			f := face{v: [3]int32{ids[k[0]], ids[k[1]], ids[k[2]]}, corner: k, part: int32(c.p)}
			cr := weld.pos[f.v[1]].Sub(weld.pos[f.v[0]]).Cross(weld.pos[f.v[2]].Sub(weld.pos[f.v[0]]))
			l := cr.Len()
			if f.v[0] == f.v[1] || f.v[1] == f.v[2] || f.v[0] == f.v[2] || !(l > 0) {
				continue
			}
			f.normal, f.area = cr.Scale(1/l), float64(l)/2
			s.area += f.area
			s.parts[c.p].area += f.area
			s.faces = append(s.faces, f)
		}
	}
	s.pos = weld.pos
	s.buildEdges()
	s.buildShells()
	return s
}

// welder numbers positions, giving those within eps of each other, along each axis, the same number.
type welder struct {
	eps   float64
	cells map[weldKey]int32
	pos   []math3d.Vec3
}

type weldKey struct {
	x, y, z int64
	object  int32
}

func newWelder(eps float64) *welder {
	return &welder{eps: eps, cells: map[weldKey]int32{}}
}

// id keeps the vertices of different parts apart, since parts that touch are separate things.
func (w *welder) id(p math3d.Vec3, part int32) int32 {
	cell := func(v float32) int64 { return int64(math.Round(float64(v) / w.eps)) }
	k := weldKey{cell(p.X), cell(p.Y), cell(p.Z), part}
	// A pair can straddle a cell border, so the neighbours count too.
	for d := range 27 {
		n := weldKey{k.x + int64([3]int{0, 1, -1}[d%3]), k.y + int64([3]int{0, 1, -1}[d/3%3]), k.z + int64([3]int{0, 1, -1}[d/9]), part}
		if i, ok := w.cells[n]; ok && float64(w.pos[i].Sub(p).Len()) <= w.eps {
			return i
		}
	}
	i := int32(len(w.pos))
	w.pos = append(w.pos, p)
	w.cells[k] = i
	return i
}

func (s *surface) buildEdges() {
	type key struct{ a, b int32 }
	index := make(map[key]int32, len(s.faces)*3/2)
	for fi := range s.faces {
		f := &s.faces[fi]
		for c := range 3 {
			a, b := f.v[c], f.v[(c+1)%3]
			k := key{min(a, b), max(a, b)}
			i, ok := index[k]
			if !ok {
				i = int32(len(s.edges))
				index[k] = i
				s.edges = append(s.edges, edge{a: k.a, b: k.b, f: [2]int32{int32(fi), -1}, length: float64(s.pos[a].Sub(s.pos[b]).Len())})
			}
			e := &s.edges[i]
			if e.n == 1 {
				e.f[1] = int32(fi)
			}
			e.n++
		}
	}
	for i := range s.edges {
		e := &s.edges[i]
		if e.n != 2 {
			continue
		}
		f, g := &s.faces[e.f[0]], &s.faces[e.f[1]]
		e.angle = degreesBetween(f.normal, g.normal)
		// The corner of g away from the edge lies below f's plane when the edge points outward.
		for _, v := range g.v {
			if v != e.a && v != e.b {
				e.convex = f.normal.Dot(s.pos[v].Sub(s.pos[e.a])) < 0
			}
		}
		e.split = s.shadedApart(f, g, e.a) || s.shadedApart(f, g, e.b)
	}
}

// shadedApart reports whether f and g are lit with different normals at their shared vertex v, by more than 2 degrees.
func (s *surface) shadedApart(f, g *face, v int32) bool {
	n, m := s.shadingNormal(f, v), s.shadingNormal(g, v)
	return n.Dot(m) < 0.9994*n.Len()*m.Len()
}

// shadingNormal is the normal of f's mesh at v, in the part's own space, or the face's normal in a mesh without normals, which draws flat.
func (s *surface) shadingNormal(f *face, v int32) math3d.Vec3 {
	normals := s.parts[f.part].mesh.Normals
	if len(normals) == 0 {
		return f.normal
	}
	for c, w := range f.v {
		if w == v {
			return normals[f.corner[c]]
		}
	}
	return f.normal
}

func (s *surface) buildShells() {
	parent := make([]int32, len(s.pos))
	for i := range parent {
		parent[i] = int32(i)
	}
	find := func(i int32) int32 {
		for parent[i] != i {
			parent[i] = parent[parent[i]]
			i = parent[i]
		}
		return i
	}
	for i := range s.faces {
		v := s.faces[i].v
		r := find(v[0])
		parent[find(v[1])] = r
		parent[find(v[2])] = r
	}
	index := map[int32]int32{}
	for i := range s.faces {
		f := &s.faces[i]
		r := find(f.v[0])
		id, ok := index[r]
		if !ok {
			id = int32(len(s.shells))
			index[r] = id
			p := s.pos[f.v[0]]
			s.shells = append(s.shells, shell{bounds: math3d.AABB{Min: p, Max: p}, part: f.part})
		}
		f.shell = id
		sh := &s.shells[id]
		sh.faces++
		sh.area += f.area
		for _, v := range f.v {
			sh.bounds = sh.bounds.ExpandPoint(s.pos[v])
		}
	}
	for i := range s.edges {
		if s.edges[i].n == 1 {
			s.shells[s.faces[s.edges[i].f[0]].shell].open++
		}
	}
}

func degreesBetween(a, b math3d.Vec3) float64 {
	return math.Acos(max(-1, min(1, float64(a.Dot(b))))) * 180 / math.Pi
}
