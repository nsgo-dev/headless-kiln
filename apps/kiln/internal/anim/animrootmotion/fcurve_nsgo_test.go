package animrootmotion

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func nsgoCurveRun(t *testing.T, rule string, o NSGoCurveOptions) (*resource.Curve, NSGoCurveReport) {
	t.Helper()
	c, err := ParseCurveKey(rule)
	if err != nil {
		t.Fatalf("ParseCurveKey(%q): %v", rule, err)
	}
	curve, rep, err := NSGoCurve(c, o)
	if err != nil {
		t.Fatalf("NSGoCurve(%q): %v", rule, err)
	}
	t.Logf("%s: keys=%d extrapolate=%s exact=%v maxError=%.3g range=%g baked=%v", rule, rep.Keys, rep.Extrapolate, rep.Exact, rep.MaxError, rep.ValueRange, rep.Baked)
	return curve, rep
}

// TestNSGoCurveMapsKeys writes linear, bezier (auto-clamped), shared easing and constant segments key for key, and NSGo Game's Curve.Eval matches kiln's evaluation at every sample.
func TestNSGoCurveMapsKeys(t *testing.T) {
	curve, rep := nsgoCurveRun(t, "jump = 0:0@bezier; 0.25:1@bezier; 0.5:0.4@sine-in-out; 1:2@cubic-out; 1.5:1@constant; 2:0; 2.5:1", NSGoCurveOptions{})
	want := []resource.Interp{resource.InterpBezier, resource.InterpBezier, resource.InterpSineInOut, resource.InterpCubicOut, resource.InterpStep, "", ""}
	if len(curve.Keys) != len(want) {
		t.Fatalf("keys %+v", curve.Keys)
	}
	for i, k := range curve.Keys {
		if k.Interp != want[i] {
			t.Errorf("key %d interp %q, want %q", i, k.Interp, want[i])
		}
	}
	if !rep.Exact || len(rep.Baked) != 0 || rep.Extrapolate != "constant" || rep.MaxError > 1e-6 || rep.SampleStart >= 0 || rep.SampleEnd <= 2.5 {
		t.Errorf("report %+v", rep)
	}
	// The auto-clamped tangent at the peak is flat, so its handles are too.
	if k := curve.Keys[1]; k.In == nil || k.Out == nil || k.In[1] != 0 || k.Out[1] != 0 || k.Out[0] != float32(0.25/3) {
		t.Errorf("peak handles in=%v out=%v", k.In, k.Out)
	}
}

// TestNSGoCurveBakesMissingEases bakes an elastic-in-out segment, whose NSGo Game easing has another formula, into Bezier keys along kiln's slopes, within a thousandth of its wobbles at 30 fps, and keeps the shared easings, such as quart, beside it.
func TestNSGoCurveBakesMissingEases(t *testing.T) {
	curve, rep := nsgoCurveRun(t, "fade = 0:0@elastic-in-out; 1:1@quart-in; 2:0", NSGoCurveOptions{})
	if rep.Exact || len(rep.Baked) != 1 || !strings.Contains(rep.Baked[0], "elastic-in-out") || len(curve.Keys) != 31+1 || rep.MaxError > 1e-3 {
		t.Errorf("report %+v, %d keys", rep, len(curve.Keys))
	}
	if k := curve.Keys[30]; k.Time != 1 || k.Interp != resource.InterpQuartIn || k.Out != nil {
		t.Errorf("key at 1s %+v", k)
	}
}

