package anim

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"testing"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
	"go.yaml.in/yaml/v3"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

// engvClips is a walk with three events, one carrying a payload and Unity's parameters, and a curve, beside an idle with none.
func engvClips() []EngineClip {
	return []EngineClip{
		{
			Name:     "walk",
			Duration: 1.2,
			Events: []anim3d.ClipEvent{
				{Time: 0.9, Name: "footstep_r"},
				{Time: 0.3, Name: "footstep_l"},
				{Time: 0.6, Name: "hit", Payload: "heavy", Data: map[string]any{"float": 2.5, "int": 3, "track": "Combat"}},
			},
			Curves: []EngineCurve{{Name: "root_speed_xz", Times: []float64{0, 0.6, 1.2}, Values: []float64{1, 1.5, 1}}},
		},
		{Name: "idle", Duration: 2},
	}
}

func TestEngineEventsGolden(t *testing.T) {
	for _, engine := range Engines {
		t.Run(engine, func(t *testing.T) {
			o := EngineEventsOptions{Model: "hero.fbx", FPS: 30}
			got, err := EncodeEngineEvents(engine, engvClips(), o)
			if err != nil {
				t.Fatal(err)
			}
			again, err := EncodeEngineEvents(engine, engvClips(), o)
			if err != nil || !bytes.Equal(got, again) {
				t.Fatalf("output is not deterministic (err %v)", err)
			}
			path := filepath.Join("testdata", "golden", "engine_events."+engine+EngineEventsExt(engine))
			if *update {
				if err := os.WriteFile(path, got, 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s differs from the golden; run with -update after checking it:\n%s", engine, got)
			}
		})
	}
}

type engvEvent struct {
	name string
	time float64
}

// engvWant are the events engvGLB stores on its idle clip, which lasts one second.
var engvWant = []engvEvent{{"footstep_l", 0.25}, {"cast", 0.5}, {"footstep_r", 0.75}}

func engvGLB(t *testing.T) *gltf.Document {
	t.Helper()
	var events []scene.GLBClipEvent
	for _, e := range engvWant {
		events = append(events, scene.GLBClipEvent{Time: float32(e.time), Name: e.name})
	}
	glb, err := SetClipEventsGLB(ablnMakeTwoClipGLB(t), 0, events)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatal(err)
	}
	return doc
}

func engvCheck(t *testing.T, engine string, got []engvEvent) {
	t.Helper()
	if len(got) != len(engvWant) {
		t.Fatalf("%s: got events %v, want %v", engine, got, engvWant)
	}
	for i, w := range engvWant {
		if got[i].name != w.name || math.Abs(got[i].time-w.time) > 1e-6 {
			t.Errorf("%s: event %d is %v, want %v", engine, i, got[i], w)
		}
	}
}

