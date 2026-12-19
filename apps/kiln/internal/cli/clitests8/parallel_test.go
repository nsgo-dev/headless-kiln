package clitests8

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clidraw"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediacore"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestOrderedJobs commits every job once and in order whatever order the workers finish in, and stops committing after a commit returns false, with no job after it committed and none started once the stop is seen.
func TestOrderedJobs(t *testing.T) {
	workers := []int{0, 1, 2, 3}
	var committed []int
	clidraw.OrderedJobs(workers, 40, func(w, k int) int {
		// Earlier jobs take longer, so later ones finish first.
		time.Sleep(time.Duration(40-k) * 50 * time.Microsecond)
		return k * k
	}, func(k, r int) bool {
		if r != k*k {
			t.Errorf("job %d committed result %d", k, r)
		}
		committed = append(committed, k)
		return true
	})
	if want := cliassemble3.Span(0, 39); !slices.Equal(committed, want) {
		t.Fatalf("committed %v, want %v", committed, want)
	}

	committed = nil
	var started atomic.Int32
	clidraw.OrderedJobs(workers, 100, func(w, k int) int {
		started.Add(1)
		return k
	}, func(k, r int) bool {
		committed = append(committed, k)
		return k < 10
	})
	if want := cliassemble3.Span(0, 10); !slices.Equal(committed, want) {
		t.Fatalf("committed %v, want %v", committed, want)
	}
	if n := started.Load(); n > 10+1+int32(len(workers)) {
		t.Errorf("%d jobs started after stopping at job 10 with %d workers", n, len(workers))
	}
}

// TestHistoryFree refuses parallel rendering only for smoke domains, the one scene state that carries from frame to frame now that render.Session clears LOD and visibility-range hysteresis before every frame.
func TestHistoryFree(t *testing.T) {
	if !clidraw.HistoryFree(&scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("a")}}}) {
		t.Error("a plain scene is not history free")
	}
	if !clidraw.HistoryFree(&scenemodel.Built{LODHysteresis: 0.1}) {
		t.Error("LOD hysteresis, which the session resets every frame, is not history free")
	}
	margin := &scenemodel.Drawable{VisibilityRange: render3d.VisibilityRange{End: 10, EndMargin: 1}}
	if !clidraw.HistoryFree(&scenemodel.Built{Drawables: []*scenemodel.Drawable{margin}}) {
		t.Error("a visibility range with hysteresis margins, which the session resets every frame, is not history free")
	}
	if clidraw.HistoryFree(&scenemodel.Built{SmokeDomains: []*scenemodel.SmokeDomain{{}}}) {
		t.Error("a smoke domain is history free")
	}
}

// lodHysteresisFixture writes, into a new directory, a scene whose ball model has two levels of detail (finest within 4 units, a 2% simplification beyond) with the largest LOD hysteresis, 0.5, and a cutscene that steps the ball to 3, 7 and 3.5 units from the camera at 1 fps. A renderer that kept its LOD history would draw frame 3 at the coarse level, held there by the deadband after frame 2, and frame 3 alone at the fine one. It returns the scene and cutscene paths.
func lodHysteresisFixture(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	clitest2.WriteFile(t, filepath.Join(dir, "ball.scene.yaml"), `version: 4
name: Ball
layers:
  - name: main
    objects:
      - id: ball
        csg:
          shape: sphere
          radius: 0.5
`)
	if code, _, stderr := clitest1.RunCapture(t, "export", filepath.Join(dir, "ball.scene.yaml"), "-o", filepath.Join(dir, "ball.glb")); code != clicore.ExitOK {
		t.Fatalf("export: exit %d, stderr %s", code, stderr)
	}
	clitest2.WriteFile(t, filepath.Join(dir, "ball.glb.import.yaml"), `version: 1
model:
  lodHysteresis: 0.5
  lods:
    - maxDistance: 4
    - ratio: 0.02
`)
	clitest2.WriteFile(t, filepath.Join(dir, "lod.scene.yaml"), `version: 4
name: LOD hysteresis
environment:
  ambientIntensity: 0.4
layers:
  - name: main
    objects:
      - id: cam
        camera:
          fov: 20
          current: true
      - id: sun
        "y": 5
        rotX: -0.9
        rotY: 0.6
        light:
          kind: directional
      - id: ball
        posZ: -3
        model: ball.glb
`)
	clitest2.WriteFile(t, filepath.Join(dir, "dolly.animation.yaml"), `type: animation
version: 1
length: 3
tracks:
  - property: posZ
    keys: [{time: 0, value: -3, interp: step}, {time: 1, value: -7, interp: step}, {time: 2, value: -3.5, interp: step}, {time: 3, value: -3.5}]
`)
	clitest2.WriteFile(t, filepath.Join(dir, "dolly.cutscene.yaml"), `version: 2
kind: timeline
scene: lod.scene.yaml
length: 3s
tracks:
  - id: dolly
    kind: animation
    target: ball
    clips:
      - start: 0s
        duration: 3s
        animation: dolly.animation.yaml
`)
	return filepath.Join(dir, "lod.scene.yaml"), filepath.Join(dir, "dolly.cutscene.yaml")
}

