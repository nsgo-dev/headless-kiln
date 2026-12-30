package review

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// flatTurn is how far, in degrees, two faces may turn against each other and still count as one flat face.
const flatTurn = 1.5

// facets groups the faces that lie in one plane and join, so that the edges between the groups are those of the solid rather than of its triangles.
type facets struct {
	// of is each face's group, and verts the vertices of each group.
	of    []int32
	verts [][]int32
	area  []float64
}

func (s *surface) flatFacets() *facets {
	parent := make([]int32, len(s.faces))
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
	for i := range s.edges {
		if e := &s.edges[i]; e.n == 2 && e.angle < flatTurn {
			parent[find(e.f[1])] = find(e.f[0])
		}
	}
	g := &facets{of: make([]int32, len(s.faces))}
	index := map[int32]int32{}
	for i := range s.faces {
		r := find(int32(i))
		id, ok := index[r]
		if !ok {
			id = int32(len(g.verts))
			index[r] = id
			g.verts = append(g.verts, nil)
			g.area = append(g.area, 0)
		}
		g.of[i] = id
		g.verts[id] = append(g.verts[id], s.faces[i].v[:]...)
		g.area[id] += s.faces[i].area
	}
	return g
}

// width is how far the facet of face f reaches from edge e, square to it.
func (g *facets) width(s *surface, f int32, e *edge) float64 {
	along := s.pos[e.b].Sub(s.pos[e.a]).Norm()
	across := s.faces[f].normal.Cross(along)
	lo, hi := math.Inf(1), math.Inf(-1)
	for _, v := range g.verts[g.of[f]] {
		d := float64(s.pos[v].Sub(s.pos[e.a]).Dot(across))
		lo, hi = min(lo, d), max(hi, d)
	}
	return hi - lo
}

// seenFrom counts the sides that show p.
func seenFrom(sides []side, p math3d.Vec3) int {
	n := 0
	for i := range sides {
		if sides[i].shows(p) {
			n++
		}
	}
	return n
}
