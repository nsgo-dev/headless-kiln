package mediamusic

import (
	"fmt"
	"slices"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

// Adaptive music, as FMOD and Wwise interactive music lays it out: intensity levels of one piece sharing its key, tempo, chords, melody and bar grid, each a looping clip of layered stems, short stingers in the same key, and an NSGo Game music resource switching between them on the grid.

// DefaultLevels are the levels kiln music -adaptive writes unless -levels names others, lowest intensity first.
var DefaultLevels = []string{"calm", "tense", "combat"}

// The stingers, one-shot clips in the song's key and tempo.
const (
	Victory   = "victory"
	Danger    = "danger"
	Discovery = "discovery"
)

// StingerNames are the stingers' names, which no level may take.
var StingerNames = []string{Victory, Danger, Discovery}

// MinLevels and MaxLevels bound the number of levels.
const MinLevels, MaxLevels = 2, 6

// The points level transitions wait for, as NSGo Game's transition at names them.
const (
	SyncBar  = "bar"
	SyncBeat = "beat"
)

// Level is one intensity level of an adaptive piece. Intensity is 0 for the lowest level and 1 for the highest, which plays the full arrangement. Owner[ch] is the index of the first level whose channel ch plays the same notes, whose stem this level shares, or -1 when the level leaves the channel out.
type Level struct {
	Name      string
	Intensity float64
	Song      *Song
	Owner     [NumChannels]int
}

// Stinger is a one-shot clip of whole bars, after which NSGo Game plays the level Next.
type Stinger struct {
	Name string
	Song *Song
	Next string
}

// Adaptive is an adaptive piece: its full arrangement, its levels, its stingers and Sync, when a level transition lands: SyncBar or SyncBeat.
type Adaptive struct {
	Base     *Song
	Levels   []Level
	Stingers []Stinger
	Sync     string
}

// CheckLevels reports whether names can name the levels: 2 to 6 unique names of lower-case letters, digits and hyphens, none of them a stinger's.
func CheckLevels(names []string) error {
	if len(names) < MinLevels || len(names) > MaxLevels {
		return fmt.Errorf("levels must name %d to %d levels, got %d", MinLevels, MaxLevels, len(names))
	}
	for i, n := range names {
		if n == "" || n[0] == '-' || n[len(n)-1] == '-' {
			return fmt.Errorf("levels: level %d %q must be lower-case letters, digits and inner hyphens", i+1, n)
		}
		for _, r := range n {
			if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-') {
				return fmt.Errorf("levels: level %d %q must be lower-case letters, digits and inner hyphens", i+1, n)
			}
		}
		if slices.Contains(StingerNames, n) {
			return fmt.Errorf("levels: %q is a stinger's name; stingers are %v", n, StingerNames)
		}
		if slices.Contains(names[:i], n) {
			return fmt.Errorf("levels: %q is named twice", n)
		}
	}
	return nil
}

// ComposeAdaptive writes the adaptive piece of o, which must be valid, with the named levels, which CheckLevels must accept. The piece is kiln music -wave's song for o without an intro, at the tempo rounded to the float32 NSGo Game's music resource stores, so the clips' bars are the runtime's bars; its highest level is that song.
func ComposeAdaptive(o Options, levels []string, sync string) *Adaptive {
	m, _ := LookupMood(o.Mood)
	if o.BPM == 0 {
		o.BPM = m.BPM
	}
	o.BPM = float64(float32(o.BPM))
	o.Wave, o.IntroBars = true, 0
	base := Compose(o)
	a := &Adaptive{Base: base, Sync: sync}
	for i, name := range levels {
		x := float64(i) / float64(len(levels)-1)
		lv := Level{Name: name, Intensity: x, Song: base.layer(x)}
		for ch := range NumChannels {
			lv.Owner[ch] = -1
			if len(lv.Song.Channels[ch]) == 0 {
				continue
			}
			lv.Owner[ch] = i
			for j := range i {
				if slices.Equal(a.Levels[j].Song.Channels[ch], lv.Song.Channels[ch]) {
					lv.Owner[ch] = j
					break
				}
			}
		}
		a.Levels = append(a.Levels, lv)
	}
	low, top := levels[0], levels[len(levels)-1]
	a.Stingers = []Stinger{
		{Name: Victory, Song: base.victory(), Next: low},
		{Name: Danger, Song: base.danger(), Next: top},
		{Name: Discovery, Song: base.discovery(), Next: low},
	}
	return a
}

