package furcoat

import (
	"math"
	"testing"
)

// TestTicked checks that ticked fur mixes dark hairs among pale ones by their share, that short hair differs less at the same mean and white hair not at all, and that fur of one colour stays as it was.
func TestTicked(t *testing.T) {
	o := Options{Length: 0.05, Clump: 0.5, Seed: 1}
	plain, brown := newPattern(o, 0), [3]float64{0.5, 0.35, 0.2}
	for i := range plain.high {
		if plain.ticks(i, brown, 1) != 1 {
			t.Fatal("fur of one colour is ticked")
		}
	}
	dark := func(ticked float64) float64 {
		o.Ticked = ticked
		p := newPattern(o, 0)
		n, all := 0.0, 0.0
		for i, h := range p.high {
			if h != plain.high[i] {
				t.Fatal("ticking moved a hair")
			}
			if h > undercoat {
				all++
				if p.ticks(i, brown, 1) < 0.65 {
					n++
				}
			}
		}
		return n / all
	}
	for _, share := range []float64{0.2, 0.5, 0.8} {
		if got := dark(share); math.Abs(got-share) > 0.07 {
			t.Errorf("%.2f of the fur is dark, not %v", got, share)
		}
	}
	o.Ticked = 0.5
	p := newPattern(o, 0)
	var mean, spread [2]float64
	for k, c := range [2]float64{contrast(1), contrast(0.2)} {
		for i := range p.high {
			mean[k] += p.ticks(i, brown, c) / float64(len(p.high))
			spread[k] += math.Abs(p.ticks(i, brown, c)-p.mean) / float64(len(p.high))
		}
	}
	if math.Abs(mean[0]-mean[1]) > 1e-9 || spread[1] > 0.5*spread[0] {
		t.Errorf("long hair is %.3f bright and differs by %.3f, short hair %.3f by %.3f", mean[0], spread[0], mean[1], spread[1])
	}
	for i := range p.high {
		if v := p.ticks(i, [3]float64{0.95, 0.9, 0.85}, 1); v != 1 {
			t.Fatalf("white fur has a hair %.2f bright", v)
		}
	}
}

// TestFlat checks that flat fur leans farther along the skin than it was combed, over the same roots.
func TestFlat(t *testing.T) {
	lean := func(flat float64) float64 {
		b := pet(t)
		grow(t, b, Options{Length: 0.05, Comb: [3]float64{0, 0, -0.7}, Flat: flat})
		_, ways := leans(b)
		sum := 0.0
		for _, w := range ways {
			sum += norm(w) / float64(len(ways))
		}
		return sum
	}
	if as, flat := lean(0), lean(1); flat < 1.6*as {
		t.Errorf("flat fur leans %.4f m, and fur as combed %.4f m", flat, as)
	}
}

// TestFlatFurShortensEarly checks that flat fur is short well before the place it leans over is, and as long as other fur on the far side of it.
func TestFlatFurShortensEarly(t *testing.T) {
	c := &coarse{pos: [][3]float64{{0, 0, 0}, {0, 0, -0.01}, {0, 0, 0.01}}, laid: make([]bool, 3), nrm: [][3]float64{{0, 1, 0}, {0, 1, 0}, {0, 1, 0}}}
	near := [][]uint32{{1, 2}, {0}, {0}}
	o := Options{Length: 0.05, Comb: [3]float64{0, 0, -1}}
	if s := c.slopes(near, o); s(0, 0) != growSlope || s(0, 1) != growSlope {
		t.Error("fur that is not flat grows at another rate")
	}
	o.Flat = 1
	if s := c.slopes(near, o); s(0, 0) > 0.4*growSlope || s(0, 1) < 0.99*growSlope {
		t.Errorf("flat fur grows by %.2f from the place it leans over and %.2f from that behind", s(0, 0), s(0, 1))
	}
}
