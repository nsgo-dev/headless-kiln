// Package mediamusic composes and renders kiln music's original, seeded chiptune game music in the spirit of BeepBox songs and FamiTracker channel music: a chord progression from a small functional grammar, a bass line on the chord roots, a lead melody of chord and passing tones in an A A' B A form, an arpeggio and drums, played on two pulse channels, a triangle, a noise channel and an optional wave channel, with an optional intro before a loop whose release tails wrap into its start, as engine loop regions do.
package mediamusic

import (
	"fmt"
	"slices"
	"strings"
)

// StepsPerBeat and BeatsPerBar make the song's grid: sixteenth-note steps in 4/4 bars.
const (
	StepsPerBeat = 4
	BeatsPerBar  = 4
	StepsPerBar  = StepsPerBeat * BeatsPerBar
)

// pitchClasses are the key names kiln music takes, with their pitch classes.
var pitchClasses = []struct {
	name string
	pc   int
}{
	{"C", 0}, {"C#", 1}, {"Db", 1}, {"D", 2}, {"D#", 3}, {"Eb", 3}, {"E", 4}, {"F", 5}, {"F#", 6}, {"Gb", 6}, {"G", 7}, {"G#", 8}, {"Ab", 8}, {"A", 9}, {"A#", 10}, {"Bb", 10}, {"B", 11},
}

// KeyNames lists the key names kiln music takes.
func KeyNames() []string {
	out := make([]string, len(pitchClasses))
	for i, p := range pitchClasses {
		out[i] = p.name
	}
	return out
}

// ParseKey returns the pitch class of a key name such as C, F# or Bb, its letter in either case.
func ParseKey(name string) (pc int, canonical string, ok bool) {
	if name == "" {
		return 0, "", false
	}
	n := strings.ToUpper(name[:1]) + name[1:]
	for _, p := range pitchClasses {
		if p.name == n {
			return p.pc, p.name, true
		}
	}
	return 0, "", false
}

// Scale is a seven-note mode as semitones above its tonic.
type Scale struct {
	Name      string
	Semitones [7]int
}

// Scales are the modes kiln music composes in.
var Scales = []Scale{
	{"major", [7]int{0, 2, 4, 5, 7, 9, 11}},
	{"minor", [7]int{0, 2, 3, 5, 7, 8, 10}},
	{"dorian", [7]int{0, 2, 3, 5, 7, 9, 10}},
	{"phrygian", [7]int{0, 1, 3, 5, 7, 8, 10}},
	{"lydian", [7]int{0, 2, 4, 6, 7, 9, 11}},
	{"mixolydian", [7]int{0, 2, 4, 5, 7, 9, 10}},
	{"harmonic-minor", [7]int{0, 2, 3, 5, 7, 8, 11}},
}

// ScaleNames lists the scales' names.
func ScaleNames() []string {
	out := make([]string, len(Scales))
	for i, s := range Scales {
		out[i] = s.Name
	}
	return out
}

// LookupScale returns the scale named name.
func LookupScale(name string) (Scale, bool) {
	i := slices.IndexFunc(Scales, func(s Scale) bool { return s.Name == name })
	if i < 0 {
		return Scale{}, false
	}
	return Scales[i], true
}

// Pitch returns the MIDI note of scale step deg above the tonic at MIDI note base; deg may be negative or span octaves.
func (s Scale) Pitch(base, deg int) int {
	oct, d := deg/7, deg%7
	if d < 0 {
		d += 7
		oct--
	}
	return base + 12*oct + s.Semitones[d]
}

// Contains reports whether MIDI note p is in the scale on tonic pitch class pc.
func (s Scale) Contains(pc, p int) bool {
	return slices.Contains(s.Semitones[:], ((p-pc)%12+12)%12)
}

// Triad returns the semitones of the third and fifth above the root of the diatonic triad on scale degree deg (0..6).
func (s Scale) Triad(deg int) (third, fifth int) {
	r := s.Pitch(0, deg)
	return s.Pitch(0, deg+2) - r, s.Pitch(0, deg+4) - r
}

// Function is a chord's harmonic function in the progression grammar.
type Function int

const (
	Tonic Function = iota
	Predominant
	Dominant
)

func (f Function) String() string {
	return [...]string{"tonic", "predominant", "dominant"}[f]
}

// weighted is a choice with a relative weight.
type weighted struct {
	v int
	w float64
}

