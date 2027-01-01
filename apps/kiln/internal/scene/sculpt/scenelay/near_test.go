package scenelay

import (
	"errors"
	"math"
	"testing"
)

// TestBandNamesANearPlace lays bands beside a ball: the error names the place in the ball nearest to each, at the band's own height when the ball is there.
func TestBandNamesANearPlace(t *testing.T) {
	ball := func(p Vec) float64 { return norm(sub(p, Vec{.3, 1, 0})) - .1 }
	upright := [3][3]float64{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	around := [2]float64{-.5, .5}
	for _, c := range []struct {
		name string
		pos  Vec
		same bool
	}{
		{"beside it", Vec{0, 1.05, 0}, true},
		{"in front of it", Vec{.3, .95, .4}, true},
		{"above it", Vec{.3, 1.4, 0}, false},
	} {
		_, err := NewBand(ball, Vec{.2, .9, -.1}, Vec{.4, 1.1, .1}, c.pos, upright, .04, .01, 0, &around)
		le, ok := errors.AsType[*Error](err)
		if !ok || le.Near == nil {
			t.Errorf("%s: %v, want a place that fits", c.name, err)
			continue
		}
		if ball(*le.Near) >= 0 || c.same && math.Abs(le.Near[1]-c.pos[1]) > 1e-9 {
			t.Errorf("%s: %v is not in the ball at the band's height", c.name, *le.Near)
		}
		if _, err := NewBand(ball, Vec{.2, .9, -.1}, Vec{.4, 1.1, .1}, *le.Near, upright, .04, .01, 0, &around); err != nil {
			t.Errorf("%s: a band at %v fails too: %v", c.name, *le.Near, err)
		}
	}
}
