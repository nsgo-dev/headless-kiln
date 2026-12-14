package anim

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func TestEaseAllCurves(t *testing.T) {
	curves := []string{"linear", "sine", "quad", "cubic", "quart", "quint", "expo", "circ", "back", "bounce", "elastic"}
	dirs := []string{EaseDirIn, EaseDirOut, EaseDirInOut}

	for _, c := range curves {
		// Default direction must match in-out.
		vDef, err := EvalEase(c, 0.37)
		if err != nil {
			t.Fatalf("EvalEase(%q): %v", c, err)
		}
		vIO, err := EvalEaseCurve(c, EaseDirInOut, 0.37)
		if err != nil {
			t.Fatalf("EvalEaseCurve(%q, in-out): %v", c, err)
		}
		if math.Abs(vDef-vIO) > 1e-12 {
			t.Errorf("%s default dir != in-out: %g vs %g", c, vDef, vIO)
		}

		for _, d := range dirs {
			spec := c + "-" + d
			if c == "linear" {
				spec = "linear"
			}
			v0, err := EvalEase(spec, 0)
			if err != nil {
				t.Fatalf("EvalEase(%q, 0): %v", spec, err)
			}
			v1, err := EvalEase(spec, 1)
			if err != nil {
				t.Fatalf("EvalEase(%q, 1): %v", spec, err)
			}
			if math.Abs(v0) > 1e-9 || math.Abs(v1-1) > 1e-9 {
				t.Errorf("%s endpoints: f(0)=%g f(1)=%g (want 0, 1)", spec, v0, v1)
			}
			// Midpoint symmetry for in-out.
			if d == EaseDirInOut {
				vm, err := EvalEase(spec, 0.5)
				if err != nil {
					t.Fatalf("EvalEase(%q, 0.5): %v", spec, err)
				}
				if math.Abs(vm-0.5) > 1e-9 {
					t.Errorf("%s midpoint f(0.5)=%g (want 0.5)", spec, vm)
				}
			}
		}
	}

	// Step / constant holds 0 until t == 1.
	for _, s := range []string{"step", "constant"} {
		for _, u := range []float64{0, 0.25, 0.5, 0.999} {
			v, err := EvalEase(s, u)
			if err != nil || v != 0 {
				t.Errorf("%s(%g) = %g, %v (want 0)", s, u, v, err)
			}
		}
		if v, err := EvalEase(s, 1); err != nil || v != 1 {
			t.Errorf("%s(1) = %g, %v (want 1)", s, v, err)
		}
	}

	// Monotonic in < linear < out at t = 0.25 for sine..circ.
	for _, c := range []string{"sine", "quad", "cubic", "quart", "quint", "expo", "circ"} {
		vin, _ := EvalEase(c+"-in", 0.25)
		vout, _ := EvalEase(c+"-out", 0.25)
		if !(vin < 0.25 && vout > 0.25) {
			t.Errorf("%s at 0.25: in=%g out=%g (want in < 0.25 < out)", c, vin, vout)
		}
	}

	// Back and elastic must overshoot/undershoot.
	if v, _ := EvalEase("back-in", 0.3); v >= 0 {
		t.Errorf("back-in(0.3) = %g, expected < 0 undershoot", v)
	}
	if v, _ := EvalEase("back-out", 0.7); v <= 1 {
		t.Errorf("back-out(0.7) = %g, expected > 1 overshoot", v)
	}
	if v, _ := EvalEase("elastic-out", 0.15); v <= 1 {
		t.Errorf("elastic-out(0.15) = %g, expected > 1 overshoot", v)
	}
	if v, _ := EvalEase("elastic-in", 0.85); v >= 0 {
		t.Errorf("elastic-in(0.85) = %g, expected < 0 undershoot", v)
	}

	// Bounce stays within [0, 1].
	for i := range 101 {
		u := float64(i) / 100.0
		v, err := EvalEase("bounce-out", u)
		if err != nil || v < -1e-9 || v > 1+1e-9 {
			t.Errorf("bounce-out(%g) = %g, %v (out of [0,1])", u, v, err)
		}
	}

	// Invalid curve returns error.
	if _, err := EvalEase("bogus-in", 0.5); err == nil {
		t.Error("expected error for unknown easing curve")
	}
}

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
	poseYAML, err := scene.MarshalPoseYAML(&scene.PoseAsset{
		Version: scene.PoseAssetVersion,
		Name:    "strike",
		Bones: map[string]scene.BonePose{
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
	spec, err := ParseTweenSpec([]byte(specYAML))
	if err != nil {
		t.Fatal(err)
	}
	an, rep, err := BuildTweenClip(doc, TweenOptions{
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
		if errDeg := quatAngleDeg(readQuat(spineCh.Values, k), math3d.QuatIdentity()); errDeg > 0.1 {
			t.Errorf("frame %d (during hold) drifted from 0 deg: %g deg", k, errDeg)
		}
	}
	// At t=0.3 (frame 6, halfway through 0.1..0.5 linear segment), Spine should be 22.5 deg Y.
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 6), rotY(22.5*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("t=0.3 expected 22.5 deg Y, error=%g deg", errDeg)
	}
	// At t=0.5 (frame 10), Spine should be 45 deg Y from strike.pose.yaml.
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 10), rotY(45*math.Pi/180)); errDeg > 0.2 {
		t.Errorf("t=0.5 expected 45 deg Y, error=%g deg", errDeg)
	}
	// Between t=0.5 and t=1.0 using back-out, around t=0.85 (frame 17, u=0.7), angle must overshoot > 90 deg!
	if ang := quatAngleDeg(readQuat(spineCh.Values, 17), math3d.QuatIdentity()); ang <= 90.5 {
		t.Errorf("expected back-out overshoot > 90 deg at t=0.85, got %g deg", ang)
	}
	// At t=1.0 (frame 20), Spine settles at 90 deg Y.
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 20), rotY(90*math.Pi/180)); errDeg > 0.2 {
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
	if _, err := ParseTweenSpec([]byte("keys:\n  - {t: 0.5}\n  - {t: 0.2}\n")); err == nil {
		t.Error("expected error for decreasing key times")
	}
	if _, err := ParseTweenSpec([]byte("keys:\n  - {t: 0.0, hold: 0.6}\n  - {t: 0.5}\n")); err == nil {
		t.Error("expected error for hold extending past next key")
	}
	if _, err := ParseTweenSpec([]byte("keys:\n  - {t: 0.0, ease: nonexistent}\n  - {t: 0.5}\n")); err == nil {
		t.Error("expected error for invalid ease")
	}
}

