package mediababble

import (
	"bytes"
	"encoding/json"
	"math"
)

// CueVersion is the version of the cue files kiln babble writes.
const CueVersion = 1

// Cue is a line's reveal and sound timing, written beside its audio as <name>.cue.json, so a game reveals the text in step with the sounds. Times are seconds from the line's start, rounded to the microsecond. NSGo Game's Typewriter reveals the same glyphs at the same times when it runs at Speed characters per second with Pauses as its PunctuationPause, and its OnReveal glyph indices are the glyphs' indices here.
type Cue struct {
	Version int    `json:"version"`
	Text    string `json:"text"`
	Speaker string `json:"speaker,omitempty"`
	Voice   Voice  `json:"voice"`
	Mode    string `json:"mode"`
	// Speed is the typewriter's characters per second, and Pauses its step multipliers after punctuation.
	Speed  float64            `json:"speed"`
	Pauses map[string]float64 `json:"pauses"`
	Seed   uint64             `json:"seed"`
	// Audio is the line's WAV, or the audio sprite holding it from SpriteStart seconds.
	Audio       string   `json:"audio"`
	SpriteStart *float64 `json:"spriteStart,omitempty"`
	SampleRate  int      `json:"sampleRate"`
	Frames      int      `json:"frames"`
	Seconds     float64  `json:"seconds"`
	// RevealEnd is when the last glyph appears.
	RevealEnd float64 `json:"revealEnd"`
	// Subtitle is the subtitle cue the line came from, in seconds of its file.
	Subtitle *CueSpan   `json:"subtitle,omitempty"`
	Glyphs   []CueGlyph `json:"glyphs"`
	Blips    []Event    `json:"blips"`
}

// CueSpan is a start and end in seconds.
type CueSpan struct {
	Start float64 `json:"start"`
	End   float64 `json:"end"`
}

// CueGlyph is one glyph's reveal.
type CueGlyph struct {
	Index  int     `json:"index"`
	Text   string  `json:"text"`
	Icon   bool    `json:"icon,omitempty"`
	Reveal float64 `json:"reveal"`
	// Blip is the index into Blips of the sound the glyph starts, or -1.
	Blip int `json:"blip"`
}

// us rounds t to the microsecond, so cue files read the same on every architecture.
func us(t float64) float64 { return math.Round(t*1e6) / 1e6 }

// NewCue describes res, voiced with v in mode under o, whose audio has frames samples; text is the line as given.
func NewCue(text, speaker string, v Voice, mode string, o Options, res Result, frames int) Cue {
	c := Cue{Version: CueVersion, Text: text, Speaker: speaker, Voice: v, Mode: mode, Speed: o.Speed, Pauses: map[string]float64{}, Seed: o.Seed, SampleRate: o.Rate, Frames: frames}
	c.Voice.Mode = mode
	for r, m := range o.Pauses {
		c.Pauses[string(r)] = float64(m)
	}
	c.Seconds = us(float64(frames) / float64(o.Rate))
	c.RevealEnd = us(RevealEnd(res.Glyphs))
	starts := map[int]int{}
	c.Blips = make([]Event, len(res.Events))
	for i, ev := range res.Events {
		starts[ev.Glyphs[0]] = i
		ev.Start, ev.End = us(ev.Start), us(ev.End)
		ev.Pitch = math.Round(ev.Pitch*100) / 100
		ev.Glide = math.Round(ev.Glide*1000) / 1000
		c.Blips[i] = ev
	}
	c.Glyphs = make([]CueGlyph, len(res.Glyphs))
	for i, g := range res.Glyphs {
		b, ok := starts[i]
		if !ok {
			b = -1
		}
		c.Glyphs[i] = CueGlyph{Index: g.Index, Text: g.Text, Icon: g.Icon, Reveal: us(g.Reveal), Blip: b}
	}
	return c
}

// Encode writes the cue as indented JSON with a trailing newline.
func (c Cue) Encode() ([]byte, error) {
	data, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}
