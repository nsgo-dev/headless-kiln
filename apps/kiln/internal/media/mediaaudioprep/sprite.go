package mediaaudioprep

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// SpriteClip is one clip of an audio sprite.
type SpriteClip struct {
	Name string
	Buf  *audioconv.Buffer
}

// SpriteEntry is where a clip sits in an audio sprite, in frames of the sprite.
type SpriteEntry struct {
	Name       string
	StartFrame int
	Frames     int
	// Loop is the clip's loop, relative to its StartFrame, or nil when it plays once.
	Loop *audioconv.Loop
}

// BuildSprite concatenates clips, which must share a rate and channel count, into one buffer with gap frames of digital silence between them, and returns each clip's place. The sprite carries no smpl loop, since a WAV holds one loop and each clip has its own.
func BuildSprite(clips []SpriteClip, gap int) (*audioconv.Buffer, []SpriteEntry, error) {
	if len(clips) == 0 {
		return nil, nil, fmt.Errorf("sprite: no clips")
	}
	rate, ch := clips[0].Buf.SampleRate, clips[0].Buf.Channels
	seen := map[string]bool{}
	total := 0
	for i, c := range clips {
		if c.Buf.SampleRate != rate || c.Buf.Channels != ch {
			return nil, nil, fmt.Errorf("sprite: %s is %d Hz with %d channel(s) but %s is %d Hz with %d; pass -rate and -mono so every clip matches", c.Name, c.Buf.SampleRate, c.Buf.Channels, clips[0].Name, rate, ch)
		}
		if seen[c.Name] {
			return nil, nil, fmt.Errorf("sprite: two clips are named %q", c.Name)
		}
		seen[c.Name] = true
		if i > 0 {
			total += gap
		}
		total += c.Buf.Frames()
	}
	out := &audioconv.Buffer{SampleRate: rate, Channels: ch, Samples: make([]float64, total*ch)}
	entries := make([]SpriteEntry, len(clips))
	at := 0
	for i, c := range clips {
		if i > 0 {
			at += gap
		}
		copy(out.Samples[at*ch:], c.Buf.Samples)
		e := SpriteEntry{Name: c.Name, StartFrame: at, Frames: c.Buf.Frames()}
		if c.Buf.Loop != nil {
			l := *c.Buf.Loop
			e.Loop = &l
		}
		entries[i] = e
		at += c.Buf.Frames()
	}
	return out, entries, nil
}

// orderedObject is a JSON object that keeps its keys in insertion order, so sprite maps list clips in sprite order.
type orderedObject struct {
	keys   []string
	values []any
}

func (o *orderedObject) set(k string, v any) {
	o.keys = append(o.keys, k)
	o.values = append(o.values, v)
}

func (o orderedObject) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range o.keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, err := json.Marshal(k)
		if err != nil {
			return nil, err
		}
		vb, err := json.Marshal(o.values[i])
		if err != nil {
			return nil, err
		}
		b.Write(kb)
		b.WriteByte(':')
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

