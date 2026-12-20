package mediamusic

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

// TestPlotAdaptiveTimeline plays an adaptive piece through NSGo Game's InteractiveMusic as a game would, calm, tense when a threat appears, combat through the danger stinger, victory and back to calm, each switch asked for mid-bar, and draws each clip's waveform where the runtime scheduled it, faded by the resource's rules, on the shared bar grid, with their sum and the request and landing of each switch. Set KILN_MUSIC_PLOTS to a directory to write it.
func TestPlotAdaptiveTimeline(t *testing.T) {
	dir := os.Getenv("KILN_MUSIC_PLOTS")
	if dir == "" {
		t.Skip("set KILN_MUSIC_PLOTS to a directory to render the plots")
	}
	a := composeAdaptive(t, SyncBar, nil)
	h := startAdaptive(t, a)
	b := a.Base
	spb := 60 / float64(h.piece.BPM)
	sample := time.Duration(math.Ceil(1e9 / float64(b.Rate)))
	beatAt := func(from time.Time, n float64) time.Time { return from.Add(time.Duration(math.Round(n * spb * 1e9))) }
	t0 := h.app.Clock.Now()
	if err := h.im.Play("calm"); err != nil {
		t.Fatal(err)
	}
	h.app.Settle()
	type event struct {
		at, land time.Time
		to       string
	}
	var events []event
	type segment struct {
		clip       string
		start, end time.Time
	}
	segs := []segment{{clip: "calm", start: t0}}
	// switch asks for to at beat req of the clip playing since from, and returns when the runtime started each clip it scheduled: to, or a stinger and then to.
	switchTo := func(from time.Time, req float64, to string, expect ...string) []time.Time {
		at := beatAt(from, req)
		h.app.Advance(at.Sub(h.app.Clock.Now()))
		if err := h.im.SwitchTo(to); err != nil {
			t.Fatal(err)
		}
		h.app.Settle()
		var out []time.Time
		guess := at
		for _, clip := range expect {
			var found time.Time
			for n := 0.0; n <= 3*BeatsPerBar && found.IsZero(); n++ {
				if got, ok := h.landed(clip, beatAt(from, math.Ceil(req)+n), sample); ok && got.After(guess.Add(-sample)) {
					found = got
				}
			}
			if found.IsZero() {
				t.Fatalf("%s does not start after %v", clip, guess)
			}
			out = append(out, found)
			// A stinger arms the clip after it once it starts playing.
			h.app.Advance(found.Sub(h.app.Clock.Now()) + time.Millisecond)
			guess = found
			from = found
			req = 0
		}
		events = append(events, event{at: at, land: out[0], to: to})
		return out
	}
	tense := switchTo(t0, 2*BeatsPerBar+2.5, "tense", "tense")
	segs[0].end = tense[0]
	segs = append(segs, segment{clip: "tense", start: tense[0]})
	combat := switchTo(tense[0], 5.25, "combat", Danger, "combat")
	segs[1].end = combat[0]
	segs = append(segs, segment{Danger, combat[0], combat[1]}, segment{clip: "combat", start: combat[1]})
	victory := switchTo(combat[1], 9.6, Victory, Victory, "calm")
	segs[3].end = victory[0]
	segs = append(segs, segment{Victory, victory[0], victory[1]}, segment{"calm", victory[1], beatAt(victory[1], 2*BeatsPerBar)})
	end := segs[len(segs)-1].end
	h.im.Close()

	// rule finds the transition the runtime takes from one clip to another: exact first, then from *.
	rule := func(from, to string) (fadeOut, fadeIn float64) {
		for _, any := range []bool{false, true} {
			for _, tr := range h.piece.Transitions {
				if tr.To == to && (tr.From == from || any && tr.From == "*") {
					return float64(tr.FadeOut), float64(tr.FadeIn)
				}
			}
		}
		return 0, 0
	}
	frameOf := func(at time.Time) int { return int(math.Round(at.Sub(t0).Seconds() * float64(b.Rate))) }
	total := frameOf(end)
	mixes := map[string][]float64{}
	lanes := []string{}
	for _, lv := range a.Levels {
		mixes[lv.Name] = render(t, lv.Song).Mix
		lanes = append(lanes, lv.Name)
	}
	for _, st := range a.Stingers {
		mixes[st.Name] = render(t, st.Song).Mix
	}
	lanes = append(lanes, Danger, Victory)
	laneAudio := map[string][]float64{}
	played := make([]float64, total)
	for i, sg := range segs {
		x := mixes[sg.clip]
		loop := !slices.Contains(StingerNames, sg.clip)
		var fadeOut, fadeIn float64
		if i+1 < len(segs) && sg.clip != Danger && sg.clip != Victory {
			fadeOut, _ = rule(sg.clip, segs[i+1].clip)
			if segs[i+1].clip == Danger {
				fadeOut, _ = rule(sg.clip, "combat")
			}
		}
		if i > 0 && segs[i-1].clip != Danger && segs[i-1].clip != Victory {
			_, fadeIn = rule(segs[i-1].clip, sg.clip)
		}
		f0, f1 := frameOf(sg.start), frameOf(sg.end)
		out, in := int(fadeOut*float64(b.Rate)), int(fadeIn*float64(b.Rate))
		if laneAudio[sg.clip] == nil {
			laneAudio[sg.clip] = make([]float64, total)
		}
		for f := f0; f < min(total, f1+out); f++ {
			k := f - f0
			if !loop && k >= len(x) {
				break
			}
			g := 1.0
			if in > 0 && k < in {
				g = float64(k) / float64(in)
			}
			if f >= f1 {
				g *= 1 - float64(f-f1)/float64(out)
			}
			v := x[k%len(x)] * g
			laneAudio[sg.clip][f] += v
			played[f] += v
		}
	}
	var peak float64
	for _, v := range played {
		peak = max(peak, math.Abs(v))
	}

	const (
		w, left, right = 1800, 130, 20
		top            = 70
		laneH, gap     = 84, 8
	)
	rows := append(slices.Clone(lanes), "played")
	h0 := top + len(rows)*(laneH+gap) + 40
	img := image.NewRGBA(image.Rect(0, 0, w, h0))
	fillRect(img, img.Bounds(), plotBG)
	xAt := func(f int) int { return left + int(math.Round(float64(f)/float64(total)*float64(w-left-right))) }
	bottom := top + len(rows)*(laneH+gap)
	laneColor := map[string]color.RGBA{"calm": plotColors[Bass], "tense": plotColors[Arp], "combat": plotColors[Lead], Danger: plotLoop, Victory: plotColors[Harmony], "played": plotWave}
	for r, name := range rows {
		y0 := top + r*(laneH+gap)
		fillRect(img, image.Rect(left, y0, w-right, y0+laneH), plotLane)
		mediacore.DrawLabel(img, image.Pt(8, y0+laneH/2-6), strings.ToUpper(name), 2, laneColor[name], plotPill)
	}
	barFrames := b.FrameAt(StepsPerBar)
	for bar, f := 0, 0; f <= total; bar, f = bar+1, b.FrameAt((bar+1)*StepsPerBar) {
		fillRect(img, image.Rect(xAt(f), top-8, xAt(f)+1, bottom), plotBar)
		if bar%2 == 0 {
			mediacore.DrawLabel(img, image.Pt(xAt(f)+3, top-24), fmt.Sprint(bar+1), 1, plotLabel, plotPill)
		}
	}
	for r, name := range rows {
		y0 := top + r*(laneH+gap)
		mid := y0 + laneH/2
		x := played
		if name != "played" {
			x = laneAudio[name]
		}
		for px := left; px < w-right; px++ {
			f0 := int(float64(px-left) / float64(w-left-right) * float64(total))
			f1 := min(total, int(float64(px-left+1)/float64(w-left-right)*float64(total)))
			lo, hi := 0.0, 0.0
			for _, v := range x[f0:f1] {
				lo, hi = min(lo, v), max(hi, v)
			}
			if hi-lo > 0 {
				fillRect(img, image.Rect(px, mid-int(hi/peak*laneH/2), px+1, mid-int(lo/peak*laneH/2)+1), laneColor[name])
			}
		}
	}
	for _, e := range events {
		xr, xl := xAt(frameOf(e.at)), xAt(frameOf(e.land))
		for y := top - 8; y < bottom; y += 6 {
			fillRect(img, image.Rect(xr, y, xr+1, y+3), plotLabel)
		}
		fillRect(img, image.Rect(xl-1, top-8, xl+2, bottom), plotLoop)
		mediacore.DrawLabel(img, image.Pt(xr+4, bottom+6), "ASK "+strings.ToUpper(e.to), 1, plotLabel, plotPill)
		mediacore.DrawLabel(img, image.Pt(xl+4, bottom+20), "LANDS", 1, plotLoop, plotPill)
	}
	title := fmt.Sprintf("%s  %s %s  %g BPM  %d BARS A LEVEL  BAR %d FRAMES  SWITCHES ON THE BAR", b.Mood.Name, b.Key, b.Scale.Name, b.BPM, b.Bars, barFrames)
	mediacore.DrawLabel(img, image.Pt(8, 6), strings.ToUpper(title), 2, plotLabel, plotPill)
	if err := mediaexr.WritePNG(filepath.Join(dir, "music-adaptive.png"), img); err != nil {
		t.Fatal(err)
	}
}
