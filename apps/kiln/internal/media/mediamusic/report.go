package mediamusic

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediabeatmap"
	"github.com/nsgo-dev/nsgo-game/pkg/rhythm"
)

// LoopPoints are the loop region in frames (End exclusive) and seconds.
type LoopPoints struct {
	StartFrame   int     `json:"startFrame"`
	EndFrame     int     `json:"endFrame"`
	// StartSeconds is the loopStart a game passes to Music.PlayLooped, since NSGo Game does not read the WAV smpl loop at runtime: https://github.com/nsgo-dev/nsgo-game/issues/4151
	StartSeconds float64 `json:"startSeconds"`
	EndSeconds   float64 `json:"endSeconds"`
	// StartBeat is the beat of the beat map the loop starts on.
	StartBeat int `json:"startBeat"`
}

// ChannelInfo describes a channel.
type ChannelInfo struct {
	Name  string   `json:"name"`
	Role  string   `json:"role"`
	Notes int      `json:"notes"`
	Duty  *float64 `json:"duty,omitempty"`
}

// Summary is what -json reports of a song.
type Summary struct {
	Mood        string        `json:"mood"`
	Key         string        `json:"key"`
	Scale       string        `json:"scale"`
	BPM         float64       `json:"bpm"`
	Bars        int           `json:"bars"`
	IntroBars   int           `json:"introBars"`
	BeatsPerBar int           `json:"beatsPerBar"`
	SampleRate  int           `json:"sampleRate"`
	Frames      int           `json:"frames"`
	Seconds     float64       `json:"seconds"`
	Loop        LoopPoints    `json:"loop"`
	Sections    []Section     `json:"sections"`
	Chords      []Chord       `json:"chords"`
	Channels    []ChannelInfo `json:"channels"`
}

func r6(v float64) float64 { return math.Round(v*1e6) / 1e6 }

// Summary returns the song's summary.
func (s *Song) Summary() Summary {
	rate := float64(s.Rate)
	sum := Summary{
		Mood: s.Mood.Name, Key: s.Key, Scale: s.Scale.Name, BPM: s.BPM, Bars: s.Bars, IntroBars: s.Intro, BeatsPerBar: BeatsPerBar,
		SampleRate: s.Rate, Frames: s.Frames, Seconds: r6(float64(s.Frames) / rate),
		Loop:     LoopPoints{StartFrame: s.LoopStart, EndFrame: s.Frames, StartSeconds: r6(float64(s.LoopStart) / rate), EndSeconds: r6(float64(s.Frames) / rate), StartBeat: s.Intro * BeatsPerBar},
		Sections: s.Sections, Chords: s.Chords,
	}
	for ch := range NumChannels {
		if ch == Harmony && !s.Wave {
			continue
		}
		c := ChannelInfo{Name: ChannelNames[ch], Role: ChannelRoles[ch], Notes: len(s.Channels[ch])}
		if in := s.instrument(ch); in.osc == oscPulse {
			d := in.duty
			c.Duty = &d
		}
		sum.Channels = append(sum.Channels, c)
	}
	return sum
}

// BeatMap returns the song's grid as an NSGo Game beat map titled title: beat 0 at the start of the file, the song's tempo and 4/4.
func (s *Song) BeatMap(title string) ([]byte, error) {
	g := mediabeatmap.Grid{Segments: []mediabeatmap.Segment{{Beat: 0, BPM: s.BPM}}, Meter: mediabeatmap.Meter{BeatsPerBar: BeatsPerBar}}
	return rhythm.EncodeBeatMap(g.BeatMap(title))
}

// MIDI layout: ticks per quarter note, and the General MIDI programs of the pitched channels (0-based: square lead, synth bass and calliope lead).
const (
	MIDIDivision    = 480
	ticksPerStep    = MIDIDivision / StepsPerBeat
	midiDrumChannel = 9
	midiNoteOn      = 0x90
	midiNoteOff     = 0x80
	midiProgram     = 0xC0
	midiMetaName    = 0x03
	midiMetaMarker  = 0x06
	midiMetaEnd     = 0x2F
	midiMetaTempo   = 0x51
	midiMetaTimeSig = 0x58
)

