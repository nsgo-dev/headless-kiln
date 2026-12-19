package mediaaudioprep

import (
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Resampler design: a Kaiser-windowed sinc low-pass evaluated as a polyphase filter bank (Smith, "Digital Audio Resampling"; Crochiere and Rabiner, "Multirate Digital Signal Processing"). The cutoff sits below the lower of the two Nyquist frequencies by resampleRolloff, so the transition band ends at that Nyquist and nothing above it aliases back.
const (
	resampleRolloff   = 0.93 // cutoff as a fraction of the lower Nyquist frequency
	resampleZeroCross = 48   // sinc zero crossings kept on each side of the centre tap
	resampleBeta      = 8.6  // Kaiser beta, about 86 dB of stopband attenuation
	maxPhaseTable     = 4096 // phase counts above this compute their taps per output frame
)

// kernel is a polyphase interpolation filter for output positions at multiples of 1/L input frames.
type kernel struct {
	l      int
	scale  float64 // cutoff as a fraction of the input Nyquist frequency
	half   float64 // half-width in input frames
	taps   int     // taps per phase
	beta   float64
	i0beta float64
	table  [][]float64 // taps of each phase, nil when computed on the fly
}

// newKernel designs the filter that resamples by l/m with the cutoff at rolloff of the lower Nyquist frequency, zeroCross sinc zero crossings each side and Kaiser window beta.
func newKernel(l, m int, rolloff float64, zeroCross int, beta float64) *kernel {
	scale := rolloff * min(1, float64(l)/float64(m))
	half := float64(zeroCross) / scale
	k := &kernel{
		l:      l,
		scale:  scale,
		half:   half,
		taps:   2 * int(math.Ceil(half)),
		beta:   beta,
		i0beta: besselI0(beta),
	}
	if l <= maxPhaseTable {
		k.table = make([][]float64, l)
		for p := range l {
			k.table[p] = k.phaseTaps(p, nil)
		}
	}
	return k
}

// phaseTaps returns the taps of phase p, the output position p/l frames after an input frame, normalized to unit DC gain. Tap j weighs input frame base-(taps/2-1)+j, where base is the frame the position follows.
func (k *kernel) phaseTaps(p int, dst []float64) []float64 {
	if cap(dst) < k.taps {
		dst = make([]float64, k.taps)
	}
	dst = dst[:k.taps]
	frac := float64(p) / float64(k.l)
	var sum float64
	for j := range k.taps {
		d := frac + float64(k.taps/2-1-j)
		w := 0.0
		if u := d / k.half; math.Abs(u) < 1 {
			w = k.scale * sinc(k.scale*d) * besselI0(k.beta*math.Sqrt(1-u*u)) / k.i0beta
		}
		dst[j] = w
		sum += w
	}
	if sum != 0 {
		for j := range dst {
			dst[j] /= sum
		}
	}
	return dst
}

// at returns channel c of the interleaved samples interpolated p/l frames after frame base, with frames outside the clip read as silence.
func (k *kernel) at(samples []float64, channels, c, frames, base, p int) float64 {
	var taps []float64
	if k.table != nil {
		taps = k.table[p]
	} else {
		taps = k.phaseTaps(p, nil)
	}
	return dot(samples, channels, c, frames, base-(k.taps/2-1), taps)
}

// dot returns the sum over j of taps[j] times channel c of frame first+j, frames outside 0..frames-1 counting as 0.
func dot(samples []float64, channels, c, frames, first int, taps []float64) float64 {
	lo := max(0, -first)
	hi := min(len(taps), frames-first)
	var acc float64
	for j := lo; j < hi; j++ {
		acc += samples[(first+j)*channels+c] * taps[j]
	}
	return acc
}

func sinc(x float64) float64 {
	if x == 0 {
		return 1
	}
	px := math.Pi * x
	return math.Sin(px) / px
}

// besselI0 is the zeroth-order modified Bessel function of the first kind, from its power series.
func besselI0(x float64) float64 {
	sum, term := 1.0, 1.0
	half := x / 2
	for k := 1; k < 200; k++ {
		term *= (half / float64(k)) * (half / float64(k))
		sum += term
		if term < sum*1e-17 {
			break
		}
	}
	return sum
}

func gcd(a, b int) int {
	for b != 0 {
		a, b = b, a%b
	}
	return a
}

// Resample returns buf converted to rate Hz by a band-limited polyphase windowed-sinc filter, with round(frames*rate/buf.SampleRate) frames. The filter is symmetric, so the output is not delayed. buf's loop, if any, is scaled to the new rate.
func Resample(buf *audioconv.Buffer, rate int) (*audioconv.Buffer, error) {
	if rate <= 0 {
		return nil, fmt.Errorf("resample: rate %d must be positive", rate)
	}
	if rate == buf.SampleRate {
		return buf.Clone(), nil
	}
	g := gcd(rate, buf.SampleRate)
	l, m := rate/g, buf.SampleRate/g
	frames := buf.Frames()
	outFrames := int((int64(frames)*int64(l) + int64(m)/2) / int64(m))
	k := newKernel(l, m, resampleRolloff, resampleZeroCross, resampleBeta)
	ch := buf.Channels
	out := make([]float64, outFrames*ch)
	var scratch []float64
	for n := range outFrames {
		pos := int64(n) * int64(m)
		base, p := int(pos/int64(l)), int(pos%int64(l))
		taps := scratch
		if k.table != nil {
			taps = k.table[p]
		} else {
			scratch = k.phaseTaps(p, scratch)
			taps = scratch
		}
		first := base - (k.taps/2 - 1)
		for c := range ch {
			out[n*ch+c] = dot(buf.Samples, ch, c, frames, first, taps)
		}
	}
	res := &audioconv.Buffer{SampleRate: rate, Channels: ch, Samples: out}
	if lp := buf.Loop; lp != nil {
		ratio := float64(l) / float64(m)
		s := min(outFrames-1, int(math.Round(float64(lp.Start)*ratio)))
		e := min(outFrames, int(math.Round(float64(lp.End)*ratio)))
		if e > s {
			res.Loop = &audioconv.Loop{Start: s, End: e}
		}
	}
	return res, nil
}
