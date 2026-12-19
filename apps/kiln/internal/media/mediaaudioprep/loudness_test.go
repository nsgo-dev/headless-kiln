package mediaaudioprep

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

// segment is a stretch of a test tone: its peak level in dBFS and length in seconds.
type segment struct {
	db, seconds float64
}

// tone returns a phase-continuous sine of freq Hz at rate through the segments, the same on every channel.
func tone(rate, channels int, freq float64, segs ...segment) *audioconv.Buffer {
	var samples []float64
	n := 0
	for _, s := range segs {
		a := FromDB(s.db)
		if math.IsInf(s.db, -1) {
			a = 0
		}
		frames := int(math.Round(s.seconds * float64(rate)))
		for range frames {
			v := a * math.Sin(2*math.Pi*freq*float64(n)/float64(rate))
			for range channels {
				samples = append(samples, v)
			}
			n++
		}
	}
	return &audioconv.Buffer{SampleRate: rate, Channels: channels, Samples: samples}
}

func TestKWeightingMatchesBS1770Table(t *testing.T) {
	k := kWeighting(48000)
	want := [2]biquad{
		{b0: 1.53512485958697, b1: -2.69169618940638, b2: 1.19839281085285, a1: -1.69065929318241, a2: 0.73248077421585},
		{b0: 1, b1: -2, b2: 1, a1: -1.99004745483398, a2: 0.99007225036621},
	}
	for s := range 2 {
		got, w := k[s], want[s]
		for _, c := range []struct {
			name      string
			got, want float64
		}{{"b0", got.b0, w.b0}, {"b1", got.b1, w.b1}, {"b2", got.b2, w.b2}, {"a1", got.a1, w.a1}, {"a2", got.a2, w.a2}} {
			if math.Abs(c.got-c.want) > 1e-8 {
				t.Errorf("stage %d %s = %.14f, want %.14f", s+1, c.name, c.got, c.want)
			}
		}
	}
}

// TestIntegratedLoudnessEBU3341 runs the synthesizable minimum-requirement cases of EBU Tech 3341 (1 kHz stereo tones, steady and gated), each to be measured within 0.1 LU.
func TestIntegratedLoudnessEBU3341(t *testing.T) {
	cases := []struct {
		name string
		segs []segment
		want float64
	}{
		{"case1 -23 dBFS", []segment{{-23, 20}}, -23},
		{"case2 -33 dBFS", []segment{{-33, 20}}, -33},
		{"case3 relative gate", []segment{{-36, 10}, {-23, 60}, {-36, 10}}, -23},
		{"case4 absolute and relative gates", []segment{{-72, 10}, {-36, 10}, {-23, 60}, {-36, 10}, {-72, 10}}, -23},
		{"case5 level changes", []segment{{-26, 20}, {-20, 20.1}, {-26, 20}}, -23},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := IntegratedLoudness(tone(48000, 2, 1000, c.segs...))
			if math.Abs(got-c.want) > 0.1 {
				t.Errorf("integrated loudness = %.3f LUFS, want %.1f +- 0.1", got, c.want)
			}
		})
	}
}

func TestIntegratedLoudnessOtherRatesAndMono(t *testing.T) {
	// A mono channel weighs as one of a stereo pair, so a mono tone reads 3.01 LU below the same tone on both channels.
	for _, rate := range []int{44100, 22050, 96000} {
		got := IntegratedLoudness(tone(rate, 1, 1000, segment{-20, 5}))
		if want := -23.01; math.Abs(got-want) > 0.1 {
			t.Errorf("%d Hz mono -20 dBFS tone = %.3f LUFS, want %.2f +- 0.1", rate, got, want)
		}
	}
	if got := IntegratedLoudness(tone(48000, 2, 1000, segment{math.Inf(-1), 2})); !math.IsInf(got, -1) {
		t.Errorf("silence = %v LUFS, want -Inf", got)
	}
	if got := IntegratedLoudness(tone(48000, 2, 1000, segment{-80, 2})); !math.IsInf(got, -1) {
		t.Errorf("a tone under the -70 LUFS gate = %v LUFS, want -Inf", got)
	}
	// A clip shorter than one 400 ms block is measured as one block.
	if got := IntegratedLoudness(tone(48000, 2, 1000, segment{-23, 0.2})); math.Abs(got+23) > 0.1 {
		t.Errorf("200 ms tone = %.3f LUFS, want -23 +- 0.1", got)
	}
}

