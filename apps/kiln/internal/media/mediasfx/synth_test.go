package mediasfx

import (
	"bytes"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaaudioprep"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// renderWAV renders s and decodes the WAV it encodes to, as a player would read it.
func renderWAV(t *testing.T, s Sound) (*audioconv.Buffer, []byte) {
	t.Helper()
	r, err := Render(s)
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := EncodeWAV(&b, r.Buf, s.Bits); err != nil {
		t.Fatal(err)
	}
	back, err := audioconv.DecodeWAV(bytes.NewReader(b.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	return back, b.Bytes()
}

func sound(p Params) Sound {
	return Sound{Version: SoundVersion, SampleRate: SynthRate, Bits: 16, Params: p}
}

// dry is p without the phaser, which adds a delayed copy that can cancel the fundamental, and without the duty sweep, which can narrow a square to nothing; pitch and envelope are measured on it, and TestEffects checks both on their own.
func dry(p Params) Params {
	p.PhaserOffset, p.PhaserSweep, p.DutySweep = 0, 0, 0
	return p
}

const presetSeeds = 8

// TestPresetsMatchParameters renders every preset over several seeds and checks the WAV against what the parameters promise: it is audible, has exactly the length of the envelope or the minimum-frequency cutoff, its envelope follows attack, punch and decay, and the periods between its zero crossings follow the start frequency, slide, arpeggio, repeat and vibrato.
func TestPresetsMatchParameters(t *testing.T) {
	envChecks, pitchChecks := 0, 0
	for _, pr := range Presets {
		for seed := int64(1); seed <= presetSeeds; seed++ {
			p := Generate(pr, seed)
			if err := p.Validate(); err != nil {
				t.Fatalf("%s seed %d: %v", pr.Name, seed, err)
			}
			m := modelOf(p)
			wav, _ := renderWAV(t, sound(p))
			if wav.Frames() != m.frames {
				t.Errorf("%s seed %d: %d frames, want %d", pr.Name, seed, wav.Frames(), m.frames)
			}
			if pr.Name == "random" {
				continue // random parameters may be inaudible or never settle, as sfxr's are
			}
			if peak := wav.PeakDBFS(); peak < -30 {
				t.Errorf("%s seed %d: peak %.1f dBFS, want an audible sound", pr.Name, seed, peak)
			}
			if l := mediaaudioprep.IntegratedLoudness(wav); math.IsInf(l, -1) || l < -45 {
				t.Errorf("%s seed %d: loudness %.1f LUFS", pr.Name, seed, l)
			}

			d := Synthesize(dry(p)).Samples
			// A window's peak follows the envelope once the window holds two periods of a tone, or 16 levels of the noise, which holds one for 1/32 of a period.
			w := 220 // 5 ms
			for i, per := range m.period {
				if m.env[i] < 0.05 {
					continue
				}
				if p.Wave == Noise {
					w = max(w, int(per/Supersample/2))
				} else {
					w = max(w, int(2*per/Supersample))
				}
			}
			if len(d) >= 6*w {
				envChecks++
				if c := correlation(windowPeaks(d, w), windowMeans(m.env, w)); c < 0.85 {
					t.Errorf("%s seed %d: envelope correlation %.3f over %d-sample windows, want at least 0.85 (%+v)", pr.Name, seed, c, w, p)
				}
			}
			if p.Wave == Noise {
				continue
			}
			pitchChecks++
			n, ok, got, want := pitchCheck(d, m, 0.06)
			if n < 3 || (float64(ok) < 0.85*float64(n) && n-ok > 1) {
				t.Errorf("%s seed %d: %d of %d periods within 6%% of the model (%+v)", pr.Name, seed, ok, n, p)
				continue
			}
			first, last := got[:max(1, len(got)/4)], got[len(got)-max(1, len(got)/4):]
			switch pr.Name {
			case "laser", "hit":
				// Falling pitch: the period grows. A repeat or arpeggio would restart it, and these presets have neither.
				if median(last) <= median(first)*1.05 {
					t.Errorf("%s seed %d: period %.2f -> %.2f samples, want a falling pitch (model %.2f -> %.2f)", pr.Name, seed, median(first), median(last), want[0], want[len(want)-1])
				}
			case "powerup", "jump":
				seg := segment(got, want, p, m)
				if len(seg) >= 2 && seg[len(seg)-1] >= seg[0]*0.97 {
					t.Errorf("%s seed %d: period %.2f -> %.2f samples before the first repeat, want a rising pitch", pr.Name, seed, seg[0], seg[len(seg)-1])
				}
			}
		}
	}
	if envChecks < 25 || pitchChecks < 25 {
		t.Errorf("checked the envelope of %d sounds and the pitch of %d, want 25 of each", envChecks, pitchChecks)
	}
}

// segment returns the measured periods up to the first repeat, where powerup's rising pitch starts again; vibrato is left out by comparing the model's trend only when it has none.
func segment(got, want []float64, p Params, m model) []float64 {
	if p.VibratoDepth > 0 {
		return nil
	}
	if len(m.jumps) == 0 {
		return got
	}
	// Periods are in time order and shrink within a segment; the first that grows by a jump starts the next one.
	for i := 1; i < len(want); i++ {
		if want[i] > want[i-1]*1.05 {
			return got[:i]
		}
	}
	return got
}

// TestNoiseIsBroadband checks that the noise presets spread their energy across the band the noise oscillator spans, which is 32 random levels a period, while a square of the same model piles it into harmonics.
func TestNoiseIsBroadband(t *testing.T) {
	const n = 2048
	measure := func(p Params) (float64, bool) {
		x := Synthesize(p).Samples
		start := envLength(p.Attack)
		if len(x) < start+n {
			return 0, false
		}
		power := powerSpectrum(x[start:], n)
		// The noise holds each level for period/32 supersamples, so its spectrum is flat up to about a quarter of that hold rate; the pitch, and the rate, is lowest at the window's end when it falls.
		var period float64
		for _, v := range modelOf(p).period[start : start+n] {
			period = max(period, v)
		}
		hold := 32 * Supersample * SynthRate / period
		hi := min(n/2, int(0.25*hold/SynthRate*n))
		if hi < 12 {
			return 0, false
		}
		return flatness(power, 2, hi), true
	}
	checked := 0
	for _, name := range []string{"explosion", "hit"} {
		pr, _ := LookupPreset(name)
		for seed := int64(1); seed <= 3*presetSeeds; seed++ {
			p := Generate(pr, seed)
			if p.Wave != Noise {
				continue
			}
			f, ok := measure(p)
			if !ok {
				continue
			}
			checked++
			if f < 0.15 {
				t.Errorf("%s seed %d: spectral flatness %.3f, want broadband noise above 0.15 (%+v)", name, seed, f, p)
			}
		}
	}
	if checked < 6 {
		t.Fatalf("only %d noise sounds were long enough to measure", checked)
	}
	// The measure tells the two apart: a steady square piles its energy into harmonics over the same band.
	sq := Defaults()
	sq.Sustain = 0.5
	if f, ok := measure(sq); !ok || f > 0.05 {
		t.Errorf("a steady square has spectral flatness %.3f, want below 0.05", f)
	}
	sq.Wave = Noise
	if f, ok := measure(sq); !ok || f < 0.3 {
		t.Errorf("steady noise has spectral flatness %.3f, want above 0.3", f)
	}
}

// TestSameSeedSameBytes checks that a preset's parameters and the WAV they render depend on the seed alone.
func TestSameSeedSameBytes(t *testing.T) {
	for _, pr := range Presets {
		a, b := Generate(pr, 42), Generate(pr, 42)
		if a != b {
			t.Fatalf("%s: two draws from seed 42 differ: %+v and %+v", pr.Name, a, b)
		}
		if c := Generate(pr, 43); c == a {
			t.Errorf("%s: seeds 42 and 43 draw the same parameters", pr.Name)
		}
		_, wa := renderWAV(t, sound(a))
		_, wb := renderWAV(t, sound(b))
		if !bytes.Equal(wa, wb) {
			t.Errorf("%s: two renders of seed 42 differ", pr.Name)
		}
	}
}

// TestVariants checks that variants differ from the base and from each other, keep every parameter in range and move each by at most the mutation amount, and leave the wave, minimum frequency and volume alone.
func TestVariants(t *testing.T) {
	const amount = 0.1
	for _, pr := range Presets {
		base := Generate(pr, 5)
		if v := Variant(base, 5, 1, amount); v != base {
			t.Errorf("%s: variant 1 is not the base", pr.Name)
		}
		seen := map[Params]int{base: 1}
		for i := 2; i <= 8; i++ {
			v := Variant(base, 5, i, amount)
			if v != Variant(base, 5, i, amount) {
				t.Fatalf("%s: variant %d is not deterministic", pr.Name, i)
			}
			if j, dup := seen[v]; dup {
				t.Errorf("%s: variant %d equals variant %d", pr.Name, i, j)
			}
			seen[v] = i
			if err := v.Validate(); err != nil {
				t.Errorf("%s variant %d: %v", pr.Name, i, err)
			}
			if v.Wave != base.Wave || v.MinFrequency != base.MinFrequency || v.Volume != base.Volume {
				t.Errorf("%s variant %d changed the wave, minimum frequency or volume", pr.Name, i)
			}
			if v.NoiseSeed == base.NoiseSeed {
				t.Errorf("%s variant %d kept the base's noise seed", pr.Name, i)
			}
			bs, vs := base.sliders(), v.sliders()
			moved := 0
			for k := range bs {
				diff := math.Abs(*vs[k].v - *bs[k].v)
				if diff > amount+1e-12 && !(vs[k].name == "frequency" && v.MinFrequency > 0) {
					t.Errorf("%s variant %d: %s moved %.4f, more than %g", pr.Name, i, bs[k].name, diff, amount)
				}
				if diff > 0 {
					moved++
				}
			}
			if moved == 0 {
				t.Errorf("%s variant %d moved nothing", pr.Name, i)
			}
			if f := modelOf(v).frames; f < 100 {
				t.Errorf("%s variant %d lasts only %d samples", pr.Name, i, f)
			}
		}
	}
}

// TestMutateKeepsAboveCutoff checks that a mutation never starts a sound below its minimum frequency, where it would end at once.
func TestMutateKeepsAboveCutoff(t *testing.T) {
	p := Defaults()
	p.Frequency, p.MinFrequency, p.Slide = 0.42, 0.4, -0.2
	for seed := range int64(50) {
		m := Mutate(p, 0.5, seed)
		if m.Frequency <= m.MinFrequency {
			t.Fatalf("seed %d: frequency %.3f at or below the cutoff %.3f", seed, m.Frequency, m.MinFrequency)
		}
	}
}
