// Package mediabeatmap turns a track's onsets into a rhythm-game tempo map for kiln audiobake -beatmap: a beat grid fitted to the onsets, tempo segments, the meter and the first downbeat, written as an NSGo Game rhythm.BeatMap, the [TimingPoints] of an osu! beatmap, note markers and a click track.
package mediabeatmap

import (
	"errors"
	"fmt"
	"math"
	"slices"
)

// Defaults of the analysis.
const (
	DefaultMinBPM = 60.0
	DefaultMaxBPM = 200.0
	// tempoWindowSeconds and tempoHopSeconds size and step the windows -tempo-changes measures the tempo in.
	tempoWindowSeconds = 6.0
	tempoHopSeconds    = 1.5
	// tempoTolerance is how far apart, as a fraction, two windows' tempos may be and still count as one tempo.
	tempoTolerance = 0.03
	// minRunWindows is how many consecutive windows must agree on a tempo before it is a segment.
	minRunWindows = 2
	// refineSeconds is how far either side of a flux onset its attack is searched for, and attackSeconds the energy block the attack is measured over.
	refineSeconds = 0.03
	attackSeconds = 0.001
	// smoothSeconds is the deviation of the Gaussian that smooths the flux before the tempo and phase searches.
	smoothSeconds = 0.01
	// maxGridTolerance caps how far from a grid beat, in seconds, an onset may be to land on it; the cap is an eighth of a beat below 300 bpm.
	maxGridTolerance = 0.05
	// meterContrast is the least relative accent of the downbeats over the other beats for a meter to count as inferred.
	meterContrast = 0.2
	// DefaultBeatsPerBar is the meter when the accents do not show one.
	DefaultBeatsPerBar = 4
)

// Onset is a detected onset.
type Onset struct {
	Time float64 `json:"time"`
	// Strength is 1 for the strongest onset of the track.
	Strength float64 `json:"strength"`
}

// Input is what the analysis reads: the mono samples, and the onset strength (spectral flux) on frames Hop samples apart, frame i at sample i*Hop, with the onsets picked from it.
type Input struct {
	Mono   []float64
	Rate   int
	Flux   []float64
	Hop    int
	Onsets []Onset
}

// Options tune Analyze.
type Options struct {
	// MinBPM and MaxBPM bound the tempo searched for; a track a tempo octave outside them reads at double or half its tempo.
	MinBPM, MaxBPM float64
	// TempoChanges measures the tempo in windows and splits the grid where it changes and stays changed; without it the track has one tempo.
	TempoChanges bool
}

// Segment is one tempo of the grid. Beats are counted from the first downbeat, beat 0.
type Segment struct {
	// Beat is the first beat at this tempo; 0 for the first segment, whose tempo also holds before beat 0.
	Beat int     `json:"beat"`
	BPM  float64 `json:"bpm"`
	// Time is when Beat plays, in seconds from the start of the track, and End when the next segment or the track starts or ends.
	Time float64 `json:"time"`
	End  float64 `json:"end"`
	// Confidence is the share of the segment's onset strength that falls within an eighth of a beat (at most 50 ms) of its grid.
	Confidence float64 `json:"confidence"`
	// Beats are the grid beats in the segment and Hits those an onset falls on.
	Beats int `json:"beats"`
	Hits  int `json:"hits"`
}

// Meter is the time signature, beats to a bar.
type Meter struct {
	BeatsPerBar int `json:"beatsPerBar"`
	// Inferred is true when the beats' loudness shows the meter; otherwise it is DefaultBeatsPerBar and the first beat counts as the first downbeat.
	Inferred bool `json:"inferred"`
	// Contrast is how much louder the downbeats are than the other beats, relative to the mean beat.
	Contrast float64 `json:"contrast"`
}

// Grid is a fitted beat grid.
type Grid struct {
	// Offset is when beat 0, the first downbeat, plays, in seconds from the start of the track.
	Offset   float64   `json:"offset"`
	Segments []Segment `json:"segments"`
	Meter    Meter     `json:"meter"`
	// FirstBeat is the earliest beat of the music, negative when it starts with a pickup before the first downbeat.
	FirstBeat int `json:"firstBeat"`
	// Onsets are the input onsets moved onto their attacks.
	Onsets []Onset `json:"-"`
	// Seconds is the length of the track.
	Seconds float64 `json:"-"`
}

