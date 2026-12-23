package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aposRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

// aposMakeTestGLB builds a valid GLB with:
//   - 3 nodes:
//     0: "Root" (mesh 0 with 2 morph targets, children [1, 2])
//     1: "Arm"  (translation [0, 1, 0])
//     2: "MatNode" (defined with column-major matrix: translate (2,3,4), scale (1,1,1))
//   - 2 clips:
//     0: "swing" (1.0s):
//   - node 0 translation LINEAR: (0,0,0) -> (2,0,0) -> (4,0,0) at t=0, 0.5, 1.0
//   - node 0 rotation LINEAR: yaw 0 -> -yaw 90 (antipodal sign flip) at t=0, 1.0
//   - node 0 weights LINEAR: [0, 1] -> [1, 0] at t=0, 1.0
//   - node 1 scale STEP: (1,1,1) -> (2,2,2) -> (3,3,3) at t=0, 0.5, 1.0
//   - node 1 translation CUBICSPLINE: (0,0,0) -> (0,4,0) at t=0, 1.0 with zero tangents
//   - node 2 translation LINEAR: (2,3,4) -> (6,3,4) at t=0, 1.0
//     1: "idle" (2.0s):
//   - node 0 translation LINEAR: (0,0,0) -> (0,1,0) at t=0, 2.0
func aposMakeTestGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	var bufferViews []map[string]any
	var accessors []map[string]any

	addFloatAcc := func(vals []float32, typ string, comps int, minmax bool) int {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vals {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(vals) * 4,
		})
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": 5126,
			"count":         len(vals) / comps,
			"type":          typ,
		}
		if minmax && len(vals) > 0 {
			lo, hi := vals[0], vals[0]
			for _, v := range vals[1:] {
				lo = min(lo, v)
				hi = max(hi, v)
			}
			acc["min"] = []float32{lo}
			acc["max"] = []float32{hi}
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	t0Acc := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)
	t1Acc := addFloatAcc([]float32{0, 0, 0.1, 0, 0, 0.1, 0, 0, 0.1}, "VEC3", 3, false)

	t3 := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)
	t2 := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)

	rootTrans := addFloatAcc([]float32{
		0, 0, 0,
		2, 0, 0,
		4, 0, 0,
	}, "VEC3", 3, false)

	q0 := aposRotY(0)
	q90 := aposRotY(90)
	// Negate q90 to test shortest-path SLERP across double cover.
	rootRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		-q90[0], -q90[1], -q90[2], -q90[3],
	}, "VEC4", 4, false)

	rootWeights := addFloatAcc([]float32{
		0, 1,
		1, 0,
	}, "SCALAR", 1, false)

	armScaleStep := addFloatAcc([]float32{
		1, 1, 1,
		2, 2, 2,
		3, 3, 3,
	}, "VEC3", 3, false)

	// CUBICSPLINE: [inTangent, value, outTangent] per keyframe.
	// With zero tangents, Hermite at u=0.5 is 0.5*(v0+v1) = (0, 2, 0),
	// and at u=0.25 is (2*u^3 - 3*u^2 + 1)*v0 + (-2*u^3 + 3*u^2)*v1 = 0.15625 * 4 = 0.625.
	armTransCubic := addFloatAcc([]float32{
		0, 0, 0, 0, 0, 0, 0, 0, 0,
		0, 0, 0, 0, 4, 0, 0, 0, 0,
	}, "VEC3", 3, false)

	matNodeTrans := addFloatAcc([]float32{
		2, 3, 4,
		6, 3, 4,
	}, "VEC3", 3, false)

	idleTimes := addFloatAcc([]float32{0.0, 2.0}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 1, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1, 2}},
			{"name": "Arm", "translation": []float32{0, 1, 0}},
			{
				"name": "MatNode",
				"matrix": []float64{
					1, 0, 0, 0,
					0, 1, 0, 0,
					0, 0, 1, 0,
					2, 3, 4, 1,
				},
			},
		},
		"meshes": []map[string]any{
			{
				"name":    "Tri",
				"weights": []float32{0, 0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": t0Acc},
							{"POSITION": t1Acc},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "swing",
				"samplers": []map[string]any{
					{"input": t3, "output": rootTrans, "interpolation": "LINEAR"},
					{"input": t2, "output": rootRot, "interpolation": "LINEAR"},
					{"input": t2, "output": rootWeights, "interpolation": "LINEAR"},
					{"input": t3, "output": armScaleStep, "interpolation": "STEP"},
					{"input": t2, "output": armTransCubic, "interpolation": "CUBICSPLINE"},
					{"input": t2, "output": matNodeTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "weights"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "scale"}},
					{"sampler": 4, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 5, "target": map[string]any{"node": 2, "path": "translation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimes, "output": idleTrans, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(jb, bin)
}

func aposCheckNear(t *testing.T, label string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s: got %.6f, want %.6f (tol %.6f)", label, got, want, tol)
	}
}

func TestAnimPoseParseMode(t *testing.T) {
	if m, err := ParseAnimPoseMode("clip"); err != nil || m != AnimPoseModeClip {
		t.Fatalf("ParseAnimPoseMode(clip) = %q, %v", m, err)
	}
	if m, err := ParseAnimPoseMode(" REST "); err != nil || m != AnimPoseModeRest {
		t.Fatalf("ParseAnimPoseMode(REST) = %q, %v", m, err)
	}
	if _, err := ParseAnimPoseMode("invalid"); err == nil {
		t.Fatal("expected error for invalid mode")
	}
}

func TestAnimPoseClipModeAppendAndInterpolation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Without -clip a model of several clips is ambiguous.
	if _, err := ExtractAnimPoseGLB(inPath, outPath, AnimPoseOptions{Phase: 0.25, HasPhase: true}); err == nil || !strings.Contains(err.Error(), "swing, idle") {
		t.Fatalf("no clip of two: err = %v, want one listing swing, idle", err)
	}

	// Sample at phase=0.25 (t=0.25s) of clip "swing".
	rep, err := ExtractAnimPoseGLB(inPath, outPath, AnimPoseOptions{
		Clip:     "swing",
		Phase:    0.25,
		HasPhase: true,
	})
	if err != nil {
		t.Fatalf("ExtractAnimPoseGLB: %v", err)
	}

	if rep.Mode != AnimPoseModeClip {
		t.Fatalf("mode = %q, want clip", rep.Mode)
	}
	if rep.SourceClip != "swing" {
		t.Fatalf("sourceClip = %q, want swing", rep.SourceClip)
	}
	if rep.OutputClip != "swing_pose" {
		t.Fatalf("outputClip = %q, want swing_pose", rep.OutputClip)
	}
	if !rep.Append {
		t.Fatalf("expected append=true by default")
	}
	if rep.TotalAnimations != 3 {
		t.Fatalf("totalAnimations = %d, want 3", rep.TotalAnimations)
	}
	if rep.ChannelsPosed != 6 || rep.NodesPosed != 3 {
		t.Fatalf("posed = %d channels / %d nodes, want 6 / 3", rep.ChannelsPosed, rep.NodesPosed)
	}
	aposCheckNear(t, "sampleTime", rep.SampleTime, 0.25, 1e-5)
	aposCheckNear(t, "samplePhase", rep.SamplePhase, 0.25, 1e-5)
	aposCheckNear(t, "outputDuration", rep.OutputDuration, 0.033333, 1e-6)

	outGLB, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("animations = %d, want 3", len(doc.Animations))
	}
	if doc.Animations[0].Name != "swing" || doc.Animations[1].Name != "idle" || doc.Animations[2].Name != "swing_pose" {
		t.Fatalf("animation names = [%s, %s, %s]", doc.Animations[0].Name, doc.Animations[1].Name, doc.Animations[2].Name)
	}

	pose := doc.Animations[2]
	if len(pose.Channels) != 6 {
		t.Fatalf("pose channels = %d, want 6", len(pose.Channels))
	}
	for _, ch := range pose.Channels {
		if len(ch.Times) != 2 {
			t.Fatalf("channel node=%d path=%s has %d keyframes, want 2", ch.TargetNode, ch.Path, len(ch.Times))
		}
		aposCheckNear(t, "t0", float64(ch.Times[0]), 0, 1e-6)
		aposCheckNear(t, "t1", float64(ch.Times[1]), 0.033333, 1e-5)
		// Keyframes 0 and 1 must be identical.
		for k := 0; k < ch.Stride; k++ {
			if ch.Values[k] != ch.Values[ch.Stride+k] {
				t.Fatalf("channel node=%d path=%s keyframe 0 != keyframe 1 at comp %d", ch.TargetNode, ch.Path, k)
			}
		}

		switch {
		case ch.TargetNode == 0 && ch.Path == gltf.PathTranslation:
			// LINEAR: at t=0.25, X = 1.0
			aposCheckNear(t, "root.trans.x", float64(ch.Values[0]), 1.0, 1e-4)
		case ch.TargetNode == 0 && ch.Path == gltf.PathRotation:
			// Shortest-path SLERP: 0 -> 90 deg at u=0.25 => 22.5 deg around Y
			wantQ := aposRotY(22.5)
			dot := math.Abs(float64(ch.Values[0]*wantQ[0] + ch.Values[1]*wantQ[1] + ch.Values[2]*wantQ[2] + ch.Values[3]*wantQ[3]))
			aposCheckNear(t, "root.rot dot(22.5deg)", dot, 1.0, 1e-4)
		case ch.TargetNode == 0 && ch.Path == gltf.PathWeights:
			// LINEAR weights: [0,1] -> [1,0] at u=0.25 => [0.25, 0.75]
			aposCheckNear(t, "root.weights[0]", float64(ch.Values[0]), 0.25, 1e-4)
			aposCheckNear(t, "root.weights[1]", float64(ch.Values[1]), 0.75, 1e-4)
		case ch.TargetNode == 1 && ch.Path == gltf.PathScale:
			// STEP: at t=0.25 (< 0.5), holds (1,1,1)
			aposCheckNear(t, "arm.scale.x", float64(ch.Values[0]), 1.0, 1e-4)
		case ch.TargetNode == 1 && ch.Path == gltf.PathTranslation:
			// CUBICSPLINE: at u=0.25 with zero tangents, (-2*u^3 + 3*u^2)*4 = 0.625
			aposCheckNear(t, "arm.trans.y", float64(ch.Values[1]), 0.625, 1e-4)
		case ch.TargetNode == 2 && ch.Path == gltf.PathTranslation:
			// LINEAR: (2,3,4) -> (6,3,4) at u=0.25 => (3,3,4)
			aposCheckNear(t, "matNode.trans.x", float64(ch.Values[0]), 3.0, 1e-4)
		}
	}
}

func TestAnimPoseClipModeReplaceAndCustomName(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := ExtractAnimPoseGLB(inPath, outPath, AnimPoseOptions{
		Clip:           "idle",
		Time:           1.0,
		HasTime:        true,
		Mode:           AnimPoseModeClip,
		Name:           "aim_center",
		Duration:       0.1,
		Append:         false,
		AppendExplicit: true,
	})
	if err != nil {
		t.Fatalf("ExtractAnimPoseGLB: %v", err)
	}
	if rep.TotalAnimations != 1 || rep.OutputClip != "aim_center" || rep.Append {
		t.Fatalf("unexpected report: %+v", rep)
	}
	aposCheckNear(t, "samplePhase", rep.SamplePhase, 0.5, 1e-5)

	outGLB, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "aim_center" {
		t.Fatalf("got %d animations, want 1 named aim_center", len(doc.Animations))
	}
	aposCheckNear(t, "idle.trans.y", float64(doc.Animations[0].Channels[0].Values[1]), 0.5, 1e-4)
}

func TestAnimPoseTimeClamping(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Time beyond clip duration clamps to dur (1.0s).
	rep, err := ExtractAnimPoseGLB(inPath, outPath, AnimPoseOptions{
		Clip:    "swing",
		Time:    99.0,
		HasTime: true,
	})
	if err != nil {
		t.Fatalf("ExtractAnimPoseGLB: %v", err)
	}
	aposCheckNear(t, "clamped sampleTime", rep.SampleTime, 1.0, 1e-5)
	aposCheckNear(t, "clamped samplePhase", rep.SamplePhase, 1.0, 1e-5)

	// Negative time clamps to 0.
	repNeg, err := ExtractAnimPoseGLB(inPath, outPath, AnimPoseOptions{
		Clip:    "swing",
		Time:    -5.0,
		HasTime: true,
	})
	if err != nil {
		t.Fatalf("ExtractAnimPoseGLB negative time: %v", err)
	}
	aposCheckNear(t, "clamped negative time", repNeg.SampleTime, 0.0, 1e-5)
}

func TestAnimPoseRestModeKeepAndStripAnims(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outKeep := filepath.Join(dir, "rest_keep.glb")
	outStrip := filepath.Join(dir, "rest_strip.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Rest mode keeping animations at phase=0.5.
	repKeep, err := ExtractAnimPoseGLB(inPath, outKeep, AnimPoseOptions{
		Clip:       "swing",
		Phase:      0.5,
		HasPhase:   true,
		Mode:       AnimPoseModeRest,
		StripAnims: false,
	})
	if err != nil {
		t.Fatalf("rest keep: %v", err)
	}
	if repKeep.Mode != AnimPoseModeRest || repKeep.TotalAnimations != 2 || repKeep.StripAnims {
		t.Fatalf("unexpected rest keep report: %+v", repKeep)
	}

	docKeep, err := gltf.Load(aposMustReadFile(t, outKeep), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(docKeep.Animations) != 2 {
		t.Fatalf("expected 2 preserved animations, got %d", len(docKeep.Animations))
	}
	// Root translation at t=0.5 is (2,0,0), rotation is 45 deg Y, weights are [0.5, 0.5].
	aposCheckNear(t, "Root.Translation.X", float64(docKeep.Nodes[0].Translation.X), 2.0, 1e-4)
	wantQ := aposRotY(45)
	gotQ := docKeep.Nodes[0].Rotation
	dot := math.Abs(float64(gotQ.X*wantQ[0] + gotQ.Y*wantQ[1] + gotQ.Z*wantQ[2] + gotQ.W*wantQ[3]))
	aposCheckNear(t, "Root.Rotation dot(45deg)", dot, 1.0, 1e-4)
	if len(docKeep.Nodes[0].Weights) != 2 {
		t.Fatalf("Root.Weights len = %d, want 2", len(docKeep.Nodes[0].Weights))
	}
	aposCheckNear(t, "Root.Weights[0]", float64(docKeep.Nodes[0].Weights[0]), 0.5, 1e-4)
	aposCheckNear(t, "Root.Weights[1]", float64(docKeep.Nodes[0].Weights[1]), 0.5, 1e-4)
	// Arm at t=0.5: STEP scale is (2,2,2), CUBICSPLINE translation is (0,2,0).
	aposCheckNear(t, "Arm.Scale.X", float64(docKeep.Nodes[1].Scale.X), 2.0, 1e-4)
	aposCheckNear(t, "Arm.Translation.Y", float64(docKeep.Nodes[1].Translation.Y), 2.0, 1e-4)
	// MatNode originally had a matrix; at t=0.5 translation is (4,3,4) and HasMatrix should be false.
	if docKeep.Nodes[2].HasMatrix {
		t.Fatalf("expected MatNode matrix to be decomposed into TRS")
	}
	aposCheckNear(t, "MatNode.Translation.X", float64(docKeep.Nodes[2].Translation.X), 4.0, 1e-4)
	aposCheckNear(t, "MatNode.Translation.Y", float64(docKeep.Nodes[2].Translation.Y), 3.0, 1e-4)
	aposCheckNear(t, "MatNode.Translation.Z", float64(docKeep.Nodes[2].Translation.Z), 4.0, 1e-4)

	// Rest mode stripping animations.
	repStrip, err := ExtractAnimPoseGLB(inPath, outStrip, AnimPoseOptions{
		Clip:       "swing",
		Phase:      0.5,
		HasPhase:   true,
		Mode:       AnimPoseModeRest,
		StripAnims: true,
	})
	if err != nil {
		t.Fatalf("rest strip: %v", err)
	}
	if repStrip.TotalAnimations != 0 || !repStrip.StripAnims {
		t.Fatalf("unexpected rest strip report: %+v", repStrip)
	}
	docStrip, err := gltf.Load(aposMustReadFile(t, outStrip), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(docStrip.Animations) != 0 {
		t.Fatalf("expected 0 animations after strip, got %d", len(docStrip.Animations))
	}
	if len(docStrip.Meshes) != 1 {
		t.Fatalf("expected mesh preserved, got %d", len(docStrip.Meshes))
	}
	aposCheckNear(t, "stripped Root.Translation.X", float64(docStrip.Nodes[0].Translation.X), 2.0, 1e-4)
}

func TestAnimPoseDeterministic(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	for _, mode := range []AnimPoseMode{AnimPoseModeClip, AnimPoseModeRest} {
		out1 := filepath.Join(dir, string(mode)+"_1.glb")
		out2 := filepath.Join(dir, string(mode)+"_2.glb")
		opts := AnimPoseOptions{
			Clip:       "swing",
			Phase:      0.5,
			HasPhase:   true,
			Mode:       mode,
			StripAnims: mode == AnimPoseModeRest,
		}
		if _, err := ExtractAnimPoseGLB(inPath, out1, opts); err != nil {
			t.Fatalf("run 1 (%s): %v", mode, err)
		}
		if _, err := ExtractAnimPoseGLB(inPath, out2, opts); err != nil {
			t.Fatalf("run 2 (%s): %v", mode, err)
		}
		b1 := aposMustReadFile(t, out1)
		b2 := aposMustReadFile(t, out2)
		if !bytes.Equal(b1, b2) {
			t.Fatalf("mode %s output is not deterministic (%d vs %d bytes)", mode, len(b1), len(b2))
		}
	}
}

func TestAnimPoseValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aposMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		in   string
		out  string
		opts AnimPoseOptions
	}{
		{"empty in", "", outPath, AnimPoseOptions{}},
		{"empty out", inPath, "", AnimPoseOptions{}},
		{"both time and phase", inPath, outPath, AnimPoseOptions{Time: 0.1, HasTime: true, Phase: 0.5, HasPhase: true}},
		{"phase > 1", inPath, outPath, AnimPoseOptions{Phase: 1.2, HasPhase: true}},
		{"phase < 0", inPath, outPath, AnimPoseOptions{Phase: -0.1, HasPhase: true}},
		{"bad mode", inPath, outPath, AnimPoseOptions{Mode: "bogus"}},
		{"negative duration", inPath, outPath, AnimPoseOptions{Duration: -1}},
		{"missing clip", inPath, outPath, AnimPoseOptions{Clip: "does_not_exist"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ExtractAnimPoseGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}

func aposMustReadFile(t *testing.T, p string) []byte {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
