package mediababble

import (
	"flag"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/text"
)

var update = flag.Bool("update", false, "rewrite the golden cue files in testdata")

// flat is v without the movement that blurs a pitch measurement.
func flat(v Voice) Voice {
	v.PitchVar, v.Glide, v.Vibrato, v.Breath = 0, 0, 0, 0
	return v
}

func synth(t *testing.T, line string, v Voice, mode string, o Options) Result {
	t.Helper()
	res, err := Synthesize(line, v, mode, o)
	if err != nil {
		t.Fatalf("Synthesize(%q): %v", line, err)
	}
	return res
}

func preset(t *testing.T, name string) Voice {
	t.Helper()
	v, ok := LookupPreset(name)
	if !ok {
		t.Fatalf("no preset %s", name)
	}
	return v
}

// pitchOf estimates the fundamental of x by autocorrelation: the shortest lag within minHz..maxHz whose normalized correlation comes within 10% of the best.
func pitchOf(x []float64, rate int, minHz, maxHz float64) float64 {
	lo, hi := int(float64(rate)/maxHz), int(float64(rate)/minHz)
	corr := make([]float64, hi+1)
	best := 0.0
	for lag := lo; lag <= hi && lag < len(x)/2; lag++ {
		var num, ea, eb float64
		for i := 0; i+lag < len(x); i++ {
			num += x[i] * x[i+lag]
			ea += x[i] * x[i]
			eb += x[i+lag] * x[i+lag]
		}
		if ea > 0 && eb > 0 {
			corr[lag] = num / math.Sqrt(ea*eb)
		}
		best = max(best, corr[lag])
	}
	for lag := lo; lag <= hi && lag < len(x)/2; lag++ {
		if corr[lag] >= 0.9*best && (lag == lo || corr[lag] >= corr[lag-1]) && (lag+1 > hi || corr[lag] >= corr[lag+1]) {
			// Refine the peak with a parabola through its neighbours.
			p := float64(lag)
			if lag > lo && lag < hi {
				a, b, c := corr[lag-1], corr[lag], corr[lag+1]
				if d := a - 2*b + c; d != 0 {
					p += 0.5 * (a - c) / d
				}
			}
			return float64(rate) / p
		}
	}
	return 0
}

// eventSamples returns the samples of ev in res.
func eventSamples(res Result, ev Event) []float64 {
	return res.Buf.Samples[ev.StartFrame : ev.StartFrame+ev.Frames]
}

func TestGlyphsMatchTypewriter(t *testing.T) {
	for _, line := range []string{
		"Hello, world. How are you?",
		"Wait... [pause=0.4]what?! [icon=coin] Fine; ok: go",
		"Two\nlines, then 日本語の文字。",
		"[wave amp=2]Wavy[/wave] and [b]bold[/b]!",
	} {
		for _, speed := range []float64{12, 30, 47.5} {
			glyphs := Glyphs(line, speed, DefaultPauses())
			tw := text.NewTypewriterString(line, float32(speed))
			tw.PunctuationPause = text.DefaultPunctuationPause()
			const tick = 1.0 / 2000
			var at []float64
			var runes []rune
			now := 0.0
			tw.OnReveal = func(i int, r rune) {
				if i != len(at) {
					t.Fatalf("%q: reveal %d out of order", line, i)
				}
				at = append(at, now)
				runes = append(runes, r)
			}
			for step := 1; !tw.Done() && step < 2000*60; step++ {
				now = float64(step) * tick
				tw.Update(float32(tick))
			}
			if len(at) != len(glyphs) || tw.TotalCount() != len(glyphs) {
				t.Fatalf("%q at %g: typewriter reveals %d of %d units, Glyphs gives %d", line, speed, len(at), tw.TotalCount(), len(glyphs))
			}
			for i, g := range glyphs {
				if g.Rune != runes[i] {
					t.Errorf("%q: glyph %d is %q, the typewriter reveals %q", line, i, g.Rune, runes[i])
				}
				if math.Abs(g.Reveal-at[i]) > 1.5*tick {
					t.Errorf("%q at %g cps: glyph %d %q revealed at %.5f, the typewriter at %.5f", line, speed, i, g.Text, g.Reveal, at[i])
				}
			}
		}
	}
}

