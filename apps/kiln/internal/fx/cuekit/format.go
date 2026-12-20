// Package cuekit is kiln cues' engine: it gathers Kiln-made presentation assets, particle emitters from kiln emitter, sounds from kiln sfx, camera shakes and sprite flashes, into one NSGo Game cue file (pkg/cues, version 1), as Unreal's GameplayCue notifies and Unity's Feel feedbacks map gameplay events to presentation. A *.cuekit.yaml manifest, or a preset pack, maps each cue tag to its sources; cuekit generates or copies the assets, writes the cue file with paths NSGo Game's cuefx runner resolves, runs every flash through kiln flashcheck's photosensitivity analysis, steps each shake through cuefx's own shake to hold it to a comfort limit, and draws a contact sheet.
package cuekit

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cues/cuefx"
	"github.com/nsgo-dev/nsgo-game/pkg/loaderr"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formspec"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
)

// FormatVersion is the only version of the *.cuekit.yaml format.
const FormatVersion = 1

// Manifest defaults and limits.
const (
	// DefaultUnitsPerMetre is how many 2D world units, the points NSGo Game's particles move in, one metre of a kiln emitter spans.
	DefaultUnitsPerMetre = 32
	// DefaultSpriteSize is the size in world units of the particle frame a game draws at a particle size of 1.
	DefaultSpriteSize = 8
	// DefaultEmit is how long a one-shot cue's emitter keeps up its continuous rate, as repeated bursts.
	DefaultEmit = 300 * time.Millisecond
	// DefaultFlashRate is how many times a second the photosensitivity check fires a flash when the manifest gives no rate.
	DefaultFlashRate = 1
	// MaxFlashRate bounds a flash's rate.
	MaxFlashRate = 30
	// DefaultCoverage is the share of the screen a flashing target covers in the photosensitivity check: the whole screen, as a close-up or a screen-filling sprite shows it.
	DefaultCoverage = 1
	// DefaultBackground is the colour a flash is checked over.
	DefaultBackground = "#000000"
	// MaxDuration bounds a shake's, a flash's and a one-shot emission's duration.
	MaxDuration = 10 * time.Second
)

// File is a *.cuekit.yaml manifest: which Kiln sources make each cue's presentation. Preset starts from a preset pack's cues, which Cues replace by tag and add to; Events are the cue tags the game fires, and one with no cue is reported.
type File struct {
	Version       int      `yaml:"version"`
	Preset        string   `yaml:"preset,omitempty"`
	Events        []string `yaml:"events,omitempty"`
	UnitsPerMetre float64  `yaml:"unitsPerMetre,omitempty"`
	SpriteSize    float64  `yaml:"spriteSize,omitempty"`
	Background    string   `yaml:"background,omitempty"`
	Cues          []Cue    `yaml:"cues,omitempty"`
}

// Cue is one cue tag's sources. Once and WhileActive are the cue file's: one-shot on EventExecuted, or held between EventAdded and EventRemoved; Once defaults to true unless WhileActive is set.
type Cue struct {
	Tag         string     `yaml:"tag"`
	Once        *bool      `yaml:"once,omitempty"`
	WhileActive bool       `yaml:"whileActive,omitempty"`
	Particles   *Particles `yaml:"particles,omitempty"`
	Sound       *Sound     `yaml:"sound,omitempty"`
	Shake       *Shake     `yaml:"shake,omitempty"`
	Flash       *Flash     `yaml:"flash,omitempty"`
	Animation   string     `yaml:"animation,omitempty"`
}

// Particles is a kiln emitter preset, or a file: a kiln emitter .json to convert, or an NSGo Game .particles.yaml or .effect.yaml to copy.
type Particles struct {
	Preset string  `yaml:"preset,omitempty"`
	File   string  `yaml:"file,omitempty"`
	Seed   int64   `yaml:"seed,omitempty"`
	Scale  float64 `yaml:"scale,omitempty"`
	Emit   string  `yaml:"emit,omitempty"`
	Attach string  `yaml:"attach,omitempty"`
	Offset *Offset `yaml:"offset,omitempty"`
}

