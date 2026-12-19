package authormorph

import (
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestParseSubtitlesSRT(t *testing.T) {
	src := "\uFEFF1\r\n00:00:01,000 --> 00:00:02,500\r\n<i>Hello</i> there.\r\n\r\n2\r\n00:00:03,250 --> 00:00:04,000 X1:0\r\n{\\an8}How are\r\nyou?\r\n\r\n3\r\n00:00:05,000 --> 00:00:06,000\r\n<b></b>\r\n"
	got, err := ParseSubtitles([]byte(src), ".srt")
	if err != nil {
		t.Fatal(err)
	}
	want := []SubtitleCue{
		{Start: 1, End: 2.5, Text: "Hello there."},
		{Start: 3.25, End: 4, Text: "How are\nyou?"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestParseSubtitlesVTT(t *testing.T) {
	src := "WEBVTT - a line\n\nNOTE written by hand\nover two lines\n\nSTYLE\n::cue { color: red }\n\nintro\n00:01.000 --> 00:02.000 align:start line:0\n<v Mira>Tom &amp; Jerry</v>\n\n01:00:00.5 --> 01:00:01.25\n<c.loud>Run!</c>\n"
	got, err := ParseSubtitles([]byte(src), "vtt")
	if err != nil {
		t.Fatal(err)
	}
	want := []SubtitleCue{
		{Start: 1, End: 2, Text: "Tom & Jerry"},
		{Start: 3600.5, End: 3601.25, Text: "Run!"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for _, bad := range []string{
		"1\n00:00:01,000 --> 00:00:02,500\nHi\n",         // no header
		"WEBVTT\n\n00:02.000 --> 00:01.000\nBackwards\n", // ends before it starts
		"WEBVTT\n\n00:61.000 --> 01:02.000\nBad\n",       // seconds out of range
		"WEBVTT\n\nNOTE only\n",                          // no cues
	} {
		if _, err := ParseSubtitles([]byte(bad), "vtt"); err == nil {
			t.Errorf("parsed %q", bad)
		}
	}
}

func TestSubtitlesRoundTrip(t *testing.T) {
	cues := []SubtitleCue{
		{Start: 0.04, End: 1.333, Text: "hello there"},
		{Start: 2, End: 3725.007, Text: "two\nlines"},
	}
	for _, f := range []struct {
		ext   string
		write func([]SubtitleCue) []byte
	}{{"srt", FormatSRT}, {"vtt", FormatVTT}} {
		data := f.write(cues)
		got, err := ParseSubtitles(data, f.ext)
		if err != nil {
			t.Fatalf("%s: %v\n%s", f.ext, err, data)
		}
		if !reflect.DeepEqual(got, cues) {
			t.Errorf("%s round trip = %+v, want %+v\n%s", f.ext, got, cues, data)
		}
	}
	if got := string(FormatSRT(cues[:1])); got != "1\n00:00:00,040 --> 00:00:01,333\nhello there\n\n" {
		t.Errorf("SRT = %q", got)
	}
	if got := string(FormatVTT(cues[1:])); got != "WEBVTT\n\n00:00:02.000 --> 01:02:05.007\ntwo\nlines\n\n" {
		t.Errorf("VTT = %q", got)
	}
}

func TestSubtitleVisemeCues(t *testing.T) {
	subs := []SubtitleCue{
		{Start: 1, End: 2, Text: "Hello there."},
		{Start: 2.5, End: 2.9, Text: "[music]"},
		{Start: 2.9, End: 3.1, Text: "♪"},
		{Start: 3.5, End: 5, Text: "How are you?"},
	}
	cues, warnings, err := SubtitleVisemeCues(subs, "", 150, true)
	if err != nil || len(warnings) > 0 {
		t.Fatalf("%v %v", warnings, err)
	}
	if cues[0] != (VisemeCue{Time: 0, Viseme: VisemeSIL}) {
		t.Fatalf("first cue %+v", cues[0])
	}
	var words []string
	for i, c := range cues {
		if i > 0 && c.Time < cues[i-1].Time {
			t.Fatalf("cue %d goes back in time: %v", i, cues)
		}
		if c.Viseme != VisemeSIL && !((c.Time >= 1 && c.Time <= 2) || (c.Time >= 2.5 && c.Time <= 2.9) || (c.Time >= 3.5 && c.Time <= 5)) {
			t.Errorf("viseme %+v outside every cue", c)
		}
		if c.Word != "" {
			words = append(words, c.Word)
		}
	}
	if want := []string{"hello", "there", "music", "how", "are", "you"}; !slices.Equal(words, want) {
		t.Errorf("words = %q, want %q", words, want)
	}
	if last := cues[len(cues)-1]; last.Viseme != VisemeSIL || math.Abs(last.Time-5) > 1e-6 {
		t.Errorf("last cue %+v, want SIL at 5", last)
	}
	// The mouth rests between cues: the silence closing the first cue lands on its end.
	if !slices.ContainsFunc(cues, func(c VisemeCue) bool { return c.Viseme == VisemeSIL && math.Abs(c.Time-2) < 1e-6 }) {
		t.Errorf("no silence at the first cue's end: %v", cues)
	}

	if _, _, err := SubtitleVisemeCues([]SubtitleCue{{Start: 0, End: 2, Text: "a"}, {Start: 1, End: 3, Text: "b"}}, "", 0, false); err == nil || !strings.Contains(err.Error(), "overlap") {
		t.Errorf("overlap: err = %v", err)
	}
	if _, _, err := SubtitleVisemeCues([]SubtitleCue{{Start: 0, End: 2, Text: "♪ ♪"}}, "", 0, false); err == nil {
		t.Error("no words: no error")
	}

	// Other languages read through TextToVisemesLang.
	cues, _, err = SubtitleVisemeCues([]SubtitleCue{{Start: 0.5, End: 1.5, Text: "こんにちは"}}, "ja", 0, false)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := spoken(cues), parseVisemes(t, "KK OH NN NN IH CH IH AA"); !slices.Equal(got, want) {
		t.Errorf("ja subtitle = %v, want %v", got, want)
	}
}

// closing is the time of the silence after the last spoken viseme.
func closing(t *testing.T, cues []VisemeCue) float64 {
	t.Helper()
	for i := len(cues) - 1; i > 0; i-- {
		if cues[i].Viseme != VisemeSIL {
			if i+1 == len(cues) {
				t.Fatalf("no silence after the last viseme: %v", cues)
			}
			return cues[i+1].Time
		}
	}
	t.Fatalf("no spoken visemes: %v", cues)
	return 0
}

func TestSubtitleVisemeCuesStretchCap(t *testing.T) {
	const line = "ni3 hao3, peng2you3 men."
	natural, _, err := TextToVisemesLang(line, "zh", 0)
	if err != nil {
		t.Fatal(err)
	}
	d := closing(t, natural)
	if d < 0.9 || d > 1.3 {
		t.Fatalf("natural duration %v, want about 1 s", d)
	}
	sub := func(start, end float64, fill bool) []VisemeCue {
		t.Helper()
		cues, _, err := SubtitleVisemeCues([]SubtitleCue{{Start: start, End: end, Text: line}}, "zh", 0, fill)
		if err != nil {
			t.Fatal(err)
		}
		return cues
	}

	// A 10 s cue speaks the line at about its natural rate, from the cue's start, and rests for the rest.
	long := sub(2, 12, false)
	if got, want := closing(t, long), 2+d*MaxLipSubtitleStretch; math.Abs(got-want) > 1e-5 || got > 3.6 {
		t.Errorf("10 s cue closes at %v, want %v", got, want)
	}
	if long[1].Time < 2 || !slices.Equal(spoken(long), spoken(natural)) {
		t.Errorf("10 s cue = %v", long)
	}
	if last := long[len(long)-1]; last.Viseme != VisemeSIL || last.Time > 4 {
		t.Errorf("10 s cue ends with %+v, want the mouth at rest", last)
	}
	// Two runs agree.
	if again := sub(2, 12, false); !slices.Equal(again, long) {
		t.Error("two runs differ")
	}

	// -subtitle-fill stretches it over the whole cue.
	if got := closing(t, sub(2, 12, true)); math.Abs(got-12) > 1e-5 {
		t.Errorf("filled 10 s cue closes at %v, want 12", got)
	}
	// Within the stretch limit the line still fills its cue.
	if got := closing(t, sub(2, 2+d*1.1, false)); math.Abs(got-(2+d*1.1)) > 1e-5 {
		t.Errorf("slightly long cue closes at %v, want its end %v", got, 2+d*1.1)
	}
	// A cue shorter than the line compresses it to close on its end.
	short := sub(2, 2.5, false)
	if got := closing(t, short); math.Abs(got-2.5) > 1e-5 {
		t.Errorf("0.5 s cue closes at %v, want 2.5", got)
	}
	for _, c := range short {
		if c.Viseme != VisemeSIL && (c.Time < 2 || c.Time > 2.5) {
			t.Errorf("viseme %+v outside the 0.5 s cue", c)
		}
	}
}

func TestLipSubtitlesFromTextRoundTrip(t *testing.T) {
	cues, err := TextToVisemes("Hello there, friend. How are you?", 150)
	if err != nil {
		t.Fatal(err)
	}
	duration := cues[len(cues)-1].Time
	subs := LipSubtitles(cues, duration, DefaultLipSubtitlePause)
	if len(subs) != 2 || subs[0].Text != "hello there friend" || subs[1].Text != "how are you" {
		t.Fatalf("subtitles = %+v", subs)
	}
	if subs[0].Start != cues[1].Time || subs[0].End >= subs[1].Start || subs[1].End <= subs[1].Start || subs[1].End > duration {
		t.Errorf("subtitle times = %+v", subs)
	}

	// Written out and read back, the subtitles time the same words.
	parsed, err := ParseSubtitles(FormatSRT(subs), "srt")
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := SubtitleVisemeCues(parsed, "", 150, false)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(spoken(again), spoken(cues)) {
		t.Errorf("visemes after the round trip differ:\n%v\n%v", spoken(again), spoken(cues))
	}
	if back := LipSubtitles(again, again[len(again)-1].Time, DefaultLipSubtitlePause); len(back) != 2 || back[0].Text != subs[0].Text || back[1].Text != subs[1].Text {
		t.Errorf("subtitles after the round trip = %+v", back)
	}

	// Visemes without words make no subtitles.
	if got := LipSubtitles([]VisemeCue{{Time: 0, Viseme: VisemeSIL}, {Time: 0.2, Viseme: VisemeAA}, {Time: 0.6, Viseme: VisemeSIL}}, 0.6, DefaultLipSubtitlePause); len(got) != 0 {
		t.Errorf("wordless subtitles = %+v", got)
	}
}
