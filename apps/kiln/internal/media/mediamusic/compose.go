package mediamusic

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
)

// Options pick the song kiln music writes. Empty Key and Scale and a zero BPM take the mood's.
type Options struct {
	Mood      string
	Key       string
	Scale     string
	BPM       float64
	Bars      int
	IntroBars int
	// Wave adds the wave channel's harmony line.
	Wave bool
	Rate int
	// Seed picks the progression, the melody and the variations; the same options and seed make the same song.
	Seed uint64
}

// Limits of the options.
const (
	MinBPM, MaxBPM = 40, 300
	MaxBars        = 256
	MaxIntroBars   = 64
	MaxSeconds     = 600
)

// DefaultOptions are the options kiln music starts from.
func DefaultOptions() Options {
	return Options{Mood: "heroic", Bars: 16, Rate: 44100, Seed: 1}
}

// Validate reports the first option out of range, named as its flag.
func (o Options) Validate() error {
	if _, ok := LookupMood(o.Mood); !ok {
		return fmt.Errorf("mood must be one of %v, got %q", MoodNames(), o.Mood)
	}
	if _, _, ok := ParseKey(o.Key); o.Key != "" && !ok {
		return fmt.Errorf("key must be one of %v, got %q", KeyNames(), o.Key)
	}
	if _, ok := LookupScale(o.Scale); o.Scale != "" && !ok {
		return fmt.Errorf("scale must be one of %v, got %q", ScaleNames(), o.Scale)
	}
	switch {
	case o.BPM != 0 && !(o.BPM >= MinBPM && o.BPM <= MaxBPM):
		return fmt.Errorf("bpm must be %d..%d, or 0 for the mood's, got %g", MinBPM, MaxBPM, o.BPM)
	case o.Bars < 4 || o.Bars > MaxBars || o.Bars%4 != 0:
		return fmt.Errorf("bars must be a multiple of 4 from 4 to %d, got %d", MaxBars, o.Bars)
	case o.IntroBars < 0 || o.IntroBars > MaxIntroBars:
		return fmt.Errorf("intro-bars must be 0..%d, got %d", MaxIntroBars, o.IntroBars)
	case o.Rate < 8000 || o.Rate > 192000:
		return fmt.Errorf("rate must be 8000..192000 Hz, got %d", o.Rate)
	}
	m, _ := LookupMood(o.Mood)
	bpm := o.BPM
	if bpm == 0 {
		bpm = m.BPM
	}
	if s := float64((o.Bars+o.IntroBars)*BeatsPerBar) * 60 / bpm; s > MaxSeconds {
		return fmt.Errorf("bars: %d bars at %g bpm last %.0f s, over the %d s limit", o.Bars+o.IntroBars, bpm, s, MaxSeconds)
	}
	return nil
}

// Channels of a song.
const (
	Lead = iota
	Arp
	Bass
	Drums
	Harmony
	NumChannels
)

// ChannelNames are the channels' chip names, and ChannelRoles what each plays.
var (
	ChannelNames = [NumChannels]string{"pulse1", "pulse2", "triangle", "noise", "wave"}
	ChannelRoles = [NumChannels]string{"lead", "arpeggio", "bass", "drums", "harmony"}
)

// General MIDI drum notes the drum channel's notes use as pitches.
const (
	Kick  = 36
	Snare = 38
	Hat   = 42
)

// Note is a note of a channel: from Step for Len steps of the whole song's grid, a MIDI pitch (a drum's General MIDI note on the drum channel) and a velocity 0..1.
type Note struct {
	Step, Len int
	Pitch     int
	Vel       float64
	// frame is the first sample frame and gate the frames the note is held before its release.
	frame, gate int
}

// Chord is the chord of one bar.
type Chord struct {
	Bar int `json:"bar"`
	// Degree is the scale degree of the root, 0..6.
	Degree   int    `json:"degree"`
	Roman    string `json:"roman"`
	Name     string `json:"name"`
	Function string `json:"function"`
	Section  string `json:"section"`
}

// Section is a part of the song.
type Section struct {
	Name     string `json:"name"`
	StartBar int    `json:"startBar"`
	Bars     int    `json:"bars"`
	// StartFrame and EndFrame are its sample frames, EndFrame exclusive.
	StartFrame int  `json:"startFrame"`
	EndFrame   int  `json:"endFrame"`
	Loop       bool `json:"loop"`
}

