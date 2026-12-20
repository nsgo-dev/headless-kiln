package mediaaudioprep

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

func readTable(t *testing.T, name string) *CaptionTable {
	t.Helper()
	p := filepath.Join("testdata", name)
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	tbl, err := ParseCaptionTable(p, data)
	if err != nil {
		t.Fatal(err)
	}
	return tbl
}

// TestCaptionTableFormats reads the same table as YAML and as CSV, to the same entries on their own lines.
func TestCaptionTableFormats(t *testing.T) {
	y, c := readTable(t, "sfx.captions.yaml"), readTable(t, "sfx.captions.csv")
	if len(y.Captions) != 4 || len(c.Captions) != 4 {
		t.Fatalf("entries %d and %d, want 4", len(y.Captions), len(c.Captions))
	}
	for i := range y.Captions {
		a, b := y.Captions[i], c.Captions[i]
		if a.Sound != b.Sound || a.Text != b.Text || a.Kind != b.Kind || a.Interval != b.Interval || a.IntervalSet != b.IntervalSet || a.Key != b.Key {
			t.Errorf("entry %d: yaml %+v, csv %+v", i, a, b)
		}
		if a.Line != i+3 || b.Line != i+3 {
			t.Errorf("entry %d on lines %d and %d, want %d", i, a.Line, b.Line, i+3)
		}
	}
	if e := y.Captions[0]; e.Interval != time.Second || !e.IntervalSet || e.Column != 5 {
		t.Errorf("footsteps entry %+v", e)
	}
	if e := y.Captions[1]; e.Key != "sfx.door.creak" || e.IntervalSet {
		t.Errorf("door entry %+v", e)
	}
}

func TestCaptionTableErrors(t *testing.T) {
	for _, tc := range []struct {
		file, data, want string
	}{
		{"a.yaml", "captions:\n  - {sound: a, text: x, colour: red}\n", `a.yaml:2:25: unknown key "colour"`},
		{"a.yaml", "captions:\n  - {sound: a}\n", `a.yaml:2:5: sound "a" needs caption text`},
		{"a.yaml", "captions:\n  - {sound: a, text: x, kind: speech}\n", `kind must be sfx, important, music, chatter, got "speech"`},
		{"a.yaml", "captions:\n  - {sound: a, text: x, minInterval: soon}\n", `minInterval must be a duration`},
		{"a.yaml", "captions:\n  - {sound: a, text: x, minInterval: -1s}\n", `minInterval must be a duration`},
		{"a.yaml", "captions:\n  - {sound: a, text: x}\n  - {sound: A, text: y}\n", `a.yaml:3:5: sound "A" repeats the entry at line 2`},
		{"a.yaml", "captions:\n  - {sound: \"a[\", text: x}\n", `not a valid glob`},
		{"a.yaml", "captions:\n  - {sound: a, text: \"x\\ny\"}\n", `must be one line`},
		{"a.yaml", "captions:\n  - {sound: a, text: x, key: \" k\"}\n", `surrounding spaces`},
		{"a.yaml", "captions:\n  - {sound: a, text: [x]}\n", `text must be a string`},
		{"a.yaml", "sounds: []\n", `unknown key "sounds"`},
		{"a.yaml", "captions: []\n", `lists no caption`},
		{"a.yaml", "", `the file is empty`},
		{"a.csv", "sound,caption\n", `a.csv:1: unknown column "caption"`},
		{"a.csv", "sound,kind\n", `the header has no text column`},
		{"a.csv", "sound,text\na,x,extra\n", `a.csv:2: the row has 3 columns`},
		{"a.csv", "sound,text\n\"a,x\n", `a.csv:2`},
		{"a.txt", "x", `unknown captions table format`},
	} {
		_, err := ParseCaptionTable(tc.file, []byte(tc.data))
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%q: error %v, want %q", tc.data, err, tc.want)
		}
	}
}

