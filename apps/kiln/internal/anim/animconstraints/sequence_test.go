package animconstraints

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animimport"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/formats/unitypackage"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"go.yaml.in/yaml/v3"
)

// TestSequenceFromCutscene builds the sequence of the dolly-zoom cutscene with a shake-only track, the pedal animation and a signal track: the dolly holds the view until the shot cuts in at 1 s, the shake starts no cut, the pedal track binds the bike and the cameras are those SampleCameras gives.
func TestSequenceFromCutscene(t *testing.T) {
	shake := "  - id: rumble\n    kind: camera\n    clips:\n      - {start: 0.5s, duration: 0.5s, action: shake}\n"
	signal := "  - id: cues\n    kind: signal\n    markers:\n      - {at: 1.5s, name: door_open}\n"
	_, c, ds := loadCutscene(t, header+dollyZoom+shake+pedalTrack+signal, map[string]string{"pedal.animation.yaml": pedalling}, animimport.Options{FPS: 10})
	if c == nil {
		t.Fatalf("load: %v", ds)
	}
	seq, dropped, err := c.Sequence(10, animimport.CameraOptions{Clip: "shot"})
	if err != nil || len(dropped) != 0 {
		t.Fatalf("Sequence: %v, dropped %v", err, dropped)
	}
	wantCuts := []animimport.CameraCut{{Camera: "dolly", Start: 0, End: 1}, {Camera: "cut", Start: 1, End: 2}}
	if !slices.Equal(seq.Cuts, wantCuts) {
		t.Errorf("cuts %v, want %v", seq.Cuts, wantCuts)
	}
	if want := []animimport.SequenceBinding{{Track: "pedal", Kind: "animation", Objects: []string{"bike"}}}; len(seq.Bindings) != 1 || seq.Bindings[0].Track != want[0].Track || !slices.Equal(seq.Bindings[0].Objects, want[0].Objects) {
		t.Errorf("bindings %+v, want %+v", seq.Bindings, want)
	}
	if seq.Name != "shot" || seq.FPS != 10 || seq.Duration != 2 {
		t.Errorf("sequence %q at %d fps for %v s, want shot at 10 for 2", seq.Name, seq.FPS, seq.Duration)
	}
	cams, _, err := c.SampleCameras(10, animimport.CameraOptions{Clip: "shot"})
	if err != nil {
		t.Fatal(err)
	}
	if len(seq.Cameras) != len(cams) {
		t.Fatalf("%d cameras, want the %d SampleCameras gives", len(seq.Cameras), len(cams))
	}
	for i, cam := range seq.Cameras {
		if cam.Name != cams[i].Name || len(cam.Keys) != len(cams[i].Keys) || cam.Keys[len(cam.Keys)-1] != cams[i].Keys[len(cams[i].Keys)-1] {
			t.Errorf("camera %d is %s with %d keys, SampleCameras gives %s with %d", i, cam.Name, len(cam.Keys), cams[i].Name, len(cams[i].Keys))
		}
	}
	// Without the shake, which kiln's CameraTrack counts as holding the view though it only shakes the pose below it, the live camera of every cut is the one kiln renders through.
	_, plain, ds := loadCutscene(t, header+dollyZoom, nil, animimport.Options{FPS: 10})
	if plain == nil {
		t.Fatalf("load: %v", ds)
	}
	pseq, _, err := plain.Sequence(10, animimport.CameraOptions{Clip: "shot"})
	if err != nil || !slices.Equal(pseq.Cuts, wantCuts) {
		t.Fatalf("cuts without the shake %v (%v), want %v", pseq.Cuts, err, wantCuts)
	}
	for _, cut := range pseq.Cuts {
		at := time.Duration((cut.Start + cut.End) / 2 * float64(time.Second))
		if got := plain.CameraTrack(at); got != cut.Camera {
			t.Errorf("at %v the view is %q, the cut says %q", at, got, cut.Camera)
		}
	}
}

