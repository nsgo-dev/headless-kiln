// Package mediaflash is kiln flashcheck's photosensitive flash analysis, after the Harding FPA and the Trace Center's PEAT: it loads frame sequences from PNG frames, GIFs, sheets and scene renders, runs NSGo Game's analyser (pkg/a11y/flash) over them, and reports and plots what it finds.
//
// The analyser runs the general flash and red flash tests of WCAG 2.2 success criterion 2.3.1 and, unless Options.SkipPatterns, the regular pattern test of ITU-R BT.1702 and XAG 118; its package documentation gives the definitions and their sources. Kiln adds the input loaders, the -viewing presets' names, 1-based frame numbers, results rounded to four decimals and the plot.
package mediaflash

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/nsgo-dev/nsgo-game/pkg/a11y/flash"
)

// Thresholds of WCAG 2.2's general flash and red flash definitions, as the analyser applies them.
const (
	// GeneralDelta is a general flash transition's least change in relative luminance: 10% of the maximum, 1.0.
	GeneralDelta = flash.GeneralDelta
	// DarkerLimit is the relative luminance the darker state of a general flash transition must be below.
	DarkerLimit = flash.DarkerLimit
	// MaxFlashes is the most flashes allowed in any one second.
	MaxFlashes = flash.MaxFlashes
	// DefaultArea is the default area limit: 25% of the frame, or of a 10 degree field.
	DefaultArea = flash.DefaultArea
	// MinPatternPairs is the fewest light-dark stripe pairs of a pattern: "more than five".
	MinPatternPairs = flash.MinPatternPairs
	// MaxPatternEdge bounds the pattern samples along a frame's longer side: the analyser samples patterns at twice the grid's resolution, so stripes down to two pixels of a 640-pixel frame stay resolved and finer ones blend to grey.
	MaxPatternEdge = 2 * MaxGridEdge
)

// Kinds of flash.
const (
	KindGeneral = "general"
	KindRed     = "red"
	KindPattern = "pattern"
)

// Motions of a pattern.
const (
	// MotionStationary stripes stay where they are.
	MotionStationary = string(flash.MotionStationary)
	// MotionChanging stripes change direction, oscillate, flash or reverse in contrast, or move too fast to tell which.
	MotionChanging = string(flash.MotionChanging)
	// MotionDrifting stripes flow smoothly in one direction, which BT.1702 exempts.
	MotionDrifting = string(flash.MotionDrifting)
)

// kindOf names the analyser's kinds as Kiln's documents do.
var kindOf = map[flash.Kind]string{flash.KindFlash: KindGeneral, flash.KindRedFlash: KindRed, flash.KindPattern: KindPattern}

// Viewing is what the area limit is a share of.
type Viewing string

// Viewing presets.
const (
	// ViewingTV measures against the whole frame, as ITU-R BT.1702 and Ofcom measure against the screen: content viewed at television distance.
	ViewingTV Viewing = "tv"
	// ViewingDesktop measures against any 10 degree field, a 341 x 256 rectangle of the frame shown at 1024 x 768 (WCAG's note 1, a 15 to 17 inch screen at 22 to 26 inches): a third of the frame's width and height.
	ViewingDesktop Viewing = "desktop"
)

// Viewings lists the presets.
func Viewings() []string { return []string{string(ViewingTV), string(ViewingDesktop)} }

// ParseViewing reads a preset name.
func ParseViewing(s string) (Viewing, error) {
	switch v := Viewing(s); v {
	case ViewingTV, ViewingDesktop:
		return v, nil
	}
	return "", fmt.Errorf("unknown viewing %q; want tv or desktop", s)
}

// Options tune Analyze.
type Options struct {
	// Area is the area limit, a share of the frame or field in (0, 1]; 0 means DefaultArea.
	Area float64
	// Viewing is what Area is a share of; empty means ViewingTV.
	Viewing Viewing
	// Loop plays the sequence repeatedly, so flashes across the seam count and the reported windows start within one play.
	Loop bool
	// SkipPatterns leaves out the regular pattern test.
	SkipPatterns bool
}

// Window is a run of failing one-second windows, or for KindPattern of consecutive failing frames: from the start of the first to the end of the last, with the most flashes and the largest area any of them had.
type Window struct {
	Kind string `json:"kind"`
	// StartFrame and EndFrame are 1-based; EndFrame is below StartFrame when a looping window wraps.
	StartFrame int     `json:"startFrame"`
	EndFrame   int     `json:"endFrame"`
	StartTime  float64 `json:"startTime"`
	EndTime    float64 `json:"endTime"`
	// Flashes is the most flashes any cell made in one second, half its transitions; patterns have none.
	Flashes float64 `json:"flashes,omitempty"`
	// Area is the share of the frame or field flashing more than three times a second, or inside a pattern.
	Area float64 `json:"area"`
	// Pairs is a pattern's most light-dark stripe pairs, and Motion MotionChanging when any of its frames changes, else MotionStationary.
	Pairs  int    `json:"pairs,omitempty"`
	Motion string `json:"motion,omitempty"`
}

// Summary is one test's worst second.
type Summary struct {
	Pass bool `json:"pass"`
	// MaxFlashes is the most flashes any cell made in any second; MaxArea the largest share flashing more than three times in a second.
	MaxFlashes float64 `json:"maxFlashes"`
	MaxArea    float64 `json:"maxArea"`
}