// layer returns the song's arrangement at intensity x, 0..1, on the same grid, chords and melody: the wave channel's pad at every level; below 0.5 the bass on half notes and the lead thinned to its notes on the beat; the arpeggio from 0.25, at half its rate below 0.75; a kick on each downbeat below 0.25, the mood's groove without fills and with eighth-note hats below 0.75; and from 0.75 the full song.
func (s *Song) layer(x float64) *Song {
	l := *s
	l.Channels = [NumChannels][]Note{}
	l.Channels[Harmony] = slices.Clone(s.Channels[Harmony])
	if x < 0.5 {
		for _, n := range s.Channels[Bass] {
			if n.Step%(StepsPerBar/2) == 0 {
				n.Len = StepsPerBar / 2
				l.Channels[Bass] = append(l.Channels[Bass], n)
			}
		}
		var kept []Note
		for _, n := range s.Channels[Lead] {
			if n.Step%StepsPerBeat == 0 {
				n.Vel *= 0.8
				kept = append(kept, n)
			}
		}
		// Each kept note holds until the next one or its bar's end, so the thinned melody stays legato.
		for i := range kept {
			end := (kept[i].Step/StepsPerBar + 1) * StepsPerBar
			if i+1 < len(kept) {
				end = min(end, kept[i+1].Step)
			}
			kept[i].Len = end - kept[i].Step
		}
		l.Channels[Lead] = kept
	} else {
		l.Channels[Bass] = slices.Clone(s.Channels[Bass])
		l.Channels[Lead] = slices.Clone(s.Channels[Lead])
	}
	switch {
	case x < 0.25:
	case x < 0.75:
		l.Channels[Arp] = s.arpAt(2 * s.Mood.ArpEvery)
	default:
		l.Channels[Arp] = slices.Clone(s.Channels[Arp])
	}
	switch {
	case x < 0.25:
		for bar := range s.Bars {
			l.Channels[Drums] = append(l.Channels[Drums], Note{Step: bar * StepsPerBar, Len: 1, Pitch: Kick, Vel: 0.7})
		}
	case x < 0.75:
		for bar := range s.Bars {
			for st := range StepsPerBar {
				n := Note{Step: bar*StepsPerBar + st, Len: 1, Vel: 1}
				switch {
				case s.Mood.Snare[st] == 'x':
					n.Pitch = Snare
				case s.Mood.Kick[st] == 'x':
					n.Pitch = Kick
				case s.Mood.Hat[st] == 'x' && st%2 == 0:
					n.Pitch, n.Vel = Hat, 0.5
					if st%4 == 0 {
						n.Vel = 0.75
					}
				default:
					continue
				}
				l.Channels[Drums] = append(l.Channels[Drums], n)
			}
		}
	default:
		l.Channels[Drums] = slices.Clone(s.Channels[Drums])
	}
	l.place()
	return &l
}

// arpAt sweeps each bar's chord as arp does, every steps instead of the mood's rate. The song must have no intro.
func (s *Song) arpAt(every int) []Note {
	order := []int{0, 1, 2, 3}
	if s.Mood.ArpUpDown {
		order = []int{0, 1, 2, 3, 2, 1}
	}
	var out []Note
	for bar := range s.Bars {
		d := s.Chords[bar].Degree
		tones := []int{d, d + 2, d + 4, d + 7}
		for i, st := 0, 0; st < StepsPerBar; i, st = i+1, st+every {
			out = append(out, Note{Step: bar*StepsPerBar + st, Len: every, Pitch: s.Scale.Pitch(s.arpBase(), tones[order[i%len(order)]]), Vel: 0.9})
		}
	}
	return out
}

