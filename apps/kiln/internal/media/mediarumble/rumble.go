// Package mediarumble derives controller rumble and haptic patterns from sound effects for kiln rumble, as Core Haptics export tools, Nice Vibrations and Wwise motion do: the motors follow the sound's envelope, split at a crossover into a low band for the heavy motor and a high band for the light one, with sharp pulses at its transients.
package mediarumble

import (
	"errors"
	"fmt"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// DefaultStepMs matches defaultRumblePulseInterval in NSGo Game's pkg/input/haptics.go, how often Haptics repeats a mobile haptic pulse during a rumble, so a step is never shorter than a pulse.
const DefaultStepMs = 50

// Options shape a pattern.
type Options struct {
	// StepMs is the length of a step; a pattern changes strength at most once a step.
	StepMs int
	// MaxMs caps the pattern's length; the rest of the sound is not analysed. 0 means no cap.
	MaxMs int
	// Gain multiplies every strength after the envelope is normalized to its peak.
	Gain float64
	// Gamma is the exponent applied to the normalized envelope before Gain; below 1 it lifts quiet tails.
	Gamma float64
	// Threshold turns strengths below it off.
	Threshold float64
	// CrossoverHz splits the low band (heavy motor) from the high band (light motor).
	CrossoverHz float64
}

// DefaultOptions are kiln rumble's defaults.
func DefaultOptions() Options {
	return Options{StepMs: DefaultStepMs, MaxMs: 10000, Gain: 1, Gamma: 1, Threshold: 0.05, CrossoverHz: 150}
}

// Validate reports the first option Analyze cannot use.
func (o Options) Validate() error {
	switch {
	case o.StepMs < 1 || o.StepMs > 1000:
		return fmt.Errorf("step-ms must lie in 1..1000, got %d", o.StepMs)
	case o.MaxMs < 0:
		return fmt.Errorf("max-ms must not be negative, got %d", o.MaxMs)
	case math.IsNaN(o.Gain) || o.Gain <= 0 || o.Gain > 100:
		return fmt.Errorf("gain must lie in 0..100 and above 0, got %g", o.Gain)
	case math.IsNaN(o.Gamma) || o.Gamma < 0.1 || o.Gamma > 10:
		return fmt.Errorf("gamma must lie in 0.1..10, got %g", o.Gamma)
	case math.IsNaN(o.Threshold) || o.Threshold < 0 || o.Threshold >= 1:
		return fmt.Errorf("threshold must lie in 0..1 and below 1, got %g", o.Threshold)
	case math.IsNaN(o.CrossoverHz) || o.CrossoverHz < 20 || o.CrossoverHz > 2000:
		return fmt.Errorf("crossover must lie in 20..2000 Hz, got %g", o.CrossoverHz)
	}
	return nil
}

// Analysis constants: the envelope has one point a millisecond.
const (
	windowMs      = 10   // RMS window of the motor envelopes
	fastWindowMs  = 5    // RMS window of the transient detector
	attackMs      = 2.0  // attack time constant of the envelope smoothing
	releaseMs     = 40.0 // release time constant of the envelope smoothing
	onsetLookMs   = 30   // a transient rises above the mean of this many milliseconds before it
	onsetPeakMs   = 10   // a transient's strength is its peak within this many milliseconds
	onsetRatio    = 2.0  // a transient at least doubles the level before it (+6 dB)
	onsetMargin   = 0.05 // and rises by at least this much of the clip's peak
	refractoryMs  = 50   // transients are at least this far apart
	silenceRMS    = 1e-4 // a clip whose RMS envelope never reaches this (-80 dBFS) is silent
	bandFloor     = 0.25 // each band is normalized to its own peak, or to this share (-12 dB) of the louder band's peak when it is quieter, so a minor band stays minor
	strengthScale = 100  // strengths are rounded to 1/strengthScale, so equal neighbours merge
)

// Transient is a sharp attack in the sound, played as a short pulse.
type Transient struct {
	// Ms is where it starts, from the start of the clip.
	Ms int
	// Strength is its peak strength in [0, 1], after Gain and Gamma.
	Strength float64
	// Sharpness is the share of its level in the high band, in [0, 1].
	Sharpness float64
}

// Step is one segment of a pattern, the shape of NSGo Game's input.RumbleStep: motor strengths in [0, 1] held for Ms milliseconds, both 0 for a pause.
type Step struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
	Ms   int     `json:"ms"`
}

// Analysis is a clip's envelopes, transients and quantized steps.
type Analysis struct {
	SampleRate int
	// SourceMs is the clip's length; DurationMs is the analysed length, SourceMs capped by Options.MaxMs.
	SourceMs, DurationMs int
	Truncated            bool
	// Wave is the analysed sound mixed to mono.
	Wave []float64
	// Low, High and Intensity are the heavy motor, light motor and full-band strengths, and Sharpness the share of the level in the high band, one point a millisecond, all in [0, 1].
	Low, High, Intensity, Sharpness []float64
	Transients                      []Transient
	// StepMs is the step length the steps were quantized to.
	StepMs int
	// Steps cover DurationMs with equal neighbours merged; a silent clip has none.
	Steps []Step
	// StepIntensity and StepSharpness are the full-band strength and sharpness of each StepMs slot (before merging), for formats with one actuator.
	StepIntensity, StepSharpness []float64
}