// span is a fitted tempo: beat j plays at Anchor + (j-First)*Period, from Start to End seconds.
type span struct {
	Anchor, Period float64
	First          int
	Start, End     float64
}

func (s span) at(j float64) float64 { return s.Anchor + (j-float64(s.First))*s.Period }

func (s span) tol() float64 { return min(s.Period/8, maxGridTolerance) }

// Analyze fits a beat grid to in's onsets: the tempo from the autocorrelation of the smoothed flux, the phase that puts the most flux on the grid, a least-squares fit of both to the onsets' attacks, and the meter and first downbeat from the beats' loudness.
func Analyze(in Input, o Options) (Grid, error) {
	if in.Rate <= 0 || in.Hop <= 0 || len(in.Mono) == 0 || len(in.Flux) == 0 {
		return Grid{}, errors.New("beatmap: the sound has no samples")
	}
	if !(o.MinBPM > 0 && o.MaxBPM > o.MinBPM) || math.IsInf(o.MaxBPM, 0) {
		return Grid{}, fmt.Errorf("beatmap: want 0 < min bpm < max bpm, got %g and %g", o.MinBPM, o.MaxBPM)
	}
	seconds := float64(len(in.Mono)) / float64(in.Rate)
	g := Grid{Seconds: seconds, Onsets: refineOnsets(in.Mono, in.Rate, in.Onsets)}
	if len(g.Onsets) < 2 {
		return g, errors.New("beatmap: fewer than two onsets, so no tempo")
	}
	dt := float64(in.Hop) / float64(in.Rate)
	flux := smooth(in.Flux, smoothSeconds/dt)
	a := analyzer{flux: flux, dt: dt, onsets: g.Onsets, minBPM: o.MinBPM, maxBPM: o.MaxBPM, seconds: seconds}

	var spans []span
	if o.TempoChanges {
		spans = a.tempoSpans()
	}
	if len(spans) == 0 {
		s, ok := a.fitFree(0, seconds)
		if !ok {
			return g, errors.New("beatmap: no steady beat in the onsets")
		}
		spans = []span{s}
	}
	spans[0].Start, spans[len(spans)-1].End = 0, seconds

	// Number the beats from the first one the music plays on the grid to the last before the end.
	first := g.Onsets[0].Time
	for _, on := range g.Onsets {
		if near(spans, on.Time) {
			first = on.Time
			break
		}
	}
	s0 := spans[spanAt(spans, first)]
	jmin := s0.First + int(math.Round((first-s0.Anchor)/s0.Period))
	var beats []float64 // times of beats jmin, jmin+1, ...
	for j := jmin; ; j++ {
		t := gridTime(spans, j)
		if t >= seconds {
			break
		}
		beats = append(beats, t)
	}
	if len(beats) < 2 {
		return g, errors.New("beatmap: fewer than two beats on the grid")
	}

	meter, phase := inferMeter(in.Mono, in.Rate, beats, spans[0].Period)
	g.Meter = meter
	down := jmin + phase
	g.Offset = gridTime(spans, down)
	g.FirstBeat = jmin - down

	for i, s := range spans {
		seg := Segment{Beat: s.First - down, BPM: 60 / s.Period}
		if i == 0 {
			seg.Beat = 0
		}
		g.Segments = append(g.Segments, seg)
	}
	// A tempo that ends before the first downbeat only plays pickups; the next one takes its place at beat 0.
	for len(g.Segments) > 1 && g.Segments[1].Beat <= 0 {
		g.Segments, spans = g.Segments[1:], spans[1:]
		g.Segments[0].Beat = 0
		spans[0].Start = 0
	}
	for i := range g.Segments {
		s := &g.Segments[i]
		s.BPM = math.Round(s.BPM*1e4) / 1e4
		s.Time = r6(gridTime(spans, s.Beat+down))
		s.End = r6(spans[i].End)
		s.Confidence, s.Beats, s.Hits = a.score(spans[i], jmin)
	}
	for i := 1; i < len(g.Segments); i++ {
		g.Segments[i-1].End = g.Segments[i].Time
	}
	g.Offset = r6(g.Offset)
	return g, nil
}

