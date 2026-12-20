package mediabuses

import (
	"bytes"
	"math"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/project"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestGroupOf(t *testing.T) {
	for _, tc := range []struct {
		path, group, rule string
	}{
		{"raw/music/title.wav", Music, "folder music"},
		{"raw/BGM/title.wav", Music, "folder BGM"},
		{"audio/sound_effects/door.wav", Effects, "folder sound_effects"},
		{"vo/act1/intro_01.wav", Voice, "folder vo"},
		{"raw/act1/vo_intro_01.wav", Voice, "name vo"},
		{"raw/Amb-Forest.wav", Ambience, "name amb"},
		{"ui/click.wav", UI, "folder ui"},
		// The folder wins over the name, and the nearer folder over the one above.
		{"sfx/mus_box.wav", Effects, "folder sfx"},
		{"music/ui/stinger.wav", UI, "folder ui"},
		// Only the first word of a name counts, so a music box is not music.
		{"raw/box_music.wav", "", ""},
		{"a/b/music/c/d/x.wav", "", ""},
		{"x.wav", "", ""},
	} {
		g, rule, ok := GroupOf(filepath.FromSlash(tc.path))
		if g != tc.group || rule != tc.rule || ok != (tc.group != "") {
			t.Errorf("GroupOf(%s) = %q, %q, %v; want %q, %q", tc.path, g, rule, ok, tc.group, tc.rule)
		}
	}
}

// mix is one clip per group, each at -16 LUFS as audiopack -lufs -16 leaves them, with a second music clip and a clip in no group.
func mix() []Clip {
	return []Clip{
		{Name: "mus_title", Input: "raw/mus_title.wav", LUFS: -16, Rate: 48000},
		{Name: "mus_boss", Input: "raw/mus_boss.wav", LUFS: -16.4, Rate: 48000},
		{Name: "door", Input: "raw/sfx/door.wav", LUFS: -16, Rate: 48000},
		{Name: "vo_intro", Input: "raw/vo_intro.wav", LUFS: -16, Rate: 48000},
		{Name: "amb_rain", Input: "raw/amb_rain.wav", LUFS: -16, Rate: 48000},
		{Name: "ui_click", Input: "raw/ui_click.wav", LUFS: -16, Rate: 48000},
		{Name: "whoosh", Input: "raw/whoosh.wav", LUFS: -16, Rate: 48000},
	}
}

func hall() *Acoustics {
	return &Acoustics{File: "level.acoustics.json", Enclosed: true, Rooms: []Room{
		{Name: "closet", Volume: 8, RT60: [3]float64{0.5, 0.4, 0.3}},
		{Name: "hall", Volume: 900, RT60: [3]float64{2.2, 1.8, 1.2}},
	}}
}

func codes(ds []diag.Diagnostic) []string {
	var out []string
	for _, d := range ds {
		out = append(out, d.Code+":"+d.Object)
	}
	slices.Sort(out)
	return out
}

func TestBuildLevels(t *testing.T) {
	l, err := Build(mix(), Options{Acoustics: hall()})
	if err != nil {
		t.Fatal(err)
	}
	// Equal loudness everywhere: each volume is the group's level under voice's, and music's median of -16.2 LUFS raises it by 0.2 dB.
	want := map[string]float32{Music: 0.407, Effects: 0.708, Voice: 1, Ambience: 0.251, UI: 0.501}
	var names []string
	for _, b := range l.Audio.Buses {
		names = append(names, b.Name)
		if b.Volume == nil || *b.Volume != want[b.Name] {
			t.Errorf("bus %s volume %v, want %v", b.Name, b.Volume, want[b.Name])
		}
	}
	if !slices.Equal(names, Groups) {
		t.Errorf("buses %q, want %q", names, Groups)
	}
	wantDuck := []project.BusDuck{
		{Bus: Music, By: Voice, Amount: 0.645, Attack: DuckAttack, Release: DuckRelease},
		{Bus: Ambience, By: Voice, Amount: 0.499, Attack: DuckAttack, Release: DuckRelease},
	}
	if !reflect.DeepEqual(l.Audio.Duck, wantDuck) {
		t.Errorf("duck %+v, want %+v", l.Audio.Duck, wantDuck)
	}
	if l.Assign["whoosh"] != "" || l.Assign["door"] != Effects || l.Rules["door"] != "folder sfx" {
		t.Errorf("assign %v rules %v", l.Assign, l.Rules)
	}
	if r := l.Reverb; r == nil || r.Room != "hall" || len(r.Clamped) != 0 {
		t.Fatalf("reverb %+v, want the hall unclamped", r)
	}
	if got := codes(l.Diagnostics); !slices.Equal(got, []string{"audio-bus-unassigned:whoosh"}) {
		t.Errorf("diagnostics %q", got)
	}
}

