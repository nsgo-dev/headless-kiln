package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
)

// TestOrderedJobs commits every job once and in order whatever order the workers finish in, and stops committing after a commit returns false, with no job after it committed and none started once the stop is seen.
func TestOrderedJobs(t *testing.T) {
	workers := []int{0, 1, 2, 3}
	var committed []int
	orderedJobs(workers, 40, func(w, k int) int {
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
	if want := span(0, 39); !slices.Equal(committed, want) {
		t.Fatalf("committed %v, want %v", committed, want)
	}

	committed = nil
	var started atomic.Int32
	orderedJobs(workers, 100, func(w, k int) int {
		started.Add(1)
		return k
	}, func(k, r int) bool {
		committed = append(committed, k)
		return k < 10
	})
	if want := span(0, 10); !slices.Equal(committed, want) {
		t.Fatalf("committed %v, want %v", committed, want)
	}
	if n := started.Load(); n > 10+1+int32(len(workers)) {
		t.Errorf("%d jobs started after stopping at job 10 with %d workers", n, len(workers))
	}
}

// TestHistoryFree refuses parallel rendering for the scene state NSGo Game's renderer carries from frame to frame.
func TestHistoryFree(t *testing.T) {
	if !historyFree(&scenemodel.Built{Drawables: []*scenemodel.Drawable{{Node: scene3d.NewNode("a")}}}) {
		t.Error("a plain scene is not history free")
	}
	if historyFree(&scenemodel.Built{LODHysteresis: 0.1}) {
		t.Error("LOD hysteresis is history free")
	}
	margin := &scenemodel.Drawable{VisibilityRange: render3d.VisibilityRange{End: 10, EndMargin: 1}}
	if historyFree(&scenemodel.Built{Drawables: []*scenemodel.Drawable{margin}}) {
		t.Error("a visibility range with hysteresis margins is history free")
	}
	fading := &scenemodel.Drawable{VisibilityRange: render3d.VisibilityRange{End: 10, EndMargin: 1, Fade: render3d.VisibilityFadeSelf}}
	if !historyFree(&scenemodel.Built{Drawables: []*scenemodel.Drawable{fading}}) {
		t.Error("a fading visibility range, which has no hysteresis, is not history free")
	}
}

// TestSpriteWorkersSameSheet bakes the walking character serially and on three replicas: the sheets are the same bytes and the atlases the same frames.
func TestSpriteWorkersSameSheet(t *testing.T) {
	dir := t.TempDir()
	charDir := filepath.Join(dir, "char")
	if code, _, stderr := runCapture(t, "init", "-template", "character", charDir); code != ExitOK {
		t.Fatalf("init: exit %d, stderr %s", code, stderr)
	}
	bake := func(workers string) ([]byte, spriteAtlas, spriteResult) {
		sub := filepath.Join(dir, "w"+workers)
		out := filepath.Join(sub, "sheet.png")
		code, stdout, stderr := runCapture(t, "sprite", filepath.Join(charDir, "character.scene.yaml"), "-anim", filepath.Join(charDir, "walk.cutscene.yaml"), "-fps", "2", "-dirs", "4", "-size", "24x24", "-pixel-art", "-palette", "6", "-workers", workers, "-o", out, "-json")
		if code != ExitOK {
			t.Fatalf("-workers %s: exit %d, stderr %s", workers, code, stderr)
		}
		var doc spriteResult
		decodeOne(t, stdout, &doc)
		png, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(sub, "sheet.json"))
		if err != nil {
			t.Fatal(err)
		}
		var a spriteAtlas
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
	serialDir, serial := renderFrames(t, "-workers", "1", "-gif")
	parallelDir, parallel := renderFrames(t, "-workers", "2", "-gif")
	if !reflect.DeepEqual(hashes(serial), hashes(parallel)) {
		t.Fatalf("frame hashes differ between -workers 1 and 2:\n%v\nvs\n%v", hashes(serial), hashes(parallel))
	}
	files := append(frameFiles(t, serialDir), contactName, gifName)
	if got := append(frameFiles(t, parallelDir), contactName, gifName); !slices.Equal(files, got) {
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
