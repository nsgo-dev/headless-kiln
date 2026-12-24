package cmdm

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/nsgo-game/pkg/importsettings"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
	"github.com/nsgo-dev/nsgo/audio"
)

func runMusic(t *testing.T, args ...string) musicResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := Run(append([]string{"music"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("music %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc musicResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func readWAV(t *testing.T, path string) *audioconv.Buffer {
	t.Helper()
	buf, err := audioconv.ReadWAVFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return buf
}

func TestMusicEndToEnd(t *testing.T) {
	dir := t.TempDir()
	stems := filepath.Join(dir, "stems")
	doc := runMusic(t, "-mood", "dungeon", "-bars", "8", "-intro-bars", "2", "-bpm", "110", "-wave", "-stems", stems, "-midi", "-name", "crypt", "-o", dir)
	if doc.Command != "music" || doc.Mood != "dungeon" || doc.Key != "A" || doc.Scale != "phrygian" || doc.BPM != 110 || doc.Bars != 8 || doc.IntroBars != 2 || doc.SampleRate != 44100 || doc.Seed != 1 {
		t.Fatalf("report %+v", doc)
	}
	frames := int(math.Round(10 * 4 * 60 / 110.0 * 44100))
	loopStart := int(math.Round(2 * 4 * 60 / 110.0 * 44100))
	if doc.Frames != frames || doc.Loop.StartFrame != loopStart || doc.Loop.EndFrame != frames || doc.Loop.StartBeat != 8 {
		t.Fatalf("frames %d loop %+v, want %d from %d", doc.Frames, doc.Loop, frames, loopStart)
	}
	if len(doc.Chords) != 10 || len(doc.Sections) != 5 || doc.Sections[0].Name != "intro" || doc.Sections[1].StartFrame != loopStart || len(doc.Channels) != 5 {
		t.Fatalf("chords %v sections %v channels %v", doc.Chords, doc.Sections, doc.Channels)
	}
	if doc.LUFS == nil || math.Abs(*doc.LUFS+16) > 0.3 || doc.TruePeak == nil || *doc.TruePeak > -1 {
		t.Errorf("lufs %v true peak %v", doc.LUFS, doc.TruePeak)
	}

	mix := readWAV(t, doc.Files.Audio)
	if doc.Files.Audio != filepath.Join(dir, "crypt.wav") || mix.Frames() != frames || mix.SampleRate != 44100 || mix.Channels != 1 {
		t.Fatalf("%s: %d frames at %d Hz, %d channels", doc.Files.Audio, mix.Frames(), mix.SampleRate, mix.Channels)
	}
	if mix.Loop == nil || mix.Loop.Start != loopStart || mix.Loop.End != frames {
		t.Fatalf("smpl loop %+v, want %d..%d", mix.Loop, loopStart, frames)
	}
	// NSGo Game's Music.PlayAuthoredLoop reads the same loop from the file.
	data, err := os.ReadFile(doc.Files.Audio)
	if err != nil {
		t.Fatal(err)
	}
	start, end, ok := sound.WAVLoop(audio.Source{Data: data})
	if !ok || start.Seconds()-doc.Loop.StartSeconds > 1e-6 || doc.Loop.StartSeconds-start.Seconds() > 1e-6 || math.Abs(end.Seconds()-doc.Loop.EndSeconds) > 1e-6 {
		t.Errorf("sound.WAVLoop = %v..%v (%v), want %v s to the end", start, end, ok, doc.Loop.StartSeconds)
	}
	// No click at the seam: the jump from the loop's last frame to its first is no larger than the steps within the loop.
	x := mix.Samples
	seam := math.Abs(x[loopStart] - x[frames-1])
	var within float64
	for i := loopStart + 1; i < frames; i++ {
		within = max(within, math.Abs(x[i]-x[i-1]))
	}
	if seam > within {
		t.Errorf("the seam steps by %g, more than any step within the loop (%g)", seam, within)
	}
	if s := mediaaudioprep.Seam(mix, loopStart, frames); s.Seam > 50*s.Typical {
		t.Errorf("seam %g against a typical %g", s.Seam, s.Typical)
	}

	// The stems are aligned with the mix and, at its gain, sum to it within the limiter and 16-bit rounding.
	if len(doc.Files.Stems) != 5 {
		t.Fatalf("stems %v", doc.Files.Stems)
	}
	sum := make([]float64, frames)
	for _, ch := range []string{"pulse1", "pulse2", "triangle", "noise", "wave"} {
		p := doc.Files.Stems[ch]
		if p != filepath.Join(stems, "crypt-"+ch+".wav") {
			t.Fatalf("stem %s at %q", ch, p)
		}
		b := readWAV(t, p)
		if b.Frames() != frames || b.Loop == nil || b.Loop.Start != loopStart {
			t.Fatalf("stem %s: %d frames, loop %+v", ch, b.Frames(), b.Loop)
		}
		for i, v := range b.Samples {
			sum[i] += v
		}
	}
	var worst float64
	for i := range sum {
		worst = max(worst, math.Abs(sum[i]-x[i]))
	}
	if worst > 0.002 {
		t.Errorf("the stems sum to the mix within %g", worst)
	}

	data, err = os.ReadFile(doc.Files.BeatMap)
	if err != nil {
		t.Fatal(err)
	}
	m, err := rhythm.ParseBeatMap(data)
	if err != nil || len(m.Tempos) != 1 || m.Tempos[0].BPM != 110 || m.Title != "crypt" {
		t.Fatalf("beat map %+v: %v", m, err)
	}
	if midi, err := os.ReadFile(doc.Files.MIDI); err != nil || !bytes.HasPrefix(midi, []byte("MThd")) || doc.Files.MIDI != filepath.Join(dir, "crypt.mid") {
		t.Fatalf("midi %s: %v", doc.Files.MIDI, err)
	}

	// The same flags write the same bytes.
	again := t.TempDir()
	runMusic(t, "-mood", "dungeon", "-bars", "8", "-intro-bars", "2", "-bpm", "110", "-wave", "-stems", filepath.Join(again, "stems"), "-midi", "-name", "crypt", "-o", again)
	for _, f := range []string{"crypt.wav", "crypt.beatmap.yaml", "crypt.mid", "stems/crypt-pulse1.wav", "stems/crypt-noise.wav"} {
		a, _ := os.ReadFile(filepath.Join(dir, f))
		b, _ := os.ReadFile(filepath.Join(again, f))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", f)
		}
	}
	other := runMusic(t, "-mood", "dungeon", "-bars", "8", "-intro-bars", "2", "-bpm", "110", "-seed", "2", "-o", t.TempDir())
	a, _ := os.ReadFile(doc.Files.Audio)
	b, _ := os.ReadFile(other.Files.Audio)
	if bytes.Equal(a, b) {
		t.Error("seeds 1 and 2 write the same audio")
	}
}

func TestMusicSplit(t *testing.T) {
	dir := t.TempDir()
	one := runMusic(t, "-intro-bars", "1", "-bars", "4", "-o", t.TempDir())
	doc := runMusic(t, "-intro-bars", "1", "-bars", "4", "-split", "-o", dir)
	if doc.Files.Audio != "" || doc.Files.Intro != filepath.Join(dir, "heroic-intro.wav") || doc.Files.Loop != filepath.Join(dir, "heroic-loop.wav") {
		t.Fatalf("files %+v", doc.Files)
	}
	whole := readWAV(t, one.Files.Audio)
	intro, loop := readWAV(t, doc.Files.Intro), readWAV(t, doc.Files.Loop)
	if intro.Loop != nil || intro.Frames() != doc.Loop.StartFrame || loop.Frames() != doc.Frames-doc.Loop.StartFrame {
		t.Fatalf("intro %d frames (loop %v), loop %d frames", intro.Frames(), intro.Loop, loop.Frames())
	}
	if loop.Loop == nil || loop.Loop.Start != 0 || loop.Loop.End != loop.Frames() {
		t.Fatalf("loop file's loop %+v", loop.Loop)
	}
	joined := append(append([]float64{}, intro.Samples...), loop.Samples...)
	for i, v := range whole.Samples {
		if joined[i] != v {
			t.Fatalf("frame %d of intro+loop is %g, of the single file %g", i, joined[i], v)
		}
	}
}

func TestMusicText(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := Run([]string{"music", "-mood", "calm", "-bars", "4", "-o", t.TempDir()}, bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("exit %d: %s", code, errBuf.String())
	}
	for _, want := range []string{"calm: F major at 92 bpm, 4 bars of loop after 0 of intro", "chords: F ", "loop: frames 0..", "calm.wav", "calm.beatmap.yaml"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
}

func TestMusicFlagErrors(t *testing.T) {
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"extra"}, "no arguments"},
		{[]string{"-mood", "jazzy"}, "-mood must be one of"},
		{[]string{"-key", "H"}, "-key must be one of"},
		{[]string{"-scale", "blues"}, "-scale must be one of"},
		{[]string{"-bars", "6"}, "-bars must be a multiple of 4"},
		{[]string{"-bpm", "500"}, "-bpm must be"},
		{[]string{"-intro-bars", "-2"}, "-intro-bars must be"},
		{[]string{"-rate", "100"}, "-rate must be"},
		{[]string{"-lufs", "-2"}, "-lufs must be"},
		{[]string{"-split"}, "-split needs an intro"},
		{[]string{"-name", "a/b"}, "-name must be a plain file name"},
		{[]string{"-levels", "a,b"}, "-levels needs -adaptive"},
		{[]string{"-sync", "beat"}, "-sync needs -adaptive"},
		{[]string{"-adaptive", "-intro-bars", "1"}, "-intro-bars does not combine with -adaptive"},
		{[]string{"-adaptive", "-stems", "x"}, "-stems does not combine with -adaptive"},
		{[]string{"-adaptive", "-levels", "calm"}, "-levels must name 2 to 6 levels"},
		{[]string{"-adaptive", "-levels", "calm,victory"}, "stinger's name"},
		{[]string{"-adaptive", "-sync", "half"}, "-sync must be bar or beat"},
		{[]string{"-adaptive", "-asset-dir", "../music"}, "-asset-dir must be"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"music", "-o", t.TempDir(), "-json"}, c.args...), bytes.NewReader(nil), &out, &errBuf)
		if code != ExitUsage {
			t.Errorf("%v: exit %d, want %d", c.args, code, ExitUsage)
			continue
		}
		var doc musicResult
		if err := json.Unmarshal(out.Bytes(), &doc); err != nil || doc.OK || !strings.Contains(doc.Error, c.want) {
			t.Errorf("%v: error %q (%v), want %q", c.args, doc.Error, err, c.want)
		}
	}
}

