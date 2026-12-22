package clitests3

import (
	"math"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

// TestClipRootMotionMovedToRootMotion checks that the removed clip rootmotion fails with the kiln rootmotion command that took it over.
func TestClipRootMotionMovedToRootMotion(t *testing.T) {
	code, _, stderr := clitest1.RunCapture(t, "clip", "rootmotion", "-clip", "walk", "-mode", "extract", "rig.glb")
	if code != clicore.ExitUsage || !strings.Contains(stderr, "clip rootmotion was merged into kiln rootmotion") || !strings.Contains(stderr, "-target-root") {
		t.Fatalf("clip rootmotion: exit %d, stderr %q", code, stderr)
	}
}

func TestClipSpeedCurve(t *testing.T) {
	dir := clitest3.ClipRig(t)
	atkRep := clitest3.ClipRun(t, dir, "attack")
	if atkRep.Gait == nil || len(atkRep.Gait.Events) == 0 {
		t.Fatalf("expected attack clip with events, got %+v", atkRep.Gait)
	}
	srcDur := atkRep.Gait.Duration

	// 1. Hitstop preset extends duration by hitstop-hold and remaps events.
	hitRep := clitest3.ClipRun(t, dir, "speedcurve",
		"-clip", "attack",
		"-curve", "hitstop",
		"-hitstop-at", "0.5",
		"-hitstop-hold", "0.2",
		"-name", "attack_hitstop",
	)
	if hitRep.SpeedCurve == nil {
		t.Fatal("expected speedCurve report in clipResult")
	}
	if hitRep.SpeedCurve.Curve != "hitstop" || math.Abs(hitRep.SpeedCurve.Duration-(srcDur+0.2)) > 1e-3 {
		t.Fatalf("unexpected hitstop report: %+v (srcDur=%g)", hitRep.SpeedCurve, srcDur)
	}
	if len(hitRep.SpeedCurve.Events) != len(atkRep.Gait.Events) {
		t.Fatalf("event count mismatch: %d vs %d", len(hitRep.SpeedCurve.Events), len(atkRep.Gait.Events))
	}

	// 2. Custom piecewise speed curve with explicit -points.
	custRep := clitest3.ClipRun(t, dir, "speedcurve",
		"-clip", "attack",
		"-curve", "custom",
		"-points", "0:0,0.3:0.6,0.5:0.65,1:1",
		"-name", "attack_custom",
	)
	if custRep.SpeedCurve == nil || custRep.SpeedCurve.Curve != "custom" || len(custRep.SpeedCurve.Points) != 4 {
		t.Fatalf("unexpected custom speedCurve report: %+v", custRep.SpeedCurve)
	}

	// 3. -fix-flips works standalone on kiln clip curve.
	curveRep := clitest3.ClipRun(t, dir, "curve",
		"-clip", "attack",
		"-fix-flips",
		"-name", "attack_clean",
	)
	if curveRep.FCurve == nil || !curveRep.FCurve.FixFlips {
		t.Fatalf("expected fcurve report with fixFlips=true, got %+v", curveRep.FCurve)
	}

	// Validation errors.
	rig := filepath.Join(dir, "rig.glb")
	for _, args := range [][]string{
		{"clip", "speedcurve", "-clip", "attack", "-curve", "bogus", rig},
		{"clip", "speedcurve", "-clip", "attack", "-curve", "custom", rig},
		{"clip", "speedcurve", "-clip", "attack", "-curve", "hitstop", "-hitstop-at", "1.5", rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}
