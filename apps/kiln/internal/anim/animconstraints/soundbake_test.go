package animconstraints

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

const sndRate = 16000

// sndSignal returns dur seconds of mono audio where f(t) gives each sample.
func sndSignal(dur float64, f func(t float64) float64) sound.PCM {
	n := int(dur * sndRate)
	s := make([]float64, n)
	for i := range s {
		s[i] = f(float64(i) / sndRate)
	}
	return sound.PCM{Samples: s, SampleRate: sndRate, Channels: 1}
}

// sndBurst is a sine of hz at amplitude amp between from and to seconds, silence elsewhere.
func sndBurst(hz, amp, from, to float64) func(float64) float64 {
	return func(t float64) float64 {
		if t < from || t >= to {
			return 0
		}
		return amp * math.Sin(2*math.Pi*hz*(t-from))
	}
}

// sndBarsGLB builds nodes Bar2, Bar10, Bar0 and Bar1 out of name order and a Body mesh with morph targets open and smile, with no clips.
func sndBarsGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var views, accessors []map[string]any
	add := func(vals []float32, minmax bool) int {
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		views = append(views, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": 4 * len(vals)})
		acc := map[string]any{"bufferView": len(views) - 1, "componentType": 5126, "count": len(vals) / 3, "type": "VEC3"}
		if minmax {
			acc["min"], acc["max"] = []float32{0, 0, 0}, []float32{1, 1, 0}
		}
		accessors = append(accessors, acc)
		return len(accessors) - 1
	}
	pos := add([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, true)
	t0 := add([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, false)
	t1 := add([]float32{0.1, 0, 0, 0.1, 0, 0, 0.1, 0, 0}, false)
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 2, 3, 4, 5}},
			{"name": "Bar2", "translation": []float32{2, 0, 0}},
			{"name": "Bar10", "translation": []float32{3, 0, 0}},
			{"name": "Bar0"},
			{"name": "Bar1", "translation": []float32{1, 0, 0}},
			{"name": "Body", "mesh": 0},
		},
		"meshes": []map[string]any{{
			"weights":    []float32{0, 0},
			"extras":     map[string]any{"targetNames": []string{"open", "smile"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}, "targets": []map[string]int{{"POSITION": t0}, {"POSITION": t1}}}},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

func sndOpts(maps ...string) SoundBakeOptions {
	o := SoundBakeOptions{FPS: DefaultSoundFPS, HighFreq: DefaultSoundHighFreq, Attack: DefaultSoundAttack, Release: DefaultSoundRelease, SquareThreshold: DefaultSoundSquareThreshold}
	for _, m := range maps {
		sm, err := ParseSoundMap(m)
		if err != nil {
			panic(err)
		}
		o.Maps = append(o.Maps, sm)
	}
	return o
}

func sndBake(t *testing.T, glb []byte, pcm sound.PCM, o SoundBakeOptions) ([]byte, SoundBakeReport, *gltf.Document) {
	t.Helper()
	out, rep, err := BakeSound(glb, pcm, o)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	return out, rep, doc
}

// sndChannel returns the component of node's path channel in clip, one value per key.
func sndComponent(t *testing.T, doc *gltf.Document, clip string, node int, p gltf.TargetPath, comp int) ([]float32, []float32) {
	t.Helper()
	a := doc.Animations[animcore.FindAnimationIndex(doc, clip)]
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == p {
			var out []float32
			for k := range ch.Times {
				out = append(out, ch.Values[k*ch.Stride+comp])
			}
			return ch.Times, out
		}
	}
	t.Fatalf("clip %q has no %s channel on node %d", clip, p, node)
	return nil, nil
}

func sndPeak(v []float32, from, to int) float64 {
	var p float64
	for _, x := range v[from:to] {
		p = max(p, math.Abs(float64(x)))
	}
	return p
}