// Offset shifts the emitter from its attach point in world units.
type Offset struct {
	X float64 `yaml:"x,omitempty"`
	Y float64 `yaml:"y,omitempty"`
	Z float64 `yaml:"z,omitempty"`
}

// Sound is a kiln sfx preset, or a file: a kiln sfx params .json to render, or an audio clip or .sound.yaml to copy.
type Sound struct {
	Preset string   `yaml:"preset,omitempty"`
	File   string   `yaml:"file,omitempty"`
	Seed   int64    `yaml:"seed,omitempty"`
	LUFS   *float64 `yaml:"lufs,omitempty"`
	Loop   bool     `yaml:"loop,omitempty"`
}

// Shake is a shake preset, or an amplitude and duration; given beside a preset they replace its values.
type Shake struct {
	Preset    string   `yaml:"preset,omitempty"`
	Amplitude *float64 `yaml:"amplitude,omitempty"`
	Duration  string   `yaml:"duration,omitempty"`
}

// Flash is a flash preset, or a colour and duration; given beside a preset they replace its values. Rate and Coverage describe how the game shows it, for the photosensitivity check only.
type Flash struct {
	Preset   string  `yaml:"preset,omitempty"`
	Color    string  `yaml:"color,omitempty"`
	Duration string  `yaml:"duration,omitempty"`
	Rate     float64 `yaml:"rate,omitempty"`
	Coverage float64 `yaml:"coverage,omitempty"`
}

const fixDoc = "correct the manifest to match kiln spec cuekit"

// Parse decodes a *.cuekit.yaml manifest strictly and checks it; an error carries the field, line and column it is about.
func Parse(file string, data []byte) (*File, error) {
	f, err := parse(data)
	if err != nil {
		return nil, loaderr.Locate(err, file, data, fixDoc)
	}
	return f, nil
}

func parse(data []byte) (*File, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, loaderr.Errorf("", "write a version: 1 manifest with cues or a preset", "cuekit: empty file")
	}
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	var f File
	if err := dec.Decode(&f); err != nil {
		return nil, fmt.Errorf("cuekit: decode: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, loaderr.Errorf("", "keep one YAML document in the file", "cuekit: unexpected trailing YAML document")
	}
	if err := f.Check(); err != nil {
		return nil, err
	}
	return &f, nil
}

// Check validates f's keys, presets, durations and colours.
func (f *File) Check() error {
	if f.Version != FormatVersion {
		return loaderr.Errorf("version", fmt.Sprintf("set version to %d", FormatVersion), "cuekit: unsupported version %d", f.Version)
	}
	if f.Preset != "" && !slices.Contains(Packs, f.Preset) {
		return loaderr.Errorf("preset", "use "+strings.Join(Packs, ", "), "cuekit: no preset pack %q", f.Preset)
	}
	if f.Preset == "" && len(f.Cues) == 0 {
		return loaderr.Errorf("cues", "list cues, or start from a preset pack", "cuekit: no cues")
	}
	for i, e := range f.Events {
		if !ValidTag(e) {
			return loaderr.Errorf(loaderr.Path("events", i), "write a dotted tag such as cue.hit", "cuekit: event %q is not a dotted tag", e)
		}
	}
	if !positive(f.UnitsPerMetre, true) {
		return loaderr.Errorf("unitsPerMetre", "give a positive number", "cuekit: unitsPerMetre %g is not positive", f.UnitsPerMetre)
	}
	if !positive(f.SpriteSize, true) {
		return loaderr.Errorf("spriteSize", "give a positive number", "cuekit: spriteSize %g is not positive", f.SpriteSize)
	}
	if f.Background != "" {
		if _, err := mediaflash.ParseBackground(f.Background); err != nil || !strings.HasPrefix(f.Background, "#") {
			return loaderr.Errorf("background", "write #rrggbb", "cuekit: background %q is not a colour", f.Background)
		}
	}
	seen := map[string]bool{}
	for i := range f.Cues {
		if err := f.Cues[i].check(loaderr.Path("cues", i), seen); err != nil {
			return err
		}
	}
	return nil
}

