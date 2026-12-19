package clitests3

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestClipRootMotionInPlaceAndExtract(t *testing.T) {
	dir := clitest3.ClipRig(t)
	// Generate a travelling walk clip (not in-place) so hips travel forward.
	walkRep := clitest3.ClipRun(t, dir, "walk", "-cadence", "120")
	if walkRep.Gait == nil || walkRep.Gait.InPlace {
		t.Fatalf("expected travelling walk clip, got %+v", walkRep.Gait)
	}

	// 1. In-place conversion strips horizontal travel while preserving events and vertical bounce.
	inPlaceRep := clitest3.ClipRun(t, dir, "rootmotion",
		"-clip", "walk",
		"-mode", "in-place",
		"-bake-yaw",
		"-fix-flips",
		"-name", "walk_inplace",
	)
	if inPlaceRep.RootMotion == nil {
		t.Fatal("expected rootMotion report in clipResult")
	}
	rm := inPlaceRep.RootMotion
	if rm.Mode != "in-place" || rm.HipsBone == "" {
		t.Fatalf("unexpected rootMotion report: %+v", rm)
	}
	horizDisp := math.Hypot(rm.Displacement[0], rm.Displacement[2])
	if horizDisp < 0.5 || rm.AvgSpeed <= 0 || rm.PeakHorizSpeed < rm.AvgSpeed {
		t.Fatalf("expected measurable travelling motion in report, got %+v", rm)
	}
	if len(rm.Events) == 0 {
		t.Fatal("expected footstep events preserved")
	}

	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	p0 := g.Pose(t, "walk_inplace", 0)[rm.HipsBone]
	pEnd := g.Pose(t, "walk_inplace", rm.Duration)[rm.HipsBone]
	if d := math.Hypot(float64(pEnd.X-p0.X), float64(pEnd.Z-p0.Z)); d > 1e-3 {
		t.Errorf("walk_inplace hips drifted horizontally by %g m (%v -> %v)", d, p0, pEnd)
	}

	// 2. Extract mode creates a dedicated Root bone above hips and transfers horizontal travel onto it.
	extractRep := clitest3.ClipRun(t, dir, "rootmotion",
		"-clip", "walk",
		"-mode", "extract",
		"-root-bone", "Root",
		"-bake-yaw",
		"-name", "walk_rm",
	)
	if extractRep.RootMotion == nil {
		t.Fatal("expected rootMotion report for extract")
	}
	if extractRep.RootMotion.Mode != "extract" || extractRep.RootMotion.RootBone != "Root" || !extractRep.RootMotion.RootCreated {
		t.Fatalf("unexpected extract report: %+v", extractRep.RootMotion)
	}

	// Reload GLB and verify Root node exists and world pose of hips matches original walk.
	raw, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload glb: %v", err)
	}
	if !slices.ContainsFunc(doc.Nodes, func(n gltf.Node) bool { return n.Name == "Root" }) {
		t.Fatal("expected newly created Root node in GLB")
	}
	g = clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	walkEnd := g.Pose(t, "walk", rm.Duration)[rm.HipsBone]
	rmEnd := g.Pose(t, "walk_rm", rm.Duration)[rm.HipsBone]
	if d := walkEnd.Sub(rmEnd).Len(); d > 2e-2 {
		t.Errorf("walk_rm hips world end %v != original walk %v (err %g)", rmEnd, walkEnd, d)
	}

	// 3. Running extract again reuses the existing Root bone (rootCreated: false).
	extractAgain := clitest3.ClipRun(t, dir, "rootmotion",
		"-clip", "walk",
		"-mode", "extract",
		"-root-bone", "Root",
		"-name", "walk_rm2",
	)
	if extractAgain.RootMotion == nil || extractAgain.RootMotion.RootCreated {
		t.Fatalf("expected second extract to reuse existing Root bone, got %+v", extractAgain.RootMotion)
	}

	// Validation errors.
	rig := filepath.Join(dir, "rig.glb")
	for _, args := range [][]string{
		{"clip", "rootmotion", "-clip", "walk", "-mode", "bogus", rig},
		{"clip", "rootmotion", rig},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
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