// PatternSummary is the pattern test's worst frame.
type PatternSummary struct {
	Pass bool `json:"pass"`
	// MaxArea is the largest share of the frame or field inside patterns that do not drift, and MaxPairs the most light-dark pairs of any pattern.
	MaxArea  float64 `json:"maxArea"`
	MaxPairs int     `json:"maxPairs"`
	// DriftFrames counts the frames with a pattern flowing smoothly in one direction, which is exempt from the test.
	DriftFrames int `json:"driftFrames"`
}

// FrameStat is one frame's line on the plot.
type FrameStat struct {
	// Luminance is the frame's mean relative luminance, and Color its mean colour.
	Luminance float64
	Color     [3]uint8
	// GeneralArea and RedArea are the flashing shares of the one-second window starting at the frame.
	GeneralArea, RedArea float64
	// GeneralFail and RedFail say a failing window covers the frame.
	GeneralFail, RedFail bool
	// PatternArea is the frame's share inside a pattern that does not drift, and PatternFail says it is over the limit.
	PatternArea float64
	PatternFail bool
}

// Result is what Analyze found.
type Result struct {
	Pass      bool    `json:"pass"`
	Frames    int     `json:"frames"`
	Duration  float64 `json:"duration"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	GridW     int     `json:"gridWidth"`
	GridH     int     `json:"gridHeight"`
	Loop      bool    `json:"loop"`
	Viewing   Viewing `json:"viewing"`
	AreaLimit float64 `json:"areaLimit"`
	General   Summary `json:"general"`
	Red       Summary `json:"red"`
	// Pattern is nil when the pattern test is skipped.
	Pattern *PatternSummary `json:"pattern,omitempty"`
	// Windows are the failing windows, general ones first, then red ones and patterns, each kind in time order.
	Windows []Window `json:"windows"`
	// PerFrame are the frames' plot lines.
	PerFrame []FrameStat `json:"-"`
}

// Validate fills in o's defaults and checks it.
func (o *Options) Validate() error {
	if o.Area == 0 {
		o.Area = DefaultArea
	}
	if !(o.Area > 0 && o.Area <= 1) {
		return fmt.Errorf("area must lie in (0, 1], got %g", o.Area)
	}
	if o.Viewing == "" {
		o.Viewing = ViewingTV
	}
	if _, err := ParseViewing(string(o.Viewing)); err != nil {
		return err
	}
	return nil
}

// Analyze runs the general flash, red flash and pattern tests on seq.
func Analyze(seq *Sequence, opt Options) (*Result, error) {
	if err := opt.Validate(); err != nil {
		return nil, err
	}
	if seq.Len() == 0 {
		return nil, errors.New("no frames to analyse")
	}
	viewing := flash.ViewingTV
	if opt.Viewing == ViewingDesktop {
		viewing = flash.ViewingDesktop
	}
	a, err := flash.New(flash.Options{Viewing: viewing, Area: opt.Area, Grid: MaxGridEdge, Background: seq.bg, Loop: opt.Loop, SkipPatterns: opt.SkipPatterns, FrameStats: true})
	if err != nil {
		return nil, err
	}
	i := 0
	if err := seq.each(func(img image.Image) error {
		err := a.AddFor(img, seq.Durations[i])
		i++
		return err
	}); err != nil {
		return nil, err
	}
	r := a.Report()
	res := &Result{Pass: r.OK(), Frames: r.Frames, Duration: round4(r.Duration), Width: r.Width, Height: r.Height, GridW: r.GridWidth, GridH: r.GridHeight, Loop: opt.Loop, Viewing: opt.Viewing, AreaLimit: opt.Area, Windows: make([]Window, 0, len(r.Windows))}
	res.General = Summary{Pass: r.Flash.Pass, MaxFlashes: round4(r.Flash.MaxFlashes), MaxArea: round4(r.Flash.MaxArea)}
	res.Red = Summary{Pass: r.RedFlash.Pass, MaxFlashes: round4(r.RedFlash.MaxFlashes), MaxArea: round4(r.RedFlash.MaxArea)}
	if p := r.Pattern; p != nil {
		res.Pattern = &PatternSummary{Pass: p.Pass, MaxArea: round4(p.MaxArea), MaxPairs: p.MaxPairs, DriftFrames: p.DriftFrames}
	}
	for _, w := range r.Windows {
		res.Windows = append(res.Windows, Window{Kind: kindOf[w.Kind], StartFrame: w.FirstFrame + 1, EndFrame: w.LastFrame + 1, StartTime: round4(w.Start), EndTime: round4(w.End), Flashes: round4(w.Flashes), Area: round4(w.Area), Pairs: w.Pairs, Motion: string(w.Motion)})
	}
	res.PerFrame = make([]FrameStat, len(r.FrameStats))
	for i, st := range r.FrameStats {
		res.PerFrame[i] = FrameStat{Luminance: st.Luminance, Color: st.Color, GeneralArea: st.FlashArea, RedArea: st.RedFlashArea, GeneralFail: st.FlashFail, RedFail: st.RedFlashFail, PatternArea: st.PatternArea, PatternFail: st.PatternFail}
	}
	return res, nil
}

// round4 rounds to four decimals, so documents do not carry the last bits of a sum.
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }
