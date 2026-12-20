package cmdsf

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

func parseCue(t *testing.T, path string) *resource.Sound {
	t.Helper()
	cue, err := resource.ParseAs[*resource.Sound](read(t, path))
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return cue
}

// cuePicks builds the cue NSGo Game's animclip.Player builds from a sound resource (pkg/animclip/player.go:850-881 in v0.7.0), with the variants' PCM as clips so it renders headless, and plays it n times; NSGo Game exports no loader for it (https://github.com/nsgo-dev/nsgo-game/issues/4243).
func cuePicks(t *testing.T, root string, res *resource.Sound, seed uint64, n int) ([]sound.CuePick, []sound.PCM) {
	t.Helper()
	opts := sound.CueOptions{
		PitchMin:    float64(res.Pitch[0]),
		PitchMax:    float64(res.Pitch[1]),
		VolumeMin:   float64(res.Volume[0]),
		VolumeMax:   float64(res.Volume[1]),
		AllowRepeat: res.Mode == "random",
	}
	for _, v := range res.Variants {
		pcm, err := sound.DecodePCM(read(t, filepath.Join(root, filepath.FromSlash(v.Source))))
		if err != nil {
			t.Fatalf("%s: %v", v.Source, err)
		}
		opts.Clips = append(opts.Clips, sound.Clip{Name: v.Source, PCM: pcm})
		opts.Weights = append(opts.Weights, float64(v.Weight))
	}
	cue := sound.NewCue(seed, opts)
	var picks []sound.CuePick
	var out []sound.PCM
	for range n {
		p, pcm := cue.PlayPCM()
		picks = append(picks, p)
		out = append(out, pcm)
	}
	return picks, out
}

func TestSfxCue(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "game.yaml"), []byte("name: cue test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(proj, "audio", "sfx")
	doc := runSfx(t, "hurt", "-o", out, "-seed", "3", "-variants", "4", "-spatial", "1,25")
	file := filepath.Join(out, "hurt.sound.yaml")
	if doc.Cue == nil || doc.Cue.File != file || len(doc.Notes) != 0 {
		t.Fatalf("cue = %+v, notes %v", doc.Cue, doc.Notes)
	}
	cue := parseCue(t, file)
	if len(cue.Variants) != 4 || cue.Name != "hurt" || cue.Mode != "randomNoRepeat" {
		t.Fatalf("cue = %+v", cue)
	}
	for i, v := range cue.Variants {
		if want := "audio/sfx/" + doc.Files[i].Name + ".wav"; v.Source != want || v.Weight != 1 {
			t.Errorf("variant %d = %+v, want %s weight 1", i, v, want)
		}
		if !bytes.Equal(read(t, filepath.Join(proj, filepath.FromSlash(v.Source))), read(t, doc.Files[i].WAV)) {
			t.Errorf("variant %d does not resolve to %s", i, doc.Files[i].WAV)
		}
	}
	// hit: 6 voices shared by 4 variants is 2 each.
	if cue.Pitch != [2]float32{0.92, 1.08} || cue.Volume != [2]float32{0.8, 1} || cue.Limit != 2 {
		t.Errorf("pitch %v, volume %v, limit %d", cue.Pitch, cue.Volume, cue.Limit)
	}
	if s := cue.Spatial; s == nil || s.Near != 1 || s.Far != 25 || s.Rolloff != "inverse" {
		t.Errorf("spatial = %+v", cue.Spatial)
	}
	// The file is NSGo Game's canonical encoding of what it parses to.
	if again, err := resource.Encode(cue); err != nil || !bytes.Equal(again, read(t, file)) {
		t.Errorf("re-encoding the cue gives %s, %v", again, err)
	}

	// Playing the cue headless picks varied variants, never one twice running, at jittered pitch and volume, the same way for the same seed.
	picks, pcms := cuePicks(t, proj, cue, 42, 12)
	seen := map[int]bool{}
	for i, p := range picks {
		seen[p.Index] = true
		if i > 0 && p.Index == picks[i-1].Index {
			t.Errorf("play %d repeats variant %d", i, p.Index)
		}
		if p.Pitch < 0.92 || p.Pitch > 1.08 || p.Volume < 0.8 || p.Volume > 1 {
			t.Errorf("play %d: pitch %v, volume %v", i, p.Pitch, p.Volume)
		}
		want := float64(doc.Files[p.Index].Frames) / p.Pitch
		if got := float64(pcms[i].Frames()); math.Abs(got-want) > 1 {
			t.Errorf("play %d: %v frames, want %v at pitch %v", i, got, want, p.Pitch)
		}
	}
	if len(seen) < 3 || picks[0].Pitch == picks[1].Pitch {
		t.Errorf("plays picked variants %v, pitches %v and %v", seen, picks[0].Pitch, picks[1].Pitch)
	}
	same, _ := cuePicks(t, proj, cue, 42, 12)
	for i := range same {
		if same[i].Index != picks[i].Index || same[i].Pitch != picks[i].Pitch || same[i].Volume != picks[i].Volume {
			t.Fatalf("seed 42 play %d differs: %+v vs %+v", i, same[i], picks[i])
		}
	}

	// Rerunning writes the same bytes.
	before := read(t, file)
	runSfx(t, "hurt", "-o", out, "-seed", "3", "-variants", "4", "-spatial", "1,25")
	if !bytes.Equal(read(t, file), before) {
		t.Error("the cue changes between runs")
	}

	// Without game.yaml the variants are named from -o, and the run says so; a blip keeps 1 voice per variant at full volume.
	bare := filepath.Join(t.TempDir(), "ui")
	doc = runSfx(t, "select", "-o", bare, "-variants", "3", "-name", "click")
	if doc.Cue == nil || len(doc.Notes) != 1 {
		t.Fatalf("cue = %+v, notes %v", doc.Cue, doc.Notes)
	}
	cue = parseCue(t, filepath.Join(bare, "click.sound.yaml"))
	if cue.Variants[0].Source != "click-1.wav" || cue.Limit != 1 || cue.Volume != [2]float32{1, 1} || cue.Pitch != [2]float32{0.99, 1.01} || cue.Spatial != nil {
		t.Errorf("cue = %+v", cue)
	}

	// A params file keeps its preset's style; one sound, or -cue=false, writes no cue.
	params := filepath.Join(t.TempDir(), "boom")
	doc = runSfx(t, "explosion", "-o", params)
	if doc.Cue != nil {
		t.Errorf("one sound wrote a cue: %+v", doc.Cue)
	}
	doc = runSfx(t, doc.Files[0].Params, "-o", params, "-variants", "2")
	if cue := parseCue(t, doc.Cue.File); cue.Pitch != [2]float32{0.9, 1.1} || cue.Limit != 2 {
		t.Errorf("explosion params cue = %+v", cue)
	}
	off := filepath.Join(t.TempDir(), "off")
	if doc = runSfx(t, "laser", "-o", off, "-variants", "2", "-cue=false"); doc.Cue != nil {
		t.Errorf("-cue=false wrote %+v", doc.Cue)
	}
	if _, err := os.Stat(filepath.Join(off, "laser.sound.yaml")); !os.IsNotExist(err) {
		t.Errorf("-cue=false: %v", err)
	}
}