func TestEngineEventsRoundTrip(t *testing.T) {
	doc := engvGLB(t)
	clips, err := EngineClipsFromGLTF(doc)
	if err != nil {
		t.Fatal(err)
	}
	if clips[0].Name != "idle" || clips[0].Duration != 1 {
		t.Fatalf("first clip is %q of %g s, want idle of 1 s", clips[0].Name, clips[0].Duration)
	}
	o := EngineEventsOptions{Model: "rig.glb", FPS: GLTFFrameRate(doc)}

	t.Run(EngineUnity, func(t *testing.T) {
		raw, err := EncodeEngineEvents(EngineUnity, clips, o)
		if err != nil {
			t.Fatal(err)
		}
		var meta struct {
			ModelImporter struct {
				Animations struct {
					ClipAnimations []struct {
						Name      string  `yaml:"name"`
						LastFrame float64 `yaml:"lastFrame"`
						Events    []struct {
							Time         float64 `yaml:"time"`
							FunctionName string  `yaml:"functionName"`
						} `yaml:"events"`
					} `yaml:"clipAnimations"`
				} `yaml:"animations"`
			} `yaml:"ModelImporter"`
		}
		if err := yaml.Unmarshal(raw, &meta); err != nil {
			t.Fatalf("%v\n%s", err, raw)
		}
		ca := meta.ModelImporter.Animations.ClipAnimations
		if len(ca) != len(doc.Animations) || ca[0].Name != "idle" {
			t.Fatalf("clipAnimations %+v, want every clip, idle first", ca)
		}
		var got []engvEvent
		for _, e := range ca[0].Events {
			// Unity stores times as a fraction of the clip, which lasts one second here.
			got = append(got, engvEvent{e.FunctionName, e.Time})
		}
		engvCheck(t, EngineUnity, got)
	})

	t.Run(EngineUnreal, func(t *testing.T) {
		raw, err := EncodeEngineEvents(EngineUnreal, clips, o)
		if err != nil {
			t.Fatal(err)
		}
		var side struct {
			Sequences []struct {
				Name     string  `json:"name"`
				Length   float64 `json:"length"`
				Notifies []struct {
					Name  string  `json:"name"`
					Time  float64 `json:"time"`
					Track string  `json:"track"`
				} `json:"notifies"`
			} `json:"sequences"`
		}
		if err := json.Unmarshal(raw, &side); err != nil {
			t.Fatal(err)
		}
		if len(side.Sequences) != 1 || side.Sequences[0].Name != "idle" || side.Sequences[0].Length != 1 {
			t.Fatalf("sequences %+v, want idle alone, the clip with events", side.Sequences)
		}
		var got []engvEvent
		for _, n := range side.Sequences[0].Notifies {
			if n.Track != unrealDefaultTrack {
				t.Errorf("notify %s on track %q, want %q", n.Name, n.Track, unrealDefaultTrack)
			}
			got = append(got, engvEvent{n.Name, n.Time})
		}
		engvCheck(t, EngineUnreal, got)
	})

	t.Run(EngineGodot, func(t *testing.T) {
		raw, err := EncodeEngineEvents(EngineGodot, clips, o)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !bytes.HasPrefix(raw, []byte(`[gd_resource type="AnimationLibrary" load_steps=2 format=3]`)) {
			t.Fatalf("not a one-animation library:\n%s", text)
		}
		times := regexp.MustCompile(`"times": PackedFloat32Array\(([^)]*)\)`).FindStringSubmatch(text)
		methods := regexp.MustCompile(`"method": &"([^"]+)"`).FindAllStringSubmatch(text, -1)
		if times == nil || len(methods) != len(engvWant) {
			t.Fatalf("no method track with %d keys:\n%s", len(engvWant), text)
		}
		var got []engvEvent
		for i, s := range regexp.MustCompile(`, `).Split(times[1], -1) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil {
				t.Fatal(err)
			}
			got = append(got, engvEvent{methods[i][1], v})
		}
		engvCheck(t, EngineGodot, got)
	})
}

func TestAttachRootMotionCurves(t *testing.T) {
	clips := engvClips()
	m := RootMotionCurveManifest{Clip: "idle", Samples: []RootMotionSample{
		{Time: 0.5, Vel: [3]float64{1, 0, 2}, SpeedXZ: 2.2, YawRateDegPerSec: 10},
		{Time: 1.5, Vel: [3]float64{3, 0, 4}, SpeedXZ: 5, YawRateDegPerSec: -10},
	}}
	if err := AttachRootMotionCurves(clips, []RootMotionCurveManifest{m}); err != nil {
		t.Fatal(err)
	}
	c := clips[1].Curves
	if len(c) != 4 || c[1].Name != "root_velocity_z" || c[1].Times[1] != 1 || c[1].Values[1] != 4 {
		t.Fatalf("curves %+v: want root_velocity_z keyed 4 at 1 s from the first sample", c)
	}
	if err := AttachRootMotionCurves(clips, []RootMotionCurveManifest{{Clip: "run"}}); err == nil {
		t.Fatal("a manifest for a missing clip was accepted")
	}
}
