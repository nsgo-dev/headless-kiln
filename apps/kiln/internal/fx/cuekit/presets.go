package cuekit

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediatexthatch"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevfx"
)

// PackAction is the action game pack: hit, crit, heal, pickup, death and levelup.
const PackAction = "action"

// Packs are the preset packs.
var Packs = []string{PackAction}

// EmitterPresets are the kiln emitter presets a cue's particles may name.
func EmitterPresets() []string { return scenevfx.EmitterPresets() }

// SoundPresets are the kiln sfx presets a cue's sound may name.
func SoundPresets() []string {
	out := make([]string, 0, len(mediasfx.Presets))
	for _, p := range mediasfx.Presets {
		out = append(out, p.Name)
	}
	return out
}

// shakeSpec is a shake preset in world units.
type shakeSpec struct {
	amplitude float64
	duration  time.Duration
}

// shakePresets are camera shakes sized for a 2D view a few hundred world units tall.
var shakePresets = map[string]shakeSpec{
	"light":  {2, 120 * time.Millisecond},
	"medium": {4, 220 * time.Millisecond},
	"heavy":  {8, 400 * time.Millisecond},
}

// ShakePresets lists the shake presets, lightest first.
func ShakePresets() []string {
	return slices.SortedFunc(maps.Keys(shakePresets), func(a, b string) int {
		return cmp.Compare(shakePresets[a].amplitude, shakePresets[b].amplitude)
	})
}

// flashPresets are the kiln texspritetint presets a flash takes the colour of, with how long the flash lasts.
var flashPresets = map[string]time.Duration{
	"hit-flash": 80 * time.Millisecond,
	"poison":    200 * time.Millisecond,
	"frozen":    250 * time.Millisecond,
	"burn":      150 * time.Millisecond,
	"gold":      250 * time.Millisecond,
	"ghost":     200 * time.Millisecond,
	"shadow":    150 * time.Millisecond,
}

// FlashPresets lists the flash presets in name order.
func FlashPresets() []string { return slices.Sorted(maps.Keys(flashPresets)) }

// FlashColor returns the #rrggbb colour of flash preset name: the tint kiln texspritetint's preset of that name bakes, so a baked variant and the runtime flash agree.
func FlashColor(name string) (string, bool) {
	if _, ok := flashPresets[name]; !ok {
		return "", false
	}
	return mediatexthatch.TexSpriteTintPresetColor(name)
}

// pack returns preset pack name's cues.
func pack(name string) []Cue {
	if name != PackAction {
		return nil
	}
	return []Cue{
		{Tag: "cue.hit", Particles: &Particles{Preset: scenevfx.EmitterPresetSparks, Scale: 0.5, Emit: "150ms"}, Sound: &Sound{Preset: "hit"}, Shake: &Shake{Preset: "light"}, Flash: &Flash{Preset: "hit-flash", Rate: 2, Coverage: 0.25}, Animation: "hurt"},
		{Tag: "cue.crit", Particles: &Particles{Preset: scenevfx.EmitterPresetMuzzleFlash, Emit: "100ms"}, Sound: &Sound{Preset: "explosion", Seed: 2}, Shake: &Shake{Preset: "medium"}, Flash: &Flash{Preset: "hit-flash", Duration: "120ms", Coverage: 0.25}, Animation: "hurt"},
		{Tag: "cue.heal", Particles: &Particles{Preset: scenevfx.EmitterPresetMagicAura, Scale: 0.6}, Sound: &Sound{Preset: "powerup"}, Flash: &Flash{Color: "#4cd936", Duration: "200ms", Coverage: 0.25}},
		{Tag: "cue.pickup", Particles: &Particles{Preset: scenevfx.EmitterPresetSparks, Scale: 0.3, Emit: "100ms", Seed: 3}, Sound: &Sound{Preset: "pickup"}},
		{Tag: "cue.death", Particles: &Particles{Preset: scenevfx.EmitterPresetSmoke, Scale: 0.6, Emit: "400ms"}, Sound: &Sound{Preset: "explosion"}, Shake: &Shake{Preset: "heavy"}, Animation: "death"},
		{Tag: "cue.levelup", Particles: &Particles{Preset: scenevfx.EmitterPresetPortalVortex, Scale: 0.5, Emit: "500ms"}, Sound: &Sound{Preset: "powerup", Seed: 3}, Shake: &Shake{Preset: "light"}, Flash: &Flash{Preset: "gold", Coverage: 0.25}, Animation: "celebrate"},
	}
}

// Expand returns f's cues: its preset pack's, each replaced by f's cue of the same tag, then f's other cues in order.
func (f *File) Expand() []Cue {
	base := pack(f.Preset)
	own := map[string]int{}
	for i, c := range f.Cues {
		own[c.Tag] = i
	}
	var out []Cue
	used := map[string]bool{}
	for _, c := range base {
		if i, ok := own[c.Tag]; ok {
			out = append(out, f.Cues[i])
			used[c.Tag] = true
			continue
		}
		out = append(out, c)
	}
	for _, c := range f.Cues {
		if !used[c.Tag] {
			out = append(out, c)
		}
	}
	return out
}