var midiPrograms = [NumChannels]byte{80, 80, 38, 0, 82}

// MIDIChannel returns the MIDI channel a song channel's track plays on: the drums on General MIDI's channel 10, the others on their own.
func MIDIChannel(ch int) int {
	if ch == Drums {
		return midiDrumChannel
	}
	return ch
}

func vlq(b *bytes.Buffer, v uint32) {
	var tmp [5]byte
	i := len(tmp) - 1
	tmp[i] = byte(v & 0x7f)
	for v >>= 7; v > 0; v >>= 7 {
		i--
		tmp[i] = byte(v&0x7f) | 0x80
	}
	b.Write(tmp[i:])
}

type midiEvent struct {
	tick uint32
	data []byte
}

func track(events []midiEvent) []byte {
	slices.SortStableFunc(events, func(a, b midiEvent) int { return int(a.tick) - int(b.tick) })
	var b bytes.Buffer
	var at uint32
	for _, e := range events {
		vlq(&b, e.tick-at)
		b.Write(e.data)
		at = e.tick
	}
	vlq(&b, 0)
	b.Write([]byte{0xFF, midiMetaEnd, 0})
	var out bytes.Buffer
	out.WriteString("MTrk")
	binary.Write(&out, binary.BigEndian, uint32(b.Len()))
	out.Write(b.Bytes())
	return out.Bytes()
}

func meta(kind byte, data []byte) []byte {
	var b bytes.Buffer
	b.Write([]byte{0xFF, kind})
	vlq(&b, uint32(len(data)))
	b.Write(data)
	return b.Bytes()
}

// MIDI returns the song as a Standard MIDI File of type 1 at MIDIDivision ticks a quarter note: a conductor track with the tempo, 4/4 and loopStart and loopEnd markers, then a named track per channel, each note held for its whole length.
func (s *Song) MIDI() []byte {
	var out bytes.Buffer
	out.WriteString("MThd")
	tracks := []int{}
	for ch := range NumChannels {
		if ch != Harmony || s.Wave {
			tracks = append(tracks, ch)
		}
	}
	binary.Write(&out, binary.BigEndian, uint32(6))
	binary.Write(&out, binary.BigEndian, []uint16{1, uint16(len(tracks) + 1), MIDIDivision})

	us := uint32(math.Round(60e6 / s.BPM))
	end := uint32((s.Intro + s.Bars) * StepsPerBar * ticksPerStep)
	conductor := []midiEvent{
		{0, meta(midiMetaName, []byte("kiln music "+s.Mood.Name))},
		{0, meta(midiMetaTempo, []byte{byte(us >> 16), byte(us >> 8), byte(us)})},
		{0, meta(midiMetaTimeSig, []byte{BeatsPerBar, 2, 24, 8})},
		{uint32(s.Intro * StepsPerBar * ticksPerStep), meta(midiMetaMarker, []byte("loopStart"))},
		{end, meta(midiMetaMarker, []byte("loopEnd"))},
	}
	out.Write(track(conductor))
	for _, ch := range tracks {
		c := byte(MIDIChannel(ch))
		ev := []midiEvent{{0, meta(midiMetaName, []byte(ChannelNames[ch]+" "+ChannelRoles[ch]))}}
		if ch != Drums {
			ev = append(ev, midiEvent{0, []byte{midiProgram | c, midiPrograms[ch]}})
		}
		// Note-offs sort before the note-ons of the same tick, so repeated pitches retrigger.
		var offs, ons []midiEvent
		for _, n := range s.Channels[ch] {
			v := byte(min(127, max(1, int(math.Round(n.Vel*100)))))
			ons = append(ons, midiEvent{uint32(n.Step * ticksPerStep), []byte{midiNoteOn | c, byte(n.Pitch), v}})
			offs = append(offs, midiEvent{uint32((n.Step + n.Len) * ticksPerStep), []byte{midiNoteOff | c, byte(n.Pitch), 0}})
		}
		ev = append(append(ev, offs...), ons...)
		out.Write(track(ev))
	}
	return out.Bytes()
}
