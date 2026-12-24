package mediamusic

import (
	"bytes"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func composeAdaptive(t *testing.T, sync string, mut func(*Options)) *Adaptive {
	t.Helper()
	o := DefaultOptions()
	o.Bars = 8
	if mut != nil {
		mut(&o)
	}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	return ComposeAdaptive(o, DefaultLevels, sync)
}

// testStem and testStinger name the files as kiln music -adaptive does, under music/.
func testStem(a *Adaptive) func(owner, ch int) string {
	return func(owner, ch int) string { return "music/x-" + a.Levels[owner].Name + "-" + ChannelNames[ch] + ".wav" }
}
func testStinger(a *Adaptive) func(i int) string {
	return func(i int) string { return "music/x-" + a.Stingers[i].Name + ".wav" }
}

func encodeAdaptive(t *testing.T, a *Adaptive) []byte {
	t.Helper()
	data, err := resource.Encode(a.Music("x", testStem(a), testStinger(a)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCheckLevels(t *testing.T) {
	for _, ok := range [][]string{DefaultLevels, {"explore", "boss-2"}, {"a", "b", "c", "d", "e", "f"}} {
		if err := CheckLevels(ok); err != nil {
			t.Errorf("%v: %v", ok, err)
		}
	}
	for _, bad := range [][]string{{"calm"}, {"a", "b", "c", "d", "e", "f", "g"}, {"calm", "calm"}, {"calm", "danger"}, {"calm", "Tense"}, {"calm", ""}, {"calm", "-x"}, {"calm", "*"}} {
		if err := CheckLevels(bad); err == nil {
			t.Errorf("%v passes", bad)
		}
	}
}

// TestAdaptiveLevelsShareThePiece holds every level and stinger to one key, tempo and bar length, the levels to one chord progression and loop length, and the layering to growing with intensity up to kiln music -wave's song.
func TestAdaptiveLevelsShareThePiece(t *testing.T) {
	for _, mood := range MoodNames() {
		a := composeAdaptive(t, SyncBar, func(o *Options) { o.Mood, o.Seed = mood, 7 })
		b := a.Base
		if b.BPM != float64(float32(b.BPM)) || b.Intro != 0 || !b.Wave {
			t.Fatalf("%s: base %g bpm, intro %d, wave %v", mood, b.BPM, b.Intro, b.Wave)
		}
		bar := b.FrameAt(StepsPerBar)
		songs := []*Song{}
		for _, lv := range a.Levels {
			songs = append(songs, lv.Song)
			if lv.Song.Frames != b.Frames || lv.Song.LoopStart != 0 || !slices.Equal(lv.Song.Chords, b.Chords) {
				t.Errorf("%s %s: %d frames from %d, chords differ %v", mood, lv.Name, lv.Song.Frames, lv.Song.LoopStart, !slices.Equal(lv.Song.Chords, b.Chords))
			}
		}
		for _, st := range a.Stingers {
			songs = append(songs, st.Song)
			if st.Song.Frames != b.FrameAt(st.Song.Bars*StepsPerBar) || st.Song.Bars < 1 || st.Song.Bars > 2 {
				t.Errorf("%s %s: %d frames for %d bars of %d", mood, st.Name, st.Song.Frames, st.Song.Bars, bar)
			}
		}
		for _, s := range songs {
			if s.BPM != b.BPM || s.Rate != b.Rate || s.Key != b.Key || s.Scale.Name != b.Scale.Name || s.FrameAt(StepsPerBar) != bar {
				t.Errorf("%s: a clip at %g bpm %d Hz in %s %s, bar %d frames; want %g, %d, %s %s, %d", mood, s.BPM, s.Rate, s.Key, s.Scale.Name, s.FrameAt(StepsPerBar), b.BPM, b.Rate, b.Key, b.Scale.Name, bar)
			}
			for ch := range NumChannels {
				for _, n := range s.Channels[ch] {
					if ch != Drums && !s.Scale.Contains(s.Tonic, n.Pitch) {
						t.Errorf("%s: %s note %d is not in %s %s", mood, ChannelNames[ch], n.Pitch, s.Key, s.Scale.Name)
					}
				}
			}
		}
		prevChannels, prevNotes := 0, 0
		for _, lv := range a.Levels {
			channels, notes := 0, 0
			for ch := range NumChannels {
				if len(lv.Song.Channels[ch]) > 0 {
					channels++
				}
				notes += len(lv.Song.Channels[ch])
			}
			if channels < prevChannels || notes < prevNotes {
				t.Errorf("%s %s: %d channels and %d notes, below the level under it (%d, %d)", mood, lv.Name, channels, notes, prevChannels, prevNotes)
			}
			prevChannels, prevNotes = channels, notes
		}
		full := compose(t, func(o *Options) { o.Mood, o.Seed, o.Bars, o.Wave = mood, 7, 8, true })
		for ch := range NumChannels {
			if top := a.Levels[len(a.Levels)-1]; !slices.Equal(top.Song.Channels[ch], full.Channels[ch]) {
				t.Errorf("%s: the highest level's %s is not kiln music -wave's", mood, ChannelNames[ch])
			}
		}
		// The pad is the same at every level, so its stem is written once.
		for _, lv := range a.Levels {
			if lv.Owner[Harmony] != 0 {
				t.Errorf("%s %s: the wave stem is owned by level %d", mood, lv.Name, lv.Owner[Harmony])
			}
		}
		if a.Levels[0].Owner[Arp] != -1 || a.Levels[2].Owner[Drums] != 2 {
			t.Errorf("%s: owners %v %v", mood, a.Levels[0].Owner, a.Levels[2].Owner)
		}
	}
}

// TestAdaptiveLoopsSeamlessly plays every level's file looped, as NSGo Game loops a whole clip, and holds it to the level rendered straight through with every tail ringing on, sample for sample; and checks that each stinger rings out to silence by its end.
func TestAdaptiveLoopsSeamlessly(t *testing.T) {
	for _, mood := range []string{"heroic", "calm", "boss"} {
		a := composeAdaptive(t, SyncBar, func(o *Options) { o.Mood = mood })
		for _, lv := range a.Levels {
			s := lv.Song
			file := render(t, s)
			const passes = 3
			linear, err := s.render(passes)
			if err != nil {
				t.Fatal(err)
			}
			var play []float64
			for range passes {
				play = append(play, file.Mix...)
			}
			// The first pass has nothing before it to ring into its start; every later pass must match.
			var worst float64
			for i := s.Frames; i < len(play); i++ {
				worst = max(worst, math.Abs(play[i]-linear.Mix[i]))
			}
			if worst > 1e-9 {
				t.Errorf("%s %s: the looped file differs from the straight render by %g", mood, lv.Name, worst)
			}
			if sr := mediaaudioprep.Seam(s.Buffer(file.Mix), 0, s.Frames); sr.Seam > 20*sr.Typical {
				t.Errorf("%s %s: seam %g against a typical %g", mood, lv.Name, sr.Seam, sr.Typical)
			}
			for ch := range NumChannels {
				if x := file.Stems[ch]; x != nil && len(x) != s.Frames {
					t.Errorf("%s %s: %s stem has %d frames, want %d", mood, lv.Name, ChannelNames[ch], len(x), s.Frames)
				}
			}
		}
		for _, st := range a.Stingers {
			r := render(t, st.Song)
			x := r.Mix
			if len(x) != st.Song.Frames || x[len(x)-1] != 0 {
				t.Errorf("%s %s: %d frames ending on %g", mood, st.Name, len(x), x[len(x)-1])
			}
			// Its last beat is the release of its last notes, far quieter than its body.
			beat := st.Song.FrameAt(StepsPerBeat)
			var body, tail float64
			for _, v := range x[:len(x)-beat] {
				body = max(body, math.Abs(v))
			}
			for _, v := range x[len(x)-beat/2:] {
				tail = max(tail, math.Abs(v))
			}
			if body == 0 || tail > body/4 {
				t.Errorf("%s %s: peak %g, %g in its last half beat", mood, st.Name, body, tail)
			}
		}
	}
}

// TestAdaptiveResourceRoundTrips writes the music resource, reads it back through NSGo Game's parser and validator, and holds the rules to what the runtime does with them.
func TestAdaptiveResourceRoundTrips(t *testing.T) {
	for _, sync := range []string{SyncBar, SyncBeat} {
		a := composeAdaptive(t, sync, nil)
		data := encodeAdaptive(t, a)
		m, err := resource.ParseAs[*resource.Music](data)
		if err != nil {
			t.Fatalf("%s\n%s", err, data)
		}
		if err := m.Validate(); err != nil {
			t.Fatal(err)
		}
		again, err := resource.Encode(m)
		if err != nil || !bytes.Equal(again, data) {
			t.Fatalf("re-encoding differs: %v\n%s\n%s", err, data, again)
		}
		if m.BPM != 144 || m.BeatsPerBar != 4 || m.Name != "x" || m.Playlist != nil {
			t.Fatalf("header %+v", m)
		}
		var names []string
		for i, c := range m.Clips {
			names = append(names, c.Name)
			if i < len(a.Levels) {
				if !c.Loop || c.Source != "" || len(c.Stems) == 0 || c.Next != "" {
					t.Errorf("level clip %+v", c)
				}
				continue
			}
			if c.Loop || c.Source == "" || len(c.Stems) != 0 {
				t.Errorf("stinger clip %+v", c)
			}
		}
		if want := append(slices.Clone(DefaultLevels), StingerNames...); !slices.Equal(names, want) {
			t.Fatalf("clips %v, want %v", names, want)
		}
		if c := m.Clips[len(a.Levels)+1]; c.Name != Danger || c.Next != "combat" || m.Clips[len(a.Levels)].Next != "calm" {
			t.Errorf("stinger next: %+v %+v", m.Clips[len(a.Levels)], c)
		}
		beat, bar := float32(60.0/144), float32(240.0/144)
		piece := m.MusicPiece()
		rule := func(from, to string) sound.MusicTransition {
			for _, tr := range piece.Transitions {
				if tr.From == from && tr.To == to {
					return tr
				}
			}
			t.Fatalf("no rule from %s to %s", from, to)
			return sound.MusicTransition{}
		}
		for _, c := range []struct {
			from, to, via   string
			at              sound.TransitionAt
			fadeOut, fadeIn float32
		}{
			{"calm", "tense", "", sound.TransitionAt(sync), beat, 0},
			{"calm", "combat", Danger, sound.TransitionAt(sync), beat, 0},
			{"tense", "combat", Danger, sound.TransitionAt(sync), beat, 0},
			{"combat", "calm", "", sound.TransitionAt(sync), bar, beat},
			{"tense", "calm", "", sound.TransitionAt(sync), bar, beat},
			{"*", "tense", "", sound.TransitionAt(sync), beat, 0},
			{"*", Victory, "", sound.TransitionBeat, beat, 0},
			{"*", Discovery, "", sound.TransitionBeat, beat, 0},
		} {
			if tr := rule(c.from, c.to); tr.Via != c.via || tr.At != c.at || tr.FadeOut != c.fadeOut || tr.FadeIn != c.fadeIn {
				t.Errorf("%s -> %s: %+v, want %+v", c.from, c.to, tr, c)
			}
		}
		// Every stinger also plays over the music on the next beat.
		if len(piece.Stingers) != len(StingerNames) {
			t.Fatalf("stingers %+v", piece.Stingers)
		}
		for i, st := range piece.Stingers {
			if st.Clip != StingerNames[i] || st.At != sound.TransitionBeat {
				t.Errorf("stinger %d = %+v", i, st)
			}
		}
		if len(m.Transitions) != 3*2+3+3 {
			t.Errorf("%d transitions", len(m.Transitions))
		}
	}
}

func TestAdaptiveDeterministicAndSeeded(t *testing.T) {
	one := func(seed uint64) ([]byte, []float64) {
		a := composeAdaptive(t, SyncBar, func(o *Options) { o.Seed = seed })
		var all []float64
		for _, lv := range a.Levels {
			all = append(all, render(t, lv.Song).Mix...)
		}
		for _, st := range a.Stingers {
			all = append(all, render(t, st.Song).Mix...)
		}
		return encodeAdaptive(t, a), all
	}
	r1, s1 := one(3)
	r2, s2 := one(3)
	if !bytes.Equal(r1, r2) || !slices.Equal(s1, s2) {
		t.Fatal("the same seed writes different music")
	}
	if _, s3 := one(4); slices.Equal(s1, s3) {
		t.Fatal("another seed writes the same music")
	}
}

// adaptiveHarness plays a resource through NSGo Game's InteractiveMusic on nsgotest's headless audio, which schedules sounds on its clock as a device that can schedule does, each clip file lasting what its frames do.
type adaptiveHarness struct {
	app   *nsgotest.App
	im    *sound.InteractiveMusic
	piece *resource.Music
}

func frameDuration(frames, rate int) time.Duration {
	return time.Duration(math.Round(float64(frames) * 1e9 / float64(rate)))
}

func startAdaptive(t *testing.T, a *Adaptive) *adaptiveHarness {
	t.Helper()
	piece, err := resource.ParseAs[*resource.Music](encodeAdaptive(t, a))
	if err != nil {
		t.Fatal(err)
	}
	durations := map[string]time.Duration{}
	for _, lv := range a.Levels {
		for ch, o := range lv.Owner {
			if o >= 0 {
				durations["asset:"+testStem(a)(o, ch)] = frameDuration(lv.Song.Frames, lv.Song.Rate)
			}
		}
	}
	for i, st := range a.Stingers {
		durations["asset:"+testStinger(a)(i)] = frameDuration(st.Song.Frames, st.Song.Rate)
	}
	h := &adaptiveHarness{piece: piece}
	var mixer *sound.Mixer
	h.app = nsgotest.Start(t, func(cx *core.Scope) core.Node {
		// A level is longer than the 5 s audio.Sound holds by default, past which InteractiveMusic falls back to audio.Player on the nearest engine frame; a game raises the limits, as here, to schedule every clip on its sample.
		if err := audio.SetSoundLimits(cx, audio.SoundLimits{MaxDuration: time.Minute, MaxDecodedBytes: 1 << 30}); err != nil {
			t.Fatal(err)
		}
		mixer = sound.NewMixer(cx, "sound")
		return core.View{}
	}, nsgotest.Environment(core.Environment{Audio: true, AudioSchedule: true}), func(app *nsgotest.App) { app.AudioDurations = durations })
	h.im = mixer.Interactive("music", piece)
	h.app.Settle()
	return h
}

// landed returns when clip started playing near want, within a sample, and whether every one of its files started then, looping as the clip does. Levels share stem files, so a file's plays can belong to several clips; the time tells them apart.
func (h *adaptiveHarness) landed(clip string, want time.Time, sample time.Duration) (time.Time, bool) {
	var paths []string
	for _, c := range h.piece.Clips {
		if c.Name == clip {
			paths = c.Stems
			if c.Source != "" {
				paths = []string{c.Source}
			}
		}
	}
	loop := slices.ContainsFunc(h.piece.Clips, func(c resource.MusicClip) bool { return c.Name == clip && c.Loop })
	plays := func(p string) []core.SoundVoice {
		for _, s := range h.app.Sounds {
			if s.Source.URI == "asset:"+p {
				return s.Plays
			}
		}
		return nil
	}
	if len(paths) == 0 {
		return time.Time{}, false
	}
	var at time.Time
	for _, pl := range plays(paths[0]) {
		if pl.StartAt.Sub(want).Abs() <= sample {
			at = pl.StartAt
		}
	}
	if at.IsZero() {
		return at, false
	}
	for _, p := range paths {
		if !slices.ContainsFunc(plays(p), func(pl core.SoundVoice) bool { return pl.StartAt.Equal(at) && pl.Loop == loop }) {
			return at, false
		}
	}
	return at, true
}

// TestAdaptiveSwitchesOnTheGrid drives NSGo Game's InteractiveMusic with the written resource, switching levels mid-bar, and checks each switch lands on the next bar or beat the resource asks for, with every stem of the new level starting on the same sample, up to the highest level through the danger stinger, and from a stinger to the level it names.
func TestAdaptiveSwitchesOnTheGrid(t *testing.T) {
	for _, sync := range []string{SyncBar, SyncBeat} {
		t.Run(sync, func(t *testing.T) {
			a := composeAdaptive(t, sync, nil)
			h := startAdaptive(t, a)
			b := a.Base
			sample := time.Duration(math.Ceil(1e9 / float64(b.Rate)))
			// beatAt is when beat n of the piece's clock falls, as NSGo Game's constant timing computes it from the resource's float32 tempo.
			spb := 60 / float64(h.piece.BPM)
			beatAt := func(from time.Time, n float64) time.Time {
				return from.Add(time.Duration(math.Round(n * spb * 1e9)))
			}
			next := func(beat float64) float64 {
				if sync == SyncBeat {
					return math.Floor(beat) + 1
				}
				return (math.Floor(beat/BeatsPerBar) + 1) * BeatsPerBar
			}

			t0 := h.app.Clock.Now()
			if err := h.im.Play("calm"); err != nil {
				t.Fatal(err)
			}
			h.app.Settle()
			if _, ok := h.landed("calm", t0, 0); !ok {
				t.Fatalf("calm does not start every stem looping at %v", t0)
			}
			// Mid-bar, 2.5 beats into bar 2: calm to tense.
			req := 2*BeatsPerBar + 2.5
			h.app.Advance(beatAt(t0, req).Sub(t0))
			if err := h.im.SwitchTo("tense"); err != nil {
				t.Fatal(err)
			}
			h.app.Settle()
			want := beatAt(t0, next(req))
			t1, ok := h.landed("tense", want, sample)
			if !ok {
				t.Fatalf("tense does not start every stem looping at %v (beat %g)", want, next(req))
			}
			if h.im.CurrentClip() != "calm" || h.im.PendingClip() != "tense" {
				t.Fatalf("before the switch: %s pending %s", h.im.CurrentClip(), h.im.PendingClip())
			}
			h.app.Advance(t1.Sub(h.app.Clock.Now()) + time.Millisecond)
			if h.im.CurrentClip() != "tense" {
				t.Fatalf("after the switch: %s", h.im.CurrentClip())
			}

			// Mid-bar in tense: tense to combat, through the danger stinger, which starts on the next point and hands over to combat a bar later.
			req = 5.25
			h.app.Advance(beatAt(t1, req).Sub(h.app.Clock.Now()))
			if err := h.im.SwitchTo("combat"); err != nil {
				t.Fatal(err)
			}
			h.app.Settle()
			want = beatAt(t1, next(req))
			dg, ok := h.landed(Danger, want, sample)
			if !ok {
				t.Fatalf("danger does not start once at %v", want)
			}
			t2, ok := h.landed("combat", beatAt(dg, BeatsPerBar), sample)
			if !ok {
				t.Fatalf("combat does not start every stem a bar after danger, at %v", beatAt(dg, BeatsPerBar))
			}
			h.app.Advance(t2.Sub(h.app.Clock.Now()) + time.Millisecond)
			if h.im.CurrentClip() != "combat" {
				t.Fatalf("after danger: %s", h.im.CurrentClip())
			}

			// The fight is won: victory on the next beat, then calm two bars later, when it ends.
			req = 9.6
			h.app.Advance(beatAt(t2, req).Sub(h.app.Clock.Now()))
			if err := h.im.SwitchTo(Victory); err != nil {
				t.Fatal(err)
			}
			h.app.Settle()
			want = beatAt(t2, math.Floor(req)+1)
			vc, ok := h.landed(Victory, want, sample)
			if !ok {
				t.Fatalf("victory does not start at %v", want)
			}
			h.app.Advance(vc.Sub(h.app.Clock.Now()) + 3*frameDuration(b.FrameAt(StepsPerBar), b.Rate))
			if _, ok := h.landed("calm", beatAt(vc, 2*BeatsPerBar), sample); !ok {
				t.Fatalf("calm does not start again two bars after victory, at %v", beatAt(vc, 2*BeatsPerBar))
			}
			if h.im.CurrentClip() != "calm" {
				t.Fatalf("after victory: %s", h.im.CurrentClip())
			}
			h.im.Close()
		})
	}
}
