package clitest2

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeCLISubdivFlatGrid(nx, nz int) render3d.Mesh {
	vx, vz := nx+1, nz+1
	pos := make([]math3d.Vec3, 0, vx*vz)
	nrm := make([]math3d.Vec3, 0, vx*vz)
	uv := make([]math3d.Vec2, 0, vx*vz)
	for iz := range vz {
		fz := float32(iz) / float32(nz)
		for ix := range vx {
			fx := float32(ix) / float32(nx)
			pos = append(pos, math3d.Vec3{X: fx, Y: 0, Z: fz})
			nrm = append(nrm, math3d.Vec3{Y: 1})
			uv = append(uv, math3d.Vec2{X: fx, Y: fz})
		}
	}
	idx := make([]uint32, 0, nx*nz*6)
	for iz := range nz {
		for ix := range nx {
			v00 := uint32(iz*vx + ix)
			v10 := v00 + 1
			v01 := uint32((iz+1)*vx + ix)
			v11 := v01 + 1
			idx = append(idx, v00, v01, v11, v00, v11, v10)
		}
	}
	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uv, Indices: idx}
}
