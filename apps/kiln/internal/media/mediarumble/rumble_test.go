package mediarumble

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"math"
	"os/exec"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo-game/pkg/input"
	"github.com/nsgo-dev/nsgo-game/pkg/tooling/audioconv"
)

const testRate = 48000

func clip(ms int, f func(t float64) float64) *audioconv.Buffer {
	n := ms * testRate / 1000
	b := &audioconv.Buffer{SampleRate: testRate, Channels: 1, Samples: make([]float64, n)}
	for i := range n {
		b.Samples[i] = f(float64(i) / testRate)
	}
	return b
}

// sine is a tone of hz at amplitude amp with 20 ms fades, so its start is no transient.
func sine(ms int, hz, amp float64) *audioconv.Buffer {
	d := float64(ms) / 1000
	return clip(ms, func(t float64) float64 {
		fade := min(1, t/0.02, (d-t)/0.02)
		return amp * fade * math.Sin(2*math.Pi*hz*t)
	})
}

// boom is an explosion-like sound: a noise crack over a decaying low thump, starting at 100 ms.
func boom() *audioconv.Buffer {
	state := uint32(7)
	return clip(900, func(t float64) float64 {
		state = state*1664525 + 1013904223
		x := t - 0.1
		if x < 0 {
			return 0
		}
		noise := float64(state)/float64(math.MaxUint32)*2 - 1
		return 0.6*math.Exp(-6*x)*math.Sin(2*math.Pi*55*x) + 0.4*math.Exp(-25*x)*noise
	})
}

func analyze(t *testing.T, b *audioconv.Buffer, o Options) Analysis {
	t.Helper()
	if err := o.Validate(); err != nil {
		t.Fatal(err)
	}
	a, err := Analyze(b, o)
	if err != nil {
		t.Fatal(err)
	}
	for i, s := range a.Steps {
		if s.Ms <= 0 || s.Low < 0 || s.Low > 1 || s.High < 0 || s.High > 1 {
			t.Fatalf("step %d out of range: %+v", i, s)
		}
		if i > 0 && s.Low == a.Steps[i-1].Low && s.High == a.Steps[i-1].High {
			t.Fatalf("steps %d and %d are equal and unmerged: %+v", i-1, i, s)
		}
	}
	return a
}

func totalMs(steps []Step) int {
	n := 0
	for _, s := range steps {
		n += s.Ms
	}
	return n
}

func TestImpulseIsATransientAndAShortPulse(t *testing.T) {
	b := clip(1000, func(float64) float64 { return 0 })
	b.Samples[300*testRate/1000] = 0.9
	a := analyze(t, b, DefaultOptions())
	if len(a.Transients) != 1 || a.Transients[0].Ms < 290 || a.Transients[0].Ms > 305 || a.Transients[0].Strength < 0.9 {
		t.Fatalf("transients = %+v, want one at about 300 ms at full strength", a.Transients)
	}
	on := 0
	for _, s := range a.Steps {
		if s.Low > 0 || s.High > 0 {
			on += s.Ms
		}
	}
	if on == 0 || on > 3*DefaultStepMs {
		t.Fatalf("pulse lasts %d ms, want a short pulse of 1 to 3 steps: %+v", on, a.Steps)
	}
	if totalMs(a.Steps) != 1000 {
		t.Fatalf("steps sum to %d ms, want 1000", totalMs(a.Steps))
	}
}

func peaks(a Analysis) (low, high float64) {
	for _, s := range a.Steps {
		low, high = max(low, s.Low), max(high, s.High)
	}
	return
}

func TestBandsDriveTheirMotors(t *testing.T) {
	lowA := analyze(t, sine(400, 50, 0.5), DefaultOptions())
	if l, h := peaks(lowA); l < 0.9 || h > 0.3 {
		t.Errorf("50 Hz sine: low %.2f high %.2f, want the low motor far above the high", l, h)
	}
	highA := analyze(t, sine(400, 2000, 0.5), DefaultOptions())
	if l, h := peaks(highA); h < 0.9 || l > 0.3 {
		t.Errorf("2 kHz sine: low %.2f high %.2f, want the high motor far above the low", l, h)
	}
	for _, s := range highA.StepSharpness {
		if s != 0 && s < 0.8 {
			t.Errorf("2 kHz sine sharpness %.2f, want near 1", s)
		}
	}
}

