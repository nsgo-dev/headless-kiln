package cmda

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/localize"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/nsgo-game/pkg/a11y"
	"github.com/nsgo-dev/nsgo-game/pkg/l10n"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// captionTone writes a mono 44.1 kHz sine of seconds at amp, looping over the whole clip when loop is set.
func captionTone(t *testing.T, path string, seconds, freq, amp float64, loop bool) {
	t.Helper()
	const rate = 44100
	n := int(seconds * rate)
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 1, Samples: make([]float64, n)}
	for i := range buf.Samples {
		buf.Samples[i] = amp * math.Sin(2*math.Pi*freq*float64(i)/rate)
	}
	if loop {
		buf.Loop = &audioconv.Loop{Start: 0, End: n}
	}
	if err := audioconv.WriteWAVFile(path, buf); err != nil {
		t.Fatal(err)
	}
}

const captionTableYAML = `captions:
  - {sound: footstep_*, text: "[footsteps]", minInterval: 1s}
  - {sound: amb_*, text: "[wind howling]"}
  - {sound: alarm, text: "[alarm blaring]", kind: important}
`

// captionProject writes a project root with raw sounds in raw/, a captions table and a localize table that already translates the door's caption.
func captionProject(t *testing.T) (root, table, merge string) {
	t.Helper()
	root = t.TempDir()
	raw := filepath.Join(root, "raw")
	if err := os.MkdirAll(raw, 0o755); err != nil {
		t.Fatal(err)
	}
	captionTone(t, filepath.Join(raw, "footstep_01.wav"), 0.3, 200, 0.2, false)
	captionTone(t, filepath.Join(raw, "footstep_02.wav"), 0.3, 220, 0.2, false)
	captionTone(t, filepath.Join(raw, "door_creak.wav"), 1.2, 300, 0.1, false)
	captionTone(t, filepath.Join(raw, "amb_wind.wav"), 2, 110, 0.05, true)
	captionTone(t, filepath.Join(raw, "impact.wav"), 0.4, 80, 0.95, false)
	captionTone(t, filepath.Join(raw, "007.wav"), 0.5, 440, 0.1, false)
	table = filepath.Join(root, "sfx.captions.yaml")
	if err := os.WriteFile(table, []byte(captionTableYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	merge = filepath.Join(root, "strings.csv")
	if err := os.WriteFile(merge, []byte("key,en,de\nmenu.play,Play,Spielen\ncaptions.door_creaks,[door groans],[Tür knarrt]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, table, merge
}

func runAudiopackCode(t *testing.T, args ...string) (int, audiopackResult, string) {
	t.Helper()
	var out, errBuf bytes.Buffer
	code := Run(append([]string{"audiopack"}, append(args, "-json")...), bytes.NewReader(nil), &out, &errBuf)
	var doc audiopackResult
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("decode json: %v\n%s\n%s", err, out.String(), errBuf.String())
	}
	return code, doc, errBuf.String()
}

func clipByName(t *testing.T, doc audiopackResult, name string) audiopackClip {
	t.Helper()
	for _, c := range doc.Clips {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no clip %s", name)
	return audiopackClip{}
}

// TestAudiopackCaptions packs a project's sounds with -captions and loads what it writes as NSGo Game does: each .sound.yaml through resource.ParseAs, the string table through an l10n catalog, and a played caption through a11y's caption emitter.
func TestAudiopackCaptions(t *testing.T) {
	root, table, merge := captionProject(t)
	out := filepath.Join(root, "audio", "sfx")
	args := []string{filepath.Join(root, "raw"), "-o", out, "-captions", "-captions-table", table, "-captions-root", root, "-captions-merge", merge}
	doc := runAudiopack(t, args...)

	if doc.Captions == nil || doc.Captions.Derived != 2 || doc.Captions.Missing != 1 || doc.Captions.Strings != filepath.Join(out, "captions.en.yaml") || doc.Captions.Merged != merge {
		t.Fatalf("captions summary %+v", doc.Captions)
	}
	want := map[string]audiopackCaption{
		"footstep_01": {Key: "captions.footsteps", Text: "[footsteps]", Kind: "sfx", MinIntervalMs: 1000, Source: "table", Entry: table + ":2"},
		"footstep_02": {Key: "captions.footsteps", Text: "[footsteps]", Kind: "sfx", MinIntervalMs: 1000, Source: "table", Entry: table + ":2"},
		"amb_wind":    {Key: "captions.wind_howling", Text: "[wind howling]", Kind: "sfx", Source: "table", Entry: table + ":3"},
		// The localize table already holds a writer's text for the derived key, which wins over the derived [door creaks].
		"door_creak": {Key: "captions.door_creaks", Text: "[door groans]", Kind: "sfx", MinIntervalMs: 2400, Source: "derived", Derived: true},
		"impact":     {Key: "captions.impact", Text: "[impact]", Kind: "important", MinIntervalMs: 800, Source: "derived", Derived: true},
	}
	for name, w := range want {
		c := clipByName(t, doc, name)
		w.File = filepath.Join(out, name+".sound.yaml")
		if c.Caption == nil || *c.Caption != w {
			t.Errorf("%s caption %+v, want %+v", name, c.Caption, w)
		}
	}
	if c := clipByName(t, doc, "007"); c.Caption != nil {
		t.Errorf("007 got caption %+v", c.Caption)
	}
	var codes []string
	for _, d := range doc.Diagnostics {
		codes = append(codes, d.Code+":"+d.Object)
	}
	wantCodes := []string{"caption-loop-interval:amb_wind", "caption-derived:door_creak", "caption-derived:impact", "caption-missing:007", "caption-unused:"}
	slices.Sort(codes)
	slices.Sort(wantCodes)
	if !slices.Equal(codes, wantCodes) {
		t.Errorf("diagnostics %q, want %q", codes, wantCodes)
	}

	stringsData, err := os.ReadFile(doc.Captions.Strings)
	if err != nil {
		t.Fatal(err)
	}
	cat := l10n.NewCatalog("en")
	if err := cat.LoadYAML(stringsData); err != nil {
		t.Fatalf("NSGo Game does not load %s: %v\n%s", doc.Captions.Strings, err, stringsData)
	}
	for name, w := range want {
		data, err := os.ReadFile(filepath.Join(out, name+".sound.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		res, err := resource.ParseAs[*resource.Sound](data)
		if err != nil {
			t.Fatalf("%s.sound.yaml does not load: %v\n%s", name, err, data)
		}
		if len(res.Variants) != 1 || res.Variants[0].Source != "audio/sfx/"+name+".wav" {
			t.Errorf("%s variants %+v", name, res.Variants)
		}
		got := res.Caption.SoundCaption()
		if got != (sound.Caption{Key: w.Key, Kind: sound.CaptionKind(w.Kind), MinInterval: time.Duration(w.MinIntervalMs) * time.Millisecond}) {
			t.Errorf("%s runtime caption %+v", name, got)
		}
		if derived := strings.Contains(string(data), "derived this caption"); derived != w.Derived {
			t.Errorf("%s review comment present %v, want %v:\n%s", name, derived, w.Derived, data)
		}
		// Played through the mixer's caption handler, the key resolves to the English text.
		track := &a11y.CaptionTrack{}
		em := &a11y.CaptionEmitter{Track: track, Catalog: cat, Locale: "en"}
		if em.EmitSound(sound.CaptionEvent{Caption: got}) == 0 {
			t.Fatalf("%s: the emitter showed nothing", name)
		}
		if a := track.Active(); len(a) != 1 || a[0].Text != w.Text {
			t.Errorf("%s shows %+v, want %q", name, a, w.Text)
		}
	}
	// A clip without a caption still gets its sound resource, with none.
	if data, err := os.ReadFile(filepath.Join(out, "007.sound.yaml")); err != nil {
		t.Fatal(err)
	} else if res, err := resource.ParseAs[*resource.Sound](data); err != nil || res.Caption != nil {
		t.Errorf("007.sound.yaml %v %+v", err, res)
	}

	mergedData, err := os.ReadFile(merge)
	if err != nil {
		t.Fatal(err)
	}
	merged, err := localize.ParseTable(merge, mergedData)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(merged.Locales, []string{"en", "de"}) || merged.Keys[0] != "menu.play" {
		t.Errorf("merged table %+v", merged)
	}
	for key, text := range map[string]string{"menu.play": "Play", "captions.footsteps": "[footsteps]", "captions.door_creaks": "[door groans]", "captions.impact": "[impact]", "captions.wind_howling": "[wind howling]"} {
		if s, _ := merged.Lookup("en", key); s != text {
			t.Errorf("merged %s = %q, want %q", key, s, text)
		}
	}
	if s, _ := merged.Lookup("de", "captions.door_creaks"); s != "[Tür knarrt]" {
		t.Errorf("the German translation became %q", s)
	}

	// A rerun reads back what it wrote and writes the same bytes.
	before := map[string][]byte{}
	entries, _ := os.ReadDir(out)
	for _, e := range entries {
		before[e.Name()], _ = os.ReadFile(filepath.Join(out, e.Name()))
	}
	before["strings.csv"] = mergedData
	again := runAudiopack(t, args...)
	for name, data := range before {
		p := filepath.Join(out, name)
		if name == "strings.csv" {
			p = merge
		}
		if now, _ := os.ReadFile(p); !bytes.Equal(now, data) {
			t.Errorf("%s changed on a rerun:\n%s\n---\n%s", name, data, now)
		}
	}
	if !slices.EqualFunc(again.Diagnostics, doc.Diagnostics, func(a, b diag.Diagnostic) bool { return a.Code == b.Code && a.Object == b.Object }) {
		t.Errorf("rerun diagnostics differ")
	}
}

// TestAudiopackCaptionsKeepSoundResource updates only the caption of a hand-written .sound.yaml, keeping its other keys and comments, and keeps a caption it already has when the table does not name the clip.
func TestAudiopackCaptionsKeepSoundResource(t *testing.T) {
	root := t.TempDir()
	captionTone(t, filepath.Join(root, "door_slam.wav"), 0.3, 200, 0.2, false)
	captionTone(t, filepath.Join(root, "bell.wav"), 0.3, 900, 0.2, false)
	out := filepath.Join(root, "out")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatal(err)
	}
	hand := "# the slam of the vault door\ntype: sound\nversion: 1\nbus: sfx\nvolume: [0.8, 1]\nvariants:\n  - source: sounds/door_slam.wav\n  - source: sounds/door_slam_2.wav\n    weight: 0.5\ncaption:\n  key: old.key\n"
	bell := "type: sound\nversion: 1\nvariants:\n  - source: sounds/bell.wav\ncaption:\n  key: sfx.bell\n  kind: important\n  minInterval: 2s\n"
	for name, data := range map[string]string{"door_slam": hand, "bell": bell} {
		if err := os.WriteFile(filepath.Join(out, name+".sound.yaml"), []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	table := filepath.Join(root, "t.csv")
	if err := os.WriteFile(table, []byte("sound,text,minInterval\ndoor_slam,[vault door slams],600ms\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	doc := runAudiopack(t, filepath.Join(root, "door_slam.wav"), filepath.Join(root, "bell.wav"), "-o", out, "-captions", "-captions-table", table, "-captions-root", root)
	data, err := os.ReadFile(filepath.Join(out, "door_slam.sound.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	res, err := resource.ParseAs[*resource.Sound](data)
	if err != nil {
		t.Fatal(err)
	}
	if res.Bus != "sfx" || res.Volume != [2]float32{0.8, 1} || len(res.Variants) != 2 || res.Variants[0].Source != "sounds/door_slam.wav" || !strings.HasPrefix(string(data), "# the slam of the vault door\n") {
		t.Errorf("the hand-written keys were not kept:\n%s", data)
	}
	if c := res.Caption.SoundCaption(); c != (sound.Caption{Key: "captions.vault_door_slams", Kind: sound.CaptionSFX, MinInterval: 600 * time.Millisecond}) {
		t.Errorf("door caption %+v", c)
	}
	b := clipByName(t, doc, "bell")
	if b.Caption == nil || b.Caption.Source != mediaaudioprep.CaptionFromSound || b.Caption.Key != "sfx.bell" || b.Caption.Kind != "important" || b.Caption.MinIntervalMs != 2000 {
		t.Errorf("bell caption %+v", b.Caption)
	}
	if now, _ := os.ReadFile(filepath.Join(out, "bell.sound.yaml")); string(now) != bell {
		t.Errorf("bell.sound.yaml was rewritten:\n%s", now)
	}
}

// TestAudiopackCaptionsDuplicateKey fails the run when two table entries give one key two texts.
func TestAudiopackCaptionsDuplicateKey(t *testing.T) {
	root := t.TempDir()
	captionTone(t, filepath.Join(root, "a.wav"), 0.3, 200, 0.2, false)
	captionTone(t, filepath.Join(root, "b.wav"), 0.3, 300, 0.2, false)
	table := filepath.Join(root, "t.yaml")
	if err := os.WriteFile(table, []byte("captions:\n  - {sound: a, text: \"[thud]\", key: k}\n  - {sound: b, text: \"[thump]\", key: k}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, doc, _ := runAudiopackCode(t, root, "-o", filepath.Join(root, "out"), "-captions", "-captions-table", table, "-captions-root", root)
	if code != ExitFailed || doc.OK {
		t.Fatalf("exit %d ok %v, want %d", code, doc.OK, ExitFailed)
	}
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeCaptionDuplicateKey || doc.Diagnostics[0].File != table || doc.Diagnostics[0].Line != 3 {
		t.Errorf("diagnostics %+v", doc.Diagnostics)
	}
}

// TestAudiopackCaptionsNoDerive leaves clips the table misses uncaptioned with -captions-derive=false.
func TestAudiopackCaptionsNoDerive(t *testing.T) {
	root := t.TempDir()
	captionTone(t, filepath.Join(root, "door_creak.wav"), 0.3, 200, 0.2, false)
	doc := runAudiopack(t, root, "-o", filepath.Join(root, "out"), "-captions", "-captions-derive=false", "-captions-root", root)
	if len(doc.Diagnostics) != 1 || doc.Diagnostics[0].Code != diag.CodeCaptionMissing || doc.Captions.Strings != "" {
		t.Errorf("diagnostics %+v, captions %+v", doc.Diagnostics, doc.Captions)
	}
	if _, err := os.Stat(filepath.Join(root, "out", "captions.en.yaml")); err == nil {
		t.Error("an empty string table was written")
	}
}

func TestAudiopackCaptionsUsage(t *testing.T) {
	root := t.TempDir()
	wav := filepath.Join(root, "door.wav")
	captionTone(t, wav, 0.3, 200, 0.2, false)
	out := filepath.Join(root, "out")
	other := filepath.Join(root, "other")
	if err := os.MkdirAll(other, 0o755); err != nil {
		t.Fatal(err)
	}
	bad := filepath.Join(root, "bad.yaml")
	if err := os.WriteFile(bad, []byte("captions:\n  - {sound: door}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{wav, "-o", out, "-captions-table", bad}, ExitUsage, "-captions-table needs -captions"},
		{[]string{wav, "-sprite", filepath.Join(root, "s.wav"), "-captions"}, ExitUsage, "-captions needs -o"},
		{[]string{wav, "-o", out, "-captions", "-captions-wpm", "0"}, ExitUsage, "-captions-wpm"},
		{[]string{wav, "-o", out, "-captions", "-captions-merge", filepath.Join(root, "s.po")}, ExitUsage, "-captions-merge takes a .csv"},
		{[]string{wav, "-o", out, "-captions", "-captions-root", filepath.Join(root, "nowhere")}, ExitFailed, "-captions-root: "},
		{[]string{wav, "-o", out, "-captions", "-captions-root", wav}, ExitUsage, "is not a directory"},
		{[]string{wav, "-o", out, "-captions", "-captions-root", other}, ExitUsage, "outside -captions-root"},
		{[]string{wav, "-o", out, "-captions", "-captions-table", bad, "-captions-root", root}, ExitFailed, `bad.yaml:2:5: sound "door" needs caption text`},
	} {
		if err := os.MkdirAll(out, 0o755); err != nil {
			t.Fatal(err)
		}
		code, doc, stderr := runAudiopackCode(t, tc.args...)
		if code != tc.code || !strings.Contains(doc.Error+stderr, tc.want) {
			t.Errorf("audiopack %v: exit %d, error %q %q, want %d and %q", tc.args, code, doc.Error, stderr, tc.code, tc.want)
		}
	}
}