func TestTruePeak(t *testing.T) {
	const rate = 48000
	// A quarter-rate sine with a 45 degree phase has samples at 0.707 of its peak; 4x oversampling finds the peak between them.
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 1}
	for n := range rate {
		buf.Samples = append(buf.Samples, 0.5*math.Sin(math.Pi/2*float64(n)+math.Pi/4))
	}
	var sample float64
	for _, s := range buf.Samples {
		sample = max(sample, math.Abs(s))
	}
	if got := DB(sample); math.Abs(got-(-9.03)) > 0.01 {
		t.Fatalf("sample peak = %.3f dBFS, want -9.03", got)
	}
	if got := DB(TruePeak(buf)); math.Abs(got-(-6.02)) > 0.2 {
		t.Errorf("true peak = %.3f dBTP, want -6.02 +- 0.2", got)
	}
	// A 1 kHz full-scale tone reads 0 dBTP.
	if got := DB(TruePeak(tone(rate, 2, 1000, segment{0, 1}))); math.Abs(got) > 0.05 {
		t.Errorf("1 kHz 0 dBFS true peak = %.3f dBTP, want 0", got)
	}
}

// noiseWithClicks is deterministic noise with a loud 1 ms burst every half second: a clip whose peaks a loudness gain pushes over any ceiling.
func noiseWithClicks(rate int, seconds float64) *audioconv.Buffer {
	frames := int(seconds * float64(rate))
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 2, Samples: make([]float64, 2*frames)}
	state := uint32(12345)
	rnd := func() float64 {
		state ^= state << 13
		state ^= state >> 17
		state ^= state << 5
		return float64(state)/float64(math.MaxUint32)*2 - 1
	}
	burst := rate / 1000
	for i := range frames {
		for c := range 2 {
			v := 0.1 * rnd()
			if i%(rate/2) < burst {
				v += 0.9 * math.Sin(2*math.Pi*3000*float64(i)/float64(rate))
			}
			buf.Samples[2*i+c] = v
		}
	}
	return buf
}

func TestNormalizeHitsTargetUnderCeiling(t *testing.T) {
	cases := []struct {
		name        string
		in          *audioconv.Buffer
		wantLimited bool
	}{
		{"quiet tone needs gain only", tone(48000, 2, 440, segment{-35, 3}), false},
		{"clicks need the limiter", noiseWithClicks(48000, 4), true},
		{"loud tone needs attenuation", tone(44100, 1, 220, segment{-0.5, 3}), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out, rep, err := Prepare(c.in, Options{Normalize: true, TargetLUFS: -16, Ceiling: true, CeilingDBTP: -1, Name: c.name})
			if err != nil {
				t.Fatal(err)
			}
			if got := IntegratedLoudness(out); math.Abs(got+16) > 0.5 {
				t.Errorf("output loudness = %.3f LUFS, want -16 +- 0.5", got)
			}
			if tp := DB(TruePeak(out)); tp > -1 {
				t.Errorf("output true peak = %.3f dBTP, over the -1 dBTP ceiling", tp)
			}
			if rep.Limited != c.wantLimited {
				t.Errorf("limited = %v, want %v (gain %.2f dB, reduction %.2f dB, notes %q)", rep.Limited, c.wantLimited, rep.GainDB, rep.LimiterReductionDB, rep.Notes)
			}
			if c.wantLimited && len(rep.Notes) == 0 {
				t.Error("a limited clip reports no note saying so")
			}
			if math.Abs(rep.LUFSAfter-IntegratedLoudness(out)) > 1e-9 || rep.TruePeakAfter > -1 {
				t.Errorf("report after = %.3f LUFS, %.3f dBTP, disagrees with the output", rep.LUFSAfter, rep.TruePeakAfter)
			}
		})
	}
}
