package animconstraints

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"go.yaml.in/yaml/v3"
)

func engsClips() []animimport.EngineClip {
	clips := engvClips()
	clips[0].Sync = animimport.SyncFromPlants(clips[0].Duration, []float64{0.3}, []float64{0.9})
	clips[0].Sync.Group = "locomotion"
	return clips
}

func TestEngineSyncMarkers(t *testing.T) {
	o := animimport.EngineEventsOptions{Model: "hero.fbx", FPS: 30}
	encode := func(engine string) []byte {
		t.Helper()
		raw, err := animimport.EncodeEngineEvents(engine, engsClips(), o)
		if err != nil {
			t.Fatal(err)
		}
		again, err := animimport.EncodeEngineEvents(engine, engsClips(), o)
		if err != nil || !bytes.Equal(raw, again) {
			t.Fatalf("%s output is not deterministic (err %v)", engine, err)
		}
		plain, err := animimport.EncodeEngineEvents(engine, engvClips(), o)
		if err != nil || bytes.Equal(raw, plain) {
			t.Fatalf("%s output ignores sync markers (err %v)", engine, err)
		}
		return raw
	}

	t.Run(animimport.EngineUnreal, func(t *testing.T) {
		var side struct {
			Sequences []struct {
				Name        string `json:"name"`
				SyncGroup   string `json:"sync_group"`
				Notifies    []struct{ Name string }
				SyncMarkers []struct {
					Name  string  `json:"name"`
					Time  float64 `json:"time"`
					Track string  `json:"track"`
					Phase float64 `json:"phase"`
				} `json:"sync_markers"`
			} `json:"sequences"`
		}
		if err := json.Unmarshal(encode(animimport.EngineUnreal), &side); err != nil {
			t.Fatal(err)
		}
		s := side.Sequences[0]
		if s.Name != "walk" || s.SyncGroup != "locomotion" || len(s.Notifies) != 3 || len(s.SyncMarkers) != 2 {
			t.Fatalf("sequence %+v: want walk's three notifies and two sync markers in group locomotion", s)
		}
		if m := s.SyncMarkers[1]; m.Name != animimport.SyncMarkerRight || m.Time != 0.9 || m.Phase != 0.5 || m.Track != animimport.UnrealSyncTrack {
			t.Errorf("second marker %+v, want %s at 0.9 s, phase 0.5, on %s", m, animimport.SyncMarkerRight, animimport.UnrealSyncTrack)
		}
		script := string(animimport.UnrealImportScript())
		for _, call := range []string{"add_animation_sync_marker(seq, m[\"name\"], float(m[\"time\"]), m[\"track\"])", "remove_animation_sync_markers_by_track(seq, track)", "entry.get(\"sync_markers\", [])"} {
			if !strings.Contains(script, call) {
				t.Errorf("the editor script does not call %s", call)
			}
		}
	})

	t.Run(animimport.EngineUnity, func(t *testing.T) {
		var meta struct {
			ModelImporter struct {
				Animations struct {
					ClipAnimations []struct {
						Events []struct {
							Time           float64 `yaml:"time"`
							FunctionName   string  `yaml:"functionName"`
							Data           string  `yaml:"data"`
							FloatParameter float64 `yaml:"floatParameter"`
						} `yaml:"events"`
					} `yaml:"clipAnimations"`
				} `yaml:"animations"`
			} `yaml:"ModelImporter"`
		}
		if err := yaml.Unmarshal(encode(animimport.EngineUnity), &meta); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range meta.ModelImporter.Animations.ClipAnimations[0].Events {
			got = append(got, e.FunctionName)
			if e.FunctionName == animimport.SyncMarkerRight && (e.FloatParameter != 0.5 || e.Data != "locomotion" || e.Time != 0.75) {
				t.Errorf("right marker %+v, want phase 0.5 in group locomotion at 0.75 of the clip", e)
			}
		}
		if strings.Join(got, ",") != "foot_plant_l,footstep_l,hit,foot_plant_r,footstep_r" {
			t.Errorf("events %v, want the markers among the events in time order", got)
		}
	})

	t.Run(animimport.EngineGodot, func(t *testing.T) {
		text := string(encode(animimport.EngineGodot))
		for _, line := range []string{
			`metadata/sync_group = "locomotion"`,
			`metadata/sync_period = 1.2`,
			`metadata/sync_markers = [{"name": "foot_plant_l", "phase": 0.0, "time": 0.3}, {"name": "foot_plant_r", "phase": 0.5, "time": 0.9}]`,
		} {
			if !strings.Contains(text, line+"\n") {
				t.Errorf("no %s in:\n%s", line, text)
			}
		}
	})
}
