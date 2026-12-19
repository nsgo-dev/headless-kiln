package clitests1

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// asplMarkedGLB writes the 3 s split fixture with events as the take's markers.
func asplMarkedGLB(t *testing.T, dir string, events ...scenecore2.GLBClipEvent) string {
	t.Helper()
	plain := filepath.Join(dir, "plain.glb")
	clitest1.AsplWriteTestGLB(t, plain)
	glb, err := os.ReadFile(plain)
	if err != nil {
		t.Fatal(err)
	}
	marked, err := animimport.SetClipEventsGLB(glb, 0, events)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "marked.glb")
	if err := os.WriteFile(path, marked, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

type asplMarkerClip struct {
	Name      string  `json:"name"`
	Start     float64 `json:"start"`
	End       float64 `json:"end"`
	Keyframes int     `json:"keyframes"`
}

func asplRunMarkers(t *testing.T, in, out string, args ...string) []asplMarkerClip {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"animsplit", in, "-o", out, "-json"}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("animsplit %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var r struct {
		Clips []asplMarkerClip `json:"clips"`
	}
	clitest1.DecodeOne(t, stdout, &r)
	return r.Clips
}

type asplWant struct {
	name       string
	start, end float64
	keys       int
}

func asplCheckClips(t *testing.T, got []asplMarkerClip, want []asplWant) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("got %d clips %+v, want %d", len(got), got, len(want))
	}
	for i, w := range want {
		g := got[i]
		if g.Name != w.name || math.Abs(g.Start-w.start) > 1e-6 || math.Abs(g.End-w.end) > 1e-6 || g.Keyframes != w.keys {
			t.Fatalf("clip %d = %+v, want %+v", i, g, w)
		}
	}
}

func TestAnimSplitMarkersStart(t *testing.T) {
	dir := t.TempDir()
	in := asplMarkedGLB(t, dir,
		scenecore2.GLBClipEvent{Time: 0, Name: "idle_start"},
		scenecore2.GLBClipEvent{Time: 0.5, Name: "walk_start"},
		scenecore2.GLBClipEvent{Time: 1.25, Name: "footstep_l"},
		scenecore2.GLBClipEvent{Time: 1.5, Name: "run_start"},
		scenecore2.GLBClipEvent{Time: 2.25, Name: "jump_start"},
	)
	out := filepath.Join(dir, "start.glb")
	clips := asplRunMarkers(t, in, out, "-markers", "start", "-marker-names", "idle_start,walk_start,run_start,jump_start")
	// Keys at 1 s and 2 s sit inside walk and run, so those clips gain an interior key.
	asplCheckClips(t, clips, []asplWant{
		{"idle_start", 0, 0.5, 2},
		{"walk_start", 0.5, 1.5, 3},
		{"run_start", 1.5, 2.25, 3},
		{"jump_start", 2.25, 3, 2},
	})

	// The footstep is not a cut, so it moves with walk, rebased to the clip's start.
	clitest1.CevrNear(t, "walk footstep_l", clitest1.CevrEvents(t, out, "walk_start")["footstep_l"], 0.75)
	clitest1.CevrNear(t, "run marker", clitest1.CevrEvents(t, out, "run_start")["run_start"], 0)
	if ev := clitest1.CevrEvents(t, out, "idle_start"); len(ev["walk_start"]) != 0 {
		t.Fatalf("idle kept the marker that starts walk: %v", ev)
	}

	// Without -marker-names every event is a cut.
	all := asplRunMarkers(t, in, filepath.Join(dir, "all.glb"), "-markers", "start")
	if len(all) != 5 || all[2].Name != "footstep_l" {
		t.Fatalf("every marker should start a clip: %+v", all)
	}

	// The same input splits to the same bytes.
	again := filepath.Join(dir, "again.glb")
	asplRunMarkers(t, in, again, "-markers", "start", "-marker-names", "idle_start,walk_start,run_start,jump_start")
	a, _ := os.ReadFile(out)
	b, _ := os.ReadFile(again)
	if !bytes.Equal(a, b) {
		t.Fatal("animsplit -markers is not deterministic")
	}
}