func TestBlipCountAndTiming(t *testing.T) {
	o := DefaultOptions()
	o.Speed, o.Pauses = 20, nil
	line := "Hello world, it's 9"
	res := synth(t, line, preset(t, "squeak"), ModeBlip, o)
	voicedN := 0
	for _, r := range line {
		if r != ' ' && r != ',' && r != '\'' {
			voicedN++
		}
	}
	if len(res.Events) != voicedN {
		t.Fatalf("%d blips for %d voiced characters", len(res.Events), voicedN)
	}
	for _, ev := range res.Events {
		g := ev.Glyphs[0]
		if want := float64(g+1) / 20; math.Abs(ev.Start-want) > 1e-9 {
			t.Errorf("blip of glyph %d starts at %v, want %v", g, ev.Start, want)
		}
		if ev.StartFrame != int(math.Round(ev.Start*float64(o.Rate))) || ev.End > ev.Start+0.92/20+1/float64(o.Rate) {
			t.Errorf("blip %+v overruns its step", ev)
		}
	}
	for i := 1; i < len(res.Events); i++ {
		if a, b := res.Events[i-1], res.Events[i]; a.StartFrame+a.Frames > b.StartFrame {
			t.Errorf("blips %d and %d overlap", i-1, i)
		}
	}
	if want := float64(Tail) + res.Events[len(res.Events)-1].End; math.Abs(float64(res.Buf.Frames())/float64(o.Rate)-want) > 1.0/float64(o.Rate)+1e-9 {
		t.Errorf("line lasts %v s, want the last blip's end plus the tail, %v", float64(res.Buf.Frames())/float64(o.Rate), want)
	}
	o.Every = 3
	res = synth(t, line, preset(t, "squeak"), ModeBlip, o)
	if want := (voicedN + 2) / 3; len(res.Events) != want {
		t.Errorf("-every 3 gives %d blips, want %d", len(res.Events), want)
	}
}

func TestPunctuationPauses(t *testing.T) {
	o := DefaultOptions()
	o.Speed = 25
	step := 1.0 / 25
	g := Glyphs("a, b. c? d", o.Speed, o.Pauses)
	gap := func(i int) float64 { return g[i+1].Reveal - g[i].Reveal }
	for i, want := range map[int]float64{0: 1, 1: 2, 2: 1, 3: 1, 4: 4, 6: 1, 7: 4} {
		if math.Abs(gap(i)-want*step) > 1e-9 {
			t.Errorf("gap after %q is %v steps, want %v", g[i].Text, gap(i)/step, want)
		}
	}
	if g := Glyphs("a, b", o.Speed, nil); math.Abs(g[3].Reveal-4*step) > 1e-9 {
		t.Errorf("without pauses the 4th glyph appears at %v, want %v", g[3].Reveal, 4*step)
	}
	if g := Glyphs("[pause=0.5]a[pause=0.25]b", o.Speed, nil); math.Abs(g[0].Reveal-(0.5+step)) > 1e-6 || math.Abs(g[1].Reveal-(0.75+2*step)) > 1e-6 {
		t.Errorf("pause markup reveals at %v, %v", g[0].Reveal, g[1].Reveal)
	}
}

func TestInflection(t *testing.T) {
	o := DefaultOptions()
	v := flat(preset(t, "squeak"))
	res := synth(t, "is it? yes! no.", v, ModeSyllable, o)
	got := map[string]string{}
	for _, ev := range res.Events {
		got[ev.Text] = ev.Inflection
	}
	if got["is"] != "" || got["it"] != "question" || got["yes"] != "exclaim" || got["no"] != "statement" {
		t.Fatalf("inflections %v", got)
	}
	// The question's last syllable rises: its end is higher than its start.
	for _, ev := range res.Events {
		if ev.Text != "it" {
			continue
		}
		x := eventSamples(res, ev)
		w := len(x) / 4
		a := pitchOf(x[w/2:w/2+w], o.Rate, 300, 3000)
		b := pitchOf(x[len(x)-w-w/2:len(x)-w/2], o.Rate, 300, 3000)
		if !(b > a*1.08) {
			t.Errorf("question ends at %.0f Hz from %.0f Hz; it should rise", b, a)
		}
	}
}

func TestSameWordSameAudio(t *testing.T) {
	o := DefaultOptions()
	for _, tc := range []struct{ voice, mode string }{{"squeak", ModeBlip}, {"mumble", ModeSyllable}, {"whisper", ModeSyllable}, {"robot", ModeBlip}} {
		res := synth(t, "banana, stop banana stop banana.", preset(t, tc.voice), tc.mode, o)
		byWord := map[string][][]float64{}
		for _, ev := range res.Events {
			byWord[ev.Text+"|"+ev.Inflection] = append(byWord[ev.Text+"|"+ev.Inflection], eventSamples(res, ev))
		}
		// Every non-final sound of a text renders the same samples; the last "na" ends the sentence and falls.
		checked := 0
		for word, xs := range byWord {
			for i := 1; i < len(xs); i++ {
				if len(xs[i]) == len(xs[0]) {
					checked++
					if !slices.Equal(xs[i], xs[0]) {
						t.Errorf("%s: %q sounds different at its occurrence %d", tc.voice, word, i)
					}
				}
			}
		}
		if checked < 3 {
			t.Errorf("%s: only %d repeated sounds compared", tc.voice, checked)
		}
	}
	// A word in another line with other neighbours sounds the same too.
	v := preset(t, "mumble")
	a := synth(t, "hello there", v, "", o)
	b := synth(t, "well, hello there friend", v, "", o)
	if !slices.Equal(eventSamples(a, a.Events[0]), eventSamples(b, b.Events[1])) {
		t.Errorf("the first syllable of hello differs between lines")
	}
}

