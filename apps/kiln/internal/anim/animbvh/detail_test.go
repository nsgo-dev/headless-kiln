package animbvh

import (
	"math"
	"testing"
)

// TestActionFlowKeys passes through a flow key at the speed of the keys around it and stops on a hold.
func TestActionFlowKeys(t *testing.T) {
	a := &action{S: 1, intensity: 1, duration: 1, keys: []actionKey{{t: 0}, {t: 0.5, lean: 10, flow: true}, {t: 1, lean: 20}}}
	speed := func(t float64) float64 { return (a.At(t+1e-4).lean - a.At(t-1e-4).lean) / 2e-4 }
	if v := speed(0.5); math.Abs(v-20*math.Pi/180) > 1e-3 {
		t.Errorf("speed at the flow key %g rad/s, want 20 deg/s", v)
	}
	if v := speed(0.9999); math.Abs(v) > 1e-2 {
		t.Errorf("speed into the hold %g, want 0", v)
	}
	if got := a.At(0.5).lean; math.Abs(got-10*math.Pi/180) > 1e-9 {
		t.Errorf("lean at the flow key %g", got)
	}
}