// TestNSGoCurveCyclesExtrapolate writes a cycles modifier as NSGo Game's extrapolation, matching kiln a whole span past either end: the same mode on both sides as extrapolate, different ones per side, a side without cycles as constant, and a repeat count as cyclesBefore and cyclesAfter, past which both hold. A side without cycles above other modifiers, which NSGo Game cannot express, is baked.
func TestNSGoCurveCyclesExtrapolate(t *testing.T) {
	for mod, want := range map[string]resource.Extrapolate{"cycles": resource.ExtrapolateCycle, "cycles:mode=offset": resource.ExtrapolateCycleOffset, "cycles:mode=mirror": resource.ExtrapolatePingPong} {
		curve, rep := nsgoCurveRun(t, "bob = 0:0; 0.5:1@bezier; 1:0.5@sine-out; 1.5:0.25 | "+mod, NSGoCurveOptions{})
		if curve.Extrapolate != want || !rep.Exact || rep.MaxError > 1e-5 || rep.SampleStart != -1.5 || rep.SampleEnd != 3 {
			t.Errorf("%s: extrapolate %q, report %+v", mod, curve.Extrapolate, rep)
		}
	}
	curve, rep := nsgoCurveRun(t, "bob = 0:0; 0.5:1@bezier; 1.5:0.25 | cycles:mode=offset,count=2", NSGoCurveOptions{End: 5})
	if curve.Extrapolate != resource.ExtrapolateCycleOffset || curve.CyclesBefore != 2 || curve.CyclesAfter != 2 || !rep.Exact || rep.MaxError > 1e-5 || rep.SampleStart != -4.5 || rep.SampleEnd != 6 {
		t.Errorf("counted cycles: %+v, report %+v", curve, rep)
	}
	curve, rep = nsgoCurveRun(t, "bob = 0:0; 0.5:1@bezier; 1.5:0.25 | cycles:before=mirror,after=offset", NSGoCurveOptions{})
	if curve.Extrapolate != "" || curve.ExtrapolateBefore != resource.ExtrapolatePingPong || curve.ExtrapolateAfter != resource.ExtrapolateCycleOffset || rep.Extrapolate != "pingPong/cycleOffset" || !rep.Exact || rep.MaxError > 1e-5 {
		t.Errorf("per-side cycles: %+v, report %+v", curve, rep)
	}
	curve, rep = nsgoCurveRun(t, "bob = 0:0; 0.5:1@bezier; 1.5:0.25 | cycles:before=none,after=repeat,count=3", NSGoCurveOptions{})
	if curve.ExtrapolateBefore != resource.ExtrapolateConstant || curve.ExtrapolateAfter != resource.ExtrapolateCycle || curve.CyclesBefore != 0 || curve.CyclesAfter != 3 || !rep.Exact || rep.MaxError > 1e-5 {
		t.Errorf("one-sided cycles: %+v, report %+v", curve, rep)
	}
	curve, rep = nsgoCurveRun(t, "bob = 0:0; 1:1 | stepped:step=3 | cycles:before=none,after=repeat", NSGoCurveOptions{End: 3})
	if curve.Extrapolate != "" || curve.ExtrapolateAfter != "" || rep.Exact {
		t.Errorf("one-sided cycles over a modified curve: %+v, report %+v", curve, rep)
	}
}

// TestNSGoCurveBakesModifiers bakes noise, generator and stepped stacks, the stepped one into step keys that hold kiln's blocks exactly, and the bake is the same every run.
func TestNSGoCurveBakesModifiers(t *testing.T) {
	_, rep := nsgoCurveRun(t, "shake = 0:0; 1:1 | noise:strength=0.5,scale=6", NSGoCurveOptions{Seed: 3})
	if rep.Exact || rep.Keys != 31 || rep.MaxError > 2e-3 {
		t.Errorf("noise report %+v", rep)
	}
	curve, rep := nsgoCurveRun(t, "tick = 0:0; 1:1@sine-in | stepped:step=3", NSGoCurveOptions{})
	if rep.Exact || rep.MaxError > 1e-6 || curve.Keys[0].Interp != resource.InterpStep {
		t.Errorf("stepped report %+v", rep)
	}
	_, rep = nsgoCurveRun(t, "ramp = 0:0; 1:1", NSGoCurveOptions{Modifiers: []FCurveModifier{{Kind: FCurveGenerator, Coefficients: []float64{0, 0, 0.01}, Additive: true}}})
	if rep.Exact || rep.MaxError > 1e-5 {
		t.Errorf("generator report %+v", rep)
	}

	dir := t.TempDir()
	var files [2][]byte
	for i := range files {
		c, err := ParseCurveKey("shake = 0:0; 1:1@quint-out | noise:strength=0.5,scale=6")
		if err != nil {
			t.Fatal(err)
		}
		reps, err := WriteNSGoCurves(filepath.Join(dir, string(rune('a'+i))), []MatAnimCurve{c}, NSGoCurveOptions{Seed: 3})
		if err != nil {
			t.Fatal(err)
		}
		if files[i], err = os.ReadFile(reps[0].File); err != nil {
			t.Fatal(err)
		}
	}
	// A repeat jumps back at each restart, which the bake holds to a straight line across the frame it falls in.
	if _, rep := nsgoCurveRun(t, "saw = 0:0; 1:1 | cycles:count=2", NSGoCurveOptions{End: 3}); rep.MaxError > 1.01 {
		t.Errorf("counted repeat report %+v", rep)
	}
	if !bytes.Equal(files[0], files[1]) {
		t.Error("the curve file differs between runs")
	}
}

