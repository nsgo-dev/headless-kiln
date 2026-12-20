// Package mediaflash is kiln flashcheck's photosensitive flash analysis, after the Harding FPA and the Trace Center's PEAT: it finds the general flashes and red flashes of WCAG 2.2 success criteria 2.3.1 and 2.3.2 in a frame sequence and fails one-second windows holding more than three flashes over too large an area.
//
// The definitions it follows:
//   - Understanding SC 2.3.1, Three Flashes or Below Threshold: https://www.w3.org/WAI/WCAG22/Understanding/three-flashes-or-below-threshold.html
//   - WCAG 2.2 glossary, general flash and red flash thresholds: https://www.w3.org/TR/WCAG22/#dfn-general-flash-and-red-flash-thresholds
//   - WCAG 2.2 glossary, relative luminance: https://www.w3.org/TR/WCAG22/#dfn-relative-luminance
//   - ITU-R BT.1702, the broadcast guidance whose area limit is a quarter of the screen: https://www.itu.int/rec/R-REC-BT.1702
//
// A general flash is "a pair of opposing changes in relative luminance of 10% or more of the maximum relative luminance (1.0) where the relative luminance of the darker image is below 0.80". A transition is the change between adjacent peaks and valleys of a cell's luminance over time (the glossary's note 2), so each cell's luminance is segmented into alternating extremes at least GeneralDelta apart, and a transition counts when its darker end is below DarkerLimit.
//
// A red flash is "any pair of opposing transitions involving a saturated red", which the glossary's note 3 (the working definition of ISO 9241-391) makes "one transition is either to or from a state with a value R/(R + G + B) that is greater than or equal to 0.8, and the difference between states is more than 0.2 (unitless) in the CIE 1976 UCS chromaticity diagram". A cell's state moves on each time its chromaticity leaves the last state by more than RedChromaDelta, and the move counts when either state is saturated red.
//
// A flash is two transitions, so a cell flashes more than three times in a window holding seven transitions or more. A window fails when the cells flashing that often cover more than the area limit: of the whole frame for ViewingTV, or of any 10 degree field for ViewingDesktop.
//
// A third test, unless Options.SkipPatterns, fails frames whose regular high-contrast stripe patterns cover more than the area limit, after ITU-R BT.1702's and Ofcom's pattern guidance and XAG 118; pattern.go gives its sources and the rule.
//
// NSGo Game has an analyser of its own, AnalyzePhotosensitivity in pkg/gametest, but it lives in a test package (it imports testing) and follows WCAG 2.0's red flash definition; Kiln keeps this one until https://github.com/nsgo-dev/nsgo-game/issues/4147 moves it into a non-test package with WCAG 2.2's definitions.
package mediaflash

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Thresholds of WCAG 2.2's general flash and red flash definitions.
const (
	// GeneralDelta is a general flash transition's least change in relative luminance: 10% of the maximum, 1.0.
	GeneralDelta = 0.10
	// DarkerLimit is the relative luminance the darker state of a general flash transition must be below.
	DarkerLimit = 0.80
	// RedRatio is the least R/(R+G+B) of a saturated red, on linear components.
	RedRatio = 0.8
	// RedChromaDelta is the chromaticity distance in CIE 1976 u'v' a red flash transition must exceed.
	RedChromaDelta = 0.2
	// MaxFlashes is the most flashes allowed in any one second.
	MaxFlashes = 3
	// DefaultArea is the default area limit: 25% of the frame, or of a 10 degree field (0.006 steradians).
	DefaultArea = 0.25
)

// minTransitions is the transitions in a window that make more than MaxFlashes flashes.
const minTransitions = 2*MaxFlashes + 1

// d65 is the D65 white point's u'v' chromaticity, which black, with no chromaticity of its own, takes.
var d65 = [2]float64{0.19784, 0.46832}

// Kinds of flash.
const (
	KindGeneral = "general"
	KindRed     = "red"
	KindPattern = "pattern"
)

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

