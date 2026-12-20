package mediabeatmap

import (
	"math"
	"reflect"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
)

const testRate = 44100

// clickTrack is seconds of silence with a 2 kHz click at each time, loud where loud says (nil: every click at 0.8).
func clickTrack(seconds float64, times []float64, loud func(i int) bool) []float64 {
	s := make([]float64, int(seconds*testRate))
	for k, c := range times {
		amp := 0.8
		if loud != nil && !loud(k) {
			amp = 0.35
		}
		i0 := int(math.Round(c * testRate))
		for i := i0; i < min(len(s), i0+testRate/20); i++ {
			d := float64(i-i0) / testRate
			s[i] += amp * math.Exp(-d/0.004) * math.Sin(2*math.Pi*2000*d)
		}
	}
	return s
}

// steady is the times of a click every 60/bpm seconds from offset until seconds.
func steady(bpm, offset, seconds float64) []float64 {
	var out []float64
	for k := 0; ; k++ {
		t := offset + float64(k)*60/bpm
		if t >= seconds-0.1 {
			return out
		}
		out = append(out, t)
	}
}

func analyze(t *testing.T, mono []float64, o Options) Grid {
	t.Helper()
	ao := animconstraints.AudioAnalysisOptions{
		Attack: animconstraints.DefaultAudioAttack, Release: animconstraints.DefaultAudioRelease,
		OnsetThreshold: animconstraints.DefaultAudioOnsetThreshold, MinGap: animconstraints.DefaultAudioMinGap,
		LowHz: animconstraints.DefaultAudioLowHz, HighHz: animconstraints.DefaultAudioHighHz,
	}
	an, err := animconstraints.AnalyzeAudio(mono, testRate, ao)
	if err != nil {
		t.Fatal(err)
	}
	in := Input{Mono: mono, Rate: testRate, Flux: an.Flux, Hop: an.Hop}
	for _, on := range an.Onsets {
		in.Onsets = append(in.Onsets, Onset{Time: on.Time, Strength: on.Strength})
	}
	if o.MinBPM == 0 {
		o.MinBPM, o.MaxBPM = DefaultMinBPM, DefaultMaxBPM
	}
	g, err := Analyze(in, o)
	if err != nil {
		t.Fatal(err)
	}
	return g
}

func TestAnalyzeTempoAndOffset(t *testing.T) {
	for _, c := range []struct{ bpm, offset float64 }{{90, 0.37}, {120, 0.213}, {174, 0.5}} {
		g := analyze(t, clickTrack(12, steady(c.bpm, c.offset, 12), nil), Options{})
		if len(g.Segments) != 1 {
			t.Fatalf("%g bpm: segments %+v, want one", c.bpm, g.Segments)
		}
		s := g.Segments[0]
		if math.Abs(s.BPM-c.bpm) > 0.5 || math.Abs(g.Offset-c.offset) > 0.01 {
			t.Errorf("%g bpm from %gs: got %g bpm from %gs", c.bpm, c.offset, s.BPM, g.Offset)
		}
		if s.Confidence < 0.95 || s.Hits < s.Beats-1 {
			t.Errorf("%g bpm: confidence %g, %d of %d beats hit", c.bpm, s.Confidence, s.Hits, s.Beats)
		}
		if g.Meter.BeatsPerBar != 4 || g.Meter.Inferred || g.FirstBeat != 0 {
			t.Errorf("%g bpm: meter %+v first beat %d, want 4 by default from the first click", c.bpm, g.Meter, g.FirstBeat)
		}
	}
}

func TestAnalyzeMeterAndPickup(t *testing.T) {
	// Three to a bar, accented on the first.
	times := steady(100, 0.3, 14)
	g := analyze(t, clickTrack(14, times, func(i int) bool { return i%3 == 0 }), Options{})
	if g.Meter.BeatsPerBar != 3 || !g.Meter.Inferred || math.Abs(g.Offset-0.3) > 0.01 {
		t.Errorf("3/4: meter %+v offset %g, want inferred 3 from 0.3s", g.Meter, g.Offset)
	}
	// Four to a bar with one pickup beat: the first downbeat is the second click.
	times = steady(120, 0.25, 12)
	g = analyze(t, clickTrack(12, times, func(i int) bool { return i%4 == 1 }), Options{})
	if g.Meter.BeatsPerBar != 4 || !g.Meter.Inferred || g.FirstBeat != -1 || math.Abs(g.Offset-0.75) > 0.01 {
		t.Errorf("pickup: meter %+v first beat %d offset %g, want inferred 4, -1 and 0.75s", g.Meter, g.FirstBeat, g.Offset)
	}
}

// tempoChange is 120 bpm from 0.4 s for 24 beats, then 150 bpm for 30 beats from the 120 grid's beat 24.
func tempoChange() (times []float64, seconds float64) {
	for k := range 24 {
		times = append(times, 0.4+float64(k)*0.5)
	}
	start := 0.4 + 24*0.5
	for k := range 30 {
		times = append(times, start+float64(k)*0.4)
	}
	return times, start + 30*0.4 + 0.3
}

func TestAnalyzeTempoChanges(t *testing.T) {
	times, seconds := tempoChange()
	mono := clickTrack(seconds, times, nil)
	g := analyze(t, mono, Options{TempoChanges: true})
	if len(g.Segments) != 2 {
		t.Fatalf("segments %+v, want two", g.Segments)
	}
	a, b := g.Segments[0], g.Segments[1]
	if math.Abs(a.BPM-120) > 0.5 || math.Abs(b.BPM-150) > 0.5 || b.Beat != 24 || math.Abs(b.Time-12.4) > 0.01 || math.Abs(g.Offset-0.4) > 0.01 {
		t.Errorf("segments %+v offset %g, want 120 bpm from 0.4s then 150 from beat 24 at 12.4s", g.Segments, g.Offset)
	}
	if a.Confidence < 0.95 || b.Confidence < 0.95 {
		t.Errorf("confidence %g and %g", a.Confidence, b.Confidence)
	}
	if one := analyze(t, mono, Options{}); len(one.Segments) != 1 {
		t.Errorf("without -tempo-changes: segments %+v, want one", one.Segments)
	}
}

func TestAnalyzeDeterministic(t *testing.T) {
	times, seconds := tempoChange()
	mono := clickTrack(seconds, times, nil)
	a, b := analyze(t, mono, Options{TempoChanges: true}), analyze(t, mono, Options{TempoChanges: true})
	if !reflect.DeepEqual(a, b) {
		t.Errorf("two runs differ:\n%+v\n%+v", a, b)
	}
}

func TestAnalyzeErrors(t *testing.T) {
	if _, err := Analyze(Input{}, Options{MinBPM: 60, MaxBPM: 200}); err == nil {
		t.Error("empty input: no error")
	}
	in := Input{Mono: make([]float64, testRate), Rate: testRate, Flux: make([]float64, 100), Hop: 256, Onsets: []Onset{{Time: 0.5, Strength: 1}}}
	if _, err := Analyze(in, Options{MinBPM: 60, MaxBPM: 200}); err == nil {
		t.Error("one onset: no error")
	}
	if _, err := Analyze(in, Options{MinBPM: 200, MaxBPM: 60}); err == nil {
		t.Error("min above max: no error")
	}
}