// Analyze derives the rumble of buf with o, which must be valid.
func Analyze(buf *audioconv.Buffer, o Options) (Analysis, error) {
	if buf == nil || buf.SampleRate <= 0 || buf.Channels <= 0 {
		return Analysis{}, errors.New("no audio")
	}
	rate := buf.SampleRate
	if o.CrossoverHz >= 0.45*float64(rate) {
		return Analysis{}, fmt.Errorf("crossover %g Hz is too close to the Nyquist frequency of %d Hz audio", o.CrossoverHz, rate)
	}
	frames := buf.Frames()
	a := Analysis{SampleRate: rate, StepMs: o.StepMs, SourceMs: msOf(frames, rate)}
	if o.MaxMs > 0 && a.SourceMs > o.MaxMs {
		frames = min(frames, int(math.Round(float64(o.MaxMs)*float64(rate)/1000)))
		a.Truncated = true
	}
	a.DurationMs = msOf(frames, rate)
	mono := make([]float64, frames)
	for i := range mono {
		var s float64
		for c := range buf.Channels {
			s += buf.Samples[i*buf.Channels+c]
		}
		mono[i] = s / float64(buf.Channels)
	}
	a.Wave = mono
	n := a.DurationMs
	if n == 0 {
		return a, nil
	}

	low := lr4(mono, rate, o.CrossoverHz, false)
	high := lr4(mono, rate, o.CrossoverHz, true)
	full := smooth(rmsEnvelope(mono, rate, n, windowMs))
	lowEnv := smooth(rmsEnvelope(low, rate, n, windowMs))
	highEnv := smooth(rmsEnvelope(high, rate, n, windowMs))
	fast := rmsEnvelope(mono, rate, n, fastWindowMs)

	peak, lowPeak, highPeak := 0.0, 0.0, 0.0
	for i := range n {
		peak, lowPeak, highPeak = max(peak, full[i]), max(lowPeak, lowEnv[i]), max(highPeak, highEnv[i])
	}
	bandPeak := max(lowPeak, highPeak)
	a.Low, a.High, a.Intensity, a.Sharpness = make([]float64, n), make([]float64, n), make([]float64, n), make([]float64, n)
	if peak < silenceRMS || bandPeak < silenceRMS {
		return a, nil
	}
	for i := range n {
		a.Intensity[i] = o.shape(full[i] / peak)
		a.Low[i] = o.shape(lowEnv[i] / max(lowPeak, bandFloor*bandPeak))
		a.High[i] = o.shape(highEnv[i] / max(highPeak, bandFloor*bandPeak))
		if s := lowEnv[i] + highEnv[i]; s > silenceRMS*1e-3 && a.Intensity[i] > 0 {
			a.Sharpness[i] = highEnv[i] / s
		}
	}
	a.Transients = transients(fast, a.Sharpness, o)
	a.quantize(o)
	return a, nil
}

// shape applies Gamma, Gain and Threshold to a normalized level.
func (o Options) shape(v float64) float64 {
	s := min(1, o.Gain*math.Pow(max(0, v), o.Gamma))
	if s < o.Threshold || s <= 0 {
		return 0
	}
	return s
}

func msOf(frames, rate int) int {
	return int(math.Round(float64(frames) * 1000 / float64(rate)))
}

// biquad is a direct form I second-order section.
type biquad struct{ b0, b1, b2, a1, a2 float64 }

// butterworth returns the RBJ cookbook Butterworth (Q = 1/sqrt 2) low or high pass at f.
func butterworth(rate int, f float64, highPass bool) biquad {
	w := 2 * math.Pi * f / float64(rate)
	cw, alpha := math.Cos(w), math.Sin(w)/math.Sqrt2
	a0 := 1 + alpha
	q := biquad{a1: -2 * cw / a0, a2: (1 - alpha) / a0}
	if highPass {
		q.b0, q.b1, q.b2 = (1+cw)/2/a0, -(1+cw)/a0, (1+cw)/2/a0
	} else {
		q.b0, q.b1, q.b2 = (1-cw)/2/a0, (1-cw)/a0, (1-cw)/2/a0
	}
	return q
}

func (q biquad) run(x []float64) []float64 {
	y := make([]float64, len(x))
	var x1, x2, y1, y2 float64
	for i, v := range x {
		o := q.b0*v + q.b1*x1 + q.b2*x2 - q.a1*y1 - q.a2*y2
		x2, x1, y2, y1 = x1, v, y1, o
		y[i] = o
	}
	return y
}

