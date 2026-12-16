package cli

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/anim3d"
	"github.com/nsgo-dev/game/pkg/gltf"
)

// cevrEvents returns the clip events NSGo Game reads from clip in path, by name.
func cevrEvents(t *testing.T, path, clip string) map[string][]float64 {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	ai := -1
	for i, a := range doc.Animations {
		if a.Name == clip {
			ai = i
		}
	}
	if ai < 0 {
		t.Fatalf("%s has no clip %q", path, clip)
	}
	c, err := anim3d.ClipFromGLTF(doc, ai)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]float64{}
	for _, e := range c.Events {
		out[e.Name] = append(out[e.Name], float64(e.Time))
	}
	return out
}

func cevrEdit(t *testing.T, args ...string) clipResult {
	t.Helper()
	code, stdout, stderr := runCapture(t, append([]string{"clip", "events", "-json"}, args...)...)
	var r clipResult
	decodeOne(t, stdout, &r)
	if code != ExitOK || r.Events == nil {
		t.Fatalf("clip events %v: exit %d %s\n%s", args, code, r.Error, stderr)
	}
	return r
}

func cevrNear(t *testing.T, what string, got []float64, want ...float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: got %v, want %v", what, got, want)
	}
	for i := range want {
		if math.Abs(got[i]-want[i]) > 1e-4 {
			t.Fatalf("%s: got %v, want %v", what, got, want)
		}
	}
}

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
	dir := clipRig(t)
	clipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	marked := filepath.Join(dir, "marked.glb")

	r := cevrEdit(t, "-clip", "walk", "-clear", "-add", "0.42:footstep_l,30f:hit:heavy", "-o", marked, rig)
	if r.Events.Added != 2 || r.Events.Removed != 2 || len(r.Events.Events) != 2 || r.Events.Events[1].Payload != "heavy" {
		t.Fatalf("add report: %+v", r.Events)
	}
	ev := cevrEvents(t, marked, "walk")
	cevrNear(t, "footstep_l", ev["footstep_l"], 0.42)
	cevrNear(t, "hit", ev["hit"], 1.0)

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
		if code, _, stderr := runCapture(t, append(tc.args, "-o", out)...); code != ExitOK {
			t.Fatalf("%v: %s", tc.args, stderr)
		}
		ev := cevrEvents(t, out, tc.clip)
		cevrNear(t, tc.args[0]+" footstep_l", ev["footstep_l"], tc.steps...)
		cevrNear(t, tc.args[0]+" hit", ev["hit"], tc.hits...)
	}
}

// circularGap is the distance between two times on a loop of length dur.
func circularGap(a, b, dur float64) float64 {
	d := math.Mod(math.Abs(a-b), dur)
	return min(d, dur-d)
}

func TestClipEventsAutoFootstepsMatchWalk(t *testing.T) {
	dir := clipRig(t)
	clipRun(t, dir, "walk")
	clipRun(t, dir, "walk", "-in-place", "-name", "walk_ip")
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
		for _, e := range cevrEdit(t, "-clip", tc.clip, rig).Events.Events {
			truth[map[string]string{"left": "footstep_l", "right": "footstep_r"}[e.Payload]] = e.Time
		}
		out := filepath.Join(dir, tc.clip+"_auto.glb")
		r := cevrEdit(t, append(append([]string{"-clip", tc.clip, "-clear", "-auto-footsteps", "-o", out}, tc.args...), rig)...)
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
	if code, _, _ := runCapture(t, "clip", "events", "-clip", "walk", "-feet", "foot_l", "-o", filepath.Join(dir, "x.glb"), rig); code != ExitUsage {
		t.Fatal("-feet without -auto-footsteps should be a usage error")
	}
}
