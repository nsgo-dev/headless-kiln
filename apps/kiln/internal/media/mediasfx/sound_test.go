package mediasfx

import (
	"bytes"
	"encoding/binary"
	"math"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// TestSoundRoundTrip checks that a params file decodes to the sound it was written from and renders the same bytes.
func TestSoundRoundTrip(t *testing.T) {
	lufs := -16.0
	for _, s := range []Sound{
		sound(Generate(Presets[0], 3)),
		{Version: SoundVersion, Preset: "laser", SampleRate: 22050, Bits: 8, LUFS: &lufs, Params: Variant(Generate(Presets[1], 9), 9, 4, 0.2)},
		{Version: SoundVersion, Preset: "random", SampleRate: 48000, Bits: 16, Params: Generate(Presets[len(Presets)-1], 11)},
	} {
		data, err := s.Encode()
		if err != nil {
			t.Fatal(err)
		}
		back, err := DecodeSound(data)
		if err != nil {
			t.Fatalf("%s: %v\n%s", s.Preset, err, data)
		}
		if back.Params != s.Params || back.SampleRate != s.SampleRate || back.Bits != s.Bits || (back.LUFS == nil) != (s.LUFS == nil) || (s.LUFS != nil && *back.LUFS != *s.LUFS) {
			t.Fatalf("%s: decoded %+v, want %+v", s.Preset, back, s)
		}
		again, err := back.Encode()
		if err != nil || !bytes.Equal(again, data) {
			t.Errorf("%s: re-encoded params differ", s.Preset)
		}
		_, a := renderWAV(t, s)
		_, b := renderWAV(t, back)
		if !bytes.Equal(a, b) {
			t.Errorf("%s: the decoded sound renders different bytes", s.Preset)
		}
	}
}

func TestDecodeSoundRejects(t *testing.T) {
	good, err := sound(Defaults()).Encode()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := DecodeSound(good); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	for _, c := range []struct{ name, from, to, want string }{
		{"unknown key", `"bits": 16,`, `"bits": 16, "pitch": 3,`, "unknown field"},
		{"unknown param", `"wave": "square",`, `"wave": "square", "vibratoDelay": 0,`, "unknown field"},
		{"missing param", `"punch": 0,`, ``, "punch is missing"},
		{"wave", `"square"`, `"triangle"`, "wave"},
		{"range", `"frequency": 0.3`, `"frequency": 1.5`, "frequency is 1.5"},
		{"bipolar range", `"slide": 0,`, `"slide": -1.2,`, "slide is -1.2"},
		{"unipolar", `"decay": 0.4`, `"decay": -0.1`, "decay is -0.1"},
		{"bits", `"bits": 16`, `"bits": 12`, "bits is 12"},
		{"rate", `"sampleRate": 44100`, `"sampleRate": 1000`, "sampleRate is 1000"},
		{"lufs", `"bits": 16,`, `"bits": 16, "lufs": 3,`, "lufs is 3"},
		{"version", `"version": 1`, `"version": 2`, "version is 2"},
		{"trailing", "}\n", "} {}", "more than one"},
	} {
		data := strings.Replace(string(good), c.from, c.to, 1)
		if data == string(good) && c.from != "" {
			t.Fatalf("%s: %q is not in the encoded defaults:\n%s", c.name, c.from, good)
		}
		if c.name == "trailing" {
			data = string(good[:len(good)-1]) + " {}"
		}
		_, err := DecodeSound([]byte(data))
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: error %v, want one mentioning %q", c.name, err, c.want)
		}
	}
}