func TestSoundBakeBandPass(t *testing.T) {
	pcm := sndSignal(1, sndBurst(100, 0.8, 0.2, 0.6))
	o := sndOpts("target=Bar0/scale.y")
	o.LowFreq, o.HighFreq = 50, 200
	in := sndEnvelopeTest(pcm, o)
	if p := slices.Max(in); p < 0.5 {
		t.Errorf("50-200 Hz peak %.3f, want a 100 Hz burst to show", p)
	}
	o.LowFreq, o.HighFreq = 2000, 4000
	if p := slices.Max(sndEnvelopeTest(pcm, o)); p > 0.02 {
		t.Errorf("2-4 kHz peak %.3f, want a 100 Hz burst filtered out", p)
	}
}

func sndEnvelopeTest(pcm sound.PCM, o SoundBakeOptions) []float64 {
	return soundEnvelopeKeys(SoundMono(pcm), pcm.SampleRate, o.LowFreq, min(o.HighFreq, float64(pcm.SampleRate)/2), o, int(float64(pcm.Frames())/float64(pcm.SampleRate)*float64(o.FPS)))
}

func TestSoundBakeAttackRelease(t *testing.T) {
	// A constant 0.8 between 0.2 and 0.6 s makes the follower a clean exponential.
	pcm := sndSignal(1, func(t float64) float64 {
		if t >= 0.2 && t < 0.6 {
			return 0.8
		}
		return 0
	})
	o := sndOpts("target=Bar0/scale.y")
	o.FPS, o.Attack, o.Release = 1000, 0.05, 0.1
	env := sndEnvelopeTest(pcm, o)
	at := func(sec float64) float64 { return env[int(math.Round(sec*1000))] }
	if v := at(0.2 + 0.05); math.Abs(v-0.72) > 0.01 {
		t.Errorf("after the attack the envelope is %.4f, want 90%% of 0.8", v)
	}
	if v := at(0.2 + 0.01); v > 0.5 {
		t.Errorf("5 ms into a 50 ms attack the envelope is %.4f, want it still rising", v)
	}
	if v := at(0.6 + 0.1); math.Abs(v-0.08) > 0.01 {
		t.Errorf("after the release the envelope is %.4f, want 10%% of 0.8", v)
	}
	if v := at(0.6 + 0.02); v < 0.4 {
		t.Errorf("20 ms into a 100 ms release the envelope is %.4f, want it still decaying", v)
	}
	if at(0.1) != 0 || at(0.95) > 0.001 {
		t.Errorf("silence reads %.4f and %.4f", at(0.1), at(0.95))
	}
}

func TestSoundBakeMapsSquareAccumulate(t *testing.T) {
	glb := sndBarsGLB(t)
	pcm := sndSignal(2, sndBurst(100, 0.8, 0.5, 1.2))

	_, rep, doc := sndBake(t, glb, pcm, sndOpts("target=Bar0/scale.y, min=2, max=5"))
	if rep.Keys != 60 || !rep.Created || rep.Clip != DefaultSoundClip || rep.TotalAnimations != 1 {
		t.Fatalf("report %+v, want 60 keys in a new clip", rep)
	}
	times, ys := sndComponent(t, doc, DefaultSoundClip, 3, gltf.PathScale, 1)
	if len(times) != 60 || math.Abs(float64(times[59])-59.0/30) > 1e-5 {
		t.Fatalf("%d keys ending at %v, want 2 s x 30 fps", len(times), times[len(times)-1])
	}
	for k, y := range ys {
		if y < 2-1e-5 || y > 5+1e-5 {
			t.Errorf("key %d: %v outside min..max", k, y)
		}
	}
	if ys[0] != 2 || sndPeak(ys, 15, 36) < 2+3*0.6 {
		t.Errorf("silence %v and burst peak %v, want 2 and near 2+3*0.8", ys[0], sndPeak(ys, 15, 36))
	}
	_, xs := sndComponent(t, doc, DefaultSoundClip, 3, gltf.PathScale, 0)
	if slices.Max(xs) != 1 || slices.Min(xs) != 1 {
		t.Error("scale.x of Bar0 moved")
	}

	sq := sndOpts("target=Bar0/scale.y, min=-1, max=3")
	sq.Square = true
	_, _, doc = sndBake(t, glb, pcm, sq)
	_, ys = sndComponent(t, doc, DefaultSoundClip, 3, gltf.PathScale, 1)
	if !slices.Contains(ys, -1) || !slices.Contains(ys, 3) {
		t.Errorf("square keys %v, want both min and max", ys)
	}
	for k, y := range ys {
		if y != -1 && y != 3 {
			t.Errorf("square key %d is %v, want only min or max", k, y)
		}
	}
	if ch := doc.Animations[0].Channels[0]; ch.Interpolation != gltf.InterpolationStep {
		t.Errorf("square interpolation %v, want STEP", ch.Interpolation)
	}

	acc := sndOpts("target=Body/morph:open")
	acc.Accumulate = true
	_, _, doc = sndBake(t, glb, pcm, acc)
	_, ws := sndComponent(t, doc, DefaultSoundClip, 5, gltf.PathWeights, 0)
	for k := 1; k < len(ws); k++ {
		if ws[k] < ws[k-1] {
			t.Fatalf("accumulated key %d drops from %v to %v", k, ws[k-1], ws[k])
		}
	}
	if ws[len(ws)-1] <= 0.8 {
		t.Errorf("accumulated end %v, want more than one burst's height", ws[len(ws)-1])
	}
}

