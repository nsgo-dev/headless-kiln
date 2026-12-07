package scene

import (
	"math/rand/v2"
	"strings"
	"testing"
)

// TestBuildSculptMeshRandomClosed builds many random sculpts, as a fuzzer would, and requires every surface that comes out to be closed and manifold: BuildSculptMesh rejects one with open or non-manifold edges, which an oscillating checkerboard-face resolver or a grid clipping the surface produced.
func TestBuildSculptMeshRandomClosed(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	u := func(lo, hi float64) float64 { return lo + (hi-lo)*rng.Float64() }
	v3 := func() [3]float64 { return [3]float64{u(-1, 1), u(-1, 1), u(-1, 1)} }
	shapes := []string{"sphere", "ellipsoid", "capsule", "box", "torus"}
	ops := []string{"union", "union", "subtract", "intersect"}
	built := 0
	for n := range 160 {
		doc := SculptDoc{
			Version:    SculptVersion,
			Resolution: []int{12, 16, 24, 32}[rng.IntN(4)],
			Smoothness: []float64{0, 0.01, 0.05, 0.1}[rng.IntN(4)],
		}
		if rng.Float64() < 0.3 {
			doc.Mirror = []string{"x", "y", "z"}[rng.IntN(3)]
		}
		for i := range 2 + rng.IntN(7) {
			p := SculptPrimitive{Shape: shapes[rng.IntN(len(shapes))], Op: "union"}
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
			doc.Primitives = append(doc.Primitives, p)
		}
		mesh, _, err := BuildSculptMesh(&doc, 0)
		switch {
		case err == nil:
			built++
			if b, nm := countOpenEdges(mesh.Indices); b != 0 || nm != 0 {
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
