package authormeshdecimate

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// mlodEdgeKey is an undirected edge between two vertices, the lower index first.
type mlodEdgeKey struct{ A, B int }

func mlodMakeEdgeKey(u, v int) mlodEdgeKey {
	return mlodEdgeKey{A: min(u, v), B: max(u, v)}
}

// mlodNormalize3 is v scaled to unit length.
func mlodNormalize3(v [3]float64) ([3]float64, bool) {
	l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if l == 0 {
		return [3]float64{}, false
	}
	return [3]float64{v[0] / l, v[1] / l, v[2] / l}, true
}

// mlodMakeSubdividedSphere is a unit icosphere subdivided subdiv times, with normals and spherical UVs.
func mlodMakeSubdividedSphere(subdiv int) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		n, _ := mlodNormalize3(v)
		verts[i] = n
	}
	tris := [][3]int{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}

	for range subdiv {
		midCache := make(map[mlodEdgeKey]int)
		getMid := func(a, b int) int {
			ek := mlodMakeEdgeKey(a, b)
			if id, ok := midCache[ek]; ok {
				return id
			}
			m := [3]float64{
				0.5 * (verts[a][0] + verts[b][0]),
				0.5 * (verts[a][1] + verts[b][1]),
				0.5 * (verts[a][2] + verts[b][2]),
			}
			n, _ := mlodNormalize3(m)
			id := len(verts)
			verts = append(verts, n)
			midCache[ek] = id
			return id
		}
		next := make([][3]int, 0, len(tris)*4)
		for _, tri := range tris {
			a, b, c := tri[0], tri[1], tri[2]
			ab := getMid(a, b)
			bc := getMid(b, c)
			ca := getMid(c, a)
			next = append(next,
				[3]int{a, ab, ca},
				[3]int{b, bc, ab},
				[3]int{c, ca, bc},
				[3]int{ab, bc, ca},
			)
		}
		tris = next
	}

	m := render3d.Mesh{
		Positions: make([]math3d.Vec3, len(verts)),
		Normals:   make([]math3d.Vec3, len(verts)),
		UVs:       make([]math3d.Vec2, len(verts)),
		Indices:   make([]uint32, 0, len(tris)*3),
	}
	for i, v := range verts {
		m.Positions[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		m.Normals[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		u := 0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)
		vv := 0.5 - math.Asin(math.Max(-1, math.Min(1, v[1])))/math.Pi
		m.UVs[i] = math3d.Vec2{X: float32(u), Y: float32(vv)}
	}
	for _, tri := range tris {
		m.Indices = append(m.Indices, uint32(tri[0]), uint32(tri[1]), uint32(tri[2]))
	}
	return m
}