// Mood is a preset: the tempo, key, scale and instrumentation kiln music starts from, and the weights of its progression grammar and patterns.
type Mood struct {
	Name, Key, Scale string
	BPM              float64
	// Degrees are the scale degrees (0..6) each function may take, weighted; Moves are the weights of the function following each function.
	Degrees [3][]weighted
	Moves   [3][3]float64
	// LeadDuty and ArpDuty are the pulse channels' duty cycles.
	LeadDuty, ArpDuty float64
	// LeadRhythms index leadRhythms; ArpEvery is the arpeggio's steps per note and ArpUpDown sweeps it back down.
	LeadRhythms []int
	ArpEvery    int
	ArpUpDown   bool
	// Bass is one bar of the bass line.
	Bass []bassHit
	// Kick, Snare and Hat are one bar of drums, a step per character, x for a hit.
	Kick, Snare, Hat string
	// Wave is the wave channel's 4-bit wavetable shape.
	Wave string
}

// Bass tones relative to the chord.
const (
	toneRoot = iota
	toneThird
	toneFifth
	toneOctave
)

type bassHit struct{ step, len, tone int }

// hit is a note of a rhythm: its step in the bar and its length in steps, never past the bar's end.
type hit struct{ step, len int }

// leadRhythms are one-bar lead rhythms; cadenceRhythms end sections.
var (
	leadRhythms = [][]hit{
		{{0, 4}, {4, 4}, {8, 4}, {12, 4}},
		{{0, 6}, {6, 2}, {8, 6}, {14, 2}},
		{{0, 2}, {2, 2}, {4, 4}, {8, 2}, {10, 2}, {12, 4}},
		{{0, 4}, {4, 2}, {6, 2}, {8, 8}},
		{{0, 8}, {8, 4}, {12, 4}},
		{{0, 2}, {2, 2}, {4, 2}, {6, 2}, {8, 2}, {10, 2}, {12, 2}, {14, 2}},
		{{0, 3}, {3, 3}, {6, 2}, {8, 3}, {11, 3}, {14, 2}},
		{{0, 12}, {12, 4}},
	}
	cadenceRhythms = [][]hit{
		{{0, 4}, {4, 4}, {8, 8}},
		{{0, 8}, {8, 8}},
		{{0, 6}, {6, 2}, {8, 8}},
		{{0, 2}, {2, 2}, {4, 4}, {8, 6}},
	}
)

var (
	majorDegrees = [3][]weighted{{{0, 4}, {5, 2}, {2, 1}}, {{3, 4}, {1, 2}}, {{4, 4}, {6, 0.5}}}
	minorDegrees = [3][]weighted{{{0, 4}, {5, 2}}, {{3, 3}, {1, 1}, {5, 1}}, {{4, 3}, {6, 3}}}
	modalDegrees = [3][]weighted{{{0, 4}, {2, 1}}, {{3, 3}, {5, 2}}, {{1, 3}, {6, 2}}}
	drivingMoves = [3][3]float64{{1, 3, 2}, {1, 1, 3}, {4, 0, 1}}
	gentleMoves  = [3][3]float64{{2, 3, 1}, {2, 1, 2}, {4, 0, 1}}
)

