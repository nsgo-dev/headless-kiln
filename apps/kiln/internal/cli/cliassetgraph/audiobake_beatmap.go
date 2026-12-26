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
	out, format, notes, chart, quantize, click string
	tempoChanges                               bool
	minBPM, maxBPM, noteStrength               float64
}

func (f *audiobakeGridFlags) define(fs *flag.FlagSet) {
	fs.StringVar(&f.out, "beatmap", "", "write the tempo map to `file`: an NSGo Game rhythm beat map (.yaml) with beat 0 on the first downbeat, a tempo per segment and the meter, or with -format osu the [TimingPoints] section of an osu! beatmap (.osu or .txt)")
	fs.StringVar(&f.format, "format", beatmapFormatNSGo, "`format` of -beatmap: beatmap (NSGo Game pkg/rhythm) or osu")
	fs.BoolVar(&f.tempoChanges, "tempo-changes", false, "measure the tempo in 6 s windows and start a new tempo segment where it changes and holds for two windows; by default the track has one tempo")
	fs.Float64Var(&f.minBPM, "min-bpm", mediabeatmap.DefaultMinBPM, "slowest tempo in `bpm` the beat grid searches for")
	fs.Float64Var(&f.maxBPM, "max-bpm", mediabeatmap.DefaultMaxBPM, "fastest tempo in `bpm` the beat grid searches for; narrow the range when a track reads at double or half its tempo")
	fs.StringVar(&f.notes, "notes", "", "write a note marker on every onset at least -note-strength strong to `file` as JSON: {offsetMs, quantize, notes: [{time, beat, bar, inBar, strength}]}")
	fs.StringVar(&f.chart, "chart", "", "also write the note markers as an NSGo Game rhythm chart (YAML) to `file`, one lane timed by the -beatmap, which must be in the chart's directory or below it")
	fs.Float64Var(&f.noteStrength, "note-strength", 0.3, "weakest onset, as a `fraction` of the strongest, that gets a note")
	fs.StringVar(&f.quantize, "quantize", "", "snap -notes and -chart to a `grid` of 1/4, 1/8 or 1/16 notes, a beat being a quarter note")
	fs.StringVar(&f.click, "click", "", "write the track at half level with a metronome click on every beat, higher on downbeats, to `file` (.wav), to check the grid by ear")
}

func (f *audiobakeGridFlags) wanted() bool {
	return f.out != "" || f.notes != "" || f.chart != "" || f.click != ""
}

func (f *audiobakeGridFlags) check() error {
	if f.format != beatmapFormatNSGo && f.format != beatmapFormatOsu {
		return clicore.Usagef("-format must be beatmap or osu, got %q", f.format)
	}
	if f.format != beatmapFormatNSGo && f.out == "" {
		return clicore.Usagef("-format needs -beatmap")
	}
	if !f.wanted() && (f.tempoChanges || f.minBPM != mediabeatmap.DefaultMinBPM || f.maxBPM != mediabeatmap.DefaultMaxBPM) {
		return clicore.Usagef("-tempo-changes, -min-bpm and -max-bpm need -beatmap, -notes, -chart or -click")
	}
	if !(f.minBPM >= rhythm.MinBPM && f.maxBPM > f.minBPM && f.maxBPM <= rhythm.MaxBPM) {
		return clicore.Usagef("want %d <= -min-bpm < -max-bpm <= %d, got %g and %g", rhythm.MinBPM, rhythm.MaxBPM, f.minBPM, f.maxBPM)
	}
	if f.notes == "" && f.chart == "" && (f.quantize != "" || f.noteStrength != 0.3) {
		return clicore.Usagef("-quantize and -note-strength need -notes or -chart")
	}
	if f.chart != "" {
		if f.out == "" || f.format != beatmapFormatNSGo {
			return clicore.Usagef("-chart needs an NSGo Game -beatmap to name")
		}
		if _, err := chartBeatMapPath(f.chart, f.out); err != nil {
			return err
		}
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
	ChartOut  string                 `json:"chartOut,omitempty"`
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
	notes := mediabeatmap.Notes(timing, g.Onsets, f.noteStrength, mediabeatmap.Quantizations[f.quantize])
	if f.notes != "" {
		doc := audiobakeNotes{Version: 1, OffsetMs: m.OffsetMs, Quantize: f.quantize, Notes: notes}
		js, _ := json.MarshalIndent(doc, "", "  ")
		if err := writeFileMkdir(f.notes, append(js, '\n')); err != nil {
			return nil, err
		}
		rep.NotesOut, rep.Notes, rep.Quantize = f.notes, len(doc.Notes), f.quantize
	}
	if f.chart != "" {
		bm, err := chartBeatMapPath(f.chart, f.out)
		if err != nil {
			return nil, err
		}
		id := chartID(f.chart)
		c, dropped, err := mediabeatmap.Chart(notes, bm, id, id)
		if err != nil {
			return nil, err
		}
		data, err := rhythm.EncodeChart(c)
		if err != nil {
			return nil, err
		}
		if err := writeFileMkdir(f.chart, data); err != nil {
			return nil, err
		}
		rep.ChartOut, rep.Notes, rep.Quantize = f.chart, len(notes), f.quantize
		if dropped > 0 {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("the chart leaves out the %d notes of the pickup before beat 0, which a chart cannot hold", dropped))
		}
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
	for _, out := range slices.DeleteFunc([]string{rep.Out, rep.NotesOut, rep.ChartOut, rep.Click}, func(s string) bool { return s == "" }) {
		fmt.Fprintf(w, "wrote %s\n", out)
	}
}

// chartBeatMapPath is the path from the directory of the chart at chart to the beat map at beatMap, slash-separated, which a chart can name only when the beat map is in that directory or below it.
func chartBeatMapPath(chart, beatMap string) (string, error) {
	dir, err := filepath.Abs(filepath.Dir(chart))
	if err != nil {
		return "", err
	}
	bm, err := filepath.Abs(beatMap)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(dir, bm)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", clicore.Usagef("-chart %q cannot name -beatmap %q: a chart names a beat map in its directory or below it", chart, beatMap)
	}
	return filepath.ToSlash(rel), nil
}

// chartID is the chart's id from its file name: song-easy.chart.yaml is song-easy, lower-cased with every run of other characters a hyphen, and chart- before one that does not start with a letter.
func chartID(path string) string {
	base := filepath.Base(path)
	for _, ext := range []string{".yaml", ".yml", ".chart"} {
		base = strings.TrimSuffix(base, ext)
	}
	var b strings.Builder
	for _, r := range strings.ToLower(base) {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "-"):
			b.WriteByte('-')
		}
	}
	id := strings.TrimSuffix(b.String(), "-")
	if id == "" || id[0] < 'a' || id[0] > 'z' {
		id = "chart-" + id
	}
	return strings.TrimSuffix(id, "-")
}
