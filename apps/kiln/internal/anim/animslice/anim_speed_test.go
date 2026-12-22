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

func aspdBuildTestGLB(t *testing.T, startOffset float32, cubic bool) []byte {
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

	// 2 identity inverse bind matrices for Hips (1) and Spine (2).
	ibm := make([]float32, 2*16)
	for j := range 2 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	t0 := startOffset
	t1 := startOffset + 0.5
	t2 := startOffset + 2.0
	walkTimesAcc := addFloatAcc([]float32{t0, t1, t2}, "SCALAR", 1, true)

	var hipsTransAcc int
	var hipsInterp string
	if cubic {
		hipsInterp = "CUBICSPLINE"
		// 3 keyframes * 3 (inTangent, value, outTangent) * VEC3
		hipsTransAcc = addFloatAcc([]float32{
			// key 0: in=(0.1,0.2,0.3), val=(1,2,3), out=(0.4,0.5,0.6)
			0.1, 0.2, 0.3, 1.0, 2.0, 3.0, 0.4, 0.5, 0.6,
			// key 1: in=(0.7,0.8,0.9), val=(2,2.5,4), out=(1.0,1.1,1.2)
			0.7, 0.8, 0.9, 2.0, 2.5, 4.0, 1.0, 1.1, 1.2,
			// key 2: in=(1.3,1.4,1.5), val=(5,3.5,7), out=(1.6,1.7,1.8)
			1.3, 1.4, 1.5, 5.0, 3.5, 7.0, 1.6, 1.7, 1.8,
		}, "VEC3", 3, false)
	} else {
		hipsInterp = "LINEAR"
		hipsTransAcc = addFloatAcc([]float32{
			1.0, 2.0, 3.0,
			2.0, 2.5, 4.0,
			5.0, 3.5, 7.0,
		}, "VEC3", 3, false)
	}

	// Spine (node 2) translation + rotation.
	spineTransAcc := addFloatAcc([]float32{
		0.0, 0.5, 0.0,
		0.1, 0.6, 0.2,
		0.3, 0.7, 0.4,
	}, "VEC3", 3, false)

	rotZ := func(deg float64) (float32, float32, float32, float32) {
		h := deg * math.Pi / 360.0
		return 0, 0, float32(math.Sin(h)), float32(math.Cos(h))
	}
	var spineRot []float32
	for _, deg := range []float64{0, 30, 90} {
		x, y, z, w := rotZ(deg)
		spineRot = append(spineRot, x, y, z, w)
	}
	spineRotAcc := addFloatAcc(spineRot, "VEC4", 4, false)

	// Second clip "idle": 1.0s duration.
	idleTimesAcc := addFloatAcc([]float32{0, 1.0}, "SCALAR", 1, true)
	idleTransAcc := addFloatAcc([]float32{
		0, 1, 0,
		0, 1.1, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Armature", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Hips", "children": []int{2}},
			{"name": "Spine"},
		},
		"skins": []map[string]any{
			{
				"name":                "HeroSkin",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{1, 2},
			},
		},
		"materials": []map[string]any{
			{"name": "HeroMat"},
		},
		"meshes": []map[string]any{
			{
				"name": "HeroMesh",
				"primitives": []map[string]any{
					{"attributes": map[string]int{"POSITION": posAcc}, "material": 0},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": walkTimesAcc, "output": hipsTransAcc, "interpolation": hipsInterp},
					{"input": walkTimesAcc, "output": spineTransAcc, "interpolation": "LINEAR"},
					{"input": walkTimesAcc, "output": spineRotAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 2, "path": "translation"}},
					{"sampler": 2, "target": map[string]any{"node": 2, "path": "rotation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimesAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 1, "path": "translation"}},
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

func aspdWriteTempGLB(t *testing.T, data []byte, name string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func aspdNear(a, b, tol float64) bool {
	return math.Abs(a-b) <= tol
}

func TestAnimSpeedScale2xAndHalf(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, false), "in.glb")
	out2x := filepath.Join(t.TempDir(), "fast.glb")
	outHalf := filepath.Join(t.TempDir(), "slow.glb")

	rep2x, err := RetimeAnimGLB(inPath, out2x, AnimSpeedOptions{
		Clip:      "walk",
		Speed:     2.0,
		ZeroStart: true,
	})
	if err != nil {
		t.Fatalf("2x retime failed: %v", err)
	}
	if rep2x.ClipsProcessed != 1 || !aspdNear(rep2x.Speed, 2.0, 1e-6) {
		t.Fatalf("unexpected 2x report: %+v", rep2x)
	}
	if len(rep2x.ClipReports) != 1 || !aspdNear(rep2x.ClipReports[0].DurationBefore, 2.0, 1e-5) || !aspdNear(rep2x.ClipReports[0].DurationAfter, 1.0, 1e-5) {
		t.Fatalf("unexpected 2x clip report: %+v", rep2x.ClipReports)
	}

	raw2x, err := os.ReadFile(out2x)
	if err != nil {
		t.Fatal(err)
	}
	doc2x, err := gltf.Load(raw2x, nil)
	if err != nil {
		t.Fatalf("load 2x glb: %v", err)
	}
	if len(doc2x.Meshes) != 1 || len(doc2x.Skins) != 1 || len(doc2x.Materials) != 1 || len(doc2x.Nodes) != 3 {
		t.Fatalf("scene structure not preserved: meshes=%d skins=%d mats=%d nodes=%d",
			len(doc2x.Meshes), len(doc2x.Skins), len(doc2x.Materials), len(doc2x.Nodes))
	}
	// Untouched clip "idle" must still be 1.0s.
	if len(doc2x.Animations) != 2 || !aspdNear(float64(doc2x.Animations[1].Duration), 1.0, 1e-5) {
		t.Fatalf("idle clip modified unexpectedly: %+v", doc2x.Animations)
	}
	walkCh := doc2x.Animations[0].Channels[0]
	wantTimes := []float32{0.0, 0.25, 1.0}
	for i, w := range wantTimes {
		if !aspdNear(float64(walkCh.Times[i]), float64(w), 1e-5) {
			t.Fatalf("2x key[%d] = %v, want %v", i, walkCh.Times[i], w)
		}
	}

	// 0.5x speed doubles duration (2.0 -> 4.0) across all clips when Clip is empty.
	repHalf, err := RetimeAnimGLB(inPath, outHalf, AnimSpeedOptions{
		Speed:     0.5,
		ZeroStart: true,
	})
	if err != nil {
		t.Fatalf("0.5x retime failed: %v", err)
	}
	if repHalf.ClipsProcessed != 2 {
		t.Fatalf("expected 2 clips processed, got %d", repHalf.ClipsProcessed)
	}
	if !aspdNear(repHalf.ClipReports[0].DurationAfter, 4.0, 1e-5) || !aspdNear(repHalf.ClipReports[1].DurationAfter, 2.0, 1e-5) {
		t.Fatalf("unexpected 0.5x clip reports: %+v", repHalf.ClipReports)
	}
}

func TestAnimSpeedTargetDuration(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, false), "in.glb")
	outPath := filepath.Join(t.TempDir(), "dur.glb")

	rep, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{
		Clip:      "walk",
		Duration:  1.2,
		ZeroStart: true,
	})
	if err != nil {
		t.Fatalf("duration retime failed: %v", err)
	}
	if !aspdNear(rep.ClipReports[0].DurationAfter, 1.2, 1e-5) {
		t.Fatalf("DurationAfter = %v, want 1.2", rep.ClipReports[0].DurationAfter)
	}
	if !aspdNear(rep.Speed, 2.0/1.2, 1e-5) {
		t.Fatalf("effective Speed = %v, want %.6f", rep.Speed, 2.0/1.2)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !aspdNear(float64(doc.Animations[0].Duration), 1.2, 1e-5) {
		t.Fatalf("loaded duration = %v, want 1.2", doc.Animations[0].Duration)
	}
}

func TestAnimSpeedReverse(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0.5, false), "in.glb")
	outPath := filepath.Join(t.TempDir(), "rev.glb")

	rep, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{
		Clip:      "walk",
		Reverse:   true,
		ZeroStart: true,
	})
	if err != nil {
		t.Fatalf("reverse failed: %v", err)
	}
	if !rep.Reversed {
		t.Fatalf("expected Reversed=true in report")
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	ch := doc.Animations[0].Channels[0]
	// Original keys were at [0.5, 1.0, 2.5] (span 2.0).
	// Reversed: t' = 2.5 - (t - 0.5) => [0.5, 2.0, 2.5], then ZeroStart => [0.0, 1.5, 2.0].
	wantTimes := []float32{0.0, 1.5, 2.0}
	for i, wt := range wantTimes {
		if !aspdNear(float64(ch.Times[i]), float64(wt), 1e-5) {
			t.Fatalf("rev key[%d] time = %v, want %v", i, ch.Times[i], wt)
		}
		if i > 0 && !(ch.Times[i] > ch.Times[i-1]) {
			t.Fatalf("timestamps not strictly ascending: %v", ch.Times)
		}
	}
	// First and last values must have swapped: (1,2,3) <-> (5,3.5,7).
	if !aspdNear(float64(ch.Values[0]), 5.0, 1e-5) || !aspdNear(float64(ch.Values[1]), 3.5, 1e-5) || !aspdNear(float64(ch.Values[2]), 7.0, 1e-5) {
		t.Fatalf("first reversed key = %v, want [5 3.5 7]", ch.Values[:3])
	}
	lastOff := (len(ch.Times) - 1) * 3
	if !aspdNear(float64(ch.Values[lastOff]), 1.0, 1e-5) || !aspdNear(float64(ch.Values[lastOff+1]), 2.0, 1e-5) || !aspdNear(float64(ch.Values[lastOff+2]), 3.0, 1e-5) {
		t.Fatalf("last reversed key = %v, want [1 2 3]", ch.Values[lastOff:lastOff+3])
	}
}

