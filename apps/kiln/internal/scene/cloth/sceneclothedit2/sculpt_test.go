package sceneclothedit2

import (
	"math"
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sceneparams"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/scenesculpt"
)

// TestBuildSculptMeshRandomClosed builds many random sculpts, as a fuzzer would, and requires every surface that comes out to be closed and manifold: BuildSculptMesh rejects one with open or non-manifold edges, which an oscillating checkerboard-face resolver or a grid clipping the surface produced.
func TestBuildSculptMeshRandomClosed(t *testing.T) {
	checkRandomSculptsClosed(t, rand.New(rand.NewPCG(7, 11)), false)
}

// TestBuildSculptMeshRandomRotatedClosed does the same with every primitive rotated at random, so a rotated primitive the sampling grid clips, or a rotation that stretches the field, shows up as an open surface.
func TestBuildSculptMeshRandomRotatedClosed(t *testing.T) {
	checkRandomSculptsClosed(t, rand.New(rand.NewPCG(37, 41)), true)
}

// checkRandomSculptsClosed builds 160 random sculpts from rng, each primitive with a random rot when rotate is set, and requires every surface that comes out to be closed and manifold.
func checkRandomSculptsClosed(t *testing.T, rng *rand.Rand, rotate bool) {
	t.Helper()
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	v3 := func() [3]float64 { return [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)} }
	shapes := []string{"sphere", "ellipsoid", "capsule", "box", "torus"}
	ops := []string{"union", "union", "subtract", "intersect"}
	built := 0
	for n := range 160 {
		doc := scenesculpt.SculptDoc{
			Version:    scenesculpt.SculptVersion,
			Resolution: []int{12, 16, 24, 32}[rng.IntN(4)],
			Smoothness: []float64{0, 0.01, 0.05, 0.1}[rng.IntN(4)],
		}
		if rng.Float64() < 0.3 {
			doc.Mirror = []string{"x", "y", "z"}[rng.IntN(3)]
		}
		for i := range 2 + rng.IntN(7) {
			p := scenesculpt.SculptPrimitive{Shape: shapes[rng.IntN(len(shapes))], Op: "union"}
			if i > 0 {
				p.Op = ops[rng.IntN(len(ops))]
			}
			switch p.Shape {
			case "sphere":
				p.Pos, p.Radius = v3(), u(0.02, 0.6)
			case "ellipsoid":
				p.Pos, p.Radii = v3(), [3]float64{u(0.02, 0.6), u(0.02, 0.6), u(0.02, 0.6)}
			case "capsule":
				p.A, p.B, p.Radius, p.RadiusB = v3(), v3(), u(0.01, 0.3), u(0, 0.3)
			case "box":
				p.Pos, p.Size, p.Round = v3(), [3]float64{u(0.02, 1), u(0.02, 1), u(0.02, 1)}, u(0, 0.1)
			case "torus":
				p.Pos, p.Radius, p.TubeRadius = v3(), u(0.1, 0.6), u(0.01, 0.2)
			}
			if rotate {
				p.Rot = [3]float64{u(-math.Pi, math.Pi), u(-math.Pi, math.Pi), u(-math.Pi, math.Pi)}
			}
			doc.Primitives = append(doc.Primitives, p)
		}
		mesh, _, err := BuildSculptMesh(&doc, 0)
		switch {
		case err == nil:
			built++
			if b, nm := scenesculpt.CountOpenEdges(mesh.Indices); b != 0 || nm != 0 {
				t.Errorf("sculpt %d: %d boundary and %d non-manifold edges", n, b, nm)
			}
		case strings.Contains(err.Error(), "empty surface"), strings.Contains(err.Error(), "zero triangles"):
			// Subtract and intersect can legitimately leave nothing.
		default:
			t.Errorf("sculpt %d (%+v): %v", n, doc, err)
		}
	}
	if built < 60 {
		t.Errorf("only %d of 160 random sculpts built a surface, too few to exercise extraction", built)
	}
}

// TestSculptEnvelopeWeightsContinuous checks that envelope weights change continuously where a point leaves the radius of the only bone in range: crossing it in 0.1 mm steps never moves a weight by more than 0.005, where a switch from Hermite weights to inverse-square weights once jumped by about 0.38.
func TestSculptEnvelopeWeightsContinuous(t *testing.T) {
	blend := 0.07
	f, err := CompileSculpt(&scenesculpt.SculptDoc{
		Version: 1, Name: "blob", Resolution: 24, SkinBlend: &blend,
		Bones: []scenesculpt.SculptBone{
			{Name: "a", Head: [3]float64{0, -0.05, 0}, Tail: [3]float64{0, 0.05, 0}},
			{Name: "b", Head: [3]float64{0.6, 0, 0}, Tail: [3]float64{0.7, 0, 0}},
		},
		Primitives: []scenesculpt.SculptPrimitive{{Shape: "sphere", Radius: 0.3}},
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	env, dists := make([]float64, 2), make([]float64, 2)
	// The point moves from inside bone a's 0.28 m radius to outside it, along a line away from b's radius.
	prev := -1.0
	for x := 0.2; x < 0.36; x += 1e-4 {
		f.envelopeWeights([3]float64{x, 0.15, 0}, env, dists)
		if s := env[0] + env[1]; math.Abs(s-1) > 1e-9 {
			t.Fatalf("at x %v weights %v sum to %v", x, env, s)
		}
		if prev >= 0 && math.Abs(env[0]-prev) > 0.005 {
			t.Fatalf("at x %v (distance to a %v) bone a's weight jumps from %v to %v", x, dists[0], prev, env[0])
		}
		prev = env[0]
	}
	// Deep inside a's radius, a still dominates.
	f.envelopeWeights([3]float64{0.05, 0, 0}, env, dists)
	if env[0] < 0.99 {
		t.Errorf("near bone a its envelope weight is %v, want >= 0.99", env[0])
	}
}

// TestSculptPBRFieldValidation checks invalid AO/ORM YAML field values fail cleanly with field paths.
func TestSculptPBRFieldValidation(t *testing.T) {
	cases := []struct {
		name  string
		extra string
	}{
		{"negative aoRadius", "aoRadius: -0.1"},
		{"zero aoRadius", "aoRadius: 0"},
		{"aoStrength > 1", "aoStrength: 1.5"},
		{"aoDarken < 0", "aoDarken: -0.2"},
		{"curvatureRoughness > 1", "curvatureRoughness: 1.2"},
		{"material aoDarken > 1", "materials:\n  - name: m\n    aoDarken: 1.1"},
		{"material curvatureRoughness < -1", "materials:\n  - name: m\n    curvatureRoughness: -1.5"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			yml := "version: 1\n" + tc.extra + "\nprimitives:\n  - shape: sphere\n    radius: 0.2\n"
			doc, diags := sceneparams.ParseSculpt("bad.sculpt.yaml", []byte(yml))
			if len(diags) > 0 {
				t.Fatalf("unexpected parse diag: %v", diags)
			}
			if _, err := CompileSculpt(doc, 0); err == nil {
				t.Fatalf("expected CompileSculpt error for %s", tc.name)
			}
		})
	}
}
