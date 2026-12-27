package clitests6

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// keepEventsClips reads the clips of the .glb at path with their events.
func keepEventsClips(t *testing.T, path string) []animimport.EngineClip {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	model, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load %s: %v", path, err)
	}
	clips, err := animimport.EngineClipsFromGLTF(model)
	if err != nil {
		t.Fatalf("clips of %s: %v", path, err)
	}
	return clips
}

// TestModelRewritesKeepClipEvents checks that commands which rewrite a model through scene.ModelClips keep its clips' events, write nothing new for a model without events, and write the same bytes on every run.
func TestModelRewritesKeepClipEvents(t *testing.T) {
	withDir := clitest4.EngxRig(t)
	with := filepath.Join(withDir, "rig.glb")
	plainDir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, plainDir, "idle", "-duration", "1")
	plain := filepath.Join(plainDir, "rig.glb")

	idle := func(t *testing.T, clips []animimport.EngineClip) animimport.EngineClip {
		t.Helper()
		i := slices.IndexFunc(clips, func(c animimport.EngineClip) bool { return c.Name == "idle" })
		if i < 0 {
			t.Fatalf("no idle clip among %d clips", len(clips))
		}
		return clips[i]
	}
	want := idle(t, keepEventsClips(t, with)).Events
	if len(want) != 3 {
		t.Fatalf("fixture idle has %d events, want 3", len(want))
	}

	cases := []struct {
		name string
		// args runs the command on in, writing the .glb to check at out; dir is a scratch directory.
		args func(in, out, dir string) []string
	}{
		{"mesh", func(in, out, _ string) []string { return []string{"mesh", in, "-twist", "y:20", "-o", out} }},
		{"bend", func(in, out, _ string) []string {
			return []string{"bend", in, "-mode", "bend", "-axis", "y", "-angle", "20", "-o", out}
		}},
		{"vcolor", func(in, out, _ string) []string { return []string{"vcolor", in, "-bake", "dirty", "-o", out} }},
		{"glbopt", func(in, out, _ string) []string { return []string{"glbopt", in, "-o", out} }},
		{"lodgen", func(in, out, dir string) []string {
			return []string{"lodgen", in, "-ratios", "1,0.5", "-o", out, "-out-dir", filepath.Join(dir, "lods")}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := func(in, tag string) []byte {
				t.Helper()
				dir := filepath.Join(t.TempDir(), tag)
				out := filepath.Join(dir, "out.glb")
				args := tc.args(in, out, dir)
				if code, stdout, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
					t.Fatalf("%v: exit %d\n%s\n%s", args, code, stdout, stderr)
				}
				raw, err := os.ReadFile(out)
				if err != nil {
					t.Fatal(err)
				}
				return raw
			}

			a, b := run(with, "with-a"), run(with, "with-b")
			if !bytes.Equal(a, b) {
				t.Error("two runs on a model with clip events differ")
			}
			path := filepath.Join(t.TempDir(), "check.glb")
			if err := os.WriteFile(path, a, 0o644); err != nil {
				t.Fatal(err)
			}
			got := idle(t, keepEventsClips(t, path)).Events
			if len(got) != len(want) {
				t.Fatalf("idle keeps %d events, want %d: %+v", len(got), len(want), got)
			}
			for i := range want {
				if got[i].Name != want[i].Name || got[i].Time != want[i].Time || got[i].Payload != want[i].Payload {
					t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
				}
			}

			p, q := run(plain, "plain-a"), run(plain, "plain-b")
			if !bytes.Equal(p, q) {
				t.Error("two runs on a model without clip events differ")
			}
			if bytes.Contains(p, []byte(`"nsgo_events"`)) || bytes.Contains(p, []byte(`"events"`)) {
				t.Error("a model without clip events gains an events key")
			}
		})
	}
}

// TestSimBonesKeepsClipEvents checks that simbones, which turns a morph clip into a skinned clip of the same name and time base, keeps the clip's events.
func TestSimBonesKeepsClipEvents(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "flag.glb")
	baked := filepath.Join(dir, "flag-cloth.glb")
	clitest1.WriteClothSheetTestGLB(t, in, false)
	if code, _, stderr := clitest1.RunCapture(t, "clothsim", in, "-animate", "-pin", "left", "-wind", "2,0,0", "-frames", "12", "-fps", "24", "-warmup", "6", "-seed", "3", "-o", baked); code != clicore.ExitOK {
		t.Fatalf("clothsim: exit %d\n%s", code, stderr)
	}
	clips := keepEventsClips(t, baked)
	if len(clips) != 1 {
		t.Fatalf("clothsim wrote %d clips, want 1", len(clips))
	}
	name := clips[0].Name
	if code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", baked, "-clip", name, "-add", "0.1:a,0.2:b:p,0.3:c", "-o", baked, "-json"); code != clicore.ExitOK {
		t.Fatalf("clip events -add: exit %d\n%s\n%s", code, stdout, stderr)
	}
	want := keepEventsClips(t, baked)[0].Events
	if len(want) != 3 {
		t.Fatalf("baked clip has %d events, want 3", len(want))
	}

	out := filepath.Join(dir, "bones.glb")
	if code, stdout, stderr := clitest1.RunCapture(t, "simbones", baked, "-bones", "6", "-influences", "3", "-fps", "24", "-o", out); code != clicore.ExitOK {
		t.Fatalf("simbones: exit %d\n%s\n%s", code, stdout, stderr)
	}
	got := keepEventsClips(t, out)
	if len(got) != 1 || got[0].Name != name {
		t.Fatalf("simbones wrote clips %+v, want one named %q", got, name)
	}
	if len(got[0].Events) != len(want) {
		t.Fatalf("simbones keeps %d events, want %d", len(got[0].Events), len(want))
	}
	for i := range want {
		if got[0].Events[i].Name != want[i].Name || got[0].Events[i].Time != want[i].Time || got[0].Events[i].Payload != want[i].Payload {
			t.Errorf("event %d = %+v, want %+v", i, got[0].Events[i], want[i])
		}
	}
}