func TestSilenceHasNoSteps(t *testing.T) {
	a := analyze(t, clip(500, func(float64) float64 { return 0 }), DefaultOptions())
	if len(a.Steps) != 0 || len(a.Transients) != 0 {
		t.Fatalf("silence: steps %+v transients %+v", a.Steps, a.Transients)
	}
	data, err := NSGoYAML(a)
	if err != nil {
		t.Fatal(err)
	}
	// A pattern holds at least one step, so silence is one pause as long as the clip.
	steps, err := input.ParseRumblePattern(data)
	if err != nil || len(steps) != 1 || steps[0] != (input.RumbleStep{Duration: 500 * time.Millisecond}) {
		t.Fatalf("silent pattern %v:\n%s", err, data)
	}
}

func TestStepsCoverTheClipUpToMaxMs(t *testing.T) {
	o := DefaultOptions()
	a := analyze(t, sine(1234, 80, 0.4), o)
	if got := totalMs(a.Steps); got != 1234 || a.Truncated {
		t.Fatalf("steps sum to %d ms (truncated %v), want 1234", got, a.Truncated)
	}
	o.MaxMs = 600
	a = analyze(t, sine(1234, 80, 0.4), o)
	if got := totalMs(a.Steps); got != 600 || !a.Truncated || a.SourceMs != 1234 {
		t.Fatalf("with max 600: steps sum to %d ms, truncated %v, source %d", got, a.Truncated, a.SourceMs)
	}
	o = DefaultOptions()
	o.StepMs = 33
	a = analyze(t, sine(1000, 80, 0.4), o)
	if got := totalMs(a.Steps); got != 1000 {
		t.Fatalf("33 ms steps sum to %d ms, want 1000", got)
	}
}

func TestShapingOptions(t *testing.T) {
	o := DefaultOptions()
	base := analyze(t, boom(), o)
	o.Gain = 0.5
	half := analyze(t, boom(), o)
	if l, _ := peaks(half); l > 0.5 {
		t.Errorf("gain 0.5 peaks at %.2f", l)
	}
	o = DefaultOptions()
	o.Threshold = 0.5
	strict := analyze(t, boom(), o)
	for _, s := range strict.Steps {
		if (s.Low > 0 && s.Low < 0.5) || (s.High > 0 && s.High < 0.5) {
			t.Errorf("threshold 0.5 kept %+v", s)
		}
	}
	o = DefaultOptions()
	o.Gamma = 0.5
	lifted := analyze(t, boom(), o)
	on := func(a Analysis) int {
		n := 0
		for _, s := range a.Steps {
			if s.Low > 0 || s.High > 0 {
				n += s.Ms
			}
		}
		return n
	}
	if on(lifted) <= on(base) {
		t.Errorf("gamma 0.5 rumbles %d ms, not longer than gamma 1's %d ms", on(lifted), on(base))
	}
}

