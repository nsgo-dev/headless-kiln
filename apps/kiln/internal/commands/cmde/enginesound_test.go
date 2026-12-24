package cmde

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaengine"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func runEnginesound(t *testing.T, args ...string) enginesoundResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := Run(append([]string{"enginesound"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("enginesound %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc enginesoundResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func readDir(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = data
	}
	return out
}

func TestEnginesoundEndToEnd(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "v8")
	doc := runEnginesound(t, "-preset", "v8", "-steps", "3", "-load", "both", "-loop-ms", "1000", "-seed", "4", "-o", dir)
	if doc.Command != "enginesound" || doc.Engine.Preset != "v8" || doc.Engine.Cylinders != 8 || doc.SampleRate != 44100 {
		t.Fatalf("report %+v", doc)
	}
	if len(doc.Loops) != 6 || len(doc.Crossfades) != 4 {
		t.Fatalf("%d loops, %d crossfades, want 6 and 4", len(doc.Loops), len(doc.Crossfades))
	}
	if doc.Manifest != filepath.Join(dir, "v8.engine.yaml") {
		t.Errorf("manifest %s", doc.Manifest)
	}
	data, err := os.ReadFile(doc.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	m, err := mediaengine.DecodeManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Loops) != len(doc.Loops) || m.Loops[5].File != doc.Loops[5].File || m.Engine.Seed != 4 {
		t.Errorf("manifest %+v disagrees with the report %+v", m, doc)
	}
	for _, l := range m.Loops {
		buf, err := audioconv.ReadWAVFile(filepath.Join(dir, l.File))
		if err != nil {
			t.Fatalf("%s: %v", l.File, err)
		}
		if buf.Frames() != l.Frames || buf.Channels != 1 || buf.SampleRate != 44100 || buf.Loop == nil || buf.Loop.End != l.Frames {
			t.Errorf("%s: %d frames, %d channels, %d Hz, loop %+v; manifest says %d frames", l.File, buf.Frames(), buf.Channels, buf.SampleRate, buf.Loop, l.Frames)
		}
		if want := l.RPM / 60 * 8 / 2; l.FiringHz-want > 1e-3 || want-l.FiringHz > 1e-3 {
			t.Errorf("%s: %v Hz at %v rpm, want %v", l.File, l.FiringHz, l.RPM, want)
		}
	}
	for _, want := range []string{"v8-on-00650.wav", "v8-on-02102.wav", "v8-on-06800.wav", "v8-off-00650.wav", "v8.engine.yaml", "v8.soundblend.yaml"} {
		if _, err := os.Stat(filepath.Join(dir, want)); err != nil {
			t.Error(err)
		}
	}

	// The same flags and seed write the same bytes; another seed changes the loops but not their lengths.
	again := filepath.Join(t.TempDir(), "again")
	runEnginesound(t, "-preset", "v8", "-steps", "3", "-load", "both", "-loop-ms", "1000", "-seed", "4", "-o", again)
	first, second := readDir(t, dir), readDir(t, again)
	if len(first) != 8 || len(second) != 8 {
		t.Fatalf("%d and %d files, want 8", len(first), len(second))
	}
	for name, data := range first {
		if !bytes.Equal(data, second[name]) {
			t.Errorf("%s differs between two runs", name)
		}
	}
	other := filepath.Join(t.TempDir(), "other")
	runEnginesound(t, "-preset", "v8", "-steps", "3", "-load", "both", "-loop-ms", "1000", "-seed", "5", "-o", other)
	if bytes.Equal(first["v8-on-00650.wav"], readDir(t, other)["v8-on-00650.wav"]) {
		t.Error("seed 5 wrote the same idle loop as seed 4")
	}
}

