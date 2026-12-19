package mediasfx

import (
	"math"
	"math/rand/v2"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// SynthRate is the sample rate sfxr synthesizes at; other rates are resampled from it.
const SynthRate = 44100

// Supersample is how many oscillator and filter steps make one output sample.
const Supersample = 8

// outputGain scales the mean of the supersamples, times Volume, to the output; sfxr's WAV export scales it by 0.4 times its volume.
const outputGain = 0.5

// noiseStream is the PCG stream of the noise oscillator.
const noiseStream = 0x6e6f697365 // "noise"

// synth is sfxr's synthesizer state.
type synth struct {
	p Params

	phase                   int
	fperiod, fmaxperiod     float64
	fslide, fdslide         float64
	period                  int
	squareDuty, squareSlide float64
	arpMod                  float64
	arpTime, arpLimit       int

	envVol    float64
	envStage  int
	envTime   int
	envLength [3]int

	fphase, fdphase float64
	iphase, ipp     int
	phaser          [1024]float64

	noise [32]float64
	rng   *rand.Rand

	fltp, fltdp, fltw, fltwD, fltdmp float64
	fltphp, flthp, flthpD            float64

	vibPhase, vibSpeed, vibAmp float64

	repTime, repLimit int

	playing bool
}

// Synthesize renders p as mono float samples at SynthRate until the envelope ends or the pitch falls below MinFrequency. p must be valid.
func Synthesize(p Params) *audioconv.Buffer {
	s := &synth{p: p, rng: rand.New(rand.NewPCG(p.NoiseSeed, noiseStream))}
	s.reset(false)
	s.playing = true
	out := make([]float64, 0, s.envLength[0]+s.envLength[1]+s.envLength[2]+3)
	for s.playing {
		out = append(out, s.sample())
	}
	return &audioconv.Buffer{SampleRate: SynthRate, Channels: 1, Samples: out}
}

// PeriodAt returns the oscillator period in supersamples that Frequency f starts at; the pitch is Supersample*SynthRate/period Hz.
func PeriodAt(f float64) float64 {
	return 100 / (f*f + 0.001)
}

// Hz returns the pitch in Hz of Frequency f.
func Hz(f float64) float64 {
	return Supersample * SynthRate / PeriodAt(f)
}

func (s *synth) noiseFill() {
	for i := range s.noise {
		s.noise[i] = s.rng.Float64()*2 - 1
	}
}

// reset is sfxr's ResetSample: restart sets up the pitch, duty and arpeggio again for a repeat and leaves the rest running.
func (s *synth) reset(restart bool) {
	p := &s.p
	if !restart {
		s.phase = 0
	}
	s.fperiod = PeriodAt(p.Frequency)
	s.period = int(s.fperiod)
	s.fmaxperiod = PeriodAt(p.MinFrequency)
	s.fslide = 1 - math.Pow(p.Slide, 3)*0.01
	s.fdslide = -math.Pow(p.DeltaSlide, 3) * 0.000001
	s.squareDuty = 0.5 - p.Duty*0.5
	s.squareSlide = -p.DutySweep * 0.00005
	if p.ArpeggioChange >= 0 {
		s.arpMod = 1 - math.Pow(p.ArpeggioChange, 2)*0.9
	} else {
		s.arpMod = 1 + math.Pow(p.ArpeggioChange, 2)*10
	}
	s.arpTime = 0
	s.arpLimit = int(math.Pow(1-p.ArpeggioSpeed, 2)*20000 + 32)
	if p.ArpeggioSpeed == 1 {
		s.arpLimit = 0
	}
	if restart {
		return
	}
	s.fltp, s.fltdp = 0, 0
	s.fltw = math.Pow(p.LowPass, 3) * 0.1
	s.fltwD = 1 + p.LowPassSweep*0.0001
	s.fltdmp = min(5/(1+math.Pow(p.LowPassResonance, 2)*20)*(0.01+s.fltw), 0.8)
	s.fltphp = 0
	s.flthp = math.Pow(p.HighPass, 2) * 0.1
	s.flthpD = 1 + p.HighPassSweep*0.0003

	s.vibPhase = 0
	s.vibSpeed = math.Pow(p.VibratoSpeed, 2) * 0.01
	s.vibAmp = p.VibratoDepth * 0.5

	s.envVol, s.envStage, s.envTime = 0, 0, 0
	s.envLength = [3]int{envLength(p.Attack), envLength(p.Sustain), envLength(p.Decay)}

	s.fphase = math.Pow(p.PhaserOffset, 2) * 1020
	if p.PhaserOffset < 0 {
		s.fphase = -s.fphase
	}
	s.fdphase = math.Pow(p.PhaserSweep, 2)
	if p.PhaserSweep < 0 {
		s.fdphase = -s.fdphase
	}
	s.iphase = abs(int(s.fphase))
	s.ipp = 0
	clear(s.phaser[:])

	s.noiseFill()

	s.repTime = 0
	s.repLimit = int(math.Pow(1-p.Repeat, 2)*20000 + 32)
	if p.Repeat == 0 {
		s.repLimit = 0
	}
}

// envLength is an envelope stage's length in samples for slider value v.
func envLength(v float64) int {
	return int(v * v * 100000)
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// stageFraction is how far into an envelope stage of length samples time is; an empty stage counts as finished.
func stageFraction(time, length int) float64 {
	if length == 0 {
		return 1
	}
	return float64(time) / float64(length)
}

// sample is one output sample of sfxr's SynthSample. It clears s.playing on the last one.
func (s *synth) sample() float64 {
	p := &s.p
	s.repTime++
	if s.repLimit != 0 && s.repTime >= s.repLimit {
		s.repTime = 0
		s.reset(true)
	}

	// Frequency envelopes and arpeggio.
	s.arpTime++
	if s.arpLimit != 0 && s.arpTime >= s.arpLimit {
		s.arpLimit = 0
		s.fperiod *= s.arpMod
	}
	s.fslide += s.fdslide
	s.fperiod *= s.fslide
	if s.fperiod > s.fmaxperiod {
		s.fperiod = s.fmaxperiod
		if p.MinFrequency > 0 {
			s.playing = false
		}
	}
	rfperiod := s.fperiod
	if s.vibAmp > 0 {
		s.vibPhase += s.vibSpeed
		rfperiod = s.fperiod * (1 + math.Sin(s.vibPhase)*s.vibAmp)
	}
	s.period = max(int(rfperiod), 8)
	s.squareDuty = min(max(s.squareDuty+s.squareSlide, 0), 0.5)

	// Volume envelope.
	s.envTime++
	if s.envTime > s.envLength[s.envStage] {
		s.envTime = 0
		s.envStage++
		if s.envStage == 3 {
			s.playing = false
		}
	}
	switch s.envStage {
	case 0:
		s.envVol = stageFraction(s.envTime, s.envLength[0])
	case 1:
		s.envVol = 1 + (1-stageFraction(s.envTime, s.envLength[1]))*2*p.Punch
	case 2:
		s.envVol = 1 - stageFraction(s.envTime, s.envLength[2])
	}

	// Phaser step.
	s.fphase += s.fdphase
	s.iphase = min(abs(int(s.fphase)), 1023)

	if s.flthpD != 0 {
		s.flthp = min(max(s.flthp*s.flthpD, 0.00001), 0.1)
	}

	var ssample float64
	for range Supersample {
		s.phase++
		if s.phase >= s.period {
			s.phase %= s.period
			if p.Wave == Noise {
				s.noiseFill()
			}
		}
		fp := float64(s.phase) / float64(s.period)
		var v float64
		switch p.Wave {
		case Square:
			v = -0.5
			if fp < s.squareDuty {
				v = 0.5
			}
		case Sawtooth:
			v = 1 - fp*2
		case Sine:
			v = math.Sin(fp * 2 * math.Pi)
		case Noise:
			v = s.noise[s.phase*32/s.period]
		}
		// Low-pass filter.
		pp := s.fltp
		s.fltw = min(max(s.fltw*s.fltwD, 0), 0.1)
		if p.LowPass != 1 {
			s.fltdp += (v - s.fltp) * s.fltw
			s.fltdp -= s.fltdp * s.fltdmp
		} else {
			s.fltp = v
			s.fltdp = 0
		}
		s.fltp += s.fltdp
		// High-pass filter.
		s.fltphp += s.fltp - pp
		s.fltphp -= s.fltphp * s.flthp
		v = s.fltphp
		// Phaser.
		s.phaser[s.ipp&1023] = v
		v += s.phaser[(s.ipp-s.iphase+1024)&1023]
		s.ipp = (s.ipp + 1) & 1023
		ssample += v * s.envVol
	}
	return min(max(ssample/Supersample*p.Volume*outputGain, -1), 1)
}
