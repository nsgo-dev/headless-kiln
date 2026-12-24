package cmdb

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediababble"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func runBabble(t *testing.T, args ...string) babbleResult {
	t.Helper()
	var out, errBuf bytes.Buffer
	if code := Run(append([]string{"babble"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf); code != ExitOK {
		t.Fatalf("babble %v exited %d: %s %s", args, code, errBuf.String(), out.String())
	}
	var doc babbleResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s", err, out.String())
	}
	if !doc.OK {
		t.Fatalf("ok false: %s", out.String())
	}
	return doc
}

func readCue(t *testing.T, path string) mediababble.Cue {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c mediababble.Cue
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return c
}

func writeFile(t *testing.T, dir, name, body string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func dirBytes(t *testing.T, dir string) map[string][]byte {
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

func TestBabbleTextEndToEnd(t *testing.T) {
	dir := t.TempDir()
	doc := runBabble(t, "-text", "Hello there, traveller!", "-voice", "chirp", "-speed", "25", "-o", dir)
	if doc.Command != "babble" || len(doc.Lines) != 1 || doc.SampleRate != 44100 {
		t.Fatalf("report %+v", doc)
	}
	l := doc.Lines[0]
	if l.Audio != filepath.Join(dir, "babble-001.wav") || l.Cue != filepath.Join(dir, "babble-001.cue.json") || l.Voice != "chirp" || l.Mode != "blip" || l.Speed != 25 {
		t.Errorf("line %+v", l)
	}
	if l.Glyphs != 23 || l.Blips != 19 {
		t.Errorf("%d glyphs and %d blips, want 23 and 19", l.Glyphs, l.Blips)
	}
	if l.LUFS == nil || math.Abs(*l.LUFS+18) > 0.6 {
		t.Errorf("loudness %v, want -18 LUFS", l.LUFS)
	}
	buf, err := audioconv.ReadWAVFile(l.Audio)
	if err != nil {
		t.Fatal(err)
	}
	c := readCue(t, l.Cue)
	if c.Audio != "babble-001.wav" || c.Frames != buf.Frames() || buf.SampleRate != 44100 || buf.Channels != 1 || c.Speed != 25 || c.Text != "Hello there, traveller!" {
		t.Errorf("cue %s %d frames at %v cps; the WAV has %d", c.Audio, c.Frames, c.Speed, buf.Frames())
	}
	if len(c.Glyphs) != 23 || c.Glyphs[0].Reveal != 0.04 || c.Glyphs[22].Reveal != c.RevealEnd {
		t.Errorf("glyph reveals %+v ... %+v", c.Glyphs[0], c.Glyphs[len(c.Glyphs)-1])
	}
	last := c.Blips[len(c.Blips)-1]
	if last.Text != "r" || last.Inflection != "exclaim" || last.End > c.Seconds {
		t.Errorf("last blip %+v in a %v s line", last, c.Seconds)
	}
	if peak := mediaaudioprep.DB(mediaaudioprep.TruePeak(buf)); peak > -0.9 {
		t.Errorf("true peak %.2f dBTP over the -1 ceiling", peak)
	}
}

func TestBabbleCastAndModes(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "cast.yaml", "speakers:\n  Aiko: {voice: squeak, pitch: 700}\n  Guard: {voice: deep, speed: 20}\n")
	lines := writeFile(t, dir, "scene.txt", "Aiko: Hi there!\n\nGuard: Halt. Who goes there?\nNarrator: The wind howls.\n")
	out := filepath.Join(dir, "out")
	doc := runBabble(t, lines, "-cast", filepath.Join(dir, "cast.yaml"), "-voice", "mumble", "-pitch", "150", "-o", out)
	if len(doc.Lines) != 3 {
		t.Fatalf("%d lines, want 3", len(doc.Lines))
	}
	want := []struct{ speaker, voice, mode string }{{"Aiko", "squeak", "blip"}, {"Guard", "deep", "syllable"}, {"", "mumble", "syllable"}}
	for i, w := range want {
		l := doc.Lines[i]
		if l.Speaker != w.speaker || l.Voice != w.voice || l.Mode != w.mode || l.Audio != filepath.Join(out, "scene-00"+string(rune('1'+i))+".wav") {
			t.Errorf("line %d %+v, want %+v", i+1, l, w)
		}
	}
	aiko, guard, narr := readCue(t, doc.Lines[0].Cue), readCue(t, doc.Lines[1].Cue), readCue(t, doc.Lines[2].Cue)
	if aiko.Voice.Pitch != 700 || aiko.Text != "Aiko: Hi there!" || len(aiko.Glyphs) != len("Hi there!") {
		t.Errorf("Aiko's cue %+v", aiko)
	}
	if guard.Speed != 20 || guard.Glyphs[0].Reveal != 0.05 {
		t.Errorf("Guard's speed %v, first reveal %v", guard.Speed, guard.Glyphs[0].Reveal)
	}
	if narr.Voice.Pitch != 150 || len(narr.Glyphs) != len("Narrator: The wind howls.") {
		t.Errorf("Narrator is not a cast speaker, so the line stays whole in the default voice: %+v", narr.Voice)
	}
	// Syllable mode voices whole vowel groups.
	var texts []string
	for _, b := range guard.Blips {
		texts = append(texts, b.Text)
	}
	if got := strings.Join(texts, " "); got != "Halt Who goes there" {
		t.Errorf("Guard's syllables %q", got)
	}
}

func TestBabbleSubtitles(t *testing.T) {
	dir := t.TempDir()
	srt := writeFile(t, dir, "intro.srt", "1\n00:00:01,000 --> 00:00:04,000\nWelcome to the <i>village</i>.\n\n2\n00:00:05,000 --> 00:00:05,600\nThis line is far too long to reveal in time!\n")
	doc := runBabble(t, srt, "-o", dir, "-voice", "robot")
	if len(doc.Lines) != 2 {
		t.Fatalf("%d lines", len(doc.Lines))
	}
	first, second := readCue(t, doc.Lines[0].Cue), readCue(t, doc.Lines[1].Cue)
	if first.Subtitle == nil || first.Subtitle.Start != 1 || first.Subtitle.End != 4 || first.Speed != 30 || first.Text != "Welcome to the village." {
		t.Errorf("first cue %+v speed %v text %q", first.Subtitle, first.Speed, first.Text)
	}
	if second.Subtitle == nil || second.Speed <= 30 || second.RevealEnd > second.Subtitle.End-second.Subtitle.Start {
		t.Errorf("second line reveals until %v at %v cps, past its %v s subtitle", second.RevealEnd, second.Speed, second.Subtitle)
	}
	if len(doc.Notes) != 1 || !strings.Contains(doc.Notes[0], "intro-002") {
		t.Errorf("notes %q", doc.Notes)
	}
	// The second line's glyphs keep the even step its raised speed gives.
	if step := second.Glyphs[1].Reveal - second.Glyphs[0].Reveal; math.Abs(step-1/second.Speed) > 2e-6 {
		t.Errorf("step %v at %v cps", step, second.Speed)
	}
}

func TestBabbleSprite(t *testing.T) {
	dir := t.TempDir()
	lines := writeFile(t, dir, "barks.txt", "Hey!\nOver here.\nWhat was that?\n")
	out := filepath.Join(dir, "out")
	doc := runBabble(t, lines, "-sprite", "-name", "barks", "-voice", "mumble", "-o", out)
	if doc.Sprite == nil || doc.Sprite.File != filepath.Join(out, "barks.wav") {
		t.Fatalf("sprite %+v", doc.Sprite)
	}
	buf, err := audioconv.ReadWAVFile(doc.Sprite.File)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(doc.Sprite.Manifest)
	if err != nil {
		t.Fatal(err)
	}
	var m mediaaudioprep.SpriteManifest
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if m.Frames != buf.Frames() || len(m.Clips) != 3 {
		t.Fatalf("manifest %+v for %d frames", m, buf.Frames())
	}
	for i, l := range doc.Lines {
		c := readCue(t, l.Cue)
		if c.Audio != "barks.wav" || c.SpriteStart == nil || math.Abs(*c.SpriteStart-m.Clips[i].Start) > 1e-6 {
			t.Errorf("line %d cue audio %s at %v; manifest clip %+v", i+1, c.Audio, c.SpriteStart, m.Clips[i])
		}
		if c.Frames != m.Clips[i].Frames {
			t.Errorf("line %d cue has %d frames, the sprite clip %d", i+1, c.Frames, m.Clips[i].Frames)
		}
	}
	if _, err := os.Stat(filepath.Join(out, "barks-001.wav")); !os.IsNotExist(err) {
		t.Errorf("sprite mode also wrote a WAV per line")
	}
}

func TestBabbleDeterministic(t *testing.T) {
	root := t.TempDir()
	lines := writeFile(t, root, "l.txt", "One, two, three?\nFour five six.\n")
	a, b, c := filepath.Join(root, "a"), filepath.Join(root, "b"), filepath.Join(root, "c")
	runBabble(t, lines, "-seed", "9", "-voice", "whisper", "-o", a)
	runBabble(t, lines, "-seed", "9", "-voice", "whisper", "-o", b)
	runBabble(t, lines, "-seed", "10", "-voice", "whisper", "-o", c)
	da, db, dc := dirBytes(t, a), dirBytes(t, b), dirBytes(t, c)
	if len(da) != 4 {
		t.Fatalf("%d files, want 2 WAVs and 2 cues", len(da))
	}
	for name, data := range da {
		if !bytes.Equal(data, db[name]) {
			t.Errorf("%s differs between two runs", name)
		}
	}
	if bytes.Equal(da["l-001.wav"], dc["l-001.wav"]) {
		t.Errorf("another seed writes the same WAV")
	}
}

func TestBabbleFlagErrors(t *testing.T) {
	dir := t.TempDir()
	badCast := writeFile(t, dir, "bad.yaml", "speakers:\n  A: {voice: deep, color: red}\n")
	empty := writeFile(t, dir, "empty.txt", "\n\n")
	for _, tc := range []struct {
		args []string
		code int
		msg  string
	}{
		{[]string{}, ExitUsage, "either -text"},
		{[]string{"-text", "hi", empty}, ExitUsage, "either -text"},
		{[]string{"-text", "hi", "-voice", "opera"}, ExitUsage, "-voice must be one of"},
		{[]string{"-text", "hi", "-wave", "pulse"}, ExitUsage, "-wave must be one of"},
		{[]string{"-text", "hi", "-mode", "sing"}, ExitUsage, "-mode must be"},
		{[]string{"-text", "hi", "-pitch", "5"}, ExitUsage, "-pitch must be"},
		{[]string{"-text", "hi", "-speed", "0.5"}, ExitUsage, "-speed must be"},
		{[]string{"-text", "hi", "-every", "0"}, ExitUsage, "-every must be"},
		{[]string{"-text", "hi", "-pauses", "long"}, ExitUsage, "-pauses must be"},
		{[]string{"-text", "hi", "-lufs", "3"}, ExitUsage, "-lufs must be"},
		{[]string{"-text", "hi", "-name", "a/b", "-o", dir}, ExitUsage, "-name must be"},
		{[]string{"-text", "hi", "-cast", badCast, "-o", dir}, ExitFailed, "field color not found"},
		{[]string{"-text", "", "-o", dir}, ExitFailed, "no text"},
		{[]string{empty, "-o", dir}, ExitFailed, "has no lines"},
	} {
		var out, errBuf bytes.Buffer
		code := Run(append([]string{"babble"}, tc.args...), bytes.NewReader(nil), &out, &errBuf)
		if code != tc.code || !strings.Contains(errBuf.String(), tc.msg) {
			t.Errorf("babble %q: exit %d, want %d; stderr %q lacks %q", tc.args, code, tc.code, errBuf.String(), tc.msg)
		}
	}
}

// TestBabbleYarn voices every spoken line of a Yarn script, through both branches of a choice and an <<if>>, taking speakers from the script and leaving the options the player picks unvoiced.
func TestBabbleYarn(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "cast.yaml", "speakers:\n  Aiko: {voice: squeak, pitch: 700}\n")
	yarn := writeFile(t, dir, "intro.yarn", "title: Start\n---\nAiko: Hi there! #line:aiko01\n-> Wave\n    Guard: Halt.\n-> Leave\n    <<if $brave>>\n        The wind howls.\n    <<endif>>\n===\n")
	out := filepath.Join(dir, "out")
	doc := runBabble(t, yarn, "-cast", filepath.Join(dir, "cast.yaml"), "-voice", "mumble", "-o", out)
	want := []struct{ text, speaker, voice string }{{"Hi there!", "Aiko", "squeak"}, {"Halt.", "Guard", "mumble"}, {"The wind howls.", "", "mumble"}}
	if len(doc.Lines) != len(want) {
		t.Fatalf("%d lines %+v, want %d", len(doc.Lines), doc.Lines, len(want))
	}
	for i, w := range want {
		if l := doc.Lines[i]; l.Text != w.text || l.Speaker != w.speaker || l.Voice != w.voice {
			t.Errorf("line %d %+v, want %+v", i+1, l, w)
		}
	}
	if c := readCue(t, doc.Lines[0].Cue); c.Voice.Pitch != 700 || len(c.Glyphs) != len("Hi there!") {
		t.Errorf("Aiko's cue %+v", c)
	}
}
