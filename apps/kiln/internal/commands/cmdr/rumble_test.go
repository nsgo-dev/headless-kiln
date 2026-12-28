package cmdr

import (
	"bytes"
	"encoding/json"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func runRumble(t *testing.T, args ...string) rumbleResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"rumble"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("rumble %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc rumbleResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

// writeSfx renders kiln sfx presets into dir as kiln sfx does, each WAV with its params file, and returns the rendered buffers.
func writeSfx(t *testing.T, dir string, presets ...string) map[string]*audioconv.Buffer {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	out := map[string]*audioconv.Buffer{}
	for _, name := range presets {
		p, ok := mediasfx.LookupPreset(name)
		if !ok {
			t.Fatalf("no preset %s", name)
		}
		s := mediasfx.Sound{Version: mediasfx.SoundVersion, Preset: p.Name, SampleRate: mediasfx.SynthRate, Bits: 16, Params: mediasfx.Generate(p, 1)}
		r, err := mediasfx.Render(s)
		if err != nil {
			t.Fatal(err)
		}
		var wav bytes.Buffer
		if err := mediasfx.EncodeWAV(&wav, r.Buf, 16); err != nil {
			t.Fatal(err)
		}
		params, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".wav"), wav.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name+".json"), params, 0o644); err != nil {
			t.Fatal(err)
		}
		out[name] = r.Buf
	}
	return out
}

func stepsMs(t *testing.T, path string) int {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := input.ParseRumblePattern(data)
	if err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	n := 0
	for _, s := range steps {
		n += int(s.Duration / time.Millisecond)
	}
	return n
}

