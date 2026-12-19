package clitest2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeMeshDiffBoxMesh(minP, maxP [3]float32) render3d.Mesh {
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]
	type face struct {
		v [4]math3d.Vec3
		n math3d.Vec3
	}
	faces := []face{
		{[4]math3d.Vec3{{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1}}, math3d.Vec3{X: 1, Y: 0, Z: 0}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0}}, math3d.Vec3{X: -1, Y: 0, Z: 0}},
		{[4]math3d.Vec3{{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0}}, math3d.Vec3{X: 0, Y: 1, Z: 0}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1}}, math3d.Vec3{X: 0, Y: -1, Z: 0}},
		{[4]math3d.Vec3{{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1}}, math3d.Vec3{X: 0, Y: 0, Z: 1}},
		{[4]math3d.Vec3{{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0}}, math3d.Vec3{X: 0, Y: 0, Z: -1}},
	}
	var positions, normals []math3d.Vec3
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		for _, v := range f.v {
			positions = append(positions, v)
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}
	return render3d.Mesh{Positions: positions, Normals: normals, Indices: indices}
}
