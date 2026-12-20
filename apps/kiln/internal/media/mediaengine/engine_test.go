package mediaengine

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

func presetOptions(t *testing.T, name string, steps int) Options {
	t.Helper()
	e, ok := LookupPreset(name)
	if !ok {
		t.Fatalf("no preset %s", name)
	}
	o := DefaultOptions(e)
	o.Steps = steps
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	return o
}

// linePower is the power of the periodic x at k periods per loop, by Goertzel's recurrence; a loop of whole periods has its energy on these lines alone.
func linePower(x []float64, k int) float64 {
	w := 2 * math.Pi * float64(k) / float64(len(x))
	c := 2 * math.Cos(w)
	var s1, s2 float64
	for _, v := range x {
		s1, s2 = v+c*s1-s2, s1
	}
	return s1*s1 + s2*s2 - c*s1*s2
}

// TestPitchMatchesFiringFrequency holds every loop's pitch, the strongest line of its spectrum near the firing frequency, and its bookkeeping to rpm/60 * cylinders/2 for a four-stroke engine.
func TestPitchMatchesFiringFrequency(t *testing.T) {
	for _, name := range PresetNames() {
		o := presetOptions(t, name, 4)
		o.OffLoad = true
		e := o.Engine
		for _, l := range Synthesize(o) {
			n := l.Frames()
			if l.Firings != l.Cycles*e.Cylinders {
				t.Errorf("%s %d: %d firings in %d cycles of %d cylinders", name, l.StepRPM, l.Firings, l.Cycles, e.Cylinders)
			}
			if got, want := l.FiringHz, e.FiringHz(l.RPM); math.Abs(got-want) > 1e-9*want {
				t.Errorf("%s %d: firing %v Hz, formula gives %v at %v rpm", name, l.StepRPM, got, want, l.RPM)
			}
			if d := math.Abs(l.RPM-float64(l.StepRPM)) / float64(l.StepRPM); d > 0.01 {
				t.Errorf("%s %d: built at %v rpm, %.2f%% off its step", name, l.StepRPM, l.RPM, 100*d)
			}
			if got := float64(n) * l.FiringHz / float64(o.Rate); math.Abs(got-float64(l.Firings)) > 1e-6 {
				t.Errorf("%s %d: the loop holds %v firings, not a whole %d", name, l.StepRPM, got, l.Firings)
			}
			// The strongest line between 0.75 and 1.33 times the firing frequency is the firing frequency itself, Firings periods in the loop.
			best, bestP := 0, -1.0
			for k := int(0.75 * float64(l.Firings)); k <= int(1.33*float64(l.Firings)); k++ {
				if p := linePower(l.Buf.Samples, k); p > bestP {
					best, bestP = k, p
				}
			}
			if best != l.Firings {
				t.Errorf("%s %s load %d rpm: strongest line %.2f Hz, want the firing frequency %.2f Hz", name, loadName(l.OnLoad), l.StepRPM, float64(best)*float64(o.Rate)/float64(n), l.FiringHz)
			}
		}
	}
}

func encode(t *testing.T, l Loop) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := audioconv.EncodeWAV(&b, l.Buf); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func percentile(v []float64, p float64) float64 {
	s := slices.Clone(v)
	slices.Sort(s)
	return s[min(len(s)-1, int(p*float64(len(s))))]
}

// TestSeamlessLoop decodes every written loop and holds its seam to its interior: the WAV loops its whole length, ends below zero and starts at or above it, and the step and curvature across the seam are no larger than most of those inside the loop.
func TestSeamlessLoop(t *testing.T) {
	for _, name := range PresetNames() {
		o := presetOptions(t, name, 3)
		o.OffLoad = true
		for _, l := range Synthesize(o) {
			buf, err := audioconv.DecodeWAV(bytes.NewReader(encode(t, l)))
			if err != nil {
				t.Fatal(err)
			}
			x, n := buf.Samples, buf.Frames()
			if buf.Loop == nil || buf.Loop.Start != 0 || buf.Loop.End != n {
				t.Errorf("%s %d: loop region %+v, want the whole %d frames", name, l.StepRPM, buf.Loop, n)
			}
			if !(x[n-1] <= 0 && x[0] >= 0) {
				t.Errorf("%s %d: seam %v -> %v is not a rising zero crossing", name, l.StepRPM, x[n-1], x[0])
			}
			d1 := make([]float64, n-1)
			for i := range d1 {
				d1[i] = math.Abs(x[i+1] - x[i])
			}
			d2 := make([]float64, n-2)
			for i := range d2 {
				d2[i] = math.Abs(x[i+2] - 2*x[i+1] + x[i])
			}
			if s, p := math.Abs(x[0]-x[n-1]), percentile(d1, 0.9); s > p {
				t.Errorf("%s %d: seam step %.5f above the interior's 90th percentile %.5f", name, l.StepRPM, s, p)
			}
			s2 := max(math.Abs(x[1]-2*x[0]+x[n-1]), math.Abs(x[0]-2*x[n-1]+x[n-2]))
			if p := percentile(d2, 0.99); s2 > p {
				t.Errorf("%s %d: seam curvature %.5f above the interior's 99th percentile %.5f", name, l.StepRPM, s2, p)
			}
		}
	}
}