func TestRumbleEndToEnd(t *testing.T) {
	dir := t.TempDir()
	sfx := filepath.Join(dir, "sfx")
	writeSfx(t, sfx, "explosion", "hit", "laser")

	// A directory of kiln sfx output: one NSGo pattern per WAV, a preview each and a Go file.
	out := filepath.Join(dir, "out")
	goFile := filepath.Join(dir, "gen", "rumble.go")
	doc := runRumble(t, sfx, "-o", out, "-preview", filepath.Join(dir, "plots", "p.png"), "-go", goFile, "-go-package", "fx")
	if doc.Format != "nsgo" || len(doc.Clips) != 3 || doc.Go != goFile {
		t.Fatalf("doc %+v", doc)
	}
	for i, want := range []string{"explosion", "hit", "laser"} {
		c := doc.Clips[i]
		if c.Name != want || c.Output != filepath.Join(out, want+".rumble.yaml") || c.Steps == 0 || c.DurationMs <= 0 {
			t.Fatalf("clip %d: %+v", i, c)
		}
		if got := stepsMs(t, c.Output); got != c.DurationMs {
			t.Errorf("%s: steps sum to %d ms, clip is %d ms", c.Name, got, c.DurationMs)
		}
		f, err := os.Open(c.Preview)
		if err != nil {
			t.Fatal(err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil || c.Preview != filepath.Join(dir, "plots", "p-"+want+".png") || img.Bounds().Dx() != 1200 {
			t.Fatalf("%s preview %s: %v", want, c.Preview, err)
		}
	}
	if doc.Clips[0].Transients == 0 || doc.Clips[0].PeakLow == 0 {
		t.Errorf("explosion: %+v", doc.Clips[0])
	}
	src, err := os.ReadFile(goFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"package fx", "var ExplosionRumble = []input.RumbleStep{", "var HitRumble", "var LaserRumble", `"github.com/nsgo-dev/nsgo-game/pkg/input"`} {
		if !strings.Contains(string(src), want) {
			t.Errorf("go file lacks %q:\n%s", want, src)
		}
	}

	// The same run again writes the same bytes.
	again := filepath.Join(dir, "again")
	runRumble(t, sfx, "-o", again, "-preview", filepath.Join(dir, "plots2", "p.png"), "-go", filepath.Join(dir, "gen2", "rumble.go"), "-go-package", "fx")
	for _, n := range []string{"explosion", "hit", "laser"} {
		if !bytes.Equal(read(t, filepath.Join(out, n+".rumble.yaml")), read(t, filepath.Join(again, n+".rumble.yaml"))) {
			t.Errorf("%s pattern differs between runs", n)
		}
		if !bytes.Equal(read(t, filepath.Join(dir, "plots", "p-"+n+".png")), read(t, filepath.Join(dir, "plots2", "p-"+n+".png"))) {
			t.Errorf("%s preview differs between runs", n)
		}
	}
	if !bytes.Equal(src, read(t, filepath.Join(dir, "gen2", "rumble.go"))) {
		t.Error("go file differs between runs")
	}

	// A params file renders as kiln sfx renders it, so it rumbles as its WAV does.
	ahap := runRumble(t, filepath.Join(sfx, "hit.json"), "-o", filepath.Join(dir, "ahap"), "-format", "ahap", "-preview", filepath.Join(dir, "hit.png"))
	if c := ahap.Clips[0]; c.Name != "hit" || c.Output != filepath.Join(dir, "ahap", "hit.ahap") || c.Preview != filepath.Join(dir, "hit.png") {
		t.Fatalf("ahap clip %+v", c)
	}
	var a struct {
		Version float64
		Pattern []json.RawMessage
	}
	if err := json.Unmarshal(read(t, ahap.Clips[0].Output), &a); err != nil || a.Version != 1 || len(a.Pattern) == 0 {
		t.Fatalf("ahap: %v %+v", err, a)
	}
	unity := runRumble(t, filepath.Join(sfx, "laser.wav"), "-o", filepath.Join(dir, "unity"), "-format", "unity", "-max-ms", "100")
	c := unity.Clips[0]
	if c.Output != filepath.Join(dir, "unity", "laser.haptic") || !c.Truncated || c.DurationMs != 100 || len(c.Notes) == 0 {
		t.Fatalf("unity clip %+v", c)
	}
	var h struct {
		Version struct{ Major int }
		Signals struct {
			Continuous struct {
				Envelopes struct{ Amplitude []json.RawMessage }
			}
		}
	}
	if err := json.Unmarshal(read(t, c.Output), &h); err != nil || h.Version.Major != 1 || len(h.Signals.Continuous.Envelopes.Amplitude) == 0 {
		t.Fatalf("haptic: %v %+v", err, h)
	}
}

func TestRumbleSplitsSprites(t *testing.T) {
	dir := t.TempDir()
	bufs := writeSfx(t, filepath.Join(dir, "src"), "explosion", "hit")
	clips := []mediaaudioprep.SpriteClip{{Name: "boom", Buf: bufs["explosion"]}, {Name: "ouch", Buf: bufs["hit"]}}
	gap := 4410
	sprite, entries, err := mediaaudioprep.BuildSprite(clips, gap)
	if err != nil {
		t.Fatal(err)
	}
	web := filepath.Join(dir, "web")
	if err := os.MkdirAll(web, 0o755); err != nil {
		t.Fatal(err)
	}
	files, err := mediaaudioprep.WriteSprite(filepath.Join(web, "sfx.wav"), sprite, gap, entries, func(path string, b *audioconv.Buffer) error {
		return mediaexr.WriteFileAtomic(path, func(w io.Writer) error { return mediasfx.EncodeWAV(w, b, 16) })
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, arg := range []string{files.Manifest, web} {
		doc := runRumble(t, arg, "-o", filepath.Join(dir, "out", strings.TrimSuffix(filepath.Base(arg), ".json")))
		if len(doc.Clips) != 2 || doc.Clips[0].Name != "boom" || doc.Clips[1].Name != "ouch" || doc.Clips[0].Input != files.Manifest+"#boom" {
			t.Fatalf("%s: clips %+v", arg, doc.Clips)
		}
		for i, e := range entries {
			if want := msOf(e.Frames, sprite.SampleRate); doc.Clips[i].DurationMs != want {
				t.Errorf("%s: clip %s lasts %d ms, want %d", arg, e.Name, doc.Clips[i].DurationMs, want)
			}
		}
	}
}

func msOf(frames, rate int) int { return (frames*1000 + rate/2) / rate }

func TestRumbleSilenceAndUsage(t *testing.T) {
	dir := t.TempDir()
	silent := filepath.Join(dir, "quiet.wav")
	if err := audioconv.WriteWAVFile(silent, &audioconv.Buffer{SampleRate: 44100, Channels: 1, Samples: make([]float64, 4410)}); err != nil {
		t.Fatal(err)
	}
	doc := runRumble(t, silent, "-o", dir)
	// NSGo Game patterns need a step, so silence is one pause as long as the sound.
	if c := doc.Clips[0]; c.Steps != 0 || len(c.Notes) == 0 || stepsMs(t, c.Output) != c.DurationMs {
		t.Fatalf("silent clip %+v", c)
	}
	other := filepath.Join(dir, "b")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := audioconv.WriteWAVFile(filepath.Join(other, "quiet.wav"), &audioconv.Buffer{SampleRate: 44100, Channels: 1, Samples: make([]float64, 441)}); err != nil {
		t.Fatal(err)
	}
	// A usage error leaves nothing in the default output directory.
	t.Chdir(t.TempDir())
	for _, args := range [][]string{
		{},
		{silent, "-format", "rumble"},
		{silent, "-preview", "p.gif"},
		{silent, "-go", "x.txt"},
		{silent, "-step-ms", "0"},
		{silent, "-gain", "0"},
		{silent, "-threshold", "1"},
		{silent, "-go", filepath.Join(dir, "x.go"), "-go-package", "not-a-name"},
		{silent, other},
		{filepath.Join(dir, "notes.txt")},
	} {
		var out, errBuf bytes.Buffer
		if err := os.WriteFile(filepath.Join(dir, "notes.txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if code := Run(append([]string{"rumble"}, args...), bytes.NewReader(nil), &out, &errBuf); code != ExitUsage {
			t.Errorf("rumble %v exited %d, want usage: %s", args, code, errBuf.String())
		}
		if left, err := os.ReadDir("."); err != nil || len(left) > 0 {
			t.Fatalf("rumble %v left %v, %v", args, left, err)
		}
	}
}