func TestAnimSplitMarkersLastKeyEndsTake(t *testing.T) {
	dir := t.TempDir()
	in := asplMarkedGLB(t, dir,
		scenecore2.GLBClipEvent{Time: 1, Name: "idle"},
		scenecore2.GLBClipEvent{Time: 2, Name: "walk"},
		scenecore2.GLBClipEvent{Time: 3, Name: "end"},
	)
	clips := asplRunMarkers(t, in, filepath.Join(dir, "out.glb"), "-markers", "start")
	asplCheckClips(t, clips, []asplWant{{"idle", 1, 2, 2}, {"walk", 2, 3, 2}})
}

func TestAnimSplitMarkersPairs(t *testing.T) {
	dir := t.TempDir()
	in := asplMarkedGLB(t, dir,
		scenecore2.GLBClipEvent{Time: 0.25, Name: "idle_start"},
		scenecore2.GLBClipEvent{Time: 0.75, Name: "idle_end"},
		scenecore2.GLBClipEvent{Time: 1.25, Name: "attack_start"},
		scenecore2.GLBClipEvent{Time: 1.5, Name: "hit", Payload: "heavy"},
		scenecore2.GLBClipEvent{Time: 2.5, Name: "attack_end"},
		scenecore2.GLBClipEvent{Time: 2.75, Name: "footstep_r"},
	)
	out := filepath.Join(dir, "pairs.glb")
	clips := asplRunMarkers(t, in, out, "-markers", "pairs")
	asplCheckClips(t, clips, []asplWant{
		{"idle", 0.25, 0.75, 2},
		{"attack", 1.25, 2.5, 3},
	})

	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("gaps should be skipped, got %d animations", len(doc.Animations))
	}
	ev := clitest1.CevrEvents(t, out, "attack")
	clitest1.CevrNear(t, "attack_start", ev["attack_start"], 0)
	clitest1.CevrNear(t, "hit", ev["hit"], 0.25)
	clitest1.CevrNear(t, "attack_end", ev["attack_end"], 1.25)
	if len(ev["footstep_r"]) != 0 {
		t.Fatalf("an event in a gap landed in attack: %v", ev)
	}
	var extras map[string]json.RawMessage
	if err := json.Unmarshal(doc.Animations[1].Extras, &extras); err != nil || !bytes.Contains(extras["events"], []byte(`"payload":"heavy"`)) {
		t.Fatalf("hit lost its payload: %s", doc.Animations[1].Extras)
	}

	// -marker-names picks pairs by clip name.
	only := asplRunMarkers(t, in, filepath.Join(dir, "only.glb"), "-markers", "pairs", "-marker-names", "attack")
	asplCheckClips(t, only, []asplWant{{"attack", 1.25, 2.5, 3}})
}

func TestAnimSplitMarkersUsageErrors(t *testing.T) {
	dir := t.TempDir()
	in := asplMarkedGLB(t, dir,
		scenecore2.GLBClipEvent{Time: 0.5, Name: "walk_start"},
		scenecore2.GLBClipEvent{Time: 1, Name: "walk_end"},
		scenecore2.GLBClipEvent{Time: 1.5, Name: "run_start"},
		scenecore2.GLBClipEvent{Time: 2, Name: "kick_end"},
	)
	plain := filepath.Join(dir, "plain.glb")
	out := filepath.Join(dir, "out.glb")
	for _, args := range [][]string{
		{"-markers", "start", "-marker-names", "missing"},
		{"-markers", "pairs", "-marker-names", "walk,missing"},
		{"-markers", "pairs"},                          // run_start has no run_end
		{"-markers", "pairs", "-marker-names", "kick"}, // kick_end has no kick_start
		{"-markers", "sideways"},                       // unknown convention
		{"-markers", "start", "-ranges", "a:0-1"},      // exclusive
		{"-ranges", "a:0-1", "-marker-names", "walk"},  // needs -markers
		{"-markers", "start", "-clip", "nope"},         // unknown clip
	} {
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"animsplit", in, "-o", out}, args...)...)
		if code != clicore.ExitUsage {
			t.Errorf("animsplit %v = %d, want ExitUsage\n%s%s", args, code, stdout, stderr)
		}
	}
	clitest1.AsplWriteTestGLB(t, plain)
	if code, _, stderr := clitest1.RunCapture(t, "animsplit", plain, "-o", out, "-markers", "start"); code != clicore.ExitUsage {
		t.Errorf("a clip without markers = %d, want ExitUsage\n%s", code, stderr)
	}
}
