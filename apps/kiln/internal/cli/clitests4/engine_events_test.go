package clitests4

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
)

func TestClipEventsExportCLI(t *testing.T) {
	dir := clitest4.EngxRig(t)
	rig := filepath.Join(dir, "rig.glb")
	for _, engine := range animimport.Engines {
		out := filepath.Join(dir, "idle."+engine+animimport.EngineEventsExt(engine))
		code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", "idle", "-export", engine, "-o", out, "-json")
		var r clispatial.ClipResult
		clitest1.DecodeOne(t, stdout, &r)
		if code != clicore.ExitOK || r.Output != out {
			t.Fatalf("-export %s: exit %d %+v\n%s", engine, code, r, stderr)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for _, name := range []string{"footstep_l", "hit", "footstep_r"} {
			if !strings.Contains(text, name) {
				t.Errorf("%s output has no %s:\n%s", engine, name, text)
			}
		}
		switch engine {
		case animimport.EngineUnity:
			if !strings.Contains(text, "      - time: 0.25\n        functionName: footstep_l\n") || !strings.Contains(text, "        functionName: hit\n        data: heavy\n") {
				t.Errorf("unity events are not at their normalised times with the payload as data:\n%s", text)
			}
		case animimport.EngineUnreal:
			if len(r.Sidecars) != 1 || filepath.Ext(r.Sidecars[0]) != ".py" {
				t.Fatalf("unreal sidecars %v, want the editor script", r.Sidecars)
			}
			if _, err := os.Stat(r.Sidecars[0]); err != nil {
				t.Fatal(err)
			}
		case animimport.EngineGodot:
			if !strings.Contains(text, `"times": PackedFloat32Array(0.25, 0.5, 0.75)`) {
				t.Errorf("godot method track is not keyed at the events' seconds:\n%s", text)
			}
		}
	}

	code, _, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-export", "godot")
	if code != clicore.ExitOK {
		t.Fatalf("-export without -o: exit %d\n%s", code, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "rig.events.tres")); err != nil {
		t.Fatalf("default output: %v", err)
	}
	for _, args := range [][]string{
		{"-export", "maya"},
		{"-export", "unity", "-o", filepath.Join(dir, "x.json")},
		{"-export", "unity", "-add", "0.1:x"},
		{"-curves", "motion.json", "-clip", "idle"},
	} {
		if code, _, _ := clitest1.RunCapture(t, append([]string{"clip", "events", rig}, args...)...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want a usage error", args, code)
		}
	}
}

func TestClipEventsExportRootMotionCurves(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")
	motion := filepath.Join(dir, "walk.motion.json")
	if code, _, stderr := clitest1.RunCapture(t, "rootmotion", rig, "-clip", "walk", "-mode", "curve", "-curve", motion); code != clicore.ExitOK {
		t.Fatalf("rootmotion -curve: exit %d\n%s", code, stderr)
	}
	out := filepath.Join(dir, "walk.events.unreal.json")
	if code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-export", "unreal", "-curves", motion, "-o", out); code != clicore.ExitOK {
		t.Fatalf("-export unreal -curves: exit %d\n%s\n%s", code, stdout, stderr)
	}
	var side struct {
		Sequences []struct {
			Name     string            `json:"name"`
			Notifies []json.RawMessage `json:"notifies"`
			Curves   []struct {
				Name   string    `json:"name"`
				Times  []float64 `json:"times"`
				Values []float64 `json:"values"`
			} `json:"curves"`
		} `json:"sequences"`
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &side); err != nil {
		t.Fatal(err)
	}
	if len(side.Sequences) != 1 || side.Sequences[0].Name != "walk" || len(side.Sequences[0].Notifies) < 2 {
		t.Fatalf("sequences %s, want walk with its footsteps", raw)
	}
	curves := side.Sequences[0].Curves
	if len(curves) != 4 || curves[2].Name != "root_speed_xz" || len(curves[2].Times) < 2 || len(curves[2].Times) != len(curves[2].Values) || curves[2].Times[0] != 0 {
		t.Fatalf("curves %+v, want the four root motion curves from 0 s", curves)
	}
}

func TestExportEventsSidecar(t *testing.T) {
	dir := clitest4.EngxRig(t)
	sc := filepath.Join(dir, "skinned.scene.yaml")
	for _, ext := range []string{".glb", ".fbx"} {
		plain := filepath.Join(dir, "plain", "hero"+ext)
		with := filepath.Join(dir, "with", "hero"+ext)
		if code, _, stderr := clitest1.RunCapture(t, "export", sc, "-o", plain); code != clicore.ExitOK {
			t.Fatalf("export %s: exit %d\n%s", ext, code, stderr)
		}
		if ext == ".glb" {
			// The model's clip events travel with its clips into the exported .glb.
			if raw, _ := os.ReadFile(plain); !bytes.Contains(raw, []byte(`"name":"footstep_l"`)) {
				t.Errorf("the exported .glb drops the idle's events")
			}
		}
		for _, engine := range animimport.Engines {
			code, stdout, stderr := clitest1.RunCapture(t, "export", sc, "-o", with, "-events-sidecar", engine, "-json")
			var r clibakemaps.ExportResult
			clitest1.DecodeOne(t, stdout, &r)
			if code != clicore.ExitOK {
				t.Fatalf("export %s -events-sidecar %s: exit %d %s\n%s", ext, engine, code, r.Error, stderr)
			}
			a, _ := os.ReadFile(plain)
			b, _ := os.ReadFile(with)
			if len(a) == 0 || !bytes.Equal(a, b) {
				t.Fatalf("%s: -events-sidecar %s changed the model (%d vs %d bytes)", ext, engine, len(a), len(b))
			}
			side := clicore.EngineEventsPath(with, engine)
			if !strings.Contains(strings.Join(r.Sidecars, ","), side) {
				t.Fatalf("sidecars %v, want %s", r.Sidecars, side)
			}
			raw, err := os.ReadFile(side)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(raw), "footstep_l") || !strings.Contains(string(raw), "idle") {
				t.Errorf("%s sidecar for %s lacks the idle's events:\n%s", engine, ext, raw)
			}
		}
	}
	if code, _, _ := clitest1.RunCapture(t, "export", sc, "-o", filepath.Join(dir, "hero.obj"), "-events-sidecar", "unity"); code != clicore.ExitUsage {
		t.Errorf("-events-sidecar on .obj: exit %d, want a usage error", code)
	}
}
