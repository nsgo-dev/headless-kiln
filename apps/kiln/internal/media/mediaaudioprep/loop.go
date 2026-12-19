package mediaaudioprep

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Automatic loop crossfade bounds, in seconds.
const (
	autoCrossfadeMin = 0.010
	autoCrossfadeMax = 0.250
	matchWindow      = 0.002 // seconds of waveform a fixed-length crossfade's loop end is matched on
)

// LoopOptions picks how a clip is made to loop.
type LoopOptions struct {
	// Crossfade is the crossfade length in frames; 0 with Auto set picks it.
	Crossfade int
	// Auto picks the crossfade length, an eighth of the clip within 10..250 ms and at most a third of it, and searches a crossfade's length of candidate loop ends for the one whose continuation correlates best with the head.
	Auto bool
}

// LoopResult describes the loop Loop made.
type LoopResult struct {
	// Start and End are the loop's frames, End exclusive: Start is always 0, so engines that loop a whole clip or sprite segment play it seamlessly.
	Start, End int
	// Crossfade is the crossfade length in frames.
	Crossfade int
	// ZeroCrossing is false when no zero crossing with the head's slope was found near the end, and the end was placed without one.
	ZeroCrossing bool
}

// Loop makes buf loop seamlessly over its whole length by folding its tail into its head with an equal-power crossfade. The loop end e is a zero crossing of the channel sum whose slope has the head's sign, chosen near frames-crossfade by how well the audio from e matches the head; the crossfade then blends the tail from e into the first crossfade frames (from the tail alone at frame 0 to the head alone at the last), and the frames from e on are dropped. Looping 0..e then plays frame e-1 followed by what followed it in the source, frame e.
func Loop(buf *audioconv.Buffer, o LoopOptions) (*audioconv.Buffer, LoopResult, error) {
	frames := buf.Frames()
	rate := float64(buf.SampleRate)
	d := o.Crossfade
	if o.Auto && d == 0 {
		d = int(math.Round(min(max(float64(frames)/8, autoCrossfadeMin*rate), autoCrossfadeMax*rate)))
		d = min(d, frames/3)
	}
	if d < 1 {
		return nil, LoopResult{}, errors.New("loop: the crossfade must be at least one frame")
	}
	if frames < 3*d {
		return nil, LoopResult{}, fmt.Errorf("loop: a %.0f ms clip is too short for a %.0f ms crossfade; it needs three times the crossfade", 1000*float64(frames)/rate, 1000*float64(d)/rate)
	}
	m := mono(buf)
	rising := len(m) < 2 || m[1] >= m[0]
	target := frames - d

	var lo, hi int
	if o.Auto {
		lo, hi = target-d, target
	} else {
		r := max(1, min(d/2, int(math.Round(zeroSearch*rate))))
		lo, hi = target-r, target
	}
	lo = max(lo, 2*d)

	w := d
	if !o.Auto {
		w = max(1, min(d, int(math.Round(matchWindow*rate))))
	}
	best, bestCost := target, math.Inf(1)
	found := false
	for e := hi; e >= lo; e-- {
		if (m[e-1] < 0) == (m[e] < 0) && m[e] != 0 {
			continue
		}
		if (m[e] >= m[e-1]) != rising {
			continue
		}
		var cost float64
		if o.Auto {
			var xy, xx, yy float64
			for k := range w {
				xy += m[e+k] * m[k]
				xx += m[e+k] * m[e+k]
				yy += m[k] * m[k]
			}
			cost = 1
			if xx > 0 && yy > 0 {
				cost = -xy / math.Sqrt(xx*yy)
			}
		} else {
			for k := range w {
				diff := m[e+k] - m[k]
				cost += diff * diff
			}
		}
		if cost < bestCost {
			best, bestCost, found = e, cost, true
		}
	}
	e := best
	ch := buf.Channels
	out := make([]float64, e*ch)
	copy(out, buf.Samples[:e*ch])
	for k := range d {
		theta := math.Pi / 2 * float64(k) / float64(d)
		fadeOut, fadeIn := math.Cos(theta), math.Sin(theta)
		for c := range ch {
			out[k*ch+c] = buf.Samples[(e+k)*ch+c]*fadeOut + buf.Samples[k*ch+c]*fadeIn
		}
	}
	res := &audioconv.Buffer{SampleRate: buf.SampleRate, Channels: ch, Samples: out, Loop: &audioconv.Loop{Start: 0, End: e}}
	return res, LoopResult{Start: 0, End: e, Crossfade: d, ZeroCrossing: found}, nil
}

// SeamReport measures a loop seam: how far each of the two frames whose prediction spans the seam is from the straight-line continuation of the two frames before it, as an RMS over both and every channel, next to the same measure over every frame of the loop, the clip's typical value. A click shows as Seam far above Typical.
type SeamReport struct {
	Seam, Typical float64
}

// Seam measures the seam of buf looped over frames start..end (end exclusive).
func Seam(buf *audioconv.Buffer, start, end int) SeamReport {
	ch := buf.Channels
	x := func(i, c int) float64 { return buf.Samples[i*ch+c] }
	if end-start < 3 {
		return SeamReport{}
	}
	var seam float64
	for c := range ch {
		e0 := x(start, c) - (2*x(end-1, c) - x(end-2, c))
		e1 := x(start+1, c) - (2*x(start, c) - x(end-1, c))
		seam += e0*e0 + e1*e1
	}
	var typical float64
	for i := start + 2; i < end; i++ {
		for c := range ch {
			e := x(i, c) - (2*x(i-1, c) - x(i-2, c))
			typical += e * e
		}
	}
	return SeamReport{
		Seam:    math.Sqrt(seam / float64(2*ch)),
		Typical: math.Sqrt(typical / float64(ch*(end-start-2))),
	}
}
