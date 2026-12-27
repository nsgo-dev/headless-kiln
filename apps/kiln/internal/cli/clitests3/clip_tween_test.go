package clitests3

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestClipTweenCLI(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rigPath := filepath.Join(dir, "rig.glb")

	// Extract rest pose via scene.ExtractPose so we test real *.pose.yaml integration.
	rawRig, err := os.ReadFile(rigPath)
	if err != nil {
		t.Fatal(err)
	}
	idlePose, err := scenelod.ExtractPose(rawRig, scenelod.PoseExtractOptions{Name: "idle"})
	if err != nil {
		t.Fatal(err)
	}
	idleBytes, err := scenelod.MarshalPoseYAML(idlePose)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "idle.pose.yaml"), idleBytes, 0o600); err != nil {
		t.Fatal(err)
	}

	specPath := filepath.Join(dir, "slash.yaml")
	specYAML := `
name: sword_slash
fps: 30
keys:
  - {t: 0.0, pose: idle.pose.yaml, ease: cubic-in}
  - t: 0.2
    bones:
      upperarm_r: {rotation: [-40, 0, -20]}
    ease: back-out
  - t: 0.35
    hold: 0.05
    bones:
      upperarm_r: {rotation: [60, 0, 30]}
    ease: expo-out
    event: hit
  - {t: 0.7, pose: idle.pose.yaml, ease: quad-in-out}
`
	if err := os.WriteFile(specPath, []byte(specYAML), 0o600); err != nil {
		t.Fatal(err)
	}

	rep := clitest3.ClipRun(t, dir, "tween", "-spec", specPath)
	if rep.Tween == nil {
		t.Fatal("expected Tween report in clipResult")
	}
	if rep.Clip != "sword_slash" || rep.Tween.Keys != 4 || rep.Tween.FPS != 30 || math.Abs(rep.Tween.Duration-0.7) > 1e-4 {
		t.Fatalf("unexpected tween report: clip=%q tween=%+v", rep.Clip, rep.Tween)
	}
	if len(rep.Tween.Events) != 1 || rep.Tween.Events[0].Name != "hit" || math.Abs(rep.Tween.Events[0].Time-0.35) > 1e-4 {
		t.Fatalf("unexpected tween events: %+v", rep.Tween.Events)
	}

	// Verify -name overrides spec.Name.
	repNamed := clitest3.ClipRun(t, dir, "tween", "-spec", specPath, "-name", "custom_slash", "-fps", "20")
	if repNamed.Clip != "custom_slash" || repNamed.Tween == nil || repNamed.Tween.FPS != 20 {
		t.Fatalf("unexpected overridden tween result: clip=%q tween=%+v", repNamed.Clip, repNamed.Tween)
	}

	// Reload GLB and confirm both clips exist.
	raw, err := os.ReadFile(rigPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload tween glb: %v", err)
	}
	for _, want := range []string{"sword_slash", "custom_slash"} {
		if !slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == want }) {
			t.Errorf("missing animation %q in reloaded glb", want)
		}
	}
}
