package clitests5

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// sequenceCutscene is a wide shot that the close-up cuts away from at 1 s, the hero walking across and a door cue at 1.5 s.
const sequenceCutscene = `version: 2
kind: timeline
scene: shot.scene.yaml
length: 2s
tracks:
  - id: wide
    kind: camera
    clips:
      - {start: 0s, duration: 2s, action: shot, pos: [0, 2, 8], lookAt: [0, 0.5, 0], fov: 40}
  - id: close
    kind: camera
    clips:
      - {start: 1s, duration: 1s, action: move, fromPos: [2, 1, 3], toPos: [1, 1, 2], target: hero, focalLength: 50}
  - id: walk
    kind: actor
    target: hero
    clips:
      - {start: 0s, duration: 2s, action: move3d, fromPos: [0, 0.5, 0], toPos: [1, 0.5, 0]}
  - id: cues
    kind: signal
    markers:
      - {at: 1.5s, name: door_open, args: {speed: 2}}
`

// TestExportSequence exports the cutscene with each engine's sequence and checks the files, the cuts and the report, then the flags -sequence refuses.
func TestExportSequence(t *testing.T) {
	scenePath := clitest3.WriteShotScene(t)
	dir := filepath.Dir(scenePath)
	cut := filepath.Join(dir, "shot.cutscene.yaml")
	clitest2.WriteFile(t, cut, sequenceCutscene)
	wantCuts := []animimport.CameraCut{{Camera: "wide", Start: 0, End: 1}, {Camera: "close", Start: 1, End: 2}}
	for _, engine := range animimport.Engines {
		for _, ext := range []string{"glb", "fbx"} {
			out := filepath.Join(dir, engine, "shot."+ext)
			code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-fps", "4", "-sequence", engine, "-o", out, "-json")
			if code != clicore.ExitOK {
				t.Fatalf("%s .%s: exit %d\n%s\n%s", engine, ext, code, stdout, stderr)
			}
			var res clibakemaps.ExportResult
			clitest1.DecodeOne(t, stdout, &res)
			for _, d := range res.Diagnostics {
				if strings.Contains(d.Message, "cutscene_camera") {
					t.Errorf("%s .%s: %q, though the sequence writes the cameras", engine, ext, d.Message)
				}
			}
			rep := res.Sequence
			if rep == nil || rep.Engine != engine || !slices.Equal(rep.Cameras, []string{"wide", "close"}) || !slices.Equal(rep.Cuts, wantCuts) || rep.Bindings != 1 || rep.Events != 1 {
				t.Fatalf("%s .%s: sequence report %+v", engine, ext, rep)
			}
			for _, name := range animimport.SequenceFileNames("shot", engine) {
				p := filepath.Join(dir, engine, name)
				if !slices.Contains(res.Sidecars, p) {
					t.Errorf("%s .%s: sidecars %v leave out %s", engine, ext, res.Sidecars, name)
				}
				if _, err := os.Stat(p); err != nil {
					t.Error(err)
				}
			}
		}
	}

	godot, err := os.ReadFile(filepath.Join(dir, "godot", "shot.sequence.tscn"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`path="shot.fbx"`, `NodePath("Model/AnimationPlayer")`, `NodePath("close:current")`, `&"door_open"`, `[node name="wide" type="Camera3D" parent="."]`} {
		if !bytes.Contains(godot, []byte(want)) {
			t.Errorf("Godot scene has no %s", want)
		}
	}
	var unreal struct {
		Cameras []struct {
			Name string `json:"name"`
			Keys []struct {
				Time float64 `json:"time"`
			} `json:"keys"`
		} `json:"cameras"`
		Cuts     []animimport.CameraCut       `json:"cuts"`
		Bindings []animimport.SequenceBinding `json:"bindings"`
	}
	data, err := os.ReadFile(filepath.Join(dir, "unreal", "shot.sequence.unreal.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &unreal); err != nil {
		t.Fatal(err)
	}
	if len(unreal.Cameras) != 2 || len(unreal.Cameras[0].Keys) != 9 || !slices.Equal(unreal.Cuts, wantCuts) || len(unreal.Bindings) != 1 || !slices.Equal(unreal.Bindings[0].Objects, []string{"hero"}) {
		t.Errorf("Unreal description %+v, want two cameras keyed 9 times at 4 fps, the cuts and hero bound", unreal)
	}
	anim1, err := os.ReadFile(filepath.Join(dir, "unity", "shot.sequence.anim"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"attribute: field of view", "attribute: m_Enabled", "functionName: door_open", "m_SampleRate: 4"} {
		if !bytes.Contains(anim1, []byte(want)) {
			t.Errorf("Unity clip has no %s", want)
		}
	}

	again := filepath.Join(dir, "again", "shot.glb")
	if code, _, _ := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-fps", "4", "-sequence", "godot", "-o", again); code != clicore.ExitOK {
		t.Fatalf("second export: exit %d", code)
	}
	first, _ := os.ReadFile(filepath.Join(dir, "godot", "shot.sequence.tscn"))
	second, _ := os.ReadFile(filepath.Join(dir, "again", "shot.sequence.tscn"))
	if !bytes.Equal(bytes.ReplaceAll(first, []byte("shot.fbx"), []byte("shot.glb")), second) {
		t.Error("the Godot sequence differs between two exports")
	}

	for _, args := range [][]string{
		{"export", scenePath, "-anim", cut, "-sequence", "blender", "-o", filepath.Join(dir, "x.glb")},
		{"export", scenePath, "-sequence", "godot", "-o", filepath.Join(dir, "x.glb")},
		{"export", scenePath, "-anim", cut, "-anim", "b=" + cut, "-sequence", "godot", "-o", filepath.Join(dir, "x.glb")},
		{"export", scenePath, "-anim", cut, "-sequence", "godot", "-o", filepath.Join(dir, "x.usda")},
		{"export", scenePath, "-anim", cut, "-sequence", "godot", "-t", "0.5", "-o", filepath.Join(dir, "x.glb")},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want usage error", args, code)
		}
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "export", scenePath, "-anim", cut, "-sequence", "unreal", "-focus-target", "hero", "-o", filepath.Join(dir, "focus", "shot.glb")); code != clicore.ExitOK {
		t.Errorf("-sequence -focus-target: exit %d\n%s\n%s", code, stdout, stderr)
	}
}
