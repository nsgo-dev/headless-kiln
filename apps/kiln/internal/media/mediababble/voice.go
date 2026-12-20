package mediababble

import (
	"fmt"
	"slices"
)

// Waves an oscillator plays.
const (
	WaveSine     = "sine"
	WaveSquare   = "square"
	WaveTriangle = "triangle"
	WaveSaw      = "saw"
	WaveNoise    = "noise"
)

// Waves are the oscillator waves, in the order the usage lists them.
var Waves = []string{WaveSine, WaveSquare, WaveTriangle, WaveSaw, WaveNoise}

// Modes of speech.
const (
	// ModeBlip plays one short blip per voiced glyph, or per Every-th one.
	ModeBlip = "blip"
	// ModeSyllable plays one vowel-formant syllable per vowel group, with a consonant burst at its onset.
	ModeSyllable = "syllable"
)

// Modes are the speech modes.
var Modes = []string{ModeBlip, ModeSyllable}

// Voice is how a character sounds.
type Voice struct {
	// Name is the preset the voice started from.
	Name string `json:"name"`
	// Wave is the oscillator: one of Waves.
	Wave string `json:"wave"`
	// Mode is the default speech mode: one of Modes.
	Mode string `json:"mode"`
	// Pitch is the fundamental frequency in Hz that letters vary around.
	Pitch float64 `json:"pitch"`
	// PitchVar is how far in semitones, up or down, a letter or syllable moves the pitch.
	PitchVar float64 `json:"pitchVar"`
	// Formant scales the vowel formant frequencies: above 1 a smaller, brighter head, below 1 a larger, darker one.
	Formant float64 `json:"formant"`
	// Blip is the longest a blip lasts in seconds; a syllable lasts up to four blips.
	Blip float64 `json:"blip"`
	// Glide is the pitch change in semitones over each sound, as a chirp rises.
	Glide float64 `json:"glide"`
	// Vibrato is the depth in semitones of a 6 Hz pitch wobble.
	Vibrato float64 `json:"vibrato"`
	// Breath is the share of noise mixed into the oscillator, 0 to 1.
	Breath float64 `json:"breath"`
	// LowPass is a one-pole low-pass cutoff in Hz that darkens the voice; 0 is none.
	LowPass float64 `json:"lowPass"`
	// Steps quantizes each letter's pitch to whole semitones, as a robot's does.
	Steps bool `json:"steps"`
	// Buzz is the frequency in Hz of an amplitude modulation that makes the voice metallic; 0 is none.
	Buzz float64 `json:"buzz"`
}

// presets are kiln babble's voices, designed for it.
var presets = []Voice{
	{Name: "squeak", Wave: WaveSine, Mode: ModeBlip, Pitch: 880, PitchVar: 4, Formant: 1.4, Blip: 0.045, Glide: 1, Vibrato: 0.1},
	{Name: "chirp", Wave: WaveTriangle, Mode: ModeBlip, Pitch: 1250, PitchVar: 3, Formant: 1.6, Blip: 0.035, Glide: 5},
	{Name: "mumble", Wave: WaveTriangle, Mode: ModeSyllable, Pitch: 175, PitchVar: 3, Formant: 0.95, Blip: 0.06, Glide: -0.5, Vibrato: 0.15, Breath: 0.05, LowPass: 1800},
	{Name: "robot", Wave: WaveSquare, Mode: ModeBlip, Pitch: 220, PitchVar: 5, Formant: 1, Blip: 0.05, Steps: true, Buzz: 70},
	{Name: "deep", Wave: WaveSaw, Mode: ModeSyllable, Pitch: 92, PitchVar: 2, Formant: 0.8, Blip: 0.07, Glide: -0.7, Vibrato: 0.1, LowPass: 2600},
	{Name: "whisper", Wave: WaveNoise, Mode: ModeSyllable, Pitch: 300, PitchVar: 0, Formant: 1.1, Blip: 0.06, Breath: 1},
}

// PresetNames returns the preset voices' names.
func PresetNames() []string {
	names := make([]string, len(presets))
	for i, p := range presets {
		names[i] = p.Name
	}
	return names
}

// LookupPreset returns the preset voice called name.
func LookupPreset(name string) (Voice, bool) {
	for _, p := range presets {
		if p.Name == name {
			return p, true
		}
	}
	return Voice{}, false
}

// Validate reports the first field out of range, named as its flag.
func (v Voice) Validate() error {
	switch {
	case !slices.Contains(Waves, v.Wave):
		return fmt.Errorf("wave must be one of %v, got %q", Waves, v.Wave)
	case !slices.Contains(Modes, v.Mode):
		return fmt.Errorf("mode must be blip or syllable, got %q", v.Mode)
	case !(v.Pitch >= 30 && v.Pitch <= 4000):
		return fmt.Errorf("pitch must be 30..4000 Hz, got %g", v.Pitch)
	case !(v.PitchVar >= 0 && v.PitchVar <= 24):
		return fmt.Errorf("pitch-var must be 0..24 semitones, got %g", v.PitchVar)
	case !(v.Formant >= 0.25 && v.Formant <= 4):
		return fmt.Errorf("formant must be 0.25..4, got %g", v.Formant)
	}
	return nil
}
