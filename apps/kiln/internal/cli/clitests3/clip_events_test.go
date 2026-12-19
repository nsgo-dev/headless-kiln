package clitests3

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clispatial"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/anim3d"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestClipEventsCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	rig := filepath.Join(dir, "rig.glb")

	// 1. Read-only inspection (-json, default read-only without -o).
	code, stdout, stderr := clitest1.RunCapture(t, "clip", "events", rig, "-clip", "walk", "-json")
	var inspectRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &inspectRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip events inspect failed: exit %d %s\n%s", code, inspectRes.Error, stderr)
	}
	if inspectRes.Events == nil || inspectRes.Output != "" {
		t.Fatalf("expected read-only events report with empty Output, got %+v", inspectRes)
	}
	if len(inspectRes.Events.Events) < 2 {
		t.Fatalf("expected walk footstep events, got %+v", inspectRes.Events.Events)
	}

	// 2. Human-readable -list mode.
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "events", rig, "-clip", "walk", "-list")
	if code != clicore.ExitOK {
		t.Fatalf("clip events -list failed: exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "footstep") {
		t.Errorf("expected footstep event in -list output, got:\n%s", stdout)
	}

	// 3. Edit events: -add, -shift, write to -o, then -remove.
	edited := filepath.Join(dir, "edited.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "events", rig, "-clip", "walk", "-add", "0.25:hit_start,0.40:hit_end", "-shift", "0.05", "-o", edited, "-json")
	var editRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &editRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip events edit failed: exit %d %s\n%s", code, editRes.Error, stderr)
	}
	if editRes.Output != edited || editRes.Events == nil || editRes.Events.Added != 2 || editRes.Events.AfterCount != editRes.Events.BeforeCount+2 {
		t.Fatalf("unexpected edit report: %+v", editRes)
	}

	// Remove hit_end from edited.glb into edited2.glb.
	edited2 := filepath.Join(dir, "edited2.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "events", edited, "-clip", "walk", "-remove", "hit_end", "-o", edited2, "-json")
	var remRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &remRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip events remove failed: exit %d %s\n%s", code, remRes.Error, stderr)
	}
	if remRes.Events == nil || remRes.Events.Removed != 1 {
		t.Fatalf("unexpected remove report: %+v", remRes.Events)
	}

	// Verify persisted events in output GLB.
	glbBytes, err := os.ReadFile(edited2)
	if err != nil {
		t.Fatalf("read edited2 glb: %v", err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("load edited2 glb: %v", err)
	}
	var walkIdx = -1
	for i, a := range doc.Animations {
		if a.Name == "walk" {
			walkIdx = i
			break
		}
	}
	if walkIdx < 0 {
		t.Fatal("walk clip missing in edited2.glb")
	}
	cl, err := anim3d.ClipFromGLTF(doc, walkIdx)
	if err != nil {
		t.Fatalf("ClipFromGLTF: %v", err)
	}
	var hasHitStart, hasHitEnd, hasShiftedFootstep bool
	for _, ev := range cl.Events {
		switch ev.Name {
		case "hit_start":
			hasHitStart = math.Abs(float64(ev.Time)-0.25) < 1e-3
		case "hit_end":
			hasHitEnd = true
		case "footstep":
			if math.Abs(float64(ev.Time)-0.05) < 1e-3 {
				hasShiftedFootstep = true
			}
		}
	}
	if !hasHitStart || hasHitEnd || !hasShiftedFootstep {
		t.Fatalf("unexpected persisted events in edited2.glb: %+v", cl.Events)
	}

	// 4. Clear + -auto-footsteps on walk clip.
	autoOut := filepath.Join(dir, "auto.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "events", rig, "-clip", "walk", "-clear", "-auto-footsteps", "-o", autoOut, "-json")
	var autoRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &autoRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip events -auto-footsteps failed: exit %d %s\n%s", code, autoRes.Error, stderr)
	}
	if autoRes.Events == nil || !autoRes.Events.AutoFootsteps || autoRes.Events.DetectedFootsteps < 2 {
		t.Fatalf("expected >=2 detected footsteps on procedural walk, got %+v", autoRes.Events)
	}

	// 5. Validation errors.
	for _, args := range [][]string{
		{"clip", "events", rig},
		{"clip", "events", "-clip", "walk", "-list", "-add", "0.1:hit", rig},
		{"clip", "events", "-clip", "walk", "-list", "-o", edited, rig},
		{"clip", "events", "-clip", "walk", "-add", "badformat", rig},
		{"clip", "events", "-clip", "missing", rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}

func TestClipBlend2DCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	clitest3.ClipRun(t, dir, "run")
	clitest3.ClipRun(t, dir, "idle", "-duration", "1")
	rig := filepath.Join(dir, "rig.glb")

	// 1. Two-clip blend: walk:0.5,run:0.5 -> jog.
	outJog := filepath.Join(dir, "jog.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "clip", "blend2d", rig, "-clips", "walk:0.5,run:0.5", "-name", "jog", "-o", outJog, "-json")
	var jogRes clispatial.ClipResult
	clitest1.DecodeOne(t, stdout, &jogRes)
	if code != clicore.ExitOK {
		t.Fatalf("clip blend2d jog failed: exit %d %s\n%s", code, jogRes.Error, stderr)
	}
	if jogRes.Output != outJog || jogRes.Clip != "jog" || jogRes.Blend2D == nil {
		t.Fatalf("unexpected blend2d result: %+v", jogRes)
	}
	if len(jogRes.Blend2D.Inputs) != 2 || jogRes.Blend2D.Duration <= 0 || jogRes.Blend2D.Frames < 10 {
		t.Fatalf("unexpected blend2d report: %+v", jogRes.Blend2D)
	}

	// Verify synthesized clip in output GLB.
	glbBytes, err := os.ReadFile(outJog)
	if err != nil {
		t.Fatalf("read jog.glb: %v", err)
	}
	doc, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("load jog.glb: %v", err)
	}
	var found bool
	for _, a := range doc.Animations {
		if a.Name == "jog" {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("synthesized clip jog not found in jog.glb")
	}

	// 2. Three-clip blend in human-readable mode with explicit -duration.
	outTri := filepath.Join(dir, "tri.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "clip", "blend2d", rig, "-clips", "walk:0.5,run:0.3,idle:0.2", "-duration", "0.9", "-o", outTri)
	if code != clicore.ExitOK {
		t.Fatalf("clip blend2d 3-clip failed: exit %d\n%s", code, stderr)
	}
	if !strings.Contains(stdout, "blend2d") || !strings.Contains(stdout, "0.9 s") {
		t.Errorf("unexpected human output:\n%s", stdout)
	}

	// 3. Validation errors.
	for _, args := range [][]string{
		{"clip", "blend2d", rig},
		{"clip", "blend2d", "-clips", "walk:1", rig},
		{"clip", "blend2d", "-clips", "walk:0,run:0", rig},
		{"clip", "blend2d", "-clips", "walk:0.5,missing:0.5", rig},
		{"clip", "blend2d", "-clips", "walk:0.5,run:0.5", "-duration", "-1", rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}