// cellState is what a frame shows in one cell.
type cellState struct {
	lum    float64
	u, v   float64
	redSat bool
}

func stateOf(r, g, b uint16) cellState {
	lr, lg, lb := float64(r)/65535, float64(g)/65535, float64(b)/65535
	s := cellState{lum: 0.2126*lr + 0.7152*lg + 0.0722*lb}
	if sum := lr + lg + lb; sum > 0 {
		s.redSat = lr/sum >= RedRatio
	}
	// sRGB (D65) to CIE XYZ, then CIE 1976 UCS u'v'
	x := 0.4124564*lr + 0.3575761*lg + 0.1804375*lb
	y := 0.2126729*lr + 0.7151522*lg + 0.0721750*lb
	z := 0.0193339*lr + 0.1191920*lg + 0.9503041*lb
	if d := x + 15*y + 3*z; d > 0 {
		s.u, s.v = 4*x/d, 9*y/d
	} else {
		s.u, s.v = d65[0], d65[1]
	}
	return s
}

// zigzag segments one cell's luminance into alternating extremes at least GeneralDelta apart.
type zigzag struct {
	anchor, ext float64
	lo, hi      float64
	extFrame    int
	dir         int8
}

// eps absorbs the rounding of 16-bit samples at a threshold.
const eps = 1e-6

// step takes the luminance at frame i and returns the frame a transition just confirmed ends at with its darker end, or -1.
func (z *zigzag) step(i int, v float64) (int, float64) {
	switch z.dir {
	case 0:
		switch {
		case v-z.lo >= GeneralDelta-eps:
			z.anchor, z.dir, z.ext, z.extFrame = z.lo, 1, v, i
		case z.hi-v >= GeneralDelta-eps:
			z.anchor, z.dir, z.ext, z.extFrame = z.hi, -1, v, i
		default:
			z.lo, z.hi = min(z.lo, v), max(z.hi, v)
		}
	case 1:
		if v > z.ext {
			z.ext, z.extFrame = v, i
		} else if z.ext-v >= GeneralDelta-eps {
			f, darker := z.extFrame, z.anchor
			z.anchor, z.dir, z.ext, z.extFrame = z.ext, -1, v, i
			return f, darker
		}
	case -1:
		if v < z.ext {
			z.ext, z.extFrame = v, i
		} else if v-z.ext >= GeneralDelta-eps {
			f, darker := z.extFrame, z.ext
			z.anchor, z.dir, z.ext, z.extFrame = z.ext, 1, v, i
			return f, darker
		}
	}
	return -1, 0
}

// finish returns the last transition, still open at the end, or -1.
func (z *zigzag) finish() (int, float64) {
	if z.dir == 0 {
		return -1, 0
	}
	return z.extFrame, min(z.anchor, z.ext)
}

// Event bits of a cell in a frame: a transition of each kind ends there.
const (
	evGeneral uint8 = 1 << iota
	evRed
)

