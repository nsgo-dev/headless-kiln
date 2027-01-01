package teaware

import (
	"math"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestPlainMugIsClosed checks that the mug has no open edge, holds its drink below the rim and costs few triangles.
func TestPlainMugIsClosed(t *testing.T) {
	const r, h = 0.034, 0.072
	for _, handle := range []bool{true, false} {
		mug, drink := PlainMug(r, h, handle)
		for name, s := range map[string]*Shell{"mug": mug, "drink": drink} {
			if open := openEdges(s); open != 0 {
				t.Errorf("handle %v: the %s has %d open edges", handle, name, open)
			}
		}
		low, high, wide, reach := math.Inf(1), math.Inf(-1), 0.0, 0.0
		for _, p := range mug.P {
			low, high, reach = min(low, p[1]), max(high, p[1]), max(reach, p[0])
			wide = max(wide, math.Abs(p[2]))
		}
		if math.Abs(low) > 1e-9 || math.Abs(high-h) > 1e-9 || math.Abs(wide-r) > r*0.01 {
			t.Errorf("handle %v: the mug stands from %g to %g and is %g wide, want 0 to %g and %g", handle, low, high, wide, h, r)
		}
		if (reach > r*1.5) != handle {
			t.Errorf("handle %v: the mug reaches %g towards +X", handle, reach)
		}
		for _, p := range drink.P {
			if p[1] > h*0.9 || math.Hypot(p[0], p[2]) > r*0.96 {
				t.Errorf("handle %v: the drink shows at %v", handle, p)
			}
		}
		if n := len(mug.T) + len(drink.T); n > 1900 {
			t.Errorf("handle %v: %d triangles", handle, n)
		}
	}
}

// openEdges counts the edges that do not have as many faces on one side as on the other.
func openEdges(s *Shell) int {
	ids := map[[3]int64]int{}
	at := func(i int) int {
		p := s.P[i]
		k := [3]int64{int64(math.Round(p[0] * 1e7)), int64(math.Round(p[1] * 1e7)), int64(math.Round(p[2] * 1e7))}
		if _, ok := ids[k]; !ok {
			ids[k] = len(ids)
		}
		return ids[k]
	}
	edges := map[[2]int]int{}
	for _, f := range s.T {
		for k := range 3 {
			if a, b := at(f[k]), at(f[(k+1)%3]); a != b {
				edges[[2]int{a, b}]++
			}
		}
	}
	open := 0
	for e, n := range edges {
		if edges[[2]int{e[1], e[0]}] != n {
			open++
		}
	}
	return open
}
