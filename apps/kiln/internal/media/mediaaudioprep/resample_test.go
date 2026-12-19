package mediaaudioprep

import (
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func sineBuf(rate int, freq, amp, seconds float64) *audioconv.Buffer {
	n := int(math.Round(seconds * float64(rate)))
	buf := &audioconv.Buffer{SampleRate: rate, Channels: 1, Samples: make([]float64, n)}
	for i := range n {
		buf.Samples[i] = amp * math.Sin(2*math.Pi*freq*float64(i)/float64(rate))
	}
	return buf
}

// interior is the frames of a resampled clip far enough from both ends that the filter saw no padding.
func interior(buf *audioconv.Buffer) (int, int) {
	edge := buf.SampleRate / 20
	return edge, buf.Frames() - edge
}

func TestResamplePassesSine(t *testing.T) {
	for _, c := range []struct {
		from, to int
		freq     float64
	}{
		{48000, 44100, 1000},
		{44100, 48000, 1000},
		{44100, 22050, 5000},
		{22050, 44100, 7000},
		{48000, 32000, 12000},
		{44100, 44101, 3000}, // 44101 phases: taps computed per frame
	} {
		in := sineBuf(c.from, c.freq, 0.5, 1)
		out, err := Resample(in, c.to)
		if err != nil {
			t.Fatal(err)
		}
		if want := int(math.Round(float64(in.Frames()) * float64(c.to) / float64(c.from))); out.Frames() != want || out.SampleRate != c.to {
			t.Fatalf("%d -> %d: %d frames at %d Hz, want %d at %d", c.from, c.to, out.Frames(), out.SampleRate, want, c.to)
		}
		lo, hi := interior(out)
		var worst float64
		for i := lo; i < hi; i++ {
			want := 0.5 * math.Sin(2*math.Pi*c.freq*float64(i)/float64(c.to))
			worst = max(worst, math.Abs(out.Samples[i]-want))
		}
		if worst > 1e-3 {
			t.Errorf("%d -> %d, %.0f Hz: worst error %.2e (%.1f dB below the tone), want under 1e-3", c.from, c.to, c.freq, worst, -DB(worst/0.5))
		}
	}
}

func TestResampleAttenuatesAboveNyquist(t *testing.T) {
	// Downsampling 48 kHz to 22.05 kHz puts the new Nyquist at 11.025 kHz: tones above it must not alias back.
	for _, freq := range []float64{11600, 15000, 20000} {
		out, err := Resample(sineBuf(48000, freq, 0.5, 1), 22050)
		if err != nil {
			t.Fatal(err)
		}
		lo, hi := interior(out)
		var sum float64
		for i := lo; i < hi; i++ {
			sum += out.Samples[i] * out.Samples[i]
		}
		rms := math.Sqrt(sum / float64(hi-lo))
		if level := DB(rms / (0.5 / math.Sqrt2)); level > -60 {
			t.Errorf("%.0f Hz tone after downsampling to 22.05 kHz: %.1f dB relative, want under -60", freq, level)
		}
	}
}

func TestResampleScalesLoop(t *testing.T) {
	in := sineBuf(48000, 440, 0.5, 1)
	in.Loop = &audioconv.Loop{Start: 4800, End: 48000}
	out, err := Resample(in, 24000)
	if err != nil {
		t.Fatal(err)
	}
	if out.Loop == nil || *out.Loop != (audioconv.Loop{Start: 2400, End: 24000}) {
		t.Errorf("loop = %v, want 2400..24000", out.Loop)
	}
}