func TestSoundBakeBandsSortedNodes(t *testing.T) {
	low, high := sndBurst(100, 0.8, 0.1, 0.9), sndBurst(3000, 0.8, 1.1, 1.9)
	pcm := sndSignal(2, func(t float64) float64 { return low(t) + high(t) })
	o := sndOpts("target=Bar*/scale.y")
	o.Bands, o.LowFreq = 4, 50
	_, rep, doc := sndBake(t, sndBarsGLB(t), pcm, o)
	var names []string
	for _, r := range rep.Targets {
		names = append(names, r.Node)
	}
	if !slices.Equal(names, []string{"Bar0", "Bar1", "Bar2", "Bar10"}) || rep.Targets[3].Band != 3 || rep.Targets[3].HighHz != sndRate/2 {
		t.Fatalf("targets %+v, want bands 0-3 on Bar0, Bar1, Bar2, Bar10", rep.Targets)
	}
	_, bar0 := sndComponent(t, doc, DefaultSoundClip, 3, gltf.PathScale, 1)
	_, bar10 := sndComponent(t, doc, DefaultSoundClip, 2, gltf.PathScale, 1)
	if p := sndPeak(bar0, 6, 27); p < 0.5 {
		t.Errorf("Bar0 peak %.3f during 100 Hz, want it lit", p)
	}
	if p := sndPeak(bar0, 39, 57); p > 0.05 {
		t.Errorf("Bar0 peak %.3f during 3 kHz, want it dark", p)
	}
	if p := sndPeak(bar10, 39, 57); p < 0.5 {
		t.Errorf("Bar10 peak %.3f during 3 kHz, want it lit", p)
	}
	if p := sndPeak(bar10, 6, 27); p > 0.05 {
		t.Errorf("Bar10 peak %.3f during 100 Hz, want it dark", p)
	}

	o.Bands = 3
	if _, _, err := BakeSound(sndBarsGLB(t), pcm, o); !errors.Is(err, ErrSoundTarget) {
		t.Errorf("3 bands on 4 bars: %v, want ErrSoundTarget", err)
	}
}