func TestAnimSpeedZeroStartToggle(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0.5, false), "in.glb")
	outZero := filepath.Join(t.TempDir(), "zero.glb")
	outKeep := filepath.Join(t.TempDir(), "keep.glb")

	if _, err := RetimeAnimGLB(inPath, outZero, AnimSpeedOptions{
		Clip:      "walk",
		ZeroStart: true,
	}); err != nil {
		t.Fatal(err)
	}
	rawZero, _ := os.ReadFile(outZero)
	docZero, err := gltf.Load(rawZero, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !aspdNear(float64(docZero.Animations[0].Channels[0].Times[0]), 0.0, 1e-5) {
		t.Fatalf("ZeroStart=true start = %v, want 0.0", docZero.Animations[0].Channels[0].Times[0])
	}

	if _, err := RetimeAnimGLB(inPath, outKeep, AnimSpeedOptions{
		Clip:      "walk",
		ZeroStart: false,
	}); err != nil {
		t.Fatal(err)
	}
	rawKeep, _ := os.ReadFile(outKeep)
	docKeep, err := gltf.Load(rawKeep, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !aspdNear(float64(docKeep.Animations[0].Channels[0].Times[0]), 0.5, 1e-5) {
		t.Fatalf("ZeroStart=false start = %v, want 0.5", docKeep.Animations[0].Channels[0].Times[0])
	}
}

func TestAnimSpeedLockRootXZAndY(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, false), "in.glb")
	outXZ := filepath.Join(t.TempDir(), "lock_xz.glb")
	outXYZ := filepath.Join(t.TempDir(), "lock_xyz.glb")

	repXZ, err := RetimeAnimGLB(inPath, outXZ, AnimSpeedOptions{
		Clip:       "walk",
		ZeroStart:  true,
		LockRootXZ: true,
	})
	if err != nil {
		t.Fatalf("lock XZ failed: %v", err)
	}
	if !repXZ.RootLockedXZ || repXZ.RootLockedY {
		t.Fatalf("unexpected lock flags in report: %+v", repXZ)
	}
	rawXZ, _ := os.ReadFile(outXZ)
	docXZ, err := gltf.Load(rawXZ, nil)
	if err != nil {
		t.Fatal(err)
	}
	hipsCh := docXZ.Animations[0].Channels[0]
	for k := range len(hipsCh.Times) {
		x, z := hipsCh.Values[k*3+0], hipsCh.Values[k*3+2]
		if !aspdNear(float64(x), 1.0, 1e-5) || !aspdNear(float64(z), 3.0, 1e-5) {
			t.Fatalf("key %d XZ = (%v, %v), want (1, 3)", k, x, z)
		}
	}
	// Y must remain unlocked on Hips: [2.0, 2.5, 3.5].
	if !aspdNear(float64(hipsCh.Values[2*3+1]), 3.5, 1e-5) {
		t.Fatalf("Hips Y should remain unlocked, got %v", hipsCh.Values[2*3+1])
	}
	// Child bone Spine (channel 1) translation must remain untouched: last key (0.3, 0.7, 0.4).
	spineCh := docXZ.Animations[0].Channels[1]
	if !aspdNear(float64(spineCh.Values[2*3+0]), 0.3, 1e-5) || !aspdNear(float64(spineCh.Values[2*3+2]), 0.4, 1e-5) {
		t.Fatalf("Spine translation should be untouched, got %v", spineCh.Values[2*3:2*3+3])
	}

	// Lock both XZ and Y with explicit RootNode.
	repXYZ, err := RetimeAnimGLB(inPath, outXYZ, AnimSpeedOptions{
		Clip:       "walk",
		ZeroStart:  true,
		LockRootXZ: true,
		LockRootY:  true,
		RootNode:   "Hips",
	})
	if err != nil {
		t.Fatalf("lock XYZ failed: %v", err)
	}
	if !repXYZ.RootLockedXZ || !repXYZ.RootLockedY {
		t.Fatalf("unexpected XYZ lock flags: %+v", repXYZ)
	}
	rawXYZ, _ := os.ReadFile(outXYZ)
	docXYZ, err := gltf.Load(rawXYZ, nil)
	if err != nil {
		t.Fatal(err)
	}
	hipsXYZ := docXYZ.Animations[0].Channels[0]
	for k := range len(hipsXYZ.Times) {
		if !aspdNear(float64(hipsXYZ.Values[k*3+0]), 1.0, 1e-5) ||
			!aspdNear(float64(hipsXYZ.Values[k*3+1]), 2.0, 1e-5) ||
			!aspdNear(float64(hipsXYZ.Values[k*3+2]), 3.0, 1e-5) {
			t.Fatalf("key %d XYZ = %v, want [1 2 3]", k, hipsXYZ.Values[k*3:k*3+3])
		}
	}
}