// near reports whether t falls within the tolerance of a beat of the grid.
func near(spans []span, t float64) bool {
	s := spans[spanAt(spans, t)]
	j := math.Round((t - s.Anchor) / s.Period)
	return math.Abs(t-s.at(j)) <= s.tol()
}

func spanAt(spans []span, t float64) int {
	for i := len(spans) - 1; i > 0; i-- {
		if t >= spans[i].Start {
			return i
		}
	}
	return 0
}

// gridTime is the time of beat j, counted in the numbering of the first span.
func gridTime(spans []span, j int) float64 {
	i := len(spans) - 1
	for i > 0 && j < spans[i].First {
		i--
	}
	return spans[i].at(float64(j))
}

type analyzer struct {
	flux           []float64
	dt             float64
	onsets         []Onset
	minBPM, maxBPM float64
	seconds        float64
}

// period is the beat period, in seconds, at the strongest autocorrelation of the mean-removed flux between t0 and t1 within the tempo range, refined between lags by a parabola; 0 when the stretch is too short.
func (a analyzer) period(t0, t1 float64) float64 {
	f0, f1 := max(0, int(t0/a.dt)), min(len(a.flux), int(math.Ceil(t1/a.dt)))
	lmin := max(1, int(math.Floor(60/a.maxBPM/a.dt)))
	lmax := int(math.Ceil(60 / a.minBPM / a.dt))
	if f1-f0 <= lmax+2 {
		lmax = f1 - f0 - 3
	}
	if lmax <= lmin+1 {
		return 0
	}
	x := slices.Clone(a.flux[f0:f1])
	var mean float64
	for _, v := range x {
		mean += v
	}
	mean /= float64(len(x))
	for i := range x {
		x[i] -= mean
	}
	r := make([]float64, lmax+2)
	for l := max(1, lmin-1); l <= lmax+1; l++ {
		var s float64
		for i := 0; i+l < len(x); i++ {
			s += x[i] * x[i+l]
		}
		r[l] = s
	}
	best := -1
	for l := lmin; l <= lmax; l++ {
		if best < 0 || r[l] > r[best] {
			best = l
		}
	}
	if r[best] <= 0 {
		return 0
	}
	lag := float64(best)
	if den := r[best-1] - 2*r[best] + r[best+1]; den < 0 {
		lag += 0.5 * (r[best-1] - r[best+1]) / den
	}
	return lag * a.dt
}

// phase is the time, from t0, of the grid of period p that sums the most flux over its beats up to t1.
func (a analyzer) phase(p, t0, t1 float64) float64 {
	best, bestScore := t0, -1.0
	for ph := t0; ph < t0+p; ph += a.dt / 2 {
		var s float64
		for t := ph; t < t1; t += p {
			s += interp(a.flux, t/a.dt)
		}
		if s > bestScore {
			best, bestScore = ph, s
		}
	}
	return best
}

// fitFree fits a grid with its own tempo and phase to the onsets between t0 and t1.
func (a analyzer) fitFree(t0, t1 float64) (span, bool) {
	p := a.period(t0, t1)
	if p <= 0 {
		return span{}, false
	}
	s := span{Anchor: a.phase(p, t0, t1), Period: p, Start: t0, End: t1}
	return a.fit(s, false)
}

