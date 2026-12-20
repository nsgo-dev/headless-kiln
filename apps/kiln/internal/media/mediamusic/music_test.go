package mediamusic

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
)

func compose(t *testing.T, mut func(*Options)) *Song {
	t.Helper()
	o := DefaultOptions()
	if mut != nil {
		mut(&o)
	}
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	return Compose(o)
}

func render(t *testing.T, s *Song) Rendered {
	t.Helper()
	r, err := s.Render()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

// variants are songs over every mood and a few keys, scales and seeds.
func variants(t *testing.T) []*Song {
	var out []*Song
	for _, m := range MoodNames() {
		for seed := uint64(1); seed <= 4; seed++ {
			out = append(out, compose(t, func(o *Options) { o.Mood, o.Seed, o.IntroBars, o.Wave = m, seed, int(seed%3), true }))
		}
	}
	out = append(out,
		compose(t, func(o *Options) { o.Key, o.Scale, o.Bars = "Bb", "dorian", 8 }),
		compose(t, func(o *Options) { o.Key, o.Scale, o.Bars = "f#", "lydian", 4 }),
		compose(t, func(o *Options) { o.Key, o.Scale, o.Bars, o.Mood = "G", "mixolydian", 32, "calm" }),
	)
	return out
}

func TestNotesStayInKeyAndScale(t *testing.T) {
	for _, s := range variants(t) {
		for _, ch := range []int{Lead, Arp, Bass, Harmony} {
			for _, n := range s.Channels[ch] {
				if !s.Scale.Contains(s.Tonic, n.Pitch) {
					t.Fatalf("%s %s %s: %s note %d at step %d is outside the scale", s.Mood.Name, s.Key, s.Scale.Name, ChannelNames[ch], n.Pitch, n.Step)
				}
			}
		}
		for _, n := range s.Channels[Drums] {
			if n.Pitch != Kick && n.Pitch != Snare && n.Pitch != Hat {
				t.Fatalf("drum note %d", n.Pitch)
			}
		}
	}
}

func TestChordTonesOnStrongBeats(t *testing.T) {
	for _, s := range variants(t) {
		name := fmt.Sprintf("%s %s %s", s.Mood.Name, s.Key, s.Scale.Name)
		if len(s.Chords) != s.Intro+s.Bars {
			t.Fatalf("%s: %d chords for %d bars", name, len(s.Chords), s.Intro+s.Bars)
		}
		for i, c := range s.Chords {
			if c.Bar != i {
				t.Fatalf("%s: chord %d is of bar %d", name, i, c.Bar)
			}
		}
		strong := 0
		for _, n := range s.Channels[Lead] {
			if n.Step%(StepsPerBar/2) == 0 {
				strong++
				if !s.ChordTones(s.ChordAt(n.Step), n.Pitch) {
					t.Fatalf("%s: lead note %d at step %d is not a tone of %s", name, n.Pitch, n.Step, s.ChordAt(n.Step).Name)
				}
			}
		}
		if strong < s.Bars {
			t.Errorf("%s: only %d lead notes on strong beats over %d bars", name, strong, s.Bars)
		}
		for _, ch := range []int{Arp, Harmony} {
			for _, n := range s.Channels[ch] {
				if !s.ChordTones(s.ChordAt(n.Step), n.Pitch) {
					t.Fatalf("%s: %s note %d at step %d is not a tone of %s", name, ChannelNames[ch], n.Pitch, n.Step, s.ChordAt(n.Step).Name)
				}
			}
		}
		for _, n := range s.Channels[Bass] {
			c := s.ChordAt(n.Step)
			if n.Step%StepsPerBar == 0 && ((n.Pitch-s.Tonic-s.Scale.Semitones[c.Degree])%12+12)%12 != 0 {
				t.Fatalf("%s: bass note %d on the downbeat of bar %d is not the root of %s", name, n.Pitch, c.Bar, c.Name)
			}
		}
	}
}

func TestProgressionForm(t *testing.T) {
	for _, s := range variants(t) {
		sec := s.Bars / 4
		loop := s.Chords[s.Intro:]
		name := fmt.Sprintf("%s seed bars %d", s.Mood.Name, s.Bars)
		if loop[0].Degree != 0 || loop[0].Function != "tonic" {
			t.Errorf("%s: the loop starts on %s (%s), not the tonic", name, loop[0].Roman, loop[0].Function)
		}
		if last := loop[len(loop)-1]; last.Function != "dominant" {
			t.Errorf("%s: the loop ends on %s (%s), not a dominant", name, last.Roman, last.Function)
		}
		for i := range sec {
			if loop[i].Degree != loop[sec+i].Degree {
				t.Errorf("%s: A and A' differ in bar %d", name, i)
			}
		}
		for i, want := range []string{"A", "A'", "B", "A"} {
			if got := s.Sections[len(s.Sections)-4+i]; got.Name != want || got.Bars != sec || !got.Loop {
				t.Errorf("%s: section %d is %+v", name, i, got)
			}
		}
		// The last A repeats the first A's rhythm and, on its first bars, its notes.
		rel := func(from, to int) []Note {
			var out []Note
			for _, n := range s.Channels[Lead] {
				if n.Step >= from && n.Step < to {
					n.Step -= from
					n.frame, n.gate = 0, 0
					out = append(out, n)
				}
			}
			return out
		}
		at := func(bar int) int { return (s.Intro + bar) * StepsPerBar }
		a, a3 := rel(at(0), at(sec)), rel(at(3*sec), at(4*sec))
		if len(a) != len(a3) {
			t.Fatalf("%s: the last A has %d lead notes, the first %d", name, len(a3), len(a))
		}
		for i := range a {
			if a[i].Step != a3[i].Step || a[i].Len != a3[i].Len || (a[i].Step < (sec-1)*StepsPerBar && a[i].Pitch != a3[i].Pitch) {
				t.Fatalf("%s: lead note %d of the last A %+v differs from the first's %+v", name, i, a3[i], a[i])
			}
		}
	}
}

func TestIntroEndsOnTheLoopsLastBar(t *testing.T) {
	s := compose(t, func(o *Options) { o.IntroBars, o.Wave = 3, true })
	loopSteps := s.Bars * StepsPerBar
	for ch := range NumChannels {
		bar := func(from, shift int) []Note {
			var out []Note
			for _, n := range s.Channels[ch] {
				if n.Step >= from && n.Step < from+StepsPerBar {
					n.Step += loopSteps * shift
					n.frame += (s.Frames - s.LoopStart) * shift
					out = append(out, n)
				}
			}
			return out
		}
		intro, last := bar((s.Intro-1)*StepsPerBar, 1), bar((s.Intro-1)*StepsPerBar+loopSteps, 0)
		if len(last) == 0 || !slices.Equal(intro, last) {
			t.Errorf("%s: the intro's last bar %v is not the loop's last bar %v", ChannelNames[ch], intro, last)
		}
	}
}

func TestLengthAndLoopPointExact(t *testing.T) {
	for _, c := range []struct {
		bars, intro, rate int
		bpm               float64
	}{{16, 0, 44100, 144}, {8, 2, 48000, 133.3}, {4, 1, 22050, 97}, {32, 4, 44100, 172}, {12, 3, 8000, 41}} {
		s := compose(t, func(o *Options) { o.Bars, o.IntroBars, o.Rate, o.BPM = c.bars, c.intro, c.rate, c.bpm })
		want := int(math.Round(float64((c.bars+c.intro)*4) * 60 / c.bpm * float64(c.rate)))
		wantLoop := int(math.Round(float64(c.intro*4) * 60 / c.bpm * float64(c.rate)))
		r := render(t, s)
		if s.Frames != want || len(r.Mix) != want || s.LoopStart != wantLoop {
			t.Errorf("%+v: %d frames (mix %d) looping from %d, want %d from %d", c, s.Frames, len(r.Mix), s.LoopStart, want, wantLoop)
		}
		if s.BPM != c.bpm {
			t.Errorf("%+v: bpm %g", c, s.BPM)
		}
		if got := s.Sections[len(s.Sections)-1].EndFrame; got != want {
			t.Errorf("%+v: the last section ends at %d", c, got)
		}
		if c.intro > 0 && (s.Sections[0].Name != "intro" || s.Sections[0].EndFrame != wantLoop || s.Sections[1].StartFrame != wantLoop) {
			t.Errorf("%+v: sections %+v", c, s.Sections)
		}
	}
}

// TestSeamlessLoop plays the file as a looping player does, the intro once and then the loop over and over, and holds it to the song rendered straight through with every tail ringing on: the loop's end flows into its start, and the intro into the loop, sample for sample.
func TestSeamlessLoop(t *testing.T) {
	for _, intro := range []int{0, 1, 2} {
		for _, m := range []string{"heroic", "calm", "boss"} {
			s := compose(t, func(o *Options) { o.Mood, o.IntroBars, o.Wave, o.Bars = m, intro, true, 8 })
			file := render(t, s)
			const passes = 3
			linear, err := s.render(passes)
			if err != nil {
				t.Fatal(err)
			}
			loopLen := s.Frames - s.LoopStart
			play := slices.Clone(file.Mix)
			for range passes - 1 {
				play = append(play, file.Mix[s.LoopStart:]...)
			}
			// Without an intro the first pass has nothing before it, so its wrapped tails differ from the straight render; every later pass must match.
			from := 0
			if intro == 0 {
				from = loopLen
			}
			var worst float64
			at := -1
			for i := from; i < len(play); i++ {
				if d := math.Abs(play[i] - linear.Mix[i]); d > worst {
					worst, at = d, i
				}
			}
			if worst > 1e-9 {
				t.Errorf("%s intro %d: the looped file differs from the straight render by %g at frame %d (loop %d..%d)", m, intro, worst, at, s.LoopStart, s.Frames)
			}
			// Something must ring across the seam for the test to mean anything.
			hits, err := s.drumHits()
			if err != nil {
				t.Fatal(err)
			}
			crossing := 0
			for ch := range NumChannels {
				in := s.instrument(ch)
				for _, n := range s.Channels[ch] {
					size := len(hits[n.Pitch])
					if ch != Drums {
						size = len(s.voice(in, n))
					}
					if n.Step >= s.Intro*StepsPerBar && n.frame+size > s.Frames {
						crossing++
					}
				}
			}
			if crossing == 0 {
				t.Errorf("%s intro %d: no tail rings across the seam", m, intro)
			}
		}
	}
}

func TestStemsSumToMix(t *testing.T) {
	s := compose(t, func(o *Options) { o.IntroBars, o.Wave = 2, true })
	r := render(t, s)
	for i, m := range r.Mix {
		var sum float64
		for ch := range NumChannels {
			if len(r.Stems[ch]) != len(r.Mix) {
				t.Fatalf("%s stem has %d frames, the mix %d", ChannelNames[ch], len(r.Stems[ch]), len(r.Mix))
			}
			sum += r.Stems[ch][i]
		}
		if sum != m {
			t.Fatalf("frame %d: stems sum to %g, the mix is %g", i, sum, m)
		}
	}
	for ch := range NumChannels {
		var e float64
		for _, v := range r.Stems[ch] {
			e += v * v
		}
		if e == 0 {
			t.Errorf("%s stem is silent", ChannelNames[ch])
		}
	}
	if r2 := render(t, compose(t, nil)); r2.Stems[Harmony] != nil {
		t.Error("the wave channel renders when it is off")
	}
}

func TestBeatMapMatchesTheGrid(t *testing.T) {
	s := compose(t, func(o *Options) { o.IntroBars, o.BPM, o.Rate = 2, 133.5, 48000 })
	data, err := s.BeatMap("song")
	if err != nil {
		t.Fatal(err)
	}
	m, err := rhythm.ParseBeatMap(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if len(m.Tempos) != 1 || m.Tempos[0].BPM != 133.5 || m.OffsetMs != 0 || m.Title != "song" {
		t.Fatalf("beat map %+v", m)
	}
	timing, err := m.Timing()
	if err != nil {
		t.Fatal(err)
	}
	sum := s.Summary()
	for _, b := range []int{sum.Loop.StartBeat, (s.Intro + s.Bars) * BeatsPerBar} {
		frame := timing.Seconds(float64(b)) * float64(s.Rate)
		if want := s.FrameAt(b * StepsPerBeat); math.Abs(frame-float64(want)) > 0.5 {
			t.Errorf("beat %d plays at frame %.2f, the song's grid at %d", b, frame, want)
		}
	}
	if bar, in := timing.Bar(float64(sum.Loop.StartBeat)); bar != s.Intro || in != 0 {
		t.Errorf("the loop starts at bar %d beat %g of the beat map", bar, in)
	}
}

// midiNote is a note read back from a MIDI file.
type midiNote struct {
	channel, pitch, step, len int
}

// readMIDI is a minimal Standard MIDI File reader: the header, and per track its name, notes (without running status), program changes, tempo and markers.
func readMIDI(t *testing.T, data []byte) (format, division int, names []string, notes [][]midiNote, tempo int, markers map[string]int) {
	t.Helper()
	r := bytes.NewReader(data)
	read := func(v any) {
		if err := binary.Read(r, binary.BigEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	var id [4]byte
	var size uint32
	var hdr [3]uint16
	read(&id)
	read(&size)
	read(&hdr)
	if string(id[:]) != "MThd" || size != 6 {
		t.Fatalf("header %q %d", id, size)
	}
	markers = map[string]int{}
	for range int(hdr[1]) {
		read(&id)
		read(&size)
		if string(id[:]) != "MTrk" {
			t.Fatalf("chunk %q", id)
		}
		body := make([]byte, size)
		read(body)
		vlq := func(b []byte, i *int) int {
			v := 0
			for {
				c := b[*i]
				*i++
				v = v<<7 | int(c&0x7f)
				if c&0x80 == 0 {
					return v
				}
			}
		}
		var tick int
		open := map[[2]int]int{}
		var tn []midiNote
		name := ""
		ended := false
		for i := 0; i < len(body); {
			tick += vlq(body, &i)
			st := body[i]
			i++
			switch {
			case st == 0xFF:
				kind := body[i]
				i++
				n := vlq(body, &i)
				d := body[i : i+n]
				i += n
				switch kind {
				case 0x03:
					name = string(d)
				case 0x06:
					markers[string(d)] = tick
				case 0x51:
					tempo = int(d[0])<<16 | int(d[1])<<8 | int(d[2])
				case 0x2F:
					ended = true
				}
			case st&0xF0 == 0x90 && body[i+1] > 0:
				open[[2]int{int(st & 0x0F), int(body[i])}] = tick
				i += 2
			case st&0xF0 == 0x80 || st&0xF0 == 0x90:
				k := [2]int{int(st & 0x0F), int(body[i])}
				on, ok := open[k]
				if !ok {
					t.Fatalf("note off %v without a note on", k)
				}
				delete(open, k)
				tn = append(tn, midiNote{channel: k[0], pitch: k[1], step: on, len: tick - on})
				i += 2
			case st&0xF0 == 0xC0:
				i++
			default:
				t.Fatalf("unexpected status %#x", st)
			}
		}
		if !ended || len(open) > 0 {
			t.Fatalf("track %q: ended %v, %d notes left open", name, ended, len(open))
		}
		names = append(names, name)
		notes = append(notes, tn)
	}
	return int(hdr[0]), int(hdr[2]), names, notes, tempo, markers
}

func TestMIDIRoundTrips(t *testing.T) {
	s := compose(t, func(o *Options) { o.IntroBars, o.Wave, o.BPM = 2, true, 150 })
	format, division, names, notes, tempo, markers := readMIDI(t, s.MIDI())
	if format != 1 || division != MIDIDivision || tempo != 400000 {
		t.Fatalf("format %d, division %d, tempo %d", format, division, tempo)
	}
	if markers["loopStart"] != s.Intro*BeatsPerBar*MIDIDivision || markers["loopEnd"] != (s.Intro+s.Bars)*BeatsPerBar*MIDIDivision {
		t.Errorf("markers %v", markers)
	}
	if len(names) != NumChannels+1 {
		t.Fatalf("tracks %v", names)
	}
	step := MIDIDivision / StepsPerBeat
	for ch := range NumChannels {
		got := notes[ch+1]
		var want []midiNote
		for _, n := range s.Channels[ch] {
			want = append(want, midiNote{channel: MIDIChannel(ch), pitch: n.Pitch, step: n.Step * step, len: n.Len * step})
		}
		cmp := func(a, b midiNote) int {
			if a.step != b.step {
				return a.step - b.step
			}
			return a.pitch - b.pitch
		}
		slices.SortFunc(got, cmp)
		slices.SortFunc(want, cmp)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %d notes read back, %d written; first %v vs %v", names[ch+1], len(got), len(want), got[:min(3, len(got))], want[:min(3, len(want))])
		}
	}
	if _, _, names, _, _, _ := readMIDI(t, compose(t, nil).MIDI()); len(names) != NumChannels {
		t.Errorf("without the wave channel: tracks %v", names)
	}
}

func TestDeterministicAndSeeded(t *testing.T) {
	mk := func(seed uint64) (*Song, Rendered) {
		s := compose(t, func(o *Options) { o.Seed, o.IntroBars, o.Wave = seed, 1, true })
		return s, render(t, s)
	}
	a, ra := mk(7)
	b, rb := mk(7)
	if !slices.Equal(ra.Mix, rb.Mix) || !bytes.Equal(a.MIDI(), b.MIDI()) {
		t.Fatal("the same seed renders differently")
	}
	c, rc := mk(8)
	if slices.Equal(ra.Mix, rc.Mix) || bytes.Equal(a.MIDI(), c.MIDI()) {
		t.Fatal("seeds 7 and 8 render the same")
	}
	if slices.EqualFunc(a.Channels[Lead], c.Channels[Lead], func(x, y Note) bool { return x.Pitch == y.Pitch && x.Step == y.Step }) {
		t.Error("seeds 7 and 8 write the same lead")
	}
}

func TestValidate(t *testing.T) {
	for _, c := range []struct {
		mut  func(*Options)
		want string
	}{
		{func(o *Options) { o.Mood = "jazzy" }, "mood"},
		{func(o *Options) { o.Key = "H" }, "key"},
		{func(o *Options) { o.Scale = "blues" }, "scale"},
		{func(o *Options) { o.BPM = 20 }, "bpm"},
		{func(o *Options) { o.Bars = 6 }, "bars"},
		{func(o *Options) { o.Bars = 0 }, "bars"},
		{func(o *Options) { o.IntroBars = -1 }, "intro-bars"},
		{func(o *Options) { o.Rate = 1000 }, "rate"},
		{func(o *Options) { o.Bars, o.BPM = 256, 40 }, "limit"},
	} {
		o := DefaultOptions()
		c.mut(&o)
		err := o.Validate()
		if err == nil || !bytes.Contains([]byte(err.Error()), []byte(c.want)) {
			t.Errorf("%+v: error %v, want one about %s", o, err, c.want)
		}
	}
}
