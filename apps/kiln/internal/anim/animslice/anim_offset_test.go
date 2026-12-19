package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func aofsRotY(deg float64) [4]float32 {
	half := deg * math.Pi / 360.0
	return [4]float32{0, float32(math.Sin(half)), 0, float32(math.Cos(half))}
}

// aofsMakeCyclicGLB builds a valid GLB with 2 nodes ("Root" with mesh, "Prop") and 2 clips:
//   - "walk" (1.0s, 5 keyframes at 0.0, 0.25, 0.5, 0.75, 1.0):
//     Root translation (LINEAR): periodic triangle wave in X: 0 -> 1 -> 0 -> -1 -> 0
//     Root rotation (LINEAR):    periodic yaw 0 -> 30 -> 0 -> -30 -> 0 (with double-cover negation at t=0.5)
//     Prop scale (LINEAR):       1 -> 1.5 -> 1 -> 1.5 -> 1
//   - "idle" (2.0s, 3 keyframes at 0.0, 1.0, 2.0):
//     Root translation (LINEAR): (0,0,0) -> (0,0.5,0) -> (0,0,0)
func aofsMakeCyclicGLB(t *testing.T) []byte {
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

	walkTimes := addFloatAcc([]float32{0.0, 0.25, 0.5, 0.75, 1.0}, "SCALAR", 1, true)
	walkTrans := addFloatAcc([]float32{
		0, 0, 0,
		1, 0, 0,
		0, 0, 0,
		-1, 0, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

	q0 := aofsRotY(0)
	q30 := aofsRotY(30)
	q0Neg := [4]float32{-q0[0], -q0[1], -q0[2], -q0[3]}
	qm30 := aofsRotY(-30)
	walkRot := addFloatAcc([]float32{
		q0[0], q0[1], q0[2], q0[3],
		q30[0], q30[1], q30[2], q30[3],
		q0Neg[0], q0Neg[1], q0Neg[2], q0Neg[3],
		qm30[0], qm30[1], qm30[2], qm30[3],
		q0[0], q0[1], q0[2], q0[3],
	}, "VEC4", 4, false)

	walkScale := addFloatAcc([]float32{
		1, 1, 1,
		1.5, 1.5, 1.5,
		1, 1, 1,
		1.5, 1.5, 1.5,
		1, 1, 1,
	}, "VEC3", 3, false)

	idleTimes := addFloatAcc([]float32{0.0, 1.0, 2.0}, "SCALAR", 1, true)
	idleTrans := addFloatAcc([]float32{
		0, 0, 0,
		0, 0.5, 0,
		0, 0, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1}},
			{"name": "Prop", "translation": []float32{0, 1, 0}},
		},
		"meshes": []map[string]any{
			{
				"name": "Tri",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimes, "output": walkTrans, "interpolation": "LINEAR"},
					{"input": walkTimes, "output": walkRot, "interpolation": "LINEAR"},
					{"input": walkTimes, "output": walkScale, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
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

func aofsFindChannel(a gltf.Animation, node int, path gltf.TargetPath) (gltf.AnimationChannel, bool) {
	for _, ch := range a.Channels {
		if ch.TargetNode == node && ch.Path == path {
			return ch, true
		}
	}
	return gltf.AnimationChannel{}, false
}

func aofsQuatAngleDeg(a, b []float32) float64 {
	// Relative quaternion d = conj(a) * b; angle = 2 * atan2(|d.xyz|, |d.w|).
	ax, ay, az, aw := float64(a[0]), float64(a[1]), float64(a[2]), float64(a[3])
	bx, by, bz, bw := float64(b[0]), float64(b[1]), float64(b[2]), float64(b[3])
	dx := aw*bx - ax*bw - ay*bz + az*by
	dy := aw*by + ax*bz - ay*bw - az*bx
	dz := aw*bz - ax*by + ay*bx - az*bw
	dw := math.Abs(aw*bw + ax*bx + ay*by + az*bz)
	vLen := math.Sqrt(dx*dx + dy*dy + dz*dz)
	return 2.0 * math.Atan2(vLen, dw) * 180.0 / math.Pi
}

func TestAnimOffsetPhaseWrapAndLoopClosure(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aofsMakeCyclicGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimOffsetOptions()
	opts.Clip = "walk"
	opts.Phase = 0.25
	opts.HasPhase = true
	opts.FPS = 20

	rep, err := OffsetAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("OffsetAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.TotalAnimations != 2 {
		t.Fatalf("unexpected counts: processed=%d total=%d", rep.ClipsProcessed, rep.TotalAnimations)
	}
	if len(rep.Clips) != 1 || rep.Clips[0].Phase != 0.25 || rep.Clips[0].ShiftSec != 0.25 {
		t.Fatalf("unexpected clip report: %+v", rep.Clips)
	}
	if rep.Clips[0].Frames != 21 {
		t.Fatalf("expected 21 frames at 20 fps over 1.0s, got %d", rep.Clips[0].Frames)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 2 {
		t.Fatalf("expected meshes=1 nodes=2 preserved, got meshes=%d nodes=%d", len(doc.Meshes), len(doc.Nodes))
	}

	// Untouched clip "idle" must retain its original 3 keyframes.
	idleCh, ok := aofsFindChannel(doc.Animations[1], 0, gltf.PathTranslation)
	if !ok || len(idleCh.Times) != 3 {
		t.Fatalf("expected idle untouched with 3 keys, got ok=%v keys=%d", ok, len(idleCh.Times))
	}

	// Shifted "walk" by phase 0.25:
	// At t_dst=0.0 -> t_src=0.25 -> X=1.0, yaw=30 deg
	// At t_dst=0.5 -> t_src=0.75 -> X=-1.0, yaw=-30 deg
	// At t_dst=1.0 -> exact loop closure == t_dst=0.0 -> X=1.0, yaw=30 deg
	walk := doc.Animations[0]
	trCh, ok := aofsFindChannel(walk, 0, gltf.PathTranslation)
	if !ok {
		t.Fatal("missing walk translation channel")
	}
	v0 := animcore.SampleOrigChannelFlat(trCh, 0.0)
	vHalf := animcore.SampleOrigChannelFlat(trCh, 0.5)
	vEnd := animcore.SampleOrigChannelFlat(trCh, 1.0)
	if math.Abs(float64(v0[0])-1.0) > 1e-5 {
		t.Fatalf("expected shifted walk X(0)=1.0, got %v", v0)
	}
	if math.Abs(float64(vHalf[0])+1.0) > 1e-5 {
		t.Fatalf("expected shifted walk X(0.5)=-1.0, got %v", vHalf)
	}
	for i := range 3 {
		if v0[i] != vEnd[i] {
			t.Fatalf("exact loop closure violated for translation[%d]: start=%v end=%v", i, v0[i], vEnd[i])
		}
	}

	rotCh, ok := aofsFindChannel(walk, 0, gltf.PathRotation)
	if !ok {
		t.Fatal("missing walk rotation channel")
	}
	// Check hemisphere continuity across all consecutive quaternions.
	for i := 4; i+3 < len(rotCh.Values); i += 4 {
		dot := rotCh.Values[i-4]*rotCh.Values[i] +
			rotCh.Values[i-3]*rotCh.Values[i+1] +
			rotCh.Values[i-2]*rotCh.Values[i+2] +
			rotCh.Values[i-1]*rotCh.Values[i+3]
		if dot < 0 {
			t.Fatalf("hemisphere discontinuity at key %d: dot=%v", i/4, dot)
		}
	}
	r0 := animcore.SampleOrigChannelFlat(rotCh, 0.0)
	rEnd := animcore.SampleOrigChannelFlat(rotCh, 1.0)
	q30 := aofsRotY(30)
	if deg := aofsQuatAngleDeg(r0, q30[:]); deg > 1e-3 {
		t.Fatalf("expected shifted walk rot(0)=30deg, angle diff=%.4f", deg)
	}
	if deg := aofsQuatAngleDeg(r0, rEnd); deg > 1e-5 {
		t.Fatalf("rotation loop closure violated: angle diff=%.6f", deg)
	}
}

func TestAnimOffsetShiftSecAndPreserveDensity(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, aofsMakeCyclicGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Shift "idle" (dur=2.0s, 3 keyframes) by -1.0s (wraps to +1.0s, phase 0.5) with FPS=0 (preserve keyframe density).
	rep, err := OffsetAnimGLB(inPath, outPath, AnimOffsetOptions{
		Clip:        "idle",
		ShiftSec:    -1.0,
		HasShiftSec: true,
		FPS:         0,
		Count:       1,
	})
	if err != nil {
		t.Fatalf("OffsetAnimGLB: %v", err)
	}
	if rep.Clips[0].Frames != 3 || rep.Clips[0].Phase != 0.5 || rep.Clips[0].ShiftSec != 1.0 {
		t.Fatalf("unexpected report: %+v", rep.Clips[0])
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	idleCh, _ := aofsFindChannel(doc.Animations[1], 0, gltf.PathTranslation)
	if len(idleCh.Times) != 3 {
		t.Fatalf("expected 3 keyframes preserved, got %d", len(idleCh.Times))
	}
	// Original idle: Y=0 at t=0, Y=0.5 at t=1, Y=0 at t=2.
	// Shifted by 1.0s: Y=0.5 at t=0, Y=0 at t=1, Y=0.5 at t=2.
	v0 := animcore.SampleOrigChannelFlat(idleCh, 0.0)
	v1 := animcore.SampleOrigChannelFlat(idleCh, 1.0)
	v2 := animcore.SampleOrigChannelFlat(idleCh, 2.0)
	if math.Abs(float64(v0[1])-0.5) > 1e-5 || math.Abs(float64(v1[1])) > 1e-5 || math.Abs(float64(v2[1])-0.5) > 1e-5 {
		t.Fatalf("unexpected shifted idle Y values: v0=%v v1=%v v2=%v", v0, v1, v2)
	}
}

func TestAnimOffsetAppendAndCrowdCount(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outAppend := filepath.Join(dir, "append.glb")
	outCrowd := filepath.Join(dir, "crowd.glb")
	if err := os.WriteFile(inPath, aofsMakeCyclicGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	// Append single shifted clip with default suffix "<orig>_offset".
	repA, err := OffsetAnimGLB(inPath, outAppend, AnimOffsetOptions{
		Clip:     "walk",
		Phase:    0.5,
		HasPhase: true,
		FPS:      30,
		Append:   true,
	})
	if err != nil {
		t.Fatalf("OffsetAnimGLB append: %v", err)
	}
	if repA.TotalAnimations != 3 {
		t.Fatalf("expected 3 total animations, got %d", repA.TotalAnimations)
	}
	if len(repA.Clips[0].OutputClips) != 1 || repA.Clips[0].OutputClips[0] != "walk_offset" {
		t.Fatalf("expected walk_offset, got %v", repA.Clips[0].OutputClips)
	}

	// Generate 4 evenly staggered crowd variants in-place for "walk".
	repC, err := OffsetAnimGLB(inPath, outCrowd, AnimOffsetOptions{
		Clip:  "walk",
		Count: 4,
		FPS:   20,
	})
	if err != nil {
		t.Fatalf("OffsetAnimGLB crowd: %v", err)
	}
	// Original 2 clips -> "walk" replaced by 4 variants + "idle" = 5 animations.
	if repC.TotalAnimations != 5 {
		t.Fatalf("expected 5 animations, got %d", repC.TotalAnimations)
	}
	wantNames := []string{"walk_p1", "walk_p2", "walk_p3", "walk_p4"}
	wantPhases := []float64{0, 0.25, 0.5, 0.75}
	for i := range 4 {
		if repC.Clips[0].OutputClips[i] != wantNames[i] {
			t.Fatalf("variant %d name = %q, want %q", i, repC.Clips[0].OutputClips[i], wantNames[i])
		}
		if repC.Clips[0].AppliedPhases[i] != wantPhases[i] {
			t.Fatalf("variant %d phase = %v, want %v", i, repC.Clips[0].AppliedPhases[i], wantPhases[i])
		}
	}

	outBytes, err := os.ReadFile(outCrowd)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Check walk_p2 (phase 0.25 -> X(0)=+1) vs walk_p4 (phase 0.75 -> X(0)=-1).
	p2Ch, _ := aofsFindChannel(doc.Animations[1], 0, gltf.PathTranslation)
	p4Ch, _ := aofsFindChannel(doc.Animations[3], 0, gltf.PathTranslation)
	if math.Abs(float64(animcore.SampleOrigChannelFlat(p2Ch, 0)[0])-1.0) > 1e-5 {
		t.Fatalf("walk_p2 X(0) should be +1, got %v", animcore.SampleOrigChannelFlat(p2Ch, 0))
	}
	if math.Abs(float64(animcore.SampleOrigChannelFlat(p4Ch, 0)[0])+1.0) > 1e-5 {
		t.Fatalf("walk_p4 X(0) should be -1, got %v", animcore.SampleOrigChannelFlat(p4Ch, 0))
	}
}

func TestAnimOffsetDeterministicAndValidation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, aofsMakeCyclicGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := AnimOffsetOptions{Phase: 0.375, HasPhase: true, FPS: 30, Count: 2, Append: true}
	if _, err := OffsetAnimGLB(inPath, out1, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := OffsetAnimGLB(inPath, out2, opts); err != nil {
		t.Fatal(err)
	}
	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("expected byte-identical deterministic GLB output across runs")
	}

	// Validation error cases.
	if _, err := OffsetAnimGLB(inPath, out1, AnimOffsetOptions{HasPhase: true, HasShiftSec: true}); err == nil {
		t.Fatal("expected error when both HasPhase and HasShiftSec are set")
	}
	if _, err := OffsetAnimGLB(inPath, out1, AnimOffsetOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, err := OffsetAnimGLB(inPath, out1, AnimOffsetOptions{Name: "custom"}); err == nil {
		t.Fatal("expected error when -name is used with multiple clips")
	}
	if _, err := OffsetAnimGLB(inPath, out1, AnimOffsetOptions{FPS: -10}); err == nil {
		t.Fatal("expected error for negative FPS")
	}
	if _, err := OffsetAnimGLB(inPath, out1, AnimOffsetOptions{Count: -2}); err == nil {
		t.Fatal("expected error for negative Count")
	}
}
