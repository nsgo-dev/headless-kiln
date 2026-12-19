package clitests7

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
)

// modelCameraGLB is a .glb holding three camera nodes and no mesh: "shot", a perspective camera at (0, 0.5, 4) looking down -Z; an unnamed orthographic camera at (0, 4, 0) looking straight down, whose ID is therefore "<object>/#1"; and "dolly", a perspective camera that the "push" animation moves from (0, 0, 3) at t=0 to (0, 0, 7) at t=1 s.
func modelCameraGLB(t *testing.T) []byte {
	t.Helper()
	var bin bytes.Buffer
	for _, v := range []float32{0, 1, 0, 0, 3, 0, 0, 7} {
		if err := binary.Write(&bin, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	doc := fmt.Sprintf(`{
  "asset": {"version": "2.0"},
  "scene": 0,
  "scenes": [{"nodes": [0, 1, 2]}],
  "nodes": [
    {"name": "shot", "camera": 0, "translation": [0, 0.5, 4]},
    {"camera": 1, "translation": [0, 4, 0], "rotation": [-0.70710678, 0, 0, 0.70710678]},
    {"name": "dolly", "camera": 0, "translation": [0, 0, 3]}
  ],
  "cameras": [
    {"type": "perspective", "perspective": {"yfov": 0.7, "znear": 0.1, "zfar": 100}},
    {"type": "orthographic", "orthographic": {"xmag": 2, "ymag": 2, "znear": 0.1, "zfar": 100}}
  ],
  "animations": [{
    "name": "push",
    "samplers": [{"input": 0, "output": 1, "interpolation": "LINEAR"}],
    "channels": [{"sampler": 0, "target": {"node": 2, "path": "translation"}}]
  }],
  "buffers": [{"byteLength": %d}],
  "bufferViews": [
    {"buffer": 0, "byteOffset": 0, "byteLength": 8},
    {"buffer": 0, "byteOffset": 8, "byteLength": 24}
  ],
  "accessors": [
    {"bufferView": 0, "componentType": 5126, "count": 2, "type": "SCALAR", "min": [0], "max": [1]},
    {"bufferView": 1, "componentType": 5126, "count": 2, "type": "VEC3"}
  ]
}`, bin.Len())
	js := []byte(doc)
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var out bytes.Buffer
	le := func(v uint32) {
		if err := binary.Write(&out, binary.LittleEndian, v); err != nil {
			t.Fatal(err)
		}
	}
	le(0x46546C67) // "glTF"
	le(2)
	le(uint32(12 + 8 + len(js) + 8 + bin.Len()))
	le(uint32(len(js)))
	le(0x4E4F534A) // "JSON"
	out.Write(js)
	le(uint32(bin.Len()))
	le(0x004E4942) // "BIN\0"
	out.Write(bin.Bytes())
	return out.Bytes()
}

// writeModelCameraScene writes, in a new directory, a scene with its own current camera "cam", a red unit box at the origin, and the object "rig" loading modelCameraGLB, plus a one-second cutscene that plays the model's "push" clip on rig. It returns the scene and cutscene paths.
func writeModelCameraScene(t *testing.T) (scenePath, animPath string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "cams.glb"), modelCameraGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	clitest2.WriteFile(t, filepath.Join(dir, "red.material.yaml"), `type: material
version: 1
name: Red
baseColor: '#c8323c'
roughness: 0.4
`)
	scenePath = filepath.Join(dir, "model_camera.scene.yaml")
	clitest2.WriteFile(t, scenePath, `version: 4
name: Model camera
environment:
  sky:
    kind: gradient
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 6
        rotX: -0.15
        camera:
          fov: 45
          current: true
      - id: sun
        "y": 5
        rotX: -0.6
        light:
          kind: directional
      - id: box
        mesh: box
        material: red.material.yaml
      - id: rig
        model: cams.glb
`)
	animPath = filepath.Join(dir, "push.cutscene.yaml")
	clitest2.WriteFile(t, animPath, `version: 2
kind: timeline
scene: model_camera.scene.yaml
length: 1s
tracks:
  - id: push
    kind: animation
    target: rig
    clips:
      - start: 0s
        duration: 1s
        gltfClip: push
`)
	return scenePath, animPath
}

// inspectCamera runs kiln inspect -json with args and returns the camera it reports.
func inspectCamera(t *testing.T, args ...string) cliassemble3.InspectResult {
	t.Helper()
	code, stdout, stderr := clitest1.RunCapture(t, append([]string{"inspect", "-json", "-size", clitest1.TinySize}, args...)...)
	if code != clicore.ExitOK {
		t.Fatalf("inspect %v: exit %d\n%s\n%s", args, code, stdout, stderr)
	}
	var doc cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Camera == nil {
		t.Fatalf("inspect %v: no camera in %s", args, stdout)
	}
	return doc
}

func near3(got [3]float64, want [3]float64) bool {
	for i := range got {
		if math.Abs(got[i]-want[i]) > 1e-4 {
			return false
		}
	}
	return true
}

// TestCameraFlagSelectsModelCamera checks that -camera takes the IDs NSGo Game gives a model's glTF camera nodes, "<object>/<name>" and, for an unnamed node, "<object>/#<index>", and that kiln looks through that node.
func TestCameraFlagSelectsModelCamera(t *testing.T) {
	scenePath, _ := writeModelCameraScene(t)

	if doc := inspectCamera(t, scenePath); doc.Camera.Object != "cam" {
		t.Fatalf("without -camera the camera is %q, want the scene's current cam", doc.Camera.Object)
	}

	shot := inspectCamera(t, scenePath, "-camera", "rig/shot").Camera
	if shot.Object != "rig/shot" || shot.Projection != "perspective" {
		t.Errorf("-camera rig/shot: camera %+v", shot)
	}
	if !near3(shot.Position, [3]float64{0, 0.5, 4}) || !near3(shot.Forward, [3]float64{0, 0, -1}) {
		t.Errorf("-camera rig/shot: position %v forward %v, want [0 0.5 4] looking [0 0 -1]", shot.Position, shot.Forward)
	}
	if want := 0.7 * 180 / math.Pi; math.Abs(shot.FOVDeg-want) > 1e-3 {
		t.Errorf("-camera rig/shot: fovDeg %v, want the glTF yfov %v", shot.FOVDeg, want)
	}

	top := inspectCamera(t, scenePath, "-camera", "rig/#1").Camera
	if top.Object != "rig/#1" || top.Projection != "orthographic" || math.Abs(top.OrthoHeight-4) > 1e-4 {
		t.Errorf("-camera rig/#1: camera %+v, want the unnamed orthographic node with orthoHeight 4", top)
	}
	if !near3(top.Position, [3]float64{0, 4, 0}) || !near3(top.Forward, [3]float64{0, -1, 0}) {
		t.Errorf("-camera rig/#1: position %v forward %v, want [0 4 0] looking [0 -1 0]", top.Position, top.Forward)
	}

	// render and check take the same IDs; the model camera's view differs from the scene camera's.
	render := func(args ...string) climesh.RenderResult {
		t.Helper()
		out := filepath.Join(t.TempDir(), "out.png")
		code, stdout, stderr := clitest1.RunCapture(t, append([]string{"render", scenePath, "-size", clitest1.TinySize, "-o", out, "-json"}, args...)...)
		if code != clicore.ExitOK {
			t.Fatalf("render %v: exit %d\n%s\n%s", args, code, stdout, stderr)
		}
		var r climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &r)
		return r
	}
	if base, model := render(), render("-camera", "rig/shot"); base.PixelSHA256 == model.PixelSHA256 {
		t.Error("render -camera rig/shot drew the same pixels as the scene camera")
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "check", scenePath, "-camera", "rig/#1", "-json"); code != clicore.ExitOK {
		t.Errorf("check -camera rig/#1: exit %d\n%s\n%s", code, stdout, stderr)
	}
}