// fit refines s's period, and its anchor unless anchored, by weighted least squares on the onsets between s.Start and s.End that fall within the tolerance of a beat, over a horizon growing from 8 beats so an error in the first period cannot carry onsets off the grid before it is corrected.
func (a analyzer) fit(s span, anchored bool) (span, bool) {
	if !anchored {
		// Centre the horizon on the first onset, whatever silence comes before it.
		for _, on := range a.onsets {
			if on.Time >= s.Start && on.Time < s.End {
				s.Anchor += math.Round((on.Time-s.Anchor)/s.Period) * s.Period
				break
			}
		}
	}
	for horizon := 8.0; ; horizon *= 2 {
		for range 3 {
			var sw, sj, st, sjj, sjt float64
			n := map[int]bool{}
			for _, on := range a.onsets {
				if on.Time < s.Start-s.tol() || on.Time >= s.End {
					continue
				}
				jf := (on.Time - s.Anchor) / s.Period
				j := math.Round(jf)
				if math.Abs(j) > horizon || math.Abs(on.Time-s.Anchor-j*s.Period) > s.tol() {
					continue
				}
				w := max(on.Strength, 1e-6)
				sw += w
				sj += w * j
				st += w * on.Time
				sjj += w * j * j
				sjt += w * j * on.Time
				n[int(j)] = true
			}
			if anchored {
				if sjj <= 0 {
					return s, len(n) > 0
				}
				// Through the anchor: t - Anchor = j*Period.
				s.Period = (sjt - s.Anchor*sj) / sjj
			} else {
				if len(n) < 2 {
					return s, false
				}
				den := sw*sjj - sj*sj
				p := (sw*sjt - sj*st) / den
				s.Anchor = (st - p*sj) / sw
				s.Period = p
			}
			if s.Period <= 0 || math.IsNaN(s.Period) {
				return s, false
			}
		}
		if s.Anchor-horizon*s.Period <= s.Start && s.Anchor+horizon*s.Period >= s.End {
			break
		}
	}
	if !anchored {
		// Move the anchor to the first beat of the span, so the beat numbering starts there.
		k := math.Ceil((s.Start - s.tol() - s.Anchor) / s.Period)
		s.Anchor += k * s.Period
	}
	return s, true
}

// tempoSpans splits the track where the windowed tempo changes and stays changed for minRunWindows windows, fitting each run's grid and joining it on the beat of the tempo before it nearest to where its own grid begins; nil when the track has one tempo.
func (a analyzer) tempoSpans() []span {
	if a.seconds < 2*tempoWindowSeconds {
		return nil
	}
	type window struct{ t0, t1, bpm float64 }
	var wins []window
	for t := 0.0; t+tempoWindowSeconds <= a.seconds+1e-9; t += tempoHopSeconds {
		p := a.period(t, t+tempoWindowSeconds)
		bpm := 0.0
		if p > 0 {
			bpm = 60 / p
		}
		wins = append(wins, window{t, t + tempoWindowSeconds, bpm})
	}
	type run struct {
		t0, t1, bpm float64
		bpms        []float64
	}
	var runs []run
	var cur *run
	flush := func() {
		if cur != nil && len(cur.bpms) >= minRunWindows {
			runs = append(runs, *cur)
		}
		cur = nil
	}
	for _, w := range wins {
		if w.bpm <= 0 {
			flush()
			continue
		}
		if cur != nil && math.Abs(w.bpm-cur.bpm) <= tempoTolerance*cur.bpm {
			cur.bpms = append(cur.bpms, w.bpm)
			cur.t1 = w.t1
			cur.bpm = median(cur.bpms)
			continue
		}
		flush()
		cur = &run{t0: w.t0, t1: w.t1, bpm: w.bpm, bpms: []float64{w.bpm}}
	}
	flush()
	// Runs of one tempo either side of a short wobble are one run.
	for i := 1; i < len(runs); i++ {
		if math.Abs(runs[i].bpm-runs[i-1].bpm) <= tempoTolerance*runs[i-1].bpm {
			runs[i-1].t1 = runs[i].t1
			runs[i-1].bpms = append(runs[i-1].bpms, runs[i].bpms...)
			runs[i-1].bpm = median(runs[i-1].bpms)
			runs = slices.Delete(runs, i, i+1)
			i--
		}
	}
	if len(runs) < 2 {
		return nil
	}
	// Fit each run on its middle, where no other tempo reaches.
	fits := make([]span, len(runs))
	for i, r := range runs {
		mid := (r.t0 + r.t1) / 2
		lo, hi := max(r.t0, mid-tempoWindowSeconds/2), min(r.t1, mid+tempoWindowSeconds/2)
		p := 60 / r.bpm
		s, ok := a.fit(span{Anchor: a.phase(p, lo, hi), Period: p, Start: lo, End: hi}, false)
		if !ok {
			return nil
		}
		fits[i] = s
	}
	// Split between neighbours at the onset that best separates their grids.
	bounds := make([]float64, len(runs)+1)
	bounds[0], bounds[len(runs)] = 0, a.seconds
	for i := 1; i < len(runs); i++ {
		bounds[i] = a.split(fits[i-1], fits[i])
	}
	spans := make([]span, len(runs))
	for i := range runs {
		s := fits[i]
		s.Start, s.End = bounds[i], bounds[i+1]
		if i == 0 {
			var ok bool
			if s, ok = a.fit(s, false); !ok {
				return nil
			}
			s.First = 0
		} else {
			prev := spans[i-1]
			// The new tempo starts on the old one's beat, around the split, where the two grids come closest.
			j, gap := 0, math.Inf(1)
			js := int(math.Floor((s.Start - prev.Anchor) / prev.Period))
			for k := js - 1; k <= js+2; k++ {
				t := prev.at(float64(k))
				if d := math.Abs(t - s.Anchor - math.Round((t-s.Anchor)/s.Period)*s.Period); d < gap-1e-9 {
					j, gap = k, d
				}
			}
			if j <= prev.First {
				return nil
			}
			s.First = j
			s.Anchor = prev.at(float64(j))
			var ok bool
			if s, ok = a.fit(s, true); !ok {
				return nil
			}
		}
		spans[i] = s
	}
	return spans
}

