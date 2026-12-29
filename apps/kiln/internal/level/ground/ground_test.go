package ground

import "testing"

// quad is the rectangle from (x0, z0) to (x1, z1) at height y as two triangles facing up.
func quad(x0, z0, x1, z1, y float64) [][3][3]float64 {
	a, b, c, d := [3]float64{x0, y, z0}, [3]float64{x0, y, z1}, [3]float64{x1, y, z1}, [3]float64{x1, y, z0}
	return [][3][3]float64{{a, b, c}, {a, c, d}}
}

func kindsOf(k Kind, n int) []Kind {
	out := make([]Kind, n)
	for i := range out {
		out[i] = k
	}
	return out
}

func TestFloodedDepth(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		bed  float64
		want bool
	}{{Water, -0.4, false}, {Water, -0.6, true}, {Lava, -0.05, true}, {Water, 0.2, false}, {Lava, 0.2, false}} {
		liquid := quad(0, 0, 10, 10, 0)
		l := NewLiquids(quad(0, 0, 10, 10, c.bed), liquid, kindsOf(c.kind, len(liquid)))
		if got := l.Flooded(0, [3]float64{2, c.bed, 5}); got != c.want {
			t.Errorf("kind %d, ground at %g m: flooded = %v, want %v", c.kind, c.bed, got, c.want)
		}
	}
	if l := NewLiquids(quad(0, 0, 1, 1, 0), nil, nil); l != nil || l.Flooded(0, [3]float64{}) {
		t.Error("a level without liquids floods")
	}
}

// TestSeaFloodsUnderHulls has a boat lie on a sea 6 m deep: the bed below its hull is as wet as the rest.
func TestSeaFloodsUnderHulls(t *testing.T) {
	solid := append(quad(0, 0, 40, 40, -6), quad(18, 18, 22, 22, -1)...)
	liquid := quad(0, 0, 40, 40, 0)
	l := NewLiquids(solid, liquid, kindsOf(Water, len(liquid)))
	if !l.Flooded(0, [3]float64{19, -6, 21}) {
		t.Error("the bed under the boat is dry")
	}
}

// TestPoolLeavesTheStoreyBelowDry has a pool on a roof whose water reaches a hand past its basin.
func TestPoolLeavesTheStoreyBelowDry(t *testing.T) {
	hall, basin := quad(0, 0, 20, 20, 0), quad(5, 5, 15, 15, 4)
	liquid := quad(4.9, 4.9, 15.1, 15.1, 5.5)
	l := NewLiquids(append(hall, basin...), liquid, kindsOf(Water, len(liquid)))
	for _, p := range [][3]float64{{6, 0, 10}, {4.95, 0, 10}} {
		if l.Flooded(0, p) {
			t.Errorf("the hall is flooded at %v", p)
		}
	}
	if !l.Flooded(2, [3]float64{6, 4, 10}) {
		t.Error("the basin is dry")
	}
}