// TestBusesRoundTrip loads the written section with NSGo Game's game.yaml parser and validator and applies it to a headless sound.Mixer with File.ConfigureMixer, as a game does: each bus's volume, the ducking rules and the reverb land as written.
func TestBusesRoundTrip(t *testing.T) {
	l, err := Build(mix(), Options{Acoustics: hall()})
	if err != nil {
		t.Fatal(err)
	}
	data, err := Encode(&l.Audio)
	if err != nil {
		t.Fatal(err)
	}
	f, err := Check(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !reflect.DeepEqual(*f.Audio, l.Audio) {
		t.Fatalf("parsed %+v, want %+v", *f.Audio, l.Audio)
	}
	again, err := Encode(f.Audio)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again, data) {
		t.Fatalf("encoding the parsed section changed it:\n%s\nwant\n%s", again, data)
	}

	var m *sound.Mixer
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		m = sound.NewMixer(cx, "sound")
		f.ConfigureMixer(m)
		return core.View{}
	})
	for _, b := range l.Audio.Buses {
		if got := m.Volume(b.Name); got != *b.Volume {
			t.Errorf("mixer volume of %s = %v, want %v", b.Name, got, *b.Volume)
		}
	}
	if got := m.Volume("unknown"); got != 1 {
		t.Errorf("a bus the section does not name plays at %v", got)
	}
	var rules []sound.BusDuckRule
	for _, d := range l.Audio.Duck {
		rules = append(rules, d.Rule())
	}
	if got := m.BusDucking(); !reflect.DeepEqual(got, rules) || len(got) != 2 {
		t.Errorf("mixer ducking %+v, want %+v", got, rules)
	}
	chain := m.GroupEffects(Effects)
	if len(chain) != 1 || chain[0] != sound.Reverb(l.Reverb.RoomSize, l.Reverb.Damping, l.Reverb.Wet) {
		t.Errorf("effects chain %#v, want the fitted reverb %+v", chain, l.Reverb)
	}
	for _, g := range []string{Music, Voice, Ambience, UI} {
		if n := len(m.GroupEffects(g)); n != 0 {
			t.Errorf("bus %s has %d effects", g, n)
		}
	}
}

func TestBusesDeterministic(t *testing.T) {
	encode := func(clips []Clip) []byte {
		l, err := Build(clips, Options{Acoustics: hall()})
		if err != nil {
			t.Fatal(err)
		}
		data, err := Encode(&l.Audio)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	first := encode(mix())
	rev := mix()
	slices.Reverse(rev)
	for range 3 {
		if got := encode(mix()); !bytes.Equal(got, first) {
			t.Fatalf("a second run wrote\n%s\nwant\n%s", got, first)
		}
		if got := encode(rev); !bytes.Equal(got, first) {
			t.Fatalf("the clips in reverse order wrote\n%s\nwant\n%s", got, first)
		}
	}
	for _, key := range []string{"name: music", "volume: 0.407", "reverb: {roomSize:", "bus: music", "by: voice", "amount: 0.645", "attack: 200ms", "release: 800ms"} {
		if !strings.Contains(string(first), key) {
			t.Errorf("written section lacks %q:\n%s", key, first)
		}
	}
}

func TestBusesDiagnostics(t *testing.T) {
	// A voice bus with no music or ambience, and an uneven effects group.
	clips := []Clip{
		{Name: "vo_a", Input: "vo/a.wav", LUFS: -18, Rate: 44100},
		{Name: "hit", Input: "sfx/hit.wav", LUFS: -10, Rate: 44100},
		{Name: "tick", Input: "sfx/tick.wav", LUFS: -24, Rate: 44100},
		{Name: "hum", Input: "sfx/hum.wav", LUFS: math.Inf(-1), Rate: 44100},
		{Name: "noise", Input: "noise.wav", LUFS: -20, Rate: 44100},
	}
	// The closet decays faster than the reverb can.
	l, err := Build(clips, Options{Acoustics: hall(), Room: "closet"})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"audio-bus-effect-range:effects", "audio-bus-no-duck:voice", "audio-bus-spread:effects", "audio-bus-unassigned:noise"}
	if got := codes(l.Diagnostics); !slices.Equal(got, want) {
		t.Fatalf("diagnostics %q, want %q", got, want)
	}
	for _, d := range l.Diagnostics {
		switch d.Code {
		case diag.CodeAudioBusSpread:
			if d.File != "sfx/hit.wav" || !strings.Contains(d.Message, "14.0 LU") {
				t.Errorf("spread %+v", d)
			}
		case diag.CodeAudioBusEffectRange:
			if d.File != "" || d.Field != "audio.buses[0].effects[0].reverb.roomSize" {
				t.Errorf("effect range %+v", d)
			}
		}
	}
	if len(l.Audio.Duck) != 0 {
		t.Errorf("duck %+v", l.Audio.Duck)
	}
	// The silent clip is left out of the loudness: the median of -10 and -24 is -17 LUFS.
	if b := l.Buses[0]; b.Name != Effects || b.Clips != 3 || b.LUFS == nil || *b.LUFS != -17 || b.SpreadLU != 14 {
		t.Errorf("effects report %+v", b)
	}
	if r := l.Reverb; r.RoomSize != 0 || len(r.Clamped) != 1 {
		t.Errorf("closet reverb %+v", r)
	}
	// The clamped layout still loads.
	data, err := Encode(&l.Audio)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Check(data); err != nil {
		t.Fatal(err)
	}

	if _, err := Build(clips, Options{Acoustics: hall(), Room: "attic"}); err == nil || !strings.Contains(err.Error(), "closet, hall") {
		t.Errorf("unknown room: %v", err)
	}
	outdoors := &Acoustics{File: "field.acoustics.json"}
	if l, err := Build(clips, Options{Acoustics: outdoors}); err != nil || l.Reverb != nil || len(l.Notes) != 1 {
		t.Errorf("outdoors: %v, %+v", err, l)
	}
}