func positive(v float64, zeroOK bool) bool {
	if v == 0 {
		return zeroOK
	}
	return v > 0 && !math.IsInf(v, 0)
}

func (c *Cue) check(base string, seen map[string]bool) error {
	at := func(k ...any) string { return loaderr.Join(base, k...) }
	if !ValidTag(c.Tag) {
		return loaderr.Errorf(at("tag"), "write the tag as dot-separated names of ASCII letters, digits, '_' and '-', each starting with a letter, such as cue.hit", "cuekit: tag %q is not a dotted tag", c.Tag)
	}
	if seen[c.Tag] {
		return loaderr.Errorf(at("tag"), "give each cue its own tag", "cuekit: two cues are tagged %q", c.Tag)
	}
	seen[c.Tag] = true
	if c.Once != nil && !*c.Once && !c.WhileActive {
		return loaderr.Errorf(at("once"), "set once: true, whileActive: true, or both", "cuekit: cue %q plays neither once nor while active", c.Tag)
	}
	if p := c.Particles; p != nil {
		if (p.Preset == "") == (p.File == "") {
			return loaderr.Errorf(at("particles"), "give a kiln emitter preset or a file", "cuekit: cue %q particles needs one of preset and file", c.Tag)
		}
		if p.Preset != "" && !slices.Contains(EmitterPresets(), p.Preset) {
			return loaderr.Errorf(at("particles", "preset"), "use "+strings.Join(EmitterPresets(), ", "), "cuekit: no emitter preset %q", p.Preset)
		}
		if p.File != "" && (p.Seed != 0 || p.Scale != 0) {
			return loaderr.Errorf(at("particles", "file"), "set seed and scale in the kiln emitter run that wrote the file", "cuekit: cue %q particles seed and scale apply to a preset", c.Tag)
		}
		if !positive(p.Scale, true) {
			return loaderr.Errorf(at("particles", "scale"), "give a positive scale", "cuekit: particles scale %g is not positive", p.Scale)
		}
		if _, err := duration(p.Emit, true); err != nil {
			return loaderr.Errorf(at("particles", "emit"), "write a duration such as 300ms", "cuekit: particles emit: %v", err)
		}
		if o := p.Offset; o != nil && !(finite(o.X) && finite(o.Y) && finite(o.Z)) {
			return loaderr.Errorf(at("particles", "offset"), "give finite numbers", "cuekit: particles offset is not finite")
		}
	}
	if s := c.Sound; s != nil {
		if (s.Preset == "") == (s.File == "") {
			return loaderr.Errorf(at("sound"), "give a kiln sfx preset or a file", "cuekit: cue %q sound needs one of preset and file", c.Tag)
		}
		if s.Preset != "" && !slices.Contains(SoundPresets(), s.Preset) {
			return loaderr.Errorf(at("sound", "preset"), "use "+strings.Join(SoundPresets(), ", "), "cuekit: no sfx preset %q", s.Preset)
		}
		if s.LUFS != nil && !(*s.LUFS >= -70 && *s.LUFS < 0) {
			return loaderr.Errorf(at("sound", "lufs"), "give a loudness in -70..0", "cuekit: sound lufs %g is out of range", *s.LUFS)
		}
		if s.File != "" && (s.Seed != 0 || (s.LUFS != nil && !strings.EqualFold(ext(s.File), ".json"))) {
			return loaderr.Errorf(at("sound", "file"), "seed applies to a preset, lufs to a preset or a params file", "cuekit: cue %q sound seed or lufs does not apply to %s", c.Tag, s.File)
		}
	}
	if s := c.Shake; s != nil {
		if s.Preset != "" {
			if _, ok := shakePresets[s.Preset]; !ok {
				return loaderr.Errorf(at("shake", "preset"), "use "+strings.Join(ShakePresets(), ", "), "cuekit: no shake preset %q", s.Preset)
			}
		} else if s.Amplitude == nil || s.Duration == "" {
			return loaderr.Errorf(at("shake"), "give a preset, or an amplitude and a duration", "cuekit: cue %q shake needs a preset or amplitude and duration", c.Tag)
		}
		if a := s.Amplitude; a != nil && !(finite(*a) && *a >= 0) {
			return loaderr.Errorf(at("shake", "amplitude"), "give a finite non-negative number", "cuekit: shake amplitude %g is out of range", *a)
		}
		if _, err := duration(s.Duration, true); err != nil {
			return loaderr.Errorf(at("shake", "duration"), "write a duration such as 150ms", "cuekit: shake duration: %v", err)
		}
	}
	if fl := c.Flash; fl != nil {
		if fl.Preset != "" {
			if _, ok := FlashColor(fl.Preset); !ok {
				return loaderr.Errorf(at("flash", "preset"), "use "+strings.Join(FlashPresets(), ", "), "cuekit: no flash preset %q", fl.Preset)
			}
		} else if fl.Color == "" || fl.Duration == "" {
			return loaderr.Errorf(at("flash"), "give a preset, or a color and a duration", "cuekit: cue %q flash needs a preset or color and duration", c.Tag)
		}
		if fl.Color != "" {
			if _, ok := cuefx.ParseColor(fl.Color); !ok {
				return loaderr.Errorf(at("flash", "color"), "write #rgb, #rrggbb, #rrggbbaa or a name NSGo Game's cuefx knows, such as white", "cuekit: flash color %q is not a colour", fl.Color)
			}
		}
		if _, err := duration(fl.Duration, true); err != nil {
			return loaderr.Errorf(at("flash", "duration"), "write a duration such as 80ms", "cuekit: flash duration: %v", err)
		}
		if fl.Rate != 0 && !(fl.Rate > 0 && fl.Rate <= MaxFlashRate) {
			return loaderr.Errorf(at("flash", "rate"), fmt.Sprintf("give a rate above 0 and at most %d a second", MaxFlashRate), "cuekit: flash rate %g is out of range", fl.Rate)
		}
		if fl.Coverage != 0 && !(fl.Coverage > 0 && fl.Coverage <= 1) {
			return loaderr.Errorf(at("flash", "coverage"), "give a share of the screen in (0, 1]", "cuekit: flash coverage %g is out of range", fl.Coverage)
		}
	}
	if strings.TrimSpace(c.Animation) != c.Animation {
		return loaderr.Errorf(at("animation"), "remove the surrounding spaces", "cuekit: animation %q has surrounding spaces", c.Animation)
	}
	return nil
}

