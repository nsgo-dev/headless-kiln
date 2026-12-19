package animcore

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func ainfBuildTestGLB(t *testing.T, withAnimations bool) []byte {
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
	ibmAcc := addFloatAcc([]float32{
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
		1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1,
	}, "MAT4", 16, false)

	doc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0}}},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Spine", "children": []int{2}},
			{"translation": []float32{0, 1, 0}}, // intentionally unnamed -> node_2
		},
		"skins": []map[string]any{
			{
				"name":                "Rig",
				"joints":              []int{0, 1, 2},
				"inverseBindMatrices": ibmAcc,
			},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
	}

	if withAnimations {
		// Clip 0: "Idle" — 1.0s at 10 FPS (11 keyframes), loopable across translation, rotation, scale.
		const nIdle = 11
		idleTimes := make([]float32, nIdle)
		idleTrans := make([]float32, 0, nIdle*3)
		idleRots := make([]float32, 0, nIdle*4)
		for i := range nIdle {
			u := float64(i) / float64(nIdle-1)
			idleTimes[i] = float32(u)
			idleTrans = append(idleTrans, 0, float32(0.1*math.Sin(2*math.Pi*u)), 0)
			ang := 0.25 * math.Sin(2*math.Pi*u)
			idleRots = append(idleRots, 0, float32(math.Sin(ang/2)), 0, float32(math.Cos(ang/2)))
		}
		idleScaleTimes := []float32{0, 0.5, 1.0}
		idleScales := []float32{1, 1, 1, 1.05, 1, 1, 1, 1, 1}

		tIdleAcc := addFloatAcc(idleTimes, "SCALAR", 1, true)
		trIdleAcc := addFloatAcc(idleTrans, "VEC3", 3, false)
		roIdleAcc := addFloatAcc(idleRots, "VEC4", 4, false)
		tsIdleAcc := addFloatAcc(idleScaleTimes, "SCALAR", 1, true)
		scIdleAcc := addFloatAcc(idleScales, "VEC3", 3, false)

		// Clip 1: "Attack" — 0.5s at 20 FPS (11 keyframes), non-loopable translation + CUBICSPLINE rotation on unnamed node_2.
		const nAtk = 11
		atkTimes := make([]float32, nAtk)
		atkTrans := make([]float32, 0, nAtk*3)
		atkCubicRot := make([]float32, 0, nAtk*3*4)
		for i := range nAtk {
			u := float64(i) / float64(nAtk-1)
			atkTimes[i] = float32(0.25 + 0.5*u) // start=0.25, end=0.75, duration=0.5
			atkTrans = append(atkTrans, float32(1.5*u), 0, 0)
			ang := (math.Pi / 2) * u
			// inTangent, value, outTangent
			atkCubicRot = append(atkCubicRot,
				0, 0, 0, 0,
				0, float32(math.Sin(ang/2)), 0, float32(math.Cos(ang/2)),
				0, 0, 0, 0,
			)
		}
		tAtkAcc := addFloatAcc(atkTimes, "SCALAR", 1, true)
		trAtkAcc := addFloatAcc(atkTrans, "VEC3", 3, false)
		roAtkAcc := addFloatAcc(atkCubicRot, "VEC4", 4, false)

		doc["animations"] = []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": tIdleAcc, "output": trIdleAcc, "interpolation": "LINEAR"},
					{"input": tIdleAcc, "output": roIdleAcc, "interpolation": "LINEAR"},
					{"input": tsIdleAcc, "output": scIdleAcc, "interpolation": "STEP"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
				},
			},
			{
				"name": "Attack",
				"samplers": []map[string]any{
					{"input": tAtkAcc, "output": trAtkAcc, "interpolation": "LINEAR"},
					{"input": tAtkAcc, "output": roAtkAcc, "interpolation": "CUBICSPLINE"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 2, "path": "rotation"}},
				},
			},
		}
	}

	doc["buffers"] = []map[string]any{{"byteLength": len(bin)}}
	doc["bufferViews"] = bufferViews
	doc["accessors"] = accessors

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
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)+bPad))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)
	for range bPad {
		out = append(out, 0x00)
	}
	return out
}

