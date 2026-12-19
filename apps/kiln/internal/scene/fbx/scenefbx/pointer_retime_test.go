package scenefbx

import (
	"math"
	"testing"
)

func near32(a, b []float32) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if math.Abs(float64(a[i]-b[i])) > 1e-5 {
			return false
		}
	}
	return true
}

func TestPointerChannelRetime(t *testing.T) {
	linear := PointerChannel{Pointer: "/materials/0/alphaCutoff", Interpolation: "LINEAR", Times: []float32{0, 1, 2}, Values: []float32{0, 4, 0}, Width: 1}
	step := PointerChannel{Pointer: "/cameras/0/perspective/yfov", Interpolation: "STEP", Times: []float32{0, 1, 2}, Values: []float32{1, 2, 3}, Width: 1}
	// A cubic ramp v = t*t on [0, 2]: values 0, 4 and slopes 0, 4.
	cubic := PointerChannel{Pointer: "/materials/0/alphaCutoff", Interpolation: "CUBICSPLINE", Times: []float32{0, 2}, Values: []float32{0, 0, 0, 4, 4, 4}, Width: 1}
	for _, c := range []struct {
		name                  string
		ch                    PointerChannel
		from, to, scale, at   float64
		wantTimes, wantValues []float32
	}{
		{"window cuts between keys", linear, 0.5, 1.5, 1, 0, []float32{0, 0.5, 1}, []float32{2, 4, 2}},
		{"window between two keys", linear, 0.25, 0.75, 1, 0, []float32{0, 0.5}, []float32{1, 3}},
		{"speed and offset", linear, 0, 2, 0.5, 3, []float32{3, 3.5, 4}, []float32{0, 4, 0}},
		{"reverse", linear, 0, 1, -1, 1, []float32{0, 1}, []float32{4, 0}},
		{"window past the keys", linear, 5, 6, 1, 0, []float32{0}, []float32{0}},
		// Reversed, each STEP key takes the value that held before it.
		{"step reverse", step, 0, 2, -1, 2, []float32{0, 1, 2}, []float32{2, 1, 1}},
		{"step cut", step, 0.5, 2, 1, 0, []float32{0, 0.5, 1.5}, []float32{1, 2, 3}},
		// Cut at t=1: value 1 and slope 2; stretched to twice the length, the slopes halve.
		{"cubic cut", cubic, 1, 2, 2, 0, []float32{0, 2}, []float32{1, 1, 1, 2, 4, 2}},
		// Reversed, the tangents swap and change sign.
		{"cubic reverse", cubic, 0, 2, -1, 2, []float32{0, 2}, []float32{-4, 4, -4, 0, 0, 0}},
	} {
		got, ok := c.ch.Retime(c.from, c.to, c.scale, c.at)
		if !ok || !near32(got.Times, c.wantTimes) || !near32(got.Values, c.wantValues) {
			t.Errorf("%s: %v %v = %v, want %v = %v", c.name, ok, got.Times, got.Values, c.wantTimes, c.wantValues)
		}
	}
	if _, ok := linear.Retime(0, 1, 0, 0); ok {
		t.Error("a zero scale retimed")
	}
}