// TestCameraFlagUnknownListsModelCameras checks that an unknown -camera is a camera-unknown error that lists the model cameras with the scene's, on every command that loads the scene, and in a batch job.
func TestCameraFlagUnknownListsModelCameras(t *testing.T) {
	scenePath, animPath := writeModelCameraScene(t)
	const want = `"cam", "rig/shot", "rig/#1", "rig/dolly"`
	for _, args := range [][]string{
		{"render", scenePath, "-size", clitest1.TinySize, "-o", filepath.Join(t.TempDir(), "x.png"), "-camera", "rig/nope", "-json"},
		{"inspect", scenePath, "-camera", "rig/nope", "-json"},
		{"check", scenePath, "-camera", "rig/nope", "-json"},
		{"frames", scenePath, "-anim", animPath, "-size", clitest1.TinySize, "-o", t.TempDir(), "-camera", "rig/nope", "-json"},
	} {
		code, stdout, _ := clitest1.RunCapture(t, args...)
		if code == clicore.ExitOK {
			t.Errorf("%s -camera rig/nope: exit 0", args[0])
			continue
		}
		var r clicore.JSONResult
		clitest1.DecodeOne(t, stdout, &r)
		found := false
		for _, d := range r.Diagnostics {
			if d.Code == diag.CodeCameraUnknown {
				found = true
				if d.Severity != diag.Error || d.Object != "rig/nope" || !strings.Contains(d.Message, want) {
					t.Errorf("%s: %s, want an error listing %s", args[0], d, want)
				}
			}
		}
		if !found {
			t.Errorf("%s -camera rig/nope: no camera-unknown in %s", args[0], stdout)
		}
	}

	dir := t.TempDir()
	jobs := filepath.Join(dir, "jobs.yaml")
	clitest2.WriteFile(t, jobs, fmt.Sprintf(`scene: %s
size: %s
jobs:
  - name: shot
    camera: rig/shot
    o: %s
  - name: nope
    camera: rig/nope
    o: %s
`, scenePath, clitest1.TinySize, filepath.Join(dir, "shot.png"), filepath.Join(dir, "nope.png")))
	_, stdout, _ := clitest1.RunCapture(t, "batch", "-continue", jobs, "-json")
	var b clidraw.BatchResult
	clitest1.DecodeOne(t, stdout, &b)
	if len(b.Jobs) != 2 || b.Jobs[0].Error != "" || b.Jobs[0].PixelSHA256 == "" {
		t.Fatalf("batch: jobs %+v, want shot rendered through rig/shot", b.Jobs)
	}
	if e := b.Jobs[1].Error; !strings.Contains(e, `unknown camera id "rig/nope"`) || !strings.Contains(e, want) {
		t.Errorf("batch job nope: error %q, want one listing %s", e, want)
	}
}