func TestCheckRefuses(t *testing.T) {
	for _, src := range []string{
		"audio:\n  buses:\n    - name: music\n      volume: 1.5\n",
		"audio:\n  buses:\n    - name: music\n      level: 1\n",
		"audio:\n  duck:\n    - {bus: music, by: music, amount: 0.5}\n",
		"audio: {}\nwindow: {width: 2, height: 2}\n",
		"buses: []\n",
	} {
		if _, err := Check([]byte(src)); err == nil {
			t.Errorf("Check accepted %q", src)
		}
	}
}

// TestFitReverb runs an impulse through NSGo Game's reverb with the fitted parameters and measures its decay: undamped, the time to fall 60 dB is the room's RT60.
func TestFitReverb(t *testing.T) {
	const rate = 48000
	for _, rt := range []float64{0.9, 1.8, 4} {
		fit, err := FitReverb("room", [3]float64{rt, rt, rt}, rate)
		if err != nil {
			t.Fatal(err)
		}
		if fit.Damping != 0 || len(fit.Clamped) != 0 || math.Abs(fit.Decay[1]-rt) > 0.01*rt {
			t.Fatalf("RT60 %g: fit %+v", rt, fit)
		}
		samples := make([]float64, int(1.5*rt*rate))
		samples[0] = 1
		sound.Reverb(fit.RoomSize, fit.Damping, 1).ProcessSamples(samples, rate, 1)
		// Schroeder's backward integration, and T20 from -5 to -25 dB.
		edc := make([]float64, len(samples))
		sum := 0.0
		for i := len(samples) - 1; i >= 0; i-- {
			sum += samples[i] * samples[i]
			edc[i] = sum
		}
		at := func(db float64) float64 {
			for i, e := range edc {
				if 10*math.Log10(e/edc[0]) <= db {
					return float64(i) / rate
				}
			}
			return math.Inf(1)
		}
		if got := 3 * (at(-25) - at(-5)); math.Abs(got-rt) > 0.15*rt {
			t.Errorf("RT60 %g: the reverb decays in %.3f s", rt, got)
		}
	}

	// A room that loses its highs gets damping, and one too bright for the reverb is clamped.
	fit, err := FitReverb("room", [3]float64{2, 1.8, 1.2}, rate)
	if err != nil || fit.Damping <= 0 || fit.Damping >= 1 || math.Abs(fit.Decay[1]-1.8) > 0.02 || math.Abs(fit.Decay[2]-1.2) > 0.02 {
		t.Errorf("damped fit %+v, %v", fit, err)
	}
	fit, err = FitReverb("room", [3]float64{2, 2, 0.2}, rate)
	if err != nil || fit.Damping != 1 || len(fit.Clamped) != 1 || fit.Clamped[0].Param != "damping" {
		t.Errorf("bright fit %+v, %v", fit, err)
	}
	fit, err = FitReverb("room", [3]float64{20, 20, 20}, rate)
	if err != nil || fit.RoomSize != 1 || len(fit.Clamped) != 1 || fit.Clamped[0].Param != "roomSize" {
		t.Errorf("long fit %+v, %v", fit, err)
	}
	if _, err := FitReverb("room", [3]float64{1, 0, 1}, rate); err == nil {
		t.Error("a zero RT60 fitted")
	}
}

func TestReadAcoustics(t *testing.T) {
	a, err := ReadAcoustics("l.acoustics.json", []byte(`{"enclosed": true, "rooms": [{"id": 0, "name": "a", "volume": 10, "rt60": [1, 0.9, 0.5], "formula": "sabine"}, {"name": "b", "volume": 40, "rt60": [1, 1, 1]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if r, err := a.Pick(""); err != nil || r.Name != "b" {
		t.Errorf("largest room %+v, %v", r, err)
	}
	if r, err := a.Pick("a"); err != nil || r.RT60 != [3]float64{1, 0.9, 0.5} {
		t.Errorf("room a %+v, %v", r, err)
	}
	if _, err := ReadAcoustics("x.json", []byte(`{"rooms": []}`)); err == nil {
		t.Error("a file with no enclosed field read as a report")
	}
}
