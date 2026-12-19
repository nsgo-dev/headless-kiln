// Package acoustics prepares a level for game audio middleware for `kiln acoustics`: a simplified acoustic mesh whose materials carry three-band absorption, scattering and transmission, the rooms and doorways of the level's portal graph with each room's volume, surface, mean absorption and reverberation time, and the files Steam Audio, Wwise Spatial Audio, Godot, Unity and Unreal read them from.
package acoustics

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authorglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scatter/scenescatter"
)

// Bands are values for the low (below 800 Hz), mid (800 Hz to 8 kHz) and high (above 8 kHz) bands Steam Audio splits sound into.
type Bands [3]float64

// Preset is an acoustic material: the fraction of sound energy a surface absorbs and transmits in each band, and the fraction of what it reflects that it scatters.
type Preset struct {
	Name         string  `json:"name"`
	Absorption   Bands   `json:"absorption"`
	Scattering   float64 `json:"scattering"`
	Transmission Bands   `json:"transmission"`
}

// Generic is the preset of surfaces nothing identifies.
const Generic = "generic"

// Presets returns Steam Audio's built-in materials, Generic (its Default) first, with the values of its Unity plugin's material assets (unity/src/project/SteamAudioUnity/Assets/Plugins/SteamAudio/Resources/Materials in github.com/ValveSoftware/steam-audio).
func Presets() []Preset {
	p := func(name string, a0, a1, a2, t0, t1, t2 float64) Preset {
		return Preset{Name: name, Absorption: Bands{a0, a1, a2}, Scattering: 0.05, Transmission: Bands{t0, t1, t2}}
	}
	return []Preset{
		p(Generic, 0.10, 0.20, 0.30, 0.100, 0.050, 0.030),
		p("brick", 0.03, 0.04, 0.07, 0.015, 0.015, 0.015),
		p("concrete", 0.05, 0.07, 0.08, 0.015, 0.002, 0.001),
		p("ceramic", 0.01, 0.01, 0.02, 0.060, 0.044, 0.011),
		p("gravel", 0.60, 0.70, 0.80, 0.031, 0.012, 0.008),
		p("carpet", 0.24, 0.69, 0.73, 0.020, 0.005, 0.003),
		p("glass", 0.06, 0.03, 0.02, 0.060, 0.044, 0.011),
		p("plaster", 0.12, 0.06, 0.04, 0.056, 0.056, 0.004),
		p("wood", 0.11, 0.07, 0.06, 0.070, 0.014, 0.005),
		p("metal", 0.20, 0.07, 0.06, 0.200, 0.025, 0.010),
		p("rock", 0.13, 0.20, 0.24, 0.015, 0.002, 0.001),
	}
}

// surfacePresets maps `kiln surfacetype` surfaces to the nearest Steam Audio preset; a surface not listed is Generic. Steam Audio publishes no soil, snow or water values, so loose ground takes gravel, snow carpet and water and ice the hard, smooth ceramic.
var surfacePresets = map[string]string{
	"concrete": "concrete",
	"metal":    "metal",
	"wood":     "wood",
	"dirt":     "gravel",
	"grass":    "gravel",
	"sand":     "gravel",
	"gravel":   "gravel",
	"water":    "ceramic",
	"glass":    "glass",
	"fabric":   "carpet",
	"snow":     "carpet",
	"ice":      "ceramic",
	"stone":    "rock",
	"tile":     "ceramic",
}

// namePresets are the material name words that pick a preset no surface type covers.
var namePresets = map[string]string{
	"brick": "brick", "bricks": "brick", "brickwork": "brick",
	"plaster": "plaster", "drywall": "plaster", "stucco": "plaster", "gypsum": "plaster", "wallpaper": "plaster",
}

// MapRule assigns a preset to the materials whose names match a glob.
type MapRule struct {
	Glob   string `json:"glob"`
	Preset string `json:"preset"`
}

// ParseMap parses glob=preset pairs separated by commas, such as 'Wall*=plaster,Rug*=carpet'. Globs follow path.Match and ignore case; the first that matches a material wins.
func ParseMap(s string) ([]MapRule, error) {
	var out []MapRule
	for part := range strings.SplitSeq(s, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		glob, preset, ok := strings.Cut(part, "=")
		glob, preset = strings.TrimSpace(glob), strings.ToLower(strings.TrimSpace(preset))
		if !ok || glob == "" || preset == "" {
			return nil, fmt.Errorf("%q: want glob=preset", part)
		}
		if _, err := path.Match(strings.ToLower(glob), ""); err != nil {
			return nil, fmt.Errorf("%q: %w", glob, err)
		}
		if presetIndex(preset) < 0 {
			return nil, fmt.Errorf("%q: unknown preset %q (want %s)", part, preset, strings.Join(PresetNames(), ", "))
		}
		out = append(out, MapRule{Glob: glob, Preset: preset})
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no glob=preset pairs in %q", s)
	}
	return out, nil
}

// PresetNames lists the presets in table order.
func PresetNames() []string {
	var out []string
	for _, p := range Presets() {
		out = append(out, p.Name)
	}
	return out
}

func presetIndex(name string) int {
	return slices.IndexFunc(Presets(), func(p Preset) bool { return p.Name == name })
}

// Material reports the preset one material of the level takes and why.
type Material struct {
	Name    string `json:"name"`
	Surface string `json:"surface"`
	// From is where the preset came from: map (a -material-map glob), name (a word of the material's name such as brick or plaster), tag (the surface `kiln surfacetype` tagged it with) or surface (the surface its name implies).
	From   string `json:"from"`
	Preset string `json:"preset"`
	Rule   string `json:"rule,omitempty"`
}

// Resolve gives each material its preset: a rule's glob on the name first, then a name word for a preset no surface covers, then its surface, tagged or read from its name as `kiln surfacetype -auto` reads it.
func Resolve(mats []scenescatter.NavMaterial, rules []MapRule) []Material {
	out := make([]Material, len(mats))
	for i, m := range mats {
		r := Material{Name: m.Name, Surface: m.Surface, From: "tag"}
		if r.Surface == "" {
			r.Surface, r.From = authorglb.InferSurface(m.Name), "surface"
		}
		r.Preset = Generic
		if p, ok := surfacePresets[r.Surface]; ok {
			r.Preset = p
		}
		for _, w := range nameWords(m.Name) {
			if p, ok := namePresets[w]; ok {
				r.Preset, r.From = p, "name"
				break
			}
		}
		lower := strings.ToLower(m.Name)
		for _, rule := range rules {
			if ok, _ := path.Match(strings.ToLower(rule.Glob), lower); ok {
				r.Preset, r.From, r.Rule = rule.Preset, "map", rule.Glob
				break
			}
		}
		out[i] = r
	}
	return out
}

func nameWords(name string) []string {
	return strings.FieldsFunc(strings.ToLower(name), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	})
}
