package scenescatter

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

func TestEulerZYX(t *testing.T) {
	for _, a := range [][3]float32{{0, 0, 0}, {0.3, -0.2, 1.1}, {-2.5, 1.2, 3}, {0.1, math.Pi / 2, 0.4}, {1, -math.Pi / 2, 0}, {0, 0, -3.1}} {
		q := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: a[0], RotY: a[1], RotZ: a[2]}).Rot
		x, y, z := EulerZYX(q)
		back := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: float32(x), RotY: float32(y), RotZ: float32(z)}).Rot
		if d := math.Abs(float64(q.Dot(back))); 1-d > 1e-6 {
			t.Errorf("%v: got %v %v %v, which is a different rotation (|dot| %v)", a, x, y, z, d)
		}
		if math.Abs(float64(a[1])) < math.Pi/2-1e-3 && (math.Abs(x-float64(a[0])) > 1e-5 || math.Abs(y-float64(a[1])) > 1e-5 || math.Abs(z-float64(a[2])) > 1e-5) {
			t.Errorf("%v: got %v %v %v", a, x, y, z)
		}
	}
}

func TestCountTriangles(t *testing.T) {
	p := []math3d.Vec3{{}, {X: 1}, {Y: 1}, {X: 2}}
	for _, c := range []struct {
		name        string
		m           render3d.Mesh
		tris, degen int
	}{
		{"indexed", render3d.Mesh{Positions: p, Indices: []uint32{0, 1, 2, 0, 1, 3, 2, 2, 1}}, 3, 2},
		{"flat", render3d.Mesh{Positions: p[:3]}, 1, 0},
		{"tiny", render3d.Mesh{Positions: []math3d.Vec3{{}, {X: 1e-7}, {Y: 1e-7}}}, 1, 1},
		{"out of range", render3d.Mesh{Positions: p, Indices: []uint32{0, 1, 9}}, 1, 1},
		{"empty", render3d.Mesh{}, 0, 0},
	} {
		if tr, dg := CountTriangles(c.m); tr != c.tris || dg != c.degen {
			t.Errorf("%s: %d triangles, %d degenerate; want %d, %d", c.name, tr, dg, c.tris, c.degen)
		}
	}
}

func TestSeparation(t *testing.T) {
	box := func(x0, y0, z0, x1, y1, z1 float32) math3d.AABB {
		return math3d.AABB{Min: math3d.Vec3{X: x0, Y: y0, Z: z0}, Max: math3d.Vec3{X: x1, Y: y1, Z: z1}}
	}
	for _, c := range []struct {
		a, b math3d.AABB
		want math3d.Vec3
	}{
		{box(0, 2, 0, 1, 3, 1), box(0, 0, 0, 1, 1, 1), math3d.Vec3{Y: -1}},
		{box(-3, 0, 0, -2, 1, 1), box(0, 0, 0, 1, 1, 1), math3d.Vec3{X: 2}},
		{box(2, 2, 2, 3, 3, 3), box(0, 0, 0, 1, 1, 1), math3d.Vec3{X: -1, Y: -1, Z: -1}},
		{box(0, 0, 0, 1, 1, 1), box(0.5, 0.5, 0.5, 2, 2, 2), math3d.Vec3{}},
	} {
		if got := Separation(c.a, c.b); got != c.want {
			t.Errorf("separation(%v, %v) = %v, want %v", c.a, c.b, got, c.want)
		}
	}
}

func TestToParentSpace(t *testing.T) {
	p := math3d.Transform{Pos: math3d.Vec3{X: 5}, Rot: math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2), Scale: math3d.Vec3{X: 2, Y: 4, Z: 1}}
	d := math3d.Vec3{X: 1, Y: -2, Z: 0.5}
	local := ToParentSpace(p, d)
	if back := p.TransformDir(local); back.Sub(d).Len() > 1e-6 {
		t.Errorf("toParentSpace(%v) = %v, which maps back to %v", d, local, back)
	}
}
