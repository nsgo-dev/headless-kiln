package mediabeatmap

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediasfx"
	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
)

var (
	plotBG       = color.RGBA{18, 20, 26, 255}
	plotBands    = [2]color.RGBA{{28, 34, 46, 255}, {40, 30, 44, 255}}
	plotWave     = color.RGBA{96, 186, 255, 255}
	plotBeat     = color.RGBA{110, 116, 130, 255}
	plotDownbeat = color.RGBA{250, 200, 70, 255}
	plotChange   = color.RGBA{240, 96, 80, 255}
	plotLabel    = color.RGBA{230, 232, 238, 255}
	plotPill     = color.RGBA{0, 0, 0, 170}
)

// sfxSound renders a kiln sfx preset at testRate.
func sfxSound(t *testing.T, preset string, seed int64) []float64 {
	t.Helper()
	p, ok := mediasfx.LookupPreset(preset)
	if !ok {
		t.Fatalf("no preset %s", preset)
	}
	r, err := mediasfx.Render(mediasfx.Sound{Version: mediasfx.SoundVersion, SampleRate: testRate, Bits: 16, Params: mediasfx.Generate(p, seed)})
	if err != nil {
		t.Fatal(err)
	}
	return r.Buf.Samples
}

// sfxSong lays kiln sfx sounds on a beat: a pickup blip, then 6 bars of 4 at 120 bpm and 8 at 150, a hit on every downbeat and a blip on every beat.
func sfxSong(t *testing.T) (mono []float64, beats []float64) {
	hit, blip := sfxSound(t, "hit", 3), sfxSound(t, "blip", 5)
	const offset = 0.9
	beats = []float64{offset - 0.5}
	for k := range 24 {
		beats = append(beats, offset+float64(k)*0.5)
	}
	change := offset + 24*0.5
	for k := range 32 {
		beats = append(beats, change+float64(k)*0.4)
	}
	seconds := beats[len(beats)-1] + 1
	mono = make([]float64, int(seconds*testRate))
	put := func(s []float64, at, gain float64) {
		i0 := int(math.Round(at * testRate))
		for i, v := range s {
			if i0+i < len(mono) {
				mono[i0+i] += gain * v
			}
		}
	}
	for k, b := range beats {
		put(blip, b, 0.35)
		if k%4 == 1 {
			put(hit, b, 0.6)
		}
	}
	return mono, beats
}

// TestPlotBeatGrid renders the beat map of a song made of kiln sfx sounds to $KILN_BEATMAP_PLOTS: the waveform with the beats, downbeats and tempo segments the analysis found, for reviewing the grid by eye.
func TestPlotBeatGrid(t *testing.T) {
	dir := os.Getenv("KILN_BEATMAP_PLOTS")
	if dir == "" {
		t.Skip("set KILN_BEATMAP_PLOTS to a directory to render the plot")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	mono, _ := sfxSong(t)
	g := analyze(t, mono, Options{TempoChanges: true})
	m := g.BeatMap("sfx song")
	timing, err := m.Timing()
	if err != nil {
		t.Fatal(err)
	}
	seconds := float64(len(mono)) / testRate

	const w, h, top = 1600, 420, 70
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) {
		r = r.Intersect(img.Bounds())
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	fill(img.Bounds(), plotBG)
	px := func(sec float64) int { return int(math.Round(sec / seconds * (w - 1))) }
	for i, s := range g.Segments {
		fill(image.Rect(px(s.Time), top, px(s.End)+1, h), plotBands[i%2])
	}
	peak := 0.0
	for _, v := range mono {
		peak = max(peak, math.Abs(v))
	}
	mid, amp := float64(top+h)/2, float64(h-top)/2-6
	fpp := float64(len(mono)) / w
	for x := range w {
		lo, hi := int(float64(x)*fpp), min(len(mono), int(float64(x+1)*fpp))
		mn, mx := 0.0, 0.0
		for _, v := range mono[lo:hi] {
			mn, mx = min(mn, v), max(mx, v)
		}
		fill(image.Rect(x, int(mid-mx/peak*amp), x+1, int(mid-mn/peak*amp)+1), plotWave)
	}
	for _, b := range Beats(timing, g.FirstBeat, seconds) {
		c, y0, wd := plotBeat, top+30, 1
		if b.Downbeat {
			c, y0, wd = plotDownbeat, top, 3
		}
		x := px(b.Time)
		for y := y0; y < h; y++ {
			if b.Downbeat || (y/4)%2 == 0 {
				fill(image.Rect(x-wd/2, y, x-wd/2+wd, y+1), c)
			}
		}
	}
	for _, s := range g.Segments[1:] {
		fill(image.Rect(px(s.Time)-1, top, px(s.Time)+2, h), plotChange)
	}
	label := func(x, y int, s string) { mediacore.DrawLabel(img, image.Pt(x, y), s, 2, plotLabel, plotPill) }
	meter := "DEFAULT"
	if g.Meter.Inferred {
		meter = "INFERRED"
	}
	label(10, 10, fmt.Sprintf("KILN AUDIOBAKE -BEATMAP -TEMPO-CHANGES   OFFSET %.1f MS   %d/4 %s", m.OffsetMs, g.Meter.BeatsPerBar, meter))
	label(10, 38, "YELLOW DOWNBEATS   GREY BEATS   RED TEMPO CHANGE")
	for _, s := range g.Segments {
		label(px(s.Time)+8, top+8, fmt.Sprintf("BEAT %d  %.2f BPM  CONF %.2f", s.Beat, s.BPM, s.Confidence))
	}
	f, err := os.Create(filepath.Join(dir, "beatmap-grid.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
	data, err := rhythm.EncodeBeatMap(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sfx-song.beatmap.yaml"), data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestSfxSong holds the analysis of the plotted song: two tempos, inferred 4/4 and the pickup before the first downbeat.
func TestSfxSong(t *testing.T) {
	mono, beats := sfxSong(t)
	g := analyze(t, mono, Options{TempoChanges: true})
	if len(g.Segments) != 2 || math.Abs(g.Segments[0].BPM-120) > 0.5 || math.Abs(g.Segments[1].BPM-150) > 0.5 || g.Segments[1].Beat != 24 {
		t.Errorf("segments %+v, want 120 then 150 bpm from beat 24", g.Segments)
	}
	if !g.Meter.Inferred || g.Meter.BeatsPerBar != 4 || g.FirstBeat != -1 || math.Abs(g.Offset-beats[1]) > 0.01 {
		t.Errorf("meter %+v first beat %d offset %g, want inferred 4/4 from %gs after one pickup", g.Meter, g.FirstBeat, g.Offset, beats[1])
	}
}
