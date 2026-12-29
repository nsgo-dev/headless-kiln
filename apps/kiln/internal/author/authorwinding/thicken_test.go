package authorwinding

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// cup returns the side of a cylinder of radius 1 from y 0 to 1 in n flat faces, with a bottom or without, facing outwards or, when wound is false, wound against its normals.
func cup(n int, bottom, wound bool) (positions, normals []math3d.Vec3, uvs []math3d.Vec2, indices []uint32) {
	at := func(i int, y float32) math3d.Vec3 {
		s, c := math.Sincos(2 * math.Pi * float64(i) / float64(n))
		return math3d.Vec3{X: float32(c), Y: y, Z: float32(s)}
	}
	add := func(normal func(math3d.Vec3) math3d.Vec3, corners ...math3d.Vec3) {
		first := uint32(len(positions))
		for _, p := range corners {
			positions, normals = append(positions, p), append(normals, normal(p))
			uvs = append(uvs, math3d.Vec2{X: p.X + p.Z, Y: p.Y})
		}
		for i := uint32(2); i < uint32(len(corners)); i++ {
			if wound {
				indices = append(indices, first, first+i-1, first+i)
			} else {
				indices = append(indices, first, first+i, first+i-1)
			}
		}
	}
	for i := range n {
		add(func(p math3d.Vec3) math3d.Vec3 { return math3d.Vec3{X: p.X, Z: p.Z} }, at(i, 0), at(i, 1), at(i+1, 1), at(i+1, 0))
		if bottom {
			add(func(math3d.Vec3) math3d.Vec3 { return math3d.Vec3{Y: -1} }, math3d.Vec3{}, at(i, 0), at(i+1, 0))
		}
	}
	return positions, normals, uvs, indices
}

func TestThicken(t *testing.T) {
	const n, wall = 24, 0.1
	inradius := math.Cos(math.Pi / n)
	area := func(r float64) float64 { return n * r * r * math.Tan(math.Pi/n) } // of a polygon by its inradius
	for name, c := range map[string]struct {
		bottom, wound bool
		volume, slack float64 // the corner of a bucket makes one of its walls a little thicker
	}{
		"tube":                       {false, true, area(inradius) - area(inradius-wall), 1e-3},
		"bucket":                     {true, true, area(inradius) - area(inradius-wall)*(1-wall), 0.03},
		"bucket against its normals": {true, false, area(inradius) - area(inradius-wall)*(1-wall), 0.03},
	} {
		// A box before the sheet stays as it is.
		positions, normals, before := box(5, false)
		uvs := make([]math3d.Vec2, len(positions))
		p, nr, uv, ix := cup(n, c.bottom, c.wound)
		indices := append([]uint32{}, before...)
		for _, i := range ix {
			indices = append(indices, i+uint32(len(positions)))
		}
		positions, normals, uvs = append(positions, p...), append(normals, nr...), append(uvs, uv...)

		Thicken(&positions, &normals, &uvs, &indices, len(before), wall)
		if len(normals) != len(positions) || len(uvs) != len(positions) {
			t.Fatalf("%s: %d positions, %d normals, %d uvs", name, len(positions), len(normals), len(uvs))
		}
		indices = FaceOutward(positions, normals, indices)
		for i, b := range neighbours(positions, indices, false) {
			if b == none {
				t.Fatalf("%s: edge %d of triangle %d is open", name, i%3, i/3)
			}
		}
		volume := 0.0
		for i := len(before); i < len(indices); i += 3 {
			tri := indices[i : i+3]
			normal := faceNormal(positions, tri)
			volume += float64(positions[tri[0]].Dot(normal)) / 6
			for _, v := range tri {
				if normal.Norm().Dot(normals[v]) < 0.9 {
					t.Fatalf("%s: triangle %d faces %v, its normal is %v", name, i/3, normal.Norm(), normals[v])
				}
			}
		}
		if math.Abs(volume-c.volume) > c.slack {
			t.Errorf("%s: volume %.4f, want %.4f", name, volume, c.volume)
		}
	}
}