// TestCaptionTableMatch prefers an exact name to a glob, and the first glob to a later one, ignoring case.
func TestCaptionTableMatch(t *testing.T) {
	tbl, err := ParseCaptionTable("t.yaml", []byte("captions:\n  - {sound: door_*, text: \"[door]\"}\n  - {sound: door_creak, text: \"[door creaks]\"}\n  - {sound: \"*\", text: \"[sound]\"}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]int{"door_creak": 1, "Door_Creak": 1, "door_slam": 0, "rain": 2} {
		if i, ok := tbl.Match(name); !ok || i != want {
			t.Errorf("Match(%q) = %d, %v, want %d", name, i, ok, want)
		}
	}
	var none *CaptionTable
	if _, ok := none.Match("x"); ok {
		t.Error("a nil table matched")
	}
}

func TestCaptionWords(t *testing.T) {
	for name, want := range map[string][]string{
		"footstep_01":         {"footstep"},
		"DoorCreak-v2":        {"door", "creak"},
		"sfx_metal_clang_03b": {"metal", "clang"},
		"HTTPServerHum":       {"http", "server", "hum"},
		"amb wind loop":       {"amb", "wind"},
		"001":                 nil,
	} {
		if got := captionWords(name); !slices.Equal(got, want) {
			t.Errorf("captionWords(%q) = %q, want %q", name, got, want)
		}
	}
}

// TestDeriveCaption holds the name rules, the kind a loud one-shot gets and the repeat interval each kind of clip gets.
func TestDeriveCaption(t *testing.T) {
	quiet := math.Inf(-1)
	for _, tc := range []struct {
		f        ClipFacts
		text     string
		kind     string
		interval time.Duration
	}{
		{ClipFacts{Name: "footstep_03", Seconds: 0.3, LUFS: -20}, "[footsteps]", CaptionSFX, time.Second},
		{ClipFacts{Name: "DoorCreak", Seconds: 1.2, LUFS: -24}, "[door creaks]", CaptionSFX, 2400 * time.Millisecond},
		{ClipFacts{Name: "door_slam", Seconds: 0.2, LUFS: -24}, "[door slams]", CaptionSFX, 500 * time.Millisecond},
		{ClipFacts{Name: "grenade_explosion", Seconds: 2.5, LUFS: -30}, "[explosion]", CaptionImportant, 3 * time.Second},
		{ClipFacts{Name: "mus_theme", Seconds: 40, LUFS: -16, Loop: true, LoopSeconds: 38.21}, "[music]", CaptionMusic, 38300 * time.Millisecond},
		{ClipFacts{Name: "amb_wind_loop", Seconds: 4, LUFS: -30, Loop: true, LoopSeconds: 0.4}, "[wind howling]", CaptionSFX, time.Second},
		{ClipFacts{Name: "metal_clang_02", Seconds: 0.62, LUFS: -18}, "[metal clang]", CaptionSFX, 1250 * time.Millisecond},
		// A loud short hit with no rule is important; a silent one is not.
		{ClipFacts{Name: "impact", Seconds: 0.4, LUFS: -9}, "[impact]", CaptionImportant, 800 * time.Millisecond},
		{ClipFacts{Name: "impact", Seconds: 0.4, LUFS: quiet}, "[impact]", CaptionSFX, 800 * time.Millisecond},
		// A rule's kind is not overridden by loudness.
		{ClipFacts{Name: "crowd_murmur", Seconds: 0.4, LUFS: -6}, "[indistinct chatter]", CaptionChatter, 800 * time.Millisecond},
	} {
		c, ok := DeriveCaption(tc.f)
		if !ok || c.Text != tc.text || c.Kind != tc.kind || c.MinInterval != tc.interval || !c.Derived() || c.Entry != -1 {
			t.Errorf("DeriveCaption(%+v) = %+v, %v, want %s %s %v", tc.f, c, ok, tc.text, tc.kind, tc.interval)
		}
		if c.Key != CaptionKey(tc.text, tc.f.Name) {
			t.Errorf("%s: key %q", tc.f.Name, c.Key)
		}
	}
	if c, ok := DeriveCaption(ClipFacts{Name: "001_02"}); ok {
		t.Errorf("a name without words derived %+v", c)
	}
}

func TestCaptionKey(t *testing.T) {
	for _, tc := range []struct{ text, name, want string }{
		{"[footsteps]", "footstep_01", "captions.footsteps"},
		{"[Door creaks]", "x", "captions.door_creaks"},
		{"[...]", "Big Bell", "captions.big_bell"},
		{"!!", "__", "captions.sound"},
		{"[Glocke läutet]", "x", "captions.glocke_läutet"},
	} {
		if got := CaptionKey(tc.text, tc.name); got != tc.want {
			t.Errorf("CaptionKey(%q, %q) = %q, want %q", tc.text, tc.name, got, tc.want)
		}
	}
	// Equal texts share a key, so the variants of one sound translate and debounce together.
	a, _ := DeriveCaption(ClipFacts{Name: "footstep_01", Seconds: 0.3, LUFS: -20})
	b, _ := DeriveCaption(ClipFacts{Name: "Footsteps-Grass-07", Seconds: 0.3, LUFS: -20})
	if a.Key != b.Key {
		t.Errorf("keys %q and %q, want one", a.Key, b.Key)
	}
}

func TestReadingTime(t *testing.T) {
	if n := CaptionWords("[door creaks open slowly]"); n != 4 {
		t.Errorf("words = %d, want 4", n)
	}
	if n := CaptionWords("[ ]"); n != 0 {
		t.Errorf("words of an empty caption = %d", n)
	}
	if d := ReadingTime("[a b c d]", 160); d != 1500*time.Millisecond {
		t.Errorf("reading time = %v, want 1.5s", d)
	}
}

func codesOf(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code)
	}
	return out
}