// Analyze runs the general flash and red flash tests on seq.
func Analyze(seq *Sequence, opt Options) (*Result, error) {
	if err := opt.Validate(); err != nil {
		return nil, err
	}
	n := seq.Len()
	if n == 0 {
		return nil, errors.New("no frames to analyse")
	}
	dur := seq.Duration()
	cycles := 1
	if opt.Loop {
		// one play to settle, one play of window starts and a second more for their windows to end in
		cycles = 2 + int(math.Ceil(1/dur-1e-9))
	}
	m := n * cycles
	times := make([]float64, m+1)
	for i := range m {
		times[i+1] = times[i] + seq.Durations[i%n]
	}
	cells := seq.GridW * seq.GridH

	events := make([][]uint8, m)
	zig := make([]zigzag, cells)
	red := make([]cellState, cells)
	for i := range m {
		f := seq.frames[i%n]
		ev := make([]uint8, cells)
		events[i] = ev
		for p := range cells {
			st := stateOf(f[3*p], f[3*p+1], f[3*p+2])
			z := &zig[p]
			if i == 0 {
				*z = zigzag{lo: st.lum, hi: st.lum}
				red[p] = st
				continue
			}
			if at, darker := z.step(i, st.lum); at >= 0 && darker < DarkerLimit {
				events[at][p] |= evGeneral
			}
			if a := red[p]; math.Hypot(st.u-a.u, st.v-a.v) > RedChromaDelta {
				if a.redSat || st.redSat {
					ev[p] |= evRed
				}
				red[p] = st
			}
		}
	}
	for p := range cells {
		if at, darker := zig[p].finish(); at >= 0 && darker < DarkerLimit {
			events[at][p] |= evGeneral
		}
	}

	s0, s1 := 0, n
	if opt.Loop {
		s0, s1 = n, 2*n
	}
	res := &Result{Frames: n, Duration: round4(dur), Width: seq.Width, Height: seq.Height, GridW: seq.GridW, GridH: seq.GridH, Loop: opt.Loop, Viewing: opt.Viewing, AreaLimit: opt.Area, PerFrame: make([]FrameStat, n), Windows: []Window{}}
	area := newAreaMeter(seq.GridW, seq.GridH, opt.Viewing)
	kinds := [2]struct {
		bit  uint8
		name string
		cnt  []uint16
		sum  *Summary
		run  *Window
		out  []Window
	}{{bit: evGeneral, name: KindGeneral, cnt: make([]uint16, cells), sum: &res.General}, {bit: evRed, name: KindRed, cnt: make([]uint16, cells), sum: &res.Red}}
	hi := s0
	for s := s0; s < s1; s++ {
		for hi < m && times[hi] < times[s]+1-1e-9 {
			for k := range kinds {
				for p, e := range events[hi] {
					if e&kinds[k].bit != 0 {
						kinds[k].cnt[p]++
					}
				}
			}
			hi++
		}
		for k := range kinds {
			kd := &kinds[k]
			most := uint16(0)
			for _, c := range kd.cnt {
				most = max(most, c)
			}
			a := area.measure(kd.cnt)
			flashes := float64(most) / 2
			kd.sum.MaxFlashes = max(kd.sum.MaxFlashes, flashes)
			kd.sum.MaxArea = max(kd.sum.MaxArea, a)
			if kd.bit == evGeneral {
				res.PerFrame[s-s0].GeneralArea = a
			} else {
				res.PerFrame[s-s0].RedArea = a
			}
			fail := a > opt.Area
			switch {
			case fail && kd.run == nil:
				kd.run = &Window{Kind: kd.name, StartFrame: s, StartTime: times[s], Flashes: flashes, Area: a}
				fallthrough
			case fail:
				kd.run.EndFrame, kd.run.EndTime = hi, times[hi]
				kd.run.Flashes, kd.run.Area = max(kd.run.Flashes, flashes), max(kd.run.Area, a)
			case kd.run != nil:
				kd.out = append(kd.out, *kd.run)
				kd.run = nil
			}
		}
		for k := range kinds {
			for p, e := range events[s] {
				if e&kinds[k].bit != 0 {
					kinds[k].cnt[p]--
				}
			}
		}
	}
	res.Pass = true
	for k := range kinds {
		kd := &kinds[k]
		if kd.run != nil {
			kd.out = append(kd.out, *kd.run)
		}
		kd.sum.Pass = len(kd.out) == 0
		kd.sum.MaxFlashes, kd.sum.MaxArea = round4(kd.sum.MaxFlashes), round4(kd.sum.MaxArea)
		res.Pass = res.Pass && kd.sum.Pass
		for _, w := range kd.out {
			// mark the frames the run covers, then report them as frames and times within one play
			for i := w.StartFrame; i < w.EndFrame; i++ {
				if kd.bit == evGeneral {
					res.PerFrame[i%n].GeneralFail = true
				} else {
					res.PerFrame[i%n].RedFail = true
				}
			}
			off := times[s0]
			w.StartTime, w.EndTime = round4(w.StartTime-off), round4(w.EndTime-off)
			w.StartFrame, w.EndFrame = w.StartFrame%n+1, (w.EndFrame-1)%n+1
			w.Flashes, w.Area = round4(w.Flashes), round4(w.Area)
			res.Windows = append(res.Windows, w)
		}
	}
	if !opt.SkipPatterns {
		analysePatterns(seq, opt, area, times[:n+1], res)
	}
	for i, f := range seq.frames {
		var sum [3]float64
		for p := range cells {
			for c := range 3 {
				sum[c] += float64(f[3*p+c]) / 65535
			}
		}
		st := &res.PerFrame[i]
		for c := range 3 {
			st.Color[c] = linearToSRGB8(sum[c] / float64(cells))
		}
		st.Luminance = 0.2126*sum[0]/float64(cells) + 0.7152*sum[1]/float64(cells) + 0.0722*sum[2]/float64(cells)
	}
	return res, nil
}

