package mediasfx

import (
	"math"
	"math/cmplx"
	"sort"
)

// model is what a sound's parameters promise, worked out from the formulas Params documents without the synthesizer: the period (in supersamples) and envelope of every output sample, the length, and the samples where a repeat or the arpeggio jumps the pitch.
type model struct {
	period []float64
	env    []float64
	frames int
	jumps  []int
}

func modelOf(p Params) model {
	l0, l1, l2 := int(p.Attack*p.Attack*100000), int(p.Sustain*p.Sustain*100000), int(p.Decay*p.Decay*100000)
	total := l0 + l1 + l2 + 3
	fmax := 100 / (p.MinFrequency*p.MinFrequency + 0.001)
	var (
		fperiod, fslide, fdslide float64
		arpAt                    int
	)
	arpMod := 1 - 0.9*p.ArpeggioChange*p.ArpeggioChange
	if p.ArpeggioChange < 0 {
		arpMod = 1 + 10*p.ArpeggioChange*p.ArpeggioChange
	}
	start := func() {
		fperiod = 100 / (p.Frequency*p.Frequency + 0.001)
		fslide = 1 - math.Pow(p.Slide, 3)/100
		fdslide = -math.Pow(p.DeltaSlide, 3) / 1e6
		arpAt = 0
		if p.ArpeggioSpeed < 1 {
			arpAt = int((1-p.ArpeggioSpeed)*(1-p.ArpeggioSpeed)*20000 + 32)
		}
	}
	start()
	repEvery := 0
	if p.Repeat > 0 {
		repEvery = int((1-p.Repeat)*(1-p.Repeat)*20000 + 32)
	}
	vibSpeed, vibAmp := p.VibratoSpeed*p.VibratoSpeed/100, p.VibratoDepth/2
	var m model
	sinceRep, sinceArp := 0, 0
	for n := 1; n <= total; n++ {
		sinceRep++
		if repEvery > 0 && sinceRep >= repEvery {
			sinceRep, sinceArp = 0, 0
			start()
			m.jumps = append(m.jumps, n-1)
		}
		sinceArp++
		if arpAt > 0 && sinceArp >= arpAt {
			arpAt = 0
			fperiod *= arpMod
			m.jumps = append(m.jumps, n-1)
		}
		fslide += fdslide
		fperiod *= fslide
		stop := false
		if fperiod > fmax {
			fperiod = fmax
			stop = p.MinFrequency > 0
		}
		r := fperiod
		if vibAmp > 0 {
			r *= 1 + math.Sin(float64(n)*vibSpeed)*vibAmp
		}
		m.period = append(m.period, max(math.Trunc(r), 8))
		m.env = append(m.env, envAt(n, l0, l1, l2, p.Punch))
		if stop {
			break
		}
	}
	m.frames = len(m.period)
	return m
}

// envAt is the envelope of output sample n (from 1): attack n/l0, then sustain from 1+2*punch down to 1, then decay to 0, which the last sample holds.
func envAt(n, l0, l1, l2 int, punch float64) float64 {
	frac := func(t, l int) float64 {
		if l == 0 {
			return 1
		}
		return float64(t) / float64(l)
	}
	if n <= l0 {
		return frac(n, l0)
	}
	t := n - l0 - 1
	if t <= l1 {
		return 1 + (1-frac(t, l1))*2*punch
	}
	t -= l1 + 1
	return 1 - frac(min(t, l2), l2)
}

// risingCrossings returns the times, in fractional samples, where x rises through zero.
func risingCrossings(x []float64) []float64 {
	var out []float64
	for i := 1; i < len(x); i++ {
		if x[i-1] < 0 && x[i] >= 0 {
			out = append(out, float64(i-1)+-x[i-1]/(x[i]-x[i-1]))
		}
	}
	return out
}

// pitchCheck compares the periods between x's rising zero crossings with m's, skipping intervals across a pitch jump or where the envelope is below 5%. Every wave rises through zero where the phase wraps, which happens once it reaches the period of that moment, so an interval is compared with the model's period at its end. It returns how many intervals it compared and how many were within tol of the model, and the measured and model periods in output samples.
func pitchCheck(x []float64, m model, tol float64) (n, ok int, measured, want []float64) {
	c := risingCrossings(x)
	for k := 1; k < len(c); k++ {
		a, b := c[k-1], c[k]
		end := int(b)
		if end >= m.frames || m.env[end] < 0.05 {
			continue
		}
		jump := false
		for _, j := range m.jumps {
			if float64(j) >= a-1 && float64(j) <= b+1 {
				jump = true
			}
		}
		if jump {
			continue
		}
		got, exp := b-a, m.period[end]/Supersample
		n++
		if math.Abs(got-exp) <= tol*exp {
			ok++
		}
		measured, want = append(measured, got), append(want, exp)
	}
	return n, ok, measured, want
}

// windowPeaks returns the largest magnitude of x in each window of w samples.
func windowPeaks(x []float64, w int) []float64 {
	var out []float64
	for i := 0; i < len(x); i += w {
		var p float64
		for _, v := range x[i:min(i+w, len(x))] {
			p = max(p, math.Abs(v))
		}
		out = append(out, p)
	}
	return out
}

// windowMeans returns the mean of x in each window of w samples.
func windowMeans(x []float64, w int) []float64 {
	var out []float64
	for i := 0; i < len(x); i += w {
		var s float64
		seg := x[i:min(i+w, len(x))]
		for _, v := range seg {
			s += v
		}
		out = append(out, s/float64(len(seg)))
	}
	return out
}

// correlation is the Pearson correlation of a and b over their common length.
func correlation(a, b []float64) float64 {
	n := min(len(a), len(b))
	var ma, mb float64
	for i := range n {
		ma += a[i]
		mb += b[i]
	}
	ma /= float64(n)
	mb /= float64(n)
	var sab, saa, sbb float64
	for i := range n {
		sab += (a[i] - ma) * (b[i] - mb)
		saa += (a[i] - ma) * (a[i] - ma)
		sbb += (b[i] - mb) * (b[i] - mb)
	}
	return sab / math.Sqrt(saa*sbb)
}

// fft is an in-place radix-2 FFT of a power-of-two length.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := range size / 2 {
				u, v := a[start+k], a[start+k+size/2]*wk
				a[start+k], a[start+k+size/2] = u+v, u-v
				wk *= w
			}
		}
	}
}

// powerSpectrum returns the Hann-windowed power of x's first n samples, bins 0..n/2.
func powerSpectrum(x []float64, n int) []float64 {
	a := make([]complex128, n)
	for i := range n {
		w := 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(n))
		a[i] = complex(x[i]*w, 0)
	}
	fft(a)
	out := make([]float64, n/2+1)
	for i := range out {
		out[i] = real(a[i])*real(a[i]) + imag(a[i])*imag(a[i])
	}
	return out
}

// flatness is the spectral flatness of power over bins lo..hi: the geometric over the arithmetic mean, about 0.56 for white noise and near 0 for a tone.
func flatness(power []float64, lo, hi int) float64 {
	var logSum, sum float64
	for _, p := range power[lo : hi+1] {
		p = max(p, 1e-30)
		logSum += math.Log(p)
		sum += p
	}
	n := float64(hi - lo + 1)
	return math.Exp(logSum/n) / (sum / n)
}

func median(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)/2]
}
