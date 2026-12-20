package mediasfx

import (
	"bytes"
	"encoding/binary"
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

// EncodeWAV writes buf as a WAV of bits 16, through audioconv, or 8, as unsigned PCM, or 24, as signed PCM, which audioconv does not write (https://github.com/nsgo-dev/nsgo-game/issues/4134). Samples of an 8-bit Render are exact multiples of 1/128 and are written as they are; 24-bit samples are clamped to [-1, 1] and rounded to steps of 1/8388607.
func EncodeWAV(w io.Writer, buf *audioconv.Buffer, bits int) error {
	switch bits {
	case 16:
		return audioconv.EncodeWAV(w, buf)
	case 8, 24:
	default:
		return fmt.Errorf("sfx: cannot write %d-bit WAV", bits)
	}
	if err := buf.Validate(); err != nil {
		return err
	}
	width := bits / 8
	n := uint64(len(buf.Samples)) * uint64(width)
	if n > math.MaxUint32-38 {
		return errors.New("sfx: audio exceeds the 4 GiB RIFF WAV limit")
	}
	var hdr [44]byte
	copy(hdr[0:4], "RIFF")
	binary.LittleEndian.PutUint32(hdr[4:8], uint32(36+n+n%2))
	copy(hdr[8:16], "WAVEfmt ")
	binary.LittleEndian.PutUint32(hdr[16:20], 16)
	binary.LittleEndian.PutUint16(hdr[20:22], 1) // PCM
	binary.LittleEndian.PutUint16(hdr[22:24], uint16(buf.Channels))
	binary.LittleEndian.PutUint32(hdr[24:28], uint32(buf.SampleRate))
	binary.LittleEndian.PutUint32(hdr[28:32], uint32(buf.SampleRate*buf.Channels*width)) // byte rate
	binary.LittleEndian.PutUint16(hdr[32:34], uint16(buf.Channels*width))                // block align
	binary.LittleEndian.PutUint16(hdr[34:36], uint16(bits))
	copy(hdr[36:40], "data")
	binary.LittleEndian.PutUint32(hdr[40:44], uint32(n))
	data := make([]byte, 44, 44+n+n%2)
	copy(data, hdr[:])
	for _, v := range buf.Samples {
		if bits == 8 {
			k := min(max(math.Round(v*128), -128), 127)
			data = append(data, byte(int(k)+128))
			continue
		}
		k := int32(math.Round(min(max(v, -1), 1) * 8388607))
		data = append(data, byte(k), byte(k>>8), byte(k>>16))
	}
	if n%2 == 1 {
		data = append(data, 0) // RIFF pad byte
	}
	_, err := w.Write(data)
	return err
}