// stinger returns a one-shot song of bars bars playing notes, on the song's key, tempo and instruments.
func (s *Song) stinger(bars int, notes [NumChannels][]Note) *Song {
	st := *s
	st.Bars, st.Intro, st.Chords, st.Sections = bars, 0, nil, nil
	st.Channels = notes
	for ch := range st.Channels {
		slices.SortStableFunc(st.Channels[ch], func(a, b Note) int { return a.Step - b.Step })
	}
	st.Frames, st.LoopStart = st.FrameAt(bars*StepsPerBar), 0
	st.oneShot = true
	st.place()
	return &st
}

// lead, bass and pad notes of a stinger: a lead note on scale step deg above leadBase, a bass root of the triad on degree d, and the pad on scale step deg above waveBase.
func (s *Song) leadNote(step, n, deg int) Note {
	return Note{Step: step, Len: n, Pitch: s.Scale.Pitch(s.leadBase(), deg), Vel: 1}
}
func (s *Song) bassNote(step, n, d int) Note {
	return Note{Step: step, Len: n, Pitch: s.bassTone(d, toneRoot), Vel: 1}
}
func (s *Song) padNote(step, n, deg int) Note {
	return Note{Step: step, Len: n, Pitch: s.Scale.Pitch(s.waveBase(), deg), Vel: 1}
}
func drum(step, pitch int, vel float64) Note { return Note{Step: step, Len: 1, Pitch: pitch, Vel: vel} }

// victory is two bars: the lead climbs the tonic triad to the tonic two octaves up, turns over the dominant and lands on the tonic for the second bar, over a tonic, dominant, tonic bass and pad, with a snare roll into the last downbeat. Every note ends a beat before the clip does.
func (s *Song) victory() *Song {
	var n [NumChannels][]Note
	n[Lead] = []Note{s.leadNote(0, 2, 7), s.leadNote(2, 2, 9), s.leadNote(4, 2, 11), s.leadNote(6, 6, 14), s.leadNote(12, 2, 11), s.leadNote(14, 2, 13), s.leadNote(16, 12, 14)}
	n[Bass] = []Note{s.bassNote(0, 8, 0), s.bassNote(8, 8, 4), s.bassNote(16, 12, 0)}
	n[Harmony] = []Note{s.padNote(0, 8, 2), s.padNote(8, 8, 6), s.padNote(16, 12, 4)}
	n[Drums] = []Note{drum(0, Kick, 1), drum(4, Snare, 0.8), drum(8, Kick, 1), drum(12, Snare, 0.6), drum(13, Snare, 0.7), drum(14, Snare, 0.8), drum(15, Snare, 0.9), drum(16, Kick, 1)}
	return s.stinger(2, n)
}

// danger is one bar over the dominant: eighth-note bass on its root, the pad on its third (the leading tone), the lead turning up to the leading tone and a snare roll swelling under it, unresolved, so the level after it resolves to its tonic start.
func (s *Song) danger() *Song {
	var n [NumChannels][]Note
	n[Lead] = []Note{s.leadNote(0, 2, 11), s.leadNote(2, 2, 10), s.leadNote(4, 2, 11), s.leadNote(6, 2, 12), s.leadNote(8, 4, 13)}
	for st := 0; st < 12; st += 2 {
		n[Bass] = append(n[Bass], s.bassNote(st, 2, 4))
	}
	n[Harmony] = []Note{s.padNote(0, 12, 6)}
	n[Drums] = []Note{drum(0, Kick, 1)}
	for st := 1; st < 12; st++ {
		n[Drums] = append(n[Drums], drum(st, Snare, 0.4+0.05*float64(st)))
	}
	return s.stinger(1, n)
}

