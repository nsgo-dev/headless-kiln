package clitest2

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeCLILODSphereMesh(rings, segs int, radius float32) render3d.Mesh {
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	for r := 0; r <= rings; r++ {
		v := float64(r) / float64(rings)
		phi := v * math.Pi
		sinPhi, cosPhi := math.Sin(phi), math.Cos(phi)
		for s := 0; s <= segs; s++ {
			u := float64(s) / float64(segs)
			theta := u * 2 * math.Pi
			nx := float32(sinPhi * math.Cos(theta))
			ny := float32(cosPhi)
			nz := float32(sinPhi * math.Sin(theta))
			pos = append(pos, math3d.Vec3{X: nx * radius, Y: ny * radius, Z: nz * radius})
			nrm = append(nrm, math3d.Vec3{X: nx, Y: ny, Z: nz})
			uvs = append(uvs, math3d.Vec2{X: float32(u), Y: float32(v)})
		}
	}
	stride := segs + 1
	var idx []uint32
	for r := 0; r < rings; r++ {
		for s := 0; s < segs; s++ {
			a := uint32(r*stride + s)
			b := uint32((r+1)*stride + s)
			c := uint32((r+1)*stride + s + 1)
			d := uint32(r*stride + s + 1)
			if r > 0 {
				idx = append(idx, a, b, d)
			}
			if r < rings-1 {
				idx = append(idx, b, c, d)
			}
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}