// Moods are kiln music's presets.
var Moods = []Mood{
	{Name: "heroic", Key: "D", Scale: "major", BPM: 144, Degrees: majorDegrees, Moves: drivingMoves, LeadDuty: 0.25, ArpDuty: 0.125, LeadRhythms: []int{1, 2, 3, 6}, ArpEvery: 1,
		Bass: []bassHit{{0, 2, toneRoot}, {2, 2, toneOctave}, {4, 2, toneRoot}, {6, 2, toneOctave}, {8, 2, toneRoot}, {10, 2, toneOctave}, {12, 2, toneFifth}, {14, 2, toneOctave}},
		Kick: "x.....x.x.......", Snare: "....x.......x...", Hat: "x.x.x.x.x.x.x.x.", Wave: "bright"},
	{Name: "calm", Key: "F", Scale: "major", BPM: 92, Degrees: majorDegrees, Moves: gentleMoves, LeadDuty: 0.5, ArpDuty: 0.25, LeadRhythms: []int{0, 3, 4, 7}, ArpEvery: 2, ArpUpDown: true,
		Bass: []bassHit{{0, 6, toneRoot}, {6, 2, toneFifth}, {8, 8, toneFifth}},
		Kick: "x.......x.......", Snare: "............x...", Hat: "....x.......x...", Wave: "soft"},
	{Name: "tense", Key: "E", Scale: "minor", BPM: 152, Degrees: minorDegrees, Moves: drivingMoves, LeadDuty: 0.125, ArpDuty: 0.25, LeadRhythms: []int{5, 2, 6}, ArpEvery: 1,
		Bass: []bassHit{{0, 2, toneRoot}, {2, 2, toneRoot}, {4, 2, toneRoot}, {6, 2, toneFifth}, {8, 2, toneRoot}, {10, 2, toneRoot}, {12, 2, toneRoot}, {14, 2, toneFifth}},
		Kick: "x..x..x.x..x..x.", Snare: "....x.......x...", Hat: "xxxxxxxxxxxxxxxx", Wave: "hollow"},
	{Name: "dungeon", Key: "A", Scale: "phrygian", BPM: 100, Degrees: modalDegrees, Moves: gentleMoves, LeadDuty: 0.5, ArpDuty: 0.125, LeadRhythms: []int{0, 3, 4, 7}, ArpEvery: 2, ArpUpDown: true,
		Bass: []bassHit{{0, 4, toneRoot}, {4, 4, toneFifth}, {8, 4, toneRoot}, {12, 4, toneOctave}},
		Kick: "x.......x.......", Snare: "........x.......", Hat: "..x...x...x...x.", Wave: "hollow"},
	{Name: "boss", Key: "C", Scale: "harmonic-minor", BPM: 172, Degrees: minorDegrees, Moves: drivingMoves, LeadDuty: 0.25, ArpDuty: 0.125, LeadRhythms: []int{5, 6, 2, 1}, ArpEvery: 1, ArpUpDown: true,
		Bass: []bassHit{{0, 2, toneRoot}, {2, 2, toneOctave}, {4, 2, toneRoot}, {6, 2, toneOctave}, {8, 2, toneRoot}, {10, 2, toneOctave}, {12, 2, toneRoot}, {14, 2, toneThird}},
		Kick: "x.x...x.x.x...x.", Snare: "....x..x....x...", Hat: "x.xxx.xxx.xxx.xx", Wave: "bright"},
	{Name: "title", Key: "C", Scale: "major", BPM: 120, Degrees: majorDegrees, Moves: gentleMoves, LeadDuty: 0.25, ArpDuty: 0.25, LeadRhythms: []int{1, 3, 0, 6}, ArpEvery: 2,
		Bass: []bassHit{{0, 3, toneRoot}, {3, 3, toneRoot}, {6, 2, toneFifth}, {8, 3, toneRoot}, {11, 3, toneRoot}, {14, 2, toneOctave}},
		Kick: "x.....x...x.....", Snare: "....x.......x...", Hat: "x.x.x.x.x.x.x.x.", Wave: "soft"},
}

// MoodNames lists the moods' names.
func MoodNames() []string {
	out := make([]string, len(Moods))
	for i, m := range Moods {
		out[i] = m.Name
	}
	return out
}

// LookupMood returns the mood named name.
func LookupMood(name string) (Mood, bool) {
	i := slices.IndexFunc(Moods, func(m Mood) bool { return m.Name == name })
	if i < 0 {
		return Mood{}, false
	}
	return Moods[i], true
}

// romanNumerals are the scale degrees' numerals.
var romanNumerals = [7]string{"I", "II", "III", "IV", "V", "VI", "VII"}

// sharpNames and flatNames spell pitch classes.
var (
	sharpNames = [12]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	flatNames  = [12]string{"C", "Db", "D", "Eb", "E", "F", "Gb", "G", "Ab", "A", "Bb", "B"}
)

// chordLabel returns the roman numeral and the name of the triad on degree deg of s in the key keyName on pitch class pc: upper case for major, lower for minor, ° for diminished and + for augmented.
func chordLabel(s Scale, keyName string, pc, deg int) (roman, name string) {
	third, fifth := s.Triad(deg)
	spell := sharpNames
	if strings.Contains(keyName, "b") || keyName == "F" {
		spell = flatNames
	}
	root := spell[(pc+s.Semitones[deg])%12]
	numeral := romanNumerals[deg]
	switch {
	case third == 4 && fifth == 7:
		return numeral, root
	case third == 3 && fifth == 7:
		return strings.ToLower(numeral), root + "m"
	case third == 3 && fifth == 6:
		return strings.ToLower(numeral) + "°", root + "dim"
	case third == 4 && fifth == 8:
		return numeral + "+", root + "aug"
	}
	return numeral, fmt.Sprintf("%s(%d,%d)", root, third, fifth)
}
