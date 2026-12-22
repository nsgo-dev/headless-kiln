package animconstraints

import (
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animbvh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animrootmotion"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

// makeRootMotionTestDoc creates a simple humanoid-like rig with optional Root parent above Hips,
// plus a travelling + turning clip with vertical bounce, morph weights, and clip events.
func makeRootMotionTestDoc(t *testing.T, withRoot bool) *gltf.Document {
	t.Helper()
	var nodes []gltf.Node
	hipsIdx := 0
	spineIdx := 1
	meshIdx := 2
	if withRoot {
		nodes = []gltf.Node{
			{Name: "Root", Children: []int{1}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
			{Name: "Hips", Children: []int{2}, Translation: math3d.Vec3{Y: 0.9}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
			{Name: "Spine", Translation: math3d.Vec3{Y: 0.3}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
			{Name: "Face", Mesh: 0, Weights: []float32{0, 0}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		}
		hipsIdx = 1
		spineIdx = 2
		meshIdx = 3
	} else {
		nodes = []gltf.Node{
			{Name: "Hips", Children: []int{1}, Translation: math3d.Vec3{Y: 0.9}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
			{Name: "Spine", Translation: math3d.Vec3{Y: 0.3}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
			{Name: "Face", Mesh: 0, Weights: []float32{0, 0}, Scale: math3d.Vec3{X: 1, Y: 1, Z: 1}, Rotation: math3d.QuatIdentity()},
		}
	}

	// 1.0 s clip at 5 keys: Hips translates from (0, 0.9, 0) to (1.0, 0.9, 2.0) with a +0.1m Y bounce at t=0.5,
	// and turns +90 deg around Y from t=0 to t=1.
	times := []float32{0, 0.25, 0.5, 0.75, 1.0}
	var hipsPos, hipsRot, spineRot, morphVals []float32
	for _, ts := range times {
		u := float64(ts)
		y := 0.9 + 0.1*math.Sin(u*math.Pi)
		hipsPos = append(hipsPos, float32(1.0*u), float32(y), float32(2.0*u))
		q := animcore.RotY(u * math.Pi / 2).Mul(animcore.RotX(0.1 * math.Sin(u*math.Pi))).Norm()
		hipsRot = append(hipsRot, q.X, q.Y, q.Z, q.W)
		sq := animcore.RotX(u * 0.5).Norm()
		spineRot = append(spineRot, sq.X, sq.Y, sq.Z, sq.W)
		morphVals = append(morphVals, float32(u), float32(1-u))
	}

	evExtras, err := json.Marshal(map[string]any{
		"nsgo_events": []scenecore2.GLBClipEvent{
			{Time: 0.25, Name: "step_l", Payload: "left"},
			{Time: 0.75, Name: "step_r", Payload: "right"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	return &gltf.Document{
		Nodes: nodes,
		Meshes: []gltf.Mesh{
			{
				Name: "FaceMesh",
				Primitives: []gltf.Primitive{
					{Targets: []gltf.MorphTarget{{}, {}}},
				},
			},
		},
		Skins: []gltf.Skin{
			{Joints: []int{hipsIdx, spineIdx}},
		},
		Animations: []gltf.Animation{
			{
				Name:     "walk_turn",
				Duration: 1.0,
				Extras:   evExtras,
				Channels: []gltf.AnimationChannel{
					{TargetNode: hipsIdx, Path: gltf.PathTranslation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsPos, Stride: 3},
					{TargetNode: hipsIdx, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: hipsRot, Stride: 4},
					{TargetNode: spineIdx, Path: gltf.PathRotation, Interpolation: gltf.InterpolationLinear, Times: times, Values: spineRot, Stride: 4},
					{TargetNode: meshIdx, Path: gltf.PathWeights, Interpolation: gltf.InterpolationLinear, Times: times, Values: morphVals, Stride: 2},
				},
			},
		},
	}
}

func TestSpeedCurvePresets(t *testing.T) {
	doc := makeRootMotionTestDoc(t, false)

	// 1. Hitstop: 1.0s clip with 0.25s hold at 0.5 -> duration 1.25s.
	anHit, repHit, err := animrootmotion.ApplySpeedCurve(doc, animrootmotion.SpeedCurveOptions{
		Clip:        "walk_turn",
		Curve:       animrootmotion.SpeedCurveHitstop,
		HitstopAt:   0.5,
		HitstopHold: 0.25,
		FPS:         20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(repHit.Duration-1.25) > 1e-5 || repHit.SourceDuration != 1.0 {
		t.Fatalf("unexpected hitstop report: %+v", repHit)
	}
	// Events: step_l at 0.25 stays 0.25; step_r at 0.75 shifts to 1.00!
	if len(anHit.Events) != 2 {
		t.Fatalf("expected 2 events, got %+v", anHit.Events)
	}
	if math.Abs(float64(anHit.Events[0].Time)-0.25) > 1e-4 {
		t.Errorf("step_l time=%g, want 0.25", anHit.Events[0].Time)
	}
	if math.Abs(float64(anHit.Events[1].Time)-1.0) > 1e-4 {
		t.Errorf("step_r time=%g, want 1.00", anHit.Events[1].Time)
	}
	// Verify pose is frozen between t=0.50 and t=0.75 (frames 10..15 at 20 fps).
	posCh, ok := findChannel(anHit, 0, "translation")
	if !ok {
		t.Fatal("missing translation channel")
	}
	pHoldStart := animbvh.ReadVec3(posCh.Values, 10)
	for k := 11; k <= 15; k++ {
		pk := animbvh.ReadVec3(posCh.Values, k)
		if pk.Sub(pHoldStart).Len() > 1e-4 {
			t.Errorf("frame %d (t=%.2f): pose moved during hitstop hold: %v vs %v", k, anHit.Times[k], pk, pHoldStart)
		}
	}
	// Morph weights preserved.
	if _, ok := findChannel(anHit, 2, "weights"); !ok {
		t.Fatal("morph weights not preserved in speedcurve")
	}

	// 2. Ease-in: s = u^2, so source event at s=0.25 maps to u=0.5 (t=0.5s).
	anIn, repIn, err := animrootmotion.ApplySpeedCurve(doc, animrootmotion.SpeedCurveOptions{
		Clip:  "walk_turn",
		Curve: animrootmotion.SpeedCurveEaseIn,
		FPS:   20,
	})
	if err != nil {
		t.Fatal(err)
	}
	if repIn.Duration != 1.0 {
		t.Fatalf("unexpected ease-in duration: %g", repIn.Duration)
	}
	if math.Abs(float64(anIn.Events[0].Time)-0.5) > 1e-4 {
		t.Errorf("ease-in event at s=0.25 mapped to %g, want 0.5", anIn.Events[0].Time)
	}

	// 3. Ease-out & Ease-in-out smoke + event monotonicity.
	for _, curve := range []string{animrootmotion.SpeedCurveEaseOut, animrootmotion.SpeedCurveEaseInOut} {
		an, _, err := animrootmotion.ApplySpeedCurve(doc, animrootmotion.SpeedCurveOptions{Clip: "walk_turn", Curve: curve, FPS: 20})
		if err != nil {
			t.Fatalf("curve %s: %v", curve, err)
		}
		if len(an.Events) != 2 || an.Events[0].Time >= an.Events[1].Time {
			t.Errorf("curve %s: invalid remapped events %+v", curve, an.Events)
		}
	}

	// 4. Custom points: "0:0,0.3:0.6,0.5:0.65,1:1"
	pts, err := animrootmotion.ParseSpeedCurvePoints("0:0,0.3:0.6,0.5:0.65,1:1")
	if err != nil {
		t.Fatal(err)
	}
	anCust, _, err := animrootmotion.ApplySpeedCurve(doc, animrootmotion.SpeedCurveOptions{
		Clip:   "walk_turn",
		Curve:  animrootmotion.SpeedCurveCustom,
		Points: pts,
		FPS:    20,
	})
	if err != nil {
		t.Fatal(err)
	}
	// Source event at s=0.25 lies on segment (0,0)->(0.3,0.6), so u = 0.25/0.6 * 0.3 = 0.125.
	if math.Abs(float64(anCust.Events[0].Time)-0.125) > 1e-4 {
		t.Errorf("custom event at s=0.25 mapped to %g, want 0.125", anCust.Events[0].Time)
	}
}

func TestFixFlips(t *testing.T) {
	// 1. Direct FixQuatFlips on a GLBNodeAnimation with alternating hemisphere flips.
	q0 := animcore.RotY(0.1).Norm()
	q1 := animcore.RotY(0.2).Norm()
	q1Neg := math3d.Quat{X: -q1.X, Y: -q1.Y, Z: -q1.Z, W: -q1.W}
	q2 := animcore.RotY(0.3).Norm()
	q3 := animcore.RotY(0.4).Norm()
	q3Neg := math3d.Quat{X: -q3.X, Y: -q3.Y, Z: -q3.Z, W: -q3.W}

	an := scenecore4.GLBNodeAnimation{
		Name:  "flipped",
		Times: []float32{0, 0.25, 0.5, 0.75},
		Channels: []scenecore2.GLBNodeChannel{
			{
				Node: 0,
				Path: "rotation",
				Values: []float32{
					q0.X, q0.Y, q0.Z, q0.W,
					q1Neg.X, q1Neg.Y, q1Neg.Z, q1Neg.W,
					q2.X, q2.Y, q2.Z, q2.W,
					q3Neg.X, q3Neg.Y, q3Neg.Z, q3Neg.W,
				},
			},
		},
	}
	fixed := animrootmotion.FixQuatFlips(&an)
	if fixed != 2 {
		t.Fatalf("expected 2 flipped keys fixed, got %d", fixed)
	}
	assertHemisphereContinuity(t, an)
	// Orientation must be preserved (dot product magnitude == 1).
	for k, want := range []math3d.Quat{q0, q1, q2, q3} {
		got := animbvh.ReadQuat(an.Channels[0].Values, k)
		if math.Abs(float64(got.Dot(want))) < 0.99999 {
			t.Errorf("frame %d orientation changed: got %v want %v", k, got, want)
		}
	}

	// 2. ApplyFCurve with only FixFlips on a doc containing raw quaternion hemisphere flips.
	doc := makeRootMotionTestDoc(t, false)
	// Inject 2 hemisphere flips into hips rotation channel of source doc.
	rotCh := &doc.Animations[0].Channels[1]
	for _, k := range []int{1, 3} {
		for m := range 4 {
			rotCh.Values[k*4+m] = -rotCh.Values[k*4+m]
		}
	}
	outAn, rep, err := animrootmotion.ApplyFCurve(doc, animbvh.FCurveOptions{
		Clip:     "walk_turn",
		FPS:      20,
		FixFlips: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !rep.FixFlips || rep.FlipsFixed < 2 {
		t.Fatalf("expected FixFlips report with >=2 flips fixed, got %+v", rep)
	}
	assertHemisphereContinuity(t, outAn)
}
