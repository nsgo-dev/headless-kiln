package clitest2

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeCLIHalfBoxMesh() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: 0, Y: -0.5, Z: -0.5},
		{X: 1, Y: -0.5, Z: -0.5},
		{X: 1, Y: 0.5, Z: -0.5},
		{X: 0, Y: 0.5, Z: -0.5},
		{X: 0, Y: -0.5, Z: 0.5},
		{X: 1, Y: -0.5, Z: 0.5},
		{X: 1, Y: 0.5, Z: 0.5},
		{X: 0, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: 0.5 * p.X, Y: p.Y + 0.5}
	}
	idx := []uint32{
		1, 2, 6, 1, 6, 5,
		0, 3, 2, 0, 2, 1,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}

func MakeCLIAsymmetricBoxMesh() render3d.Mesh {
	pos := []math3d.Vec3{
		{X: -0.25, Y: -0.5, Z: -0.5},
		{X: 1.0, Y: -0.5, Z: -0.5},
		{X: 1.0, Y: 0.5, Z: -0.5},
		{X: -0.25, Y: 0.5, Z: -0.5},
		{X: -0.25, Y: -0.5, Z: 0.5},
		{X: 1.0, Y: -0.5, Z: 0.5},
		{X: 1.0, Y: 0.5, Z: 0.5},
		{X: -0.25, Y: 0.5, Z: 0.5},
	}
	nrm := make([]math3d.Vec3, len(pos))
	uvs := make([]math3d.Vec2, len(pos))
	for i, p := range pos {
		l := float32(math.Sqrt(float64(p.X*p.X + p.Y*p.Y + p.Z*p.Z)))
		nrm[i] = math3d.Vec3{X: p.X / l, Y: p.Y / l, Z: p.Z / l}
		uvs[i] = math3d.Vec2{X: (p.X + 0.25) / 1.25, Y: p.Y + 0.5}
	}
	idx := []uint32{
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
		0, 3, 2, 0, 2, 1,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}
