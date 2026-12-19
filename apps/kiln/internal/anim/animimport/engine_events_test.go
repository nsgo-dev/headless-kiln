package animimport

import (
	"bytes"
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"go.yaml.in/yaml/v3"
)

type engvEvent struct {
	name string
	time float64
}

// engvWant are the events engvGLB stores on its idle clip, which lasts one second.
var engvWant = []engvEvent{{"footstep_l", 0.25}, {"cast", 0.5}, {"footstep_r", 0.75}}

func engvGLB(t *testing.T) *gltf.Document {
	t.Helper()
	var events []scenecore2.GLBClipEvent
	for _, e := range engvWant {
		events = append(events, scenecore2.GLBClipEvent{Time: float32(e.time), Name: e.name})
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