// split returns the time between grids a and b, where a's grid holds before and b's after, that leaves the fewest squared misses, each capped at the tolerance.
func (a analyzer) split(sa, sb span) float64 {
	lo, hi := sa.Start, sb.End
	miss := func(s span, t float64) float64 {
		j := math.Round((t - s.Anchor) / s.Period)
		d := min(math.Abs(t-s.Anchor-j*s.Period), s.tol())
		return d * d
	}
	var ons []Onset
	for _, on := range a.onsets {
		if on.Time >= lo && on.Time < hi {
			ons = append(ons, on)
		}
	}
	if len(ons) == 0 {
		return (sa.End + sb.Start) / 2
	}
	best, bestCost := 0, math.Inf(1)
	for k := 0; k <= len(ons); k++ {
		var c float64
		for i, on := range ons {
			if i < k {
				c += on.Strength * miss(sa, on.Time)
			} else {
				c += on.Strength * miss(sb, on.Time)
			}
		}
		if c < bestCost {
			best, bestCost = k, c
		}
	}
	if best == len(ons) {
		return hi
	}
	if best == 0 {
		return ons[0].Time - sb.tol()
	}
	return (ons[best-1].Time + ons[best].Time) / 2
}

// score is s's confidence, beats and hits: the share of onset strength in the span within tolerance of its grid, the grid beats from jmin in the span, and those an onset falls on.
func (a analyzer) score(s span, jmin int) (float64, int, int) {
	var on, all float64
	hit := map[int]bool{}
	for _, o := range a.onsets {
		if o.Time < s.Start || o.Time >= s.End {
			continue
		}
		all += o.Strength
		j := math.Round((o.Time - s.Anchor) / s.Period)
		if math.Abs(o.Time-s.at(j+float64(s.First))) <= s.tol() {
			on += o.Strength
			hit[int(j)] = true
		}
	}
	beats := 0
	for j := max(jmin, s.First); ; j++ {
		t := s.at(float64(j))
		if t >= s.End {
			break
		}
		if t >= s.Start-s.tol() {
			beats++
		}
	}
	conf := 0.0
	if all > 0 {
		conf = math.Round(on/all*1e4) / 1e4
	}
	return conf, beats, len(hit)
}

// inferMeter picks 3 or 4 beats to a bar and the beat, of the first beatsPerBar, that is the first downbeat, from the RMS loudness just after each beat; without a clear accent it is 4 from the first beat.
func inferMeter(mono []float64, rate int, beats []float64, period float64) (Meter, int) {
	win := min(0.08, period/3)
	acc := make([]float64, len(beats))
	for k, t := range beats {
		i0 := max(0, int(math.Round(t*float64(rate))))
		i1 := min(len(mono), i0+max(1, int(win*float64(rate))))
		var s float64
		for _, v := range mono[i0:i1] {
			s += v * v
		}
		if i1 > i0 {
			acc[k] = math.Sqrt(s / float64(i1-i0))
		}
	}
	var mean float64
	for _, v := range acc {
		mean += v
	}
	mean /= float64(len(acc))
	best := Meter{BeatsPerBar: DefaultBeatsPerBar}
	bestPhase := 0
	if mean <= 0 {
		return best, 0
	}
	for _, m := range []int{4, 3} {
		if len(beats) < 2*m {
			continue
		}
		for p := range m {
			var down, rest float64
			var nd, nr int
			for k, v := range acc {
				if (k-p)%m == 0 {
					down += v
					nd++
				} else {
					rest += v
					nr++
				}
			}
			c := (down/float64(nd) - rest/float64(nr)) / mean
			if c > best.Contrast+1e-9 {
				best = Meter{BeatsPerBar: m, Contrast: c}
				bestPhase = p
			}
		}
	}
	best.Contrast = math.Round(best.Contrast*1e4) / 1e4
	if best.Contrast < meterContrast {
		return Meter{BeatsPerBar: DefaultBeatsPerBar, Contrast: max(best.Contrast, 0)}, 0
	}
	best.Inferred = true
	return best, bestPhase
}

