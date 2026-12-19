package clitest3

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeCLISmoothNoisySphere(subdiv int, radius, amp float64) render3d.Mesh {
	phi := (1.0 + math.Sqrt(5.0)) / 2.0
	rawVerts := [][3]float64{
		{-1, phi, 0}, {1, phi, 0}, {-1, -phi, 0}, {1, -phi, 0},
		{0, -1, phi}, {0, 1, phi}, {0, -1, -phi}, {0, 1, -phi},
		{phi, 0, -1}, {phi, 0, 1}, {-phi, 0, -1}, {-phi, 0, 1},
	}
	norm3 := func(v [3]float64) [3]float64 {
		l := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
		return [3]float64{v[0] / l, v[1] / l, v[2] / l}
	}
	verts := make([][3]float64, len(rawVerts))
	for i, v := range rawVerts {
		verts[i] = norm3(v)
	}
	tris := [][3]uint32{
		{0, 11, 5}, {0, 5, 1}, {0, 1, 7}, {0, 7, 10}, {0, 10, 11},
		{1, 5, 9}, {5, 11, 4}, {11, 10, 2}, {10, 7, 6}, {7, 1, 8},
		{3, 9, 4}, {3, 4, 2}, {3, 2, 6}, {3, 6, 8}, {3, 8, 9},
		{4, 9, 5}, {2, 4, 11}, {6, 2, 10}, {8, 6, 7}, {9, 8, 1},
	}
	type edge struct{ a, b uint32 }
	for range subdiv {
		midCache := make(map[edge]uint32)
		getMid := func(a, b uint32) uint32 {
			if a > b {
				a, b = b, a
			}
			e := edge{a, b}
			if idx, ok := midCache[e]; ok {
				return idx
			}
			va, vb := verts[a], verts[b]
			m := norm3([3]float64{0.5 * (va[0] + vb[0]), 0.5 * (va[1] + vb[1]), 0.5 * (va[2] + vb[2])})
			idx := uint32(len(verts))
			verts = append(verts, m)
			midCache[e] = idx
			return idx
		}
		next := make([][3]uint32, 0, len(tris)*4)
		for _, t := range tris {
			ab := getMid(t[0], t[1])
			bc := getMid(t[1], t[2])
			ca := getMid(t[2], t[0])
			next = append(next,
				[3]uint32{t[0], ab, ca},
				[3]uint32{t[1], bc, ab},
				[3]uint32{t[2], ca, bc},
				[3]uint32{ab, bc, ca},
			)
		}
		tris = next
	}

	pos := make([]math3d.Vec3, len(verts))
	nrm := make([]math3d.Vec3, len(verts))
	uvs := make([]math3d.Vec2, len(verts))
	for i, v := range verts {
		noise := 1.0
		if i%2 == 1 {
			noise = -1.0
		}
		r := radius + amp*noise
		pos[i] = math3d.Vec3{X: float32(v[0] * r), Y: float32(v[1] * r), Z: float32(v[2] * r)}
		nrm[i] = math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])}
		uvs[i] = math3d.Vec2{X: float32(0.5 + math.Atan2(v[2], v[0])/(2*math.Pi)), Y: float32(0.5 - v[1]*0.5)}
	}
	idx := make([]uint32, 0, len(tris)*3)
	for _, t := range tris {
		idx = append(idx, t[0], t[1], t[2])
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}
