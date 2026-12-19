package animconstraints

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
)

func asttRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

func asttPackTestGLB(t *testing.T, doc map[string]any, bin []byte) []byte {
	t.Helper()
	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	bPad := (4 - len(bin)%4) % 4
	total := 12 + 8 + len(jb) + jPad + 8 + len(bin) + bPad
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(len(jb)+jPad))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, ' ')
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0)
	}
	return out
}

// asttMakeTestGLB builds a valid GLB with 3 nodes, 1 skin, and 3 animation clips:
//   - clip 0 "walk_loop": t=[0, 1/30, 2/30] (30fps), loop-closed (end rot is negated start rot for double-cover check),
//     translation (0->1->0), rotation (0->60->-0), scale STEP (1->2->1), weights CUBICSPLINE ([0,1]->[1,0]->[0,1])
//   - clip 1 "attack": t=[0.25, 0.75, 1.25] (2fps, duration 1.0s), NOT loop-closed:
//     translation (0->(3,0,0)->(2,0,0)) => maxPosDelta=3.0, loopPosErr=2.0
//     rotation (0->90->45) => maxRotDeltaDeg=90, loopRotErrDeg=45
//   - clip 2 "": unnamed clip ("#2"), t=[0, 0.5], 1 constant translation channel (loop-closed)
func asttMakeTestGLB(t *testing.T) []byte {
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
	ibmAcc := addFloatAcc([]float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}, "MAT4", 16, false)

	// Clip 0: walk_loop (30fps, 3 keys: 0, 1/30, 2/30)
	dt30 := float32(1.0 / 30.0)
	walkTimes := addFloatAcc([]float32{0, dt30, 2 * dt30}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 1, 0,
		0, 0, 0,
	}, "VEC3", 3, false)
	q0 := asttRotY(0)
	q60 := asttRotY(60)
	walkRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q60[0], q60[1], q60[2], q60[3],
		-q0[0], -q0[1], -q0[2], -q0[3], // antipodal double-cover of q0 -> 0 deg error
	}, "VEC4", 4, false)
	walkScale := addFloatAcc([]float32{
		1, 1, 1,
		2, 2, 2,
		1, 1, 1,
	}, "VEC3", 3, false)
	// CUBICSPLINE weights (2 morph targets -> stride=2, 3*2=6 floats per keyframe)
	walkWeights := addFloatAcc([]float32{
		0, 0, 0, 1, 0, 0,
		0, 0, 1, 0, 0, 0,
		0, 0, 0, 1, 0, 0,
	}, "SCALAR", 1, false)

	// Clip 1: attack (t=0.25, 0.75, 1.25 -> 2fps, duration 1.0s)
	atkTimes := addFloatAcc([]float32{0.25, 0.75, 1.25}, "SCALAR", 1, true)
	atkTrans := addFloatAcc([]float32{
		0, 0, 0,
		3, 0, 0,
		2, 0, 0,
	}, "VEC3", 3, false)
	q90 := asttRotY(90)
	q45 := asttRotY(45)
	atkRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q90[0], q90[1], q90[2], q90[3],
		q45[0], q45[1], q45[2], q45[3],
	}, "VEC4", 4, false)

	// Clip 2: unnamed ("#2"), constant translation
	uTimes := addFloatAcc([]float32{0, 0.5}, "SCALAR", 1, true)
	uTrans := addFloatAcc([]float32{
		1, 2, 3,
		1, 2, 3,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "skin": 0, "children": []int{1, 2}},
			{"name": "Spine"},
			{"name": "Hand"},
		},
		"skins": []map[string]any{
			{
				"name":                "Rig",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{1, 2},
			},
		},
		"meshes": []map[string]any{
			{
				"name": "Body",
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
				"name": "walk_loop",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
					{"input": walkTimes, "output": walkRot, "interpolation": "LINEAR"},
					{"input": walkTimes, "output": walkScale, "interpolation": "STEP"},
					{"input": walkTimes, "output": walkWeights, "interpolation": "CUBICSPLINE"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 0, "path": "weights"}},
				},
			},
			{
				"name": "attack",
				"samplers": []map[string]any{
					{"input": atkTimes, "output": atkTrans, "interpolation": "LINEAR"},
					{"input": atkTimes, "output": atkRot, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 2, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 2, "path": "rotation"}},
				},
			},
			{
				"samplers": []map[string]any{
					{"input": uTimes, "output": uTrans, "interpolation": "LINEAR"},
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

	return asttPackTestGLB(t, doc, bin)
}

func asttMakeNoAnimGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes":  []map[string]any{{"name": "Mesh", "mesh": 0}},
		"meshes": []map[string]any{
			{"name": "Tri", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}}}},
		},
		"buffers":     []map[string]any{{"byteLength": len(bin)}},
		"bufferViews": []map[string]any{{"buffer": 0, "byteOffset": 0, "byteLength": len(bin)}},
		"accessors":   []map[string]any{{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3"}},
	}
	return asttPackTestGLB(t, doc, bin)
}

