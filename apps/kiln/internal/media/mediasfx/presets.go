package mediasfx

import (
	"math"
	"math/rand/v2"
	"strings"
)

// Preset is one of sfxr's sound generators.
type Preset struct {
	Name    string
	Aliases []string
	Summary string
	gen     func(r *rng, p *Params)
}

// Presets are sfxr's generator buttons in its order, then RANDOMIZE.
var Presets = []Preset{
	{"pickup", []string{"coin"}, "a bright blip with punch, often with a rising arpeggio", genPickup},
	{"laser", []string{"shoot"}, "a falling square, sawtooth or sine zap", genLaser},
	{"explosion", nil, "a punchy noise burst, often repeating or with a phaser", genExplosion},
	{"powerup", nil, "a rising square or sawtooth, often repeating or with vibrato", genPowerup},
	{"hit", []string{"hurt"}, "a short falling square, sawtooth or noise", genHit},
	{"jump", nil, "a short rising square", genJump},
	{"blip", []string{"select"}, "a short steady square or sawtooth for menus", genBlip},
	{"random", nil, "every parameter drawn at random", genRandom},
}

// LookupPreset returns the preset name or one of its aliases names, ignoring case.
func LookupPreset(name string) (Preset, bool) {
	n := strings.ToLower(name)
	for _, p := range Presets {
		if p.Name == n {
			return p, true
		}
		for _, a := range p.Aliases {
			if a == n {
				return p, true
			}
		}
	}
	return Preset{}, false
}

// PresetNames lists every preset with its aliases, such as "pickup/coin".
func PresetNames() []string {
	var out []string
	for _, p := range Presets {
		out = append(out, strings.Join(append([]string{p.Name}, p.Aliases...), "/"))
	}
	return out
}

// rng gives sfxr's rnd and frnd from a seeded PCG generator.
type rng struct{ r *rand.Rand }

// presetStream is the PCG stream of the generators and mutations; a variant's index is mixed into it.
const presetStream = 0x7366787270726573 // "sfxrpres"

func newRNG(seed int64, variant int) *rng {
	return &rng{rand.New(rand.NewPCG(uint64(seed), presetStream^(uint64(variant)*0x9e3779b97f4a7c15)))}
}

// rnd is sfxr's rnd(n): an integer in 0..n.
func (r *rng) rnd(n int) int { return r.r.IntN(n + 1) }

// frnd is sfxr's frnd(x): a number in 0..x.
func (r *rng) frnd(x float64) float64 { return r.r.Float64() * x }

// Generate draws preset's parameters from seed, as pressing its sfxr button does, with a noise seed drawn from the same generator.
func Generate(preset Preset, seed int64) Params {
	r := newRNG(seed, 0)
	p := Defaults()
	preset.gen(r, &p)
	p.clamp()
	p.NoiseSeed = r.r.Uint64()
	return p
}

// Variant returns variant i (from 1) of base: variant 1 is base itself and every later one is Mutate(base, amount) with its own generator and noise seed drawn from seed and i.
func Variant(base Params, seed int64, i int, amount float64) Params {
	if i <= 1 {
		return base
	}
	r := newRNG(seed, i)
	p := mutate(base, amount, r)
	p.NoiseSeed = r.r.Uint64()
	return p
}

// Mutate returns p mutated as sfxr's MUTATE does: each parameter but the wave, minimum frequency and volume moves, with even odds, by up to ±amount (sfxr's is 0.05). The noise seed is redrawn too. The start frequency is kept above a minimum frequency, which would end the sound at once.
func Mutate(p Params, amount float64, seed int64) Params {
	r := newRNG(seed, 0)
	out := mutate(p, amount, r)
	out.NoiseSeed = r.r.Uint64()
	return out
}

func mutate(p Params, amount float64, r *rng) Params {
	out := p
	for _, s := range out.sliders() {
		if s.mutate && r.rnd(1) == 1 {
			*s.v += r.frnd(2*amount) - amount
		}
	}
	out.clamp()
	if out.MinFrequency > 0 && out.Frequency <= out.MinFrequency {
		out.Frequency = min(1, out.MinFrequency+0.05)
	}
	return out
}

