package animimport

import (
	"slices"
	"testing"
)

func TestSweepNil(t *testing.T) {
	if a, ds := Sweep(nil, []string{"x"}); a != nil || ds != nil {
		t.Errorf("Sweep(nil) = %v, %v", a, ds)
	}
}

func TestChainFlipAcrossSeam(t *testing.T) {
	var k chain
	for n, s := range []int{1, 1, 0, 1, -1, -1} {
		if s != 0 {
			if k.lastSide != 0 && s != k.lastSide {
				k.flips = append(k.flips, n+1)
			}
			if k.firstSide == 0 {
				k.firstSide = s
			}
			k.lastSide = s
		}
	}
	k.wrap()
	// Frame 3 is straight and has no side; frame 5 flips; frame 1 flips back across the seam.
	if !slices.Equal(k.flips, []int{1, 5}) {
		t.Errorf("flips = %v", k.flips)
	}
	if sideOf(StraightBend/2) != 0 || sideOf(-2*StraightBend) != -1 {
		t.Error("sideOf")
	}
}
