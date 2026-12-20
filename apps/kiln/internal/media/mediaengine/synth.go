package mediaengine

import (
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Loop is one synthesized loop of the set.
type Loop struct {
	// StepRPM is the step's nominal RPM; RPM is the exact RPM the loop was built at, which differs from StepRPM by the rounding to whole engine cycles in whole samples.
	StepRPM int
	RPM     float64
	OnLoad  bool
	// Cycles is the whole number of engine cycles in the loop, and Firings the cylinder firings (pole passes for an electric motor) in them.
	Cycles, Firings int
	// FiringHz is Firings over the loop's length, the firing frequency at RPM.
	FiringHz float64
	// Buf is the mono loop, with its Loop region covering every frame.
	Buf *audioconv.Buffer
}

// Frames is the loop's length in samples.
func (l Loop) Frames() int { return l.Buf.Frames() }

// PeakDBFS is the loop set's sample peak after normalization.
const PeakDBFS = -1.0

// Shaping constants.
const (
	offLoadPulse  = 0.32 // a coasting engine's pulses against full load
	offLoadPop    = 0.05 // chance of an afterfire pop at each firing off load
	popGain       = 1.6  // an afterfire pop against a full-load pulse
	pulseNoise    = 0.15 // the rasp mixed into each combustion pulse
	pulseTauShare = 0.2  // a pulse's time constant is at most this share of the firing interval
	pulseSpan     = 8.0  // a pulse lasts this many time constants
	directExhaust = 0.25 // the share of the unfiltered pulse train in the exhaust
	nyquistShare  = 0.45 // filters and tones stay below this share of the sample rate
	silentRMS     = 1e-12
)

// Synthesize builds every loop o asks for, on-load loops first, each step in rising RPM, and normalizes the set to PeakDBFS with one gain so the loops keep their relative loudness. o must be valid.
func Synthesize(o Options) []Loop {
	var loops []Loop
	steps := o.StepRPMs()
	for li, on := range []bool{true, false} {
		if (on && !o.OnLoad) || (!on && !o.OffLoad) {
			continue
		}
		for i, rpm := range steps {
			rng := rand.New(rand.NewPCG(o.Seed, uint64(li)<<32|uint64(i)))
			loops = append(loops, synthLoop(o, rpm, on, rng))
		}
	}
	peak := 0.0
	for _, l := range loops {
		peak = max(peak, l.Buf.Peak())
	}
	if peak > 0 {
		g := math.Pow(10, PeakDBFS/20) / peak
		for _, l := range loops {
			for i := range l.Buf.Samples {
				l.Buf.Samples[i] *= g
			}
		}
	}
	return loops
}

// synthLoop builds one loop of whole engine cycles: the parts are rendered on a circle of the loop's length, so a pulse that runs past the end continues at the start and every filter runs on in its steady state across the seam.
func synthLoop(o Options, stepRPM int, on bool, rng *rand.Rand) Loop {
	e, rate := o.Engine, float64(o.Rate)
	cycleHz := float64(stepRPM) / 60 / e.CycleRevs()
	cycles := max(1, int(math.Round(float64(o.LoopMs)/1000*cycleHz)))
	n := int(math.Round(float64(cycles) * rate / cycleHz))
	exactCycleHz := float64(cycles) * rate / float64(n)
	firings := cycles * e.Cylinders
	l := Loop{StepRPM: stepRPM, RPM: exactCycleHz * e.CycleRevs() * 60, OnLoad: on, Cycles: cycles, Firings: firings, FiringHz: float64(firings) * rate / float64(n)}
	norm := math.Log(float64(stepRPM)/e.IdleRPM) / math.Log(e.MaxRPM/e.IdleRPM)
	norm = min(1, max(0, norm))
	loadLevel := 1.0
	if !on {
		loadLevel = 0.45
	}
	// firePhase is the position within the firing interval at sample i, in [0, 1).
	firePhase := func(i int) float64 {
		return float64(int64(i)*int64(firings)%int64(n)) / float64(n)
	}

	var mix []float64
	add := func(part []float64, w float64) {
		if w == 0 {
			return
		}
		part = unitRMS(part)
		if mix == nil {
			mix = make([]float64, n)
		}
		for i, v := range part {
			mix[i] += w * v
		}
	}

	if e.Electric {
		add(motorWhine(e, l, n, rate, on, rng), e.Exhaust)
	} else {
		add(exhaust(e, l, n, rate, on, norm, rng), e.Exhaust)
	}

	// Intake (air for an electric motor): band-limited noise breathing with each firing.
	intakeFilter := bandPass(o.Rate, min(900+2200*norm, 0.8*nyquistShare*rate), 0.9)
	if e.Electric {
		intakeFilter = butterworth(o.Rate, min(2000, nyquistShare*rate), false)
	}
	intake := circular(intakeFilter, whiteNoise(n, rng))
	for i := range intake {
		intake[i] *= 0.35 + 0.65*(0.5+0.5*math.Cos(2*math.Pi*firePhase(i)))
	}
	add(intake, e.Intake*loadLevel*(0.3+0.7*norm))

	// Mechanical: high-passed noise ticking with each firing, the valve train and injectors.
	mech := circular(butterworth(o.Rate, min(3500, nyquistShare*rate), true), whiteNoise(n, rng))
	for i := range mech {
		mech[i] *= math.Exp(-10 * firePhase(i))
	}
	add(mech, e.Mechanical*(0.3+0.7*norm))

	// Propeller: a thump of low-passed air and a tone at each blade pass.
	if e.PropPasses > 0 && e.Prop > 0 {
		passes := int64(cycles * e.PropPasses)
		air := circular(butterworth(o.Rate, min(700, nyquistShare*rate), false), whiteNoise(n, rng))
		prop := make([]float64, n)
		for i := range prop {
			ph := 2 * math.Pi * float64(int64(i)*passes%int64(n)) / float64(n)
			b := math.Pow(0.5-0.5*math.Cos(ph), 3)
			prop[i] = air[i]*b + 0.5*math.Sin(ph)
		}
		add(prop, e.Prop*(0.6+0.4*loadLevel))
	}

	loudness := 0.55 + 0.45*norm
	if !on {
		loudness = 0.3 + 0.25*norm
	}
	var mean float64
	for _, v := range mix {
		mean += v
	}
	mean /= float64(n)
	for i := range mix {
		mix[i] = (mix[i] - mean) * loudness
	}
	mix = rotateToZeroCrossing(mix)
	l.Buf = &audioconv.Buffer{SampleRate: o.Rate, Channels: 1, Samples: mix, Loop: &audioconv.Loop{Start: 0, End: n}}
	return l
}

// exhaust renders the combustion pulses of every firing through the exhaust's resonances and low-pass.
func exhaust(e Engine, l Loop, n int, rate float64, on bool, norm float64, rng *rand.Rand) []float64 {
	interval := float64(n) / float64(l.Firings)
	tau := min(e.PulseMs/1000*rate, pulseTauShare*interval)
	exc := make([]float64, n)
	level := 1.0
	if !on {
		level = offLoadPulse
	}
	for k := range l.Cycles {
		for c := range e.Cylinders {
			t := (float64(k)+e.angle(c))*float64(n)/float64(l.Cycles) + e.Jitter*interval*(2*rng.Float64()-1)
			a := level * e.gain(c) * (1 + e.AmpJitter*(2*rng.Float64()-1))
			addPulse(exc, t, a, tau, rng)
			if !on && rng.Float64() < offLoadPop {
				addPulse(exc, t+0.3*interval, popGain*(0.6+0.4*rng.Float64()), 0.35*tau, rng)
			}
		}
	}
	r := int(rate)
	out := make([]float64, n)
	for _, res := range e.Resonances {
		if res.Hz >= nyquistShare*rate {
			continue
		}
		y := circular(bandPass(r, res.Hz, res.Q), exc)
		for i, v := range y {
			out[i] += res.Gain * v
		}
	}
	for i, v := range exc {
		out[i] += directExhaust * v
	}
	cut := e.Brightness * (0.55 + 0.45*norm)
	if !on {
		cut *= 0.55
	}
	return circular(butterworth(r, min(cut, nyquistShare*rate), false), out)
}

// addPulse adds a combustion pulse a*(t/tau)*exp(1-t/tau) starting at fractional sample t, with a share of decaying noise for its rasp, wrapping around the end of x.
func addPulse(x []float64, t, a, tau float64, rng *rand.Rand) {
	n := len(x)
	i0 := int(math.Floor(t))
	span := int(math.Ceil(pulseSpan*tau)) + 1
	for j := range span {
		dt := (float64(i0+j) - t) / tau
		if dt < 0 {
			rng.Float64() // keep the stream's length independent of where the pulse starts
			continue
		}
		v := a * (dt*math.Exp(1-dt) + pulseNoise*math.Exp(-dt/2)*(2*rng.Float64()-1))
		x[((i0+j)%n+n)%n] += v
	}
}

// motorWhine renders an electric motor's whine at the harmonics of its pole pass frequency and its gear whine, every tone a whole number of periods in the loop.
func motorWhine(e Engine, l Loop, n int, rate float64, on bool, rng *rand.Rand) []float64 {
	out := make([]float64, n)
	revs := int64(l.Cycles) // an electric engine cycle is one revolution
	tone := func(cyclesInLoop int64, g float64) {
		if g == 0 || float64(cyclesInLoop)*rate/float64(n) >= nyquistShare*rate {
			return
		}
		phase := 2 * math.Pi * rng.Float64()
		for i := range out {
			out[i] += g * math.Sin(2*math.Pi*float64(int64(i)*cyclesInLoop%int64(n))/float64(n)+phase)
		}
	}
	hg, gg := 1.0, 1.0
	if !on {
		hg, gg = 0.55, 0.7
	}
	for k, g := range e.Harmonics {
		tone(int64(k+1)*int64(l.Firings), hg*g)
	}
	if e.GearOrder > 0 {
		tone(int64(e.GearOrder)*revs, gg*e.GearGain)
	}
	// The rotor's eccentricity sways the whine once a revolution.
	for i := range out {
		out[i] *= 1 + 0.08*math.Sin(2*math.Pi*float64(int64(i)*revs%int64(n))/float64(n))
	}
	return out
}

func whiteNoise(n int, rng *rand.Rand) []float64 {
	x := make([]float64, n)
	for i := range x {
		x[i] = 2*rng.Float64() - 1
	}
	return x
}

// unitRMS scales x to an RMS of 1, leaving silence alone.
func unitRMS(x []float64) []float64 {
	var s float64
	for _, v := range x {
		s += v * v
	}
	rms := math.Sqrt(s / float64(max(1, len(x))))
	if rms < silentRMS {
		return x
	}
	for i := range x {
		x[i] /= rms
	}
	return x
}

// rotateToZeroCrossing turns the periodic x so it starts at its gentlest rising zero crossing, x[n-1] < 0 <= x[0], which leaves the loop the same and its first sample near zero for players that ignore loop points.
func rotateToZeroCrossing(x []float64) []float64 {
	n := len(x)
	best, slope := -1, math.Inf(1)
	for i := range x {
		prev := x[(i-1+n)%n]
		if prev < 0 && x[i] >= 0 && x[i]-prev < slope {
			best, slope = i, x[i]-prev
		}
	}
	if best <= 0 {
		return x
	}
	return append(append(make([]float64, 0, n), x[best:]...), x[:best]...)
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

// bandPass returns the RBJ cookbook constant 0 dB peak gain band pass at f with quality q.
func bandPass(rate int, f, q float64) biquad {
	w := 2 * math.Pi * f / float64(rate)
	cw, alpha := math.Cos(w), math.Sin(w)/(2*q)
	a0 := 1 + alpha
	return biquad{b0: alpha / a0, b1: 0, b2: -alpha / a0, a1: -2 * cw / a0, a2: (1 - alpha) / a0}
}

// circular filters the periodic x in its steady state: whole passes over x settle the filter's state until what is left of its start has decayed below 1e-12, and the next pass, started from that state, is the output, so the end of the loop flows into its start as it does on a player looping it.
func circular(q biquad, x []float64) []float64 {
	// The poles of these filters are a complex pair of radius sqrt(a2).
	settle := math.Log(1e-12) / math.Log(math.Sqrt(min(max(q.a2, 1e-6), 1-1e-9)))
	passes := 1 + int(math.Ceil(settle/float64(len(x))))
	y := make([]float64, len(x))
	var x1, x2, y1, y2 float64
	for pass := range passes + 1 {
		for i, v := range x {
			o := q.b0*v + q.b1*x1 + q.b2*x2 - q.a1*y1 - q.a2*y2
			x2, x1, y2, y1 = x1, v, y1, o
			if pass == passes {
				y[i] = o
			}
		}
	}
	return y
}