func TestVoicePitch(t *testing.T) {
	o := DefaultOptions()
	o.Speed = 8
	f0 := map[string]float64{}
	for _, name := range []string{"squeak", "deep", "robot", "chirp"} {
		v := flat(preset(t, name))
		v.Buzz = 0
		res := synth(t, "aaa", v, ModeBlip, o)
		x := eventSamples(res, res.Events[1])
		x = x[len(x)/5 : len(x)*4/5]
		got := pitchOf(x, o.Rate, v.Pitch/1.8, v.Pitch*1.8)
		if math.Abs(got/v.Pitch-1) > 0.03 {
			t.Errorf("%s: fundamental %.1f Hz, want %.1f", name, got, v.Pitch)
		}
		f0[name] = got
	}
	if !(f0["squeak"] > 5*f0["deep"]) {
		t.Errorf("squeak %.0f Hz is not far above deep %.0f Hz", f0["squeak"], f0["deep"])
	}
	// -pitch moves the fundamental.
	v := flat(preset(t, "squeak"))
	v.Pitch = 440
	res := synth(t, "aaa", v, ModeBlip, o)
	x := eventSamples(res, res.Events[1])
	if got := pitchOf(x[len(x)/5:len(x)*4/5], o.Rate, 250, 800); math.Abs(got/440-1) > 0.03 {
		t.Errorf("pitch 440 measures %.1f Hz", got)
	}
	// Letters move the pitch within pitch-var semitones, the same letter always alike.
	v = preset(t, "squeak")
	res = synth(t, "abcdefgha", v, ModeBlip, o)
	pitches := map[float64]bool{}
	for _, ev := range res.Events {
		if st := 12 * math.Log2(ev.Pitch/v.Pitch); math.Abs(st) > v.PitchVar+1e-9 {
			t.Errorf("%s moves %.2f semitones, more than %g", ev.Text, st, v.PitchVar)
		}
		pitches[ev.Pitch] = true
	}
	if res.Events[0].Pitch != res.Events[8].Pitch || len(pitches) < 6 {
		t.Errorf("letter pitches %v", pitches)
	}
	robot := preset(t, "robot")
	for _, ev := range synth(t, "robots", robot, "", o).Events {
		if st := 12 * math.Log2(ev.Pitch/robot.Pitch); math.Abs(st-math.Round(st)) > 1e-9 {
			t.Errorf("robot pitch %v is not a whole semitone from %v", ev.Pitch, robot.Pitch)
		}
	}
}

func TestSplitWord(t *testing.T) {
	for word, want := range map[string]string{
		"hello":   "hel-lo",
		"banana":  "ba-na-na",
		"make":    "make",
		"little":  "lit-tle",
		"apple":   "ap-ple",
		"mother":  "mo-ther",
		"monster": "mon-ster",
		"rhythm":  "rhythm",
		"yes":     "yes",
		"hmm":     "hmm",
		"water":   "wa-ter",
		"Kiln":    "Kiln",
		"idea":    "i-dea",
		"café":    "ca-fé",
		"robot":   "ro-bot",
		"the":     "the",
		"time":    "time",
	} {
		r := []rune(word)
		starts := SplitWord(r)
		var parts []string
		for i, s := range starts {
			e := len(r)
			if i+1 < len(starts) {
				e = starts[i+1]
			}
			parts = append(parts, string(r[s:e]))
		}
		if got := strings.Join(parts, "-"); got != want {
			t.Errorf("SplitWord(%q) = %s, want %s", word, got, want)
		}
	}
	syl := Syllables(Glyphs("Don't stop, 3 ねこ!", 30, nil))
	var got []string
	for _, s := range syl {
		got = append(got, s.Text+"/"+vowelName(s.Vowel)+"/"+s.Onset)
	}
	if want := "don't/o/plosive stop/o/sibilant 3/schwa/ ね/schwa/ こ/schwa/"; strings.Join(got, " ") != want {
		t.Errorf("Syllables = %s, want %s", strings.Join(got, " "), want)
	}
}

