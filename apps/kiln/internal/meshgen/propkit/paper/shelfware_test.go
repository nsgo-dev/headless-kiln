package paper

import (
	"math"
	"testing"

	. "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/meshgen/propkit"
)

// TestDeal checks that the share of shelves asked for gets something, the heavy box below and nothing twice before everything stood there once.
func TestDeal(t *testing.T) {
	for seed := range int64(20) {
		for _, c := range []struct {
			share float64
			want  int
		}{{0, 0}, {0.2, 1}, {0.6, 3}, {1, 5}} {
			got := deal(5, c.share, NewRand(seed))
			n, seen := 0, map[ware]int{}
			for _, w := range got {
				if w != nothing {
					n++
					seen[w]++
				}
			}
			for w, k := range seen {
				if k > 1 {
					t.Errorf("seed %d, share %g: %d times %d", seed, c.share, k, w)
				}
			}
			if n != c.want || n > 1 && got[0] != box {
				t.Errorf("seed %d, share %g: %v", seed, c.share, got)
			}
		}
	}
}

// TestWareFitsShelf stands each ware on a shelf and checks that it keeps to the room the books leave it.
func TestWareFitsShelf(t *testing.T) {
	const room = 0.34
	for w := vases; w <= box; w++ {
		for seed := range int64(6) {
			m := &Model{}
			s := &shelfware{m: m, r: NewRand(seed), seed: seed, mats: map[string]*Mat{}, glaze: []string{"#e4dccb"}, stack: func(at Vec, n int) float64 { return at[1] + 0.03*float64(n) }}
			s.stand(w, Vec{}, room)
			b, err := m.Built("ware")
			if err != nil {
				t.Fatal(err)
			}
			lo, hi := Vec{1, 1, 1}, Vec{-1, -1, -1}
			for _, p := range b.Drawables[0].Parts {
				for _, q := range p.Mesh.Positions {
					for k, v := range []float32{q.X, q.Y, q.Z} {
						lo[k], hi[k] = min(lo[k], float64(v)), max(hi[k], float64(v))
					}
				}
			}
			if wide := 2 * max(-lo[0], hi[0]); wide > wareWidth[w] || lo[1] < -1e-3 || hi[1] > room || lo[2] < -0.18 || hi[2] > 0.125 || math.IsInf(hi[1], 0) {
				t.Errorf("ware %d seed %d: from %v to %v in %g of shelf", w, seed, lo, hi, wareWidth[w])
			}
		}
	}
}

// TestVaseGirth checks the radii that keep two vases on one shelf apart.
func TestVaseGirth(t *testing.T) {
	for form, want := range vaseGirth {
		r := 0.0
		for _, p := range vase(form, 1).P {
			r = max(r, math.Hypot(p[0], p[2]))
		}
		if r > want || r < want*0.95 {
			t.Errorf("vase %d has a radius of %.4f, not %.4f", form, r, want)
		}
	}
}
