package cadcompile

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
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
	sets := map[string][]cadcore.Vec3{}
	var onSphere, grid, cloud []cadcore.Vec3
	for range 2000 {
		v := cadcore.Vec3{X: r.NormFloat64(), Y: r.NormFloat64(), Z: r.NormFloat64()}.Norm()
		onSphere = append(onSphere, v.Scale(3))
	}
	for x := range 9 {
		for y := range 9 {
			for z := range 9 {
				grid = append(grid, cadcore.Vec3{X: float64(x), Y: float64(y), Z: float64(z)}.Scale(0.25))
			}
		}
	}
	for range 5000 {
		cloud = append(cloud, cadcore.Vec3{X: r.Float64(), Y: r.Float64() * 1e-3, Z: r.Float64()})
	}
	sets["sphere"], sets["grid"], sets["flat cloud"] = onSphere, grid, cloud
	for name, pts := range sets {
		tris, err := cadcore.QuickHull(pts)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		m := cadcore.NewPolyMesh()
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
	if _, err := cadcore.QuickHull([]cadcore.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0.5, Y: 0.5, Z: 0}}); err != cadcore.ErrFlatHull {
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

// TestQuickHullDense hulls 40,000 points of an ellipsoid, all of them corners, around 60,000 inside it, which takes over two minutes when each corner looks at every face or each inner point at every face.
func TestQuickHullDense(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 4))
	pts := make([]cadcore.Vec3, 100000)
	for i := range pts {
		v := cadcore.Vec3{X: r.NormFloat64(), Y: r.NormFloat64(), Z: r.NormFloat64()}.Norm()
		if i%5 >= 2 {
			v = v.Scale(0.999 * math.Cbrt(r.Float64()))
		}
		pts[i] = cadcore.Vec3{X: 2 * v.X, Y: v.Y, Z: 0.5 * v.Z}
	}
	tris, err := cadcore.QuickHull(pts)
	if err != nil {
		t.Fatal(err)
	}
	corners := hullCorners(tris)
	volume := 0.0
	for _, tr := range tris {
		volume += pts[tr[0]].Dot(pts[tr[1]].Cross(pts[tr[2]])) / 6
	}
	within(t, "ellipsoid hull volume", volume, 4*math.Pi/3, 1e-3)
	if len(tris) != 2*len(corners)-4 {
		t.Errorf("%d triangles on %d corners do not close the hull", len(tris), len(corners))
	}
	if len(corners) < 39900 {
		t.Errorf("hull has %d corners, want nearly all of the 40000 on the ellipsoid", len(corners))
	}
	for k := 0; k < len(tris); k += 50 {
		a, b, c := pts[tris[k][0]], pts[tris[k][1]], pts[tris[k][2]]
		n := b.Sub(a).Cross(c.Sub(a)).Norm()
		for _, p := range pts {
			if d := n.Dot(p.Sub(a)); d > 1e-9 {
				t.Fatalf("point %v lies %g outside a face", p, d)
			}
		}
	}
}

// TestQuickHullObliqueCuts hulls the parts of a slanting torus, in single precision as in a model file, below oblique planes, cut triangle by triangle, so that every rim point comes twice, a rounding apart, and all are on one plane but for theirs. A corner on the wrong side of a sliver between such points once folded the hull over itself, up to twice its volume.
func TestQuickHullObliqueCuts(t *testing.T) {
	const around, tube = 60, 20
	at := func(i, j int) cadcore.Vec3 {
		a, b := 2*math.Pi*float64(i%around)/around, 2*math.Pi*float64(j%tube)/tube
		r, y := 1+0.3*math.Cos(b), 0.3*math.Sin(b)
		sin, cos := math.Sincos(0.35)
		return cadcore.Vec3{X: float64(float32(r * math.Cos(a))), Y: float64(float32(y*cos - r*math.Sin(a)*sin)), Z: float64(float32(y*sin + r*math.Sin(a)*cos))}
	}
	var torus [][3]cadcore.Vec3
	for i := range around {
		for j := range tube {
			a, b, c, d := at(i, j), at(i+1, j), at(i+1, j+1), at(i, j+1)
			torus = append(torus, [3]cadcore.Vec3{a, b, c}, [3]cadcore.Vec3{a, c, d})
		}
	}
	r := rand.New(rand.NewPCG(5, 6))
	for range 30 {
		n := cadcore.Vec3{X: r.NormFloat64(), Y: r.NormFloat64(), Z: r.NormFloat64()}.Norm()
		d := r.Float64() - 0.5
		var pts []cadcore.Vec3
		for _, tr := range torus {
			for k, q := range tr {
				p := tr[(k+2)%3]
				dp, dq := d-p.Dot(n), d-q.Dot(n)
				if (dp < 0) != (dq < 0) {
					pts = append(pts, p.Lerp(q, dp/(dp-dq)))
				}
				if dq >= 0 {
					pts = append(pts, q)
				}
			}
		}
		tris, err := cadcore.QuickHull(pts)
		if err != nil {
			t.Fatal(err)
		}
		if corners := hullCorners(tris); len(tris) != 2*len(corners)-4 {
			t.Errorf("cut %v at %g: %d triangles on %d corners do not close the hull", n, d, len(tris), len(corners))
		}
		above := 0.0
		for _, tr := range tris {
			a, b, c := pts[tr[0]], pts[tr[1]], pts[tr[2]]
			cross := b.Sub(a).Cross(c.Sub(a))
			if cross.Len() < 1e-6 {
				continue
			}
			for _, p := range pts {
				above = max(above, cross.Norm().Dot(p.Sub(a)))
			}
		}
		if above > 1e-6 {
			t.Errorf("cut %v at %g: a point lies %g outside a face of its hull", n, d, above)
		}
	}
}