// TestFramesLODHysteresisSameFrames renders a scene with LOD hysteresis serially, on three replicas and one frame at a time: every frame is the same bytes each way, because the session picks each frame's LOD from its own camera, so such scenes render in parallel.
func TestFramesLODHysteresisSameFrames(t *testing.T) {
	scenePath, cutPath := lodHysteresisFixture(t)
	in, err := cliassemble2.LoadRenderInputs(scenePath, &clicore.Common{Size: clicore.Size{W: 32, H: 32}, Ss: 1, Anim: cutPath, Fps: 1})
	if err != nil {
		t.Fatal(err)
	}
	if in.Sc.Built.LODHysteresis != 0.5 || !clidraw.HistoryFree(in.Sc.Built) {
		t.Fatalf("LOD hysteresis %v, history free %v; want 0.5 and true", in.Sc.Built.LODHysteresis, clidraw.HistoryFree(in.Sc.Built))
	}
	frames := func(extra ...string) (string, mediacore.Manifest) {
		t.Helper()
		dir := filepath.Join(t.TempDir(), "out")
		args := append([]string{"frames", scenePath, "-anim", cutPath, "-fps", "1", "-size", "32x32", "-o", dir}, extra...)
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitOK {
			t.Fatalf("kiln %v: exit %d, stderr %s", args, code, stderr)
		}
		m, err := mediacore.ReadManifest(filepath.Join(dir, mediacore.ManifestName))
		if err != nil {
			t.Fatal(err)
		}
		return dir, m
	}
	serialDir, serial := frames("-workers", "1")
	parallelDir, parallel := frames("-workers", "3")
	want := clitest1.Hashes(serial)
	if len(want) != 3 {
		t.Fatalf("rendered %d frames, want 3", len(want))
	}
	if got := clitest1.Hashes(parallel); !reflect.DeepEqual(got, want) {
		t.Fatalf("frame hashes differ between -workers 1 and 3:\n%v\nvs\n%v", want, got)
	}
	for _, name := range clitest1.FrameFiles(t, serialDir) {
		a, errA := os.ReadFile(filepath.Join(serialDir, name))
		b, errB := os.ReadFile(filepath.Join(parallelDir, name))
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between -workers 1 and 3", name)
		}
	}
	for n := 1; n <= 3; n++ {
		_, alone := frames("-only", strconv.Itoa(n))
		if got := clitest1.Hashes(alone)[n]; got != want[n] {
			t.Errorf("frame %d alone hashes %s, in the sequence %s", n, got, want[n])
		}
	}
}

// TestSpriteWorkersSameSheet bakes the walking character serially and on three replicas: the sheets are the same bytes and the atlases the same frames.
func TestSpriteWorkersSameSheet(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := clitest1.RunCapture(t, "init", "-template", "character", charDir); code != clicore.ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	bake := func(workers string) ([]byte, clidraw.SpriteAtlas, clidraw.SpriteResult) {
		sub := filepath.Join(dir, "w"+workers)
		out := filepath.Join(sub, "sheet.png")
		code, stdout, stderr := clitest1.RunCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "4", "-size", "24x24", "-pixel-art", "-palette", "6", "-workers", workers, "-atlas-format", "kiln", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("-workers %s: exit %d, stderr %s", workers, code, stderr)
		}
		var doc clidraw.SpriteResult
		clitest1.DecodeOne(t, stdout, &doc)
		png, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(sub, "sheet.json"))
		if err != nil {
			t.Fatal(err)
		}
		var a clidraw.SpriteAtlas
		if err := json.Unmarshal(data, &a); err != nil {
			t.Fatal(err)
		}
		return png, a, doc
	}
	serialPNG, serialAtlas, serialDoc := bake("1")
	parallelPNG, parallelAtlas, parallelDoc := bake("3")
	if serialDoc.Workers != 1 || parallelDoc.Workers != 3 {
		t.Errorf("workers %d and %d, want 1 and 3", serialDoc.Workers, parallelDoc.Workers)
	}
	if !bytes.Equal(serialPNG, parallelPNG) || serialDoc.PixelSHA256 != parallelDoc.PixelSHA256 {
		t.Errorf("the sheet differs between -workers 1 and 3: %s vs %s", serialDoc.PixelSHA256, parallelDoc.PixelSHA256)
	}
	if !reflect.DeepEqual(serialAtlas, parallelAtlas) {
		t.Errorf("the atlas differs between -workers 1 and 3:\n%+v\nvs\n%+v", serialAtlas, parallelAtlas)
	}
}

// TestFramesWorkersSameFrames renders the spin fixture serially and on two replicas: every frame, the contact sheet and the GIF are the same bytes, and the manifest lists the same frames.
func TestFramesWorkersSameFrames(t *testing.T) {
	serialDir, serial := clitest3.RenderFrames(t, "-workers", "1", "-gif")
	parallelDir, parallel := clitest3.RenderFrames(t, "-workers", "2", "-gif")
	if !reflect.DeepEqual(clitest1.Hashes(serial), clitest1.Hashes(parallel)) {
		t.Fatalf("frame hashes differ between -workers 1 and 2:\n%v\nvs\n%v", clitest1.Hashes(serial), clitest1.Hashes(parallel))
	}
	files := append(clitest1.FrameFiles(t, serialDir), cliassemble3.ContactName, cliassemble3.GifName)
	if got := append(clitest1.FrameFiles(t, parallelDir), cliassemble3.ContactName, cliassemble3.GifName); !slices.Equal(files, got) {
		t.Fatalf("files %v, want %v", got, files)
	}
	for _, name := range files {
		a, errA := os.ReadFile(filepath.Join(serialDir, name))
		b, errB := os.ReadFile(filepath.Join(parallelDir, name))
		if errA != nil || errB != nil {
			t.Fatal(errA, errB)
		}
		if !bytes.Equal(a, b) {
			t.Errorf("%s differs between -workers 1 and 2", name)
		}
	}
}