func TestAnimStatInspectAllClips(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	glb := asttMakeTestGLB(t)
	if err := os.WriteFile(inPath, glb, 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := animcore.InspectAnimStatGLB(inPath, animcore.DefaultAnimStatOptions())
	if err != nil {
		t.Fatalf("InspectAnimStatGLB: %v", err)
	}

	if rep.ClipCount != 3 || len(rep.Clips) != 3 {
		t.Fatalf("ClipCount=%d len(Clips)=%d, want 3", rep.ClipCount, len(rep.Clips))
	}
	if rep.TotalChannels != 7 {
		t.Fatalf("TotalChannels=%d, want 7", rep.TotalChannels)
	}
	if rep.TotalKeyframes != 20 {
		t.Fatalf("TotalKeyframes=%d, want 20 (12+6+2)", rep.TotalKeyframes)
	}
	if rep.NodeCount != 3 || rep.SkinCount != 1 || rep.GLBBytes != len(glb) {
		t.Fatalf("NodeCount=%d SkinCount=%d GLBBytes=%d, want 3, 1, %d", rep.NodeCount, rep.SkinCount, rep.GLBBytes, len(glb))
	}
	if len(rep.Violations) != 0 {
		t.Fatalf("unexpected violations: %v", rep.Violations)
	}

	// Clip 0: walk_loop
	c0 := rep.Clips[0]
	if c0.Name != "walk_loop" || c0.Index != 0 {
		t.Fatalf("clip 0 name/index = %q/%d", c0.Name, c0.Index)
	}
	if c0.Channels != 4 || c0.TranslationChannels != 1 || c0.RotationChannels != 1 || c0.ScaleChannels != 1 || c0.WeightChannels != 1 {
		t.Fatalf("clip 0 channel breakdown: %+v", c0)
	}
	if c0.TotalKeyframes != 12 || c0.AvgKeyframesPerChannel != 3 {
		t.Fatalf("clip 0 keyframes=%d avg=%v, want 12, 3", c0.TotalKeyframes, c0.AvgKeyframesPerChannel)
	}
	if math.Abs(c0.EstimatedFPS-30) > 0.05 {
		t.Fatalf("clip 0 EstimatedFPS=%v, want 30", c0.EstimatedFPS)
	}
	if c0.ActiveNodes != 2 {
		t.Fatalf("clip 0 ActiveNodes=%d, want 2", c0.ActiveNodes)
	}
	wantInterps := []string{"CUBICSPLINE", "LINEAR", "STEP"}
	if !reflect.DeepEqual(c0.Interpolations, wantInterps) {
		t.Fatalf("clip 0 Interpolations=%v, want %v", c0.Interpolations, wantInterps)
	}
	if math.Abs(c0.MaxPosDelta-1.0) > 1e-5 || math.Abs(c0.MaxRotDeltaDeg-60.0) > 1e-3 {
		t.Fatalf("clip 0 motion delta pos=%v rot=%v, want 1.0, 60.0", c0.MaxPosDelta, c0.MaxRotDeltaDeg)
	}
	if c0.LoopPosError > 1e-5 || c0.LoopRotErrorDeg > 1e-3 || !c0.LoopClosed {
		t.Fatalf("clip 0 loop err pos=%v rot=%v closed=%t, want ~0, ~0, true", c0.LoopPosError, c0.LoopRotErrorDeg, c0.LoopClosed)
	}

	// Clip 1: attack
	c1 := rep.Clips[1]
	if c1.Name != "attack" || c1.Index != 1 {
		t.Fatalf("clip 1 name/index = %q/%d", c1.Name, c1.Index)
	}
	if math.Abs(c1.StartSec-0.25) > 1e-6 || math.Abs(c1.EndSec-1.25) > 1e-6 || math.Abs(c1.DurationSec-1.0) > 1e-6 {
		t.Fatalf("clip 1 times start=%v end=%v dur=%v, want 0.25, 1.25, 1.0", c1.StartSec, c1.EndSec, c1.DurationSec)
	}
	if math.Abs(c1.EstimatedFPS-2.0) > 0.05 {
		t.Fatalf("clip 1 EstimatedFPS=%v, want 2", c1.EstimatedFPS)
	}
	if math.Abs(c1.MaxPosDelta-3.0) > 1e-5 || math.Abs(c1.MaxRotDeltaDeg-90.0) > 1e-3 {
		t.Fatalf("clip 1 motion delta pos=%v rot=%v, want 3.0, 90.0", c1.MaxPosDelta, c1.MaxRotDeltaDeg)
	}
	if math.Abs(c1.LoopPosError-2.0) > 1e-5 || math.Abs(c1.LoopRotErrorDeg-45.0) > 1e-3 || c1.LoopClosed {
		t.Fatalf("clip 1 loop err pos=%v rot=%v closed=%t, want 2.0, 45.0, false", c1.LoopPosError, c1.LoopRotErrorDeg, c1.LoopClosed)
	}

	// Clip 2: unnamed -> "#2"
	c2 := rep.Clips[2]
	if c2.Name != "#2" || c2.Index != 2 || !c2.LoopClosed {
		t.Fatalf("clip 2 unexpected: %+v", c2)
	}
}

func TestAnimStatSingleClipAndBudgetGates(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "char.glb")
	if err := os.WriteFile(inPath, asttMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Single loop-closed clip passes -require-loop and tight budgets.
	opts := animcore.DefaultAnimStatOptions()
	opts.Clip = "walk_loop"
	opts.MaxClips = 1
	opts.MaxDuration = 0.5
	opts.MaxKeyframes = 20
	opts.RequireLoop = true
	rep, err := animcore.InspectAnimStatGLB(inPath, opts)
	if err != nil {
		t.Fatalf("expected pass for walk_loop, got %v", err)
	}
	if rep.ClipCount != 1 || rep.Clips[0].Name != "walk_loop" {
		t.Fatalf("unexpected single-clip report: %+v", rep)
	}

	// Budget gate violations return both populated report and error.
	failOpts := animcore.DefaultAnimStatOptions()
	failOpts.MaxClips = 2
	failOpts.MaxDuration = 0.8
	failOpts.MaxKeyframes = 10
	failOpts.RequireLoop = true
	failRep, err := animcore.InspectAnimStatGLB(inPath, failOpts)
	if err == nil {
		t.Fatal("expected budget gate error, got nil")
	}
	if len(failRep.Violations) != 4 {
		t.Fatalf("expected 4 violations (max-clips, max-duration on attack, max-keyframes on walk_loop, require-loop on attack), got %d: %v",
			len(failRep.Violations), failRep.Violations)
	}
	if failRep.ClipCount != 3 || len(failRep.Clips) != 3 {
		t.Fatalf("expected full report even on violation, got ClipCount=%d", failRep.ClipCount)
	}

	// Custom loose tolerances allow attack to be considered loop-closed.
	looseOpts := animcore.AnimStatOptions{
		Clip:          "attack",
		RequireLoop:   true,
		LoopPosTol:    2.5,
		LoopPosTolSet: true,
		LoopRotTolDeg: 50.0,
		LoopRotTolSet: true,
	}
	looseRep, err := animcore.InspectAnimStatGLB(inPath, looseOpts)
	if err != nil {
		t.Fatalf("expected pass with loose tolerances, got %v", err)
	}
	if !looseRep.Clips[0].LoopClosed {
		t.Fatalf("expected LoopClosed=true with loose tolerances")
	}
}

func TestAnimStatEdgeCasesAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	noAnimPath := filepath.Join(dir, "static.glb")
	if err := os.WriteFile(noAnimPath, asttMakeNoAnimGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	rep, err := animcore.InspectAnimStatGLB(noAnimPath, animcore.DefaultAnimStatOptions())
	if err != nil {
		t.Fatalf("no-anim GLB should succeed: %v", err)
	}
	if rep.ClipCount != 0 || len(rep.Clips) != 0 || rep.NodeCount != 1 {
		t.Fatalf("unexpected no-anim report: %+v", rep)
	}

	// Missing clip errors cleanly.
	if _, err := animcore.InspectAnimStatGLB(noAnimPath, animcore.AnimStatOptions{Clip: "missing"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected clip not found error, got %v", err)
	}

	// Invalid options.
	charPath := filepath.Join(dir, "char.glb")
	if err := os.WriteFile(charPath, asttMakeTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}
	badCases := []struct {
		path string
		opts animcore.AnimStatOptions
	}{
		{"", animcore.DefaultAnimStatOptions()},
		{charPath, animcore.AnimStatOptions{MaxClips: -1}},
		{charPath, animcore.AnimStatOptions{MaxDuration: -0.5}},
		{charPath, animcore.AnimStatOptions{MaxDuration: math.NaN()}},
		{charPath, animcore.AnimStatOptions{MaxKeyframes: -1}},
		{charPath, animcore.AnimStatOptions{LoopPosTol: -1, LoopPosTolSet: true}},
		{charPath, animcore.AnimStatOptions{LoopRotTolDeg: math.Inf(1), LoopRotTolSet: true}},
	}
	for i, tc := range badCases {
		if _, err := animcore.InspectAnimStatGLB(tc.path, tc.opts); err == nil {
			t.Fatalf("case %d: expected error, got nil", i)
		}
	}

	// Determinism: two identical runs serialize to identical JSON.
	r1, err := animcore.InspectAnimStatGLB(charPath, animcore.DefaultAnimStatOptions())
	if err != nil {
		t.Fatal(err)
	}
	r2, err := animcore.InspectAnimStatGLB(charPath, animcore.DefaultAnimStatOptions())
	if err != nil {
		t.Fatal(err)
	}
	b1, _ := json.Marshal(r1)
	b2, _ := json.Marshal(r2)
	if string(b1) != string(b2) {
		t.Fatalf("non-deterministic output:\n%s\nvs\n%s", b1, b2)
	}
}
