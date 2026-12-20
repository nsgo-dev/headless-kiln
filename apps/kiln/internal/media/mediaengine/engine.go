// Package mediaengine synthesizes vehicle engine loops for kiln enginesound, as the granular engine designers of FMOD and Wwise and REV-style loop sets do: one seamless loop per RPM step, each a whole number of engine cycles built from firing pulses through exhaust resonances with intake and mechanical noise, with a manifest of the crossfade ranges a game blends them over by RPM.
package mediaengine

import (
	"fmt"
	"math"
	"slices"
)

// Resonance is a band-pass resonance of the exhaust, such as a pipe or muffler mode.
type Resonance struct {
	Hz, Q, Gain float64
}

// Engine is what an engine is made of: its layout, its RPM range and the voice of each part.
type Engine struct {
	Name string
	// Electric engines have no combustion: Cylinders is the motor's pole pairs and its whine follows them.
	Electric bool
	// Cylinders fire once each per engine cycle; for an electric motor, the pole pairs.
	Cylinders int
	// Strokes is 4 or 2: an engine cycle is Strokes/2 crank revolutions. Electric motors use 2.
	Strokes int
	// IdleRPM and MaxRPM bound the loop set.
	IdleRPM, MaxRPM float64
	// FiringAngles are crank degrees from the start of the cycle, one per cylinder in firing order; nil fires evenly.
	FiringAngles []float64
	// CylinderGain scales each cylinder's pulse, in firing order; nil is 1 for every cylinder.
	CylinderGain []float64
	// PulseMs is the time constant of a combustion pulse, shortened at high RPM to a fifth of the firing interval.
	PulseMs float64
	// Resonances shape the exhaust.
	Resonances []Resonance
	// Brightness is the exhaust low-pass in Hz on load at the top of the range.
	Brightness float64
	// Exhaust, Intake, Mechanical and Prop weigh the parts of the mix; for an electric motor Exhaust weighs its whine and Intake the air noise.
	Exhaust, Intake, Mechanical, Prop float64
	// PropPasses is how many propeller blades pass per engine cycle, 0 for no propeller.
	PropPasses int
	// Jitter moves each firing by up to this share of the firing interval, and AmpJitter scales its strength by up to this share.
	Jitter, AmpJitter float64
	// Harmonics are the gains of an electric motor's whine at 1, 2, 3... times the pole pass frequency.
	Harmonics []float64
	// GearOrder is the gear whine of an electric drive in multiples of the rotor speed, 0 for none, at GearGain.
	GearOrder int
	GearGain  float64
}

