package animconstraints

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
)

// engvClips is a walk with three events, one carrying a payload and Unity's parameters, and a curve, beside an idle with none.
func engvClips() []animimport.EngineClip {
	return []animimport.EngineClip{
		{
			Name:     "walk",
			Duration: 1.2,
			Events: []anim3d.ClipEvent{
				{Time: 0.9, Name: "footstep_r"},
				{Time: 0.3, Name: "footstep_l"},
				{Time: 0.6, Name: "hit", Payload: "heavy", Data: map[string]any{"float": 2.5, "int": 3, "track": "Combat"}},
			},
			Curves: []animimport.EngineCurve{{Name: "root_speed_xz", Times: []float64{0, 0.6, 1.2}, Values: []float64{1, 1.5, 1}}},
		},
		{Name: "idle", Duration: 2},
	}
}

func TestEngineEventsGolden(t *testing.T) {
	for _, engine := range animimport.Engines {
		t.Run(engine, func(t *testing.T) {
			o := animimport.EngineEventsOptions{Model: "hero.fbx", FPS: 30}
			got, err := animimport.EncodeEngineEvents(engine, engvClips(), o)
			if err != nil {
				t.Fatal(err)
			}
			again, err := animimport.EncodeEngineEvents(engine, engvClips(), o)
			if err != nil || !bytes.Equal(got, again) {
				t.Fatalf("output is not deterministic (err %v)", err)
			}
			path := filepath.Join("testdata", "golden", "engine_events."+engine+animimport.EngineEventsExt(engine))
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

func TestAttachRootMotionCurves(t *testing.T) {
	clips := engvClips()
	m := animrootmotion.RootMotionCurveManifest{Clip: "idle", Samples: []animrootmotion.RootMotionSample{
		{Time: 0.5, Vel: [3]float64{1, 0, 2}, SpeedXZ: 2.2, YawRateDegPerSec: 10},
		{Time: 1.5, Vel: [3]float64{3, 0, 4}, SpeedXZ: 5, YawRateDegPerSec: -10},
	}}
	if err := animimport.AttachRootMotionCurves(clips, []animrootmotion.RootMotionCurveManifest{m}); err != nil {
		t.Fatal(err)
	}
	c := clips[1].Curves
	if len(c) != 4 || c[1].Name != "root_velocity_z" || c[1].Times[1] != 1 || c[1].Values[1] != 4 {
		t.Fatalf("curves %+v: want root_velocity_z keyed 4 at 1 s from the first sample", c)
	}
	if err := animimport.AttachRootMotionCurves(clips, []animrootmotion.RootMotionCurveManifest{{Clip: "run"}}); err == nil {
		t.Fatal("a manifest for a missing clip was accepted")
	}
}