func TestMusicAdaptive(t *testing.T) {
	dir := t.TempDir()
	doc := runMusic(t, "-adaptive", "-mood", "tense", "-bars", "8", "-levels", "explore,alert,fight,boss", "-sync", "beat", "-asset-dir", "audio/music", "-midi", "-name", "cave", "-o", dir)
	ad := doc.Adaptive
	if ad == nil || ad.Sync != "beat" || len(ad.Levels) != 4 || len(ad.Stingers) != 3 || doc.IntroBars != 0 || doc.Loop.StartFrame != 0 {
		t.Fatalf("report %+v %+v", doc.Summary, ad)
	}
	bar := int(math.Round(4 * 60 / 152.0 * 44100))
	frames := int(math.Round(8 * 4 * 60 / 152.0 * 44100))
	if ad.BarFrames != bar || doc.Frames != frames || doc.Loop.EndFrame != frames {
		t.Fatalf("bar %d frames %d loop %+v, want %d and %d", ad.BarFrames, doc.Frames, doc.Loop, bar, frames)
	}
	if doc.LUFS == nil || *doc.LUFS > -15.7 || doc.TruePeak == nil || *doc.TruePeak > -1 {
		t.Errorf("lufs %v true peak %v", doc.LUFS, doc.TruePeak)
	}
	data, err := os.ReadFile(doc.Files.Music)
	if err != nil || doc.Files.Music != filepath.Join(dir, "cave.music.yaml") {
		t.Fatalf("%s: %v", doc.Files.Music, err)
	}
	m, err := resource.ParseAs[*resource.Music](data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if m.Name != "cave" || m.BPM != 152 || m.BeatsPerBar != 4 || len(m.Clips) != 7 {
		t.Fatalf("resource %+v", m)
	}
	// Every file the resource names is written under -o, at the path below -asset-dir, and every level's stem is one loop of the same length with a whole-file smpl loop.
	read := func(p string) *audioconv.Buffer {
		rel, ok := strings.CutPrefix(p, "audio/music/")
		if !ok {
			t.Fatalf("%s is not under -asset-dir", p)
		}
		return readWAV(t, filepath.Join(dir, rel))
	}
	written := map[string]bool{}
	for i, c := range m.Clips {
		if i < 4 {
			if c.Name != ad.Levels[i].Name || !c.Loop || !slices.Equal(c.Stems, ad.Levels[i].Stems) {
				t.Fatalf("clip %+v, level %+v", c, ad.Levels[i])
			}
			sum := make([]float64, frames)
			for _, p := range c.Stems {
				b := read(p)
				written[p] = true
				if b.Frames() != frames || b.SampleRate != 44100 || b.Loop == nil || b.Loop.Start != 0 || b.Loop.End != frames {
					t.Fatalf("%s: %d frames, loop %+v", p, b.Frames(), b.Loop)
				}
				for j, v := range b.Samples {
					sum[j] += v
				}
			}
			// No click where the level loops: the stems' sum steps over its seam no more than within.
			if s := mediaaudioprep.Seam(&audioconv.Buffer{SampleRate: 44100, Channels: 1, Samples: sum}, 0, frames); s.Seam > 20*s.Typical {
				t.Errorf("%s: seam %g against a typical %g", c.Name, s.Seam, s.Typical)
			}
			if midi, err := os.ReadFile(ad.Levels[i].MIDI); err != nil || !bytes.HasPrefix(midi, []byte("MThd")) {
				t.Errorf("%s midi: %v", c.Name, err)
			}
			continue
		}
		st := ad.Stingers[i-4]
		b := read(c.Source)
		if c.Name != st.Name || c.Loop || c.Source != st.Source || b.Loop != nil || b.Frames() != int(math.Round(float64(st.Bars*4)*60/152.0*44100)) || st.Frames != b.Frames() {
			t.Fatalf("stinger clip %+v, report %+v, %d frames, loop %v", c, st, b.Frames(), b.Loop)
		}
	}
	if len(written) != len(doc.Files.Stems) {
		t.Errorf("%d stems named, %d written", len(written), len(doc.Files.Stems))
	}
	if ad.Levels[0].Stems[len(ad.Levels[0].Stems)-1] != "audio/music/cave-explore-wave.wav" || ad.Levels[3].Stems[len(ad.Levels[3].Stems)-1] != "audio/music/cave-explore-wave.wav" {
		t.Errorf("the wave stem is not shared: %v %v", ad.Levels[0].Stems, ad.Levels[3].Stems)
	}

	// The same flags write the same bytes.
	again := t.TempDir()
	runMusic(t, "-adaptive", "-mood", "tense", "-bars", "8", "-levels", "explore,alert,fight,boss", "-sync", "beat", "-asset-dir", "audio/music", "-midi", "-name", "cave", "-o", again)
	entries, _ := os.ReadDir(dir)
	if len(entries) != len(doc.Files.Stems)+3+1+1+4 {
		t.Errorf("%d files written", len(entries))
	}
	for _, e := range entries {
		a, _ := os.ReadFile(filepath.Join(dir, e.Name()))
		b, _ := os.ReadFile(filepath.Join(again, e.Name()))
		if len(a) == 0 || !bytes.Equal(a, b) {
			t.Errorf("%s differs between runs", e.Name())
		}
	}
}

func TestMusicImportSidecar(t *testing.T) {
	dir := t.TempDir()
	wav := filepath.Join(dir, "crypt.wav")
	// A sidecar already there keeps what Kiln does not write: the credit and the bitrate.
	old, err := importsettings.Encode(&importsettings.File{Version: importsettings.MinVersion, Audio: &importsettings.Audio{Format: "mp3", Bitrate: 160}, Credit: &importsettings.Credit{Author: "Crypt Band", License: "CC-BY-4.0", Notice: "Music by Crypt Band"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(wav+importsettings.Suffix, old, 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runMusic(t, "-mood", "dungeon", "-bars", "4", "-intro-bars", "1", "-name", "crypt", "-o", dir, "-import-sidecar", "nsgo")
	if len(doc.ImportSidecars) != 1 || doc.ImportSidecars[0] != wav+importsettings.Suffix {
		t.Fatalf("sidecars %v", doc.ImportSidecars)
	}
	f, err := importsettings.Parse(readFile(t, doc.ImportSidecars[0]))
	if err != nil {
		t.Fatal(err)
	}
	buf := readWAV(t, wav)
	au := f.Audio
	if au == nil || au.Loop == nil || buf.Loop == nil || *au.Loop != (importsettings.Loop{Start: buf.Loop.Start, End: buf.Loop.End}) || au.Loop.Start != doc.Loop.StartFrame || au.Loop.End != doc.Loop.EndFrame {
		t.Fatalf("sidecar loop %+v, smpl %+v, report %+v", au, buf.Loop, doc.Loop)
	}
	if au.Format != "wav" || au.Rate != 44100 || au.Channels != 1 || au.Bitrate != 160 || au.RMSDB != nil || au.PeakDB == nil || math.Abs(*au.PeakDB-buf.PeakDBFS()) > 0.001 {
		t.Fatalf("audio %+v, peak %g", au, buf.PeakDBFS())
	}
	if f.Credit == nil || f.Credit.Author != "Crypt Band" || f.Credit.Notice != "Music by Crypt Band" {
		t.Fatalf("credit %+v", f.Credit)
	}

	// -adaptive gives every level stem a whole-file loop and the stingers none.
	ad := runMusic(t, "-adaptive", "-mood", "calm", "-bars", "4", "-levels", "low,high", "-name", "town", "-o", dir, "-import-sidecar", "nsgo")
	if len(ad.ImportSidecars) != len(ad.Files.Stems)+len(ad.Adaptive.Stingers) {
		t.Fatalf("%d sidecars for %d stems and %d stingers", len(ad.ImportSidecars), len(ad.Files.Stems), len(ad.Adaptive.Stingers))
	}
	for _, p := range ad.ImportSidecars {
		f, err := importsettings.Parse(readFile(t, p))
		if err != nil {
			t.Fatal(err)
		}
		buf := readWAV(t, strings.TrimSuffix(p, importsettings.Suffix))
		if (buf.Loop == nil) != (f.Audio.Loop == nil) || (buf.Loop != nil && (f.Audio.Loop.Start != 0 || f.Audio.Loop.End != buf.Frames() || f.Audio.Format != "wav")) {
			t.Fatalf("%s: audio %+v, smpl %+v of %d frames", p, f.Audio, buf.Loop, buf.Frames())
		}
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
