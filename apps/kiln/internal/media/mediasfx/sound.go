package mediasfx

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"strconv"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// SoundVersion is the version of the params file Sound is.
const SoundVersion = 1

// Sound is everything a rendered sound's bytes depend on, written beside every WAV kiln sfx makes so that rendering it again gives the same file.
type Sound struct {
	Version int `json:"version"`
	// Preset is the generator the parameters came from, for reference only.
	Preset     string `json:"preset,omitempty"`
	SampleRate int    `json:"sampleRate"`
	Bits       int    `json:"bits"`
	// LUFS, when set, normalizes the integrated loudness to it under a -1 dBTP true-peak ceiling.
	LUFS   *float64 `json:"lufs,omitempty"`
	Params Params   `json:"params"`
}

// Sample rate limits.
const (
	MinRate = 8000
	MaxRate = 192000
)

// CeilingDBTP is the true-peak ceiling of a normalized sound.
const CeilingDBTP = -1.0

// Validate reports the first field of s that Render cannot use.
func (s Sound) Validate() error {
	if s.Version != SoundVersion {
		return fmt.Errorf("version is %d; this kiln reads version %d", s.Version, SoundVersion)
	}
	if s.SampleRate < MinRate || s.SampleRate > MaxRate {
		return fmt.Errorf("sampleRate is %d; it must lie in %d..%d", s.SampleRate, MinRate, MaxRate)
	}
	if s.Bits != 8 && s.Bits != 16 {
		return fmt.Errorf("bits is %d; it must be 8 or 16", s.Bits)
	}
	if s.LUFS != nil && (math.IsNaN(*s.LUFS) || *s.LUFS >= 0 || *s.LUFS < -70) {
		return fmt.Errorf("lufs is %v; it must lie in -70..0", *s.LUFS)
	}
	if err := s.Params.Validate(); err != nil {
		return fmt.Errorf("params: %w", err)
	}
	return nil
}

// DecodeSound reads a params file strictly: unknown keys, a missing params object and out-of-range values are errors.
func DecodeSound(data []byte) (Sound, error) {
	var raw struct {
		Sound
		Params *json.RawMessage `json:"params"`
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Sound{}, err
	}
	if dec.More() {
		return Sound{}, errors.New("more than one JSON value")
	}
	if raw.Params == nil {
		return Sound{}, errors.New("no params object")
	}
	s := raw.Sound
	// Every parameter must be given, so a file never depends on defaults that could change.
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(*raw.Params, &keys); err != nil {
		return Sound{}, fmt.Errorf("params: %w", err)
	}
	pdec := json.NewDecoder(bytes.NewReader(*raw.Params))
	pdec.DisallowUnknownFields()
	if err := pdec.Decode(&s.Params); err != nil {
		return Sound{}, fmt.Errorf("params: %w", err)
	}
	want := append([]string{"wave", "noiseSeed"}, s.Params.names()...)
	for _, k := range want {
		if _, ok := keys[k]; !ok {
			return Sound{}, fmt.Errorf("params: %s is missing", k)
		}
	}
	if err := s.Validate(); err != nil {
		return Sound{}, err
	}
	return s, nil
}

func (p *Params) names() []string {
	var out []string
	for _, s := range p.sliders() {
		out = append(out, s.name)
	}
	return out
}

// Encode returns s as indented JSON, which DecodeSound reads back to the same values: Go writes the shortest decimal that parses to each float64.
func (s Sound) Encode() ([]byte, error) {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(data, '\n'), nil
}

// Rendered is a rendered sound and what mediaaudioprep did to it.
type Rendered struct {
	Buf    *audioconv.Buffer
	Prep   mediaaudioprep.Report
	Frames int // frames synthesized at SynthRate
}

// ditherStream is the PCG stream of the 8-bit dither.
const ditherStream = 0x6469746838 // "dith8"

// Render synthesizes s, resamples it to s.SampleRate and normalizes it to s.LUFS through mediaaudioprep.Prepare, which dithers it to 16 bits; at 8 bits it is dithered again, with TPDF dither of one 8-bit step peak. The dither is seeded from the noise seed, so the bytes depend on s alone. s must be valid.
func Render(s Sound) (Rendered, error) {
	raw := Synthesize(s.Params)
	o := mediaaudioprep.Options{Rate: s.SampleRate, Name: "sfx:" + strconv.FormatUint(s.Params.NoiseSeed, 16)}
	if s.LUFS != nil {
		o.Normalize, o.TargetLUFS = true, *s.LUFS
		o.Ceiling, o.CeilingDBTP = true, CeilingDBTP
	}
	buf, rep, err := mediaaudioprep.Prepare(raw, o)
	if err != nil {
		return Rendered{}, err
	}
	if s.Bits == 8 {
		r := rand.New(rand.NewPCG(s.Params.NoiseSeed, ditherStream))
		for i, v := range buf.Samples {
			d := r.Float64() + r.Float64() - 1
			k := min(max(math.Round(v*128+d), -128), 127)
			buf.Samples[i] = k / 128
		}
	}
	return Rendered{Buf: buf, Prep: rep, Frames: raw.Frames()}, nil
}

// EncodeWAV writes buf as a WAV of bits 8, 16 or 24 through audioconv.EncodeWAVBits, which scales a sample by 2^(bits-1), so the file decodes back to the samples of an 8-bit Render exactly, and 24-bit samples round to steps of 1/8388608, clamped to the width's codes.
func EncodeWAV(w io.Writer, buf *audioconv.Buffer, bits int) error {
	switch bits {
	case 8, 16, 24:
		return audioconv.EncodeWAVBits(w, buf, bits)
	}
	return fmt.Errorf("sfx: cannot write %d-bit WAV", bits)
}
