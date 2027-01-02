package coverlay

import (
	"math"
	"testing"
)

func TestSkirt(t *testing.T) {
	inf := math.Inf(1)
	for _, c := range []struct {
		name string
		feet []Foot
		want float64
	}{
		{"lies in the body", []Foot{{0, inf, false}, {0, inf, true}}, 0},
		{"reaches the widest gap", []Foot{{.1, inf, false}, {1, inf, true}}, 1.25},
		{"stays in a thin body", []Foot{{.1, 1, false}, {1, inf, true}}, .6},
		{"stands open", []Foot{{.1, inf, false}, {4, inf, true}}, 0},
		{"one flank hangs over", []Foot{{.5, inf, false}, {9, inf, false}}, .75},
		{"nothing under it", nil, 0},
	} {
		if got := Skirt(1, c.feet); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("%s: skirt %v, want %v", c.name, got, c.want)
		}
	}
}
