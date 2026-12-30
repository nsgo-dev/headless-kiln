package sceneproject

import "testing"

func TestPartAOSize(t *testing.T) {
	for _, c := range []struct {
		area float64
		want int
	}{{1, 512}, {0.3, 512}, {0.25, 256}, {0.07, 256}, {0.0625, 128}, {0.001, 64}, {0, 64}} {
		if got := partAOSize(512, c.area, 1); got != c.want {
			t.Errorf("a part of %g of the largest's surface gets %d texels, want %d", c.area, got, c.want)
		}
	}
}
