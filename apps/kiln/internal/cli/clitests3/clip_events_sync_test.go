package clitests3

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

type syncSidecar struct {
	Sequences []struct {
		Name        string `json:"name"`
		Length      float64
		SyncGroup   string `json:"sync_group"`
		SyncMarkers []struct {
			Name  string  `json:"name"`
			Time  float64 `json:"time"`
			Phase float64 `json:"phase"`
		} `json:"sync_markers"`
	} `json:"sequences"`
}

// TestClipEventsSyncMarkers exports the template rig's generated walk and run, one of them two cycles long, with sync markers: each foot once per cycle at the plant -auto-footsteps finds, and the feet at the same phases in both.
func TestClipEventsSyncMarkers(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cycles", "2")
	clitest3.ClipRun(t, dir, "run")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	rig := filepath.Join(dir, "rig.glb")

	out := filepath.Join(dir, "rig.events.unreal.json")
	code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-export", "unreal", "-sync-markers", "-sync-group", "locomotion", "-o", out, "-json")
	var res clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &res)
	if code != clicore.ExitOK {
		t.Fatalf("export: exit %d %s\n%s", code, res.Error, stderr)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var side syncSidecar
	if err := json.Unmarshal(raw, &side); err != nil {
		t.Fatal(err)
	}
	cycles := map[string]int{"walk": 2, "run": 1}
	phase := map[string]float64{}
	total := 0
	for _, s := range side.Sequences {
		if s.Name == "idle" && len(s.SyncMarkers) > 0 {
			t.Errorf("idle has sync markers %+v", s.SyncMarkers)
		}
		n, ok := cycles[s.Name]
		if !ok {
			continue
		}
		delete(cycles, s.Name)
		if s.SyncGroup != "locomotion" {
			t.Errorf("%s: sync group %q, want locomotion", s.Name, s.SyncGroup)
		}
		// The plants -auto-footsteps detects are the frames the markers sit on.
		code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", s.Name, "-clear", "-auto-footsteps", "-o", filepath.Join(dir, s.Name+".steps.glb"), "-json")
		var steps clispatial.ClipResult
		clitest1.DecodeOne(t, stdout, &steps)
		if code != clicore.ExitOK || steps.Events == nil {
			t.Fatalf("%s: auto-footsteps: exit %d %s\n%s", s.Name, code, steps.Error, stderr)
		}
		if len(s.SyncMarkers) != 2*n || len(steps.Events.Events) != 2*n {
			t.Fatalf("%s: markers %+v for footsteps %+v, want one per foot per cycle over %d cycles", s.Name, s.SyncMarkers, steps.Events.Events, n)
		}
		feet := map[string]int{}
		for i, m := range s.SyncMarkers {
			want := map[string]string{"footstep_l": animimport.SyncMarkerLeft, "footstep_r": animimport.SyncMarkerRight}[steps.Events.Events[i].Name]
			if m.Name != want || math.Abs(m.Time-steps.Events.Events[i].Time) > 1e-4 {
				t.Errorf("%s: marker %d is %+v, want %s at %g", s.Name, i, m, want, steps.Events.Events[i].Time)
			}
			if m.Phase < 0 || m.Phase >= 1 {
				t.Errorf("%s: marker %+v phase outside [0, 1)", s.Name, m)
			}
			feet[m.Name]++
			phase[s.Name+m.Name] = m.Phase
		}
		if feet[animimport.SyncMarkerLeft] != n || feet[animimport.SyncMarkerRight] != n {
			t.Errorf("%s: %v markers per foot, want %d each", s.Name, feet, n)
		}
		total += len(s.SyncMarkers)
	}
	if len(cycles) > 0 {
		t.Fatalf("no sequences for %v in %s", cycles, raw)
	}
	if res.SyncMarkers == nil || *res.SyncMarkers != total {
		t.Errorf("report counts %v sync markers, want %d", res.SyncMarkers, total)
	}
	for _, foot := range []string{animimport.SyncMarkerLeft, animimport.SyncMarkerRight} {
		if w, r := phase["walk"+foot], phase["run"+foot]; math.Abs(w-r) > 0.05 {
			t.Errorf("%s: walk phase %g, run phase %g, want them in phase", foot, w, r)
		}
	}
	if p := phase["walk"+animimport.SyncMarkerRight]; math.Abs(p-0.5) > 0.1 {
		t.Errorf("right plant at phase %g, want about half a cycle after the left", p)
	}

	script, err := os.ReadFile(strings.TrimSuffix(out, ".json") + ".py")
	if err != nil || !bytes.Contains(script, []byte("add_animation_sync_marker(")) {
		t.Errorf("the editor script beside the sidecar adds no sync markers (err %v)", err)
	}
	// The same rig exports the same bytes.
	code, _, stderr = clitest1.RunCapture(t, "clip", "events", rig, "-export", "unreal", "-sync-markers", "-sync-group", "locomotion", "-o", out+".again.json")
	again, err := os.ReadFile(out + ".again.json")
	if code != clicore.ExitOK || err != nil || !bytes.Equal(raw, again) {
		t.Errorf("second export differs (exit %d, err %v)\n%s", code, err, stderr)
	}

	for engine, want := range map[string]string{"unity": "functionName: foot_plant_r\n        data: locomotion\n", "godot": "metadata/sync_markers = [{\"name\": "} {
		path := clicore.EngineEventsPath(rig, engine)
		if code, _, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-export", engine, "-clip", "run", "-sync-markers", "-sync-group", "locomotion", "-o", path); code != clicore.ExitOK {
			t.Fatalf("%s: exit %d\n%s", engine, code, stderr)
		}
		if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), want) {
			t.Errorf("%s: no %q in\n%s", engine, want, b)
		}
	}

	for _, args := range [][]string{
		{"clip", "events", rig, "-export", "unreal", "-sync-group", "locomotion"},
		{"clip", "events", rig, "-export", "unreal", "-feet", "LeftFoot"},
		{"clip", "events", rig, "-clip", "walk", "-sync-markers", "-list"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage error", args, code)
		}
	}
}
