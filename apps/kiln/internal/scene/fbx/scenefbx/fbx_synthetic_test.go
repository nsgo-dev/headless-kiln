package scenefbx

import (
	"math"
	"testing"
)

func TestFBXCurveInterpolation(t *testing.T) {
	c := &fbxCurve{times: []float64{0, 1, 2, 3}, values: []float64{0, 10, 20, 0}, interp: []byte{'l', 'c', 'h', 'l'}, right: []float64{0, 0, 0, 0}, nextLeft: []float64{0, 0, 0, 0}}
	for _, tc := range []struct{ t, want float64 }{{-1, 0}, {0.5, 5}, {1.5, 10}, {2, 20}, {2.5, 10}, {9, 0}} {
		if got := c.Eval(tc.t); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("eval(%v) = %v, want %v", tc.t, got, tc.want)
		}
	}
	times := fbxSampleTimes([]*fbxCurve{c}, 4)
	// Every key, every quarter second for the stepped and cubic keys, and one sample just before the stepped key's end.
	if len(times) != 14 || math.Abs(times[8]-(2-StepLead)) > 1e-12 {
		t.Errorf("sample times %v", times)
	}
}
