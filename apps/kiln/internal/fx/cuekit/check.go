package cuekit

import (
	"errors"
	"fmt"
	"image"
	"image/color"
	"io/fs"
	"math"
	"os"
	"strings"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/cues"
	"github.com/nsgo-dev/nsgo-game/pkg/cues/cuefx"
	"github.com/nsgo-dev/nsgo/core"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaflash"
)

// Simulation constants: the checks step NSGo Game's cuefx runner at simFPS. flashSeconds is how long the flash check fires a flash for, long enough for every one-second window to see a repeating flash in full; flashW and flashH are the size of the frames it analyses, which the analysis averages down to cells anyway; target is the target every simulated cue fires on.
const (
	simFPS         = 60
	flashSeconds   = 3
	flashW, flashH = 96, 54
	target         = "target"
)

var frame = time.Second / simFPS

// ShakeTrace is a shake as cuefx's runner plays it: the camera offset sampled at 240 Hz, four times a 60 Hz frame so the peaks of its 24 Hz wobble are not missed, from the cue's firing until it ends, and the largest offset.
type ShakeTrace struct {
	X, Y     []float64
	Peak     float64
	Duration time.Duration
}

// traceShake fires a cue holding only s on a cuefx runner and samples Runner.ShakeOffset, the offset the game adds to its camera.
func traceShake(tag string, s cues.Shake) *ShakeTrace {
	r, err := cuefx.NewRunner(&cues.Set{Version: cues.CurrentVersion, Cues: []cues.Cue{{Tag: tag, Once: true, Shake: &s}}}, cuefx.Config{})
	tr := &ShakeTrace{Duration: time.Duration(s.Duration)}
	if err != nil {
		return tr
	}
	r.Dispatch(cues.Event{Tag: tag, Target: target, Instance: "1", Kind: cues.EventExecuted, Step: 1})
	step := frame / 4
	for t := time.Duration(0); t < tr.Duration; t += step {
		x, y := r.ShakeOffset()
		tr.X, tr.Y = append(tr.X, float64(x)), append(tr.Y, float64(y))
		tr.Peak = math.Max(tr.Peak, math.Hypot(float64(x), float64(y)))
		r.Update(step)
	}
	return tr
}

// flashFrame is one frame of a flash: bg with the middle coverage share of it tinted by c at alpha a, as a sprite filling that share shows cuefx's FlashState.
func flashFrame(w, h int, bg color.NRGBA, c core.Color, a float64, coverage float64) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	side := math.Sqrt(coverage)
	rw, rh := int(math.Round(float64(w)*side)), int(math.Round(float64(h)*side))
	x0, y0 := (w-rw)/2, (h-rh)/2
	ca := float64(uint32(c)&0xff) / 255 * a
	mix := func(b uint8, shift uint) uint8 {
		v := float64(uint32(c) >> shift & 0xff)
		return uint8(math.Round(float64(b) + (v-float64(b))*ca))
	}
	tint := color.NRGBA{mix(bg.R, 24), mix(bg.G, 16), mix(bg.B, 8), 255}
	for y := range h {
		for x := range w {
			px := bg
			if x >= x0 && x < x0+rw && y >= y0 && y < y0+rh {
				px = tint
			}
			img.SetNRGBA(x, y, px)
		}
	}
	return img
}

// analyseFlash fires a cue holding only fl rate times a second on a cuefx runner for flashSeconds, draws each 60 Hz frame from Runner.FlashState over coverage of the screen, and runs the frames through kiln flashcheck's analysis.
func analyseFlash(tag string, fl cues.Flash, rate, coverage float64, background string) (*mediaflash.Result, error) {
	bg, err := mediaflash.ParseBackground(strings.TrimPrefix(background, "#"))
	if err != nil {
		return nil, fmt.Errorf("cuekit: background: %w", err)
	}
	r, err := cuefx.NewRunner(&cues.Set{Version: cues.CurrentVersion, Cues: []cues.Cue{{Tag: tag, Once: true, Flash: &fl}}}, cuefx.Config{})
	if err != nil {
		return nil, fmt.Errorf("cuekit: %w", err)
	}
	seq, err := mediaflash.NewSequence(flashW, flashH, bg, "cue")
	if err != nil {
		return nil, err
	}
	frames := flashSeconds * simFPS
	fired := 0
	for i := range frames {
		t := float64(i) / simFPS
		for float64(fired)/rate <= t+1e-9 {
			fired++
			r.Dispatch(cues.Event{Tag: tag, Target: target, Instance: fmt.Sprint(fired), Kind: cues.EventExecuted, Step: uint64(i + 1)})
		}
		c, a := core.Color(0), float32(0)
		if col, alpha, ok := r.FlashState(target); ok {
			c, a = col, alpha
		}
		if err := seq.Add(flashFrame(flashW, flashH, bg, c, float64(a), coverage), 1.0/simFPS); err != nil {
			return nil, err
		}
		r.Update(frame)
	}
	return mediaflash.Analyze(seq, mediaflash.Options{SkipPatterns: true})
}

// Verify reads the cue file at cueFile back with NSGo Game's cues.Parse and fires every cue on a cuefx runner whose files come from root, as a game's would: every particle file must load and every sound file must be there. It returns the set.
func Verify(root, cueFile string) (*cues.Set, error) {
	data, err := os.ReadFile(cueFile)
	if err != nil {
		return nil, err
	}
	set, err := cues.Parse(data)
	if err != nil {
		return nil, err
	}
	fsys := os.DirFS(root)
	var errs []error
	r, err := cuefx.NewRunner(set, cuefx.Config{
		FS:      fsys,
		OnError: func(ev cues.Event, err error) { errs = append(errs, fmt.Errorf("%s: %w", ev.Tag, err)) },
		PlaySound: func(s cues.Sound, ev cues.Event) func() {
			if _, err := fs.Stat(fsys, s.File); err != nil {
				errs = append(errs, fmt.Errorf("%s: sound: %w", ev.Tag, err))
			}
			return nil
		},
	})
	if err != nil {
		return nil, err
	}
	for i, c := range set.Cues {
		kind := cues.EventExecuted
		if !c.Once {
			kind = cues.EventAdded
		}
		r.Dispatch(cues.Event{Tag: c.Tag, Target: target, Instance: "verify", Kind: kind, Step: uint64(i + 1)})
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return set, nil
}
