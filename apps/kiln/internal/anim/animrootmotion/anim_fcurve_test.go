package animrootmotion

import (
	"bytes"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// afcvRamp keys x = t over [t0, t1] at fps, with a second node holding still.
func afcvRampGLB(t *testing.T, fps, t0, t1 float64, extra ...addpTestChannel) []byte {
	t.Helper()
	var times, vals []float32
	for k := math.Round(t0 * fps); k <= math.Round(t1*fps); k++ {
		ts := float32(k / fps)
		times = append(times, ts)
		vals = append(vals, ts, 0, 0)
	}
	chans := append([]addpTestChannel{{node: 0, path: "translation", times: times, vals: vals}}, extra...)
	return addpBuildTestGLB(t,
		[]map[string]any{{"name": "Hips", "mesh": 0}, {"name": "Prop"}},
		[]addpTestClip{{name: "walk", channels: chans}, {name: "idle", channels: []addpTestChannel{{node: 1, path: "translation", times: []float32{0, 1}, vals: []float32{0, 0, 0, 1, 1, 1}}}}},
	)
}

func afcvRun(t *testing.T, glb []byte, opts FCurveStackOptions) (*gltf.Document, FCurveStackReport, []byte) {
	t.Helper()
	dir := t.TempDir()
	in := addpWriteTemp(t, dir, "in.glb", glb)
	out := filepath.Join(dir, "out.glb")
	rep, err := ApplyFCurveStackGLB(in, out, opts)
	if err != nil {
		t.Fatalf("ApplyFCurveStackGLB: %v", err)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	return doc, rep, raw
}

func afcvMods(t *testing.T, specs ...string) []FCurveModifier {
	t.Helper()
	out := make([]FCurveModifier, 0, len(specs))
	for _, s := range specs {
		m, err := ParseFCurveModifier(s)
		if err != nil {
			t.Fatalf("ParseFCurveModifier(%q): %v", s, err)
		}
		out = append(out, m)
	}
	return out
}

// afcvKey returns the baked key value at time ts.
func afcvKey(t *testing.T, ch gltf.AnimationChannel, ts float64) []float32 {
	t.Helper()
	for i, k := range ch.Times {
		if math.Abs(float64(k)-ts) < 1e-5 {
			return ch.Values[i*ch.Stride : (i+1)*ch.Stride]
		}
	}
	t.Fatalf("no key at %g in %v", ts, ch.Times)
	return nil
}

func TestFCurveStackSteppedHoldsBlocks(t *testing.T) {
	doc, rep, _ := afcvRun(t, afcvRampGLB(t, 24, 0, 1), FCurveStackOptions{Clip: "walk", Modifiers: afcvMods(t, "stepped:step=2")})
	if len(rep.Clips) != 1 || rep.Clips[0].FPS != 24 || rep.ChannelsModified != 1 {
		t.Fatalf("report = %+v, want one walk clip at inferred 24 fps", rep)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationStep {
		t.Fatalf("interpolation = %v, want STEP", ch.Interpolation)
	}
	for f := 0; f < 24; f++ {
		got := afcvKey(t, ch, float64(f)/24)[0]
		want := float32(f-f%2) / 24
		if math.Abs(float64(got-want)) > 1e-6 {
			t.Fatalf("frame %d: x = %g, want held %g", f, got, want)
		}
	}

	doc, _, _ = afcvRun(t, afcvRampGLB(t, 24, 0, 1), FCurveStackOptions{Clip: "walk", Modifiers: afcvMods(t, "stepped:step=2,offset=1")})
	ch = doc.Animations[0].Channels[0]
	if a, b := afcvKey(t, ch, 1.0/24)[0], afcvKey(t, ch, 2.0/24)[0]; a != b || math.Abs(float64(a)-1.0/24) > 1e-6 {
		t.Fatalf("offset=1: frames 1 and 2 = %g, %g, want both 1/24", a, b)
	}
	// The other clip is carried over untouched.
	if idle := doc.Animations[1].Channels[0]; len(idle.Times) != 2 || idle.Values[3] != 1 {
		t.Fatalf("idle clip changed: %+v", idle)
	}
}

func TestFCurveStackNoiseDeterministicAndBounded(t *testing.T) {
	glb := afcvRampGLB(t, 30, 0, 2)
	opts := FCurveStackOptions{Seed: 7, Modifiers: afcvMods(t, "noise:strength=0.2,scale=3,depth=2")}
	doc, _, rawA := afcvRun(t, glb, opts)
	_, _, rawB := afcvRun(t, glb, opts)
	if !bytes.Equal(rawA, rawB) {
		t.Fatal("same seed produced different files")
	}
	opts.Seed = 8
	_, _, rawC := afcvRun(t, glb, opts)
	if bytes.Equal(rawA, rawC) {
		t.Fatal("different seeds produced identical files")
	}

	ch := doc.Animations[0].Channels[0]
	maxDev := 0.0
	for i, ts := range ch.Times {
		want := []float64{float64(ts), 0, 0}
		for c := range 3 {
			d := math.Abs(float64(ch.Values[i*3+c]) - want[c])
			if d > 0.1+1e-6 {
				t.Fatalf("t=%g component %d deviates %g, more than strength/2", ts, c, d)
			}
			maxDev = max(maxDev, d)
		}
	}
	if maxDev < 0.01 {
		t.Fatalf("noise barely moved the curve (max deviation %g)", maxDev)
	}
}

func TestFCurveStackCyclesModes(t *testing.T) {
	cases := []struct {
		mode string
		at   float64
		want float64
	}{
		{"offset", 1.5, 1.5},
		{"offset", 2, 2},
		{"offset", 3, 3},
		{"repeat", 1.25, 0.25},
		{"mirror", 1.25, 0.75},
		{"mirror", 2.25, 0.25},
	}
	for _, tc := range cases {
		doc, rep, _ := afcvRun(t, afcvRampGLB(t, 24, 0, 1), FCurveStackOptions{Clip: "walk", End: 3, Modifiers: afcvMods(t, "cycles:mode="+tc.mode)})
		if rep.Clips[0].End != 3 {
			t.Fatalf("clip end = %g, want 3", rep.Clips[0].End)
		}
		got := afcvKey(t, doc.Animations[0].Channels[0], tc.at)[0]
		if math.Abs(float64(got)-tc.want) > 1e-5 {
			t.Errorf("%s at %g: x = %g, want %g", tc.mode, tc.at, got, tc.want)
		}
	}

	// Before: the ramp keyed on [1, 2] repeats backwards over the clip's start at 0.
	still := addpTestChannel{node: 1, path: "scale", times: []float32{0, 2}, vals: []float32{1, 1, 1, 1, 1, 1}}
	doc, _, _ := afcvRun(t, afcvRampGLB(t, 24, 1, 2, still), FCurveStackOptions{Clip: "walk", Node: "Hips", Modifiers: afcvMods(t, "cycles:before=offset,after=none")})
	if got := afcvKey(t, doc.Animations[0].Channels[0], 0.5)[0]; math.Abs(float64(got)-0.5) > 1e-5 {
		t.Fatalf("before offset at 0.5: x = %g, want 0.5", got)
	}
	if got := len(doc.Animations[0].Channels[1].Times); got != 2 {
		t.Fatalf("unmatched Prop channel has %d keys, want its 2 originals", got)
	}

	// count=1 holds the end of the first repeat.
	doc, _, _ = afcvRun(t, afcvRampGLB(t, 24, 0, 1), FCurveStackOptions{Clip: "walk", End: 3, Modifiers: afcvMods(t, "cycles:mode=offset,count=1")})
	if got := afcvKey(t, doc.Animations[0].Channels[0], 3)[0]; math.Abs(float64(got)-2) > 1e-5 {
		t.Fatalf("count=1 at 3: x = %g, want held 2", got)
	}
}

func TestFCurveStackRotationsStayUnit(t *testing.T) {
	var times, rot []float32
	for f := 0; f <= 24; f++ {
		half := float64(f) / 24 * math.Pi / 4 // 0 to 90 degrees about Y
		times = append(times, float32(f)/24)
		rot = append(rot, 0, float32(math.Sin(half)), 0, float32(math.Cos(half)))
	}
	glb := afcvRampGLB(t, 24, 0, 1, addpTestChannel{node: 0, path: "rotation", times: times, vals: rot})

	doc, _, _ := afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "rotation", End: 2, Modifiers: afcvMods(t, "cycles:mode=offset")})
	ch := doc.Animations[0].Channels[1]
	if q := afcvKey(t, ch, 2); math.Abs(math.Abs(float64(q[1]))-1) > 1e-4 {
		t.Fatalf("offset cycles at 2s: q = %v, want 180 degrees about Y", q)
	}
	if tr := doc.Animations[0].Channels[0]; len(tr.Times) != 25 {
		t.Fatalf("translation outside -path changed to %d keys", len(tr.Times))
	}

	const strength = 0.4
	doc, _, _ = afcvRun(t, glb, FCurveStackOptions{Clip: "walk", Paths: "rotation", Seed: 3, Modifiers: afcvMods(t, "stepped:step=3", "noise:strength=0.4,scale=2")})
	ch = doc.Animations[0].Channels[1]
	for i, ts := range ch.Times {
		q := ch.Values[i*4 : i*4+4]
		n := math.Sqrt(float64(q[0]*q[0] + q[1]*q[1] + q[2]*q[2] + q[3]*q[3]))
		if math.Abs(n-1) > 1e-5 {
			t.Fatalf("t=%g: |q| = %g, want 1", ts, n)
		}
		f := math.Floor(float64(ts)*24/3+afcvFrameEps) * 3
		half := f / 24 * math.Pi / 4
		dot := math.Abs(float64(q[1])*math.Sin(half) + float64(q[3])*math.Cos(half))
		if angle := 2 * math.Acos(min(1, dot)); angle > math.Sqrt(3)*strength/2+1e-4 {
			t.Fatalf("t=%g: noise turned %g rad from the held key, more than the bound", ts, angle)
		}
	}
}

func TestParseFCurveModifierErrors(t *testing.T) {
	for _, spec := range []string{"limits", "limits:min=2,max=1", "stepped:step=0", "stepped:step", "noise:depth=9", "noise:scale=-1", "noise:bogus=1", "cycles:mode=pingpong", "cycles:count=-1", "noise:strength=nan"} {
		if _, err := ParseFCurveModifier(spec); err == nil {
			t.Errorf("ParseFCurveModifier(%q) succeeded, want error", spec)
		}
	}
	m, err := ParseFCurveModifier("noise")
	if err != nil || m.Scale != 1 || m.Strength != 1 || m.Phase != 1 {
		t.Fatalf("noise defaults = %+v, %v; want Blender's scale 1, strength 1, phase 1", m, err)
	}

	glb := afcvRampGLB(t, 24, 0, 1)
	dir := t.TempDir()
	in := addpWriteTemp(t, dir, "in.glb", glb)
	_, err = ApplyFCurveStackGLB(in, filepath.Join(dir, "out.glb"), FCurveStackOptions{Node: "Tail*", Modifiers: afcvMods(t, "stepped")})
	if err == nil || !strings.Contains(err.Error(), "Tail*") {
		t.Fatalf("unmatched glob: err = %v", err)
	}
}
