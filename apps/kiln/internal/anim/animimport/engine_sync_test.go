package animimport

import (
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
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
			s := SyncFromPlants(tc.dur, tc.left, tc.right)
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
	if s := SyncFromPlants(1, nil, nil); s != nil {
		t.Errorf("a clip without plants got %+v", s)
	}
}

// TestDetectSyncMarkersWalkRun phases the test rig's walk and its run, a faster copy, alike: each foot once per cycle at the plant -auto-footsteps finds, the right half a cycle after the left.
func TestDetectSyncMarkersWalkRun(t *testing.T) {
	doc := makeEventBlendTestDoc(t)
	var rightPhase []float64
	for _, name := range []string{"walk", "run"} {
		ai := animcore.FindAnimationIndex(doc, name)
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
	if s, err := DetectSyncMarkers(doc, animcore.FindAnimationIndex(doc, "idle"), 30, nil, nil); err != nil || s != nil {
		t.Errorf("idle: sync %+v, err %v, want none", s, err)
	}
}
