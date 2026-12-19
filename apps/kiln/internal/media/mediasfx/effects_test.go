package mediasfx

import (
	"math"
	"testing"
)

// steady is a long sustained tone without filters or effects: a 0.3 start frequency (321 Hz) held for 0.5 s.
func steady(w Wave) Params {
	p := Defaults()
	p.Wave, p.Sustain, p.Decay, p.HighPass = w, 0.7, 0, 0
	return p
}

func rms(x []float64) float64 {
	var s float64
	for _, v := range x {
		s += v * v
	}
	return math.Sqrt(s / float64(len(x)))
}

// band returns the share of x's power, over 4096 samples from from, in bins lo..hi.
func band(x []float64, from, lo, hi int) float64 {
	p := powerSpectrum(x[from:], 4096)
	var in, all float64
	for i, v := range p {
		all += v
		if i >= lo && i <= hi {
			in += v
		}
	}
	return in / all
}

func pitchOK(t *testing.T, name string, p Params, tol float64) {
	t.Helper()
	n, ok, _, _ := pitchCheck(Synthesize(p).Samples, modelOf(p), tol)
	if n < 10 || float64(ok) < 0.9*float64(n) {
		t.Errorf("%s: %d of %d periods match the model", name, ok, n)
	}
}

func TestEffects(t *testing.T) {
	t.Run("waves", func(t *testing.T) {
		for _, w := range []Wave{Square, Sawtooth, Sine} {
			p := steady(w)
			pitchOK(t, string(w), p, 0.03)
			x := Synthesize(p).Samples
			if hz := SynthRate / median(diffs(risingCrossings(x))); math.Abs(hz-Hz(0.3)) > 0.03*Hz(0.3) {
				t.Errorf("%s: %.1f Hz, want %.1f", w, hz, Hz(0.3))
			}
		}
	})
	t.Run("duty", func(t *testing.T) {
		for _, duty := range []float64{0, 0.5, 0.8} {
			p := steady(Square)
			p.Duty = duty
			x := Synthesize(p).Samples[2000:20000]
			high := 0
			for _, v := range x {
				if v > 0 {
					high++
				}
			}
			if got, want := float64(high)/float64(len(x)), 0.5-duty/2; math.Abs(got-want) > 0.02 {
				t.Errorf("duty %g: high %.3f of the time, want %.3f", duty, got, want)
			}
		}
	})
	t.Run("duty sweep", func(t *testing.T) {
		p := steady(Square)
		p.DutySweep = 0.5 // the high part shrinks by 1/40000 of a period a sample
		x := Synthesize(p).Samples
		early, late := highShare(x[200:1200]), highShare(x[15500:16500])
		if early < 0.45 || late > early-0.3 {
			t.Errorf("high share %.3f -> %.3f, want it to shrink by about 0.35", early, late)
		}
	})
	t.Run("supersampling", func(t *testing.T) {
		p := steady(Square)
		p.Frequency = 0.9 // a 2.9 kHz square, 15.4 samples a period
		x := Synthesize(p).Samples[2000:4000]
		var peak float64
		for _, v := range x {
			peak = max(peak, math.Abs(v))
		}
		between := 0
		for _, v := range x {
			if math.Abs(v) < 0.9*peak {
				between++
			}
		}
		// Each edge falls inside an output sample, which averages 8 steps, so about one sample an edge lies between the levels.
		if between < 150 {
			t.Errorf("%d of %d samples between the square's levels, want the 8x supersampled edges", between, len(x))
		}
	})
	t.Run("slide and delta slide", func(t *testing.T) {
		for _, c := range []struct{ slide, delta float64 }{{0.3, 0}, {-0.3, 0}, {0, 0.3}, {0.2, -0.4}} {
			p := steady(Sine)
			p.Sustain = 0.3 // 9000 samples, before the pitch leaves the audible range
			p.Slide, p.DeltaSlide = c.slide, c.delta
			pitchOK(t, "slide", p, 0.04)
		}
	})
	t.Run("min frequency", func(t *testing.T) {
		p := steady(Sine)
		p.Slide, p.MinFrequency = -0.3, 0.2
		m := modelOf(p)
		x := Synthesize(p).Samples
		if len(x) != m.frames || m.frames >= len(modelOf(steady(Sine)).period) {
			t.Fatalf("%d samples, model %d; the cutoff should end it before the envelope", len(x), m.frames)
		}
		pitchOK(t, "min frequency", p, 0.04)
		// The last period, over which the pitch still falls by about 8%, ends at the cutoff.
		c := risingCrossings(x)
		last := c[len(c)-1] - c[len(c)-2]
		if want := PeriodAt(0.2) / Supersample; math.Abs(last-want) > 0.1*want {
			t.Errorf("last period %.2f samples, want the cutoff's %.2f", last, want)
		}
	})
	t.Run("vibrato", func(t *testing.T) {
		p := steady(Sine)
		p.VibratoDepth, p.VibratoSpeed = 0.4, 0.3
		pitchOK(t, "vibrato", p, 0.04)
		periods := diffs(risingCrossings(Synthesize(p).Samples))
		lo, hi := periods[0], periods[0]
		for _, v := range periods {
			lo, hi = min(lo, v), max(hi, v)
		}
		// The period swings by ±20%.
		if hi/lo < 1.3 {
			t.Errorf("period swings %.2f..%.2f, want ±20%%", lo, hi)
		}
	})
	t.Run("arpeggio", func(t *testing.T) {
		for _, change := range []float64{0.5, -0.3} {
			p := steady(Sine)
			p.ArpeggioChange, p.ArpeggioSpeed = change, 0.6
			m := modelOf(p)
			if len(m.jumps) != 1 {
				t.Fatalf("model jumps %v", m.jumps)
			}
			pitchOK(t, "arpeggio", p, 0.03)
			x := Synthesize(p).Samples
			at := m.jumps[0]
			before, after := median(diffs(risingCrossings(x[at-3000:at]))), median(diffs(risingCrossings(x[at+200:at+3200])))
			want := 1 - 0.9*change*change
			if change < 0 {
				want = 1 + 10*change*change
			}
			if r := after / before; math.Abs(r-want) > 0.03*want {
				t.Errorf("change %g: period ratio %.3f, want %.3f", change, r, want)
			}
		}
	})
	t.Run("repeat", func(t *testing.T) {
		p := steady(Sine)
		p.Slide, p.Repeat = 0.3, 0.6
		m := modelOf(p)
		if len(m.jumps) < 3 {
			t.Fatalf("model repeats %v", m.jumps)
		}
		pitchOK(t, "repeat", p, 0.04)
		every := m.jumps[1] - m.jumps[0]
		if want := int(0.4*0.4*20000 + 32); every != want {
			t.Errorf("repeats every %d samples, want %d", every, want)
		}
	})
	t.Run("phaser", func(t *testing.T) {
		base := steady(Sine)
		base.Frequency = 0.5 // a period of 398 supersamples, within the phaser's 1024
		dryLevel := rms(Synthesize(base).Samples[2000:20000])
		period := float64(int(PeriodAt(base.Frequency)))
		// The undelayed copy of offset 0 doubles the sound; a delay of half a period cancels a sine and a whole period doubles it as well. The offset is sqrt(delay/1020), and the quarter keeps the truncated delay whole.
		for _, c := range []struct {
			delay float64
			gain  float64
		}{{period/2 + 0.25, 0}, {period + 0.25, 1}} {
			p := base
			p.PhaserOffset = math.Sqrt(c.delay / 1020)
			got := rms(Synthesize(p).Samples[2000:20000]) / dryLevel
			if math.Abs(got-c.gain) > 0.1 {
				t.Errorf("delay %.0f: gain %.3f, want %g", c.delay, got, c.gain)
			}
		}
		p := base
		p.PhaserOffset, p.PhaserSweep = 0.2, 0.5
		x := Synthesize(p).Samples
		if a, b := rms(x[1000:2000]), rms(x[10000:11000]); math.Abs(a-b) < 0.05*dryLevel {
			t.Errorf("phaser sweep leaves the level at %.3f and %.3f", a, b)
		}
	})
	t.Run("low-pass", func(t *testing.T) {
		saw := steady(Sawtooth)
		lp := saw
		lp.LowPass = 0.1 // a cutoff near 560 Hz
		// The share of the power above 2.15 kHz.
		hiBins := func(p Params) float64 { return band(Synthesize(p).Samples, 2000, 200, 2048) }
		if a, b := hiBins(saw), hiBins(lp); b > a/10 {
			t.Errorf("low-pass keeps %.4f of the power above 2 kHz against %.4f", b, a)
		}
		res := lp
		res.LowPassResonance = 0.9
		if a, b := rms(Synthesize(lp).Samples[2000:20000]), rms(Synthesize(res).Samples[2000:20000]); b < a*1.1 {
			t.Errorf("resonance %.3f against %.3f, want a peak at the cutoff", b, a)
		}
		sweep := lp
		sweep.LowPassSweep = 0.5
		x := Synthesize(sweep).Samples
		if early, late := band(x, 1000, 100, 2048), band(x, 15000, 100, 2048); late < early*2 {
			t.Errorf("an opening sweep keeps %.4f then %.4f of the power above 1 kHz", early, late)
		}
	})
	t.Run("high-pass", func(t *testing.T) {
		saw := steady(Sawtooth)
		saw.Frequency = 0.15 // 82 Hz
		hp := saw
		hp.HighPass = 0.5
		loBins := func(p Params) float64 { return band(Synthesize(p).Samples, 2000, 1, 40) } // below 430 Hz
		if a, b := loBins(saw), loBins(hp); b > a/3 {
			t.Errorf("high-pass keeps %.4f of the power below 430 Hz against %.4f", b, a)
		}
		sweep := hp
		sweep.HighPassSweep = -0.5
		x := Synthesize(sweep).Samples
		if early, late := band(x, 1000, 1, 40), band(x, 15000, 1, 40); late < early*1.5 {
			t.Errorf("a closing sweep keeps %.4f then %.4f of the power below 430 Hz", early, late)
		}
	})
	t.Run("envelope", func(t *testing.T) {
		p := steady(Square)
		p.Attack, p.Sustain, p.Punch, p.Decay = 0.2, 0.2, 0.5, 0.3
		x := Synthesize(p).Samples
		if want := envLength(0.2)*2 + envLength(0.3) + 3; len(x) != want {
			t.Fatalf("%d samples, want %d", len(x), want)
		}
		peaks := windowPeaks(x, 500)
		// Attack rises, punch starts the sustain at 1+2*0.5 = 2 times the level, and the decay falls to 0.
		if !(peaks[1] < peaks[6] && peaks[8] > 1.6*peaks[15] && peaks[len(peaks)-1] < 0.1*peaks[8]) {
			t.Errorf("window peaks %.3f", peaks)
		}
		if c := correlation(peaks, windowMeans(modelOf(p).env, 500)); c < 0.99 {
			t.Errorf("envelope correlation %.4f", c)
		}
	})
}

func highShare(x []float64) float64 {
	n := 0
	for _, v := range x {
		if v > 0 {
			n++
		}
	}
	return float64(n) / float64(len(x))
}

func diffs(v []float64) []float64 {
	var out []float64
	for i := 1; i < len(v); i++ {
		out = append(out, v[i]-v[i-1])
	}
	return out
}
