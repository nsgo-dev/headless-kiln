package mediamusic

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
)

var (
	plotBG      = color.RGBA{18, 20, 26, 255}
	plotIntro   = color.RGBA{28, 30, 40, 255}
	plotLane    = color.RGBA{24, 26, 34, 255}
	plotBar     = color.RGBA{44, 48, 58, 255}
	plotSection = color.RGBA{96, 102, 120, 255}
	plotLoop    = color.RGBA{255, 82, 82, 255}
	plotWave    = color.RGBA{150, 160, 180, 255}
	plotLabel   = color.RGBA{230, 232, 238, 255}
	plotPill    = color.RGBA{0, 0, 0, 170}
	plotColors  = [NumChannels]color.RGBA{{255, 170, 60, 255}, {80, 200, 255, 255}, {120, 226, 120, 255}, {200, 200, 210, 255}, {196, 130, 255, 255}}
)

func fillRect(img *image.RGBA, r image.Rectangle, c color.RGBA) {
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			img.SetRGBA(x, y, c)
		}
	}
}

// plotChord writes a chord's numeral in the label font, which has no lower case: a minor triad gets a -, a diminished one DIM.
func plotChord(c Chord) string {
	r := strings.ToUpper(strings.TrimRight(c.Roman, "°+"))
	switch {
	case strings.HasSuffix(c.Roman, "°"):
		return r + " DIM"
	case strings.HasSuffix(c.Roman, "+"):
		return r + "+"
	case c.Roman != r:
		return r + "-"
	}
	return r
}

// TestPlotPianoRoll draws a piano roll of every channel over the bars, with the sections, chords, loop point and the mix's waveform, for two moods. Set KILN_MUSIC_PLOTS to a directory to write them.
func TestPlotPianoRoll(t *testing.T) {
	dir := os.Getenv("KILN_MUSIC_PLOTS")
	if dir == "" {
		t.Skip("set KILN_MUSIC_PLOTS to a directory to render the plots")
	}
	for _, c := range []struct {
		mood  string
		intro int
		seed  uint64
	}{{"heroic", 2, 3}, {"dungeon", 2, 5}} {
		s := compose(t, func(o *Options) { o.Mood, o.IntroBars, o.Seed, o.Wave = c.mood, c.intro, c.seed, true })
		r := render(t, s)
		const (
			w, left, right = 1800, 110, 20
			top            = 70
			laneH, gap     = 96, 8
			waveH          = 110
		)
		h := top + NumChannels*(laneH+gap) + waveH + 30
		img := image.NewRGBA(image.Rect(0, 0, w, h))
		fillRect(img, img.Bounds(), plotBG)
		bars := s.Intro + s.Bars
		steps := bars * StepsPerBar
		xAt := func(step int) int { return left + int(math.Round(float64(step)/float64(steps)*float64(w-left-right))) }
		bottom := h - 30
		fillRect(img, image.Rect(left, top-22, xAt(s.Intro*StepsPerBar), bottom), plotIntro)
		for ch := range NumChannels {
			y0 := top + ch*(laneH+gap)
			fillRect(img, image.Rect(xAt(s.Intro*StepsPerBar), y0, w-right, y0+laneH), plotLane)
			mediacore.DrawLabel(img, image.Pt(8, y0+laneH/2-6), strings.ToUpper(ChannelNames[ch]), 2, plotColors[ch], plotPill)
		}
		for bar := 0; bar <= bars; bar++ {
			fillRect(img, image.Rect(xAt(bar*StepsPerBar), top-22, xAt(bar*StepsPerBar)+1, bottom), plotBar)
		}
		for _, sec := range s.Sections {
			x := xAt(sec.StartBar * StepsPerBar)
			fillRect(img, image.Rect(x, top-40, x+2, bottom), plotSection)
			mediacore.DrawLabel(img, image.Pt(x+6, top-40), strings.ToUpper(sec.Name), 2, plotLabel, plotPill)
		}
		for _, ch := range s.Chords {
			mediacore.DrawLabel(img, image.Pt(xAt(ch.Bar*StepsPerBar)+4, top-20), plotChord(ch), 1, plotLabel, plotPill)
		}
		for ch := range NumChannels {
			y0 := top + ch*(laneH+gap)
			lo, hi := 1000, -1000
			for _, n := range s.Channels[ch] {
				lo, hi = min(lo, n.Pitch), max(hi, n.Pitch)
			}
			if ch == Drums {
				lo, hi = 0, 2
			}
			rows := hi - lo + 1
			rowH := max(2, (laneH-6)/rows)
			for _, n := range s.Channels[ch] {
				row := n.Pitch - lo
				if ch == Drums {
					row = map[int]int{Kick: 0, Snare: 1, Hat: 2}[n.Pitch]
				}
				y := y0 + laneH - 3 - (row+1)*(laneH-6)/rows
				x0, x1 := xAt(n.Step), xAt(n.Step+n.Len)
				fillRect(img, image.Rect(x0, y, max(x0+2, x1-1), y+rowH), plotColors[ch])
			}
		}
		// The mix's waveform, min and max per column, shows the tails wrapped into the loop's start.
		y0 := top + NumChannels*(laneH+gap)
		mid := y0 + waveH/2
		var peak float64
		for _, v := range r.Mix {
			peak = max(peak, math.Abs(v))
		}
		for x := left; x < w-right; x++ {
			f0 := int(float64(x-left) / float64(w-left-right) * float64(s.Frames))
			f1 := min(s.Frames, int(float64(x-left+1)/float64(w-left-right)*float64(s.Frames)))
			a, b := 0.0, 0.0
			for _, v := range r.Mix[f0:f1] {
				a, b = min(a, v), max(b, v)
			}
			fillRect(img, image.Rect(x, mid-int(b/peak*waveH/2), x+1, mid-int(a/peak*waveH/2)+1), plotWave)
		}
		mediacore.DrawLabel(img, image.Pt(8, mid-6), "MIX", 2, plotWave, plotPill)
		lx := xAt(s.Intro * StepsPerBar)
		fillRect(img, image.Rect(lx-1, top-22, lx+2, bottom), plotLoop)
		mediacore.DrawLabel(img, image.Pt(lx+6, bottom+6), fmt.Sprintf("LOOP START  FRAME %d", s.LoopStart), 2, plotLoop, plotPill)
		fillRect(img, image.Rect(w-right-2, top-22, w-right+1, bottom), plotLoop)
		end := fmt.Sprintf("LOOP END  FRAME %d", s.Frames)
		mediacore.DrawLabel(img, image.Pt(w-right-mediacore.LabelWidth(end, 2)-6, bottom+6), end, 2, plotLoop, plotPill)
		var prog []string
		for _, ch := range s.Chords[s.Intro : s.Intro+s.Bars/4] {
			prog = append(prog, plotChord(ch))
		}
		title := fmt.Sprintf("%s  %s %s  %g BPM  %d INTRO + %d LOOP BARS  SEED %d  A: %s", s.Mood.Name, s.Key, s.Scale.Name, s.BPM, s.Intro, s.Bars, c.seed, strings.Join(prog, " "))
		mediacore.DrawLabel(img, image.Pt(8, 6), strings.ToUpper(strings.ReplaceAll(title, "#", " SHARP")), 2, plotLabel, plotPill)
		if err := mediaexr.WritePNG(filepath.Join(dir, "music-"+c.mood+".png"), img); err != nil {
			t.Fatal(err)
		}
	}
}