// round4 rounds to four decimals, so documents do not carry the last bits of a sum.
func round4(v float64) float64 { return math.Round(v*1e4) / 1e4 }

// areaMeter measures the share of cells flashing more than three times a second, of the frame or of the worst-placed field.
type areaMeter struct {
	w, h, fw, fh int
	field        bool
	sat          []int32
}

func newAreaMeter(w, h int, v Viewing) *areaMeter {
	a := &areaMeter{w: w, h: h, fw: w, fh: h}
	if v == ViewingDesktop {
		// 341 x 256 of 1024 x 768 is a 10 degree field
		a.fw = min(w, max(1, int(math.Round(float64(w)*341/1024))))
		a.fh = min(h, max(1, int(math.Round(float64(h)*256/768))))
		a.field = true
		a.sat = make([]int32, (w+1)*(h+1))
	}
	return a
}

// measureShare returns the share of source pixels counted in cnt, of the frame or of the fullest field, given each cell's pixels.
func (a *areaMeter) measureShare(cnt []uint16, cellArea []float64) float64 {
	total := 0.0
	if !a.field {
		n := 0
		for i, c := range cnt {
			n += int(c)
			total += cellArea[i]
		}
		return float64(n) / total
	}
	stride := a.w + 1
	in := make([]float64, (a.w+1)*(a.h+1))
	all := make([]float64, (a.w+1)*(a.h+1))
	for y := range a.h {
		ri, ra := 0.0, 0.0
		for x := range a.w {
			ri += float64(cnt[y*a.w+x])
			ra += cellArea[y*a.w+x]
			in[(y+1)*stride+x+1] = in[y*stride+x+1] + ri
			all[(y+1)*stride+x+1] = all[y*stride+x+1] + ra
		}
	}
	box := func(t []float64, x, y int) float64 {
		return t[(y+a.fh)*stride+x+a.fw] - t[y*stride+x+a.fw] - t[(y+a.fh)*stride+x] + t[y*stride+x]
	}
	best := 0.0
	for y := 0; y+a.fh <= a.h; y++ {
		for x := 0; x+a.fw <= a.w; x++ {
			best = max(best, box(in, x, y)/box(all, x, y))
		}
	}
	return best
}

