package scenesculpt

import (
	"slices"
	"testing"
)

// TestSculptShareTriangles checks the split of a triangles budget: in proportion to weight, a surface whose share covers it kept whole and its leftover shared by the rest, none below the floor, and no budget keeping every surface.
func TestSculptShareTriangles(t *testing.T) {
	for _, tc := range []struct {
		budget  int
		tris    []int
		weights []float64
		want    []int
	}{
		{0, []int{100, 100}, []float64{1, 1}, []int{0, 0}},
		{100, []int{1000, 1000}, []float64{3, 1}, []int{75, 32}},
		{1000, []int{2000, 2000}, []float64{3, 1}, []int{750, 250}},
		// The small surface's share, 400, is more than its 100 triangles, so it keeps them and the large one takes the other 900.
		{1000, []int{5000, 100}, []float64{3, 2}, []int{900, 0}},
		{1000, []int{5000, 0, 2000}, []float64{1, 0, 1}, []int{500, 0, 500}},
		{100000, []int{50, 60}, []float64{1, 1}, []int{0, 0}},
	} {
		if got := ShareTriangles(tc.budget, tc.tris, tc.weights); !slices.Equal(got, tc.want) {
			t.Errorf("shareTriangles(%d, %v, %v) = %v, want %v", tc.budget, tc.tris, tc.weights, got, tc.want)
		}
	}
}

func TestFormatSculptNumber(t *testing.T) {
	for v, want := range map[float64]string{0: "0", 0.1: "0.1", -0.0625: "-0.0625", 1e-4: "0.0001", 12: "12", 1234.5678: "1234.5678"} {
		if got := FormatSculptNumber(v); got != want {
			t.Errorf("FormatSculptNumber(%v) = %q, want %q", v, got, want)
		}
	}
}
