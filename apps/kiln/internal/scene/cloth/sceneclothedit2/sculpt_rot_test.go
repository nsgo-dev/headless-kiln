package sceneclothedit2

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// singlePrimField compiles a sculpt of the one primitive p, with no blend.
func singlePrimField(t *testing.T, p scenesculpt.SculptPrimitive) *SculptField {
	t.Helper()
	f, err := CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 24, Primitives: []scenesculpt.SculptPrimitive{p}}, 0)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// TestSculptRotatedFieldValues checks the distance of a rotated box, ellipsoid, capsule and torus at points whose distance is known, including a rotation about two axes that tells Rz * Ry * Rx from other orders.
func TestSculptRotatedFieldValues(t *testing.T) {
	h := math.Pi / 2
	cases := []struct {
		name string
		p    scenesculpt.SculptPrimitive
		pts  [][4]float64 // x, y, z and the distance there
	}{
		// rot [pi/2, pi/2, 0] is Ry(pi/2) * Rx(pi/2): the box's own x turns to world -z, its y to world x and its z to world -y, so its half-extents become 0.5 along x, 0.1 along y and 1 along z. Rx * Ry would leave the long side along y.
		{"box", scenesculpt.SculptPrimitive{Shape: "box", Size: [3]float64{2, 1, 0.2}, Rot: [3]float64{h, h, 0}}, [][4]float64{
			{0, 0, 1.5, 0.5}, {0, 0, -1.5, 0.5}, {0, 0, 0.9, -0.1}, {0.7, 0, 0, 0.2}, {0, 0.3, 0, 0.2}, {0, 1.2, 0, 1.1}, {0.5, 0.1, 1, 0},
		}},
		{"rounded box", scenesculpt.SculptPrimitive{Shape: "box", Pos: [3]float64{1, 2, 3}, Size: [3]float64{2, 1, 0.2}, Round: 0.05, Rot: [3]float64{h, h, 0}}, [][4]float64{
			{1, 2, 4.5, 0.45}, {1.7, 2, 3, 0.15},
		}},
		// rot [0, 0, pi/2] turns the ellipsoid's long x half-axis to world y.
		{"ellipsoid", scenesculpt.SculptPrimitive{Shape: "ellipsoid", Pos: [3]float64{0, 1, 0}, Radii: [3]float64{0.6, 0.2, 0.1}, Rot: [3]float64{0, 0, h}}, [][4]float64{
			{0, 1.6, 0, 0}, {0, 0.4, 0, 0}, {0.2, 1, 0, 0}, {0, 1, 0.1, 0}, {0, 1.8, 0, 0.2}, {0.4, 1, 0, 0.2}, {0, 1, 0.3, 0.2},
		}},
		// A capsule turns about the midpoint of a and b: from x 1 to 2 it turns to x 1.5, y -0.5 to 0.5.
		{"capsule", scenesculpt.SculptPrimitive{Shape: "capsule", A: [3]float64{1, 0, 0}, B: [3]float64{2, 0, 0}, Radius: 0.1, Rot: [3]float64{0, 0, h}}, [][4]float64{
			{1.5, 0.7, 0, 0.1}, {1.5, -0.7, 0, 0.1}, {1.5, 0, 0.3, 0.2}, {2, 0, 0, 0.4}, {1, 0, 0, 0.4}, {1.5, 0.45, 0, -0.1},
		}},
		// rot [pi/2, 0, 0] turns the torus's axis from y to z, so its ring lies in the XY plane.
		{"torus", scenesculpt.SculptPrimitive{Shape: "torus", Radius: 0.5, TubeRadius: 0.1, Rot: [3]float64{h, 0, 0}}, [][4]float64{
			{0, 0.5, 0, -0.1}, {-0.5, 0, 0, -0.1}, {0, 0, 0.5, math.Sqrt(0.5) - 0.1}, {0, 0.8, 0, 0.2}, {0, 0.5, 0.2, 0.1},
		}},
		// A sphere is the same whatever its rotation.
		{"sphere", scenesculpt.SculptPrimitive{Shape: "sphere", Pos: [3]float64{0.2, 0, 0}, Radius: 0.3, Rot: [3]float64{0.4, 1.1, -0.3}}, [][4]float64{
			{0.2, 0, 0, -0.3}, {0.7, 0, 0, 0.2}, {0.2, 0.3, 0, 0},
		}},
	}
	for _, c := range cases {
		f := singlePrimField(t, c.p)
		for _, pt := range c.pts {
			if got := f.SDF(pt[0], pt[1], pt[2]); math.Abs(got-pt[3]) > 1e-6 {
				t.Errorf("%s: distance at (%v, %v, %v) = %v, want %v", c.name, pt[0], pt[1], pt[2], got, pt[3])
			}
		}
	}
}