func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }

// duration reads a Go duration string above 0 and at most MaxDuration; "" is 0 when emptyOK.
func duration(s string, emptyOK bool) (time.Duration, error) {
	if s == "" {
		if emptyOK {
			return 0, nil
		}
		return 0, fmt.Errorf("missing duration")
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		return 0, err
	}
	if d <= 0 || d > MaxDuration {
		return 0, fmt.Errorf("%s is not above 0 and at most %s", s, MaxDuration)
	}
	return d, nil
}

// ValidTag reports whether s is a dotted cue tag as NSGo Game's cues.Validate reads one: ^[A-Za-z][A-Za-z0-9_-]*(\.[A-Za-z][A-Za-z0-9_-]*)*$.
func ValidTag(s string) bool {
	if s == "" {
		return false
	}
	for seg := range strings.SplitSeq(s, ".") {
		if seg == "" || !isLetter(seg[0]) {
			return false
		}
		for i := 1; i < len(seg); i++ {
			c := seg[i]
			if !isLetter(c) && !(c >= '0' && c <= '9') && c != '_' && c != '-' {
				return false
			}
		}
	}
	return true
}

func isLetter(c byte) bool { return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }

const example = `version: 1
preset: action
events: [cue.hit, cue.block, cue.status.burning]
cues:
  - tag: cue.hit
    particles: {preset: sparks, scale: 0.5, attach: chest}
    sound: {preset: hit, seed: 4}
    shake: {preset: light}
    flash: {preset: hit-flash, rate: 4, coverage: 0.2}
    animation: hurt
  - tag: cue.status.burning
    whileActive: true
    particles: {preset: fire, scale: 0.4}
    flash: {color: "#ff5511", duration: 200ms}
`

