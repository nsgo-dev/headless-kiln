package scenelaplaciandeform

import (
	"math"
	"testing"
)

func TestArapRotationRecoversRotation(t *testing.T) {
	opts := LaplacianDeformOptions{RotateAxis: [3]float64{0.3, 1, -0.2}, RotateDeg: 73}
	xf := NewHandleTransform([3]float64{}, opts)
	rest := [][3]float64{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0.2, 1}, {-0.5, 0.3, 0.1}}
	cur := make([][3]float64, len(rest))
	for i, p := range rest {
		cur[i] = xf.Apply(p)
	}
	edges := []laplacianEdge{{j: 1, w: 1}, {j: 2, w: 0.5}, {j: 3, w: 2}, {j: 4, w: 1}}
	got := arapRotation(rest, cur, 0, edges)
	for a := range 3 {
		for b := range 3 {
			if math.Abs(got[a][b]-xf.rot[a][b]) > 1e-9 {
				t.Fatalf("rotation = %v, want %v", got, xf.rot)
			}
		}
	}
}