// Presets are the engines -preset names.
var Presets = []Engine{
	{
		Name: "inline4", Cylinders: 4, Strokes: 4, IdleRPM: 800, MaxRPM: 7000,
		CylinderGain: []float64{1, 0.94, 1.03, 0.97}, PulseMs: 0.9,
		Resonances: []Resonance{{160, 2.2, 1}, {520, 3, 0.6}, {1450, 2.5, 0.3}}, Brightness: 4200,
		Exhaust: 1, Intake: 0.18, Mechanical: 0.07, Jitter: 0.02, AmpJitter: 0.1,
	},
	{
		// A cross-plane V8 fires 1-8-4-3-6-5-7-2, so each bank's pulses come unevenly and the louder bank's pattern burbles once a cycle.
		Name: "v8", Cylinders: 8, Strokes: 4, IdleRPM: 650, MaxRPM: 6800,
		CylinderGain: []float64{1, 0.82, 0.84, 1, 0.83, 0.98, 1.02, 0.81}, PulseMs: 1.3,
		Resonances: []Resonance{{95, 2, 1}, {310, 2.5, 0.7}, {900, 2, 0.35}}, Brightness: 3000,
		Exhaust: 1, Intake: 0.15, Mechanical: 0.05, Jitter: 0.03, AmpJitter: 0.14,
	},
	{
		// A 90-degree V-twin fires at 0 and 270 degrees of its 720.
		Name: "motorbike", Cylinders: 2, Strokes: 4, IdleRPM: 1200, MaxRPM: 11000,
		FiringAngles: []float64{0, 270}, CylinderGain: []float64{1, 0.92}, PulseMs: 0.7,
		Resonances: []Resonance{{210, 2.5, 1}, {700, 3, 0.6}, {2100, 2.5, 0.35}}, Brightness: 6000,
		Exhaust: 1, Intake: 0.25, Mechanical: 0.1, Jitter: 0.03, AmpJitter: 0.15,
	},
	{
		Name: "electric", Electric: true, Cylinders: 4, Strokes: 2, IdleRPM: 500, MaxRPM: 16000,
		Harmonics: []float64{1, 0.45, 0.2}, GearOrder: 31, GearGain: 0.25,
		Exhaust: 1, Intake: 0.08, Mechanical: 0.02,
	},
	{
		// A nine-cylinder radial turning a three-blade propeller through a 2:1 reduction, so three blades pass per engine cycle.
		Name: "prop-plane", Cylinders: 9, Strokes: 4, IdleRPM: 600, MaxRPM: 2700,
		CylinderGain: []float64{1, 0.96, 1.02, 0.98, 1.01, 0.95, 1.03, 0.97, 1}, PulseMs: 1.6,
		Resonances: []Resonance{{110, 2, 1}, {380, 2.5, 0.6}, {1100, 2, 0.3}}, Brightness: 2800,
		Exhaust: 1, Intake: 0.12, Mechanical: 0.12, Prop: 0.6, PropPasses: 3, Jitter: 0.03, AmpJitter: 0.1,
	},
}

// PresetNames lists the presets in order.
func PresetNames() []string {
	names := make([]string, len(Presets))
	for i, p := range Presets {
		names[i] = p.Name
	}
	return names
}

// LookupPreset returns the preset called name.
func LookupPreset(name string) (Engine, bool) {
	i := slices.IndexFunc(Presets, func(e Engine) bool { return e.Name == name })
	if i < 0 {
		return Engine{}, false
	}
	e := Presets[i]
	e.FiringAngles, e.CylinderGain, e.Resonances, e.Harmonics = slices.Clone(e.FiringAngles), slices.Clone(e.CylinderGain), slices.Clone(e.Resonances), slices.Clone(e.Harmonics)
	return e, true
}

// WithCylinders returns e with n cylinders (pole pairs for an electric motor); a count other than the preset's fires evenly with equal cylinders.
func (e Engine) WithCylinders(n int) Engine {
	if n != e.Cylinders {
		e.Cylinders, e.FiringAngles, e.CylinderGain = n, nil, nil
	}
	return e
}

// CycleRevs is the crank revolutions of one engine cycle.
func (e Engine) CycleRevs() float64 { return float64(e.Strokes) / 2 }

// FiringHz is the firing frequency at rpm: rpm/60 * cylinders/2 for a four-stroke engine, rpm/60 * cylinders for a two-stroke one, and the pole pass frequency of an electric motor.
func (e Engine) FiringHz(rpm float64) float64 {
	return rpm / 60 * float64(e.Cylinders) / e.CycleRevs()
}

// angle is the crank angle of the c-th firing as a share of the cycle.
func (e Engine) angle(c int) float64 {
	if e.FiringAngles != nil {
		return e.FiringAngles[c] / (180 * float64(e.Strokes))
	}
	return float64(c) / float64(e.Cylinders)
}

func (e Engine) gain(c int) float64 {
	if e.CylinderGain != nil {
		return e.CylinderGain[c]
	}
	return 1
}

// Limits of the options.
const (
	MaxSteps     = 64
	MaxCylinders = 16
	MinRPM       = 100
	MaxRPM       = 30000
	MinLoopMs    = 250
	MaxLoopMs    = 10000
	MinRate      = 8000
	MaxRate      = 192000
)

