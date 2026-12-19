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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestClipConstrainRulesAndYAML(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-in-place")

	// 1. Inline repeatable -rule flags: floor + limit_rotation + damped_track.
	rep := clitest3.ClipRun(t, dir, "constrain",
		"-clip", "walk",
		"-rule", "floor:foot_l:0.05",
		"-rule", "floor:foot_r:0.05",
		"-rule", "limit_rotation:spine:-5,5,-5,5,-5,5",
		"-rule", "damped_track:head:0,1.5,3:+z:1.0",
		"-name", "walk_constrained",
	)
	if rep.Constrain == nil {
		t.Fatal("expected Constrain report in clipResult")
	}
	if rep.Clip != "walk_constrained" || rep.Constrain.Constraints != 4 {
		t.Fatalf("unexpected constrain report: %+v", rep.Constrain)
	}
	if len(rep.Constrain.Events) == 0 {
		t.Fatal("expected preserved clip events")
	}
	for _, wantBone := range []string{"foot_l", "foot_r", "spine", "head"} {
		if !slices.Contains(rep.Constrain.AffectedBones, wantBone) {
			t.Errorf("expected %s in affectedBones, got %v", wantBone, rep.Constrain.AffectedBones)
		}
	}

	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	for k := range 10 {
		at := float64(k) / 10
		p := g.Pose(t, "walk_constrained", at)
		if p["foot_l"].Y < 0.05-1e-3 || p["foot_r"].Y < 0.05-1e-3 {
			t.Errorf("t=%.2f: foot dipped below floor 0.05: left=%g right=%g", at, p["foot_l"].Y, p["foot_r"].Y)
		}
	}

	// 2. Declarative YAML stack with two_bone_ik + copy_rotation.
	yamlPath := clitest1.WriteTestFile(t, filepath.Join(dir, "constraints.yaml"), `
constraints:
  - type: two_bone_ik
    bone: foot_l
    targetPos: [0.1, 0.15, 0.2]
    polePos: [0.1, 0.5, 1.0]
    influence: 1.0
  - type: copy_rotation
    bone: head
    target: pelvis
    influence: 1.0
`)
	repYAML := clitest3.ClipRun(t, dir, "constrain",
		"-clip", "walk",
		"-constraints", yamlPath,
		"-name", "walk_ik",
	)
	if repYAML.Constrain == nil || repYAML.Constrain.Constraints != 2 {
		t.Fatalf("unexpected YAML constrain report: %+v", repYAML.Constrain)
	}

	// Reload GLB and verify IK target reached on walk_ik.
	raw, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload glb: %v", err)
	}
	for _, want := range []string{"walk", "walk_constrained", "walk_ik"} {
		if !slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == want }) {
			t.Errorf("missing animation %q in reloaded glb", want)
		}
	}
	g = clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	foot := g.Pose(t, "walk_ik", 0.5)["foot_l"]
	want := math3d.Vec3{X: 0.1, Y: 0.15, Z: 0.2}
	if dist := foot.Sub(want).Len(); dist > 1e-2 && math.Abs(float64(dist)) > 1e-2 {
		t.Errorf("walk_ik foot_l at %v, want near %v (err %g)", foot, want, dist)
	}
}

func TestClipConstrainValidation(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")
	rig := filepath.Join(dir, "rig.glb")

	cases := [][]string{
		{"clip", "constrain", "-clip", "walk", rig},                                // missing -constraints / -rule
		{"clip", "constrain", "-clip", "walk", "-rule", "bogus:head", rig},         // unknown constraint type
		{"clip", "constrain", "-clip", "walk", "-rule", "floor:no_such_bone", rig}, // unknown bone
		{"clip", "constrain", "-clip", "missing", "-rule", "floor:foot_l:0", rig},  // unknown clip
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}

func TestClipConstrainBlenderSet(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk", "-cadence", "120", "-in-place")
	yamlPath := clitest1.WriteTestFile(t, filepath.Join(dir, "blender.yaml"), `
- type: maintain_volume
  bone: spine
- type: child_of
  bone: foot_r
  target: pelvis
  setInverse: true
`)
	rep := clitest3.ClipRun(t, dir, "constrain",
		"-clip", "walk",
		"-constraints", yamlPath,
		"-rule", "follow_path:head:0,2,0;1,2,0:1",
		"-rule", "limit_location:foot_l:,,0.1,,,",
		"-name", "walk_blender",
	)
	if rep.Constrain == nil || rep.Constrain.Constraints != 4 {
		t.Fatalf("unexpected constrain report: %+v", rep.Constrain)
	}
	g := clitest4.NewGLBPoser(t, filepath.Join(dir, "rig.glb"))
	for k := range 5 {
		p := g.Pose(t, "walk_blender", float64(k)/5)
		if head := p["head"]; head.Sub(math3d.Vec3{X: 1, Y: 2}).Len() > 1e-3 {
			t.Errorf("k=%d: follow_path head at %v, want (1, 2, 0)", k, head)
		}
		if p["foot_l"].Y < 0.1-1e-3 {
			t.Errorf("k=%d: limit_location foot_l y %g below 0.1", k, p["foot_l"].Y)
		}
	}
}
