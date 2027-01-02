package vdb

import (
	"math"
	"testing"
)

// TestDistances gives it a ball whose field is as steep as no distance and cut off near the surface, as a liquid solver leaves it, and wants the distances of the ball.
func TestDistances(t *testing.T) {
	dims, cell, far := [3]int{40, 36, 38}, 0.05, 0.15
	n := dims[0] * dims[1] * dims[2]
	want, field := make([]float64, n), make([]float32, n)
	for i := range n {
		x, y, z := float64(i%dims[0])-19.3, float64(i/dims[0]%dims[1])-17.6, float64(i/dims[0]/dims[1])-18.1
		want[i] = (math.Sqrt(x*x+y*y+z*z) - 12) * cell
		field[i] = float32(min(max(2.5*want[i], -0.06), 0.1))
	}
	Distances(field, dims, cell, far)
	band, cut := 0, 0
	for i, w := range want {
		got := float64(field[i])
		if w > 0 != (got > 0) {
			t.Fatalf("cell %d is at %g, want %g", i, got, w)
		}
		switch {
		case math.Abs(w) < far-cell:
			band++
			if !(math.Abs(got-w) < 0.35*cell) {
				t.Fatalf("cell %d is at %g, want %g", i, got, w)
			}
		case math.Abs(w) > far+cell:
			cut++
			if !(math.Abs(math.Abs(got)-far) < 1e-6) {
				t.Fatalf("cell %d, %g away, is at %g, want %g", i, w, got, far)
			}
		}
	}
	if band == 0 || cut == 0 {
		t.Fatalf("%d cells in the band, %d past it", band, cut)
	}
}

// TestDistancesWithoutSurface checks that a frame without liquid, or with nothing else, stays far from any surface.
func TestDistancesWithoutSurface(t *testing.T) {
	for _, v := range []float32{1, -1} {
		field := []float32{v, v, v, v, v, v, v, v}
		Distances(field, [3]int{2, 2, 2}, 0.5, 1.5)
		for _, got := range field {
			if got != 1.5*v {
				t.Fatalf("%g became %g", v, got)
			}
		}
	}
}