// lr4 is a fourth-order Linkwitz-Riley low or high pass at f: two Butterworth sections in series, -6 dB at f with 24 dB an octave beyond it.
func lr4(x []float64, rate int, f float64, highPass bool) []float64 {
	q := butterworth(rate, f, highPass)
	return q.run(q.run(x))
}

// rmsEnvelope returns n points, one a millisecond, each the RMS of x over windowMs centred on that millisecond.
func rmsEnvelope(x []float64, rate, n, win int) []float64 {
	sq := make([]float64, len(x)+1)
	for i, v := range x {
		sq[i+1] = sq[i] + v*v
	}
	half := float64(win) / 2
	out := make([]float64, n)
	for i := range out {
		c := (float64(i) + 0.5) / 1000 * float64(rate)
		lo := max(0, int(math.Floor(c-half*float64(rate)/1000)))
		hi := min(len(x), int(math.Ceil(c+half*float64(rate)/1000)))
		if hi <= lo {
			continue
		}
		out[i] = math.Sqrt(max(0, sq[hi]-sq[lo]) / float64(hi-lo))
	}
	return out
}

// smooth follows env with a one-pole attack/release follower at one point a millisecond, so a hit rises at once and decays over the release time.
func smooth(env []float64) []float64 {
	att, rel := math.Exp(-1/attackMs), math.Exp(-1/releaseMs)
	out := make([]float64, len(env))
	var y float64
	for i, v := range env {
		k := rel
		if v > y {
			k = att
		}
		y = v + k*(y-v)
		out[i] = y
	}
	return out
}

// transients finds onsets in the fast envelope: a millisecond whose level at least doubles the mean of the onsetLookMs before it and rises by onsetMargin of the clip's peak, at least refractoryMs after the previous onset.
func transients(fast, sharp []float64, o Options) []Transient {
	peak := 0.0
	for _, v := range fast {
		peak = max(peak, v)
	}
	if peak < silenceRMS {
		return nil
	}
	var out []Transient
	last := -refractoryMs
	var sum float64
	for i, v := range fast {
		before := 0.0
		if k := min(i, onsetLookMs); k > 0 {
			before = sum / float64(k)
		}
		sum += v
		if i >= onsetLookMs {
			sum -= fast[i-onsetLookMs]
		}
		lv, lb := v/peak, before/peak
		if i-last < refractoryMs || lv < onsetRatio*lb || lv-lb < onsetMargin {
			continue
		}
		top, at := 0.0, i
		for j := i; j < min(len(fast), i+onsetPeakMs); j++ {
			if fast[j] > top {
				top, at = fast[j], j
			}
		}
		s := o.shape(top / peak)
		if s == 0 {
			continue
		}
		out = append(out, Transient{Ms: i, Strength: round(s), Sharpness: round(sharp[at])})
		last = i
	}
	return out
}

// quantize averages the curves over each step slot, taking the peak instead in a slot that holds a transient so a short hit keeps its strength, then merges equal neighbours.
func (a *Analysis) quantize(o Options) {
	n, step := a.DurationMs, o.StepMs
	hit := map[int]bool{}
	for _, t := range a.Transients {
		hit[t.Ms/step] = true
	}
	var raw []Step
	for k := 0; k*step < n; k++ {
		lo, hi := k*step, min(n, (k+1)*step)
		var l, h, in, sh, shw float64
		for i := lo; i < hi; i++ {
			if hit[k] {
				l, h, in = max(l, a.Low[i]), max(h, a.High[i]), max(in, a.Intensity[i])
			} else {
				l, h, in = l+a.Low[i], h+a.High[i], in+a.Intensity[i]
			}
			sh += a.Sharpness[i] * a.Intensity[i]
			shw += a.Intensity[i]
		}
		if !hit[k] {
			w := float64(hi - lo)
			l, h, in = l/w, h/w, in/w
		}
		if shw > 0 {
			sh /= shw
		}
		l, h, in = a.cut(l, o), a.cut(h, o), a.cut(in, o)
		if in == 0 {
			sh = 0
		}
		raw = append(raw, Step{Low: l, High: h, Ms: hi - lo})
		a.StepIntensity = append(a.StepIntensity, in)
		a.StepSharpness = append(a.StepSharpness, round(sh))
	}
	active := false
	for _, s := range raw {
		if s.Low > 0 || s.High > 0 {
			active = true
			break
		}
	}
	if !active {
		return
	}
	for _, s := range raw {
		if m := len(a.Steps) - 1; m >= 0 && a.Steps[m].Low == s.Low && a.Steps[m].High == s.High {
			a.Steps[m].Ms += s.Ms
			continue
		}
		a.Steps = append(a.Steps, s)
	}
}

// cut rounds a slot's strength and turns it off below the threshold.
func (a *Analysis) cut(v float64, o Options) float64 {
	v = round(v)
	if v < o.Threshold || v <= 0 {
		return 0
	}
	return min(1, v)
}

func round(v float64) float64 {
	return math.Round(v*strengthScale) / strengthScale
}
