package mediaaudioprep

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Limiter timing.
const (
	limiterLookahead = 0.005 // seconds the gain starts falling before a peak
	limiterRelease   = 0.080 // seconds for the gain to recover 63% of the way back to 1 after a peak
)

// limit applies a look-ahead true-peak limiter to buf in place so that no frame's true peak (framePeaks) exceeds ceiling, and returns the largest gain reduction as a linear factor (1 for none). The gain at each frame is at most the gain that frame needs: a minimum held over the look-ahead window, averaged over the same window so it ramps down smoothly before the peak, then released exponentially. The gain curve depends only on the samples, so the result is deterministic.
func limit(buf *audioconv.Buffer, ceiling float64) float64 {
	frames := buf.Frames()
	if frames == 0 {
		return 1
	}
	peaks := framePeaks(buf)
	need := make([]float64, frames)
	limited := false
	for i, p := range peaks {
		need[i] = 1
		if p > ceiling {
			need[i] = ceiling / p
			limited = true
		}
	}
	if !limited {
		return 1
	}
	w := max(1, int(math.Round(limiterLookahead*float64(buf.SampleRate))))

	// held[j] is the smallest need over frames j-w+1..j (a sliding-window minimum with a monotonic deque).
	held := make([]float64, frames)
	deque := make([]int, 0, w)
	for j := range frames {
		for len(deque) > 0 && need[deque[len(deque)-1]] >= need[j] {
			deque = deque[:len(deque)-1]
		}
		deque = append(deque, j)
		if deque[0] <= j-w {
			deque = deque[1:]
		}
		held[j] = need[deque[0]]
	}
	// gain[n] is the mean of held over n..n+w-1. Every one of those windows holds frame n, so gain[n] <= need[n]. Frames past the end hold 1.
	gain := make([]float64, frames)
	var sum float64
	at := func(j int) float64 {
		if j < frames {
			return held[j]
		}
		return 1
	}
	for j := range w {
		sum += at(j)
	}
	for n := range frames {
		gain[n] = sum / float64(w)
		sum += at(n+w) - at(n)
	}
	// Release: the gain may rise toward 1 no faster than a one-pole curve, and never above the smoothed need.
	rel := 1 - math.Exp(-1/(limiterRelease*float64(buf.SampleRate)))
	g := gain[0]
	minGain := 1.0
	ch := buf.Channels
	for n := range frames {
		g = min(gain[n], g+(1-g)*rel)
		minGain = min(minGain, g)
		for c := range ch {
			buf.Samples[n*ch+c] *= g
		}
	}
	return minGain
}
