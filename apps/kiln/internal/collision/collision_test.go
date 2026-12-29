package collision

import (
	"math"
	"reflect"
	"runtime"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cad/cadcore"
)

// lBracket is an L-shaped prism: two 2 x 0.5 arms joined at the origin, 1 deep.
func lBracket(t *testing.T) [][3]cadcore.Vec3 {
	t.Helper()
	m, err := cadcore.Extrude2D([]cadcore.Vec2{{X: 0, Y: 0}, {X: 2, Y: 0}, {X: 2, Y: 0.5}, {X: 0.5, Y: 0.5}, {X: 0.5, Y: 2}, {X: 0, Y: 2}}, nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	return m.Triangles()
}

// cup is an open-topped cylinder cup: outer radius 1, wall 0.1, base 0.15, 1.5 tall.
func cup(t *testing.T) [][3]cadcore.Vec3 {
	t.Helper()
	m, err := cadcore.Revolve([]cadcore.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1.5}, {X: 0.9, Y: 1.5}, {X: 0.9, Y: 0.15}, {X: 0, Y: 0.15}}, 32, 0)
	if err != nil {
		t.Fatal(err)
	}
	return m.Triangles()
}

func cube(c cadcore.Vec3, h float64) [][3]cadcore.Vec3 {
	s := Shape{Kind: Box, Center: c, Axes: [3]cadcore.Vec3{{X: 1}, {Y: 1}, {Z: 1}}, Half: cadcore.Vec3{X: h, Y: h, Z: h}}
	v, tr := s.Mesh()
	out := make([][3]cadcore.Vec3, len(tr))
	for i, t := range tr {
		out[i] = [3]cadcore.Vec3{v[t[0]], v[t[1]], v[t[2]]}
	}
	return out
}

func TestVoxelizeVolume(t *testing.T) {
	tris := lBracket(t)
	bb := cadcore.EmptyBBox()
	for _, tr := range tris {
		for _, v := range tr {
			bb.Expand(v)
		}
	}
	g := voxelize(tris, bb, 64)
	got := float64(g.count([3]int{}, g.n)) * g.voxelVolume()
	if want := 1.75; math.Abs(got-want) > 0.02*want {
		t.Errorf("voxel volume = %g, want %g", got, want)
	}
}

func TestFitShapes(t *testing.T) {
	// A unit cube turned 30 degrees about Y and lifted.
	rot := func(p cadcore.Vec3) cadcore.Vec3 {
		c, s := math.Cos(math.Pi/6), math.Sin(math.Pi/6)
		return cadcore.Vec3{X: c*p.X + s*p.Z, Y: p.Y + 3, Z: -s*p.X + c*p.Z}
	}
	var tris [][3]cadcore.Vec3
	for _, tr := range cube(cadcore.Vec3{}, 0.5) {
		tris = append(tris, [3]cadcore.Vec3{rot(tr[0]), rot(tr[1]), rot(tr[2])})
	}
	for _, mode := range []string{"hull", "box", "capsule"} {
		m, err := ParseMode(mode)
		if err != nil {
			t.Fatal(err)
		}
		shapes, err := Fit(tris, m)
		if err != nil {
			t.Fatalf("%s: %v", mode, err)
		}
		if len(shapes) != 1 {
			t.Fatalf("%s: %d shapes, want 1", mode, len(shapes))
		}
		cov := Measure(tris, shapes, 48)
		if cov.Covered < 0.999 {
			t.Errorf("%s covers %g of the cube, want all", mode, cov.Covered)
		}
		switch mode {
		case "hull", "box":
			if v := shapes[0].Volume(); math.Abs(v-1) > 1e-9 {
				t.Errorf("%s volume = %g, want 1", mode, v)
			}
		case "capsule":
			s := shapes[0]
			// The capsule's circle goes round the cube's square cross-section; its segment keeps the corners inside its caps.
			if s.Radius < math.Sqrt2/2-1e-9 || s.Radius > math.Sqrt2/2+1e-6 {
				t.Errorf("capsule radius = %g, want %g", s.Radius, math.Sqrt2/2)
			}
			if c := s.Center.Sub(cadcore.Vec3{Y: 3}).Len(); c > 1e-9 {
				t.Errorf("capsule centre is %g off the cube's", c)
			}
		}
	}
}

