package animcore

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// FaceReport is what a clip does with the eyes of a model beyond what its author keyed: when they blink, in seconds, and whether they lead the head's turns and narrow at effort.
type FaceReport struct {
	Blinks []float64 `json:"blinks,omitempty"`
	Gaze   bool      `json:"gaze,omitempty"`
	Squint bool      `json:"squint,omitempty"`
}

// Summary is the report as the end of a clip's line, empty when the clip moves no eyes.
func (r *FaceReport) Summary() string {
	if r == nil {
		return ""
	}
	s := ""
	if len(r.Blinks) > 0 {
		at := make([]string, len(r.Blinks))
		for i, t := range r.Blinks {
			at[i] = fmt.Sprintf("%.3g", t)
		}
		s = ", blinks at " + strings.Join(at, ", ") + " s"
	}
	if r.Squint {
		s += ", eyes narrow at effort"
	}
	return s
}

// The length of a blink in seconds, about how far apart a face at ease makes them, and the shortest clip that has one: a loop of a second would blink every second.
const (
	BlinkLength   = 0.24
	blinkSpacing  = 2.4
	blinkShortest = 1.5
)

// blinkShift moves each blink off an even beat, as a share of the beat.
var blinkShift = []float64{0, -0.18, 0.1, -0.12, 0.16}

// BlinkTimes is when a face blinks by itself in a clip sampled at times: at uneven moments, and as the head sets off on a turn when it does about then, since eyes blink as they jump. speed is how fast the head turns at each time, in radians a second, and lying whether the figure is down, which keeps its eyes still.
func BlinkTimes(times, speed []float64, lying []bool) []float64 {
	if len(times) < 2 {
		return nil
	}
	D := times[len(times)-1]
	if D < blinkShortest {
		return nil
	}
	n := max(1, int(math.Round(D/blinkSpacing)))
	beat := D / float64(n)
	var out []float64
	for i := range n {
		at := beat * (float64(i) + 0.33 + blinkShift[i%len(blinkShift)])
		// A turn is a head getting faster than a degree a frame.
		const turn = 0.5
		near := 0.3 * beat
		for k := 1; k < len(times); k++ {
			if d := math.Abs(times[k] - at); speed[k] >= turn && speed[k-1] < turn && d < near {
				at, near = times[k]-0.04, d
			}
		}
		at = min(D-BlinkLength-0.03, max(0.05, at))
		k, _ := slices.BinarySearch(times, at)
		if lying[min(k, len(times)-1)] || len(out) > 0 && at-out[len(out)-1] < 2*BlinkLength {
			continue
		}
		out = append(out, at)
	}
	return out
}

// GazeLead is where the eyes look, in radians from straight ahead, of a head that faces angle at each of times: ahead of the head when it turns, as they reach what it turns to first, and straight ahead as it stops. A head's small sways leave them where they are. A clip that loops goes on from its start.
func GazeLead(times, angle []float64, loop bool) []float64 {
	const (
		lead = 0.2
		gain = 1.2
		dead = 4 * math.Pi / 180
		far  = 20 * math.Pi / 180
	)
	n := len(times)
	out := make([]float64, n)
	if n < 2 {
		return out
	}
	D := times[n-1]
	at := func(t float64) float64 {
		whole := 0.0
		if t > D {
			if !loop {
				return angle[n-1]
			}
			t, whole = t-D, angle[n-1]-angle[0]
		}
		k, _ := slices.BinarySearch(times, min(t, D))
		if k == 0 {
			return angle[0] + whole
		}
		k = min(k, n-1)
		u := (min(t, D) - times[k-1]) / (times[k] - times[k-1])
		return angle[k-1] + (angle[k]-angle[k-1])*u + whole
	}
	for k, t := range times {
		d := at(t+lead) - angle[k]
		out[k] = math.Copysign(min(far, gain*max(0, math.Abs(d)-dead)), d)
	}
	return out
}

// EffortSquint is how far the eyes narrow, from 0 to 1, at each of times around the moments the hands move at speed, in the figure's own heights a second: a blow or a throw, not an arm raised to wave, which moves at 2.5.
func EffortSquint(times, speed []float64) []float64 {
	const before, after = 0.12, 0.25
	out := make([]float64, len(times))
	for i, s := range speed {
		w := Ease(min(1, max(0, (s-2.5)/1.2)))
		if w <= 0 {
			continue
		}
		for k, t := range times {
			d := t - times[i]
			reach := after
			if d < 0 {
				reach = before
			}
			if x := math.Abs(d) / reach; x < 1 {
				out[k] = max(out[k], w*(1-Ease(max(0, 2*x-1))))
			}
		}
	}
	return out
}