// Options shape a loop set.
type Options struct {
	Engine Engine
	// Steps is the number of RPM steps from IdleRPM to MaxRPM, spaced by equal pitch ratios.
	Steps int
	// OnLoad and OffLoad pick the loops to write: on load (throttle open) and off load (coasting).
	OnLoad, OffLoad bool
	// LoopMs is the length each loop aims at; each is rounded to whole engine cycles.
	LoopMs int
	// Rate is the sample rate.
	Rate int
	// Seed seeds every random choice, so the same options give the same samples.
	Seed uint64
	// Crossfade is the share of each step's pitch interval two neighbours crossfade over, in (0, 1].
	Crossfade float64
}

// DefaultOptions are kiln enginesound's defaults for e.
func DefaultOptions(e Engine) Options {
	return Options{Engine: e, Steps: 8, OnLoad: true, LoopMs: 2000, Rate: 44100, Seed: 1, Crossfade: 0.5}
}

// Validate reports the first option Synthesize cannot use.
func (o Options) Validate() error {
	e := o.Engine
	finite := func(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
	switch {
	case o.Steps < 1 || o.Steps > MaxSteps:
		return fmt.Errorf("steps must lie in 1..%d, got %d", MaxSteps, o.Steps)
	case e.Cylinders < 1 || e.Cylinders > MaxCylinders:
		return fmt.Errorf("cylinders must lie in 1..%d, got %d", MaxCylinders, e.Cylinders)
	case !finite(e.IdleRPM) || e.IdleRPM < MinRPM || e.IdleRPM > MaxRPM:
		return fmt.Errorf("idle-rpm must lie in %d..%d, got %g", MinRPM, MaxRPM, e.IdleRPM)
	case !finite(e.MaxRPM) || e.MaxRPM < MinRPM || e.MaxRPM > MaxRPM:
		return fmt.Errorf("max-rpm must lie in %d..%d, got %g", MinRPM, MaxRPM, e.MaxRPM)
	case e.MaxRPM <= e.IdleRPM:
		return fmt.Errorf("max-rpm %g must be above idle-rpm %g", e.MaxRPM, e.IdleRPM)
	case !o.OnLoad && !o.OffLoad:
		return fmt.Errorf("load must pick on, off or both")
	case o.LoopMs < MinLoopMs || o.LoopMs > MaxLoopMs:
		return fmt.Errorf("loop-ms must lie in %d..%d, got %d", MinLoopMs, MaxLoopMs, o.LoopMs)
	case o.Rate < MinRate || o.Rate > MaxRate:
		return fmt.Errorf("rate must lie in %d..%d, got %d", MinRate, MaxRate, o.Rate)
	case !finite(o.Crossfade) || o.Crossfade <= 0 || o.Crossfade > 1:
		return fmt.Errorf("crossfade must lie in 0..1 and above 0, got %g", o.Crossfade)
	case e.FiringHz(e.MaxRPM) > float64(o.Rate)/8:
		return fmt.Errorf("%d cylinders fire at %.0f Hz at max-rpm %g, above an eighth of the %d Hz sample rate", e.Cylinders, e.FiringHz(e.MaxRPM), e.MaxRPM, o.Rate)
	}
	steps := o.StepRPMs()
	for i := 1; i < len(steps); i++ {
		if steps[i] <= steps[i-1] {
			return fmt.Errorf("%d steps from %g to %g rpm round to the same rpm twice; use fewer steps or a wider range", o.Steps, e.IdleRPM, e.MaxRPM)
		}
	}
	return nil
}

// StepRPMs are the nominal RPM of each step, whole numbers spaced by equal ratios from IdleRPM to MaxRPM.
func (o Options) StepRPMs() []int {
	out := make([]int, o.Steps)
	for i := range out {
		r := o.Engine.IdleRPM
		if o.Steps > 1 {
			r = o.Engine.IdleRPM * math.Pow(o.Engine.MaxRPM/o.Engine.IdleRPM, float64(i)/float64(o.Steps-1))
		}
		out[i] = int(math.Round(r))
	}
	return out
}
