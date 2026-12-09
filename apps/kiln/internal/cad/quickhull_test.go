package cad

import (
	"math/rand/v2"
	"testing"
)

// TestHullKeepsEveryCorner hulls a sphere, whose 482 vertices are all corners of its hull: the hull is the sphere itself, which NSGo's float32 hull, capped at 256 corners, refused.
func TestHullKeepsEveryCorner(t *testing.T) {
	sphere := mustCompile(t, "version: 1\nparts:\n  - {primitive: sphere, radius: 1}\n").Parts[0]
	hull := mustCompile(t, "version: 1\nparts:\n  - {primitive: sphere, radius: 1, ops: [{op: hull}]}\n").Parts[0]
	rep := assertWatertight(t, "sphere hull", hull.Mesh, 0)
	if want := sphere.Topology.Vertices; rep.Vertices != want || want < 400 {
		t.Fatalf("hull has %d vertices, want the sphere's %d", rep.Vertices, want)
	}
	within(t, "sphere hull volume", rep.Volume, sphere.Topology.Volume, 1e-12)
}

// TestQuickHullContainsItsPoints hulls point sets with every point on the hull, many coplanar points and many interior points: the result must be closed, contain every point, and have only input points as corners.
func TestQuickHullContainsItsPoints(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	sets := map[string][]Vec3{}
	var onSphere, grid, cloud []Vec3
	for range 2000 {
		v := Vec3{r.NormFloat64(), r.NormFloat64(), r.NormFloat64()}.Norm()
		onSphere = append(onSphere, v.Scale(3))
	}
	for x := range 9 {
		for y := range 9 {
			for z := range 9 {
				grid = append(grid, Vec3{float64(x), float64(y), float64(z)}.Scale(0.25))
			}
		}
	}
	for range 5000 {
		cloud = append(cloud, Vec3{r.Float64(), r.Float64() * 1e-3, r.Float64()})
	}
	sets["sphere"], sets["grid"], sets["flat cloud"] = onSphere, grid, cloud
	for name, pts := range sets {
		tris, err := quickHull(pts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := NewPolyMesh()
		for _, p := range pts {
			m.AddVert(p)
		}
		for _, tr := range tris {
			m.AddFace(tr[:], "", false)
		}
		rep := m.CheckTopology()
		if !rep.Watertight || rep.Shells != 1 || rep.Volume <= 0 {
			t.Fatalf("%s: hull is not one closed outward solid: %+v", name, rep)
		}
		for _, tr := range tris {
			n := pts[tr[1]].Sub(pts[tr[0]]).Cross(pts[tr[2]].Sub(pts[tr[0]])).Norm()
			off := n.Dot(pts[tr[0]])
			for _, p := range pts {
				if n.Dot(p)-off > 1e-9 {
					t.Fatalf("%s: point %v lies %g outside a face", name, p, n.Dot(p)-off)
				}
			}
		}
		if name == "grid" {
			within(t, "grid hull volume", rep.Volume, 8, 1e-12)
			if corners := len(hullCorners(tris)); corners != 8 {
				t.Errorf("grid hull has %d corners, want the cube's 8", corners)
			}
		}
		if name == "sphere" && len(hullCorners(tris)) != len(pts) {
			t.Errorf("sphere hull has %d corners, want all %d points", len(hullCorners(tris)), len(pts))
		}
	}
	if _, err := quickHull([]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {1, 1, 0}, {0.5, 0.5, 0}}); err != errFlatHull {
		t.Errorf("flat points: err %v, want errFlatHull", err)
	}
}

func hullCorners(tris [][3]int) map[int]bool {
	c := map[int]bool{}
	for _, t := range tris {
		c[t[0]], c[t[1]], c[t[2]] = true, true, true
	}
	return c
}