func TestCycleModifiers(t *testing.T) {
	doc := makeNLATestDoc(t)
	// Add a travelling 1s clip where Hips moves from Z=0 to Z=1.5 and Spine rotates 0 -> 30 deg Y, with an event at t=0.25.
	doc.Animations = append(doc.Animations, gltf.Animation{
		Name:     "travel",
		Duration: 1.0,
		Channels: []gltf.AnimationChannel{
			{
				TargetNode: 0, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear,
				Times: []float32{0, 1}, Values: []float32{0, 1, 0, 0, 1, 1.5}, Stride: 3,
			},
			{
				TargetNode: 1, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear,
				Times: []float32{0, 1},
				Values: func() []float32 {
					q0, q1 := math3d.QuatIdentity(), rotY(30*math.Pi/180).Norm()
					return []float32{q0.X, q0.Y, q0.Z, q0.W, q1.X, q1.Y, q1.Z, q1.W}
				}(),
				Stride: 4,
			},
		},
		Extras: json.RawMessage(`{"events":[{"time":0.25,"name":"step"}]}`),
	})

	// 1. repeat-offset with 3 cycles: duration = 3.0s, Hips Z goes 0 -> 4.5 continuously.
	anOff, repOff, err := ApplyFCurve(doc, FCurveOptions{
		Clip:       "travel",
		FPS:        20,
		Cycles:     CycleRepeatOffset,
		CycleCount: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repOff.Cycles != CycleRepeatOffset || repOff.CycleCount != 3 || math.Abs(repOff.Duration-3.0) > 1e-6 {
		t.Fatalf("unexpected repeat-offset report: %+v", repOff)
	}
	if len(anOff.Events) != 3 {
		t.Fatalf("expected 3 repeated events, got %+v", anOff.Events)
	}
	posCh, ok := findChannel(anOff, 0, "translation")
	if !ok {
		t.Fatal("missing Hips translation channel")
	}
	last := len(anOff.Times) - 1
	if z := readVec3(posCh.Values, last).Z; math.Abs(float64(z-4.5)) > 1e-3 {
		t.Errorf("repeat-offset end Z = %g, want 4.5", z)
	}
	// At cycle 1 boundary (t=1.0, frame 20), Z should be 1.5.
	if z := readVec3(posCh.Values, 20).Z; math.Abs(float64(z-1.5)) > 1e-3 {
		t.Errorf("repeat-offset t=1.0 Z = %g, want 1.5", z)
	}

	// 2. repeat with 2 cycles: end Z returns to 1.5 (no accumulation).
	anRep, _, err := ApplyFCurve(doc, FCurveOptions{
		Clip:       "travel",
		FPS:        20,
		Cycles:     CycleRepeat,
		CycleCount: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	posRep, _ := findChannel(anRep, 0, "translation")
	if z := readVec3(posRep.Values, len(anRep.Times)-1).Z; math.Abs(float64(z-1.5)) > 1e-3 {
		t.Errorf("repeat end Z = %g, want 1.5", z)
	}

	// 3. mirrored with 2 cycles: forward 0..1s (0 -> 1.5), backward 1..2s (1.5 -> 0), events at 0.25 and 1.75.
	anMir, repMir, err := ApplyFCurve(doc, FCurveOptions{
		Clip:       "travel",
		FPS:        20,
		Cycles:     CycleMirrored,
		CycleCount: 2,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repMir.Duration != 2.0 || len(anMir.Events) != 2 {
		t.Fatalf("unexpected mirrored report/events: %+v / %+v", repMir, anMir.Events)
	}
	if math.Abs(float64(anMir.Events[0].Time-0.25)) > 1e-4 || math.Abs(float64(anMir.Events[1].Time-1.75)) > 1e-4 {
		t.Errorf("mirrored events = %+v, want times 0.25 and 1.75", anMir.Events)
	}
	posMir, _ := findChannel(anMir, 0, "translation")
	if zMid := readVec3(posMir.Values, 20).Z; math.Abs(float64(zMid-1.5)) > 1e-3 {
		t.Errorf("mirrored midpoint Z = %g, want 1.5", zMid)
	}
	if zEnd := readVec3(posMir.Values, len(anMir.Times)-1).Z; math.Abs(float64(zEnd)) > 1e-3 {
		t.Errorf("mirrored end Z = %g, want 0", zEnd)
	}
}

func TestEnvelopeModifier(t *testing.T) {
	pts, err := ParseEnvelope("0:0, 0.5:1, 1:0")
	if err != nil {
		t.Fatal(err)
	}
	if len(pts) != 3 || pts[1].Time != 0.5 || pts[1].Weight != 1 {
		t.Fatalf("unexpected parsed envelope: %+v", pts)
	}

	doc := makeNLATestDoc(t)
	// In "base", Spine (node 1) is constantly 20 deg Y, LeftUpperLeg (node 11) goes 0 -> 40 deg X.
	// Apply envelope 0:0,0.5:1,1:0 only to upper_body.
	an, rep, err := ApplyFCurve(doc, FCurveOptions{
		Clip:         "base",
		Mask:         "upper_body",
		MaskChildren: true,
		FPS:          20,
		Envelope:     pts,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(rep.Envelope) != 3 {
		t.Fatalf("expected 3 envelope points in report, got %+v", rep.Envelope)
	}
	spineCh, ok := findChannel(an, 1, "rotation")
	if !ok {
		t.Fatal("missing Spine rotation channel")
	}
	// At t=0 (frame 0) and t=1 (frame 20), weight=0 -> Spine is at rest (0 deg).
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 0), math3d.QuatIdentity()); errDeg > 0.1 {
		t.Errorf("t=0 Spine should be attenuated to rest, err=%g deg", errDeg)
	}
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 20), math3d.QuatIdentity()); errDeg > 0.1 {
		t.Errorf("t=1 Spine should be attenuated to rest, err=%g deg", errDeg)
	}
	// At t=0.5 (frame 10), weight=1 -> Spine is at full 20 deg Y.
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 10), rotY(20*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("t=0.5 Spine should be 20 deg Y, err=%g deg", errDeg)
	}
	// At t=0.25 (frame 5), weight=0.5 -> Spine is at 10 deg Y.
	if errDeg := quatAngleDeg(readQuat(spineCh.Values, 5), rotY(10*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("t=0.25 Spine should be 10 deg Y, err=%g deg", errDeg)
	}
	// Unmasked LeftUpperLeg at t=1 (frame 20) stays 40 deg X.
	legCh, ok := findChannel(an, 11, "rotation")
	if !ok {
		t.Fatal("missing LeftUpperLeg rotation channel")
	}
	if errDeg := quatAngleDeg(readQuat(legCh.Values, 20), rotX(40*math.Pi/180)); errDeg > 0.1 {
		t.Errorf("unmasked leg should remain 40 deg X, err=%g deg", errDeg)
	}

	// ParseEnvelope error cases.
	if _, err := ParseEnvelope(""); err == nil {
		t.Error("expected error for empty envelope")
	}
	if _, err := ParseEnvelope("0.5:1,0.2:0"); err == nil {
		t.Error("expected error for decreasing envelope times")
	}
	if _, err := ParseEnvelope("badpair"); err == nil {
		t.Error("expected error for malformed pair")
	}
}
