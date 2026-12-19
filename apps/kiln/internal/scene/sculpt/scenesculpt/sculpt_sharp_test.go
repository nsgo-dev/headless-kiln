package scenesculpt

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
)

func TestSolveQEF(t *testing.T) {
	near := func(got, want [3]float64, tol float64) bool {
		for c := range 3 {
			if math.Abs(got[c]-want[c]) > tol {
				return false
			}
		}
		return true
	}
	// Two planes, x = 0 and y = 0, meet on the z axis: the fit is the point of that line nearest m.
	x, rank := SolveQEF([][3]float64{{0, 0.4, 0.1}, {0.3, 0, 0.9}}, [][3]float64{{1, 0, 0}, {0, 1, 0}}, [3]float64{0.3, 0.2, 0.7}, nil)
	if rank != 2 || !near(x, [3]float64{0, 0, 0.7}, 1e-12) {
		t.Errorf("two planes: %v rank %d, want (0, 0, 0.7) rank 2", x, rank)
	}
	// Three axis planes meet at their corner exactly.
	x, rank = SolveQEF([][3]float64{{0.1, 5, 5}, {5, 0.2, 5}, {5, 5, 0.3}}, [][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}, [3]float64{0.4, 0.4, 0.4}, nil)
	if rank != 3 || !near(x, [3]float64{0.1, 0.2, 0.3}, 1e-12) {
		t.Errorf("three planes: %v rank %d, want (0.1, 0.2, 0.3) rank 3", x, rank)
	}
	// One plane, z = 0.5, moves m straight onto it.
	x, rank = SolveQEF([][3]float64{{0, 0, 0.5}, {1, 1, 0.5}}, [][3]float64{{0, 0, 1}, {0, 0, 1}}, [3]float64{0.1, 0.2, 0.9}, nil)
	if rank != 1 || !near(x, [3]float64{0.1, 0.2, 0.5}, 1e-12) {
		t.Errorf("one plane: %v rank %d, want (0.1, 0.2, 0.5) rank 1", x, rank)
	}
	// Three planes at random orientations through a random point meet there, which needs the Jacobi rotations to converge; the same input always gives the same bits.
	rng := rand.New(rand.NewPCG(3, 8))
	for range 200 {
		q := [3]float64{rng.Float64(), rng.Float64(), rng.Float64()}
		var ps, ns [][3]float64
		for range 3 + rng.IntN(4) {
			n := Unit3([3]float64{rng.NormFloat64(), rng.NormFloat64(), rng.NormFloat64()})
			// A point on the plane through q with normal n.
			d := Unit3([3]float64{n[1], -n[0] + 0.3, n[2] + 0.1})
			s := rng.Float64()
			ps = append(ps, [3]float64{q[0] + s*(d[0]-n[0]*scenecore3.Dot3(d, n)), q[1] + s*(d[1]-n[1]*scenecore3.Dot3(d, n)), q[2] + s*(d[2]-n[2]*scenecore3.Dot3(d, n))})
			ns = append(ns, n)
		}
		m := [3]float64{0.5, 0.5, 0.5}
		x, rank := SolveQEF(ps, ns, m, nil)
		if rank == 3 && !near(x, q, 1e-9) {
			t.Fatalf("random planes through %v: fit %v", q, x)
		}
		if x2, r2 := SolveQEF(ps, ns, m, nil); x2 != x || r2 != rank {
			t.Fatal("the same planes gave different fits")
		}
	}
}