func TestAnimSpeedCubicSplineTangents(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, true), "cubic.glb")
	outPath := filepath.Join(t.TempDir(), "cubic_out.glb")

	_, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{
		Clip:      "walk",
		Speed:     2.0,
		Reverse:   true,
		ZeroStart: true,
	})
	if err != nil {
		t.Fatalf("cubic spline retime failed: %v", err)
	}
	raw, _ := os.ReadFile(outPath)
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load cubic output: %v", err)
	}
	ch := doc.Animations[0].Channels[0]
	if ch.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("interpolation = %q, want CUBICSPLINE", ch.Interpolation)
	}
	// Key 0 in output comes from original key 2: in=(1.3,1.4,1.5), val=(5,3.5,7), out=(1.6,1.7,1.8).
	// After reverse: in = -origOut = (-1.6,-1.7,-1.8), val = (5,3.5,7), out = -origIn = (-1.3,-1.4,-1.5).
	// After speed=2.0: tangents scale by speed (2.0) => in=(-3.2,-3.4,-3.6), out=(-2.6,-2.8,-3.0).
	if !aspdNear(float64(ch.Values[0]), -3.2, 1e-4) ||
		!aspdNear(float64(ch.Values[3]), 5.0, 1e-4) ||
		!aspdNear(float64(ch.Values[6]), -2.6, 1e-4) {
		t.Fatalf("unexpected cubic key 0: %v", ch.Values[:9])
	}
}