func marshalIndent(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// WholeLoop reports whether a sprite entry loops over all of its frames, the only loop Howler.js and Phaser play; a loop over part of a clip, kept from an input's smpl chunk, is only in the manifest.
func (e SpriteEntry) WholeLoop() bool {
	return e.Loop != nil && e.Loop.Start == 0 && e.Loop.End == e.Frames
}

// HowlerJSON returns the Howler.js options for the sprite at src: {"src": [src], "sprite": {name: [offset ms, duration ms, loop]}}, ready for new Howl(...). Howler loops a sprite entry over its whole span, which is the loop Prepare makes.
func HowlerJSON(src string, rate int, entries []SpriteEntry) ([]byte, error) {
	var sprite orderedObject
	for _, e := range entries {
		v := []any{ms(e.StartFrame, rate), ms(e.Frames, rate)}
		if e.WholeLoop() {
			v = append(v, true)
		}
		sprite.set(e.Name, v)
	}
	return marshalIndent(struct {
		Src    []string      `json:"src"`
		Sprite orderedObject `json:"sprite"`
	}{[]string{src}, sprite})
}

// PhaserJSON returns the Phaser 3 audio sprite JSON for the sprite at src, which this.load.audioSprite reads: {"resources": [src], "spritemap": {name: {start, end, loop}}} in seconds.
func PhaserJSON(src string, rate int, entries []SpriteEntry) ([]byte, error) {
	type marker struct {
		Start float64 `json:"start"`
		End   float64 `json:"end"`
		Loop  bool    `json:"loop"`
	}
	var spritemap orderedObject
	for _, e := range entries {
		spritemap.set(e.Name, marker{Start: seconds(e.StartFrame, rate), End: seconds(e.StartFrame+e.Frames, rate), Loop: e.WholeLoop()})
	}
	return marshalIndent(struct {
		Resources []string      `json:"resources"`
		Spritemap orderedObject `json:"spritemap"`
	}{[]string{src}, spritemap})
}

// SpriteManifest is Kiln's own sprite description: exact frame offsets alongside seconds, and each clip's loop points for engines that loop part of a clip.
type SpriteManifest struct {
	Version    int                   `json:"version"`
	File       string                `json:"file"`
	SampleRate int                   `json:"sampleRate"`
	Channels   int                   `json:"channels"`
	Frames     int                   `json:"frames"`
	Seconds    float64               `json:"seconds"`
	GapFrames  int                   `json:"gapFrames"`
	Clips      []SpriteManifestEntry `json:"clips"`
}

// SpriteManifestEntry is one clip of a SpriteManifest.
type SpriteManifestEntry struct {
	Name       string  `json:"name"`
	StartFrame int     `json:"startFrame"`
	Frames     int     `json:"frames"`
	Start      float64 `json:"start"`
	Duration   float64 `json:"duration"`
	Loop       bool    `json:"loop"`
	// LoopStartFrame and LoopEndFrame (exclusive) are relative to StartFrame.
	LoopStartFrame *int `json:"loopStartFrame,omitempty"`
	LoopEndFrame   *int `json:"loopEndFrame,omitempty"`
}

// ManifestJSON returns the SpriteManifest of the sprite at file.
func ManifestJSON(file string, sprite *audioconv.Buffer, gap int, entries []SpriteEntry) ([]byte, error) {
	rate := sprite.SampleRate
	m := SpriteManifest{Version: 1, File: file, SampleRate: rate, Channels: sprite.Channels, Frames: sprite.Frames(), Seconds: seconds(sprite.Frames(), rate), GapFrames: gap, Clips: []SpriteManifestEntry{}}
	for _, e := range entries {
		me := SpriteManifestEntry{Name: e.Name, StartFrame: e.StartFrame, Frames: e.Frames, Start: seconds(e.StartFrame, rate), Duration: seconds(e.Frames, rate), Loop: e.Loop != nil}
		if e.Loop != nil {
			s, en := e.Loop.Start, e.Loop.End
			me.LoopStartFrame, me.LoopEndFrame = &s, &en
		}
		m.Clips = append(m.Clips, me)
	}
	return marshalIndent(m)
}

func seconds(frames, rate int) float64 { return float64(frames) / float64(rate) }

func ms(frames, rate int) float64 { return 1000 * float64(frames) / float64(rate) }

// SpriteFiles are the paths WriteSprite wrote.
type SpriteFiles struct {
	File, Manifest, Howler, Phaser string
}

// WriteSprite writes the sprite buf, built by BuildSprite with gap frames between entries, to file with writeWAV, and beside it <base>.json (ManifestJSON), <base>.howler.json (HowlerJSON) and <base>.phaser.json (PhaserJSON), where <base> is file without its extension. Each JSON file is written to a temporary file and renamed into place.
func WriteSprite(file string, buf *audioconv.Buffer, gap int, entries []SpriteEntry, writeWAV func(path string, buf *audioconv.Buffer) error) (SpriteFiles, error) {
	base := strings.TrimSuffix(file, filepath.Ext(file))
	out := SpriteFiles{File: file, Manifest: base + ".json", Howler: base + ".howler.json", Phaser: base + ".phaser.json"}
	if err := writeWAV(file, buf); err != nil {
		return out, err
	}
	src := filepath.Base(file)
	manifest, err := ManifestJSON(src, buf, gap, entries)
	if err != nil {
		return out, err
	}
	howler, err := HowlerJSON(src, buf.SampleRate, entries)
	if err != nil {
		return out, err
	}
	phaser, err := PhaserJSON(src, buf.SampleRate, entries)
	if err != nil {
		return out, err
	}
	for _, f := range []struct {
		path string
		data []byte
	}{{out.Manifest, manifest}, {out.Howler, howler}, {out.Phaser, phaser}} {
		if err := mediaexr.WriteFile(f.path, f.data); err != nil {
			return out, err
		}
	}
	return out, nil
}
