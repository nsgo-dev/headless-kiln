package authormorph

import (
	"bytes"
	"math"
	"reflect"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

// lipSynth builds deterministic test voice-overs from silence, vowel-like harmonic tones, noise and bursts.
type lipSynth struct {
	rate int
	s    []float64
	seed uint32
}

func (y *lipSynth) n(sec float64) int { return int(math.Round(sec * float64(y.rate))) }

func (y *lipSynth) noise() float64 {
	y.seed = y.seed*1664525 + 1013904223
	return float64(y.seed>>8)/float64(1<<24)*2 - 1
}

func (y *lipSynth) silence(sec float64) { y.s = append(y.s, make([]float64, y.n(sec))...) }

// vowel appends a 120 Hz harmonic tone shaped by resonances at f1 and f2.
func (y *lipSynth) vowel(sec, f1, f2 float64) {
	const f0 = 120.0
	var amps []float64
	var peak float64
	for h := f0; h < 4000; h += f0 {
		r := func(f float64) float64 { return 1 / (1 + math.Pow((h-f)/70, 2)) }
		a := r(f1) + 0.6*r(f2) + 0.01
		amps = append(amps, a)
		peak += a
	}
	start := len(y.s)
	for i := range y.n(sec) {
		t := float64(start+i) / float64(y.rate)
		var v float64
		for k, a := range amps {
			v += a * math.Sin(2*math.Pi*f0*float64(k+1)*t)
		}
		y.s = append(y.s, 0.5*v/peak)
	}
}

// fricative appends white noise high-passed at hp Hz.
func (y *lipSynth) fricative(sec, hp float64) {
	s := make([]float64, y.n(sec))
	for i := range s {
		s[i] = 0.3 * y.noise()
	}
	sound.ProcessSamples(s, y.rate, 1, sound.HighPass(hp, 0), sound.HighPass(hp, 0))
	y.s = append(y.s, s...)
}

// burst appends a short full-band noise click, the release of a plosive.
func (y *lipSynth) burst(sec float64) {
	for range y.n(sec) {
		y.s = append(y.s, 0.5*y.noise())
	}
}

func (y *lipSynth) pcm() sound.PCM {
	return sound.PCM{Samples: slices.Clone(y.s), SampleRate: y.rate, Channels: 1}
}

// visemeAt is the viseme the cue track holds at t.
func visemeAt(cues []VisemeCue, t float64) Viseme {
	v := VisemeSIL
	for _, c := range cues {
		if c.Time <= t {
			v = c.Viseme
		}
	}
	return v
}

type lipOnset struct {
	v Viseme
	t float64
}

// lipOnsets returns each change of viseme with its boundary time, midway between the cues on either side.
func lipOnsets(cues []VisemeCue) []lipOnset {
	out := []lipOnset{{cues[0].Viseme, cues[0].Time}}
	for i := 1; i < len(cues); i++ {
		if cues[i].Viseme != cues[i-1].Viseme {
			out = append(out, lipOnset{cues[i].Viseme, (cues[i-1].Time + cues[i].Time) / 2})
		}
	}
	return out
}

var (
	lipVowelSet     = []Viseme{VisemeAA, VisemeE, VisemeIH, VisemeOH, VisemeOU}
	lipFricativeSet = []Viseme{VisemeFF, VisemeTH, VisemeSS, VisemeCH}
	lipPlosiveSet   = []Viseme{VisemePP, VisemeDD, VisemeKK}
)

func TestLipAudioClassifiesSilenceVowelsFricativesPlosives(t *testing.T) {
	y := &lipSynth{rate: 22050, seed: 7}
	y.silence(0.3)
	y.vowel(0.3, 750, 1200)
	y.fricative(0.2, 4000)
	y.vowel(0.3, 300, 2300)
	y.silence(0.4)
	y.burst(0.008)
	y.vowel(0.3, 750, 1200)
	y.silence(0.3)

	cues, rep, err := LipAudioCues(y.pcm(), LipAudioOptions{Smooth: DefaultLipAudioSmooth})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Aligned || rep.SampleRate != 22050 || rep.Frames < 200 || rep.SpeechFrames == 0 {
		t.Fatalf("report %+v", rep)
	}
	for _, c := range []struct {
		at   float64
		want []Viseme
	}{
		{0.15, []Viseme{VisemeSIL}},
		{0.45, []Viseme{VisemeAA}},
		{0.70, lipFricativeSet},
		{0.95, []Viseme{VisemeIH}},
		{1.25, []Viseme{VisemeSIL}},
		{1.48, lipPlosiveSet},
		{1.65, lipVowelSet},
		{1.95, []Viseme{VisemeSIL}},
	} {
		if got := visemeAt(cues, c.at); !slices.Contains(c.want, got) {
			t.Errorf("at %.2fs: %s, want one of %v\ncues: %v", c.at, got, c.want, cues)
		}
	}
	if last := cues[len(cues)-1]; last.Viseme != VisemeSIL || math.Abs(last.Time-rep.AudioSeconds) > 1e-6 {
		t.Errorf("last cue %+v, want SIL at %.3f", last, rep.AudioSeconds)
	}
}

func TestLipAudioTextAlignsInOrder(t *testing.T) {
	y := &lipSynth{rate: 16000, seed: 3}
	y.silence(0.3)
	y.burst(0.008)
	y.vowel(0.292, 750, 1200)
	y.fricative(0.2, 4000)
	y.vowel(0.3, 300, 2300)
	y.silence(0.3)

	cues, rep, err := LipAudioCues(y.pcm(), LipAudioOptions{Text: "Pa see.", Smooth: DefaultLipAudioSmooth})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Aligned {
		t.Fatal("not aligned")
	}
	on := lipOnsets(cues)
	var order []Viseme
	for _, o := range on {
		order = append(order, o.v)
	}
	if want := []Viseme{VisemeSIL, VisemePP, VisemeAA, VisemeSS, VisemeIH, VisemeSIL}; !slices.Equal(order, want) {
		t.Fatalf("order %v, want %v\ncues: %v", order, want, cues)
	}
	for i, want := range []float64{-1, -1, 0.308, 0.6, 0.8, 1.1} {
		if want >= 0 && math.Abs(on[i].t-want) > 0.04 {
			t.Errorf("%s starts at %.3fs, want %.3fs within 40 ms", on[i].v, on[i].t, want)
		}
	}
	if i := slices.IndexFunc(cues, func(c VisemeCue) bool { return c.Viseme == VisemePP }); cues[i].Word != "pa" {
		t.Errorf("first PP cue %+v, want word pa", cues[i])
	}
}

// visemeHeadGLB is a sphere carrying the 15 Oculus viseme_ shapes and, with arkit, ARKit's 52.
func visemeHeadGLB(t *testing.T, arkit bool) []byte {
	t.Helper()
	b := makeSymmetricSphereBuilt(10, 12)
	d := b.Drawables[0]
	names := slices.Clone(scenecore1.VisemeShapeNames)
	if arkit {
		names = append(names, scenecore1.ARKitShapeNames...)
	}
	targets := make([]scenemodel.MorphTarget, len(names))
	for i, name := range names {
		pos := make([]math3d.Vec3, len(d.Parts[0].Mesh.Positions))
		pos[0] = math3d.Vec3{Y: -0.01}
		targets[i] = scenemodel.MorphTarget{Name: name, Positions: pos}
	}
	if err := d.SetMorphTargets(0, targets); err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	return glb
}

func TestLipAudioMouthOpenFollowsEnvelope(t *testing.T) {
	y := &lipSynth{rate: 16000}
	y.silence(0.3)
	y.vowel(0.3, 750, 1200)
	y.silence(0.3)
	cues, _, err := LipAudioCues(y.pcm(), LipAudioOptions{Smooth: DefaultLipAudioSmooth})
	if err != nil {
		t.Fatal(err)
	}
	res, err := BakeLipSyncGLB(visemeHeadGLB(t, false), LipSyncOptions{Cues: cues, FPS: 200, NoBlinks: true})
	if err != nil {
		t.Fatal(err)
	}
	open := res.Timeline.Curves["viseme_aa"]
	if open == nil {
		t.Fatalf("no viseme_aa curve: %v", res.Timeline.MappedTargets)
	}
	var up, down float64 = -1, -1
	for i, w := range open {
		if up < 0 && w >= 0.5 {
			up = res.Timeline.Times[i]
		}
		if up >= 0 && down < 0 && w < 0.5 {
			down = res.Timeline.Times[i]
		}
	}
	if math.Abs(up-0.3) > 0.04 || math.Abs(down-0.6) > 0.04 {
		t.Fatalf("mouth open %.3f-%.3fs, want 0.300-0.600 within 40 ms", up, down)
	}
}

func TestLipAudioDeterministic(t *testing.T) {
	y := &lipSynth{rate: 44100, seed: 11}
	y.silence(0.2)
	y.vowel(0.25, 550, 1800)
	y.fricative(0.15, 2500)
	y.vowel(0.25, 330, 800)
	y.silence(0.2)
	stereo := sound.PCM{SampleRate: y.rate, Channels: 2}
	for _, s := range y.s {
		stereo.Samples = append(stereo.Samples, s, s)
	}
	for _, text := range []string{"", "Eh, shoe."} {
		a, ra, err := LipAudioCues(stereo, LipAudioOptions{Text: text, Smooth: 0.08})
		if err != nil {
			t.Fatal(err)
		}
		b, rb, err := LipAudioCues(stereo, LipAudioOptions{Text: text, Smooth: 0.08})
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(a, b) || ra != rb {
			t.Fatalf("text %q: analysis differs between runs", text)
		}
		glb := visemeHeadGLB(t, false)
		g1, err := BakeLipSyncGLB(glb, LipSyncOptions{Cues: a})
		if err != nil {
			t.Fatal(err)
		}
		g2, err := BakeLipSyncGLB(glb, LipSyncOptions{Cues: b})
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(g1.GLB, g2.GLB) {
			t.Fatalf("text %q: baked GLB differs between runs", text)
		}
	}
}

func TestLipAudioRejects(t *testing.T) {
	if _, _, err := LipAudioCues(sound.PCM{SampleRate: 16000, Channels: 1}, LipAudioOptions{}); err == nil {
		t.Error("empty audio accepted")
	}
	y := &lipSynth{rate: 16000}
	y.silence(0.05)
	if _, _, err := LipAudioCues(y.pcm(), LipAudioOptions{Text: "the quick brown fox jumps over the lazy dog"}); err == nil {
		t.Error("text longer than the audio accepted")
	}
	if _, _, err := LipAudioCues(y.pcm(), LipAudioOptions{Smooth: -1}); err == nil {
		t.Error("negative smooth accepted")
	}
}

func TestLipSyncSetPicksShapeSet(t *testing.T) {
	glb := visemeHeadGLB(t, true)
	cues := []VisemeCue{{Time: 0, Viseme: VisemeSIL}, {Time: 0.2, Viseme: VisemeAA}, {Time: 0.4, Viseme: VisemeSIL}}
	for set, want := range map[string]string{"": "visemes", "visemes": "visemes", "arkit": "arkit"} {
		res, err := BakeLipSyncGLB(glb, LipSyncOptions{Cues: cues, Set: set, NoBlinks: true})
		if err != nil {
			t.Fatal(err)
		}
		if res.Timeline.Scheme != want {
			t.Errorf("set %q: scheme %q, want %q", set, res.Timeline.Scheme, want)
		}
	}
	if _, err := BakeLipSyncGLB(visemeHeadGLB(t, false), LipSyncOptions{Cues: cues, Set: "arkit"}); err == nil {
		t.Error("arkit set on a model without ARKit shapes accepted")
	}
	if _, err := BakeLipSyncGLB(glb, LipSyncOptions{Cues: cues, Set: "vrm"}); err == nil {
		t.Error("unknown set accepted")
	}
}

func TestParseVisemeCuesJSON(t *testing.T) {
	want := []VisemeCue{{Time: 0, Viseme: VisemeSIL}, {Time: 0.25, Viseme: VisemeAA, Word: "a"}}
	for _, src := range []string{
		`[{"time":0,"viseme":"SIL"},{"time":0.25,"viseme":"viseme_aa","word":"a"}]`,
		`{"version":1,"cues":[{"time":0,"viseme":"sil"},{"time":0.25,"viseme":"AA","word":"a"}]}`,
	} {
		got, err := ParseVisemeCuesJSON([]byte(src))
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, %v", src, got, err)
		}
	}
	for _, bad := range []string{`[]`, `[{"viseme":"AA"}]`, `[{"time":1,"viseme":"AA"},{"time":0.5,"viseme":"E"}]`, `[{"time":0,"viseme":"XX"}]`, `nope`} {
		if _, err := ParseVisemeCuesJSON([]byte(bad)); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
}

// A -smooth far longer than the clip holds one viseme rather than sizing the recognizer's state space by it.
func TestLipAudioHugeSmooth(t *testing.T) {
	pcm := refPCM(refVoices[0])
	for _, smooth := range []float64{100, 1e15, 1e20, math.MaxFloat64} {
		for _, text := range []string{"", refLine.text} {
			cues, _, err := LipAudioCues(pcm, LipAudioOptions{Text: text, Smooth: smooth})
			if err != nil {
				t.Fatalf("smooth %g, text %q: %v", smooth, text, err)
			}
			if text == "" && len(lipOnsets(cues)) != 1 {
				t.Errorf("smooth %g: %d visemes, want 1", smooth, len(lipOnsets(cues)))
			}
		}
	}
}

// A hold longer than the recognizer enforces itself still keeps every viseme on for at least that long.
func TestLipDecodeLongHold(t *testing.T) {
	pcm := refPCM(refVoices[0])
	probs := lipFrameProbs(lipAnalyze(lipResample(pcm.Samples, pcm.SampleRate)))
	hold := 2 * lipDecodeMaxHold
	runs := lipDecode(probs, hold)
	if len(runs) < 2 {
		t.Fatalf("%d runs, want the line's visemes", len(runs))
	}
	for _, r := range runs {
		if r.end-r.start < hold {
			t.Errorf("run %v is %d frames, want >= %d", r, r.end-r.start, hold)
		}
	}
}