// Song is a composed song. oneShot marks an adaptive piece's stinger, which does not loop: tails past Frames are dropped, not wrapped to the loop's start.
type Song struct {
	Mood     Mood
	Key      string
	Tonic    int
	Scale    Scale
	BPM      float64
	Bars     int
	Intro    int
	Rate     int
	Wave     bool
	Chords   []Chord
	Sections []Section
	Channels [NumChannels][]Note
	// Frames is the length in sample frames; the loop runs from LoopStart to Frames.
	Frames, LoopStart int
	oneShot           bool
}

// rngStream is the PCG stream of the composer.
const rngStream = 0x6d75736963 // "music"

type composer struct {
	s    *Song
	r    *rand.Rand
	mood Mood
}

func (c *composer) pick(ws []weighted) int {
	var total float64
	for _, w := range ws {
		total += w.w
	}
	x := c.r.Float64() * total
	for _, w := range ws {
		if x < w.w {
			return w.v
		}
		x -= w.w
	}
	return ws[len(ws)-1].v
}

func (c *composer) chance(p float64) bool { return c.r.Float64() < p }

// FrameAt returns the first sample frame of step: beats*60/bpm*rate, rounded.
func (s *Song) FrameAt(step int) int {
	return int(math.Round(float64(step) / StepsPerBeat * 60 / s.BPM * float64(s.Rate)))
}

// Compose writes the song o describes. o must be valid.
func Compose(o Options) *Song {
	m, _ := LookupMood(o.Mood)
	key, scaleName, bpm := m.Key, m.Scale, m.BPM
	if o.Key != "" {
		key = o.Key
	}
	if o.Scale != "" {
		scaleName = o.Scale
	}
	if o.BPM != 0 {
		bpm = o.BPM
	}
	pc, key, _ := ParseKey(key)
	sc, _ := LookupScale(scaleName)
	s := &Song{Mood: m, Key: key, Tonic: pc, Scale: sc, BPM: bpm, Bars: o.Bars, Intro: o.IntroBars, Rate: o.Rate, Wave: o.Wave}
	c := &composer{s: s, r: rand.New(rand.NewPCG(o.Seed, rngStream)), mood: m}

	prog, funcs, names := c.progression()
	c.lead(prog)
	c.bass(prog)
	c.arp(prog)
	c.drums()
	if o.Wave {
		c.harmony(prog)
	}
	for bar, d := range prog {
		roman, name := chordLabel(sc, key, pc, d)
		s.Chords = append(s.Chords, Chord{Bar: s.Intro + bar, Degree: d, Roman: roman, Name: name, Function: funcs[bar].String(), Section: names[bar]})
	}
	c.intro(prog)

	s.Frames = s.FrameAt((s.Intro + s.Bars) * StepsPerBar)
	s.LoopStart = s.FrameAt(s.Intro * StepsPerBar)
	sec := s.Bars / 4
	if s.Intro > 0 {
		s.Sections = append(s.Sections, Section{Name: "intro", StartBar: 0, Bars: s.Intro})
	}
	for i, n := range []string{"A", "A'", "B", "A"} {
		s.Sections = append(s.Sections, Section{Name: n, StartBar: s.Intro + i*sec, Bars: sec, Loop: true})
	}
	for i := range s.Sections {
		sc := &s.Sections[i]
		sc.StartFrame, sc.EndFrame = s.FrameAt(sc.StartBar*StepsPerBar), s.FrameAt((sc.StartBar+sc.Bars)*StepsPerBar)
	}
	for ch := range s.Channels {
		slices.SortStableFunc(s.Channels[ch], func(a, b Note) int { return a.Step - b.Step })
	}
	s.place()
	return s
}

