package mediaaudioprep

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func TestSpriteOffsetsExactAndJSON(t *testing.T) {
	const rate = 44100
	gap := int(math.Round(0.25 * rate))
	var clips []SpriteClip
	for i, frames := range []int{12345, 4410, 30001} {
		buf := &audioconv.Buffer{SampleRate: rate, Channels: 2, Samples: make([]float64, 2*frames)}
		for j := range buf.Samples {
			buf.Samples[j] = float64((j*7+i*1000)%2000-1000) / pcm16Scale
		}
		if i == 1 {
			buf.Loop = &audioconv.Loop{Start: 0, End: frames}
		}
		if i == 2 {
			buf.Loop = &audioconv.Loop{Start: 100, End: 20000}
		}
		clips = append(clips, SpriteClip{Name: []string{"jump", "rain", "door"}[i], Buf: buf})
	}
	sprite, entries, err := BuildSprite(clips, gap)
	if err != nil {
		t.Fatal(err)
	}
	wantStart := []int{0, 12345 + gap, 12345 + gap + 4410 + gap}
	if sprite.Frames() != wantStart[2]+30001 {
		t.Fatalf("sprite has %d frames, want %d", sprite.Frames(), wantStart[2]+30001)
	}
	for i, e := range entries {
		if e.StartFrame != wantStart[i] || e.Frames != clips[i].Buf.Frames() {
			t.Errorf("%s at %d for %d frames, want %d for %d", e.Name, e.StartFrame, e.Frames, wantStart[i], clips[i].Buf.Frames())
		}
		for j, s := range clips[i].Buf.Samples {
			if sprite.Samples[2*e.StartFrame+j] != s {
				t.Fatalf("%s sample %d differs in the sprite", e.Name, j)
			}
		}
		if i > 0 {
			for f := wantStart[i] - gap; f < wantStart[i]; f++ {
				if sprite.Samples[2*f] != 0 || sprite.Samples[2*f+1] != 0 {
					t.Fatalf("gap frame %d before %s is not silent", f, e.Name)
				}
			}
		}
	}
	if sprite.Loop != nil {
		t.Error("the sprite carries a smpl loop")
	}

	howler, err := HowlerJSON("sfx.wav", rate, entries)
	if err != nil {
		t.Fatal(err)
	}
	var h struct {
		Src    []string         `json:"src"`
		Sprite map[string][]any `json:"sprite"`
	}
	if err := json.Unmarshal(howler, &h); err != nil {
		t.Fatal(err)
	}
	if len(h.Src) != 1 || h.Src[0] != "sfx.wav" || len(h.Sprite) != 3 {
		t.Fatalf("howler = %s", howler)
	}
	for i, e := range entries {
		v := h.Sprite[e.Name]
		offset, duration := v[0].(float64), v[1].(float64)
		if f := int(math.Round(offset * rate / 1000)); f != wantStart[i] {
			t.Errorf("howler %s offset %v ms is frame %d, want %d", e.Name, offset, f, wantStart[i])
		}
		if f := int(math.Round(duration * rate / 1000)); f != e.Frames {
			t.Errorf("howler %s duration %v ms is %d frames, want %d", e.Name, duration, f, e.Frames)
		}
		// Only rain loops over its whole span; door loops part of itself, which Howler cannot play.
		if loops := len(v) == 3 && v[2] == true; loops != (i == 1) {
			t.Errorf("howler %s = %v, loop flag wrong", e.Name, v)
		}
	}
	if strings.Index(string(howler), `"jump"`) > strings.Index(string(howler), `"rain"`) {
		t.Errorf("howler sprite map is not in clip order: %s", howler)
	}

	phaser, err := PhaserJSON("sfx.wav", rate, entries)
	if err != nil {
		t.Fatal(err)
	}
	var p struct {
		Resources []string `json:"resources"`
		Spritemap map[string]struct {
			Start, End float64
			Loop       bool
		} `json:"spritemap"`
	}
	if err := json.Unmarshal(phaser, &p); err != nil {
		t.Fatal(err)
	}
	for i, e := range entries {
		m := p.Spritemap[e.Name]
		if int(math.Round(m.Start*rate)) != wantStart[i] || int(math.Round(m.End*rate)) != wantStart[i]+e.Frames || m.Loop != (i == 1) {
			t.Errorf("phaser %s = %+v", e.Name, m)
		}
	}

	manifest, err := ManifestJSON("sfx.wav", sprite, gap, entries)
	if err != nil {
		t.Fatal(err)
	}
	var mf SpriteManifest
	if err := json.Unmarshal(manifest, &mf); err != nil {
		t.Fatal(err)
	}
	if mf.SampleRate != rate || mf.Frames != sprite.Frames() || mf.GapFrames != gap || len(mf.Clips) != 3 {
		t.Fatalf("manifest = %s", manifest)
	}
	door := mf.Clips[2]
	if door.StartFrame != wantStart[2] || !door.Loop || door.LoopStartFrame == nil || *door.LoopStartFrame != 100 || *door.LoopEndFrame != 20000 {
		t.Errorf("manifest door = %+v", door)
	}
	if mf.Clips[0].Loop || mf.Clips[0].LoopStartFrame != nil {
		t.Errorf("manifest jump loops: %+v", mf.Clips[0])
	}

	clips[1].Buf = &audioconv.Buffer{SampleRate: 22050, Channels: 2, Samples: make([]float64, 20)}
	if _, _, err := BuildSprite(clips, gap); err == nil {
		t.Error("clips at two rates made a sprite")
	}
	clips[1] = SpriteClip{Name: "jump", Buf: clips[0].Buf}
	if _, _, err := BuildSprite(clips, gap); err == nil {
		t.Error("two clips named jump made a sprite")
	}
}
