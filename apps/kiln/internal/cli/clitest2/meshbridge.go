package clitest2

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func MbrgCLIMakeHalfCylinder(cx, cz, radius, capY, openY float64, sides int) render3d.Mesh {
	var pos []math3d.Vec3
	var norm []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32

	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		pos = append(pos, math3d.Vec3{X: float32(cx + radius*c), Y: float32(capY), Z: float32(cz + radius*s)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: float32(i) / float32(sides), Y: 0})
	}
	for i := 0; i < sides; i++ {
		theta := 2.0 * math.Pi * float64(i) / float64(sides)
		c, s := math.Cos(theta), math.Sin(theta)
		pos = append(pos, math3d.Vec3{X: float32(cx + radius*c), Y: float32(openY), Z: float32(cz + radius*s)})
		norm = append(norm, math3d.Vec3{X: float32(c), Y: 0, Z: float32(s)})
		uvs = append(uvs, math3d.Vec2{X: float32(i) / float32(sides), Y: 1})
	}

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		o0, o1 := uint32(sides+i), uint32(sides+next)
		if openY > capY {
			indices = append(indices, c0, o0, o1, c0, o1, c1)
		} else {
			indices = append(indices, c0, o1, o0, c0, c1, o1)
		}
	}

	capCenter := uint32(len(pos))
	capNY := float32(-1)
	if openY < capY {
		capNY = 1
	}
	pos = append(pos, math3d.Vec3{X: float32(cx), Y: float32(capY), Z: float32(cz)})
	norm = append(norm, math3d.Vec3{X: 0, Y: capNY, Z: 0})
	uvs = append(uvs, math3d.Vec2{X: 0.5, Y: 0.5})

	for i := 0; i < sides; i++ {
		next := (i + 1) % sides
		c0, c1 := uint32(i), uint32(next)
		if openY > capY {
			indices = append(indices, capCenter, c0, c1)
		} else {
			indices = append(indices, capCenter, c1, c0)
		}
	}

	return render3d.Mesh{
		Positions: pos,
		Normals:   norm,
		UVs:       uvs,
		Indices:   indices,
	}
}
