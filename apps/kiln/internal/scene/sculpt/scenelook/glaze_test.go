package scenelook

import (
	"math"
	"testing"
)

// TestGlazeFollowsThePot checks what makes a glaze: it is paler on an edge than on the wall, darker low down and in a crease than high up, stops above a foot of rough clay, and covers all of a thing whose height nobody gave.
func TestGlazeFollowsThePot(t *testing.T) {
	l := lookOf("glaze")
	blue := RGB{0.02, 0.09, 0.42}
	mean := func(y float64, set func(*Point)) (luma, rough float64) {
		const n = 64
		for i := range n {
			for j := range n {
				in := Point{P: [3]float64{float64(i) / n, y + 0.02*float64(j)/n, 0.4}, Side: [3]float64{0, 0, 1}, Open: 1, Along: -1, Low: -1, Foot: 0, Top: 1, Base: blue, Rough: 0.14, Texel: 1.0 / 1024}
				if set != nil {
					set(&in)
				}
				s, _ := l.At(&in)
				luma += s.Color.luma() / (n * n)
				rough += s.Rough / (n * n)
			}
		}
		return luma, rough
	}
	wall, gloss := mean(0.5, nil)
	low, _ := mean(0.1, nil)
	high, _ := mean(0.85, nil)
	if low >= 0.95*wall || high <= 1.05*wall {
		t.Errorf("the glaze has brightness %.3f low down, %.3f on the wall and %.3f high up, want it to deepen downwards", low, wall, high)
	}
	if edge, _ := mean(0.5, func(in *Point) { in.Curv = 1 }); edge < 1.5*wall {
		t.Errorf("an edge has brightness %.3f, the wall %.3f: the glaze does not thin there", edge, wall)
	}
	if crease, _ := mean(0.5, func(in *Point) { in.Curv = -1 }); crease >= wall {
		t.Errorf("a crease has brightness %.3f, the wall %.3f: the glaze does not pool there", crease, wall)
	}
	foot, rough := mean(0, func(in *Point) { in.P[1] *= 0.05 })
	if foot < 2*wall || rough < 0.8 || gloss > 0.25 {
		t.Errorf("the foot has brightness %.3f and roughness %.2f, the wall %.3f and %.2f: it is no bare clay", foot, rough, wall, gloss)
	}
	if all, rough := mean(0, func(in *Point) { in.Foot, in.Top = 0, 0 }); rough > 0.25 || all > 2*wall {
		t.Errorf("without a height the glaze has brightness %.3f and roughness %.2f at the bottom", all, rough)
	}
}

// TestGlazeIsClean checks what shows at full size: the wall is as smooth as glass, the lip where the glaze broke is one even tone, and the line above the foot does not fray.
func TestGlazeIsClean(t *testing.T) {
	l := lookOf("glaze")
	at := func(x, y, curv float64) Point {
		return Point{P: [3]float64{x, y, 0.4}, Side: [3]float64{0, 0, 1}, Open: 1, Along: -1, Low: -1, Foot: 0, Top: 1, Curv: curv, Base: RGB{0.02, 0.09, 0.42}, Rough: 0.14, Texel: 1.0 / 1024}
	}
	pale, deep := 0.0, math.Inf(1)
	line := 0.0
	for i := range 1024 {
		x := float64(i) / 1024
		in := at(x, 0.5, 0)
		if _, slope := l.At(&in); slope != [3]float64{} {
			t.Fatalf("the wall ripples by %v at %.3f", slope, x)
		}
		in = at(x, 0.97, 1)
		s, _ := l.At(&in)
		pale, deep = max(pale, s.Color.luma()), min(deep, s.Color.luma())
		// The height at which the clay ends, in this column of texels.
		top := 0.0
		for y := 0.0; y < 0.03; y += 1.0 / 4096 {
			in = at(x, y, 0)
			if s, _ := l.At(&in); s.Rough > 0.5 {
				top = y
			}
		}
		if i > 0 && math.Abs(top-line) > 1.5/1024 {
			t.Errorf("the line above the foot jumps from %.4f to %.4f at %.3f, more than a texel", line, top, x)
		}
		line = top
	}
	if pale > 1.6*deep {
		t.Errorf("the lip has brightness %.3f to %.3f, want one even tone", deep, pale)
	}
}