// TestNSGoCurveRoundTrip encodes the curve, parses it back with NSGo Game and evaluates it the same, and re-encodes it to the same bytes.
func TestNSGoCurveRoundTrip(t *testing.T) {
	c, err := ParseCurveKey("jump = 0:0@bezier; 0.25:1@back-out; 0.5:0.4@circ-in; 1:2 | cycles:mode=mirror")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	reps, err := WriteNSGoCurves(dir, []MatAnimCurve{c}, NSGoCurveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if reps[0].File != filepath.Join(dir, "jump.curve.yaml") {
		t.Errorf("file %s", reps[0].File)
	}
	data, err := os.ReadFile(reps[0].File)
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := resource.ParseAs[*resource.Curve](data)
	if err != nil {
		t.Fatalf("parse:\n%s\n%v", data, err)
	}
	again, err := resource.Encode(parsed)
	if err != nil || !bytes.Equal(again, data) {
		t.Errorf("re-encode differs (%v):\n%s\n---\n%s", err, data, again)
	}
	curve, _, err := NSGoCurve(c, NSGoCurveOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for i := range 400 {
		tm := float32(i)/100 - 1
		if a, b := curve.Eval(tm), parsed.Eval(tm); a != b {
			t.Fatalf("Eval(%v): written %v, parsed %v", tm, a, b)
		}
	}
}

// TestParseCurveKey rejects names that are not file names, vector values and keys out of order.
func TestParseCurveKey(t *testing.T) {
	for _, rule := range []string{"../up = 0:0; 1:1", "material:Rune.emissiveStrength = 0:1", "v = 0:0,1; 1:1,0", "v = 1:0; 0:1", "v = 0:0@wobble", "v = 0:0 | spin", "v ="} {
		if _, err := ParseCurveKey(rule); err == nil {
			t.Errorf("ParseCurveKey(%q) accepted it", rule)
		}
	}
	c, err := ParseCurveKey("hp.bar-1 = -1:0; 2:5@expo-in | cycles")
	if err != nil || c.Target != "hp.bar-1" || len(c.Keys) != 2 || c.Keys[1].Ease != "expo-in" || len(c.Modifiers) != 1 {
		t.Errorf("parsed %+v, %v", c, err)
	}
}

// TestNSGoEases pins which of kiln's easings NSGo Game evaluates the same: all but elastic-in-out, which is baked.
func TestNSGoEases(t *testing.T) {
	for _, c := range []string{"sine", "quad", "cubic", "quart", "quint", "expo", "circ", "back", "bounce", "elastic"} {
		for _, d := range []string{"in", "out", "in-out"} {
			want := c+"-"+d != "elastic-in-out"
			if _, ok := nsgoEase(c, d); ok != want {
				t.Errorf("%s-%s maps %v, want %v", c, d, ok, want)
			}
		}
	}
}
