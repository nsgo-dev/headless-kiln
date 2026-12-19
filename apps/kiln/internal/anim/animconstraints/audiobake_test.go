package animconstraints

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/sound"
)

const audioTestRate = 44100

func audioTestOpts() AudioAnalysisOptions {
	return AudioAnalysisOptions{Attack: DefaultAudioAttack, Release: DefaultAudioRelease, OnsetThreshold: DefaultAudioOnsetThreshold, MinGap: DefaultAudioMinGap, LowHz: DefaultAudioLowHz, HighHz: DefaultAudioHighHz}
}

// audioTestSignal returns dur seconds of mono audio at audioTestRate where f(t) gives each sample.
func audioTestSignal(dur float64, f func(t float64) float64) []float64 {
	s := make([]float64, int(dur*audioTestRate))
	for i := range s {
		s[i] = f(float64(i) / audioTestRate)
	}
	return s
}

// audioClickTrack is a click every 60/bpm seconds from first, count clicks: each a 2 kHz ping decaying over about 10 ms.
func audioClickTrack(bpm, first float64, count int) ([]float64, func(t float64) float64) {
	clicks := make([]float64, count)
	for i := range clicks {
		clicks[i] = first + float64(i)*60/bpm
	}
	return clicks, func(t float64) float64 {
		var v float64
		for _, c := range clicks {
			if d := t - c; d >= 0 && d < 0.05 {
				v += 0.8 * math.Exp(-d/0.004) * math.Sin(2*math.Pi*2000*d)
			}
		}
		return v
	}
}

func audioAnalyze(t *testing.T, mono []float64) AudioAnalysis {
	t.Helper()
	a, err := AnalyzeAudio(mono, audioTestRate, audioTestOpts())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

// audioAt returns signal s of a at t seconds, the nearest analysis frame.
func audioAt(a AudioAnalysis, s []float64, t float64) float64 {
	return s[min(int(math.Round(t*float64(a.SampleRate)/float64(a.Hop))), len(s)-1)]
}

func TestAnalyzeAudioClickTrackOnsets(t *testing.T) {
	const fps = 30
	clicks, f := audioClickTrack(120, 0.25, 8)
	a := audioAnalyze(t, audioTestSignal(4.25, f))
	if len(a.Onsets) != len(clicks) {
		t.Fatalf("onsets %+v, want %d at %v", a.Onsets, len(clicks), clicks)
	}
	for i, on := range a.Onsets {
		// One 30 fps frame is the contract; the analysis lands within two hops (12 ms).
		if d := math.Abs(on.Time - clicks[i]); d > 1.0/fps || d > 2*float64(a.Hop)/audioTestRate {
			t.Errorf("onset %d at %.4fs, want within one frame of the click at %.4fs", i, on.Time, clicks[i])
		}
		if on.Strength < 0.5 {
			t.Errorf("onset %d strength %g, want equal clicks near 1", i, on.Strength)
		}
	}
	if math.Abs(a.BPM-120) > 1 {
		t.Errorf("bpm %g, want 120", a.BPM)
	}
}

func TestAnalyzeAudioOnsetsIgnoreSteadyTone(t *testing.T) {
	// A tone held to the end of the sound with a burst on top that fades out: only the tone's start and the burst are onsets.
	a := audioAnalyze(t, audioTestSignal(3, func(t float64) float64 {
		fade := min(max((2.2-t)/0.05, 0), 1)
		return sndBurst(440, 0.3, 0.5, 3)(t) + fade*sndBurst(3000, 0.5, 2, 2.2)(t)
	}))
	if len(a.Onsets) != 2 || math.Abs(a.Onsets[0].Time-0.5) > 1.0/30 || math.Abs(a.Onsets[1].Time-2) > 1.0/30 {
		t.Fatalf("onsets %+v, want 0.5 s and 2 s", a.Onsets)
	}
}

func TestAnalyzeAudioEnvelope(t *testing.T) {
	a := audioAnalyze(t, audioTestSignal(3, sndBurst(440, 0.5, 1, 2)))
	if v := audioAt(a, a.Envelope, 0.9); v > 0.01 {
		t.Errorf("envelope before the tone %g, want 0", v)
	}
	if v := audioAt(a, a.Envelope, 1.05); v < 0.9 {
		t.Errorf("envelope 50 ms into the tone %g, want risen past 0.9 by the 10 ms attack", v)
	}
	if v := audioAt(a, a.Envelope, 1.5); math.Abs(v-1) > 0.01 {
		t.Errorf("envelope mid-tone %g, want the peak 1", v)
	}
	// The release (0.15 s to 10%) starts once the window has left the tone, half a window after it ends.
	end := 2 + float64(a.Window)/2/audioTestRate
	if v := audioAt(a, a.Envelope, end+0.15); v > 0.12 || v < 0.05 {
		t.Errorf("envelope one release after the tone %g, want about 0.1", v)
	}
	last := math.Inf(1)
	for tt := end; tt < 3; tt += 0.01 {
		v := audioAt(a, a.Envelope, tt)
		if v > last {
			t.Fatalf("envelope rises after the tone at %.2fs", tt)
		}
		last = v
	}
}

func TestAnalyzeAudioBandSeparation(t *testing.T) {
	a := audioAnalyze(t, audioTestSignal(3.5, func(t float64) float64 {
		return sndBurst(80, 0.6, 0.5, 1)(t) + sndBurst(1000, 0.6, 1.5, 2)(t) + sndBurst(8000, 0.6, 2.5, 3)(t)
	}))
	for _, c := range []struct {
		at        float64
		band      string
		low, high float64
	}{{0.75, AudioSignalLow, 0, 0}, {1.75, AudioSignalMid, 0, 0}, {2.75, AudioSignalHigh, 0, 0}} {
		bands := map[string][]float64{AudioSignalLow: a.Low, AudioSignalMid: a.Mid, AudioSignalHigh: a.High}
		for name, s := range bands {
			v := audioAt(a, s, c.at)
			if name == c.band && v < 0.9 {
				t.Errorf("%s band at %gs %g, want its burst near 1", name, c.at, v)
			}
			if name != c.band && v > 0.05 {
				t.Errorf("%s band at %gs %g, want silent during the %s burst", name, c.at, v, c.band)
			}
		}
	}
}

// audioTestGLB builds a Speaker node and a Body mesh with morph target pulse and material Glow, with no clips.
func audioTestGLB(t *testing.T) []byte {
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
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Root", "children": []int{1, 2}},
			{"name": "Speaker", "translation": []float32{1, 0, 0}},
			{"name": "Body", "mesh": 0},
		},
		"materials": []map[string]any{{"name": "Glow", "emissiveFactor": []float32{1, 0.5, 0}}},
		"meshes": []map[string]any{{
			"weights":    []float32{0},
			"extras":     map[string]any{"targetNames": []string{"pulse"}},
			"primitives": []map[string]any{{"attributes": map[string]int{"POSITION": pos}, "material": 0, "targets": []map[string]int{{"POSITION": t0}}}},
		}},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": views,
		"accessors":   accessors,
	}
	return asttPackTestGLB(t, doc, bin)
}

