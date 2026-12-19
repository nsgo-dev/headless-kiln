package clitests9

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore6"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func writeSlidingWalkGLB(t *testing.T, path string) {
	t.Helper()
	rigPath := filepath.Join(t.TempDir(), "base_rig.glb")
	clitest2.WriteTestRigGLB(t, rigPath, "unity", 1.0, 1.0, nil)
	baseBytes, err := os.ReadFile(rigPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(baseBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	nodeByName := func(name string) int {
		for i, n := range doc.Nodes {
			if n.Name == name {
				return i
			}
		}
		t.Fatalf("missing node %q in test rig", name)
		return -1
	}

	hips := nodeByName("Hips")
	lUp := nodeByName("LeftUpperLeg")
	lLo := nodeByName("LeftLowerLeg")
	rUp := nodeByName("RightUpperLeg")
	rLo := nodeByName("RightLowerLeg")

	const nKeys = 31
	times := make([]float32, nKeys)
	hipsTrans := make([]float32, 0, nKeys*3)
	lUpRot := make([]float32, 0, nKeys*4)
	lLoRot := make([]float32, 0, nKeys*4)
	rUpRot := make([]float32, 0, nKeys*4)
	rLoRot := make([]float32, 0, nKeys*4)

	rotX := func(rad float64) math3d.Quat {
		return math3d.QuatFromAxisAngle(math3d.Vec3{X: 1}, float32(rad)).Norm()
	}

	for k := range nKeys {
		tm := float64(k) / float64(nKeys-1)
		times[k] = float32(tm)

		// Hips slide forward along +Z (0.14 m/s) and dip slightly so stance foot penetrates Y=0.
		hy := 0.99 - 0.12*math.Abs(math.Sin(2*math.Pi*tm))
		hz := 0.14 * tm
		hipsTrans = append(hipsTrans, 0, float32(hy), float32(hz))

		var lHip, lKnee, rHip, rKnee float64
		if tm > 0.5 {
			lift := math.Sin(math.Pi * (tm - 0.5) / 0.5)
			lHip, lKnee = -0.65*lift, 1.15*lift
			rHip, rKnee = -0.10, 0.20
		} else {
			lift := math.Sin(math.Pi * tm / 0.5)
			lHip, lKnee = -0.10, 0.20
			rHip, rKnee = -0.65*lift, 1.15*lift
		}
		qlu, qll := rotX(lHip), rotX(lKnee)
		qru, qrl := rotX(rHip), rotX(rKnee)
		lUpRot = append(lUpRot, qlu.X, qlu.Y, qlu.Z, qlu.W)
		lLoRot = append(lLoRot, qll.X, qll.Y, qll.Z, qll.W)
		rUpRot = append(rUpRot, qru.X, qru.Y, qru.Z, qru.W)
		rLoRot = append(rLoRot, qrl.X, qrl.Y, qrl.Z, qrl.W)
	}

	an := scenecore4.GLBNodeAnimation{
		Name:  "walk_slide",
		Times: times,
		Channels: []scenecore2.GLBNodeChannel{
			{Node: hips, Path: "translation", Values: hipsTrans},
			{Node: lUp, Path: "rotation", Values: lUpRot},
			{Node: lLo, Path: "rotation", Values: lLoRot},
			{Node: rUp, Path: "rotation", Values: rUpRot},
			{Node: rLo, Path: "rotation", Values: rLoRot},
		},
	}
	outBytes, _, err := scenecore6.AppendGLBAnimations(baseBytes, []scenecore4.GLBNodeAnimation{an})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, outBytes, 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestCLIRigIKRoundTripAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "walk_slide.glb")
	outPath1 := filepath.Join(dir, "walk_fixed_1.glb")
	outPath2 := filepath.Join(dir, "walk_fixed_2.glb")
	writeSlidingWalkGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t,
		"rigik", inPath,
		"-o", outPath1,
		"-look-at", "1.0,1.8,1.5",
		"-look-weight", "0.8",
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("rigik failed: exit=%d\nstdout=%s\nstderr=%s", code, stdout, stderr)
	}

	var res clitintmask.RigikResult
	if err := json.Unmarshal([]byte(stdout), &res); err != nil {
		t.Fatalf("unmarshal rigik JSON: %v\nstdout=%s", err, stdout)
	}
	if !res.OK || res.Command != "rigik" {
		t.Fatalf("unexpected result header: %+v", res.JSONResult)
	}
	if res.RigIKReport == nil {
		t.Fatal("missing RigIKReport in JSON output")
	}
	if res.FramesProcessed != 31 {
		t.Fatalf("expected 31 framesProcessed, got %d", res.FramesProcessed)
	}
	if len(res.LeftLockWindows) == 0 || len(res.RightLockWindows) == 0 {
		t.Fatalf("expected lock windows on both feet, got L=%d R=%d", len(res.LeftLockWindows), len(res.RightLockWindows))
	}
	if !(res.FootSlideAfterMeters < res.FootSlideBeforeMeters) {
		t.Fatalf("expected footSlideAfterMeters (%f) < footSlideBeforeMeters (%f)", res.FootSlideAfterMeters, res.FootSlideBeforeMeters)
	}
	if res.SlideReductionPercent < 50.0 {
		t.Fatalf("expected >= 50%% slide reduction, got %.2f%%", res.SlideReductionPercent)
	}
	if res.FloorPenetrationsFixed == 0 {
		t.Fatalf("expected floorPenetrationsFixed > 0, got 0")
	}
	if !res.LookAtApplied {
		t.Fatal("expected lookAtApplied to be true")
	}

	// Verify GLB round-trip preserves meshes, skins and animations.
	outBytes1, err := os.ReadFile(outPath1)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes1, nil)
	if err != nil {
		t.Fatalf("reload output GLB: %v", err)
	}
	if len(outDoc.Meshes) == 0 || len(outDoc.Skins) == 0 || len(outDoc.Animations) == 0 {
		t.Fatalf("output GLB lost assets: meshes=%d skins=%d anims=%d", len(outDoc.Meshes), len(outDoc.Skins), len(outDoc.Animations))
	}

	// Verify byte-exact determinism across runs.
	code2, stdout2, stderr2 := clitest1.RunCapture(t,
		"rigik", inPath,
		"-o", outPath2,
		"-look-at", "1.0,1.8,1.5",
		"-look-weight", "0.8",
		"-json",
	)
	if code2 != clicore.ExitOK {
		t.Fatalf("rigik second run failed: exit=%d\nstdout=%s\nstderr=%s", code2, stdout2, stderr2)
	}
	outBytes2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(outBytes1, outBytes2) {
		t.Fatal("rigik output GLB is not deterministic across identical runs")
	}
}

func TestCLIRigIKUsageErrors(t *testing.T) {
	if code, _, _ := clitest1.RunCapture(t, "rigik"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for missing arg, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rigik", "model.obj"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for non-glb input, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rigik", "model.glb", "-look-at", "1,2"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for invalid -look-at, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rigik", "model.glb", "-look-weight", "1.5"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for out-of-range -look-weight, got %d", code)
	}
	if code, _, _ := clitest1.RunCapture(t, "rigik", "model.glb", "-blend-frames", "-1"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for negative -blend-frames, got %d", code)
	}
}
