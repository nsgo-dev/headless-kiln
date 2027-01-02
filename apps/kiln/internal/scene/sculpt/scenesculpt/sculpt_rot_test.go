package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
)

// TestSculptRotationMatchesSceneObjects holds a primitive's rot to the rotation NSGo Game gives a scene object's rotX, rotY and rotZ, and requires the matrix to be orthonormal, so a rotated primitive's distance is still a distance.
func TestSculptRotationMatchesSceneObjects(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	for range 50 {
		r := [3]float64{(rng.Float64()*2 - 1) * math.Pi, (rng.Float64()*2 - 1) * math.Pi, (rng.Float64()*2 - 1) * math.Pi}
		m := SculptRotation(r)
		q := sceneformat.ObjectLocalTransform3D(&sceneformat.ObjectDoc{RotX: float32(r[0]), RotY: float32(r[1]), RotZ: float32(r[2])}).Rot
		for _, v := range [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {0.3, -0.7, 0.2}} {
			want := q.RotateVec3(math3d.Vec3{X: float32(v[0]), Y: float32(v[1]), Z: float32(v[2])})
			got := RotateAbout(m, [3]float64{}, v)
			if math.Abs(got[0]-float64(want.X)) > 1e-6 || math.Abs(got[1]-float64(want.Y)) > 1e-6 || math.Abs(got[2]-float64(want.Z)) > 1e-6 {
				t.Fatalf("rot %v turns %v to %v, the scene object rotation to %v", r, v, got, want)
			}
		}
		for i := range 3 {
			for j := range 3 {
				dot := m[0][i]*m[0][j] + m[1][i]*m[1][j] + m[2][i]*m[2][j]
				want := 0.0
				if i == j {
					want = 1
				}
				if math.Abs(dot-want) > 1e-12 {
					t.Fatalf("rot %v: columns %d and %d have dot %v, want %v", r, i, j, dot, want)
				}
			}
		}
	}
}

// TestRowsRunRoundTheAxis checks the frame plaits and weaves lie in: its third axis is what the shape is round about, up where that could be either, and it turns with the shape.
func TestRowsRunRoundTheAxis(t *testing.T) {
	tipped := SculptRotation([3]float64{math.Pi / 2, 0, 0})
	for _, c := range []struct {
		name string
		prim CompiledPrim
		axis [3]float64
		half [2]float64
	}{
		{"a brim", CompiledPrim{Shape: "ellipsoid", Radii: [3]float64{0.243, 0.06, 0.236}}, [3]float64{0, 1, 0}, [2]float64{0.236, 0.243}},
		{"an oval basket", CompiledPrim{Shape: "ellipsoid", Radii: [3]float64{0.3, 0.15, 0.2}}, [3]float64{0, 1, 0}, [2]float64{0.2, 0.3}},
		{"a long roll", CompiledPrim{Shape: "ellipsoid", Radii: [3]float64{0.5, 0.1, 0.1}}, [3]float64{1, 0, 0}, [2]float64{0.1, 0.1}},
		{"a tipped ball", CompiledPrim{Shape: "sphere", R1: 0.1, Rotated: true, Rot: tipped}, [3]float64{0, 0, 1}, [2]float64{0.1, 0.1}},
		{"a strap", CompiledPrim{Shape: "capsule", A: [3]float64{0, 0, 0}, B: [3]float64{0, 0, 1}, R1: 0.1, R2: 0.2}, [3]float64{0, 0, 1}, [2]float64{0.2, 0.2}},
		{"a rim", CompiledPrim{Shape: "torus", R1: 0.3, R2: 0.02}, [3]float64{1, 0, 0}, [2]float64{0.02, 0.02}},
	} {
		// The point lies towards +Z, where a rim about +Y runs along +X.
		g, shape := c.prim.Rows(0, 0.01, 0.31)
		for a := range 3 {
			if math.Abs(g.Axes[2][a]-c.axis[a]) > 1e-9 {
				t.Errorf("%s: rows about %.2f, want %.0f", c.name, g.Axes[2], c.axis)
				break
			}
		}
		if shape.Half != c.half {
			t.Errorf("%s: %v across, want %v", c.name, shape.Half, c.half)
		}
		if c.name == "a rim" && (math.Abs(g.Q[0]-0.01) > 1e-9 || math.Abs(g.Q[1]-0.01) > 1e-9 && math.Abs(g.Q[1]+0.01) > 1e-9) {
			t.Errorf("a rim: the point is %v off the ring, want 0.01 out and 0.01 up", g.Q)
		}
	}
}
