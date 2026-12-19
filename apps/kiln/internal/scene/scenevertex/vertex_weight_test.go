package scenevertex

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexdelight"
)

func vwNear(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestVWeightFalloffCurves(t *testing.T) {
	identity, err := mediatexdelight.ParseToneCurve("0:0,1:1")
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		f    VWeightFalloff
		x    float64
		want float64
	}{
		{VWeightLinear, 0.25, 0.25},
		{VWeightSharp, 0.25, 0.0625},
		{VWeightSharp, 0.5, 0.25},
		{VWeightSmooth, 0.25, 0.15625},
		{VWeightSmooth, 0.5, 0.5},
		{VWeightRoot, 0.25, 0.5},
		{VWeightSphere, 0.5, math.Sqrt(0.75)},
		{VWeightSphere, 1, 1},
		{VWeightRandom, 0.5, 0.25}, // rnd 0.5
		{VWeightStep, 0.49, 0},
		{VWeightStep, 0.5, 1},
		{VWeightCurve, 0.3, 0.3},
	}
	for _, c := range cases {
		if got := VwFalloff(c.f, identity, false, c.x, 0.5); !vwNear(got, c.want) {
			t.Errorf("%s(%v) = %v, want %v", c.f, c.x, got, c.want)
		}
		if got := VwFalloff(c.f, identity, true, c.x, 0.5); !vwNear(got, 1-c.want) {
			t.Errorf("inverted %s(%v) = %v, want %v", c.f, c.x, got, 1-c.want)
		}
	}
	for _, f := range []VWeightFalloff{VWeightLinear, VWeightSharp, VWeightSmooth, VWeightRoot, VWeightSphere, VWeightStep} {
		if got := VwFalloff(f, identity, false, 0, 0); got != 0 {
			t.Errorf("%s(0) = %v, want 0", f, got)
		}
		if got := VwFalloff(f, identity, false, 1, 0); !vwNear(got, 1) {
			t.Errorf("%s(1) = %v, want 1", f, got)
		}
	}
	bump, err := mediatexdelight.ParseToneCurve("0:0,0.5:1,1:0")
	if err != nil {
		t.Fatal(err)
	}
	if got := VwFalloff(VWeightCurve, bump, false, 0.5, 0); !vwNear(got, 1) {
		t.Errorf("curve peak = %v, want 1", got)
	}
}

func TestVWeightMixModesAndSets(t *testing.T) {
	a, b := 0.6, 0.2
	for _, c := range []struct {
		m    VWeightMixMode
		want float64
	}{
		{VWeightMixSet, 0.2}, {VWeightMixAdd, 0.8}, {VWeightMixSubtract, 0.4}, {VWeightMixMultiply, 0.12},
		{VWeightMixDivide, 3}, {VWeightMixDifference, 0.4}, {VWeightMixAverage, 0.4}, {VWeightMixMin, 0.2}, {VWeightMixMax, 0.6},
	} {
		if got := VwMix(c.m, a, b); !vwNear(got, c.want) {
			t.Errorf("%s(%v, %v) = %v, want %v", c.m, a, b, got, c.want)
		}
	}
	if got := VwMix(VWeightMixDifference, 0.2, 0.6); !vwNear(got, 0.4) {
		t.Errorf("difference is not symmetric: %v", got)
	}
	if got := VwMix(VWeightMixDivide, 0.5, 0); math.IsInf(got, 0) || got < 1e30 {
		t.Errorf("divide by zero = %v, want a large finite value", got)
	}

	type mem struct{ a, b bool }
	members := []mem{{false, false}, {true, false}, {false, true}, {true, true}}
	want := map[VWeightSet][4]bool{
		VWeightSetAll: {true, true, true, true},
		VWeightSetA:   {false, true, false, true},
		VWeightSetB:   {false, false, true, true},
		VWeightSetOr:  {false, true, true, true},
		VWeightSetAnd: {false, false, false, true},
	}
	for set, w := range want {
		for i, m := range members {
			if got := VwSelected(set, m.a, m.b); got != w[i] {
				t.Errorf("set %s with A=%v B=%v = %v, want %v", set, m.a, m.b, got, w[i])
			}
		}
	}
}

func TestVWeightDistanceWeight(t *testing.T) {
	if got := VwDistanceWeight(0.5, 0, 2); !vwNear(got, 0.25) {
		t.Errorf("rising = %v", got)
	}
	if got := VwDistanceWeight(0.5, 2, 0); !vwNear(got, 0.75) {
		t.Errorf("falling = %v", got)
	}
	if VwDistanceWeight(3, 0, 2) != 1 || VwDistanceWeight(-1, 0, 2) != 0 || VwDistanceWeight(3, 2, 0) != 0 || VwDistanceWeight(0, 2, 0) != 1 {
		t.Error("distances outside the range do not clamp")
	}
	if VwDistanceWeight(1, 1, 1) != 1 || VwDistanceWeight(0.9, 1, 1) != 0 {
		t.Error("equal min and max is not a step")
	}
}
