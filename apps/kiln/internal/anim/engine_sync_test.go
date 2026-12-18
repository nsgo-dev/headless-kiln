package anim

import (
	"bytes"
	"encoding/json"
	"math"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

func TestSyncFromPlants(t *testing.T) {
	for _, tc := range []struct {
		name        string
		dur         float64
		left, right []float64
		want        []SyncMarker
	}{
		{"one cycle", 1, []float64{0.1}, []float64{0.6}, []SyncMarker{{SyncMarkerLeft, 0.1, 0}, {SyncMarkerRight, 0.6, 0.5}}},
		{"right first wraps", 1, []float64{0.6}, []float64{0.1}, []SyncMarker{{SyncMarkerRight, 0.1, 0.5}, {SyncMarkerLeft, 0.6, 0}}},
		{"two cycles", 2, []float64{0, 1}, []float64{0.4, 1.4}, []SyncMarker{{SyncMarkerLeft, 0, 0}, {SyncMarkerRight, 0.4, 0.4}, {SyncMarkerLeft, 1, 0}, {SyncMarkerRight, 1.4, 0.4}}},
		{"uneven cycles", 2, []float64{0, 0.9}, []float64{0.45, 1.45}, []SyncMarker{{SyncMarkerLeft, 0, 0}, {SyncMarkerRight, 0.45, 0.5}, {SyncMarkerLeft, 0.9, 0}, {SyncMarkerRight, 1.45, 0.5}}},
		{"right foot only", 1, nil, []float64{0.3}, []SyncMarker{{SyncMarkerRight, 0.3, 0.5}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s := syncFromPlants(tc.dur, tc.left, tc.right)
			if s == nil || len(s.Markers) != len(tc.want) {
				t.Fatalf("got %+v, want %v", s, tc.want)
			}
			for i, w := range tc.want {
				g := s.Markers[i]
				if g.Name != w.Name || math.Abs(g.Time-w.Time) > 1e-9 || math.Abs(g.Phase-w.Phase) > 1e-9 {
					t.Errorf("marker %d is %+v, want %+v", i, g, w)
				}
				if g.Phase < 0 || g.Phase >= 1 {
					t.Errorf("marker %d phase %g outside [0, 1)", i, g.Phase)
				}
			}
		})
	}
	if s := syncFromPlants(1, nil, nil); s != nil {
		t.Errorf("a clip without plants got %+v", s)
	}
}

// TestDetectSyncMarkersWalkRun phases the test rig's walk and its run, a faster copy, alike: each foot once per cycle at the plant -auto-footsteps finds, the right half a cycle after the left.
func TestDetectSyncMarkersWalkRun(t *testing.T) {
	doc := makeEventBlendTestDoc(t)
	var rightPhase []float64
	for _, name := range []string{"walk", "run"} {
		ai := findAnimationIndex(doc, name)
		s, err := DetectSyncMarkers(doc, ai, 30, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		steps, _, _, err := DetectFootsteps(doc, ai, 30, nil)
		if err != nil {
			t.Fatal(err)
		}
		if s == nil || len(s.Markers) != len(steps) || len(steps) != 2 {
			t.Fatalf("%s: sync %+v for footsteps %+v, want one marker per plant, one each foot", name, s, steps)
		}
		for i, m := range s.Markers {
			want := map[string]string{"footstep_l": SyncMarkerLeft, "footstep_r": SyncMarkerRight}[steps[i].Name]
			if m.Name != want || math.Abs(m.Time-float64(steps[i].Time)) > 1e-6 {
				t.Errorf("%s: marker %+v, want %s at %g", name, m, want, steps[i].Time)
			}
			if m.Name == SyncMarkerLeft && m.Phase != 0 {
				t.Errorf("%s: left plant at phase %g, want 0", name, m.Phase)
			}
			if m.Name == SyncMarkerRight {
				rightPhase = append(rightPhase, m.Phase)
			}
		}
	}
	if math.Abs(rightPhase[0]-rightPhase[1]) > 0.1 || math.Abs(rightPhase[0]-0.5) > 0.15 {
		t.Errorf("right plant phases walk %g, run %g: want both near 0.5", rightPhase[0], rightPhase[1])
	}
	if s, err := DetectSyncMarkers(doc, findAnimationIndex(doc, "idle"), 30, nil, nil); err != nil || s != nil {
		t.Errorf("idle: sync %+v, err %v, want none", s, err)
	}
}

func engsClips() []EngineClip {
	clips := engvClips()
	clips[0].Sync = syncFromPlants(clips[0].Duration, []float64{0.3}, []float64{0.9})
	clips[0].Sync.Group = "locomotion"
	return clips
}

func TestEngineSyncMarkers(t *testing.T) {
	o := EngineEventsOptions{Model: "hero.fbx", FPS: 30}
	encode := func(engine string) []byte {
		t.Helper()
		raw, err := EncodeEngineEvents(engine, engsClips(), o)
		if err != nil {
			t.Fatal(err)
		}
		again, err := EncodeEngineEvents(engine, engsClips(), o)
		if err != nil || !bytes.Equal(raw, again) {
			t.Fatalf("%s output is not deterministic (err %v)", engine, err)
		}
		plain, err := EncodeEngineEvents(engine, engvClips(), o)
		if err != nil || bytes.Equal(raw, plain) {
			t.Fatalf("%s output ignores sync markers (err %v)", engine, err)
		}
		return raw
	}

	t.Run(EngineUnreal, func(t *testing.T) {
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
		if err := json.Unmarshal(encode(EngineUnreal), &side); err != nil {
			t.Fatal(err)
		}
		s := side.Sequences[0]
		if s.Name != "walk" || s.SyncGroup != "locomotion" || len(s.Notifies) != 3 || len(s.SyncMarkers) != 2 {
			t.Fatalf("sequence %+v: want walk's three notifies and two sync markers in group locomotion", s)
		}
		if m := s.SyncMarkers[1]; m.Name != SyncMarkerRight || m.Time != 0.9 || m.Phase != 0.5 || m.Track != unrealSyncTrack {
			t.Errorf("second marker %+v, want %s at 0.9 s, phase 0.5, on %s", m, SyncMarkerRight, unrealSyncTrack)
		}
		script := string(UnrealImportScript())
		for _, call := range []string{"add_animation_sync_marker(seq, m[\"name\"], float(m[\"time\"]), m[\"track\"])", "remove_animation_sync_markers_by_track(seq, track)", "entry.get(\"sync_markers\", [])"} {
			if !strings.Contains(script, call) {
				t.Errorf("the editor script does not call %s", call)
			}
		}
	})

	t.Run(EngineUnity, func(t *testing.T) {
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
		if err := yaml.Unmarshal(encode(EngineUnity), &meta); err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, e := range meta.ModelImporter.Animations.ClipAnimations[0].Events {
			got = append(got, e.FunctionName)
			if e.FunctionName == SyncMarkerRight && (e.FloatParameter != 0.5 || e.Data != "locomotion" || e.Time != 0.75) {
				t.Errorf("right marker %+v, want phase 0.5 in group locomotion at 0.75 of the clip", e)
			}
		}
		if strings.Join(got, ",") != "foot_plant_l,footstep_l,hit,foot_plant_r,footstep_r" {
			t.Errorf("events %v, want the markers among the events in time order", got)
		}
	})

	t.Run(EngineGodot, func(t *testing.T) {
		text := string(encode(EngineGodot))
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