func TestAHAPSchema(t *testing.T) {
	a := analyze(t, boom(), DefaultOptions())
	if len(a.Transients) == 0 {
		t.Fatal("boom has no transient")
	}
	data, err := AHAP(a, "boom")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(data, []byte(`"Version": 1.0,`)) {
		t.Fatalf("no Version 1.0:\n%s", data[:min(len(data), 200)])
	}
	var doc struct {
		Version float64
		Pattern []map[string]json.RawMessage
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Version != 1 || len(doc.Pattern) == 0 {
		t.Fatalf("version %v, %d entries", doc.Version, len(doc.Pattern))
	}
	type param struct {
		ParameterID    string
		ParameterValue *float64
	}
	last, kinds := -1.0, map[string]int{}
	for i, e := range doc.Pattern {
		if len(e) != 1 {
			t.Fatalf("entry %d has keys %v, want exactly one of Event and ParameterCurve", i, e)
		}
		var at float64
		switch {
		case e["Event"] != nil:
			var ev struct {
				Time            *float64
				EventType       string
				EventDuration   *float64
				EventParameters []param
			}
			strict(t, e["Event"], &ev)
			if ev.Time == nil {
				t.Fatalf("event %d has no Time", i)
			}
			at = *ev.Time
			kinds[ev.EventType]++
			ids := map[string]bool{}
			for _, p := range ev.EventParameters {
				if p.ParameterValue == nil || *p.ParameterValue < 0 || *p.ParameterValue > 1 {
					t.Fatalf("event %d parameter %+v", i, p)
				}
				ids[p.ParameterID] = true
			}
			if !ids["HapticIntensity"] || !ids["HapticSharpness"] || len(ids) != 2 {
				t.Fatalf("event %d parameters %v", i, ids)
			}
			switch ev.EventType {
			case "HapticTransient":
				if ev.EventDuration != nil {
					t.Fatalf("transient %d has a duration", i)
				}
			case "HapticContinuous":
				if ev.EventDuration == nil || *ev.EventDuration <= 0 {
					t.Fatalf("continuous event %d has no duration", i)
				}
			default:
				t.Fatalf("event %d type %q", i, ev.EventType)
			}
		case e["ParameterCurve"] != nil:
			var c struct {
				ParameterID                 string
				Time                        *float64
				ParameterCurveControlPoints []struct {
					Time           *float64
					ParameterValue *float64
				}
			}
			strict(t, e["ParameterCurve"], &c)
			if c.ParameterID != "HapticIntensityControl" && c.ParameterID != "HapticSharpnessControl" {
				t.Fatalf("curve %d id %q", i, c.ParameterID)
			}
			kinds[c.ParameterID]++
			if c.Time == nil || len(c.ParameterCurveControlPoints) < 2 || len(c.ParameterCurveControlPoints) > maxCurvePoints {
				t.Fatalf("curve %d: time %v, %d points", i, c.Time, len(c.ParameterCurveControlPoints))
			}
			at = *c.Time
			prev := -1.0
			for j, p := range c.ParameterCurveControlPoints {
				if p.Time == nil || p.ParameterValue == nil || *p.Time <= prev || *p.ParameterValue < 0 || *p.ParameterValue > 1 {
					t.Fatalf("curve %d point %d: %+v after %v", i, j, p, prev)
				}
				if j == 0 && *p.Time != 0 {
					t.Fatalf("curve %d starts at %v, want 0 relative to its Time", i, *p.Time)
				}
				prev = *p.Time
			}
		default:
			t.Fatalf("entry %d keys %v", i, e)
		}
		if at < last {
			t.Fatalf("entry %d at %v after %v", i, at, last)
		}
		last = at
	}
	if kinds["HapticTransient"] != len(a.Transients) || kinds["HapticContinuous"] == 0 || kinds["HapticIntensityControl"] == 0 || kinds["HapticSharpnessControl"] == 0 {
		t.Fatalf("entries by kind %v", kinds)
	}
}

// strict decodes raw into v, failing on keys v does not declare.
func strict(t *testing.T, raw json.RawMessage, v any) {
	t.Helper()
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		t.Fatalf("%v in %s", err, raw)
	}
}

func TestAHAPSplitsLongCurves(t *testing.T) {
	o := DefaultOptions()
	o.StepMs = 10
	a := analyze(t, clip(1500, func(t float64) float64 { return (0.2 + 0.6*math.Abs(math.Sin(3*t))) * math.Sin(2*math.Pi*90*t) }), o)
	data, err := AHAP(a, "")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Pattern []map[string]json.RawMessage }
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	curves := 0
	for _, e := range doc.Pattern {
		if e["ParameterCurve"] != nil {
			curves++
		}
	}
	if curves < 4 {
		t.Fatalf("%d curves for a 1.5 s envelope at 10 ms steps, want it split into several", curves)
	}
}

