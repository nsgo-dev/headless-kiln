package scenehollow

import (
	"math"
	"testing"
)

// slab is a box from lo to hi of the given piece.
func slab(piece int32, lo, hi [3]float64) []Tri {
	c := func(i int) [3]float64 {
		p := lo
		for k := range 3 {
			if i>>k&1 == 1 {
				p[k] = hi[k]
			}
		}
		return p
	}
	var out []Tri
	for _, q := range [][4]int{{0, 2, 3, 1}, {4, 5, 7, 6}, {0, 1, 5, 4}, {2, 6, 7, 3}, {0, 4, 6, 2}, {1, 3, 7, 5}} {
		out = append(out, Tri{[3][3]float64{c(q[0]), c(q[1]), c(q[2])}, piece}, Tri{[3][3]float64{c(q[0]), c(q[2]), c(q[3])}, piece})
	}
	return out
}

// TestOpen checks that a plate shelters the floor beside and below it, less with the distance and not beyond the reach, and that a piece does not shelter itself.
func TestOpen(t *testing.T) {
	floor := slab(1, [3]float64{-1, -0.1, -1}, [3]float64{1, 0, 1})
	plate := slab(2, [3]float64{0, 0.01, -1}, [3]float64{1, 0.06, 1})
	near := New(append(floor, plate...)).Within(0.1)
	up := [3]float64{0, 1, 0}
	at := func(x float64) float64 { return near.Open([3]float64{x, 0, 0}, up, 1) }
	if v := at(-0.5); v != 1 {
		t.Errorf("far from the plate the floor is open by %.3f, want 1", v)
	}
	if v := at(0.5); v > 0.05 {
		t.Errorf("below the plate the floor is open by %.3f, want almost nothing", v)
	}
	last := at(-0.001)
	if last > 0.4 || last < 0.05 {
		t.Errorf("at the foot of the plate the floor is open by %.3f, want little", last)
	}
	for _, x := range []float64{-0.01, -0.02, -0.03} {
		if v := at(x); v <= last {
			t.Errorf("the floor is open by %.3f at %.2f m from the plate and by %.3f closer to it", v, -x, last)
		} else {
			last = v
		}
	}
	if v := at(-0.09); v < last {
		t.Errorf("at the end of the reach the floor is open by %.3f, and by %.3f closer to the plate", v, last)
	}
	if v := near.Open([3]float64{0.5, 0.06, 0}, up, 2); v != 1 {
		t.Errorf("the top of the plate is open by %.3f, want 1", v)
	}
	if v := near.Open([3]float64{0.5, 0.03, 0}, up, 1); v > 0.01 {
		t.Errorf("a point inside the plate is open by %.3f, want 0", v)
	}
	if v := New(floor).Within(0.1).Open([3]float64{}, [3]float64{0, -1, 0}, 1); v != 1 {
		t.Errorf("a piece alone shelters itself to %.3f", v)
	}
	if v := New(nil).Within(0.1).Open([3]float64{}, up, 1); v != 1 {
		t.Errorf("an empty model shelters to %.3f", v)
	}
}

// TestSky checks that the directions look evenly round and weigh as the cosine does.
func TestSky(t *testing.T) {
	var sum [3]float64
	for _, d := range sky {
		for k := range sum {
			sum[k] += d[k] / float64(len(sky))
		}
	}
	if math.Abs(sum[0]) > 0.03 || math.Abs(sum[1]) > 0.03 || math.Abs(sum[2]-2.0/3) > 0.01 {
		t.Errorf("the mean direction is %.3f, want 0, 0 and 2/3", sum)
	}
}