// analysePatterns runs the pattern test over one play of seq, its frames starting at times, and records it in res.
func analysePatterns(seq *Sequence, opt Options, area *areaMeter, times []float64, res *Result) {
	n := seq.Len()
	sum := &PatternSummary{}
	res.Pattern = sum
	fail := make([]bool, n)
	motions := make([]string, n)
	tw, th := tiles(seq.patW, seq.patH)
	class := make([]string, tw*th)
	cnt := make([]uint16, seq.GridW*seq.GridH)
	for i, st := range seq.pats {
		if st.mask == nil {
			continue
		}
		in, out := st.in, st.out
		if opt.Loop {
			// the seam joins the last frame to the first
			if i == 0 {
				in = motionOf(seq.patLast.lum, seq.patFirst, seq.patW, seq.patH)
			}
			if i == n-1 {
				out = reversedAll(motionOf(seq.patFirst.lum, seq.patLast, seq.patW, seq.patH))
			}
		}
		sum.MaxPairs = max(sum.MaxPairs, st.pairs)
		// each tile's motion; drifting tiles are exempt, and a frame changes when any judged tile does
		drifts, judged := false, false
		motions[i] = MotionStationary
		for t := range class {
			class[t] = motionClass(tileMove(in, t), tileMove(out, t))
			switch class[t] {
			case MotionDrifting:
				drifts = true
			case MotionChanging:
				motions[i] = MotionChanging
			}
		}
		clear(cnt)
		for y := range seq.Height {
			py := y / seq.patK
			prow, trow, crow := py*seq.patW, py/patternTile*tw, seq.cellY[y]*seq.GridW
			for x := range seq.Width {
				px := x / seq.patK
				if j := prow + px; st.mask[j/64]&(1<<(j%64)) != 0 && class[trow+px/patternTile] != MotionDrifting {
					cnt[crow+seq.cellX[x]]++
					judged = true
				}
			}
		}
		if drifts {
			sum.DriftFrames++
		}
		if !judged {
			continue
		}
		a := area.measureShare(cnt, seq.cellArea)
		res.PerFrame[i].PatternArea = a
		sum.MaxArea = max(sum.MaxArea, a)
		fail[i] = a > opt.Area
		res.PerFrame[i].PatternFail = fail[i]
	}
	sum.MaxArea = round4(sum.MaxArea)
	// runs of failing frames; a looping run across the seam starts in the last play's tail
	first := 0
	if opt.Loop && fail[0] && fail[n-1] {
		for first < n && fail[first] {
			first++
		}
		if first == n {
			first = 0
		}
	}
	dur := times[n]
	for k := 0; k < n; {
		i := (first + k) % n
		if !fail[i] {
			k++
			continue
		}
		w := Window{Kind: KindPattern, StartFrame: i + 1, StartTime: round4(times[i]), Motion: MotionStationary}
		for k < n && fail[(first+k)%n] {
			j := (first + k) % n
			w.EndFrame, w.EndTime = j+1, times[j+1]
			if j < i {
				w.EndTime += dur
			}
			w.Area = max(w.Area, res.PerFrame[j].PatternArea)
			w.Pairs = max(w.Pairs, seq.pats[j].pairs)
			if motions[j] == MotionChanging {
				w.Motion = MotionChanging
			}
			k++
		}
		w.EndTime, w.Area = round4(w.EndTime), round4(w.Area)
		res.Windows = append(res.Windows, w)
	}
	sum.Pass = !slices.Contains(fail, true)
	res.Pass = res.Pass && sum.Pass
}

func (a *areaMeter) measure(cnt []uint16) float64 {
	if !a.field {
		n := 0
		for _, c := range cnt {
			if c >= minTransitions {
				n++
			}
		}
		return float64(n) / float64(len(cnt))
	}
	// summed-area table of the flashing cells, then the fullest field
	stride := a.w + 1
	for y := range a.h {
		row := int32(0)
		for x := range a.w {
			if cnt[y*a.w+x] >= minTransitions {
				row++
			}
			a.sat[(y+1)*stride+x+1] = a.sat[y*stride+x+1] + row
		}
	}
	best := int32(0)
	for y := 0; y+a.fh <= a.h; y++ {
		for x := 0; x+a.fw <= a.w; x++ {
			v := a.sat[(y+a.fh)*stride+x+a.fw] - a.sat[y*stride+x+a.fw] - a.sat[(y+a.fh)*stride+x] + a.sat[y*stride+x]
			best = max(best, v)
		}
	}
	return float64(best) / float64(a.fw*a.fh)
}