func TestHapticSchema(t *testing.T) {
	a := analyze(t, boom(), DefaultOptions())
	data, err := Haptic(a, "boom.wav")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Version  struct{ Major, Minor, Patch int }
		Metadata struct {
			Editor, Author, Source, Project, Description string
			Tags                                         []string
		}
		Signals struct {
			Continuous struct {
				Envelopes struct {
					Amplitude []struct {
						Time, Amplitude float64
						Emphasis        *struct{ Amplitude, Frequency float64 }
					}
					Frequency []struct{ Time, Frequency float64 }
				}
			}
		}
	}
	strict(t, data, &doc)
	if doc.Version.Major != 1 || doc.Version.Minor != 0 || doc.Metadata.Source != "boom.wav" {
		t.Fatalf("header %+v %+v", doc.Version, doc.Metadata)
	}
	env := doc.Signals.Continuous.Envelopes
	if len(env.Amplitude) < 3 || len(env.Frequency) < 2 {
		t.Fatalf("%d amplitude and %d frequency breakpoints", len(env.Amplitude), len(env.Frequency))
	}
	last, emph := 0.0, 0
	for i, p := range env.Amplitude {
		if p.Time < last || p.Amplitude < 0 || p.Amplitude > 1 {
			t.Fatalf("amplitude %d: %+v after %v", i, p, last)
		}
		if e := p.Emphasis; e != nil {
			emph++
			if e.Amplitude < p.Amplitude || e.Amplitude > 1 || e.Frequency < 0 || e.Frequency > 1 {
				t.Fatalf("emphasis %d: %+v on %v", i, e, p.Amplitude)
			}
		}
		last = p.Time
	}
	if emph != len(a.Transients) {
		t.Fatalf("%d emphasis points for %d transients", emph, len(a.Transients))
	}
	last = 0
	for i, p := range env.Frequency {
		if p.Time < last || p.Frequency < 0 || p.Frequency > 1 {
			t.Fatalf("frequency %d: %+v after %v", i, p, last)
		}
		last = p.Time
	}

	silent, err := Haptic(analyze(t, clip(200, func(float64) float64 { return 0 }), DefaultOptions()), "")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(silent, []byte(`"amplitude": [`)) || bytes.Contains(silent, []byte(`"frequency"`)) {
		t.Fatalf("silent .haptic:\n%s", silent)
	}
}

// TestPatternYAMLLoads checks that NSGo Game's ParseRumblePattern reads the pattern back as the analysed steps.
func TestPatternYAMLLoads(t *testing.T) {
	a := analyze(t, boom(), DefaultOptions())
	data, err := NSGoYAML(a)
	if err != nil {
		t.Fatal(err)
	}
	steps, err := input.ParseRumblePattern(data)
	if err != nil || len(steps) != len(a.Steps) {
		t.Fatalf("%v: %d steps for %d:\n%s", err, len(steps), len(a.Steps), data)
	}
	var ms int
	for i, s := range steps {
		w := a.Steps[i]
		if s.LowFreq != float32(w.Low) || s.HighFreq != float32(w.High) || s.Duration != time.Duration(w.Ms)*time.Millisecond {
			t.Errorf("step %d = %+v, want %+v", i, s, w)
		}
		ms += w.Ms
	}
	if ms != 900 {
		t.Errorf("steps last %d ms", ms)
	}
}

// fakeInput builds a types.Package standing in for NSGo Game's pkg/input with a RumbleStep struct whose fields are read from the real type, so the check follows the real struct.
func fakeInput(t *testing.T, timePkg *types.Package) *types.Package {
	t.Helper()
	pkg := types.NewPackage("github.com/nsgo-dev/nsgo-game/pkg/input", "input")
	rt := reflect.TypeFor[input.RumbleStep]()
	var fields []*types.Var
	for i := range rt.NumField() {
		f := rt.Field(i)
		var typ types.Type
		switch {
		case f.Type == reflect.TypeFor[float32]():
			typ = types.Typ[types.Float32]
		case f.Type.String() == "time.Duration":
			typ = timePkg.Scope().Lookup("Duration").Type()
		default:
			t.Fatalf("input.RumbleStep.%s has type %s, which the check does not model", f.Name, f.Type)
		}
		fields = append(fields, types.NewField(token.NoPos, pkg, f.Name, typ, false))
	}
	name := types.NewTypeName(token.NoPos, pkg, "RumbleStep", nil)
	types.NewNamed(name, types.NewStruct(fields, nil), nil)
	pkg.Scope().Insert(name)
	pkg.MarkComplete()
	return pkg
}

type importerFunc func(string) (*types.Package, error)

func (f importerFunc) Import(path string) (*types.Package, error) { return f(path) }