func TestCueMatchesAudio(t *testing.T) {
	o := DefaultOptions()
	for _, line := range []string{"Hi!", "What... is [pause=0.3]that? A [icon=key] key.", "..."} {
		res := synth(t, line, preset(t, "chirp"), "", o)
		c := NewCue(line, "", preset(t, "chirp"), ModeBlip, o, res, res.Buf.Frames())
		if c.Frames != res.Buf.Frames() || math.Abs(c.Seconds-float64(c.Frames)/float64(o.Rate)) > 1e-6 {
			t.Errorf("%q: cue says %d frames, %v s; the audio has %d", line, c.Frames, c.Seconds, res.Buf.Frames())
		}
		if len(c.Glyphs) != len(res.Glyphs) || len(c.Blips) != len(res.Events) {
			t.Fatalf("%q: cue has %d glyphs and %d blips", line, len(c.Glyphs), len(c.Blips))
		}
		for i, g := range c.Glyphs {
			if g.Index != i || g.Reveal > c.Seconds || g.Reveal > c.RevealEnd+1e-9 {
				t.Errorf("%q: glyph %+v outside the line", line, g)
			}
			if g.Blip >= 0 && (c.Blips[g.Blip].Glyphs[0] != i || c.Blips[g.Blip].Start != g.Reveal) {
				t.Errorf("%q: glyph %d points at blip %+v", line, i, c.Blips[g.Blip])
			}
		}
		for _, b := range c.Blips {
			if b.End > c.Seconds || b.Start >= b.End {
				t.Errorf("%q: blip %+v outside the %v s line", line, b, c.Seconds)
			}
		}
	}
}

func TestDeterministic(t *testing.T) {
	o := DefaultOptions()
	for _, name := range PresetNames() {
		v := preset(t, name)
		a := synth(t, "Same seed, same bytes?", v, "", o)
		b := synth(t, "Same seed, same bytes?", v, "", o)
		if !slices.Equal(a.Buf.Samples, b.Buf.Samples) {
			t.Errorf("%s: two runs differ", name)
		}
		o2 := o
		o2.Seed = 2
		if c := synth(t, "Same seed, same bytes?", v, "", o2); slices.Equal(a.Buf.Samples, c.Buf.Samples) {
			t.Errorf("%s: another seed gives the same samples", name)
		}
	}
}

func TestCueGolden(t *testing.T) {
	o := DefaultOptions()
	for _, tc := range []struct{ file, line, voice string }{{"hello-blip.cue.json", "Hello, there?", "squeak"}, {"hello-syllable.cue.json", "Hello, there?", "deep"}} {
		v := preset(t, tc.voice)
		res := synth(t, tc.line, v, "", o)
		c := NewCue(tc.line, "", v, v.Mode, o, res, res.Buf.Frames())
		c.Audio = strings.TrimSuffix(tc.file, ".cue.json") + ".wav"
		got, err := c.Encode()
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join("testdata", tc.file)
		if *update {
			if err := os.WriteFile(path, got, 0o644); err != nil {
				t.Fatal(err)
			}
			continue
		}
		want, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("%v; run with -update", err)
		}
		if string(got) != string(want) {
			t.Errorf("%s differs from the golden; run with -update if the change is meant\n%s", tc.file, got)
		}
	}
}

func TestParseCast(t *testing.T) {
	c, err := ParseCast([]byte("speakers:\n  Aiko: {voice: squeak, pitch: 700}\n  Old Guard: {voice: deep, mode: blip, speed: 18, every: 2}\n"))
	if err != nil {
		t.Fatal(err)
	}
	if v := c.Speakers["Aiko"].Resolve(); v.Pitch != 700 || v.Wave != WaveSine {
		t.Errorf("Aiko %+v", v)
	}
	if sp, rest := c.SplitSpeaker("Old Guard: Halt! Who goes there?"); sp != "Old Guard" || rest != "Halt! Who goes there?" {
		t.Errorf("split %q %q", sp, rest)
	}
	for _, line := range []string{"Note: not a speaker", "Aiko:no space", "at 12:30 we go"} {
		if sp, rest := c.SplitSpeaker(line); sp != "" || rest != line {
			t.Errorf("%q split as %q %q", line, sp, rest)
		}
	}
	for _, bad := range []string{
		"speakers: {}\n",
		"speakers:\n  A: {voice: nope}\n",
		"speakers:\n  A: {voice: deep, pitch: 5}\n",
		"speakers:\n  A: {voice: deep, wave: pulse}\n",
		"speakers:\n  A: {voice: deep, colour: red}\n",
		"speakers:\n  A: {voice: deep, every: 0}\n",
		"speakers:\n  \"A:B\": {voice: deep}\n",
	} {
		if _, err := ParseCast([]byte(bad)); err == nil {
			t.Errorf("ParseCast(%q) accepted", bad)
		}
	}
}
