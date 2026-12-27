package animconstraints

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestTweenInlineAndPoseFiles(t *testing.T) {
	doc := makeNLATestDoc(t)
	// Add a mesh with two morph targets on node 4 (Head) so we can test morph tweening too.
	doc.Meshes = append(doc.Meshes, gltf.Mesh{
		Name:       "HeadMesh",
		Primitives: []gltf.Primitive{{Targets: make([]gltf.MorphTarget, 2)}},
		Weights:    []float32{0, 0},
		Extras:     json.RawMessage(`{"targetNames":["smile","blink"]}`),
	})
	doc.Nodes[4].Mesh = len(doc.Meshes) - 1

	dir := t.TempDir()
	// Write a *.pose.yaml file for the strike pose (Spine rotated 45 deg Y).
	rot45 := [3]float64{0, 45, 0}
	poseYAML, err := scenelod.MarshalPoseYAML(&scenelod.PoseAsset{
		Version: scenelod.PoseAssetVersion,
		Name:    "strike",
		Bones: map[string]scenelod.BonePose{
			"Spine": {Rotation: &rot45},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "strike.pose.yaml"), poseYAML, 0o600); err != nil {
		t.Fatal(err)
	}

	specYAML := `
name: sword_slash
fps: 20
keys:
  - t: 0.0
    hold: 0.1
    bones:
      Spine: {rotation: [0, 0, 0]}
    morph: {smile: 0.0}
    ease: linear
  - t: 0.5
    pose: strike.pose.yaml
    morph: {smile: 1.0}
    ease: back-out
    event: hit
    event_payload: heavy
  - t: 1.0
    bones:
      Spine: {rotation: [0, 90, 0]}
    morph: {smile: 0.2}
    ease: step
`
	spec, err := animbvh.ParseTweenSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}
	an, rep, err := animbvh.BuildTweenClip(doc, animbvh.TweenOptions{
		Spec:    spec,
		BaseDir: dir,
	})
	if err != nil {
		t.Fatal(err)
	}
	if rep.Name != "sword_slash" || rep.Keys != 3 || rep.FPS != 20 || rep.Duration != 1.0 || rep.MorphTracks != 1 {
		t.Fatalf("unexpected tween report: %+v", rep)
	}
	if len(an.Events) != 1 || an.Events[0].Name != "hit" || an.Events[0].Payload != "heavy" || math.Abs(float64(an.Events[0].Time-0.5)) > 1e-4 {
		t.Fatalf("unexpected events: %+v", an.Events)
	}
	assertHemisphereContinuity(t, an)

	spineCh, ok := findChannel(an, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	// At t=0.0 (frame 0) and t=0.1 (frame 2, end of hold), Spine should still be 0 deg.
	for _, k := range []int{0, 1, 2} {
		if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, k), math3d.QuatIdentity()); errDeg > 0.1 {
			t.Errorf("frame %d (during hold) drifted from 0 deg: %g deg", k, errDeg)
		}
	}
	// At t=0.3 (frame 6, halfway through 0.1..0.5 linear segment), Spine should be 22.5 deg Y.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 6), animcore.RotY(22.5*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("t=0.3 expected 22.5 deg Y, error=%g deg", errDeg)
	}
	// At t=0.5 (frame 10), Spine should be 45 deg Y from strike.pose.yaml.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 10), animcore.RotY(45*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("t=0.5 expected 45 deg Y, error=%g deg", errDeg)
	}
	// Between t=0.5 and t=1.0 using back-out, around t=0.85 (frame 17, u=0.7), angle must overshoot > 90 deg!
	if ang := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 17), math3d.QuatIdentity()); ang <= 90.5 {
		t.Errorf("expected back-out overshoot > 90 deg at t=0.85, got %g deg", ang)
	}
	// At t=1.0 (frame 20), Spine settles at 90 deg Y.
	if errDeg := quatAngleDeg(animbvh.ReadQuat(spineCh.Values, 20), animcore.RotY(90*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("t=1.0 expected 90 deg Y, error=%g deg", errDeg)
	}

	// Verify morph channel interpolated smile: 0 at frame 0..2, 0.5 at frame 6, 1.0 at frame 10, 0.2 at frame 20.
	morphCh, ok := findChannel(an, 4, "weights")
	if !ok {
		t.Fatal("missing morph weights channel on Head")
	}
	if math.Abs(float64(morphCh.Values[0])) > 1e-4 || math.Abs(float64(morphCh.Values[6*2]-0.5)) > 1e-3 || math.Abs(float64(morphCh.Values[10*2]-1.0)) > 1e-3 || math.Abs(float64(morphCh.Values[20*2]-0.2)) > 1e-3 {
		t.Errorf("unexpected morph smile weights: f0=%g f6=%g f10=%g f20=%g", morphCh.Values[0], morphCh.Values[6*2], morphCh.Values[10*2], morphCh.Values[20*2])
	}

	// Validation errors.
	if _, err := animbvh.ParseTweenSpec([]byte("keys:\n  - {t: 0.5}\n  - {t: 0.2}\n")); err == nil {
		t.Error("expected error for decreasing key times")
	}
	if _, err := animbvh.ParseTweenSpec([]byte("keys:\n  - {t: 0.0, hold: 0.6}\n  - {t: 0.5}\n")); err == nil {
		t.Error("expected error for hold extending past next key")
	}
	if _, err := animbvh.ParseTweenSpec([]byte("keys:\n  - {t: 0.0, ease: nonexistent}\n  - {t: 0.5}\n")); err == nil {
		t.Error("expected error for invalid ease")
	}
}

func TestParseEnvelope(t *testing.T) {
	pts, err := animbvh.ParseEnvelope("0:0, 0.5:1, 1:0")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 || pts[1].Time != 0.5 || pts[1].Weight != 1 {
		t.Fatalf("unexpected parsed envelope: %+v", pts)
	}
	if _, err := animbvh.ParseEnvelope(""); err == nil {
		t.Error("expected error for empty envelope")
	}
	if _, err := animbvh.ParseEnvelope("0.5:1,0.2:0"); err == nil {
		t.Error("expected error for decreasing envelope times")
	}
	if _, err := animbvh.ParseEnvelope("badpair"); err == nil {
		t.Error("expected error for malformed pair")
	}
}

func TestParseRotLimits(t *testing.T) {
	if lim, err := animbvh.ParseRotLimits("-10,10,-15,15,-20,20"); err != nil || lim != [6]float64{-10, 10, -15, 15, -20, 20} {
		t.Errorf("limits %v, %v", lim, err)
	}
	if _, err := animbvh.ParseRotLimits("10,-10,0,0,0,0"); err == nil {
		t.Error("expected error when min > max")
	}
	if _, err := animbvh.ParseRotLimits("0,10,0"); err == nil {
		t.Error("expected error when fewer than 6 values")
	}
}