// TestFramesFollowAnimatedModelCamera checks that a model camera picked with -camera follows the glTF animation of its node: the "push" clip dollies rig/dolly from z=3 to z=7 over the second, so at 4 fps frame n is at z = 3 + (n-1), and the box in front of it shrinks frame by frame.
func TestFramesFollowAnimatedModelCamera(t *testing.T) {
	scenePath, animPath := writeModelCameraScene(t)
	for n := 1; n <= 4; n++ {
		cam := inspectCamera(t, scenePath, "-anim", animPath, "-fps", "4", "-frame", fmt.Sprint(n), "-camera", "rig/dolly").Camera
		if want := [3]float64{0, 0, float64(2 + n)}; cam.Object != "rig/dolly" || !near3(cam.Position, want) {
			t.Errorf("frame %d: camera %q at %v, want rig/dolly at %v", n, cam.Object, cam.Position, want)
		}
	}

	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunCapture(t, "frames", scenePath, "-anim", animPath, "-fps", "4", "-size", clitest1.TinySize, "-o", dir, "-camera", "rig/dolly", "-workers", "2", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("frames: exit %d\n%s\n%s", code, stdout, stderr)
	}
	files := clitest1.FrameFiles(t, dir)
	if len(files) != 4 {
		t.Fatalf("frames wrote %v, want 4 frames", files)
	}
	prev := math.MaxInt
	for i, f := range files {
		img := clitest1.ReadPNG(t, filepath.Join(dir, f))
		red := 0
		for p := 0; p+3 < len(img.Pix); p += 4 {
			if r, g, b := int(img.Pix[p]), int(img.Pix[p+1]), int(img.Pix[p+2]); r > g+40 && r > b+40 {
				red++
			}
		}
		if red == 0 || red >= prev {
			t.Errorf("frame %d: %d box pixels after %d, want fewer each frame as the camera dollies back", i+1, red, prev)
		}
		prev = red
	}
}
