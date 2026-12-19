package mediaaudioprep

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// zeroSearch is how far, in seconds, a cut may move to reach a zero crossing.
const zeroSearch = 0.010

// mono returns the channel sum of each frame of buf, the signal zero crossings are found on.
func mono(buf *audioconv.Buffer) []float64 {
	frames := buf.Frames()
	out := make([]float64, frames)
	for i := range frames {
		var s float64
		for c := range buf.Channels {
			s += buf.Samples[i*buf.Channels+c]
		}
		out[i] = s
	}
	return out
}

// crossing reports whether the signal crosses zero between frames i-1 and i, or is zero at i, and the one of the two frames nearer zero.
func crossing(m []float64, i int) (int, bool) {
	if i <= 0 || i >= len(m) {
		return 0, false
	}
	if m[i] != 0 && (m[i-1] < 0) == (m[i] < 0) {
		return 0, false
	}
	if math.Abs(m[i-1]) < math.Abs(m[i]) {
		return i - 1, true
	}
	return i, true
}

// nearestCrossing returns the zero-crossing frame nearest from, searching lo..hi (both inclusive) outward from it, earlier frames first at each distance, and false when there is none.
func nearestCrossing(m []float64, from, lo, hi int) (int, bool) {
	lo, hi = max(lo, 1), min(hi, len(m)-1)
	for d := 0; from-d >= lo || from+d <= hi; d++ {
		if i := from - d; i >= lo {
			if f, ok := crossing(m, i); ok {
				return f, true
			}
		}
		if i := from + d; d > 0 && i <= hi {
			if f, ok := crossing(m, i); ok {
				return f, true
			}
		}
	}
	return from, false
}

// TrimResult says where Trim cut.
type TrimResult struct {
	// Start is the first frame kept and End the frame after the last, in the input's frames.
	Start, End int
	// Silent is true when no frame rose above the threshold; nothing was cut.
	Silent bool
}

// Trim returns buf without its leading and trailing frames below threshold (a linear amplitude, on every channel), keeping preroll frames before the first loud frame. Each cut then moves to the nearest zero crossing of the channel sum within 10 ms, the start never past the first loud frame and the end never before the last, so the clip starts and ends near zero and no click is cut in.
func Trim(buf *audioconv.Buffer, threshold float64, preroll int) (*audioconv.Buffer, TrimResult) {
	frames := buf.Frames()
	ch := buf.Channels
	loud := func(i int) bool {
		for c := range ch {
			if math.Abs(buf.Samples[i*ch+c]) > threshold {
				return true
			}
		}
		return false
	}
	first, last := -1, -1
	for i := range frames {
		if loud(i) {
			first = i
			break
		}
	}
	if first < 0 {
		return buf.Clone(), TrimResult{Start: 0, End: frames, Silent: true}
	}
	for i := frames - 1; i >= first; i-- {
		if loud(i) {
			last = i
			break
		}
	}
	m := mono(buf)
	win := max(1, int(math.Round(zeroSearch*float64(buf.SampleRate))))

	start := max(0, first-preroll)
	if start > 0 {
		if f, ok := nearestCrossing(m, start, start-win, first); ok {
			start = f
		}
	}
	end := frames
	if last+1 < frames {
		end = last + 1
		if f, ok := nearestCrossing(m, last+1, last+1, last+1+win); ok {
			end = f + 1
		}
	}
	out := &audioconv.Buffer{SampleRate: buf.SampleRate, Channels: ch, Samples: append([]float64(nil), buf.Samples[start*ch:end*ch]...)}
	return out, TrimResult{Start: start, End: end}
}
