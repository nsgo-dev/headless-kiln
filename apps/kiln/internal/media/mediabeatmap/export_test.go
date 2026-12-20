package mediabeatmap

import (
	"bytes"
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func TestBeatMapRoundTrip(t *testing.T) {
	times, seconds := tempoChange()
	g := analyze(t, clickTrack(seconds, times, func(i int) bool { return i%4 == 0 }), Options{TempoChanges: true})
	m := g.BeatMap("clicks")
	data, err := rhythm.EncodeBeatMap(m)
	if err != nil {
		t.Fatal(err)
	}
	back, err := rhythm.ParseBeatMap(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !reflect.DeepEqual(back, m) {
		t.Errorf("parsed %+v, want %+v", back, m)
	}
	again, err := rhythm.EncodeBeatMap(back)
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("re-encoded differs (%v):\n%s\n%s", err, again, data)
	}
	if len(m.Tempos) != 2 || m.Tempos[1].Beat != 24 || len(m.Meters) != 1 || m.Meters[0].BeatsPerBar != 4 || math.Abs(m.OffsetMs-400) > 10 {
		t.Errorf("beat map %+v", m)
	}
	// The map's own timing puts every click on a beat.
	timing, err := back.Timing()
	if err != nil {
		t.Fatal(err)
	}
	for k, c := range times {
		if got := timing.Seconds(float64(k)); math.Abs(got-c) > 0.01 {
			t.Errorf("beat %d at %gs, want %gs", k, got, c)
		}
	}
}

func testTiming(t *testing.T) *rhythm.Timing {
	t.Helper()
	timing, err := (&rhythm.BeatMap{Version: 1, OffsetMs: 1000, Tempos: []rhythm.Tempo{{Beat: 0, BPM: 120}}}).Timing()
	if err != nil {
		t.Fatal(err)
	}
	return timing
}

func TestNotesQuantize(t *testing.T) {
	timing := testTiming(t)
	// Beats 1.1, 1.3, 1.45 and 2.9 at 0.5 s a beat from 1 s, the third too weak for a note.
	onsets := []Onset{{1.55, 0.9}, {1.65, 0.6}, {1.725, 0.1}, {2.45, 1}}
	for _, c := range []struct {
		q     string
		beats []float64
	}{
		{"", []float64{1.1, 1.3, 2.9}},
		{"1/4", []float64{1, 3}},
		{"1/8", []float64{1, 1.5, 3}},
		{"1/16", []float64{1, 1.25, 3}},
	} {
		notes := Notes(timing, onsets, 0.3, Quantizations[c.q])
		var got []float64
		for _, n := range notes {
			got = append(got, n.Beat)
			if want := timing.Seconds(n.Beat); c.q != "" && math.Abs(n.Time-want) > 1e-6 {
				t.Errorf("%s: note at beat %g at %gs, want %gs", c.q, n.Beat, n.Time, want)
			}
		}
		if !reflect.DeepEqual(got, c.beats) {
			t.Errorf("quantize %q: beats %v, want %v", c.q, got, c.beats)
		}
		if c.q == "1/4" && (notes[0].Strength != 0.9 || notes[1].Bar != 0 || notes[1].InBar != 3) {
			t.Errorf("1/4: %+v, want the merged note's strength 0.9 and beat 3 in bar 0", notes)
		}
	}
}

func TestOsuTimingPoints(t *testing.T) {
	m := &rhythm.BeatMap{Version: 1, OffsetMs: 412.5, Tempos: []rhythm.Tempo{{Beat: 0, BPM: 120}, {Beat: 16, BPM: 174}}, Meters: []rhythm.Meter{{Beat: 0, BeatsPerBar: 3}}}
	got, err := OsuTimingPoints(m)
	if err != nil {
		t.Fatal(err)
	}
	want := "[TimingPoints]\n413,500,3,0,0,100,1,0\n8413,344.827586207,3,0,0,100,1,0\n"
	if string(got) != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestMixClicks(t *testing.T) {
	src := &audioconv.Buffer{SampleRate: 8000, Channels: 2, Samples: make([]float64, 2*8000)}
	for i := range src.Samples {
		src.Samples[i] = 0.2
	}
	timing := testTiming(t)
	beats := Beats(timing, -3, 1)
	if len(beats) != 2 || beats[0].Beat != -2 || beats[0].Time != 0 || beats[1].Time != 0.5 {
		t.Fatalf("beats %+v, want -2 and -1 at 0 and 0.5s", beats)
	}
	beats = []Beat{{Beat: 0, Time: 0.25, Downbeat: true}, {Beat: 1, Time: 0.5}}
	out, err := MixClicks(src, beats)
	if err != nil {
		t.Fatal(err)
	}
	if out.Frames() != src.Frames() || out.Channels != 2 {
		t.Fatalf("%d frames of %d channels", out.Frames(), out.Channels)
	}
	// The song is at half level wherever no click sounds, and each click starts on its beat's sample.
	click := func(f int) float64 { return out.Samples[2*f] - 0.1 }
	for _, b := range beats {
		f := int(b.Time * 8000)
		if math.Abs(click(f-1)) > 1e-12 || math.Abs(click(f)) > 1e-12 || math.Abs(click(f+1)) < 0.05 {
			t.Errorf("beat at %gs: %g %g %g around its sample", b.Time, click(f-1), click(f), click(f+1))
		}
		if out.Samples[2*f+2] != out.Samples[2*f+3] {
			t.Error("channels differ")
		}
	}
	if math.Abs(click(1000)) > 1e-12 || math.Abs(click(7000)) > 1e-12 {
		t.Error("song level changed away from the clicks")
	}
	// The downbeat click is higher: it crosses zero sooner.
	cross := func(f int) int {
		for i := f + 1; ; i++ {
			if click(i) < 0 {
				return i - f
			}
		}
	}
	if cross(2000) >= cross(4000) {
		t.Errorf("downbeat click crosses zero after %d samples, beat click after %d", cross(2000), cross(4000))
	}
}
