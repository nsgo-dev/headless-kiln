package clitest3

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeShrinkwrapSphere(radius float64, rings, sectors int) render3d.Mesh {
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi := math.Sin(phi)
		cosPhi := math.Cos(phi)
		for s := 0; s <= sectors; s++ {
			u := float64(s) / float64(sectors)
			theta := u * 2.0 * math.Pi
			nx := sinPhi * math.Cos(theta)
			ny := cosPhi
			nz := sinPhi * math.Sin(theta)
			positions = append(positions, math3d.Vec3{
				X: float32(radius * nx),
				Y: float32(radius * ny),
				Z: float32(radius * nz),
			})
			normals = append(normals, math3d.Vec3{
				X: float32(nx),
				Y: float32(ny),
				Z: float32(nz),
			})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}

	stride := uint32(sectors + 1)
	for r := 0; r < rings; r++ {
		for s := 0; s < sectors; s++ {
			a := uint32(r)*stride + uint32(s)
			b := a + 1
			c := a + stride
			d := c + 1
			if r > 0 {
				indices = append(indices, a, b, c)
			}
			if r < rings-1 {
				indices = append(indices, b, d, c)
			}
		}
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}

func MakeShrinkwrapGrid(minX, maxX, minZ, maxZ, y float64, nx, nz int) render3d.Mesh {
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for iz := 0; iz <= nz; iz++ {
		fz := float64(iz) / float64(nz)
		z := minZ + fz*(maxZ-minZ)
		for ix := 0; ix <= nx; ix++ {
			fx := float64(ix) / float64(nx)
			x := minX + fx*(maxX-minX)
			positions = append(positions, math3d.Vec3{X: float32(x), Y: float32(y), Z: float32(z)})
			normals = append(normals, math3d.Vec3{X: 0, Y: 1, Z: 0})
			uvs = append(uvs, math3d.Vec2{X: float32(fx), Y: float32(fz)})
		}
	}
	stride := uint32(nx + 1)
	for iz := 0; iz < nz; iz++ {
		for ix := 0; ix < nx; ix++ {
			a := uint32(iz)*stride + uint32(ix)
			b := a + 1
			c := a + stride
			d := c + 1
			indices = append(indices, a, c, d, a, d, b)
		}
	}
	return render3d.Mesh{
		Positions: positions,
		Normals:   normals,
		UVs:       uvs,
		Indices:   indices,
	}
}
