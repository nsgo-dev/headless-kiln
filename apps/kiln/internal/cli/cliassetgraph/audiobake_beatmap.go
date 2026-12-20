package cliassetgraph

import (
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animconstraints"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabeatmap"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// Formats audiobake -beatmap writes.
const (
	beatmapFormatNSGo = "beatmap"
	beatmapFormatOsu  = "osu"
)

// audiobakeGridFlags are the flags of the beat grid audiobake fits for -beatmap, -notes and -click.
type audiobakeGridFlags struct {
	out, format, notes, quantize, click string
	tempoChanges                        bool
	minBPM, maxBPM, noteStrength        float64
}

func (f *audiobakeGridFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.out, "beatmap", "", "write the tempo map to `file`: an NSGo Game rhythm beat map (YAML) with beat 0 on the first downbeat, a tempo per segment and the meter, or with -format osu the [TimingPoints] section of an osu! beatmap")
	fs.StringVar(&f.format, "format", beatmapFormatNSGo, "`format` of -beatmap: beatmap (NSGo Game pkg/rhythm) or osu")
	fs.BoolVar(&f.tempoChanges, "tempo-changes", false, "measure the tempo in 6 s windows and start a new tempo segment where it changes and holds for two windows; by default the track has one tempo")
	fs.Float64Var(&f.minBPM, "min-bpm", mediabeatmap.DefaultMinBPM, "slowest tempo in `bpm` the beat grid searches for")
	fs.Float64Var(&f.maxBPM, "max-bpm", mediabeatmap.DefaultMaxBPM, "fastest tempo in `bpm` the beat grid searches for; narrow the range when a track reads at double or half its tempo")
	fs.StringVar(&f.notes, "notes", "", "write a note marker on every onset at least -note-strength strong to `file` as JSON: {offsetMs, quantize, notes: [{time, beat, bar, inBar, strength}]}")
	fs.Float64Var(&f.noteStrength, "note-strength", 0.3, "weakest onset, as a `fraction` of the strongest, that gets a note")
	fs.StringVar(&f.quantize, "quantize", "", "snap -notes to a `grid` of 1/4, 1/8 or 1/16 notes, a beat being a quarter note")
	fs.StringVar(&f.click, "click", "", "write the track at half level with a metronome click on every beat, higher on downbeats, to `file` (.wav), to check the grid by ear")
}

func (f *audiobakeGridFlags) wanted() bool { return f.out != "" || f.notes != "" || f.click != "" }

func (f *audiobakeGridFlags) check() error {
	if f.format != beatmapFormatNSGo && f.format != beatmapFormatOsu {
		return clicore.Usagef("-format must be beatmap or osu, got %q", f.format)
	}
	if f.format != beatmapFormatNSGo && f.out == "" {
		return clicore.Usagef("-format needs -beatmap")
	}
	if !f.wanted() && (f.tempoChanges || f.minBPM != mediabeatmap.DefaultMinBPM || f.maxBPM != mediabeatmap.DefaultMaxBPM) {
		return clicore.Usagef("-tempo-changes, -min-bpm and -max-bpm need -beatmap, -notes or -click")
	}
	if !(f.minBPM >= rhythm.MinBPM && f.maxBPM > f.minBPM && f.maxBPM <= rhythm.MaxBPM) {
		return clicore.Usagef("want %d <= -min-bpm < -max-bpm <= %d, got %g and %g", rhythm.MinBPM, rhythm.MaxBPM, f.minBPM, f.maxBPM)
	}
	if f.notes == "" && (f.quantize != "" || f.noteStrength != 0.3) {
		return clicore.Usagef("-quantize and -note-strength need -notes")
	}
	if _, ok := mediabeatmap.Quantizations[f.quantize]; f.quantize != "" && !ok {
		return clicore.Usagef("-quantize must be 1/4, 1/8 or 1/16, got %q", f.quantize)
	}
	if math.IsNaN(f.noteStrength) || f.noteStrength < 0 || f.noteStrength > 1 {
		return clicore.Usagef("-note-strength must be between 0 and 1, got %v", f.noteStrength)
	}
	if f.click != "" && !strings.EqualFold(filepath.Ext(f.click), ".wav") {
		return clicore.Usagef("-click %q must be a .wav file", f.click)
	}
	return nil
}

// audiobakeBeatmap reports the fitted beat grid.
type audiobakeBeatmap struct {
	Out    string `json:"out,omitempty"`
	Format string `json:"format,omitempty"`
	// OffsetMs is where the first downbeat, beat 0, plays.
	OffsetMs  float64                `json:"offsetMs"`
	FirstBeat int                    `json:"firstBeat"`
	Meter     mediabeatmap.Meter     `json:"meter"`
	Segments  []mediabeatmap.Segment `json:"segments"`
	NotesOut  string                 `json:"notesOut,omitempty"`
	Notes     int                    `json:"notes,omitempty"`
	Quantize  string                 `json:"quantize,omitempty"`
	Click     string                 `json:"click,omitempty"`
	Clicks    int                    `json:"clicks,omitempty"`
	Warnings  []string               `json:"warnings,omitempty"`
}