// TestCheckCaptions reports each finding once, on the table line for table captions and on the clip's input otherwise.
func TestCheckCaptions(t *testing.T) {
	tbl := readTable(t, "sfx.captions.yaml")
	entry := func(i int, name string) *Caption {
		c := FromEntry(tbl.Captions[i], i, name)
		return &c
	}
	derived := func(f ClipFacts) *Caption {
		c, ok := DeriveCaption(f)
		if !ok {
			t.Fatalf("no caption for %s", f.Name)
		}
		return &c
	}
	long := Caption{Key: "captions.long", Text: "[a heavy wooden door creaks open slowly]", Kind: CaptionSFX, Source: CaptionFromTable, Entry: 1}
	clash := Caption{Key: "captions.footsteps", Text: "[steps]", Kind: CaptionSFX, Source: CaptionFromDerived, Entry: -1, MinInterval: time.Second}
	noInterval := Caption{Key: "captions.hum", Text: "[hum]", Kind: CaptionSFX, Source: CaptionFromSound, Entry: -1}
	clips := []CaptionCheck{
		{Facts: ClipFacts{Name: "footstep_01", Input: "in/footstep_01.wav", Seconds: 0.3}, Caption: entry(0, "footstep_01")},
		{Facts: ClipFacts{Name: "footstep_02", Input: "in/footstep_02.wav", Seconds: 0.3}, Caption: entry(0, "footstep_02")},
		{Facts: ClipFacts{Name: "door_creak", Input: "in/door_creak.wav", Seconds: 1.2}, Caption: &long},
		{Facts: ClipFacts{Name: "steps", Input: "in/steps.wav", Seconds: 0.3}, Caption: &clash},
		{Facts: ClipFacts{Name: "hum", Input: "in/hum.wav", Seconds: 4, Loop: true, LoopSeconds: 3.5}, Caption: &noInterval},
		{Facts: ClipFacts{Name: "metal_clang", Input: "in/metal_clang.wav", Seconds: 0.5, LUFS: -20}, Caption: derived(ClipFacts{Name: "metal_clang", Seconds: 0.5, LUFS: -20})},
		{Facts: ClipFacts{Name: "007", Input: "in/007.wav", Seconds: 0.5}},
	}
	ds := CheckCaptions(clips, tbl, DefaultCaptionWPM)
	want := []string{diag.CodeCaptionTooLong, diag.CodeCaptionDuplicateKey, diag.CodeCaptionLoopInterval, diag.CodeCaptionDerived, diag.CodeCaptionMissing, diag.CodeCaptionUnused, diag.CodeCaptionUnused}
	// steps' caption is derived too, so it is flagged for review before its key clash.
	want = slices.Insert(want, 1, diag.CodeCaptionDerived)
	if got := codesOf(ds); !slices.Equal(got, want) {
		t.Fatalf("codes %q, want %q\n%v", got, want, ds)
	}
	tooLong := ds[0]
	if tooLong.File != filepath.Join("testdata", "sfx.captions.yaml") || tooLong.Line != 4 || tooLong.Object != "door_creak" || tooLong.Severity != diag.Warning || !strings.Contains(tooLong.Message, "7 words, 2.6 s to read at 160 words per minute, but the sound lasts 1.20 s") || !strings.Contains(tooLong.Fix, "3 words or fewer") {
		t.Errorf("too long: %+v", tooLong)
	}
	if d := ds[2]; d.Severity != diag.Error || d.File != "in/steps.wav" || d.Line != 0 || !strings.Contains(d.Message, `sound "footstep_01" gave it "[footsteps]"`) {
		t.Errorf("duplicate key: %+v", d)
	}
	if d := ds[3]; d.File != "in/hum.wav" || !strings.Contains(d.Fix, "3.5 s") {
		t.Errorf("loop interval: %+v", d)
	}
	if d := ds[5]; d.Object != "007" || d.Severity != diag.Warning {
		t.Errorf("missing: %+v", d)
	}
	if d := ds[6]; d.Line != 5 || !strings.Contains(d.Message, `"alarm"`) {
		t.Errorf("unused: %+v", d)
	}

	// At the guideline's faster 180 words per minute the same caption still does not fit; the one-second floor lets a short caption on a click through.
	if ds := CheckCaptions([]CaptionCheck{{Facts: ClipFacts{Name: "click", Seconds: 0.05}, Caption: &Caption{Key: "k", Text: "[mouse click]", Kind: CaptionSFX, Source: CaptionFromDerived}}}, nil, 180); slices.Contains(codesOf(ds), diag.CodeCaptionTooLong) {
		t.Errorf("a two-word caption on a click is too long: %v", ds)
	}
	// A loop's caption has no reading budget: the sound lasts until stopped.
	if ds := CheckCaptions([]CaptionCheck{{Facts: ClipFacts{Name: "hum", Seconds: 0.5, Loop: true, LoopSeconds: 0.5}, Caption: &long}}, tbl, 160); slices.Contains(codesOf(ds), diag.CodeCaptionTooLong) {
		t.Errorf("a loop's caption was checked for reading time: %v", ds)
	}
}
