// Package mediaaudioprep conditions game sound effects and music the way Wwise and FMOD do on import and the audiosprite tool does for web and mobile games: ITU-R BS.1770-4 loudness and true-peak measurement, loudness normalization under a true-peak ceiling, silence trimming at zero crossings, crossfaded loops, band-limited resampling, TPDF-dithered 16-bit quantization and audio sprites. It is the engine of kiln audiopack and reads and writes WAV through NSGo Game's audioconv.
package mediaaudioprep

import (
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// biquad is one second-order IIR section in direct form I, with a0 normalized to 1.
type biquad struct {
	b0, b1, b2, a1, a2 float64
}

// kWeighting returns BS.1770-4's two K-weighting stages, the high-shelf "pre-filter" and the RLB high-pass, for sampleRate. The coefficients are derived from the analogue prototypes by the bilinear transform, which reproduces the standard's 48 kHz table and extends it to any rate.
func kWeighting(sampleRate int) [2]biquad {
	fs := float64(sampleRate)

	const (
		shelfF0   = 1681.974450955533
		shelfGain = 3.999843853973347
		shelfQ    = 0.7071752369554196
	)
	k := math.Tan(math.Pi * shelfF0 / fs)
	vh := math.Pow(10, shelfGain/20)
	vb := math.Pow(vh, 0.4996667741545416)
	a0 := 1 + k/shelfQ + k*k
	shelf := biquad{
		b0: (vh + vb*k/shelfQ + k*k) / a0,
		b1: 2 * (k*k - vh) / a0,
		b2: (vh - vb*k/shelfQ + k*k) / a0,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/shelfQ + k*k) / a0,
	}

	const (
		hpF0 = 38.13547087602444
		hpQ  = 0.5003270373238773
	)
	k = math.Tan(math.Pi * hpF0 / fs)
	a0 = 1 + k/hpQ + k*k
	highPass := biquad{
		b0: 1,
		b1: -2,
		b2: 1,
		a1: 2 * (k*k - 1) / a0,
		a2: (1 - k/hpQ + k*k) / a0,
	}
	return [2]biquad{shelf, highPass}
}

// kWeightedChannel returns channel ch of the interleaved samples run through both K-weighting stages.
func kWeightedChannel(samples []float64, channels, ch int, stages [2]biquad) []float64 {
	frames := len(samples) / channels
	out := make([]float64, frames)
	for i := range frames {
		out[i] = samples[i*channels+ch]
	}
	for _, s := range stages {
		var x1, x2, y1, y2 float64
		for i, x := range out {
			y := s.b0*x + s.b1*x1 + s.b2*x2 - s.a1*y1 - s.a2*y2
			x2, x1 = x1, x
			y2, y1 = y1, y
			out[i] = y
		}
	}
	return out
}

// Gating constants of BS.1770-4.
const (
	absoluteGateLUFS = -70.0
	relativeGateLU   = -10.0
	loudnessOffset   = -0.691
)

// IntegratedLoudness returns the gated integrated loudness of buf in LUFS per ITU-R BS.1770-4 (EBU R128): K-weighted mean square over 400 ms blocks overlapping by 75%, gated at -70 LUFS absolute and 10 LU below the absolute-gated loudness. Every channel weighs 1, as BS.1770 weighs left, right and centre. A clip shorter than one block is measured as a single block over all of it, so short sound effects still read a loudness. It returns -Inf for silence or a clip with no block above the gates.
func IntegratedLoudness(buf *audioconv.Buffer) float64 {
	frames := buf.Frames()
	if frames == 0 {
		return math.Inf(-1)
	}
	stages := kWeighting(buf.SampleRate)
	step := max(1, int(math.Round(0.1*float64(buf.SampleRate))))
	block := 4 * step

	// Sum of squares per channel-summed 100 ms step; a block is four consecutive steps.
	var energies []float64
	if frames < block {
		energies = []float64{0}
	} else {
		energies = make([]float64, frames/step)
	}
	for ch := range buf.Channels {
		y := kWeightedChannel(buf.Samples, buf.Channels, ch, stages)
		if frames < block {
			for _, v := range y {
				energies[0] += v * v
			}
			continue
		}
		for i := range energies {
			for _, v := range y[i*step : (i+1)*step] {
				energies[i] += v * v
			}
		}
	}

	var blocks []float64 // mean square of each block, summed over channels
	if frames < block {
		blocks = []float64{energies[0] / float64(frames)}
	} else {
		n := (frames-block)/step + 1
		blocks = make([]float64, n)
		for j := range n {
			blocks[j] = (energies[j] + energies[j+1] + energies[j+2] + energies[j+3]) / float64(block)
		}
	}

	loudness := func(z float64) float64 { return loudnessOffset + 10*math.Log10(z) }
	gatedMean := func(gate float64) (float64, int) {
		var sum float64
		var n int
		for _, z := range blocks {
			if z > 0 && loudness(z) > gate {
				sum += z
				n++
			}
		}
		if n == 0 {
			return 0, 0
		}
		return sum / float64(n), n
	}
	absMean, n := gatedMean(absoluteGateLUFS)
	if n == 0 {
		return math.Inf(-1)
	}
	relGate := max(absoluteGateLUFS, loudness(absMean)+relativeGateLU)
	mean, n := gatedMean(relGate)
	if n == 0 {
		return math.Inf(-1)
	}
	return loudness(mean)
}

// truePeakOversample is the oversampling factor of true-peak measurement, BS.1770-4 Annex 2's 4x.
const truePeakOversample = 4

// truePeakInterp is the 4x interpolator TruePeak and the limiter share.
var truePeakInterp = newKernel(truePeakOversample, 1, 0.9, 16, 8)

// framePeaks returns, for every frame, the largest magnitude over its channels of the sample and of the 4x-interpolated values between it and the next frame, the true peak each frame carries.
func framePeaks(buf *audioconv.Buffer) []float64 {
	frames := buf.Frames()
	peaks := make([]float64, frames)
	ch := buf.Channels
	k := truePeakInterp
	for c := range ch {
		for i := range frames {
			p := math.Abs(buf.Samples[i*ch+c])
			for phase := 1; phase < truePeakOversample; phase++ {
				p = max(p, math.Abs(k.at(buf.Samples, ch, c, frames, i, phase)))
			}
			peaks[i] = max(peaks[i], p)
		}
	}
	return peaks
}

// TruePeak returns the true peak of buf in linear full-scale units: the largest magnitude of the signal reconstructed at 4x the sample rate by a windowed-sinc interpolator, per BS.1770-4 Annex 2, never below the largest sample.
func TruePeak(buf *audioconv.Buffer) float64 {
	var peak float64
	for _, p := range framePeaks(buf) {
		peak = max(peak, p)
	}
	return peak
}

// DB converts a linear amplitude to decibels, -Inf for 0.
func DB(v float64) float64 {
	if v <= 0 {
		return math.Inf(-1)
	}
	return 20 * math.Log10(v)
}

// FromDB converts decibels to a linear amplitude.
func FromDB(db float64) float64 {
	return math.Pow(10, db/20)
}
