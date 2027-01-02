package scenelook

import (
	"math"
	"testing"
)

// TestScuteRings checks that the rings of a plate's horn follow its outline: on the way in from the rim the relief dips once a ring, the same wherever along the rim it starts, the middle is darker than the rim, and horn on no plate has none of it.
func TestScuteRings(t *testing.T) {
	l := lookOf("scute")
	base := RGB{0.5, 0.35, 0.15}
	at := func(along, in float64, wide float64) Sample {
		p := Point{P: [3]float64{along, 0, in * 0.2}, Side: [3]float64{0, 1, 0}, Open: 1, Along: -1, Low: -1, Base: base, Rough: 0.5, Texel: 0.0005, Inset: Inset{At: in, Wide: wide, Mid: wide, Toward: [3]float64{2: 5}}}
		s, g := l.At(&p)
		if math.IsNaN(s.Height+g[0]+g[1]+g[2]) || math.IsNaN(s.Color.luma()) {
			t.Fatalf("not a number at %v of the way in", in)
		}
		return s
	}
	rim, middle, dips := 0.0, 0.0, 0
	const lines, steps = 24, 400
	for k := range lines {
		dark := false
		for i := range steps {
			in := (float64(i) + 0.5) / steps
			s := at(float64(k)*0.07, in, 0.2)
			if in < 0.15 {
				rim += s.Color.luma()
			} else if in > 0.85 {
				middle += s.Color.luma()
			}
			if deep := s.Shade > 0.06; deep != dark {
				if dark = deep; deep {
					dips++
				}
			}
		}
	}
	if rings := float64(dips) / lines; rings < 8 || rings > 16 {
		t.Errorf("%.1f grooves from the rim to the middle, want about %d", rings, scuteRings)
	}
	if middle > 0.7*rim {
		t.Errorf("the middle has %.2f of the rim's brightness", middle/rim)
	}
	for i := range steps {
		if s := at(0, float64(i)/steps, 0); s.Shade != 0 {
			t.Fatal("horn that lies on no plate has grooves")
		}
	}
}