// TestCircularFilterIsSteadyState holds circular to the output of the same filter run on and on over the repeated signal, which is what a looping player hears.
func TestCircularFilterIsSteadyState(t *testing.T) {
	const n = 4410
	x := make([]float64, n)
	for i := range x {
		x[i] = math.Sin(2*math.Pi*7*float64(i)/n) + 0.3*math.Sin(2*math.Pi*53*float64(i)/n)
	}
	for _, q := range []biquad{bandPass(44100, 95, 3), butterworth(44100, 300, false), butterworth(44100, 3500, true)} {
		got := circular(q, x)
		tiled := slices.Concat(x, x, x, x)
		var x1, x2, y1, y2 float64
		ref := make([]float64, len(tiled))
		for i, v := range tiled {
			o := q.b0*v + q.b1*x1 + q.b2*x2 - q.a1*y1 - q.a2*y2
			x2, x1, y2, y1 = x1, v, y1, o
			ref[i] = o
		}
		for i := range n {
			if d := math.Abs(got[i] - ref[3*n+i]); d > 1e-9 {
				t.Fatalf("sample %d: circular %v, steady state %v", i, got[i], ref[3*n+i])
			}
		}
	}
}

// TestDeterministic holds the same options and seed to the same bytes, and another seed to other bytes.
func TestDeterministic(t *testing.T) {
	o := presetOptions(t, "v8", 3)
	o.OffLoad = true
	a, b := Synthesize(o), Synthesize(o)
	o.Seed = 2
	c := Synthesize(o)
	for i := range a {
		if !bytes.Equal(encode(t, a[i]), encode(t, b[i])) {
			t.Errorf("loop %d differs between two runs", i)
		}
		if bytes.Equal(encode(t, a[i]), encode(t, c[i])) {
			t.Errorf("loop %d is the same with seed 2", i)
		}
	}
}

// TestSetNormalization holds the loudest sample of the set at PeakDBFS and keeps the loops' relative loudness, rising with RPM on load.
func TestSetNormalization(t *testing.T) {
	o := presetOptions(t, "inline4", 4)
	loops := Synthesize(o)
	peak := 0.0
	rms := make([]float64, len(loops))
	for i, l := range loops {
		peak = max(peak, l.Buf.Peak())
		for _, v := range l.Buf.Samples {
			rms[i] += v * v
		}
		rms[i] = math.Sqrt(rms[i] / float64(l.Frames()))
	}
	if d := 20*math.Log10(peak) - PeakDBFS; math.Abs(d) > 1e-9 {
		t.Errorf("set peak %.4f dBFS, want %v", 20*math.Log10(peak), PeakDBFS)
	}
	if rms[len(rms)-1] <= rms[0] {
		t.Errorf("redline RMS %.4f not above idle %.4f", rms[len(rms)-1], rms[0])
	}
}

func TestStepRPMs(t *testing.T) {
	o := presetOptions(t, "inline4", 3)
	o.Engine.IdleRPM, o.Engine.MaxRPM = 1000, 4000
	if got := o.StepRPMs(); !slices.Equal(got, []int{1000, 2000, 4000}) {
		t.Errorf("steps %v, want 1000 2000 4000", got)
	}
	o.Steps = 1
	if got := o.StepRPMs(); !slices.Equal(got, []int{1000}) {
		t.Errorf("one step %v, want idle", got)
	}
}