func ainfWriteTempGLB(t *testing.T, name string, withAnimations bool) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, ainfBuildTestGLB(t, withAnimations), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnimInfoMultiClip(t *testing.T) {
	inPath := ainfWriteTempGLB(t, "multi.glb", true)

	rep, err := InspectAnimGLB(inPath, DefaultAnimInfoOptions())
	if err != nil {
		t.Fatalf("InspectAnimGLB: %v", err)
	}
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("expected Pass=true, got Pass=%v Violations=%v", rep.Pass, rep.Violations)
	}
	if rep.ClipCount != 2 || rep.SkinCount != 1 || rep.JointCount != 3 {
		t.Fatalf("unexpected counts: clips=%d skins=%d joints=%d", rep.ClipCount, rep.SkinCount, rep.JointCount)
	}
	if rep.TotalChannels != 5 || rep.TotalKeyframes != 47 {
		t.Fatalf("unexpected totals: channels=%d keyframes=%d", rep.TotalChannels, rep.TotalKeyframes)
	}
	if rep.FileBytes <= 0 || rep.EstimatedAnimBytes <= 0 {
		t.Fatalf("expected positive byte sizes, got file=%d anim=%d", rep.FileBytes, rep.EstimatedAnimBytes)
	}

	// Verify Clip 0: Idle (loopable)
	c0 := rep.Clips[0]
	if c0.Index != 0 || c0.Name != "Idle" {
		t.Fatalf("clip 0 identity: %+v", c0)
	}
	if math.Abs(c0.StartTime-0) > 1e-5 || math.Abs(c0.EndTime-1.0) > 1e-5 || math.Abs(c0.Duration-1.0) > 1e-5 {
		t.Fatalf("clip 0 timing: start=%v end=%v dur=%v", c0.StartTime, c0.EndTime, c0.Duration)
	}
	if c0.Channels != 3 || c0.TranslationChannels != 1 || c0.RotationChannels != 1 || c0.ScaleChannels != 1 || c0.WeightChannels != 0 {
		t.Fatalf("clip 0 channels: %+v", c0)
	}
	if c0.TotalKeyframes != 25 || c0.MaxChannelKeyframes != 11 {
		t.Fatalf("clip 0 keyframes: total=%d max=%d", c0.TotalKeyframes, c0.MaxChannelKeyframes)
	}
	if math.Abs(c0.EstimatedFPS-10.0) > 0.1 {
		t.Fatalf("clip 0 fps: got %v want ~10", c0.EstimatedFPS)
	}
	if !reflect.DeepEqual(c0.TargetNodes, []string{"Hips", "Spine"}) {
		t.Fatalf("clip 0 targetNodes: %v", c0.TargetNodes)
	}
	if !reflect.DeepEqual(c0.Interpolations, []string{"LINEAR", "STEP"}) {
		t.Fatalf("clip 0 interpolations: %v", c0.Interpolations)
	}
	if !c0.IsLoopable {
		t.Fatalf("expected Idle to be loopable")
	}

	// Verify Clip 1: Attack (non-loopable, unnamed node_2, CUBICSPLINE)
	c1 := rep.Clips[1]
	if c1.Index != 1 || c1.Name != "Attack" {
		t.Fatalf("clip 1 identity: %+v", c1)
	}
	if math.Abs(c1.StartTime-0.25) > 1e-5 || math.Abs(c1.EndTime-0.75) > 1e-5 || math.Abs(c1.Duration-0.5) > 1e-5 {
		t.Fatalf("clip 1 timing: start=%v end=%v dur=%v", c1.StartTime, c1.EndTime, c1.Duration)
	}
	if c1.Channels != 2 || c1.TranslationChannels != 1 || c1.RotationChannels != 1 || c1.ScaleChannels != 0 {
		t.Fatalf("clip 1 channels: %+v", c1)
	}
	if c1.TotalKeyframes != 22 || c1.MaxChannelKeyframes != 11 {
		t.Fatalf("clip 1 keyframes: total=%d max=%d", c1.TotalKeyframes, c1.MaxChannelKeyframes)
	}
	if math.Abs(c1.EstimatedFPS-20.0) > 0.1 {
		t.Fatalf("clip 1 fps: got %v want ~20", c1.EstimatedFPS)
	}
	if !reflect.DeepEqual(c1.TargetNodes, []string{"Hips", "node_2"}) {
		t.Fatalf("clip 1 targetNodes: %v", c1.TargetNodes)
	}
	if !reflect.DeepEqual(c1.Interpolations, []string{"CUBICSPLINE", "LINEAR"}) {
		t.Fatalf("clip 1 interpolations: %v", c1.Interpolations)
	}
	if c1.IsLoopable {
		t.Fatalf("expected Attack to be non-loopable")
	}
}

func TestAnimInfoClipFilter(t *testing.T) {
	inPath := ainfWriteTempGLB(t, "filter.glb", true)

	byName, err := InspectAnimGLB(inPath, AnimInfoOptions{Clip: "Attack"})
	if err != nil {
		t.Fatalf("filter by name: %v", err)
	}
	if byName.ClipCount != 1 || byName.Clips[0].Name != "Attack" || byName.Clips[0].Index != 1 {
		t.Fatalf("unexpected name filter report: %+v", byName)
	}

	byIdx, err := InspectAnimGLB(inPath, AnimInfoOptions{Clip: "1"})
	if err != nil {
		t.Fatalf("filter by index: %v", err)
	}
	if !reflect.DeepEqual(byName, byIdx) {
		t.Fatalf("filter by index mismatch:\nbyName=%+v\nbyIdx=%+v", byName, byIdx)
	}
}

