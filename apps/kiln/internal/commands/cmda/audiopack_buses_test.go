package cmda

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabuses"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

const busAcoustics = `{"enclosed": true, "rooms": [{"name": "hall", "volume": 600, "rt60": [1.9, 1.6, 1.1]}, {"name": "booth", "volume": 9, "rt60": [0.5, 0.45, 0.4]}]}`

// busProject writes raw clips sorted by folder and name, a clip in no group, and an acoustics report.
func busProject(t *testing.T) (root, report string) {
	t.Helper()
	root = t.TempDir()
	for _, d := range []string{"music", "sfx", "dialogue"} {
		if err := os.MkdirAll(filepath.Join(root, "raw", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	captionTone(t, filepath.Join(root, "raw", "music", "theme.wav"), 1.2, 220, 0.3, true)
	captionTone(t, filepath.Join(root, "raw", "sfx", "door.wav"), 0.6, 300, 0.4, false)
	captionTone(t, filepath.Join(root, "raw", "sfx", "amb_rain.wav"), 1, 900, 0.1, false)
	captionTone(t, filepath.Join(root, "raw", "dialogue", "intro.wav"), 0.8, 180, 0.5, false)
	captionTone(t, filepath.Join(root, "raw", "whoosh.wav"), 0.4, 600, 0.3, false)
	report = filepath.Join(root, "level.acoustics.json")
	if err := os.WriteFile(report, []byte(busAcoustics), 0o644); err != nil {
		t.Fatal(err)
	}
	return root, report
}

// TestAudiopackBuses packs a project with -buses and loads what it writes as NSGo Game does: the audio section through its game.yaml parser and each .sound.yaml, with its bus, through resource.ParseAs.
func TestAudiopackBuses(t *testing.T) {
	root, report := busProject(t)
	raw := filepath.Join(root, "raw")
	out := filepath.Join(root, "audio")
	buses := filepath.Join(root, "audio.yaml")
	args := []string{filepath.Join(raw, "music"), filepath.Join(raw, "sfx"), filepath.Join(raw, "dialogue"), filepath.Join(raw, "whoosh.wav"), "-lufs", "-16", "-o", out, "-captions", "-captions-root", root, "-buses", buses, "-acoustics", report}
	doc := runAudiopack(t, args...)

	b := doc.Buses
	if b == nil || b.File != buses {
		t.Fatalf("buses summary %+v", b)
	}
	var names []string
	for _, r := range b.Buses {
		names = append(names, r.Name)
	}
	// The folder sorts the clips, except amb_rain, whose name does not override its sfx folder.
	if want := []string{"music", "effects", "voice"}; !slices.Equal(names, want) {
		t.Errorf("buses %q, want %q", names, want)
	}
	if len(b.Duck) != 1 || b.Duck[0] != (audiopackDuck{Bus: "music", By: "voice", Amount: 0.645, AttackMs: 200, ReleaseMs: 800}) {
		t.Errorf("duck %+v", b.Duck)
	}
	// The hall and the booth are a large and a small room, so each gets a fully wet reverb bus of its own.
	if len(b.Reverbs) != 2 || b.Reverbs[0].Name != "reverb_small" || b.Reverbs[1].Name != "reverb_large" || b.Reverbs[1].Fit.Room != "hall" || b.Reverbs[1].Fit.Wet != mediabuses.ReverbWet {
		t.Errorf("reverbs %+v", b.Reverbs)
	}
	want := map[string]string{"theme": "music", "door": "effects", "amb_rain": "effects", "intro": "voice", "whoosh": ""}
	for name, bus := range want {
		c := clipByName(t, doc, name)
		if c.Bus != bus {
			t.Errorf("%s bus %q, want %q", name, c.Bus, bus)
		}
		p := filepath.Join(out, name+".sound.yaml")
		data, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		snd, err := resource.ParseAs[*resource.Sound](data)
		if err != nil {
			t.Fatalf("%s: %v\n%s", p, err, data)
		}
		if snd.Bus != bus || snd.Caption == nil {
			t.Errorf("%s: bus %q caption %+v, want bus %q and its caption", p, snd.Bus, snd.Caption, bus)
		}
		if (c.SoundFile != "") != (bus != "") {
			t.Errorf("%s sound file %q", name, c.SoundFile)
		}
	}
	var busCodes []string
	for _, d := range doc.Diagnostics {
		if strings.HasPrefix(d.Code, "audio-bus-") {
			busCodes = append(busCodes, d.Code+":"+d.Object)
		}
	}
	slices.Sort(busCodes)
	// The booth decays faster than the reverb can.
	if !slices.Equal(busCodes, []string{"audio-bus-effect-range:reverb_small", "audio-bus-unassigned:whoosh"}) {
		t.Errorf("bus diagnostics %q", busCodes)
	}

	data, err := os.ReadFile(buses)
	if err != nil {
		t.Fatal(err)
	}
	f, err := mediabuses.Check(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	// The effects bus has no insert reverb; the reverb buses follow the groups'.
	if len(f.Audio.Buses) != 5 || *f.Audio.Buses[2].Volume != 1 || len(f.Audio.Buses[1].Effects) != 0 {
		t.Errorf("parsed audio %+v", f.Audio)
	}
	for i, r := range b.Reverbs {
		bus := f.Audio.Buses[3+i]
		if bus.Name != r.Name || len(bus.Effects) != 1 || *bus.Effects[0].Reverb != (project.Reverb{RoomSize: r.Fit.RoomSize, Damping: r.Fit.Damping, Wet: 1}) {
			t.Errorf("bus %+v, want %s with its fitted reverb %+v", bus, r.Name, r.Fit)
		}
	}

	// A second run writes the same bytes and leaves the bus it set.
	sound := filepath.Join(out, "theme.sound.yaml")
	before, _ := os.ReadFile(sound)
	runAudiopack(t, args...)
	again, _ := os.ReadFile(buses)
	after, _ := os.ReadFile(sound)
	if !bytes.Equal(again, data) || !bytes.Equal(after, before) {
		t.Errorf("a rerun changed the output:\n%s\n%s", again, after)
	}
}

func TestAudiopackBusesDiagnostics(t *testing.T) {
	root, report := busProject(t)
	raw := filepath.Join(root, "raw")
	buses := filepath.Join(root, "audio.yaml")
	// Without -lufs the effects differ by 12 LU, the voice has no music to duck, and the booth decays faster than the reverb can.
	code, doc, stderr := runAudiopackCode(t, filepath.Join(raw, "sfx"), filepath.Join(raw, "dialogue"), "-buses", buses, "-acoustics", report, "-acoustics-room", "booth")
	if code != ExitOK || doc.Buses == nil {
		t.Fatalf("exit %d %s %+v", code, stderr, doc)
	}
	var got []string
	for _, d := range doc.Diagnostics {
		got = append(got, d.Code+":"+d.Object)
		if d.Code == "audio-bus-effect-range" && (d.File != buses || d.Line == 0) {
			t.Errorf("effect range finding not placed in %s: %+v", buses, d)
		}
	}
	slices.Sort(got)
	if want := []string{"audio-bus-effect-range:reverb", "audio-bus-no-duck:voice", "audio-bus-spread:effects"}; !slices.Equal(got, want) {
		t.Errorf("diagnostics %q, want %q", got, want)
	}
}

func TestAudiopackBusesUsage(t *testing.T) {
	root, report := busProject(t)
	wav := filepath.Join(root, "raw", "sfx", "door.wav")
	buses := filepath.Join(root, "audio.yaml")
	notReport := filepath.Join(root, "other.json")
	if err := os.WriteFile(notReport, []byte(`{"rooms": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{wav, "-o", root, "-acoustics", report}, "-acoustics needs -buses"},
		{[]string{wav, "-o", root, "-acoustics-room", "hall"}, "-acoustics-room needs -buses"},
		{[]string{wav, "-buses", buses, "-acoustics-room", "hall"}, "-acoustics-room needs -acoustics"},
		{[]string{wav, "-buses", filepath.Join(root, "audio.json")}, "-buses must end in .yaml"},
		{[]string{wav, "-buses", buses, "-acoustics", notReport}, "not a kiln acoustics report"},
		{[]string{wav, "-buses", buses, "-acoustics", report, "-acoustics-room", "attic"}, "its rooms are hall, booth"},
	} {
		code, doc, stderr := runAudiopackCode(t, tc.args...)
		if code != ExitUsage || !strings.Contains(doc.Error+stderr, tc.want) {
			t.Errorf("audiopack %v: exit %d, error %q %q, want usage and %q", tc.args, code, doc.Error, stderr, tc.want)
		}
	}
}