func TestManifestRoundTrip(t *testing.T) {
	o := presetOptions(t, "motorbike", 4)
	o.OffLoad = true
	loops := Synthesize(o)
	m := BuildManifest(o, "bike", loops)
	if len(m.Loops) != 8 || len(m.Crossfades) != 6 {
		t.Fatalf("%d loops and %d crossfades, want 8 and 6", len(m.Loops), len(m.Crossfades))
	}
	data, err := m.Encode()
	if err != nil {
		t.Fatal(err)
	}
	back, err := DecodeManifest(data)
	if err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if !reflect.DeepEqual(back, m) {
		t.Errorf("round trip changed the manifest:\n%s", data)
	}
	if m.Loops[0].File != "bike-on-01200.wav" || m.Loops[4].File != "bike-off-01200.wav" {
		t.Errorf("files %s, %s", m.Loops[0].File, m.Loops[4].File)
	}
	fade := 0
	for i := 0; i+1 < len(m.Loops); i++ {
		a, b := m.Loops[i], m.Loops[i+1]
		if a.Load != b.Load {
			continue
		}
		f := m.Crossfades[fade]
		fade++
		if f.From != a.File || f.To != b.File || f.Load != a.Load {
			t.Errorf("crossfade %+v between %s and %s", f, a.File, b.File)
		}
		if !(a.RPM < f.StartRPM && f.StartRPM < f.EndRPM && f.EndRPM < b.RPM) {
			t.Errorf("crossfade %v..%v not between %v and %v", f.StartRPM, f.EndRPM, a.RPM, b.RPM)
		}
		if a.MaxRPM != f.EndRPM || b.MinRPM != f.StartRPM {
			t.Errorf("%s plays to %v and %s from %v, the crossfade spans %v..%v", a.File, a.MaxRPM, b.File, b.MinRPM, f.StartRPM, f.EndRPM)
		}
		// The fade is centred on the geometric mean of the two loops' rpm.
		if g := math.Sqrt(a.RPM * b.RPM); math.Abs(math.Sqrt(f.StartRPM*f.EndRPM)-g) > 0.2 {
			t.Errorf("crossfade %v..%v not centred on %v", f.StartRPM, f.EndRPM, g)
		}
	}
	for _, l := range m.Loops {
		if math.Abs(l.Seconds*float64(m.SampleRate)-float64(l.Frames)) > 0.05 {
			t.Errorf("%s: %v s is not %d frames", l.File, l.Seconds, l.Frames)
		}
	}
	if m.Loops[0].MinRPM != o.Engine.IdleRPM || m.Loops[3].MaxRPM != o.Engine.MaxRPM {
		t.Errorf("set spans %v..%v, want idle to max", m.Loops[0].MinRPM, m.Loops[3].MaxRPM)
	}

	for _, tc := range []struct{ name, from, to, want string }{
		{"unknown key", "curve: equal-power\n", "curve: equal-power\nextra: 1\n", "extra"},
		{"version", "version: 1\n", "version: 2\n", "version 2"},
	} {
		bad := strings.Replace(string(data), tc.from, tc.to, 1)
		if _, err := DecodeManifest([]byte(bad)); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error naming %q", tc.name, err, tc.want)
		}
	}
}

func TestValidate(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*Options)
		want string
	}{
		{"steps", func(o *Options) { o.Steps = 0 }, "steps"},
		{"too many steps", func(o *Options) { o.Steps = MaxSteps + 1 }, "steps"},
		{"cylinders", func(o *Options) { o.Engine = o.Engine.WithCylinders(17) }, "cylinders"},
		{"idle", func(o *Options) { o.Engine.IdleRPM = 50 }, "idle-rpm"},
		{"max", func(o *Options) { o.Engine.MaxRPM = math.NaN() }, "max-rpm"},
		{"order", func(o *Options) { o.Engine.IdleRPM, o.Engine.MaxRPM = 5000, 4000 }, "above idle-rpm"},
		{"no load", func(o *Options) { o.OnLoad = false }, "load"},
		{"loop", func(o *Options) { o.LoopMs = 100 }, "loop-ms"},
		{"rate", func(o *Options) { o.Rate = 4000 }, "rate"},
		{"crossfade", func(o *Options) { o.Crossfade = 0 }, "crossfade"},
		{"crowded steps", func(o *Options) { o.Engine.IdleRPM, o.Engine.MaxRPM, o.Steps = 1000, 1010, 40 }, "same rpm"},
		{"firing above rate", func(o *Options) { o.Engine, o.Engine.MaxRPM, o.Rate = o.Engine.WithCylinders(16), 30000, 8000 }, "sample rate"},
	} {
		o := presetOptions(t, "inline4", 8)
		tc.edit(&o)
		if err := o.Validate(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v, want an error naming %q", tc.name, err, tc.want)
		}
	}
}

func TestWithCylinders(t *testing.T) {
	e, _ := LookupPreset("motorbike")
	if got := e.WithCylinders(2); got.FiringAngles == nil {
		t.Error("the preset's own count dropped its firing angles")
	}
	got := e.WithCylinders(3)
	if got.Cylinders != 3 || got.FiringAngles != nil || got.CylinderGain != nil {
		t.Errorf("3 cylinders: %+v", got)
	}
	if hz := got.FiringHz(1200); math.Abs(hz-30) > 1e-12 {
		t.Errorf("3 cylinders at 1200 rpm fire at %v Hz, want 30", hz)
	}
	if p, _ := LookupPreset("motorbike"); p.FiringAngles == nil {
		t.Error("WithCylinders changed the preset table")
	}
}