func genPickup(r *rng, p *Params) {
	p.Frequency = 0.4 + r.frnd(0.5)
	p.Attack = 0
	p.Sustain = r.frnd(0.1)
	p.Decay = 0.1 + r.frnd(0.4)
	p.Punch = 0.3 + r.frnd(0.3)
	if r.rnd(1) == 1 {
		p.ArpeggioSpeed = 0.5 + r.frnd(0.2)
		p.ArpeggioChange = 0.2 + r.frnd(0.4)
	}
}

func genLaser(r *rng, p *Params) {
	w := r.rnd(2)
	if w == 2 && r.rnd(1) == 1 {
		w = r.rnd(1)
	}
	p.Wave = Waves[w]
	p.Frequency = 0.5 + r.frnd(0.5)
	p.MinFrequency = max(p.Frequency-0.2-r.frnd(0.6), 0.2)
	p.Slide = -0.15 - r.frnd(0.2)
	if r.rnd(2) == 0 {
		p.Frequency = 0.3 + r.frnd(0.6)
		p.MinFrequency = r.frnd(0.1)
		p.Slide = -0.35 - r.frnd(0.3)
	}
	if r.rnd(1) == 1 {
		p.Duty = r.frnd(0.5)
		p.DutySweep = r.frnd(0.2)
	} else {
		p.Duty = 0.4 + r.frnd(0.5)
		p.DutySweep = -r.frnd(0.7)
	}
	p.Attack = 0
	p.Sustain = 0.1 + r.frnd(0.2)
	p.Decay = r.frnd(0.4)
	if r.rnd(1) == 1 {
		p.Punch = r.frnd(0.3)
	}
	if r.rnd(2) == 0 {
		p.PhaserOffset = r.frnd(0.2)
		p.PhaserSweep = -r.frnd(0.2)
	}
	if r.rnd(1) == 1 {
		p.HighPass = r.frnd(0.3)
	}
}

func genExplosion(r *rng, p *Params) {
	p.Wave = Noise
	if r.rnd(1) == 1 {
		p.Frequency = 0.1 + r.frnd(0.4)
		p.Slide = -0.1 + r.frnd(0.4)
	} else {
		p.Frequency = 0.2 + r.frnd(0.7)
		p.Slide = -0.2 - r.frnd(0.2)
	}
	p.Frequency *= p.Frequency
	if r.rnd(4) == 0 {
		p.Slide = 0
	}
	if r.rnd(2) == 0 {
		p.Repeat = 0.3 + r.frnd(0.5)
	}
	p.Attack = 0
	p.Sustain = 0.1 + r.frnd(0.3)
	p.Decay = r.frnd(0.5)
	if r.rnd(1) == 0 {
		p.PhaserOffset = -0.3 + r.frnd(0.9)
		p.PhaserSweep = -r.frnd(0.3)
	}
	p.Punch = 0.2 + r.frnd(0.6)
	if r.rnd(1) == 1 {
		p.VibratoDepth = r.frnd(0.7)
		p.VibratoSpeed = r.frnd(0.6)
	}
	if r.rnd(2) == 0 {
		p.ArpeggioSpeed = 0.6 + r.frnd(0.3)
		p.ArpeggioChange = 0.8 - r.frnd(1.6)
	}
}

func genPowerup(r *rng, p *Params) {
	if r.rnd(1) == 1 {
		p.Wave = Sawtooth
	} else {
		p.Duty = r.frnd(0.6)
	}
	if r.rnd(1) == 1 {
		p.Frequency = 0.2 + r.frnd(0.3)
		p.Slide = 0.1 + r.frnd(0.4)
		p.Repeat = 0.4 + r.frnd(0.4)
	} else {
		p.Frequency = 0.2 + r.frnd(0.3)
		p.Slide = 0.05 + r.frnd(0.2)
		if r.rnd(1) == 1 {
			p.VibratoDepth = r.frnd(0.7)
			p.VibratoSpeed = r.frnd(0.6)
		}
	}
	p.Attack = 0
	p.Sustain = r.frnd(0.4)
	p.Decay = 0.1 + r.frnd(0.4)
}