func TestParamsValidate(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatal(err)
	}
	for name, edit := range map[string]func(*Params){
		"nan":     func(p *Params) { p.Duty = math.NaN() },
		"inf":     func(p *Params) { p.LowPass = math.Inf(1) },
		"volume":  func(p *Params) { p.Volume = 1.01 },
		"wave":    func(p *Params) { p.Wave = "" },
		"bipolar": func(p *Params) { p.PhaserSweep = -1.0001 },
	} {
		p := Defaults()
		edit(&p)
		if err := p.Validate(); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// TestEightBit checks that 8-bit output is unsigned 8-bit PCM whose decoded samples are the rendered ones, at the requested rate.
func TestEightBit(t *testing.T) {
	s := sound(Generate(Presets[3], 2))
	s.Bits, s.SampleRate = 8, 22050
	r, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	wav, data := renderWAV(t, s)
	if bits := binary.LittleEndian.Uint16(data[34:36]); bits != 8 || wav.SampleRate != 22050 {
		t.Fatalf("%d-bit at %d Hz, want 8-bit at 22050", bits, wav.SampleRate)
	}
	if len(data) != 44+r.Buf.Frames()+r.Buf.Frames()%2 {
		t.Errorf("%d bytes for %d frames", len(data), r.Buf.Frames())
	}
	if want := int(math.Round(float64(r.Frames) * 22050 / SynthRate)); math.Abs(float64(wav.Frames()-want)) > 2 {
		t.Errorf("%d frames at 22050 Hz, want about %d", wav.Frames(), want)
	}
	for i, v := range wav.Samples {
		if v != r.Buf.Samples[i] {
			t.Fatalf("sample %d decodes to %v, rendered %v", i, v, r.Buf.Samples[i])
		}
	}
	if wav.Peak() < 0.05 {
		t.Errorf("peak %v", wav.Peak())
	}
}

// TestTwentyFourBit checks that 24-bit output is signed 24-bit PCM that decodes within one step of the samples, clamped to full scale.
func TestTwentyFourBit(t *testing.T) {
	in := &audioconv.Buffer{SampleRate: 48000, Channels: 2, Samples: []float64{0, 1, -1, 0.5, -0.25, 1e-7, 1.5, -2, 0.123456, -0.75}}
	var b bytes.Buffer
	if err := EncodeWAV(&b, in, 24); err != nil {
		t.Fatal(err)
	}
	data := b.Bytes()
	if bits, align := binary.LittleEndian.Uint16(data[34:36]), binary.LittleEndian.Uint16(data[32:34]); bits != 24 || align != 6 {
		t.Fatalf("%d-bit with block align %d, want 24 and 6", bits, align)
	}
	if n := 3 * len(in.Samples); len(data) != 44+n+n%2 || binary.LittleEndian.Uint32(data[40:44]) != uint32(n) {
		t.Fatalf("%d bytes for %d samples", len(data), len(in.Samples))
	}
	out, err := audioconv.DecodeWAV(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	for i, v := range in.Samples {
		want := min(max(v, -1), 1)
		if math.Abs(out.Samples[i]-want) > 1.0/8388608 {
			t.Errorf("sample %d decodes to %v, want %v", i, out.Samples[i], want)
		}
	}
	// The decoded file encodes back to the same bytes, as audioconv's 24-bit scale is the inverse of its decoder's.
	var again bytes.Buffer
	if err := EncodeWAV(&again, out, 24); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(again.Bytes(), data) {
		t.Error("a decoded 24-bit WAV does not encode back to its bytes")
	}
	if err := EncodeWAV(&b, in, 12); err == nil {
		t.Error("EncodeWAV wrote a 12-bit WAV")
	}
}

// TestLoudness checks that a normalized sound reaches its loudness under the true-peak ceiling.
func TestLoudness(t *testing.T) {
	lufs := -14.0
	for _, pr := range Presets[:7] {
		s := sound(Generate(pr, 1))
		s.LUFS = &lufs
		r, err := Render(s)
		if err != nil {
			t.Fatal(err)
		}
		if math.Abs(r.Prep.LUFSAfter-lufs) > 0.5 || r.Prep.TruePeakAfter > CeilingDBTP+0.01 {
			t.Errorf("%s: %.2f LUFS at %.2f dBTP, want %g under %g", pr.Name, r.Prep.LUFSAfter, r.Prep.TruePeakAfter, lufs, CeilingDBTP)
		}
	}
}
