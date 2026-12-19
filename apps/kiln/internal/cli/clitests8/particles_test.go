package clitests8

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
)

const (
	particlesScene = "testdata/particles.scene.yaml"
	particlesCut   = "testdata/particles.cutscene.yaml"
	particlesOnly  = "testdata/particles-only.scene.yaml"
)

// TestParticlesRender renders the particles fixture at t = 0.8: the scene's autostart fountain on the left, replayed from t = 0, and the control-track burst on the right, which the cutscene's player simulates. Both used to draw nothing.
func TestParticlesRender(t *testing.T) {
	out := filepath.Join(t.TempDir(), "p.png")
	code, stdout, stderr := clitest1.RunCapture(t, "render", particlesScene, "-anim", particlesCut, "-t", "0.8", "-size", "64x36", "-device", "cpu", "-o", out, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s", code, stderr)
	}
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.Render == nil || doc.Render.Particles == 0 {
		t.Fatalf("render stats %+v: want live particles", doc.Render)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("testdata", "golden", "particles.png"), clitest1.ReadPNG(t, out), clitest1.PixelTolerance)

	// Before the burst starts only the fountain draws, so fewer particles.
	code, stdout, stderr = clitest1.RunCapture(t, "render", particlesScene, "-anim", particlesCut, "-t", "0.1", "-size", "64x36", "-device", "cpu", "-o", filepath.Join(t.TempDir(), "early.png"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("t=0.1: exit %d, stderr=%s", code, stderr)
	}
	var early climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &early)
	if early.Render == nil || early.Render.Particles == 0 || early.Render.Particles >= doc.Render.Particles {
		t.Errorf("particles at t=0.1 %+v, at t=0.8 %d: want some, fewer", early.Render, doc.Render.Particles)
	}
}

// TestParticlesFramesDeterministic renders the particles fixture's frames on one worker and on several: every pose replays the emitters from t = 0, so the frames match whichever replica renders them.
func TestParticlesFramesDeterministic(t *testing.T) {
	dirs := [2]string{t.TempDir(), t.TempDir()}
	for i, workers := range []string{"1", "4"} {
		if code, _, stderr := clitest1.RunCapture(t, "frames", particlesScene, "-anim", particlesCut, "-size", clitest1.TinySize, "-workers", workers, "-device", "cpu", "-o", dirs[i]); code != clicore.ExitOK {
			t.Fatalf("-workers %s: exit %d, stderr=%s", workers, code, stderr)
		}
	}
	names, err := filepath.Glob(filepath.Join(dirs[0], "frame-*.png"))
	if err != nil || len(names) != 12 {
		t.Fatalf("frames %v %v", names, err)
	}
	for _, name := range names {
		a, errA := os.ReadFile(name)
		b, errB := os.ReadFile(filepath.Join(dirs[1], filepath.Base(name)))
		if errA != nil || errB != nil || string(a) != string(b) {
			t.Errorf("%s differs between one worker and four (%v %v)", filepath.Base(name), errA, errB)
		}
	}
}

// TestParticlesOnlyEmpty holds what kiln says of a scene that draws only particles: at t = 0 the emitters hold none, so the empty render points at the time rather than the camera, and the emitter without autostart is reported as never drawing.
func TestParticlesOnlyEmpty(t *testing.T) {
	code, stdout, _ := clitest1.RunCapture(t, "render", particlesOnly, "-size", clitest1.TinySize, "-o", filepath.Join(t.TempDir(), "e.png"), "-json")
	if code == clicore.ExitOK {
		t.Fatal("an empty render succeeded")
	}
	var doc climesh.RenderResult
	clitest1.DecodeOne(t, stdout, &doc)
	var empty, idle *diag.Diagnostic
	for i, d := range doc.Diagnostics {
		switch d.Code {
		case diag.CodeEmptyRender:
			empty = &doc.Diagnostics[i]
		case diag.CodeParticlesIdle:
			idle = &doc.Diagnostics[i]
		}
	}
	if empty == nil || !strings.Contains(empty.Message, "particles3d") || !strings.Contains(empty.Fix, "-t") {
		t.Errorf("empty-render %+v: want it to name the emitters and the pose time", empty)
	}
	if idle == nil || idle.Object != "idle" || idle.Severity != diag.Warning || idle.Line == 0 {
		t.Errorf("particles-idle %+v: want a warning on object idle", idle)
	}

	code, stdout, stderr := clitest1.RunCapture(t, "inspect", particlesOnly, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("inspect: exit %d, stderr=%s", code, stderr)
	}
	var in cliassemble3.InspectResult
	clitest1.DecodeOne(t, stdout, &in)
	if in.Scene.Counts == nil || in.Scene.Counts.Emitters != 2 {
		t.Errorf("inspect counts %+v: want 2 emitters", in.Scene.Counts)
	}
}