// TestSculptRotatedDistanceIsExact checks at random points that a rotated primitive's distance is the unrotated primitive's distance at the point turned back, so rotation neither stretches nor shrinks the field and it stays a bound wherever the unrotated one is.
func TestSculptRotatedDistanceIsExact(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 17))
	u := func() float64 { return rng.Float64()*2 - 1 }
	rot := [3]float64{0.7, -1.3, 2.1}
	m := scenesculpt.SculptRotation(rot)
	pos := [3]float64{0.3, -0.2, 0.5}
	for _, p := range []scenesculpt.SculptPrimitive{
		{Shape: "box", Pos: pos, Size: [3]float64{0.8, 0.3, 0.5}, Round: 0.04},
		{Shape: "ellipsoid", Pos: pos, Radii: [3]float64{0.6, 0.25, 0.4}},
		{Shape: "torus", Pos: pos, Radius: 0.4, TubeRadius: 0.1},
		{Shape: "capsule", A: [3]float64{-0.2, 0.1, 0.3}, B: [3]float64{0.6, -0.3, 0.1}, Radius: 0.1},
	} {
		plain := singlePrimField(t, p)
		p.Rot = rot
		turned := singlePrimField(t, p)
		pivot := pos
		if p.Shape == "capsule" {
			pivot = [3]float64{(p.A[0] + p.B[0]) / 2, (p.A[1] + p.B[1]) / 2, (p.A[2] + p.B[2]) / 2}
		}
		for range 200 {
			q := [3]float64{u(), u(), u()}
			// back is q turned by the inverse rotation (the transpose) about the pivot.
			d := [3]float64{q[0] - pivot[0], q[1] - pivot[1], q[2] - pivot[2]}
			var back [3]float64
			for i := range 3 {
				back[i] = pivot[i] + m[0][i]*d[0] + m[1][i]*d[1] + m[2][i]*d[2]
			}
			got, want := turned.SDF(q[0], q[1], q[2]), plain.SDF(back[0], back[1], back[2])
			if math.Abs(got-want) > 1e-9 {
				t.Fatalf("%s: rotated distance at %v = %v, unrotated at %v = %v", p.Shape, q, got, back, want)
			}
		}
	}
}

// TestSculptMirrorReflectsRotation checks that a mirrored rotated primitive's reflection is the primitive reflected with its rotation: across the plane normal to an axis the rotations about the other two axes change sign, so the mirrored field equals the primitive plus an explicit copy at the reflected position with those angles negated.
func TestSculptMirrorReflectsRotation(t *testing.T) {
	rng := rand.New(rand.NewPCG(19, 23))
	u := func() float64 { return rng.Float64()*2 - 1 }
	off := false
	zero := 0.0
	rot := [3]float64{0.3, 0.5, 0.7}
	for ax, axis := range []string{"x", "y", "z"} {
		for _, p := range []scenesculpt.SculptPrimitive{
			{Shape: "box", Pos: [3]float64{0.5, 0.2, 0.1}, Size: [3]float64{0.6, 0.2, 0.1}, Rot: rot},
			{Shape: "ellipsoid", Pos: [3]float64{0.4, 0.3, -0.2}, Radii: [3]float64{0.3, 0.1, 0.15}, Rot: rot},
			{Shape: "torus", Pos: [3]float64{0.5, 0.4, 0.3}, Radius: 0.2, TubeRadius: 0.05, Rot: rot},
			{Shape: "capsule", A: [3]float64{0.3, 0.2, 0.1}, B: [3]float64{0.7, 0.4, -0.1}, Radius: 0.06, Rot: rot},
		} {
			mirrored, err := CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 24, Mirror: axis, Primitives: []scenesculpt.SculptPrimitive{p}}, 0)
			if err != nil {
				t.Fatal(err)
			}
			refl := p
			refl.Mirror, refl.K = &off, &zero
			refl.Pos[ax], refl.A[ax], refl.B[ax] = -p.Pos[ax], -p.A[ax], -p.B[ax]
			for c := range 3 {
				if c != ax {
					refl.Rot[c] = -p.Rot[c]
				}
			}
			single := p
			single.Mirror = &off
			explicit, err := CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 24, Primitives: []scenesculpt.SculptPrimitive{single, refl}}, 0)
			if err != nil {
				t.Fatal(err)
			}
			for range 200 {
				q := [3]float64{u(), u(), u()}
				if got, want := mirrored.SDF(q[0], q[1], q[2]), explicit.SDF(q[0], q[1], q[2]); math.Abs(got-want) > 1e-6 {
					t.Fatalf("mirror %s %s: distance at %v = %v, explicit reflection gives %v", axis, p.Shape, q, got, want)
				}
			}
		}
	}
}

