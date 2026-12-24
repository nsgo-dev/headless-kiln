package mediabeatmap

import (
	"bytes"
	"errors"
	"fmt"
	"math"
	"strconv"

	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// BeatMap is g as an NSGo Game beat map titled title: beat 0 at the first downbeat, a tempo per segment and the meter from beat 0.
func (g Grid) BeatMap(title string) *rhythm.BeatMap {
	m := &rhythm.BeatMap{Version: rhythm.BeatMapVersion, Title: title, OffsetMs: math.Round(g.Offset*1e6) / 1e3}
	for _, s := range g.Segments {
		m.Tempos = append(m.Tempos, rhythm.Tempo{Beat: float64(s.Beat), BPM: s.BPM})
	}
	m.Meters = []rhythm.Meter{{Beat: 0, BeatsPerBar: g.Meter.BeatsPerBar}}
	return m
}

// Beat is a beat of the grid.
type Beat struct {
	Beat     int
	Time     float64
	Downbeat bool
}

// Beats lists the beats of timing from first up to the end of a track seconds long, skipping any before its start.
func Beats(timing *rhythm.Timing, first int, seconds float64) []Beat {
	var out []Beat
	for b := first; ; b++ {
		t := timing.Seconds(float64(b))
		if t >= seconds {
			return out
		}
		if t < 0 {
			continue
		}
		_, in := timing.Bar(float64(b))
		out = append(out, Beat{Beat: b, Time: t, Downbeat: in == 0})
	}
}

// Quantizations kiln audiobake -quantize takes, as the note value a beat, a quarter note, is divided into.
var Quantizations = map[string]int{"1/4": 1, "1/8": 2, "1/16": 4}

// Note is a note marker on a strong onset, with the strength and bar position an NSGo Game rhythm chart has no place for; Chart turns markers into one.
type Note struct {
	Time float64 `json:"time"`
	// Beat is the onset's beat, on the -quantize grid when one is set; Bar and InBar place it in its bar.
	Beat     float64 `json:"beat"`
	Bar      int     `json:"bar"`
	InBar    float64 `json:"inBar"`
	Strength float64 `json:"strength"`
}

// Notes places a note on every onset at least minStrength strong, snapped to 1/perBeat of a beat when perBeat is above 0; notes that snap to one place merge into the first, keeping the strongest strength.
func Notes(timing *rhythm.Timing, onsets []Onset, minStrength float64, perBeat int) []Note {
	out := []Note{}
	for _, on := range onsets {
		if on.Strength < minStrength {
			continue
		}
		beat := timing.BeatAtSeconds(on.Time)
		t := on.Time
		if perBeat > 0 {
			beat = math.Round(beat*float64(perBeat)) / float64(perBeat)
			t = timing.Seconds(beat)
		}
		beat = r6(beat)
		if n := len(out); n > 0 && out[n-1].Beat == beat {
			out[n-1].Strength = max(out[n-1].Strength, on.Strength)
			continue
		}
		bar, in := timing.Bar(beat)
		out = append(out, Note{Time: r6(t), Beat: beat, Bar: bar, InBar: r6(in), Strength: on.Strength})
	}
	return out
}

// Chart returns notes as an NSGo Game rhythm chart of one lane timed by the beat map at beatMap, a path relative to the chart's directory: a tap in lane 0 on each note's beat, leaving out the notes of a pickup before beat 0, which a chart cannot hold, and reporting how many were left out. id names the chart; it is shown as name at level 1.
func Chart(notes []Note, beatMap, id, name string) (*rhythm.Chart, int, error) {
	c := &rhythm.Chart{Version: rhythm.ChartVersion, BeatMap: beatMap, ID: id, Name: name, Level: 1}
	dropped := 0
	for _, n := range notes {
		if n.Beat < 0 {
			dropped++
			continue
		}
		c.Notes = append(c.Notes, rhythm.Note{Beat: n.Beat})
	}
	if len(c.Notes) == 0 {
		return nil, dropped, errors.New("beatmap: no note at or after beat 0 for the chart; lower -note-strength")
	}
	if err := c.Validate(); err != nil {
		return nil, dropped, err
	}
	return c, dropped, nil
}

// OsuTimingPoints writes m as the [TimingPoints] section of an osu! beatmap (file format v14): an uninherited point per tempo, `time,beatLength,meter,sampleSet,sampleIndex,volume,uninherited,effects`, time in whole milliseconds and the beat length in milliseconds, with the default sample set at full volume and no effects.
func OsuTimingPoints(m *rhythm.BeatMap) ([]byte, error) {
	timing, err := m.Timing()
	if err != nil {
		return nil, err
	}
	var b bytes.Buffer
	b.WriteString("[TimingPoints]\n")
	for _, tp := range m.Tempos {
		ms := math.Round(timing.Seconds(tp.Beat) * 1000)
		if ms == 0 {
			ms = 0
		}
		beatLen := math.Round(60000/tp.BPM*1e9) / 1e9
		fmt.Fprintf(&b, "%s,%s,%d,0,0,100,1,0\n", strconv.FormatFloat(ms, 'f', 0, 64), strconv.FormatFloat(beatLen, 'f', -1, 64), timing.BeatsPerBar(tp.Beat))
	}
	return b.Bytes(), nil
}

// Click track sounds: a sine burst falling by clickDecay seconds per e-fold, clickSeconds long, higher and louder on downbeats, over the track at songGain.
const (
	clickSeconds  = 0.04
	clickDecay    = 0.008
	clickHz       = 1000.0
	downbeatHz    = 1600.0
	clickLevel    = 0.35
	downbeatLevel = 0.5
	songGain      = 0.5
)

// MixClicks returns src at half its level with a metronome click starting on the sample of every beat in every channel, clipped to full scale.
func MixClicks(src *audioconv.Buffer, beats []Beat) (*audioconv.Buffer, error) {
	if src == nil || src.SampleRate <= 0 || src.Channels <= 0 {
		return nil, errors.New("beatmap: no sound to mix clicks into")
	}
	out := &audioconv.Buffer{SampleRate: src.SampleRate, Channels: src.Channels, Samples: make([]float64, len(src.Samples))}
	for i, v := range src.Samples {
		out.Samples[i] = songGain * v
	}
	frames, ch, rate := out.Frames(), out.Channels, float64(out.SampleRate)
	n := int(math.Round(clickSeconds * rate))
	for _, b := range beats {
		hz, level := clickHz, clickLevel
		if b.Downbeat {
			hz, level = downbeatHz, downbeatLevel
		}
		start := int(math.Round(b.Time * rate))
		for i := range n {
			f := start + i
			if f < 0 || f >= frames {
				continue
			}
			d := float64(i) / rate
			v := level * math.Exp(-d/clickDecay) * math.Sin(2*math.Pi*hz*d)
			for c := range ch {
				out.Samples[f*ch+c] += v
			}
		}
	}
	for i, v := range out.Samples {
		out.Samples[i] = min(max(v, -1), 1)
	}
	return out, nil
}