func genHit(r *rng, p *Params) {
	w := r.rnd(2)
	if w == 2 {
		w = 3
	}
	p.Wave = Waves[w]
	if p.Wave == Square {
		p.Duty = r.frnd(0.6)
	}
	p.Frequency = 0.2 + r.frnd(0.6)
	p.Slide = -0.3 - r.frnd(0.4)
	p.Attack = 0
	p.Sustain = r.frnd(0.1)
	p.Decay = 0.1 + r.frnd(0.2)
	if r.rnd(1) == 1 {
		p.HighPass = r.frnd(0.3)
	}
}

func genJump(r *rng, p *Params) {
	p.Wave = Square
	p.Duty = r.frnd(0.6)
	p.Frequency = 0.3 + r.frnd(0.3)
	p.Slide = 0.1 + r.frnd(0.2)
	p.Attack = 0
	p.Sustain = 0.1 + r.frnd(0.3)
	p.Decay = 0.1 + r.frnd(0.2)
	if r.rnd(1) == 1 {
		p.HighPass = r.frnd(0.3)
	}
	if r.rnd(1) == 1 {
		p.LowPass = 1 - r.frnd(0.6)
	}
}

func genBlip(r *rng, p *Params) {
	p.Wave = Waves[r.rnd(1)]
	if p.Wave == Square {
		p.Duty = r.frnd(0.6)
	}
	p.Frequency = 0.2 + r.frnd(0.4)
	p.Attack = 0
	p.Sustain = 0.1 + r.frnd(0.1)
	p.Decay = r.frnd(0.2)
	p.HighPass = 0.1
}

// genRandom is sfxr's RANDOMIZE, which keeps the current wave; with no current sound, the wave is drawn too.
func genRandom(r *rng, p *Params) {
	pow := math.Pow
	p.Wave = Waves[r.rnd(3)]
	p.Frequency = pow(r.frnd(2)-1, 2)
	if r.rnd(1) == 1 {
		p.Frequency = pow(r.frnd(2)-1, 3) + 0.5
	}
	p.MinFrequency = 0
	p.Slide = pow(r.frnd(2)-1, 5)
	if p.Frequency > 0.7 && p.Slide > 0.2 {
		p.Slide = -p.Slide
	}
	if p.Frequency < 0.2 && p.Slide < -0.05 {
		p.Slide = -p.Slide
	}
	p.DeltaSlide = pow(r.frnd(2)-1, 3)
	p.Duty = r.frnd(2) - 1
	p.DutySweep = pow(r.frnd(2)-1, 3)
	p.VibratoDepth = pow(r.frnd(2)-1, 3)
	p.VibratoSpeed = r.frnd(2) - 1
	r.frnd(2) // sfxr's unused vibrato delay, drawn to keep its sequence
	p.Attack = pow(r.frnd(2)-1, 3)
	p.Sustain = pow(r.frnd(2)-1, 2)
	p.Decay = r.frnd(2) - 1
	p.Punch = pow(r.frnd(0.8), 2)
	// sfxr's sliders show negative stage lengths as 0, so the sound is kept long enough after clamping them.
	p.Attack, p.Sustain, p.Decay = max(p.Attack, 0), max(p.Sustain, 0), max(p.Decay, 0)
	if p.Attack+p.Sustain+p.Decay < 0.2 {
		p.Sustain += 0.2 + r.frnd(0.3)
		p.Decay += 0.2 + r.frnd(0.3)
	}
	p.LowPassResonance = r.frnd(2) - 1
	p.LowPass = 1 - pow(r.frnd(1), 3)
	p.LowPassSweep = pow(r.frnd(2)-1, 3)
	if p.LowPass < 0.1 && p.LowPassSweep < -0.05 {
		p.LowPassSweep = -p.LowPassSweep
	}
	p.HighPass = pow(r.frnd(1), 5)
	p.HighPassSweep = pow(r.frnd(2)-1, 5)
	p.PhaserOffset = pow(r.frnd(2)-1, 3)
	p.PhaserSweep = pow(r.frnd(2)-1, 3)
	p.Repeat = r.frnd(2) - 1
	p.ArpeggioSpeed = r.frnd(2) - 1
	p.ArpeggioChange = r.frnd(2) - 1
}
