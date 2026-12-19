package sceneobject

import (
	"testing"
)

func TestLargestCellBox(t *testing.T) {
	// A 4x2x3 grid with every cell set but one corner: the best box drops one layer along x.
	dims := [3]int{4, 2, 3}
	cells := make([]bool, 24)
	for i := range cells {
		cells[i] = true
	}
	cells[(1*3+2)*4+3] = false
	c0, c1, ok := LargestCellBox(cells, dims)
	if !ok {
		t.Fatal("no box")
	}
	vol := (c1[0] - c0[0] + 1) * (c1[1] - c0[1] + 1) * (c1[2] - c0[2] + 1)
	if vol != 18 {
		t.Errorf("box %v-%v has %d cells, want 18", c0, c1, vol)
	}
}