// discovery is one bar: the arpeggio runs the tonic triad up two octaves in sixteenths, and the lead holds the high tonic over the tonic's bass and pad, with soft hats on the beats.
func (s *Song) discovery() *Song {
	var n [NumChannels][]Note
	for i, deg := range []int{0, 2, 4, 7, 9, 11, 14, 16} {
		n[Arp] = append(n[Arp], Note{Step: i, Len: 1, Pitch: s.Scale.Pitch(s.arpBase(), deg), Vel: 0.9})
	}
	n[Lead] = []Note{s.leadNote(8, 4, 14)}
	n[Bass] = []Note{s.bassNote(0, 8, 0)}
	n[Harmony] = []Note{s.padNote(0, 12, 2)}
	n[Drums] = []Note{drum(0, Hat, 0.6), drum(4, Hat, 0.5), drum(8, Hat, 0.6)}
	return s.stinger(1, n)
}

// BeatSeconds and BarSeconds are the length of a beat and of a bar at the song's tempo.
func (s *Song) BeatSeconds() float64 { return 60 / s.BPM }
func (s *Song) BarSeconds() float64  { return BeatsPerBar * 60 / s.BPM }

// Transitions returns the piece's transition rules, as NSGo Game's InteractiveMusic.SwitchTo looks them up: exact from and to first, then from *.
//   - A level up lands on the next Sync point and fades the old level out over a beat; up to the highest level it plays the danger stinger first, so the highest level starts on the bar after it.
//   - A level down lands on the next Sync point, fades the old level out over a bar and the new one in over a beat.
//   - A level starts from its top rather than with NSGo Game's sameBar enter: InteractiveMusic launches a clip entered partway through audio.Player on an engine frame (pkg/sound/interactive.go:1273), which would lose the sample-aligned start of every stem.
//   - Any clip, a stinger included, goes to a level on the next Sync point with a beat's fade out.
//   - Any clip goes to a stinger on the next beat with a beat's fade out; the stinger then plays its Next level.
func (a *Adaptive) Transitions() []resource.MusicTransition {
	beat, bar := float32(a.Base.BeatSeconds()), float32(a.Base.BarSeconds())
	top := len(a.Levels) - 1
	var out []resource.MusicTransition
	for i, from := range a.Levels {
		for j, to := range a.Levels {
			switch {
			case i < j:
				t := resource.MusicTransition{From: from.Name, To: to.Name, At: a.Sync, FadeOut: beat}
				if j == top {
					t.Via = Danger
				}
				out = append(out, t)
			case i > j:
				out = append(out, resource.MusicTransition{From: from.Name, To: to.Name, At: a.Sync, FadeOut: bar, FadeIn: beat})
			}
		}
	}
	for _, to := range a.Levels {
		out = append(out, resource.MusicTransition{From: "*", To: to.Name, At: a.Sync, FadeOut: beat})
	}
	for _, st := range a.Stingers {
		out = append(out, resource.MusicTransition{From: "*", To: st.Name, At: SyncBeat, FadeOut: beat})
	}
	return out
}

// Music returns the piece as an NSGo Game music resource titled title: a looping clip per level listing its stems, stem(owner, ch) naming the file of channel ch that level owner owns, a one-shot clip per stinger, stinger(i) naming stinger i's file, the transitions, and the stingers again as clips InteractiveMusic.Stinger plays over the music on the next beat.
func (a *Adaptive) Music(title string, stem func(owner, ch int) string, stinger func(i int) string) *resource.Music {
	m := &resource.Music{Header: resource.NewHeader(resource.KindMusic), Name: title, BPM: float32(a.Base.BPM), BeatsPerBar: BeatsPerBar, Transitions: a.Transitions()}
	for _, lv := range a.Levels {
		c := resource.MusicClip{Name: lv.Name, Loop: true}
		for ch, o := range lv.Owner {
			if o >= 0 {
				c.Stems = append(c.Stems, stem(o, ch))
			}
		}
		m.Clips = append(m.Clips, c)
	}
	for i, st := range a.Stingers {
		m.Clips = append(m.Clips, resource.MusicClip{Name: st.Name, Source: stinger(i), Next: st.Next})
		m.Stingers = append(m.Stingers, resource.MusicStinger{Clip: st.Name, At: SyncBeat})
	}
	return m
}