func TestBakeAudioOnsetPulse(t *testing.T) {
	const fps = 30
	clicks, f := audioClickTrack(120, 0.5, 4)
	a := audioAnalyze(t, audioTestSignal(2.5, f))
	glb := audioTestGLB(t)
	o := AudioBakeOptions{FPS: fps, Signal: AudioSignalOnset, Targets: []string{"Speaker/scale.y", "Body/morph:pulse", "material:Glow.emissiveStrength"}, Min: 1, Max: 1.5, Gain: 1}
	out, rep, err := BakeAudio(glb, a, o)
	if err != nil {
		t.Fatal(err)
	}
	again, _, err := BakeAudio(glb, a, o)
	if err != nil || !bytes.Equal(out, again) {
		t.Fatalf("two bakes differ (%v)", err)
	}
	if rep.Clip != DefaultAudioClip || !rep.Created || rep.Keys != 75 || len(rep.Targets) != 3 || rep.TotalAnimations != 1 {
		t.Fatalf("report %+v", rep)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	times, scale := sndComponent(t, doc, DefaultAudioClip, 1, gltf.PathScale, 1)
	_, pulse := sndComponent(t, doc, DefaultAudioClip, 2, gltf.PathWeights, 0)
	if len(times) != 75 || times[30] != 1 {
		t.Fatalf("times %v, want 75 keys at k/30", times)
	}
	for k := range scale {
		if pulse[k] != scale[k] {
			t.Fatalf("key %d: morph %g and scale %g differ for one signal", k, pulse[k], scale[k])
		}
	}
	for _, c := range clicks {
		k := int(math.Round(c * fps))
		hit := -1
		for j := max(0, k-1); j <= min(len(scale)-1, k+1); j++ {
			if scale[j] == 1.5 {
				hit = j
			}
		}
		if hit < 0 {
			t.Fatalf("no key reaches 1.5 within one frame of the click at %gs: %v", c, scale[max(0, k-2):k+3])
		}
		// 0.15 s release: 10% of the pulse, 1.05, after 4.5 frames; strictly falling until then.
		for j := hit + 1; j <= hit+4; j++ {
			if scale[j] >= scale[j-1] {
				t.Errorf("pulse at frame %d does not fall: %v", hit, scale[hit:hit+5])
			}
		}
		if v := scale[hit+5]; v > 1.06 {
			t.Errorf("pulse 5 frames after the click %g, want under 1.06", v)
		}
	}
	if scale[0] != 1 {
		t.Errorf("first key %g, want the rest value 1", scale[0])
	}
	a0 := doc.Animations[animcore.FindAnimationIndex(doc, DefaultAudioClip)]
	if len(a0.Pointers) != 1 || a0.Pointers[0].Pointer != "/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength" || len(a0.Pointers[0].Times) != 75 {
		t.Fatalf("pointer channels %+v, want the emissive strength keyed 75 times", a0.Pointers)
	}
	for k, v := range a0.Pointers[0].Values {
		if v != scale[k] {
			t.Fatalf("key %d: emissive strength %g, scale %g", k, v, scale[k])
		}
	}
}

func TestBakeAudioEnvelopeGainAndRotation(t *testing.T) {
	a := audioAnalyze(t, audioTestSignal(2, sndBurst(440, 0.5, 0.5, 1.5)))
	out, rep, err := BakeAudio(audioTestGLB(t), a, AudioBakeOptions{Clip: "loud", FPS: 24, Signal: AudioSignalEnvelope, Targets: []string{"Speaker/rotation.z"}, Min: 0, Max: 90, Gain: 2})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Keys != 48 || rep.Targets[0].Max != 90 || rep.Targets[0].Min != 0 {
		t.Fatalf("report %+v", rep)
	}
	doc, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, qz := sndComponent(t, doc, "loud", 1, gltf.PathRotation, 2)
	// Gain 2 saturates the envelope past half its peak: the middle of the tone holds the full 90 degrees.
	if want := float32(math.Sin(math.Pi / 4)); math.Abs(float64(qz[24]-want)) > 1e-5 {
		t.Errorf("rotation z at 1 s %g, want sin(45 degrees) %g", qz[24], want)
	}
	if qz[0] != 0 {
		t.Errorf("rotation at rest %g, want 0", qz[0])
	}
}

func TestBakeAudioErrors(t *testing.T) {
	a := audioAnalyze(t, audioTestSignal(1, sndBurst(440, 0.5, 0.2, 0.8)))
	glb := audioTestGLB(t)
	base := AudioBakeOptions{FPS: 30, Signal: AudioSignalEnvelope, Max: 1, Gain: 1}
	for _, c := range []struct {
		name    string
		targets []string
		signal  string
		target  bool
	}{
		{"vector pointer", []string{"material:Glow.emissiveFactor"}, AudioSignalEnvelope, true},
		{"missing node", []string{"Nope/scale.y"}, AudioSignalEnvelope, true},
		{"missing morph", []string{"Body/morph:nope"}, AudioSignalEnvelope, true},
		{"missing material", []string{"material:Nope.emissiveStrength"}, AudioSignalEnvelope, true},
		{"unknown signal", []string{"Speaker/scale.y"}, "bass", false},
		{"no targets", nil, AudioSignalEnvelope, false},
	} {
		o := base
		o.Targets, o.Signal = c.targets, c.signal
		_, _, err := BakeAudio(glb, a, o)
		if err == nil || errors.Is(err, ErrSoundTarget) != c.target {
			t.Errorf("%s: err %v, target error %v", c.name, err, c.target)
		}
	}
	if _, err := AnalyzeAudio(nil, audioTestRate, audioTestOpts()); err == nil {
		t.Error("empty sound analysed")
	}
	bad := audioTestOpts()
	bad.HighHz = bad.LowHz
	if _, err := AnalyzeAudio([]float64{0}, audioTestRate, bad); err == nil {
		t.Error("low split at the high split accepted")
	}
}

func TestAnalyzeAudioDeterministic(t *testing.T) {
	_, f := audioClickTrack(100, 0.1, 5)
	pcm := sound.PCM{Samples: audioTestSignal(3.2, f), SampleRate: audioTestRate, Channels: 1}
	x, y := audioAnalyze(t, SoundMono(pcm)), audioAnalyze(t, SoundMono(pcm))
	for i := range x.Flux {
		if x.Flux[i] != y.Flux[i] || x.Envelope[i] != y.Envelope[i] || x.Low[i] != y.Low[i] {
			t.Fatalf("frame %d differs between runs", i)
		}
	}
}