func TestAnimSpeedDeterminism(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0.25, false), "in.glb")
	dir := t.TempDir()
	outA := filepath.Join(dir, "a.glb")
	outB := filepath.Join(dir, "b.glb")

	opts := AnimSpeedOptions{
		Speed:      1.5,
		Reverse:    true,
		ZeroStart:  true,
		LockRootXZ: true,
	}
	if _, err := RetimeAnimGLB(inPath, outA, opts); err != nil {
		t.Fatal(err)
	}
	if _, err := RetimeAnimGLB(inPath, outB, opts); err != nil {
		t.Fatal(err)
	}
	bA, _ := os.ReadFile(outA)
	bB, _ := os.ReadFile(outB)
	if !bytes.Equal(bA, bB) {
		t.Fatalf("non-deterministic GLB output: len(A)=%d len(B)=%d", len(bA), len(bB))
	}
}

func TestAnimSpeedErrors(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, false), "in.glb")
	outPath := filepath.Join(t.TempDir(), "out.glb")

	if _, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{Speed: -1}); err == nil {
		t.Fatal("expected error for negative speed")
	}
	if _, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{Speed: 2.0, Duration: 1.0}); err == nil {
		t.Fatal("expected error for mutually exclusive speed and duration")
	}
	if _, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, err := RetimeAnimGLB(inPath, outPath, AnimSpeedOptions{LockRootXZ: true, RootNode: "NoSuchNode"}); err == nil {
		t.Fatal("expected error for missing root node")
	}
}

func TestAnimSpeedClipByIndex(t *testing.T) {
	inPath := aspdWriteTempGLB(t, aspdBuildTestGLB(t, 0, false), "in.glb")
	out := filepath.Join(t.TempDir(), "out.glb")

	// Index 1 is "idle" (1 s); walk keeps its 2 s.
	rep, err := RetimeAnimGLB(inPath, out, AnimSpeedOptions{Clip: "1", Speed: 2, ZeroStart: true})
	if err != nil {
		t.Fatalf("retime by index: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.ClipReports[0].Name != "idle" || !aspdNear(rep.ClipReports[0].DurationAfter, 0.5, 1e-5) {
		t.Fatalf("unexpected report: %+v", rep)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !aspdNear(float64(doc.Animations[0].Duration), 2.0, 1e-5) {
		t.Fatalf("walk retimed by index 1: duration %v", doc.Animations[0].Duration)
	}

	if _, err := RetimeAnimGLB(inPath, out, AnimSpeedOptions{Clip: "2", Speed: 2}); err == nil {
		t.Fatal("out-of-range index 2 accepted")
	}
}