// TestSculptRotatedBounds requires each rotated primitive's bounds to hold every point of its solid and to be tight: brute-force sampling of the solid reaches every face of the box to within a sample spacing.
func TestSculptRotatedBounds(t *testing.T) {
	rng := rand.New(rand.NewPCG(29, 31))
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	for n := range 24 {
		p := scenesculpt.SculptPrimitive{Shape: []string{"ellipsoid", "box", "torus", "capsule"}[n%4], Pos: [3]float64{u(-0.3, 0.3), u(-0.3, 0.3), u(-0.3, 0.3)},
			Rot: [3]float64{u(-math.Pi, math.Pi), u(-math.Pi, math.Pi), u(-math.Pi, math.Pi)}}
		switch p.Shape {
		case "ellipsoid":
			p.Radii = [3]float64{u(0.1, 0.6), u(0.05, 0.3), u(0.05, 0.3)}
		case "box":
			p.Size, p.Round = [3]float64{u(0.2, 1), u(0.05, 0.4), u(0.05, 0.4)}, u(0, 0.05)
		case "torus":
			p.Radius, p.TubeRadius = u(0.2, 0.5), u(0.03, 0.15)
		case "capsule":
			p.A, p.B, p.Radius = [3]float64{u(-0.4, 0), u(-0.4, 0), u(-0.4, 0)}, [3]float64{u(0, 0.4), u(0, 0.4), u(0, 0.4)}, u(0.05, 0.2)
		}
		f := singlePrimField(t, p)
		lo, hi := scenesculpt.PrimBounds(&f.Prims[0])
		const steps = 72
		step := 0.0
		for c := range 3 {
			step = math.Max(step, (hi[c]-lo[c])/steps)
		}
		// Sample a box one step larger than the bounds on every side, so a solid that leaks past them is caught.
		inLo := [3]float64{math.Inf(1), math.Inf(1), math.Inf(1)}
		inHi := [3]float64{math.Inf(-1), math.Inf(-1), math.Inf(-1)}
		for i := 0; i <= steps+2; i++ {
			x := lo[0] - step + float64(i)*(hi[0]-lo[0]+2*step)/float64(steps+2)
			for j := 0; j <= steps+2; j++ {
				y := lo[1] - step + float64(j)*(hi[1]-lo[1]+2*step)/float64(steps+2)
				for k := 0; k <= steps+2; k++ {
					z := lo[2] - step + float64(k)*(hi[2]-lo[2]+2*step)/float64(steps+2)
					if scenesculpt.EvalPrim(&f.Prims[0], x, y, z) > 0 {
						continue
					}
					for c, v := range [3]float64{x, y, z} {
						inLo[c], inHi[c] = math.Min(inLo[c], v), math.Max(inHi[c], v)
					}
				}
			}
		}
		for c := range 3 {
			if inLo[c] < lo[c]-1e-9 || inHi[c] > hi[c]+1e-9 {
				t.Errorf("%s %d axis %d: solid spans [%v, %v], outside its bounds [%v, %v]", p.Shape, n, c, inLo[c], inHi[c], lo[c], hi[c])
			}
			if inLo[c]-lo[c] > 2*step || hi[c]-inHi[c] > 2*step {
				t.Errorf("%s %d axis %d: solid spans [%v, %v], bounds [%v, %v] are loose by more than two samples (%v)", p.Shape, n, c, inLo[c], inHi[c], lo[c], hi[c], step)
			}
		}
		// The sampling grid must leave the whole surface inside: every node on its outer faces is outside the solid.
		for i := 0; i <= f.Nx; i++ {
			for j := 0; j <= f.Ny; j++ {
				for k := 0; k <= f.Nz; k++ {
					if i != 0 && i != f.Nx && j != 0 && j != f.Ny && k != 0 && k != f.Nz {
						continue
					}
					if d := f.SDF(f.GridCoord(0, i), f.GridCoord(1, j), f.GridCoord(2, k)); d <= 0 {
						t.Fatalf("%s %d: grid node (%d, %d, %d) on the grid's boundary is inside the solid (%v)", p.Shape, n, i, j, k, d)
					}
				}
			}
		}
	}
}