// goldenSequence is a two-camera sequence with simple keys: a wide shot turned a sixth of a turn left with focus and an f-stop, a close-up with a dot in its track id, a cut between them, an actor binding and two events, one with arguments.
func goldenSequence() animimport.Sequence {
	turned := math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/3)
	return animimport.Sequence{
		Name: "shot", Model: "shot.glb", FPS: 2, Duration: 1,
		Cameras: []scenecore.ExportCamera{
			{Name: "wide", Times: []float32{0, 1}, FilmWidth: 36, FilmHeight: 20.25, FStop: 2.8, Focus: true, Keys: []scenecore.CameraKey{
				{Pos: math3d.Vec3{X: 0, Y: 1.5, Z: 6}, Rot: turned, FOVY: math.Pi / 4, FocalLength: 24.443, Near: 0.1, Far: 100, FocusDistance: 6},
				{Pos: math3d.Vec3{X: 2, Y: 1.5, Z: 6}, Rot: turned, FOVY: math.Pi / 4, FocalLength: 24.443, Near: 0.1, Far: 100, FocusDistance: 5},
			}},
			{Name: "close.up", Times: []float32{0, 1}, FilmWidth: 36, FilmHeight: 20.25, Keys: []scenecore.CameraKey{
				{Pos: math3d.Vec3{Y: 1, Z: 2}, Rot: math3d.QuatIdentity(), FOVY: math.Pi / 6, FocalLength: 37.786, Near: 0.1, Far: 50},
				{Pos: math3d.Vec3{Y: 1, Z: 2}, Rot: math3d.QuatIdentity(), FOVY: math.Pi / 6, FocalLength: 37.786, Near: 0.1, Far: 50},
			}},
		},
		Cuts:     []animimport.CameraCut{{Camera: "wide", Start: 0, End: 0.5}, {Camera: "close.up", Start: 0.5, End: 1}},
		Bindings: []animimport.SequenceBinding{{Track: "walk", Kind: "actor", Objects: []string{"hero"}}},
		Events: []anim3d.ClipEvent{
			{Time: 0.25, Name: "door_open", Data: map[string]any{"speed": 2.0}},
			{Time: 0.75, Name: "music_cue"},
		},
	}
}

// TestSequenceGolden writes the golden sequence for every engine and holds the files to the goldens; the descriptions parse as JSON and the clip as YAML.
func TestSequenceGolden(t *testing.T) {
	for _, engine := range animimport.Engines {
		t.Run(engine, func(t *testing.T) {
			files, err := animimport.EncodeSequence(engine, goldenSequence(), "shot")
			if err != nil {
				t.Fatal(err)
			}
			again, err := animimport.EncodeSequence(engine, goldenSequence(), "shot")
			if err != nil || len(again) != len(files) {
				t.Fatalf("second encode: %v", err)
			}
			for i, f := range files {
				if !bytes.Equal(f.Data, again[i].Data) {
					t.Errorf("%s is not deterministic", f.Name)
				}
				switch {
				case strings.HasSuffix(f.Name, ".json"):
					var v map[string]any
					if err := json.Unmarshal(f.Data, &v); err != nil {
						t.Errorf("%s: %v", f.Name, err)
					}
				case strings.HasSuffix(f.Name, ".anim"):
					// Unity's YAML puts a tag directive and a class tag on the document; the body is plain YAML.
					body := f.Data[bytes.Index(f.Data, []byte("AnimationClip:")):]
					var v map[string]any
					if err := yaml.Unmarshal(body, &v); err != nil {
						t.Errorf("%s: %v", f.Name, err)
					}
				}
				if strings.HasSuffix(f.Name, ".py") || strings.HasSuffix(f.Name, ".cs") {
					continue // the scripts are fixed text, held by their own files
				}
				path := filepath.Join("testdata", "golden", "sequence."+strings.TrimPrefix(f.Name, "shot.sequence."))
				if *update {
					if err := os.WriteFile(path, f.Data, 0o644); err != nil {
						t.Fatal(err)
					}
				}
				want, err := os.ReadFile(path)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(f.Data, want) {
					t.Errorf("%s differs from the golden; run with -update after checking it:\n%s", f.Name, f.Data)
				}
			}
		})
	}
	if _, err := animimport.EncodeSequence("blender", goldenSequence(), "shot"); err == nil {
		t.Error("an unknown engine encodes")
	}
}

// TestUnitySequenceScriptNamesClass checks the editor script is named after the stem, so two sequences' scripts compile side by side, and keeps UnityEditor inside #if UNITY_EDITOR, so it compiles in player builds wherever it sits.
func TestUnitySequenceScriptNamesClass(t *testing.T) {
	files, err := animimport.EncodeSequence(animimport.EngineUnity, goldenSequence(), "intro-2")
	if err != nil {
		t.Fatal(err)
	}
	cs := string(files[2].Data)
	for _, want := range []string{"public static class KilnSequence_intro_2", `"Tools/Kiln/Build Sequence/intro-2"`, `"intro-2.sequence.unity.json"`} {
		if !strings.Contains(cs, want) {
			t.Errorf("script has no %s", want)
		}
	}
	if strings.Contains(cs, "__NAME__") || strings.Contains(cs, "__CLASS__") || strings.Contains(cs, "__JSON__") || strings.Contains(cs, "__ANIM__") {
		t.Error("script keeps a template placeholder")
	}
	if lines := unitypackage.UnguardedEditorLines(files[2].Data); len(lines) > 0 {
		t.Errorf("script uses UnityEditor outside #if UNITY_EDITOR on lines %v", lines)
	}
}