// audiobakeNotes is the -notes file.
type audiobakeNotes struct {
	Version  int                 `json:"version"`
	OffsetMs float64             `json:"offsetMs"`
	Quantize string              `json:"quantize,omitempty"`
	Notes    []mediabeatmap.Note `json:"notes"`
}

// run fits the grid to an and writes -beatmap, -notes and -click.
func (f *audiobakeGridFlags) run(wav string, pcm sound.PCM, mono []float64, an animconstraints.AudioAnalysis) (*audiobakeBeatmap, error) {
	in := mediabeatmap.Input{Mono: mono, Rate: an.SampleRate, Flux: an.Flux, Hop: an.Hop}
	for _, on := range an.Onsets {
		in.Onsets = append(in.Onsets, mediabeatmap.Onset{Time: on.Time, Strength: on.Strength})
	}
	g, err := mediabeatmap.Analyze(in, mediabeatmap.Options{MinBPM: f.minBPM, MaxBPM: f.maxBPM, TempoChanges: f.tempoChanges})
	if err != nil {
		return nil, err
	}
	m := g.BeatMap(strings.TrimSuffix(filepath.Base(wav), filepath.Ext(wav)))
	timing, err := m.Timing()
	if err != nil {
		return nil, err
	}
	rep := &audiobakeBeatmap{OffsetMs: m.OffsetMs, FirstBeat: g.FirstBeat, Meter: g.Meter, Segments: g.Segments}
	if !g.Meter.Inferred {
		rep.Warnings = append(rep.Warnings, fmt.Sprintf("the beats' loudness shows no meter; %d/4 assumed, from the first beat", g.Meter.BeatsPerBar))
	}
	if f.out != "" {
		var data []byte
		if f.format == beatmapFormatOsu {
			data, err = mediabeatmap.OsuTimingPoints(m)
		} else {
			data, err = rhythm.EncodeBeatMap(m)
		}
		if err != nil {
			return nil, err
		}
		if err := writeFileMkdir(f.out, data); err != nil {
			return nil, err
		}
		rep.Out, rep.Format = f.out, f.format
	}
	if f.notes != "" {
		doc := audiobakeNotes{Version: 1, OffsetMs: m.OffsetMs, Quantize: f.quantize, Notes: mediabeatmap.Notes(timing, g.Onsets, f.noteStrength, mediabeatmap.Quantizations[f.quantize])}
		js, _ := json.MarshalIndent(doc, "", "  ")
		if err := writeFileMkdir(f.notes, append(js, '\n')); err != nil {
			return nil, err
		}
		rep.NotesOut, rep.Notes, rep.Quantize = f.notes, len(doc.Notes), f.quantize
	}
	if f.click != "" {
		beats := mediabeatmap.Beats(timing, g.FirstBeat, g.Seconds)
		buf, err := mediabeatmap.MixClicks(&audioconv.Buffer{SampleRate: pcm.SampleRate, Channels: pcm.Channels, Samples: pcm.Samples}, beats)
		if err != nil {
			return nil, err
		}
		if err := os.MkdirAll(filepath.Dir(f.click), 0o755); err != nil {
			return nil, err
		}
		if err := mediaexr.WriteFileAtomic(f.click, func(w io.Writer) error { return mediasfx.EncodeWAV(w, buf, 16) }); err != nil {
			return nil, err
		}
		rep.Click, rep.Clicks = f.click, len(beats)
	}
	return rep, nil
}

// print writes rep for people.
func (rep *audiobakeBeatmap) print(w io.Writer) {
	meter := "inferred"
	if !rep.Meter.Inferred {
		meter = "assumed"
	}
	fmt.Fprintf(w, "beat grid: first downbeat at %.3fs, %d/4 (%s), %d tempo", rep.OffsetMs/1000, rep.Meter.BeatsPerBar, meter, len(rep.Segments))
	if len(rep.Segments) > 1 {
		fmt.Fprint(w, "s")
	}
	fmt.Fprintln(w)
	for _, s := range rep.Segments {
		fmt.Fprintf(w, "  beat %d at %.3fs: %g bpm, confidence %.2f, %d of %d beats hit\n", s.Beat, s.Time, s.BPM, s.Confidence, s.Hits, s.Beats)
	}
	for _, warn := range rep.Warnings {
		fmt.Fprintf(w, "  warning: %s\n", warn)
	}
	for _, out := range slices.DeleteFunc([]string{rep.Out, rep.NotesOut, rep.Click}, func(s string) bool { return s == "" }) {
		fmt.Fprintf(w, "wrote %s\n", out)
	}
}
