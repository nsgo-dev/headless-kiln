package mediababble

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"
)

// Cast maps speaker names to voices, read from the -cast YAML file.
type Cast struct {
	// Speakers are the voices by speaker name, as a line's "Name: text" prefix gives it.
	Speakers map[string]CastVoice `yaml:"speakers"`
}

// CastVoice is a speaker's voice: a preset and the fields that override it.
type CastVoice struct {
	Voice    string   `yaml:"voice"`
	Wave     string   `yaml:"wave"`
	Mode     string   `yaml:"mode"`
	Pitch    *float64 `yaml:"pitch"`
	PitchVar *float64 `yaml:"pitchVar"`
	Formant  *float64 `yaml:"formant"`
	Speed    *float64 `yaml:"speed"`
	Every    *int     `yaml:"every"`
}

// ParseCast decodes a cast file strictly: unknown keys, presets, waves and modes are errors, and every speaker names a voice.
func ParseCast(data []byte) (Cast, error) {
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var c Cast
	if err := dec.Decode(&c); err != nil {
		return Cast{}, err
	}
	if len(c.Speakers) == 0 {
		return Cast{}, errors.New("cast lists no speakers")
	}
	for _, name := range c.Names() {
		cv := c.Speakers[name]
		if !ValidSpeaker(name) {
			return Cast{}, fmt.Errorf("speaker %q: a name is 1 to 40 letters, digits, spaces, _ - . or '", name)
		}
		if _, ok := LookupPreset(cv.Voice); !ok {
			return Cast{}, fmt.Errorf("speaker %q: voice must be one of %s, got %q", name, strings.Join(PresetNames(), ", "), cv.Voice)
		}
		v := cv.Resolve()
		if err := v.Validate(); err != nil {
			return Cast{}, fmt.Errorf("speaker %q: %w", name, err)
		}
		if cv.Speed != nil {
			if o := (Options{Speed: *cv.Speed, Every: 1, Rate: 44100}); o.Validate() != nil {
				return Cast{}, fmt.Errorf("speaker %q: %w", name, o.Validate())
			}
		}
		if cv.Every != nil && *cv.Every < 1 {
			return Cast{}, fmt.Errorf("speaker %q: every must be at least 1, got %d", name, *cv.Every)
		}
	}
	return c, nil
}

// Names returns the speakers' names, sorted.
func (c Cast) Names() []string {
	names := make([]string, 0, len(c.Speakers))
	for n := range c.Speakers {
		names = append(names, n)
	}
	slices.Sort(names)
	return names
}

// Resolve returns the speaker's voice: its preset with the cast's overrides.
func (cv CastVoice) Resolve() Voice {
	v, _ := LookupPreset(cv.Voice)
	if cv.Wave != "" {
		v.Wave = cv.Wave
	}
	if cv.Mode != "" {
		v.Mode = cv.Mode
	}
	if cv.Pitch != nil {
		v.Pitch = *cv.Pitch
	}
	if cv.PitchVar != nil {
		v.PitchVar = *cv.PitchVar
	}
	if cv.Formant != nil {
		v.Formant = *cv.Formant
	}
	return v
}

// ValidSpeaker reports whether name can be a speaker: 1 to 40 letters, digits, spaces, _ - . or ', not starting or ending with a space.
func ValidSpeaker(name string) bool {
	if name == "" || len([]rune(name)) > 40 || strings.TrimSpace(name) != name {
		return false
	}
	for _, r := range name {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune(" _-.'", r)) {
			return false
		}
	}
	return true
}

// SplitSpeaker separates a "Name: text" line, as NSGo Game's Yarn Spinner lines name their speaker, when the cast lists Name; otherwise it returns the whole line and no speaker.
func (c Cast) SplitSpeaker(line string) (speaker, text string) {
	name, rest, ok := strings.Cut(line, ":")
	if !ok || !(rest == "" || rest[0] == ' ' || rest[0] == '\t') {
		return "", line
	}
	name = strings.TrimSpace(name)
	if _, ok := c.Speakers[name]; !ok {
		return "", line
	}
	return name, strings.TrimSpace(rest)
}