func TestGoSourceTypeChecks(t *testing.T) {
	boomA := analyze(t, boom(), DefaultOptions())
	silent := analyze(t, clip(100, func(float64) float64 { return 0 }), DefaultOptions())
	for _, clips := range [][]GoClip{
		{{Name: "boom", Source: "sfx/boom.wav", Steps: boomA.Steps}, {Name: "boom", Source: "other/boom.wav", Steps: boomA.Steps}, {Name: "2-hit", Source: "x", Steps: []Step{{Low: 1, High: 0.5, Ms: 1}}}},
		{{Name: "quiet", Source: "quiet.wav", Steps: silent.Steps}},
	} {
		src, err := GoSource("rumble", clips)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "rumble.go", src, parser.ParseComments)
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		if build.Default.GOROOT == "" {
			// A test binary built with -trimpath has no GOROOT of its own, so ask the go command for the source importer.
			out, err := exec.Command("go", "env", "GOROOT").Output()
			if err != nil {
				t.Skipf("no GOROOT for the source importer: %v", err)
			}
			build.Default.GOROOT = strings.TrimSpace(string(out))
		}
		std := importer.ForCompiler(fset, "source", nil)
		timePkg, err := std.Import("time")
		if err != nil {
			t.Fatal(err)
		}
		in := fakeInput(t, timePkg)
		conf := types.Config{Importer: importerFunc(func(path string) (*types.Package, error) {
			switch path {
			case "time":
				return timePkg, nil
			case in.Path():
				return in, nil
			}
			return std.Import(path)
		})}
		pkg, err := conf.Check("rumble", fset, []*ast.File{f}, nil)
		if err != nil {
			t.Fatalf("%v\n%s", err, src)
		}
		if len(clips) == 3 {
			for _, want := range []string{"BoomRumble", "Boom2Rumble", "Clip2HitRumble"} {
				if pkg.Scope().Lookup(want) == nil {
					t.Errorf("no %s in\n%s", want, src)
				}
			}
			if !bytes.Contains(src, []byte("{LowFreq: 1, HighFreq: 0.5, Duration: time.Millisecond},")) {
				t.Errorf("literal not as expected:\n%s", src)
			}
		}
	}
	if _, err := GoSource("not a name", nil); err == nil {
		t.Error("a bad package name was accepted")
	}
}

func TestDeterministic(t *testing.T) {
	render := func() []byte {
		a := analyze(t, boom(), DefaultOptions())
		var out bytes.Buffer
		for _, f := range []func() ([]byte, error){
			func() ([]byte, error) { return NSGoYAML(a) },
			func() ([]byte, error) { return AHAP(a, "boom") },
			func() ([]byte, error) { return Haptic(a, "boom") },
			func() ([]byte, error) { return GoSource("rumble", []GoClip{{Name: "boom", Steps: a.Steps}}) },
		} {
			b, err := f()
			if err != nil {
				t.Fatal(err)
			}
			out.Write(b)
		}
		out.Write(Preview(a, "BOOM").Pix)
		return out.Bytes()
	}
	first := render()
	for i := range 3 {
		if !bytes.Equal(first, render()) {
			t.Fatalf("run %d differs", i+2)
		}
	}
}

func TestOptionsValidate(t *testing.T) {
	if err := DefaultOptions().Validate(); err != nil {
		t.Fatal(err)
	}
	for i, o := range []Options{
		{StepMs: 0, Gain: 1, Gamma: 1, CrossoverHz: 150},
		{StepMs: 50, MaxMs: -1, Gain: 1, Gamma: 1, CrossoverHz: 150},
		{StepMs: 50, Gain: 0, Gamma: 1, CrossoverHz: 150},
		{StepMs: 50, Gain: 1, Gamma: 0, CrossoverHz: 150},
		{StepMs: 50, Gain: 1, Gamma: 1, Threshold: 1, CrossoverHz: 150},
		{StepMs: 50, Gain: 1, Gamma: 1, CrossoverHz: 5},
	} {
		if o.Validate() == nil {
			t.Errorf("options %d (%+v) accepted", i, o)
		}
	}
	if _, err := Analyze(&audioconv.Buffer{SampleRate: 4000, Channels: 1, Samples: make([]float64, 80)}, Options{StepMs: 50, Gain: 1, Gamma: 1, CrossoverHz: 1900}); err == nil {
		t.Error("a crossover near Nyquist was accepted")
	}
}

func TestPreviewSize(t *testing.T) {
	img := Preview(analyze(t, boom(), DefaultOptions()), "BOOM")
	if b := img.Bounds(); b.Dx() != previewW || b.Dy() < 400 {
		t.Fatalf("preview is %v", b)
	}
}
