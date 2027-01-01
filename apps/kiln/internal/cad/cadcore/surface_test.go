package cadcore

import (
	"math"
	"testing"
)

// TestSurfacesFollowFaces checks that the curved faces of a primitive keep their surface through a boolean and a similarity, moved with the vertices, and lose it under a non-uniform scale.
func TestSurfacesFollowFaces(t *testing.T) {
	hole, _ := Cylinder(0.5, 2, 24)
	hole.Translate(Vec3{X: 1})
	plate, _ := Box(4, 0.5, 4)
	holed, err := Boolean(plate, hole, BoolSubtract)
	if err != nil {
		t.Fatal(err)
	}
	holed.Transform(Mat4Translate(Vec3{Y: 3}).Mul(Mat4RotateY(math.Pi / 2)).Mul(Mat4Scale(Vec3{X: 2, Y: 2, Z: 2})))
	surfs := map[*Surface]int{}
	on := 0
	for _, f := range holed.Faces {
		if f.Surface == nil {
			continue
		}
		surfs[f.Surface]++
		s := f.Surface
		// Every vertex is on the cylinder, or on a facet's chord where the cut crossed a diagonal.
		for _, vi := range f.Verts {
			q := holed.Verts[vi].Sub(s.Origin)
			r := q.Sub(s.Axis.Scale(q.Dot(s.Axis))).Len()
			if r > s.Radius+1e-9 || r < s.Radius*math.Cos(math.Pi/24)-1e-9 {
				t.Fatalf("hole vertex %v is %g from the axis, want %g", holed.Verts[vi], r, s.Radius)
			}
			if math.Abs(r-s.Radius) <= 1e-9 {
				on++
			}
		}
	}
	if on == 0 {
		t.Fatal("no hole vertex lies on the moved cylinder")
	}
	if len(surfs) != 1 {
		t.Fatalf("%d surfaces on the holed plate, want the hole's one", len(surfs))
	}
	for s := range surfs {
		if s.Kind != SurfaceCylinder || math.Abs(s.Radius-1) > 1e-12 || math.Abs(s.Axis.Y-1) > 1e-12 {
			t.Errorf("surface = %+v, want a cylinder of radius 1 along Y", *s)
		}
	}
	for _, tp := range holed.Triangulate("") {
		if len(tp.Surfaces) != len(tp.Mesh.Indices)/3 {
			t.Errorf("%d triangle surfaces for %d triangles", len(tp.Surfaces), len(tp.Mesh.Indices)/3)
		}
	}

	ball, _ := Sphere(1, 12, 6)
	ball.Transform(Mat4Scale(Vec3{X: 1, Y: 0.5, Z: 1}))
	for _, f := range ball.Faces {
		if f.Surface != nil {
			t.Fatal("a squashed sphere keeps its spherical surface")
		}
	}
}

// TestSelfIntersectionsSeesOverlappingShells checks the detector on two overlapping cubes in one mesh, which cross along a loop, and on a single cube, which never crosses itself.
// TestLoftEndsThatBend lofts a thin plate that curves with both of its ends out of any plane, which cut as if flat would reach out through its walls.
func TestLoftEndsThatBend(t *testing.T) {
	m, err := Loft([][]Vec3{
		{{0, 0, 0}, {-0.5, 0.4, -0.6}, {-2.4, 0.7, -0.8}, {-4.4, 0.9, -1}, {-6.4, 1, -1.1}, {-8.4, 1.1, -1.1}, {-10.3, 1, -1.1}, {-12.3, 0.9, -1}, {-14.3, 0.7, -0.8}, {-16.3, 0.4, -0.6}, {-16.7, 0, 0}, {-16.2, -1.4, 2.1}, {-12.3, -0.8, 1.8}, {-8.4, -0.6, 1.6}, {-4.4, -0.8, 1.8}, {-0.6, -1.4, 2.1}},
		{{-0.1, 0.6, 0.3}, {-0.7, 0.7, 0.3}, {-2.6, 1, 0}, {-4.5, 1.2, -0.1}, {-6.4, 1.3, -0.2}, {-8.4, 1.3, -0.2}, {-10.3, 1.3, -0.2}, {-12.2, 1.2, -0.1}, {-14.1, 1, 0}, {-16, 0.7, 0.3}, {-16.6, 0.6, 0.3}, {-16.1, -0.8, 2.5}, {-12.2, -0.2, 2.1}, {-8.4, 0, 2}, {-4.5, -0.2, 2.1}, {-0.7, -0.8, 2.5}},
	}, false)
	if err != nil {
		t.Fatal(err)
	}
	if n, at := m.SelfIntersections(); n != 0 {
		t.Errorf("the plate passes through itself %d times, near %+v", n, at)
	}
	if rep := m.CheckTopology(); !rep.Watertight || rep.OrientationErrors != 0 || rep.Volume <= 0 {
		t.Errorf("the plate is no solid: %+v", rep)
	}
	flat, err := Loft([][]Vec3{{{0, 0, 0}, {4, 0, 0}, {4, 1, 0}, {2, 2, 0}, {0, 1, 0}}, {{0, 0, 3}, {4, 0, 3}, {4, 1, 3}, {2, 2, 3}, {0, 1, 3}}}, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(flat.Faces) != 7 {
		t.Errorf("flat ends stay whole: %d faces, want 7", len(flat.Faces))
	}
}

func TestSelfIntersectionsSeesOverlappingShells(t *testing.T) {
	a, _ := Box(1, 1, 1)
	if n, _ := a.SelfIntersections(); n != 0 {
		t.Fatalf("cube: %d self-intersections", n)
	}
	b, _ := Box(1, 1, 1)
	b.Transform(Mat4Translate(Vec3{0.5, 0.3, 0.2}))
	a.Merge(b)
	n, at := a.SelfIntersections()
	if n == 0 {
		t.Fatal("overlapping cubes: no self-intersection")
	}
	if at.X < 0 || at.X > 0.5 {
		t.Fatalf("crossing at %v, want inside the overlap", at)
	}
}