// TestSculptRotErrors checks that a rot that is not finite is an error on its key.
func TestSculptRotErrors(t *testing.T) {
	_, err := CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Primitives: []scenesculpt.SculptPrimitive{
		{Shape: "box", Size: [3]float64{1, 1, 1}, Rot: [3]float64{0, math.NaN(), 0}},
	}}, 0)
	fe, ok := err.(*scenesculpt.SculptFieldError)
	if !ok || fe.Field != "primitives[0].rot" {
		t.Fatalf("err = %v, want a field error on primitives[0].rot", err)
	}
}

// TestSculptRotHugeAngles holds a finite rot beyond the float32 range, which once narrowed to an infinity and left the primitive NaN and the sculpt an empty surface: the angle is reduced first, so the primitive turns by its remainder modulo a full turn.
func TestSculptRotHugeAngles(t *testing.T) {
	for _, r := range [][3]float64{{1e39, 0, 0}, {0, 0, 1e300}, {3.5e38, -1e39, 2e38}} {
		m := scenesculpt.SculptRotation(r)
		want := scenesculpt.SculptRotation([3]float64{math.Remainder(r[0], 2*math.Pi), math.Remainder(r[1], 2*math.Pi), math.Remainder(r[2], 2*math.Pi)})
		for i := range 3 {
			for j := range 3 {
				if math.IsNaN(m[i][j]) || math.Abs(m[i][j]-want[i][j]) > 1e-12 {
					t.Fatalf("rot %v: matrix %v, want %v", r, m, want)
				}
			}
		}
		for _, p := range []scenesculpt.SculptPrimitive{
			{Shape: "box", Size: [3]float64{1, 0.6, 0.4}, Rot: r},
			{Shape: "ellipsoid", Radii: [3]float64{0.5, 0.3, 0.2}, Rot: r},
			{Shape: "torus", Radius: 0.4, TubeRadius: 0.1, Rot: r},
			{Shape: "capsule", A: [3]float64{-0.4, 0, 0}, B: [3]float64{0.4, 0, 0}, Radius: 0.15, Rot: r},
		} {
			mesh, _, err := BuildSculptMesh(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 24, Primitives: []scenesculpt.SculptPrimitive{p}}, 0)
			if err != nil {
				t.Fatalf("%s rot %v: %v", p.Shape, r, err)
			}
			if len(mesh.Indices) == 0 {
				t.Fatalf("%s rot %v: empty mesh", p.Shape, r)
			}
		}
	}
}

// TestSculptMirrorCentredRotation pins what docs/public/en/authoring.md promises for a primitive centred on the mirror plane: a turn about the mirror axis keeps it whole, while a turn about another axis joins it with its reflection as a cross, which mirror: false avoids.
func TestSculptMirrorCentredRotation(t *testing.T) {
	off := false
	build := func(rot [3]float64, mirror *bool) *SculptField {
		f, err := CompileSculpt(&scenesculpt.SculptDoc{Version: scenesculpt.SculptVersion, Resolution: 24, Mirror: "x", Primitives: []scenesculpt.SculptPrimitive{
			{Shape: "ellipsoid", Radii: [3]float64{0.5, 0.1, 0.1}, Rot: rot, Mirror: mirror},
		}}, 0)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}
	// Turned about X, the mirror axis, the reflection is the primitive itself.
	nod := [3]float64{0.5, 0, 0}
	mirrored, single := build(nod, nil), build(nod, &off)
	rng := rand.New(rand.NewPCG(37, 41))
	for range 200 {
		q := [3]float64{rng.Float64()*2 - 1, rng.Float64()*2 - 1, rng.Float64()*2 - 1}
		if got, want := mirrored.SDF(q[0], q[1], q[2]), single.SDF(q[0], q[1], q[2]); math.Abs(got-want) > 1e-9 {
			t.Fatalf("nod about x: mirrored distance at %v = %v, unmirrored %v", q, got, want)
		}
	}
	// Turned about Z, a point on the reflected axis is inside the mirrored solid and outside the one kept off the mirror.
	roll := [3]float64{0, 0, 0.5}
	q := [3]float64{0.4 * math.Cos(0.5), -0.4 * math.Sin(0.5), 0}
	if d := build(roll, nil).SDF(q[0], q[1], q[2]); d >= 0 {
		t.Fatalf("roll about z: mirrored distance on the reflected axis = %v, want inside (a cross)", d)
	}
	if d := build(roll, &off).SDF(q[0], q[1], q[2]); d <= 0 {
		t.Fatalf("roll about z with mirror: false: distance on the reflected axis = %v, want outside", d)
	}
}