func TestDecomposeLBracket(t *testing.T) {
	tris := lBracket(t)
	shapes, err := Fit(tris, Mode{Kind: "decompose", Pieces: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(shapes) != 2 {
		t.Fatalf("L-bracket gave %d pieces, want 2", len(shapes))
	}
	cov := Measure(tris, shapes, 96)
	t.Logf("L-bracket: %d pieces, covered %.4f, excess %.4g m^3 (%.2f%% of %.4g), overshoot %.4g m", len(shapes), cov.Covered, cov.Excess, 100*cov.Excess/cov.MeshVolume, cov.MeshVolume, cov.Overshoot)
	if cov.Covered < 0.995 || cov.Excess > 0.01*cov.MeshVolume {
		t.Errorf("L-bracket pieces cover %g with excess %g of %g", cov.Covered, cov.Excess, cov.MeshVolume)
	}
	// One hull of the whole bracket wastes a quarter of its volume in the corner.
	one, _ := Fit(tris, Mode{Kind: "hull"})
	whole := Measure(tris, one, 96)
	if whole.Excess < 0.2*whole.MeshVolume {
		t.Errorf("a single hull's excess is %g of %g, want the corner's", whole.Excess, whole.MeshVolume)
	}
}

func TestDecomposeCup(t *testing.T) {
	tris := cup(t)
	shapes, err := Fit(tris, Mode{Kind: "decompose", Pieces: 32})
	if err != nil {
		t.Fatal(err)
	}
	if len(shapes) < 5 {
		t.Fatalf("cup gave %d pieces, want a base and several wall pieces", len(shapes))
	}
	for i, s := range shapes {
		if len(s.Verts) > MaxHullVertices {
			t.Errorf("piece %d has %d corners, more than %d", i, len(s.Verts), MaxHullVertices)
		}
	}
	cov := Measure(tris, shapes, 96)
	one, _ := Fit(tris, Mode{Kind: "hull"})
	whole := Measure(tris, one, 96)
	t.Logf("cup: %d pieces, covered %.4f, excess %.4g m^3 (%.1f%% of %.4g, single hull %.1f%%), overshoot %.4g m", len(shapes), cov.Covered, cov.Excess, 100*cov.Excess/cov.MeshVolume, cov.MeshVolume, 100*whole.Excess/whole.MeshVolume, cov.Overshoot)
	if cov.Covered < 0.99 {
		t.Errorf("cup pieces cover %g of it", cov.Covered)
	}
	// The cup's hollow is about 3.5 times the cup's own volume; the pieces must leave nearly all of it open.
	if cov.Excess > 0.15*cov.MeshVolume || cov.Excess > 0.05*whole.Excess {
		t.Errorf("cup pieces' excess is %g of %g (a single hull's: %g)", cov.Excess, cov.MeshVolume, whole.Excess)
	}
}

func TestDecomposeIsDeterministic(t *testing.T) {
	tris := cup(t)
	a, err := Fit(tris, Mode{Kind: "decompose", Pieces: 12})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Fit(tris, Mode{Kind: "decompose", Pieces: 12})
	if len(a) != len(b) {
		t.Fatalf("piece counts %d and %d", len(a), len(b))
	}
	for i := range a {
		if len(a[i].Verts) != len(b[i].Verts) {
			t.Fatalf("piece %d corner counts differ", i)
		}
		for j := range a[i].Verts {
			if a[i].Verts[j] != b[i].Verts[j] {
				t.Fatalf("piece %d corner %d differs", i, j)
			}
		}
	}
}

func TestDecomposeConvexIsOnePiece(t *testing.T) {
	shapes, err := Fit(cube(cadcore.Vec3{X: 1}, 0.5), Mode{Kind: "decompose", Pieces: 8})
	if err != nil {
		t.Fatal(err)
	}
	if len(shapes) != 1 {
		t.Errorf("a cube gave %d pieces, want 1", len(shapes))
	}
}

func TestCapHullKeepsLimit(t *testing.T) {
	// A fine sphere has far more than 256 hull corners.
	var pts []cadcore.Vec3
	for i := range 40 {
		th := math.Pi * (float64(i) + 0.5) / 40
		for j := range 40 {
			ph := 2 * math.Pi * float64(j) / 40
			pts = append(pts, cadcore.Vec3{X: math.Sin(th) * math.Cos(ph), Y: math.Cos(th), Z: math.Sin(th) * math.Sin(ph)})
		}
	}
	h, err := makeHull(pts)
	if err != nil {
		t.Fatal(err)
	}
	c, err := capHull(h, MaxHullVertices)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.verts) > MaxHullVertices || len(c.verts) < MaxHullVertices-8 {
		t.Errorf("capped hull has %d corners, want about %d", len(c.verts), MaxHullVertices)
	}
	if c.vol < 0.97*h.vol {
		t.Errorf("capped hull keeps %g of the volume", c.vol/h.vol)
	}
}

func TestParseMode(t *testing.T) {
	for in, want := range map[string]Mode{"hull": {Kind: "hull"}, "Box": {Kind: "box"}, "decompose": {Kind: "decompose", Pieces: DefaultPieces}, "decompose:4": {Kind: "decompose", Pieces: 4}, "bones": {Kind: "bones", Bone: Capsule}, "bones:box": {Kind: "bones", Bone: Box}} {
		got, err := ParseMode(in)
		if err != nil || got != want {
			t.Errorf("ParseMode(%q) = %+v, %v; want %+v", in, got, err, want)
		}
	}
	for _, bad := range []string{"", "sphere", "decompose:0", "decompose:65", "hull:2", "decompose:x", "bones:sphere"} {
		if _, err := ParseMode(bad); err == nil {
			t.Errorf("ParseMode(%q) succeeded", bad)
		}
	}
}

// TestClose joins two slabs a ball of radius 2 cannot pass between and leaves a wider gap open.
func TestClose(t *testing.T) {
	for _, c := range []struct {
		empty  int
		closed bool
	}{{1, true}, {3, true}, {5, false}} {
		n := [3]int{20 + c.empty, 12, 1}
		src := make([]bool, n[0]*n[1])
		for j := 2; j < 10; j++ {
			for i := 2; i < 10; i++ {
				src[i+n[0]*j] = true
				src[i+8+c.empty+n[0]*j] = true
			}
		}
		out := Close(src, n, 2)
		if mid := 10 + c.empty/2 + n[0]*6; out[mid] != c.closed {
			t.Errorf("%d empty cells: middle closed %v, want %v", c.empty, out[mid], c.closed)
		}
		for i, s := range src {
			if s && !out[i] {
				t.Fatalf("%d empty cells: closing cleared voxel %d", c.empty, i)
			}
		}
		if out[1+n[0]] {
			t.Errorf("%d empty cells: closing grew round a convex corner", c.empty)
		}
	}
}

// fourArms is a closed smooth body with four thick arms of different directions and lengths, about 4*segs*segs triangles.
func fourArms(segs int) [][3]cadcore.Vec3 {
	pt := func(i, j int) cadcore.Vec3 {
		lat, lon := math.Pi*float64(i)/float64(segs), math.Pi*float64(j%(2*segs))/float64(segs)
		u := cadcore.Vec3{X: math.Sin(lat) * math.Cos(lon), Y: math.Cos(lat), Z: -math.Sin(lat) * math.Sin(lon)}
		if i == 0 || i == segs {
			u = cadcore.Vec3{Y: math.Copysign(1, math.Cos(lat))}
		}
		r := 0.35
		for _, arm := range []cadcore.Vec3{{X: 1, Y: 0.1, Z: 0.2}, {X: -0.6, Y: 0.9, Z: 0.1}, {X: -0.3, Y: -0.5, Z: 0.8}, {X: 0.1, Y: -0.8, Z: -0.9}} {
			r += arm.Len() * math.Exp(14*(u.Dot(arm.Norm())-1))
		}
		return u.Scale(r)
	}
	var tris [][3]cadcore.Vec3
	for i := range segs {
		for j := range 2 * segs {
			a, b, c, d := pt(i, j), pt(i+1, j), pt(i+1, j+1), pt(i, j+1)
			if i < segs-1 {
				tris = append(tris, [3]cadcore.Vec3{a, b, c})
			}
			if i > 0 {
				tris = append(tris, [3]cadcore.Vec3{a, c, d})
			}
		}
	}
	return tris
}

// TestDecomposeDenseMesh decomposes a smooth body of 20,000 triangles, enough for the search to weigh the cuts by the farthest points of their sides instead of by exact hulls. The pieces must hold the body as those of the same one with 3,500 triangles do, whose cuts are weighed exactly, and be the same on one CPU core as on several.
func TestDecomposeDenseMesh(t *testing.T) {
	fit := func(tris [][3]cadcore.Vec3) []Shape {
		t.Helper()
		shapes, err := Fit(tris, Mode{Kind: "decompose", Pieces: 6})
		if err != nil {
			t.Fatal(err)
		}
		return shapes
	}
	coarse, dense := fourArms(30), fourArms(72)
	if 3*len(dense) < CutterMinCorners {
		t.Fatalf("%d triangles are too few to weigh cuts by farthest points", len(dense))
	}
	a, b := fit(coarse), fit(dense)
	ca, cb := Measure(coarse, a, 48), Measure(dense, b, 48)
	if len(a) != len(b) || cb.Covered < ca.Covered-0.015 || cb.Excess > ca.Excess+0.02*ca.MeshVolume {
		t.Errorf("%d pieces cover %g of the dense body with an excess of %g m³, %d cover %g of the coarse one with %g m³", len(b), cb.Covered, cb.Excess, len(a), ca.Covered, ca.Excess)
	}
	cores := runtime.GOMAXPROCS(1)
	serial := fit(dense)
	runtime.GOMAXPROCS(cores)
	if !reflect.DeepEqual(serial, b) {
		t.Error("the pieces depend on the number of CPU cores")
	}
}

// TestFitDenseMesh fits the single colliders to a mesh whose hull has more faces than fitBox tries: they must hold every vertex and be of nearly the volume of those around a coarse mesh of the same shape.
func TestFitDenseMesh(t *testing.T) {
	for _, kind := range []Kind{Box, Capsule, Sphere} {
		var volumes []float64
		for _, segs := range []int{30, 100} {
			var pts []cadcore.Vec3
			for _, tr := range fourArms(segs) {
				pts = append(pts, tr[:]...)
			}
			s, err := FitPoints(pts, kind)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range pts {
				if s.Contains(p) {
					continue
				}
				if q := s.Center.Add(p.Sub(s.Center).Scale(1 - 1e-9)); !s.Contains(q) {
					t.Fatalf("%s around %d segments leaves %v out", kind, segs, p)
				}
			}
			volumes = append(volumes, s.Volume())
		}
		if math.Abs(volumes[1]/volumes[0]-1) > 0.05 {
			t.Errorf("%s: %g m³ around the dense body, %g around the coarse one", kind, volumes[1], volumes[0])
		}
	}
}