// progression returns the loop's chord per bar: phrases A, A', B and A of Bars/4 bars, the A phrases sharing their chords except the last, which ends on a dominant that leads back to the loop's tonic start.
func (c *composer) progression() (degrees []int, funcs []Function, sections []string) {
	m := c.mood
	sec := c.s.Bars / 4
	phrase := func(first Function, firstDeg int) ([]int, []Function) {
		fs := []Function{first}
		ds := []int{firstDeg}
		for len(fs) < sec {
			prev := fs[len(fs)-1]
			ws := []weighted{{int(Tonic), m.Moves[prev][Tonic]}, {int(Predominant), m.Moves[prev][Predominant]}, {int(Dominant), m.Moves[prev][Dominant]}}
			f := Function(c.pick(ws))
			d := c.pick(m.Degrees[f])
			if d == ds[len(ds)-1] {
				d = c.pick(m.Degrees[f])
			}
			fs, ds = append(fs, f), append(ds, d)
		}
		return ds, fs
	}
	aDeg, aFn := phrase(Tonic, 0)
	bDeg, bFn := phrase(Predominant, c.pick(m.Degrees[Predominant]))
	lastDeg, lastFn := slices.Clone(aDeg), slices.Clone(aFn)
	if lastFn[sec-1] != Dominant {
		lastFn[sec-1], lastDeg[sec-1] = Dominant, c.pick(m.Degrees[Dominant])
	}
	for i, p := range [][]int{aDeg, aDeg, bDeg, lastDeg} {
		degrees = append(degrees, p...)
		funcs = append(funcs, [][]Function{aFn, aFn, bFn, lastFn}[i]...)
		for range sec {
			sections = append(sections, []string{"A", "A'", "B", "A"}[i])
		}
	}
	return degrees, funcs, sections
}

// Registers: the MIDI notes of the tonic each channel's scale steps count from.
func (s *Song) leadBase() int          { return 60 + s.Tonic }
func (s *Song) arpBase() int           { return 60 + s.Tonic }
func (s *Song) bassBase() int          { return 36 + s.Tonic }
func (s *Song) waveBase() int          { return 48 + s.Tonic }
func (s *Song) isStrong(step int) bool { return step%(StepsPerBar/2) == 0 }

// Lead melody range in scale steps above leadBase.
const leadLo, leadHi = 5, 15

// melodyNote is a lead note in scale steps: bar is the bar within its phrase.
type melodyNote struct{ bar, step, len, deg int }

// chordTones returns the scale steps within lo..hi whose degree is a tone of the triad on degree d.
func chordTones(d, lo, hi int) []int {
	var out []int
	for x := lo; x <= hi; x++ {
		r := ((x-d)%7 + 7) % 7
		if r == 0 || r == 2 || r == 4 {
			out = append(out, x)
		}
	}
	return out
}