func TestAnimInfoBudgetGates(t *testing.T) {
	animPath := ainfWriteTempGLB(t, "budget.glb", true)
	staticPath := ainfWriteTempGLB(t, "static.glb", false)

	// -max-keyframes fail
	rep, err := InspectAnimGLB(animPath, AnimInfoOptions{MaxKeyframes: 20})
	if err != nil {
		t.Fatalf("unexpected error on budget fail: %v", err)
	}
	if rep.Pass || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "-max-keyframes") {
		t.Fatalf("expected max-keyframes violation, got Pass=%v Violations=%v", rep.Pass, rep.Violations)
	}

	// -max-duration fail
	rep, err = InspectAnimGLB(animPath, AnimInfoOptions{MaxDuration: 0.75})
	if err != nil {
		t.Fatalf("unexpected error on duration fail: %v", err)
	}
	if rep.Pass || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "-max-duration") {
		t.Fatalf("expected max-duration violation, got Pass=%v Violations=%v", rep.Pass, rep.Violations)
	}

	// -require-loop fail on full file (Attack is non-loopable)
	rep, err = InspectAnimGLB(animPath, AnimInfoOptions{RequireLoop: true})
	if err != nil {
		t.Fatalf("unexpected error on require-loop fail: %v", err)
	}
	if rep.Pass || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "Attack") {
		t.Fatalf("expected Attack loop violation, got Pass=%v Violations=%v", rep.Pass, rep.Violations)
	}

	// -require-loop passes when filtered to Idle
	rep, err = InspectAnimGLB(animPath, AnimInfoOptions{Clip: "Idle", RequireLoop: true})
	if err != nil {
		t.Fatalf("unexpected error on Idle loop check: %v", err)
	}
	if !rep.Pass || len(rep.Violations) != 0 {
		t.Fatalf("expected Idle to pass require-loop, got Pass=%v Violations=%v", rep.Pass, rep.Violations)
	}

	// -require-clips fail on static GLB
	rep, err = InspectAnimGLB(staticPath, AnimInfoOptions{RequireClips: true})
	if err != nil {
		t.Fatalf("unexpected error on require-clips fail: %v", err)
	}
	if rep.Pass || rep.ClipCount != 0 || len(rep.Violations) != 1 || !strings.Contains(rep.Violations[0], "-require-clips") {
		t.Fatalf("expected require-clips violation, got Pass=%v ClipCount=%d Violations=%v", rep.Pass, rep.ClipCount, rep.Violations)
	}
}

func TestAnimInfoDeterminismAndErrors(t *testing.T) {
	inPath := ainfWriteTempGLB(t, "det.glb", true)

	r1, err := InspectAnimGLB(inPath, DefaultAnimInfoOptions())
	if err != nil {
		t.Fatalf("first run: %v", err)
	}
	r2, err := InspectAnimGLB(inPath, DefaultAnimInfoOptions())
	if err != nil {
		t.Fatalf("second run: %v", err)
	}
	if !reflect.DeepEqual(r1, r2) {
		t.Fatalf("non-deterministic output:\nr1=%+v\nr2=%+v", r1, r2)
	}

	// Missing file
	if _, err := InspectAnimGLB(filepath.Join(t.TempDir(), "missing.glb"), DefaultAnimInfoOptions()); err == nil {
		t.Fatal("expected error for missing file")
	}

	// Invalid GLB
	badPath := filepath.Join(t.TempDir(), "bad.glb")
	if err := os.WriteFile(badPath, []byte("not a glb"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := InspectAnimGLB(badPath, DefaultAnimInfoOptions()); err == nil {
		t.Fatal("expected error for invalid GLB")
	}

	// Empty path
	if _, err := InspectAnimGLB("  ", DefaultAnimInfoOptions()); err == nil {
		t.Fatal("expected error for empty path")
	}

	// Unknown clip
	if _, err := InspectAnimGLB(inPath, AnimInfoOptions{Clip: "NonExistent"}); err == nil {
		t.Fatal("expected error for unknown clip")
	}

	// Invalid option values
	if _, err := InspectAnimGLB(inPath, AnimInfoOptions{MaxKeyframes: -1}); err == nil {
		t.Fatal("expected error for negative MaxKeyframes")
	}
	if _, err := InspectAnimGLB(inPath, AnimInfoOptions{MaxDuration: -0.5}); err == nil {
		t.Fatal("expected error for negative MaxDuration")
	}
}
