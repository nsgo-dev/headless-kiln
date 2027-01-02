package clireview

import (
	"errors"
	"image"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/beside"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/render/rendercore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/review"
)

// TestSimplerMetal checks that a review says when its tiles show metal and glass simpler than they are: with a question about one of them and a large picture that is not path-traced, and never otherwise.
func TestSimplerMetal(t *testing.T) {
	for _, c := range []struct {
		tile         string
		traced, said bool
	}{{"METAL", false, true}, {"GLASS", false, true}, {"METAL", true, false}, {"REVIEW", false, false}} {
		doc := &ReviewResult{Traced: c.traced, Questions: []review.Question{{Tile: c.tile, Pictured: true, Text: "is it dull"}}}
		if got := strings.Contains(strings.Join(reviewText(doc, &review.Report{}, nil, false), "\n"), "no path tracing here"); got != c.said {
			t.Errorf("a question about %s, traced %v: said %v", c.tile, c.traced, got)
		}
	}
	if got := strings.Join(reviewText(&ReviewResult{promised: true}, &review.Report{}, nil, false), "\n"); !strings.Contains(got, "later reviews path-trace it") {
		t.Errorf("a review without its shaders says %q", got)
	}
}

// TestTracedPictureWait checks that a review waits for a picture that is being traced, whose model it must not pose anew, and not for shaders that are still compiled.
func TestTracedPictureWait(t *testing.T) {
	// A CPU would take minutes, so it is not asked.
	none := traceBeside("", nil, nil, image.Pt(8, 8), rendercore.CPUDeviceInfo(rendercore.DeviceAuto, ""))
	if img, late := none.wait(time.Hour); img != nil || late {
		t.Errorf("without a GPU: picture %v, late %v", img != nil, late)
	}
	picture := image.NewRGBA(image.Rect(0, 0, 8, 8))
	opening := &tracedPicture{done: make(chan *image.RGBA, 1)}
	if img, late := opening.wait(0); img != nil || late {
		t.Errorf("before the GPU is known to trace: picture %v, late %v", img != nil, late)
	}
	compiling := &tracedPicture{done: make(chan *image.RGBA, 1)}
	compiling.state.Store(traceCompiles)
	if img, late := compiling.wait(0); img != nil || !late {
		t.Errorf("while the shaders compile: picture %v, late %v", img != nil, late)
	}
	if img, late := compiling.wait(0); img != nil || late {
		t.Errorf("given up before: picture %v, late %v", img != nil, late)
	}
	if compiling.state.CompareAndSwap(traceCompiles, traceRuns) {
		t.Error("the model is traced after the review went on")
	}
	running := &tracedPicture{done: make(chan *image.RGBA, 1)}
	running.state.Store(traceRuns)
	go func() {
		defer close(running.done)
		time.Sleep(20 * time.Millisecond)
		running.done <- picture
	}()
	if img, late := running.wait(0); img != picture || late {
		t.Errorf("while the picture is traced: picture %v, late %v", img != nil, late)
	}
	if img, late := running.wait(0); img != nil || late {
		t.Errorf("waited for again: picture %v, late %v", img != nil, late)
	}
}

// TestCompileOnce checks that of many reviews one starts a process that compiles shaders, that its lock does not outlast it for long, and that nothing is promised once several came to nothing.
func TestCompileOnce(t *testing.T) {
	old, cache := clicore.BuildCacheDir, filepath.Join(t.TempDir(), "kiln", "builds")
	clicore.BuildCacheDir = func() string { return cache }
	t.Cleanup(func() { clicore.BuildCacheDir = old })
	slot, lock := shaderSlot(), shaderLock()
	started := 0
	start := func() error { started++; return nil }
	now := time.Now()
	for range 10 {
		if !compileOnce(lock, slot, now, start) {
			t.Error("a review beside the compile does not count on it")
		}
	}
	if started != 1 {
		t.Errorf("10 reviews started %d processes", started)
	}
	// Each of these is killed and leaves its lock.
	for try := 2; try <= shaderTries+2; try++ {
		now = now.Add(shaderLimit + time.Second)
		if promised := compileOnce(lock, slot, now, start); promised != (try <= shaderTries) || started != min(try, shaderTries) {
			t.Errorf("try %d: promised %v, %d processes so far", try, promised, started)
		}
	}
	shadersCame()
	now = now.Add(shaderLimit + time.Second)
	if !compileOnce(lock, slot, now, start) {
		t.Error("no process is started after a picture was traced")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	if compileOnce(lock, slot, now.Add(shaderLimit+time.Second), func() error { return errors.New("no such program") }) {
		t.Error("shaders are promised of a process that did not start")
	}
	if _, err := os.Stat(lock); err == nil {
		t.Error("a process that did not start holds the lock")
	}
	want := shaderOrder{3, now.Add(shaderLimit).Truncate(time.Second), os.Getpid()}
	if got, err := readShaderOrder(want.String()); got.places != 3 || !got.until.Equal(want.until) || got.by != want.by || err != nil {
		t.Errorf("the order %v reads %v, %v", want, got, err)
	}
	// An interrupted review leaves no mark, and only the review that made the lock holds it.
	now = now.Add(3 * shaderLimit)
	if !compileOnce(lock, slot, now, start) || !want.holds(lock) || (shaderOrder{by: want.by + 1}).holds(lock) {
		t.Error("the lock does not name the review that made it")
	}
	if err := os.Remove(lock); err != nil {
		t.Fatal(err)
	}
	shadersUnasked()
	if before := started; !compileOnce(lock, slot, now.Add(time.Second), start) || started != before+1 {
		t.Error("no process is started after an interrupted review")
	}
	if beside.OwnProcess || compileBeside() {
		t.Error("a program that only calls kiln would start itself")
	}
}