// nearest returns the value of xs nearest v, the lower on a tie.
func nearest(xs []int, v int) int {
	best := xs[0]
	for _, x := range xs {
		if abs(x-v) < abs(best-v) {
			best = x
		}
	}
	return best
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// phraseMelody writes a melody over chords, one bar each: chord tones on the strong beats (steps 0 and 8), stepwise passing tones between them, a cadence rhythm in the last bar ending on the chord's root or third.
func (c *composer) phraseMelody(chords []int, start int) []melodyNote {
	var out []melodyNote
	prev, dir := start, 1
	for bar, d := range chords {
		last := bar == len(chords)-1
		rh := leadRhythms[c.mood.LeadRhythms[c.r.IntN(len(c.mood.LeadRhythms))]]
		if last {
			rh = cadenceRhythms[c.r.IntN(len(cadenceRhythms))]
		}
		out = append(out, c.barMelody(bar, rh, d, &prev, &dir, last)...)
	}
	return out
}

func (c *composer) barMelody(bar int, rh []hit, d int, prev, dir *int, cadence bool) []melodyNote {
	var out []melodyNote
	tones := chordTones(d, leadLo, leadHi)
	for i, h := range rh {
		var deg int
		switch {
		case cadence && i == len(rh)-1:
			deg = nearest(chordTones(d, leadLo, leadHi), *prev)
			if r := ((deg-d)%7 + 7) % 7; r == 4 {
				deg -= 2
			}
		case c.s.isStrong(h.step):
			deg = nearest(tones, *prev+*dir*c.r.IntN(3))
		default:
			stepBy := 1
			if c.chance(0.2) {
				stepBy = 2
			}
			if c.chance(0.25) {
				*dir = -*dir
			}
			deg = *prev + *dir*stepBy
		}
		if deg < leadLo || deg > leadHi {
			*dir = -*dir
			deg = min(max(deg, leadLo), leadHi)
		}
		out = append(out, melodyNote{bar: bar, step: h.step, len: h.len, deg: deg})
		*prev = deg
	}
	return out
}

// lead writes the lead: motif A, A' repeating A with a new second half of its last bar, a new motif B higher up, and A again, each strong-beat note then moved to the nearest tone of its bar's chord.
func (c *composer) lead(prog []int) {
	sec := c.s.Bars / 4
	a := c.phraseMelody(prog[:sec], 9)
	a2 := slices.Clone(a)
	a2 = slices.DeleteFunc(a2, func(n melodyNote) bool { return n.bar == sec-1 && n.step >= StepsPerBar/2 })
	prev, dir := 9, 1
	if len(a2) > 0 {
		prev = a2[len(a2)-1].deg
	}
	tail := c.barMelody(sec-1, []hit{{8, 4}, {12, 4}}, prog[2*sec-1], &prev, &dir, true)
	if c.chance(0.5) {
		tail = c.barMelody(sec-1, []hit{{8, 2}, {10, 2}, {12, 4}}, prog[2*sec-1], &prev, &dir, true)
	}
	a2 = append(a2, tail...)
	b := c.phraseMelody(prog[2*sec:3*sec], 12)
	for i, phrase := range [][]melodyNote{a, a2, b, a} {
		for _, n := range phrase {
			bar := i*sec + n.bar
			deg := n.deg
			if c.s.isStrong(n.step) {
				deg = nearest(chordTones(prog[bar], leadLo-2, leadHi+2), deg)
			}
			vel := 0.85
			if c.s.isStrong(n.step) {
				vel = 1
			}
			c.add(Lead, Note{Step: bar*StepsPerBar + n.step, Len: n.len, Pitch: c.s.Scale.Pitch(c.s.leadBase(), deg), Vel: vel})
		}
	}
}

// add appends n to channel ch, shifted past the intro.
func (c *composer) add(ch int, n Note) {
	n.Step += c.s.Intro * StepsPerBar
	c.s.Channels[ch] = append(c.s.Channels[ch], n)
}

// bassTone returns the bass pitch of tone over the chord on degree d.
func (s *Song) bassTone(d, tone int) int {
	switch tone {
	case toneThird:
		return s.Scale.Pitch(s.bassBase(), d+2)
	case toneFifth:
		return s.Scale.Pitch(s.bassBase(), d+4)
	case toneOctave:
		return s.Scale.Pitch(s.bassBase(), d+7)
	}
	return s.Scale.Pitch(s.bassBase(), d)
}

// bass plays the mood's bass bar on each chord, its strong beats on the root, and in the loop's last bar walks to the scale step below the loop's first root.
func (c *composer) bass(prog []int) {
	for bar, d := range prog {
		for i, h := range c.mood.Bass {
			tone := h.tone
			if c.s.isStrong(h.step) {
				tone = toneRoot
			}
			p := c.s.bassTone(d, tone)
			if bar == len(prog)-1 && i == len(c.mood.Bass)-1 && h.step >= StepsPerBar/2 {
				p = c.s.Scale.Pitch(c.s.bassBase(), prog[0]-1)
			}
			c.add(Bass, Note{Step: bar*StepsPerBar + h.step, Len: h.len, Pitch: p, Vel: 1})
		}
	}
}

// arp sweeps each bar's chord tones up, or up and down, every ArpEvery steps.
func (c *composer) arp(prog []int) {
	every := c.mood.ArpEvery
	order := []int{0, 1, 2, 3}
	if c.mood.ArpUpDown {
		order = []int{0, 1, 2, 3, 2, 1}
	}
	for bar, d := range prog {
		tones := []int{d, d + 2, d + 4, d + 7}
		for i, st := 0, 0; st < StepsPerBar; i, st = i+1, st+every {
			c.add(Arp, Note{Step: bar*StepsPerBar + st, Len: every, Pitch: c.s.Scale.Pitch(c.s.arpBase(), tones[order[i%len(order)]]), Vel: 1})
		}
	}
}

// drums plays the mood's drum bar, with a snare fill closing the B section and the loop.
func (c *composer) drums() {
	sec := c.s.Bars / 4
	for bar := range c.s.Bars {
		fill := bar == 3*sec-1 || bar == c.s.Bars-1
		for st := range StepsPerBar {
			at := bar*StepsPerBar + st
			switch {
			case fill && st >= 12:
				c.add(Drums, Note{Step: at, Len: 1, Pitch: Snare, Vel: 0.6 + 0.1*float64(st-12)})
			case c.mood.Snare[st] == 'x':
				c.add(Drums, Note{Step: at, Len: 1, Pitch: Snare, Vel: 1})
			case c.mood.Kick[st] == 'x':
				c.add(Drums, Note{Step: at, Len: 1, Pitch: Kick, Vel: 1})
			case c.mood.Hat[st] == 'x':
				v := 0.5
				if st%4 == 0 {
					v = 0.75
				}
				c.add(Drums, Note{Step: at, Len: 1, Pitch: Hat, Vel: v})
			}
		}
	}
}

// harmony holds the chord's third for the first half of each bar and its fifth for the second, on the wave channel.
func (c *composer) harmony(prog []int) {
	for bar, d := range prog {
		c.add(Harmony, Note{Step: bar * StepsPerBar, Len: StepsPerBar / 2, Pitch: c.s.Scale.Pitch(c.s.waveBase(), d+2), Vel: 1})
		c.add(Harmony, Note{Step: bar*StepsPerBar + StepsPerBar/2, Len: StepsPerBar / 2, Pitch: c.s.Scale.Pitch(c.s.waveBase(), d+4), Vel: 1})
	}
}

// intro writes the intro: the tonic chord on the bass, arpeggio and hats (with a kick from the second bar), then, as its last bar, a copy of the loop's last bar on every channel, so the tails that ring from the intro into the loop's start are the ones the loop wraps there.
func (c *composer) intro(prog []int) {
	s := c.s
	if s.Intro == 0 {
		return
	}
	loopSteps := s.Bars * StepsPerBar
	lastBar := (s.Intro + s.Bars - 1) * StepsPerBar
	for ch := range s.Channels {
		for _, n := range s.Channels[ch] {
			if n.Step >= lastBar {
				n.Step -= loopSteps
				s.Channels[ch] = append(s.Channels[ch], n)
			}
		}
	}
	for bar := range s.Intro - 1 {
		at := bar * StepsPerBar
		s.Channels[Bass] = append(s.Channels[Bass], Note{Step: at, Len: StepsPerBar / 2, Pitch: s.bassTone(0, toneRoot), Vel: 1}, Note{Step: at + StepsPerBar/2, Len: StepsPerBar / 2, Pitch: s.bassTone(0, toneFifth), Vel: 1})
		for st := 0; st < StepsPerBar; st += 2 {
			tone := []int{0, 2, 4, 7}[(st/2)%4]
			s.Channels[Arp] = append(s.Channels[Arp], Note{Step: at + st, Len: 2, Pitch: s.Scale.Pitch(s.arpBase(), tone), Vel: 0.8})
		}
		for st := 0; st < StepsPerBar; st += 4 {
			s.Channels[Drums] = append(s.Channels[Drums], Note{Step: at + st, Len: 1, Pitch: Hat, Vel: 0.6})
		}
		if bar > 0 {
			s.Channels[Drums] = append(s.Channels[Drums], Note{Step: at, Len: 1, Pitch: Kick, Vel: 1})
		}
		if s.Wave {
			s.Channels[Harmony] = append(s.Channels[Harmony], Note{Step: at, Len: StepsPerBar, Pitch: s.Scale.Pitch(s.waveBase(), 4), Vel: 0.8})
		}
		roman, name := chordLabel(s.Scale, s.Key, s.Tonic, 0)
		s.Chords = append(s.Chords, Chord{Bar: bar, Degree: 0, Roman: roman, Name: name, Function: Tonic.String(), Section: "intro"})
	}
	d := prog[len(prog)-1]
	roman, name := chordLabel(s.Scale, s.Key, s.Tonic, d)
	last := s.Chords[len(prog)-1]
	s.Chords = append(s.Chords, Chord{Bar: s.Intro - 1, Degree: d, Roman: roman, Name: name, Function: last.Function, Section: "intro"})
	slices.SortStableFunc(s.Chords, func(a, b Chord) int { return a.Bar - b.Bar })
}

// ChordAt returns the chord of the bar holding step.
func (s *Song) ChordAt(step int) Chord {
	return s.Chords[step/StepsPerBar]
}

// ChordTones reports whether MIDI note p is a tone of chord ch.
func (s *Song) ChordTones(ch Chord, p int) bool {
	root := s.Scale.Pitch(0, ch.Degree)
	third, fifth := s.Scale.Triad(ch.Degree)
	iv := ((p-s.Tonic-root)%12 + 12) % 12
	return iv == 0 || iv == third || iv == fifth
}