// refineOnsets moves each onset onto its attack: within refineSeconds either side, from the quietest attackSeconds block before the loudest, the end of the first block whose energy rises a fifth of the way from the quietest to the loudest. Onsets then land within about a millisecond of a hit rather than where the analysis window first reaches it, and a sound that swells after its attack still counts from the attack.
func refineOnsets(mono []float64, rate int, onsets []Onset) []Onset {
	pre := make([]float64, len(mono)+1)
	for i, v := range mono {
		pre[i+1] = pre[i] + v*v
	}
	b := max(1, int(math.Round(attackSeconds*float64(rate))))
	energy := func(i int) float64 { // samples i..i+b
		lo, hi := min(max(i, 0), len(mono)), min(max(i+b, 0), len(mono))
		return pre[hi] - pre[lo]
	}
	reach := int(math.Round(refineSeconds * float64(rate)))
	out := make([]Onset, 0, len(onsets))
	for _, on := range onsets {
		c := int(math.Round(on.Time * float64(rate)))
		lo, hi := max(0, c-reach), min(len(mono)-1, c+reach)
		p := lo
		for i := lo; i <= hi; i++ {
			if energy(i) > energy(p) {
				p = i
			}
		}
		q := lo
		for i := lo; i <= p; i++ {
			if energy(i) < energy(q) {
				q = i
			}
		}
		best := c
		if eq, ep := energy(q), energy(p); ep > eq {
			thr := eq + 0.2*(ep-eq)
			for i := q; i <= p; i++ {
				if energy(i) >= thr {
					best = min(i+b, len(mono))
					break
				}
			}
		}
		out = append(out, Onset{Time: r6(float64(best) / float64(rate)), Strength: on.Strength})
	}
	slices.SortStableFunc(out, func(x, y Onset) int {
		switch {
		case x.Time < y.Time:
			return -1
		case x.Time > y.Time:
			return 1
		}
		return 0
	})
	return slices.CompactFunc(out, func(x, y Onset) bool { return x.Time == y.Time })
}

// smooth convolves s with a Gaussian of deviation sigma samples.
func smooth(s []float64, sigma float64) []float64 {
	if sigma < 0.5 {
		return slices.Clone(s)
	}
	r := int(math.Ceil(3 * sigma))
	k := make([]float64, 2*r+1)
	var sum float64
	for i := range k {
		d := float64(i - r)
		k[i] = math.Exp(-d * d / (2 * sigma * sigma))
		sum += k[i]
	}
	out := make([]float64, len(s))
	for i := range s {
		var v float64
		for j, w := range k {
			if x := i + j - r; x >= 0 && x < len(s) {
				v += w * s[x]
			}
		}
		out[i] = v / sum
	}
	return out
}

// interp is s at the fractional index x, 0 outside it.
func interp(s []float64, x float64) float64 {
	i := int(math.Floor(x))
	if i < 0 || i >= len(s) {
		return 0
	}
	if i+1 >= len(s) {
		return s[i]
	}
	f := x - float64(i)
	return s[i] + (s[i+1]-s[i])*f
}

func median(v []float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	if len(s)%2 == 1 {
		return s[len(s)/2]
	}
	return (s[len(s)/2-1] + s[len(s)/2]) / 2
}

func r6(x float64) float64 { return math.Round(x*1e6) / 1e6 }
