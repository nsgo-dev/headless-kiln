// Package mediasfx synthesizes retro game sound effects with sfxr's parameter model and algorithm: a square, sawtooth, sine or noise oscillator at 8x supersampling, an attack, sustain with punch and decay envelope, frequency slide with delta slide and a minimum-frequency cutoff, vibrato, an arpeggio change, repeat, a phaser and resonant low-pass and high-pass filters with sweeps. It is a port of sfxr (MIT, see LICENSE) and the engine of kiln sfx, which writes its sounds through mediaaudioprep.
package mediasfx

import (
	"fmt"
	"math"
	"slices"
)

// Wave is an oscillator shape.
type Wave string

const (
	Square   Wave = "square"
	Sawtooth Wave = "sawtooth"
	Sine     Wave = "sine"
	Noise    Wave = "noise"
)

// Waves are the oscillator shapes in sfxr's order.
var Waves = []Wave{Square, Sawtooth, Sine, Noise}

// Params are sfxr's sound parameters. Every value is a slider position: 0..1, or -1..1 for the bipolar ones (Slide, DeltaSlide, ArpeggioChange, DutySweep, PhaserOffset, PhaserSweep, LowPassSweep, HighPassSweep). NoiseSeed seeds the noise oscillator.
type Params struct {
	Wave Wave `json:"wave"`

	// Attack, Sustain and Decay are the envelope stage lengths, 100000 samples at 44.1 kHz times the square of the value; Punch raises the sustain's start to 1+2*Punch, falling linearly to 1.
	Attack  float64 `json:"attack"`
	Sustain float64 `json:"sustain"`
	Punch   float64 `json:"punch"`
	Decay   float64 `json:"decay"`

	// Frequency is the start pitch; the period is 100/(Frequency²+0.001) samples at 8x 44.1 kHz. Slide multiplies the period by 1-Slide³/100 every sample, DeltaSlide changes that factor by -DeltaSlide³/10⁶ every sample, and the sound ends when the pitch falls below MinFrequency.
	Frequency    float64 `json:"frequency"`
	MinFrequency float64 `json:"minFrequency"`
	Slide        float64 `json:"slide"`
	DeltaSlide   float64 `json:"deltaSlide"`

	// VibratoDepth swings the period by ±VibratoDepth/2 at VibratoSpeed²/100 radians a sample.
	VibratoDepth float64 `json:"vibratoDepth"`
	VibratoSpeed float64 `json:"vibratoSpeed"`

	// ArpeggioChange multiplies the period once, by 1-0.9*ArpeggioChange² when positive (a higher pitch) or 1+10*ArpeggioChange² when negative, after (1-ArpeggioSpeed)²*20000+32 samples; ArpeggioSpeed 1 turns it off.
	ArpeggioChange float64 `json:"arpeggioChange"`
	ArpeggioSpeed  float64 `json:"arpeggioSpeed"`

	// Duty is the square wave's duty, a high part of 0.5-Duty/2 of the period, and DutySweep changes it by -DutySweep/20000 every sample.
	Duty      float64 `json:"duty"`
	DutySweep float64 `json:"dutySweep"`

	// Repeat restarts the pitch, duty and arpeggio every (1-Repeat)²*20000+32 samples; 0 turns it off.
	Repeat float64 `json:"repeat"`

	// PhaserOffset adds a copy of the sound delayed by PhaserOffset²*1020 supersamples (negated when negative), and PhaserSweep moves the delay by PhaserSweep² a sample. As in sfxr the copy is always added, so at 0 it doubles the sound.
	PhaserOffset float64 `json:"phaserOffset"`
	PhaserSweep  float64 `json:"phaserSweep"`

	// LowPass is the low-pass cutoff (1 is off), LowPassSweep multiplies its coefficient by 1+LowPassSweep/10000 every supersample, and LowPassResonance sharpens it.
	LowPass          float64 `json:"lowPass"`
	LowPassSweep     float64 `json:"lowPassSweep"`
	LowPassResonance float64 `json:"lowPassResonance"`

	// HighPass is the high-pass cutoff and HighPassSweep multiplies its coefficient by 1+HighPassSweep*0.0003 every sample.
	HighPass      float64 `json:"highPass"`
	HighPassSweep float64 `json:"highPassSweep"`

	// Volume scales the output, which is clipped to ±1: at 0.5 a square wave peaks at 0.25 (-12 dBFS) before punch and filters, 1.25 times sfxr's WAV export.
	Volume float64 `json:"volume"`

	NoiseSeed uint64 `json:"noiseSeed"`
}

// Defaults are sfxr's reset parameters: a square wave at 0.3 with 0.3 of sustain and 0.4 of decay, at volume 0.5.
func Defaults() Params {
	return Params{Wave: Square, Frequency: 0.3, Sustain: 0.3, Decay: 0.4, LowPass: 1, Volume: 0.5}
}

// slider is one numeric parameter.
type slider struct {
	name    string
	v       *float64
	bipolar bool
	// mutate is whether Mutate moves it; sfxr's MUTATE leaves the minimum frequency alone.
	mutate bool
}

// sliders lists p's numeric parameters once, for validation, clamping and mutation.
func (p *Params) sliders() []slider {
	return []slider{
		{"attack", &p.Attack, false, true},
		{"sustain", &p.Sustain, false, true},
		{"punch", &p.Punch, false, true},
		{"decay", &p.Decay, false, true},
		{"frequency", &p.Frequency, false, true},
		{"minFrequency", &p.MinFrequency, false, false},
		{"slide", &p.Slide, true, true},
		{"deltaSlide", &p.DeltaSlide, true, true},
		{"vibratoDepth", &p.VibratoDepth, false, true},
		{"vibratoSpeed", &p.VibratoSpeed, false, true},
		{"arpeggioChange", &p.ArpeggioChange, true, true},
		{"arpeggioSpeed", &p.ArpeggioSpeed, false, true},
		{"duty", &p.Duty, false, true},
		{"dutySweep", &p.DutySweep, true, true},
		{"repeat", &p.Repeat, false, true},
		{"phaserOffset", &p.PhaserOffset, true, true},
		{"phaserSweep", &p.PhaserSweep, true, true},
		{"lowPass", &p.LowPass, false, true},
		{"lowPassSweep", &p.LowPassSweep, true, true},
		{"lowPassResonance", &p.LowPassResonance, false, true},
		{"highPass", &p.HighPass, false, true},
		{"highPassSweep", &p.HighPassSweep, true, true},
		{"volume", &p.Volume, false, false},
	}
}

func (s slider) lo() float64 {
	if s.bipolar {
		return -1
	}
	return 0
}

// Validate reports the first parameter that is not a known wave or a finite value in its range.
func (p Params) Validate() error {
	if !slices.Contains(Waves, p.Wave) {
		return fmt.Errorf("wave %q is not one of square, sawtooth, sine or noise", p.Wave)
	}
	for _, s := range p.sliders() {
		v := *s.v
		if math.IsNaN(v) || math.IsInf(v, 0) || v < s.lo() || v > 1 {
			return fmt.Errorf("%s is %v; it must lie in %g..1", s.name, v, s.lo())
		}
	}
	return nil
}

// clamp holds every slider in its range, as sfxr's sliders do after a randomize or a mutation.
func (p *Params) clamp() {
	for _, s := range p.sliders() {
		*s.v = min(max(*s.v, s.lo()), 1)
	}
}
