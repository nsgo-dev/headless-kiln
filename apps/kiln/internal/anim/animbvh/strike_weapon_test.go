package animbvh

import (
	"math"
	"testing"
)

// TestMiddleOfHead takes the middle of a head with most of its vertices in the eyes and the hair, and a horn on it, from chin to crown.
func TestMiddleOfHead(t *testing.T) {
	var pts []Vec
	for i := range 200 {
		s, c := math.Sincos(float64(i))
		y := -0.15 + 0.3*float64(i)/199
		r := math.Sqrt(0.15*0.15 - y*y)
		pts = append(pts, Vec{r * c, 1.4 + y, r * s})
		for range 4 {
			pts = append(pts, Vec{0.1 * c, 1.5, 0.1 * s})
		}
	}
	pts = append(pts, Vec{0, 1.8, 0})
	if m := middleOf(pts); math.Abs(float64(m.Y)-1.4) > 0.02 || math.Abs(float64(m.X)) > 0.02 || math.Abs(float64(m.Z)) > 0.02 {
		t.Errorf("middle %v, want [0 1.4 0]", m)
	}
}
