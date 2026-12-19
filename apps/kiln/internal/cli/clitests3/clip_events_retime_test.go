package clitests3

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// cevrKeys returns the GLB's BIN chunk and its animations with extras removed, which an events edit must leave as they were.
func cevrKeys(t *testing.T, path string) ([]byte, string) {
	t.Helper()
	glb, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	jLen := int(binary.LittleEndian.Uint32(glb[12:16]))
	var root map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+jLen], &root); err != nil {
		t.Fatal(err)
	}
	var anims []map[string]json.RawMessage
	if err := json.Unmarshal(root["animations"], &anims); err != nil {
		t.Fatal(err)
	}
	for _, a := range anims {
		delete(a, "extras")
	}
	keys, _ := json.Marshal(anims)
	return glb[20+jLen:], string(keys)
}

func TestClipEventsKeepKeysAndRetime(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	marked := filepath.Join(dir, "marked.glb")

	r := clitest3.CevrEdit(t, "-clip", "walk", "-clear", "-add", "0.42:footstep_l,30f:hit:heavy", "-o", marked, rig)
	if r.Events.Added != 2 || r.Events.Removed != 2 || len(r.Events.Events) != 2 || r.Events.Events[1].Payload != "heavy" {
		t.Fatalf("add report: %+v", r.Events)
	}
	ev := clitest1.CevrEvents(t, marked, "walk")
	clitest1.CevrNear(t, "footstep_l", ev["footstep_l"], 0.42)
	clitest1.CevrNear(t, "hit", ev["hit"], 1.0)

	// Editing events in place rewrites only the clip's extras.
	binBefore, keysBefore := cevrKeys(t, rig)
	binAfter, keysAfter := cevrKeys(t, marked)
	if !bytes.Equal(binBefore, binAfter) || keysBefore != keysAfter {
		t.Fatal("clip events resampled the clip's keys while editing only its events")
	}

	// Events move with the keys under each retiming edit.
	dur := r.Events.Duration
	for _, tc := range []struct {
		args  []string
		clip  string
		steps []float64
		hits  []float64
	}{
		{[]string{"animtrim", marked, "-clip", "walk", "-start", "0.2", "-end", "0.9"}, "walk", []float64{0.22}, nil},
		{[]string{"animspeedscale", marked, "-clip", "walk", "-speed", "2"}, "walk", []float64{0.21}, []float64{0.5}},
		{[]string{"animspeed", marked, "-clip", "walk", "-speed", "0.5"}, "walk", []float64{0.84}, []float64{2.0}},
		{[]string{"animreverse", marked, "-clip", "walk"}, "walk", []float64{dur - 0.42}, []float64{dur - 1.0}},
		{[]string{"animreverse", marked, "-clip", "walk", "-pingpong", "-name", "walk"}, "walk", []float64{0.42, 2*dur - 0.42}, []float64{1.0, 2*dur - 1.0}},
		{[]string{"animconcat", marked, "-clips", "walk,walk", "-blend-sec", "0", "-name", "montage"}, "montage", []float64{0.42, dur + 0.42}, []float64{1.0, dur + 1.0}},
	} {
		out := filepath.Join(dir, tc.args[0]+".glb")
		if code, _, stderr := clitest1.RunCapture(t, append(tc.args, "-o", out)...); code != clicore.ExitOK {
			t.Fatalf("%v: %s", tc.args, stderr)
		}
		ev := clitest1.CevrEvents(t, out, tc.clip)
		clitest1.CevrNear(t, tc.args[0]+" footstep_l", ev["footstep_l"], tc.steps...)
		clitest1.CevrNear(t, tc.args[0]+" hit", ev["hit"], tc.hits...)
	}
}

// circularGap is the distance between two times on a loop of length dur.
func circularGap(a, b, dur float64) float64 {
	d := math.Mod(math.Abs(a-b), dur)
	return min(d, dur-d)
}

func TestClipEventsAutoFootstepsMatchWalk(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	clitest3.ClipRun(t, dir, "walk", "-in-place", "-name", "walk_ip")
	rig := filepath.Join(dir, "rig.glb")

	for _, tc := range []struct {
		clip string
		args []string
	}{
		{"walk", nil},
		{"walk_ip", nil},
		{"walk", []string{"-feet", "foot_l,foot_r"}},
		{"walk_ip", []string{"-feet", "foot_l,foot_r"}},
	} {
		// The generator's own footstep events are the truth the detector is held to.
		truth := map[string]float64{}
		for _, e := range clitest3.CevrEdit(t, "-clip", tc.clip, rig).Events.Events {
			truth[map[string]string{"left": "footstep_l", "right": "footstep_r"}[e.Payload]] = e.Time
		}
		out := filepath.Join(dir, tc.clip+"_auto.glb")
		r := clitest3.CevrEdit(t, append(append([]string{"-clip", tc.clip, "-clear", "-auto-footsteps", "-o", out}, tc.args...), rig)...)
		got := map[string][]float64{}
		for _, e := range r.Events.Events {
			got[e.Name] = append(got[e.Name], e.Time)
		}
		for name, want := range truth {
			if len(got[name]) != 1 {
				t.Fatalf("%s %v: want one %s near %.3f, got %v", tc.clip, tc.args, name, want, got[name])
			}
			if gap := circularGap(got[name][0], want, r.Events.Duration); gap > 0.1 {
				t.Fatalf("%s %v: %s at %.3f, generator steps at %.3f", tc.clip, tc.args, name, got[name][0], want)
			}
		}
		if len(got) != 2 {
			t.Fatalf("%s %v: unexpected events %v", tc.clip, tc.args, got)
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "clip", "events", "-clip", "walk", "-feet", "foot_l", "-o", filepath.Join(dir, "x.glb"), rig); code != clicore.ExitUsage {
		t.Fatal("-feet without -auto-footsteps should be a usage error")
	}
}
