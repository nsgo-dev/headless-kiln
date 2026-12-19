package clitest1

import (
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MakeCLIDeformBeam(width, height float64, segY int) render3d.Mesh {
	hw := width * 0.5
	ring := [][2]float64{
		{-hw, -hw},
		{hw, -hw},
		{hw, hw},
		{-hw, hw},
	}
	var pos []math3d.Vec3
	var nrm []math3d.Vec3
	var uvs []math3d.Vec2
	var idx []uint32

	faceNorms := []math3d.Vec3{{Z: -1}, {X: 1}, {Z: 1}, {X: -1}}
	for f := range 4 {
		pA := ring[f]
		pB := ring[(f+1)%4]
		base := uint32(len(pos))
		for iy := 0; iy <= segY; iy++ {
			v := float64(iy) / float64(segY)
			y := v * height
			pos = append(pos,
				math3d.Vec3{X: float32(pA[0]), Y: float32(y), Z: float32(pA[1])},
				math3d.Vec3{X: float32(pB[0]), Y: float32(y), Z: float32(pB[1])},
			)
			nrm = append(nrm, faceNorms[f], faceNorms[f])
			uvs = append(uvs, math3d.Vec2{X: 0, Y: float32(v)}, math3d.Vec2{X: 1, Y: float32(v)})
		}
		for iy := 0; iy < segY; iy++ {
			r0 := base + uint32(iy*2)
			r1 := r0 + 2
			idx = append(idx, r0, r1+1, r0+1, r0, r1, r1+1)
		}
	}
	bOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: 0, Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: -1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, bOff+0, bOff+1, bOff+2, bOff+0, bOff+2, bOff+3)

	tOff := uint32(len(pos))
	for k, c := range ring {
		pos = append(pos, math3d.Vec3{X: float32(c[0]), Y: float32(height), Z: float32(c[1])})
		nrm = append(nrm, math3d.Vec3{Y: 1})
		uvs = append(uvs, math3d.Vec2{X: float32(k & 1), Y: float32((k >> 1) & 1)})
	}
	idx = append(idx, tOff+0, tOff+3, tOff+2, tOff+0, tOff+2, tOff+1)

	return render3d.Mesh{Positions: pos, Normals: nrm, UVs: uvs, Indices: idx}
}