// TestEnginesoundSoundBlend checks that the sound blend beside the manifest is the one NSGo Game makes of it, its layers named from the project root: the off-load set, then the on-load set, each loop at its rpm.
func TestEnginesoundSoundBlend(t *testing.T) {
	proj := t.TempDir()
	if err := os.WriteFile(filepath.Join(proj, "game.yaml"), []byte("name: engine test\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(proj, "audio", "car")
	doc := runEnginesound(t, "-preset", "v8", "-steps", "3", "-load", "both", "-loop-ms", "1000", "-o", dir)
	if doc.SoundBlend != filepath.Join(dir, "v8.soundblend.yaml") || strings.Contains(strings.Join(doc.Notes, "\n"), "soundblend") {
		t.Fatalf("sound blend %q, notes %v", doc.SoundBlend, doc.Notes)
	}
	data, err := os.ReadFile(doc.SoundBlend)
	if err != nil {
		t.Fatal(err)
	}
	b, err := resource.ParseAs[*resource.SoundBlend](data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !b.Pitch || len(b.Sets) != 2 || len(b.Sets[0].Layers) != 3 || len(b.Sets[1].Layers) != 3 {
		t.Fatalf("blend %+v", b)
	}
	for si, load := range []string{"off", "on"} {
		var loops []mediaengine.ManifestLoop
		for _, l := range doc.Loops {
			if l.Load == load {
				loops = append(loops, l)
			}
		}
		for li, l := range b.Sets[si].Layers {
			if want := "audio/car/" + loops[li].File; l.Source != want || l.Value != float32(loops[li].RPM) {
				t.Errorf("set %d layer %d = %+v, want %s at %v rpm", si, li, l, want, loops[li].RPM)
			}
			if _, err := os.Stat(filepath.Join(proj, filepath.FromSlash(l.Source))); err != nil {
				t.Error(err)
			}
		}
	}
}

func TestEnginesoundOverridesAndText(t *testing.T) {
	dir := t.TempDir()
	var out, errBuf bytes.Buffer
	code := Run([]string{"enginesound", "-preset", "motorbike", "-cylinders", "1", "-idle-rpm", "1500", "-max-rpm", "9000", "-steps", "2", "-load", "off", "-name", "single", "-rate", "22050", "-o", dir}, bytes.NewReader(nil), &out, &errBuf)
	if code != ExitOK {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	text := out.String()
	for _, want := range []string{"single-off-01500.wav: off load, ", "single-off-09000.wav: off load, ", "manifest: 2 loops, 1 crossfades -> " + filepath.Join(dir, "single.engine.yaml"), "note: single-off-01500.wav plays at rates"} {
		if !strings.Contains(text, want) {
			t.Errorf("output lacks %q:\n%s", want, text)
		}
	}
	data, err := os.ReadFile(filepath.Join(dir, "single.engine.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	m, err := mediaengine.DecodeManifest(data)
	if err != nil {
		t.Fatal(err)
	}
	if m.Engine.Cylinders != 1 || m.Engine.IdleRPM != 1500 || m.Engine.MaxRPM != 9000 || m.SampleRate != 22050 || m.Loops[0].Load != "off" {
		t.Errorf("manifest %+v", m)
	}
	// One four-stroke cylinder fires every other revolution.
	if l := m.Loops[0]; l.Firings != l.Cycles || l.FiringHz < 12.4 || l.FiringHz > 12.6 {
		t.Errorf("one cylinder at 1500 rpm: %+v", l)
	}
}

func TestEnginesoundErrors(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"-preset", "jet"}, "-preset must be one of inline4, v8, motorbike, electric, prop-plane"},
		{[]string{"engine.yaml"}, "takes no arguments"},
		{[]string{"-load", "half"}, "-load must be on, off or both"},
		{[]string{"-steps", "0"}, "-steps must lie in 1..64"},
		{[]string{"-idle-rpm", "5000", "-max-rpm", "4000"}, "-max-rpm 4000 must be above idle-rpm 5000"},
		{[]string{"-cylinders", "40"}, "-cylinders must lie in 1..16"},
		{[]string{"-loop-ms", "10"}, "-loop-ms must lie in 250..10000"},
		{[]string{"-crossfade", "1.5"}, "-crossfade must lie in 0..1"},
		{[]string{"-name", "../up"}, "-name must be a plain file name"},
	} {
		dir := t.TempDir()
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"enginesound", "-json", "-o", dir}, tc.args...), bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", tc.args, code, ExitUsage)
		}
		var doc enginesoundResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OK || !strings.Contains(doc.Error, tc.want) {
			t.Errorf("%v: %v %+v, want an error with %q", tc.args, err, doc, tc.want)
		}
		if entries, _ := os.ReadDir(dir); len(entries) != 0 {
			t.Errorf("%v wrote %d files", tc.args, len(entries))
		}
	}
}
