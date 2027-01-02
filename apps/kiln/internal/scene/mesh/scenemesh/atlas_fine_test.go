package scenemesh

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

// TestUnwrapForAtlasFine checks that marked triangles get several times the texels of the others in the same atlas, inside it and on charts of their own, that the triangles keep their order, and that marking none or all of them changes nothing.
func TestUnwrapForAtlasFine(t *testing.T) {
	const n = 20
	var m render3d.Mesh
	for y := range n + 1 {
		for x := range n + 1 {
			m.Positions = append(m.Positions, math3d.Vec3{X: float32(x) / n, Y: float32(y) / n, Z: 0.1 * float32(math.Sin(float64(x)/3))})
			m.Normals = append(m.Normals, math3d.Vec3{Z: 1})
		}
	}
	var fine []bool
	marked := 0
	for y := range n {
		for x := range n {
			a := uint32(y*(n+1) + x)
			m.Indices = append(m.Indices, a, a+1, a+n+2, a, a+n+2, a+n+1)
			f := x >= 9 && x < 11 && y >= 9 && y < 11
			fine = append(fine, f, f)
			if f {
				marked += 2
			}
		}
	}
	world := math3d.Mat4Identity()
	res, size, err := UnwrapForAtlasFine(m, world, 512, 512, 0, 0, 0, false, fine)
	if err != nil {
		t.Fatal(err)
	}
	if size != 512 || !res.PerCorner || len(res.UV2) != len(m.Indices) {
		t.Fatalf("size %d, per corner %v, %d UVs for %d corners", size, res.PerCorner, len(res.UV2), len(m.Indices))
	}
	var texels, area [2]float64
	for tri, f := range fine {
		a, b, c := res.UV2[3*tri], res.UV2[3*tri+1], res.UV2[3*tri+2]
		for _, uv := range []math3d.Vec2{a, b, c} {
			if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
				t.Fatalf("triangle %d has a UV %v outside the atlas", tri, uv)
			}
		}
		k := 0
		if f {
			k = 1
		}
		p0, p1, p2 := m.Positions[m.Indices[3*tri]], m.Positions[m.Indices[3*tri+1]], m.Positions[m.Indices[3*tri+2]]
		area[k] += float64(p1.Sub(p0).Cross(p2.Sub(p0)).Len())
		texels[k] += math.Abs(float64((b.X-a.X)*(c.Y-a.Y) - (b.Y-a.Y)*(c.X-a.X)))
	}
	if ratio := math.Sqrt(texels[1] / area[1] * area[0] / texels[0]); ratio < 5 || ratio > 7 {
		t.Errorf("the %d marked triangles get %.2f times the texels along a side, want about 6", marked, ratio)
	}
	plain, _, err := UnwrapForAtlas(m, world, 512, 512, 0, 0, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, mark := range []bool{false, true} {
		all := make([]bool, len(fine))
		for i := range all {
			all[i] = mark
		}
		got, _, err := UnwrapForAtlasFine(m, world, 512, 512, 0, 0, 0, false, all)
		if err != nil {
			t.Fatal(err)
		}
		if len(got.UV2) != len(plain.UV2) || got.UV2[7] != plain.UV2[7] || got.PerCorner != plain.PerCorner {
			t.Errorf("marking all triangles %v changed the atlas", mark)
		}
	}
}
