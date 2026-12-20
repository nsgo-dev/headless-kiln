package cmdsf

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// cueStyle is how a preset's cue varies each play: the pitch and volume ranges NSGo Game samples per play, and how many plays of the cue may sound at once.
type cueStyle struct {
	pitch  [2]float32
	volume [2]float32
	voices int
}

// cueStyles are the cue settings by preset. Pitch is a playback-rate multiplier and volume a linear gain, both drawn uniformly from the range on every play, so a range of 0.92 to 1.08 is about 1.4 semitones and 0.8 to 1 about 2 dB.
//
// - hit is the footstep case: the same impact repeats many times a second, so it gets the widest pitch and volume spread (the 0.92 to 1.08 and 0.8 to 1 of NSGo Game's own step cue) and six voices so a flurry of hits overlaps.
// - explosion is noise, so a wide pitch spread reads as a different blast rather than a detuned one, and lower is bigger; three voices, since more long noise bursts at once only turn to mud.
// - laser is rapid fire: a moderate spread so a burst does not machine-gun one sample, and six voices for overlapping shots.
// - pickup and jump are tonal and recognized by their pitch, so they vary by only 3 to 4 percent; pickups come in bursts (four voices) while a jump plays once at a time (two).
// - powerup is a melodic rise heard rarely, so it barely varies and keeps two voices.
// - blip is a menu sound, where every click should sound the same, so it varies by 1 percent at full volume.
// - random and params files without a preset get the middle ground.
var cueStyles = map[string]cueStyle{
	"hit":       {pitch: [2]float32{0.92, 1.08}, volume: [2]float32{0.8, 1}, voices: 6},
	"explosion": {pitch: [2]float32{0.9, 1.1}, volume: [2]float32{0.8, 1}, voices: 3},
	"laser":     {pitch: [2]float32{0.95, 1.05}, volume: [2]float32{0.85, 1}, voices: 6},
	"pickup":    {pitch: [2]float32{0.97, 1.03}, volume: [2]float32{0.9, 1}, voices: 4},
	"jump":      {pitch: [2]float32{0.96, 1.04}, volume: [2]float32{0.9, 1}, voices: 2},
	"powerup":   {pitch: [2]float32{0.98, 1.02}, volume: [2]float32{0.95, 1}, voices: 2},
	"blip":      {pitch: [2]float32{0.99, 1.01}, volume: [2]float32{1, 1}, voices: 2},
	"random":    {pitch: [2]float32{0.95, 1.05}, volume: [2]float32{0.85, 1}, voices: 4},
}

type sfxCue struct {
	File    string     `json:"file"`
	Root    string     `json:"root"`
	Mode    string     `json:"mode"`
	Pitch   [2]float32 `json:"pitch"`
	Volume  [2]float32 `json:"volume"`
	Limit   int        `json:"limit"`
	Near    float32    `json:"near,omitempty"`
	Far     float32    `json:"far,omitempty"`
	Sources []string   `json:"sources"`
}

// cueSpatial is the -spatial flag: the near and far distances of the cue's 3D falloff, unset when empty.
type cueSpatial struct {
	set       bool
	near, far float32
}

func (c *cueSpatial) String() string {
	if c == nil || !c.set {
		return ""
	}
	return strconv.FormatFloat(float64(c.near), 'g', -1, 32) + "," + strconv.FormatFloat(float64(c.far), 'g', -1, 32)
}

func (c *cueSpatial) Set(s string) error {
	a, b, ok := strings.Cut(s, ",")
	near, err1 := strconv.ParseFloat(strings.TrimSpace(a), 32)
	far, err2 := strconv.ParseFloat(strings.TrimSpace(b), 32)
	if !ok || err1 != nil || err2 != nil || math.IsNaN(near) || math.IsNaN(far) || math.IsInf(far, 0) || near < 0 || far <= near {
		return fmt.Errorf("want near,far distances with 0 <= near < far, got %q", s)
	}
	c.set, c.near, c.far = true, float32(near), float32(far)
	return nil
}

// nsgoProjectRoot is the nearest directory at or above dir holding game.yaml, else dir itself, absolute. It is climesh.NSGoProjectRoot, repeated here because importing climesh would pull about 190 Kiln packages into this one, which needs 9.
func nsgoProjectRoot(dir string) (string, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	for d := abs; ; {
		if _, err := os.Stat(filepath.Join(d, project.FileName)); err == nil {
			return d, nil
		}
		up := filepath.Dir(d)
		if up == d {
			return abs, nil
		}
		d = up
	}
}

// writeSfxCue writes <name>.sound.yaml into outDir, an NSGo Game sound cue playing the wavs as equally weighted variants with preset's pitch, volume and voice settings, naming them from the NSGo project root.
func writeSfxCue(outDir, name, preset string, wavs []string, spatial cueSpatial) (*sfxCue, []string, error) {
	root, err := nsgoProjectRoot(outDir)
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	if _, err := os.Stat(filepath.Join(root, project.FileName)); err != nil {
		notes = append(notes, fmt.Sprintf("nsgo: no %s at or above %s, so %s.sound.yaml names its variants relative to %s, as if it were the project's root", project.FileName, outDir, name, outDir))
	}
	style, ok := cueStyles[preset]
	if !ok {
		style = cueStyles["random"]
	}
	// NSGo Game applies limit to each variant on its own, as every variant is its own sound.Effect (pkg/animclip/player.go:921 and pkg/sound/variants.go:650 in v0.7.0), so the cue's voices are shared out among the variants: ceil(voices / variants), at least 1 each (https://github.com/nsgo-dev/nsgo-game/issues/4243).
	limit := max(1, (style.voices+len(wavs)-1)/len(wavs))
	cue := &resource.Sound{
		Header: resource.Header{Type: resource.KindSound, Version: resource.CurrentVersion},
		Name:   name,
		Limit:  limit,
		Mode:   "randomNoRepeat",
		Pitch:  style.pitch,
		Volume: style.volume,
	}
	rep := &sfxCue{File: filepath.Join(outDir, name+".sound.yaml"), Root: root, Mode: cue.Mode, Pitch: cue.Pitch, Volume: cue.Volume, Limit: cue.Limit, Sources: []string{}}
	for _, w := range wavs {
		abs, err := filepath.Abs(w)
		if err != nil {
			return nil, nil, err
		}
		rel, err := filepath.Rel(root, abs)
		if err != nil {
			return nil, nil, err
		}
		src := filepath.ToSlash(rel)
		cue.Variants = append(cue.Variants, resource.SoundVariant{Source: src, Weight: 1})
		rep.Sources = append(rep.Sources, src)
	}
	if spatial.set {
		cue.Spatial = &resource.SoundSpatial{Near: spatial.near, Far: spatial.far, Rolloff: "inverse"}
		rep.Near, rep.Far = spatial.near, spatial.far
	}
	data, err := resource.Encode(cue)
	if err != nil {
		return nil, nil, clikit.Usagef("%s: %v", rep.File, err)
	}
	if err := mediaexr.WriteFile(rep.File, data); err != nil {
		return nil, nil, err
	}
	return rep, notes, nil
}