func TestSoundBakeExistingClip(t *testing.T) {
	glb := drvTestGLB(t)
	pcm := sndSignal(2, sndBurst(100, 0.8, 0.5, 1.5))
	o := sndOpts("target=Wheel/translation.y, max=2", "target=Forearm/rotation.x, max=90")
	o.Clip = "act"
	out, rep, doc := sndBake(t, glb, pcm, o)
	if rep.Created || rep.TotalAnimations != 1 || len(doc.Animations[0].Channels) != 3 {
		t.Fatalf("report %+v with %d channels, want the clip act rewritten in place", rep, len(doc.Animations[0].Channels))
	}
	times, wx := sndComponent(t, doc, "act", 4, gltf.PathTranslation, 0)
	_, wy := sndComponent(t, doc, "act", 4, gltf.PathTranslation, 1)
	for k, tt := range times {
		if math.Abs(float64(wx[k]-tt)) > 1e-4 {
			t.Fatalf("key %d: Wheel x %v at %v s, want the clip's 0..2 kept", k, wx[k], tt)
		}
	}
	if sndPeak(wy, 20, 40) < 1.2 {
		t.Errorf("Wheel y peak %v, want the burst to lift it", sndPeak(wy, 20, 40))
	}
	// At 1 s the clip bends Forearm 90 degrees about z; the sound's x rotation composes onto it.
	ch := drvChannelOf(t, out, 2, gltf.PathRotation)
	q := ch.Sample(1).Rotation
	z := math.Sin(math.Pi / 4)
	if math.Abs(float64(q.Z)) < 0.3 || math.Abs(float64(q.X)) < 0.3 || math.Abs(float64(q.W)-z) > 0.35 {
		t.Errorf("Forearm rotation at 1 s %+v, want bend about z and sound about x", q)
	}
	if w := drvChannelOf(t, out, 3, gltf.PathWeights); !slices.Equal(w.Values, []float32{0, 0, 0, 1}) {
		t.Errorf("untouched weights channel changed: %v", w.Values)
	}

	again, _, _ := sndBake(t, glb, pcm, o)
	if !bytes.Equal(out, again) {
		t.Error("two bakes differ")
	}
}

func TestSoundBakeErrors(t *testing.T) {
	glb := sndBarsGLB(t)
	pcm := sndSignal(1, sndBurst(100, 0.8, 0.2, 0.6))
	for _, rule := range []string{"target=Bar0/size.y", "target=Bar0/scale.w", "target=Bar0", "target=Bar0/scale.y, gain=2", "min=1", "target=Bar0/scale.y, max=nan"} {
		if _, err := ParseSoundMap(rule); err == nil {
			t.Errorf("ParseSoundMap(%q) succeeded", rule)
		}
	}
	for _, target := range []string{"Nope/scale.y", "Body/morph:nope", "Zap*/scale.y"} {
		if _, _, err := BakeSound(glb, pcm, sndOpts("target="+target)); !errors.Is(err, ErrSoundTarget) {
			t.Errorf("%s: %v, want ErrSoundTarget", target, err)
		}
	}
	o := sndOpts("target=Bar0/scale.y")
	o.LowFreq, o.HighFreq = 300, 200
	if _, _, err := BakeSound(glb, pcm, o); err == nil {
		t.Error("low >= high succeeded")
	}
	o = sndOpts("target=Bar0/scale.y")
	o.Start = 2
	if _, _, err := BakeSound(glb, pcm, o); err == nil {
		t.Error("start past the end succeeded")
	}
	maps, err := ParseSoundMapYAML([]byte("- {target: \"Bar*/scale.y\", min: 1}\n- target: Body/morph:smile\n"))
	if err != nil || len(maps) != 2 || maps[0].Min != 1 || maps[0].Max != 1 || maps[1].Max != 1 {
		t.Errorf("yaml maps %+v (%v)", maps, err)
	}
	if _, err := ParseSoundMapYAML([]byte("- {target: Bar0/scale.y, gain: 1}\n")); err == nil {
		t.Error("unknown yaml key accepted")
	}
}

func TestNaturalCompare(t *testing.T) {
	names := []string{"Bar10", "Bar2", "Bar1", "Bar02b", "Bar", "Bar0"}
	slices.SortFunc(names, NaturalCompare)
	if !slices.Equal(names, []string{"Bar", "Bar0", "Bar1", "Bar2", "Bar02b", "Bar10"}) {
		t.Errorf("%v", names)
	}
}