// Format describes *.cuekit.yaml for kiln spec and kiln schema.
func Format() (*formspec.Format, error) {
	root, _, err := formspec.FromStruct(reflect.TypeFor[File](), formspec.StructOptions{
		Notes: map[string]formspec.Note{
			"File.version":       {Required: true, Doc: "1"},
			"File.preset":        {Enum: Packs, Doc: "start from this pack's cues; cues replace its cues of the same tag"},
			"File.events":        {Doc: "tags the game fires; one with no cue is cue-unmapped-tag"},
			"File.unitsPerMetre": {Default: "32", Doc: "world units a kiln emitter metre spans"},
			"File.spriteSize":    {Default: "8", Doc: "world units of the particle frame at size 1"},
			"File.background":    {Default: DefaultBackground, Doc: "#rrggbb flashes are checked over"},
			"Cue.tag":            {Required: true, Doc: "dotted, such as cue.hit"},
			"Cue.once":           {Default: "true unless whileActive"},
			"Cue.animation":      {Doc: "animation state the target enters"},
			"Particles.preset":   {Enum: EmitterPresets(), Doc: "kiln emitter preset"},
			"Particles.file":     {Doc: "kiln emitter .json, or .particles.yaml or .effect.yaml to copy"},
			"Particles.seed":     {Default: "1"},
			"Particles.scale":    {Default: "1", Doc: "kiln emitter -scale"},
			"Particles.emit":     {Default: "300ms", Doc: "once: how long the rate keeps up, as bursts"},
			"Particles.attach":   {Doc: "target attach point"},
			"Sound.preset":       {Enum: SoundPresets(), Doc: "kiln sfx preset"},
			"Sound.file":         {Doc: "kiln sfx params .json, or a clip or .sound.yaml to copy"},
			"Sound.seed":         {Default: "1"},
			"Sound.lufs":         {Doc: "loudness to normalize to"},
			"Shake.preset":       {Enum: ShakePresets()},
			"Shake.amplitude":    {Unit: "world units"},
			"Shake.duration":     {Doc: "such as 150ms"},
			"Flash.preset":       {Enum: FlashPresets(), Doc: "colour of kiln texspritetint's preset"},
			"Flash.color":        {Doc: "#rrggbb or a cuefx name"},
			"Flash.duration":     {Doc: "such as 80ms"},
			"Flash.rate":         {Default: "1", Doc: "most fires a second, for the flash check"},
			"Flash.coverage":     {Default: "1", Doc: "share of the screen the target covers, for the flash check"},
		},
	})
	if err != nil {
		return nil, err
	}
	return &formspec.Format{
		Name:  "cuekit",
		Title: "kiln cuekit: *.cuekit.yaml, the Kiln sources of each gameplay cue's particles, sound, shake, flash and animation; write an NSGo Game cue file with kiln cues <file> -o game.cues.yaml",
		Notes: []string{
			"Types: s string, b bool, i integer, n number, [t] list. ! required, =default. Paths are relative to the manifest. A part takes a preset or a file, and a shake or flash preset's values give way to the keys beside it.",
		},
		Root:    root,
		Example: example,
	}, nil
}
