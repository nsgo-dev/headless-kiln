package animcore

import (
	"math"
	"slices"
	"testing"
)

// TestBlinkTimes checks that a short loop never blinks, a longer clip does once or twice at uneven moments that end inside it, a head that sets off to turn takes the blink along, and a figure that lies has none.
func TestBlinkTimes(t *testing.T) {
	at := func(d float64, turn float64, lying bool) []float64 {
		times := FrameTimes(d, 30)
		speed, down := make([]float64, len(times)), make([]bool, len(times))
		for k, x := range times {
			down[k] = lying
			if turn > 0 && x >= turn && x < turn+0.3 {
				speed[k] = 2
			}
		}
		return BlinkTimes(times, speed, down)
	}
	if b := at(1, 0, false); b != nil {
		t.Errorf("a second's clip blinks at %v", b)
	}
	if b := at(4, 0, true); b != nil {
		t.Errorf("a figure that lies blinks at %v", b)
	}
	if b := at(2, 0, false); len(b) != 1 {
		t.Errorf("two seconds blink at %v, want once", b)
	}
	b := at(4, 0, false)
	if len(b) != 2 || b[0] < 0 || b[1]+BlinkLength > 4 {
		t.Fatalf("four seconds blink at %v, want twice inside the clip", b)
	}
	if on, over := b[1]-b[0], 4-b[1]+b[0]; math.Abs(on-over) < 0.4 {
		t.Errorf("the blinks of a loop are %.2g and %.2g s apart, want uneven", on, over)
	}
	if b := at(4, 1, false); len(b) != 2 || math.Abs(b[0]-1) > 0.08 {
		t.Errorf("a head that turns at 1 s blinks at %v", b)
	}
}

// TestGazeLead checks that the eyes turn before the head, look ahead again once it has turned, and hold still for its small sways.
func TestGazeLead(t *testing.T) {
	times := FrameTimes(3, 30)
	turn, sway := make([]float64, len(times)), make([]float64, len(times))
	for k, x := range times {
		turn[k] = 0.8 * Ease(min(1, max(0, (x-1)/0.5)))
		sway[k] = 0.03 * math.Sin(4*x)
	}
	g := GazeLead(times, turn, false)
	if k := slices.Index(times, 29.0/30); g[k] < 0.05 || turn[k] != 0 {
		t.Errorf("as the head is about to turn the eyes look %.3g rad aside and the head %.3g, want the eyes first", g[k], turn[k])
	}
	if last := g[len(g)-1]; last != 0 || slices.Max(g) > 0.36 {
		t.Errorf("the eyes end %.3g rad aside after at most %.3g", last, slices.Max(g))
	}
	if g := GazeLead(times, sway, true); slices.Max(g) > 0 || slices.Min(g) < 0 {
		t.Errorf("the eyes follow a sway: %v", g)
	}
}

// TestEffortSquint checks that a blow narrows the eyes from just before it until after, and a wave does not.
func TestEffortSquint(t *testing.T) {
	times := FrameTimes(2, 30)
	blow, wave := make([]float64, len(times)), make([]float64, len(times))
	for k, x := range times {
		blow[k] = 4 * math.Exp(-math.Pow((x-1)/0.05, 2))
		wave[k] = 1.3
	}
	s := EffortSquint(times, blow)
	if s[30] < 0.99 || s[28] <= 0 || s[34] <= 0 || s[0] != 0 || s[59] != 0 {
		t.Errorf("a blow at 1 s narrows the eyes by %v", s)
	}
	if s := EffortSquint(times, wave); slices.Max(s) > 0 {
		t.Errorf("a wave narrows the eyes: %v", s)
	}
}
