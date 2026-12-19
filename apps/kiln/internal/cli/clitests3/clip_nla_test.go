package clitests3

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func TestClipLayerAndMix(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "run")
	clitest3.ClipRun(t, dir, "hit")

	// Additive upper-body hit reaction layered onto run.
	rep := clitest3.ClipRun(t, dir, "layer",
		"-clip", "run",
		"-overlay", "hit",
		"-mode", "add",
		"-mask", "upper_body",
		"-weight", "0.8",
		"-ease-in", "0.1",
		"-ease-out", "0.1",
		"-name", "run_hit",
	)
	if rep.NLA == nil {
		t.Fatal("expected NLA report in clipResult")
	}
	if rep.Clip != "run_hit" || rep.NLA.Mode != animcore.NLAModeAdd || rep.NLA.AddRef != animcore.NLAAddRefFirst {
		t.Fatalf("unexpected NLA report: %+v", rep.NLA)
	}
	if len(rep.NLA.MaskedBones) == 0 || !slices.Contains(rep.NLA.MaskedBones, "spine") {
		t.Fatalf("expected spine in upper_body mask, got %v", rep.NLA.MaskedBones)
	}
	if len(rep.NLA.Events) == 0 {
		t.Fatal("expected preserved clip events on layered clip")
	}

	// Replace mode via mix alias with offset and repeat.
	repMix := clitest3.ClipRun(t, dir, "mix",
		"-clip", "run",
		"-overlay", "hit",
		"-mode", "replace",
		"-mask", "arms",
		"-offset", "0.1",
		"-repeat", "2",
		"-name", "run_arms",
	)
	if repMix.NLA == nil || repMix.NLA.Mode != animcore.NLAModeReplace || repMix.NLA.Repeat != 2 {
		t.Fatalf("unexpected mix report: %+v", repMix.NLA)
	}

	// Reload GLB and verify both animations exist and decode cleanly.
	raw, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload layered glb: %v", err)
	}
	for _, want := range []string{"run", "hit", "run_hit", "run_arms"} {
		if !slices.ContainsFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == want }) {
			t.Errorf("missing animation %q in reloaded glb", want)
		}
	}
}

func TestClipCurveModifiers(t *testing.T) {
	dir := clitest3.ClipRig(t)
	clitest3.ClipRun(t, dir, "walk")

	// Stepped holds.
	repStep := clitest3.ClipRun(t, dir, "curve",
		"-clip", "walk",
		"-step", "3",
		"-name", "walk_stepped",
	)
	if repStep.FCurve == nil || repStep.FCurve.Step != 3 {
		t.Fatalf("unexpected stepped report: %+v", repStep.FCurve)
	}
	if repStep.FCurve.KeysAfter >= repStep.FCurve.KeysBefore {
		t.Errorf("expected stepped to reduce keys: %d -> %d", repStep.FCurve.KeysBefore, repStep.FCurve.KeysAfter)
	}

	// Smooth + noise + limit-rot + simplify pipeline.
	repPipe := clitest3.ClipRun(t, dir, "curve",
		"-clip", "walk",
		"-mask", "upper_body",
		"-smooth", "2",
		"-smooth-window", "5",
		"-noise", "2",
		"-noise-freq", "2.5",
		"-noise-seed", "7",
		"-limit-rot", "-25,25,-25,25,-25,25",
		"-simplify", "0.5",
		"-name", "walk_clean",
	)
	if repPipe.FCurve == nil {
		t.Fatal("expected FCurve report")
	}
	if repPipe.FCurve.KeysAfter >= repPipe.FCurve.KeysBefore {
		t.Errorf("expected simplify to reduce keys: %d -> %d", repPipe.FCurve.KeysBefore, repPipe.FCurve.KeysAfter)
	}
	if repPipe.FCurve.LimitRot == nil {
		t.Error("expected limitRot in report")
	}

	// Verify saved GLB has STEP interpolation on walk_stepped.
	raw, err := os.ReadFile(filepath.Join(dir, "rig.glb"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("reload curve glb: %v", err)
	}
	idx := slices.IndexFunc(doc.Animations, func(a gltf.Animation) bool { return a.Name == "walk_stepped" })
	if idx < 0 {
		t.Fatal("walk_stepped missing from glb")
	}
	for _, ch := range doc.Animations[idx].Channels {
		if ch.Interpolation != gltf.InterpolationStep {
			t.Errorf("walk_stepped node %d path %s expected STEP, got %s", ch.TargetNode, ch.Path, ch.Interpolation)
		}
	}
}

func TestClipLayerAndCurveValidation(t *testing.T) {
	dir := clitest3.ClipRig(t)
	rig := filepath.Join(dir, "rig.glb")

	cases := [][]string{
		{"clip", "layer", "-clip", "walk", rig}, // missing -overlay
		{"clip", "layer", "-clip", "walk", "-overlay", "hit", "-mode", "bad", rig},
		{"clip", "layer", "-clip", "walk", "-overlay", "hit", "-weight", "2", rig},
		{"clip", "curve", "-clip", "walk", rig}, // no modifiers
		{"clip", "curve", "-clip", "walk", "-limit-rot", "10,-10,0,0,0,0", rig},
	}
	for _, args := range cases {
		code, _, _ := clitest1.RunCapture(t, args...)
		if code == clicore.ExitOK {
			t.Errorf("expected non-zero exit for %v", args)
		}
	}
}
