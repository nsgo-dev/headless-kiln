package animrootmotion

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

// arespBuildTestGLB builds a synthetic rigged GLB with meshes, a skin, materials,
// morph weights, and two 60fps animations ("walk" and "idle") for resample tests.
func arespBuildTestGLB(t *testing.T) []byte {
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
	morphDeltaAcc := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)

	// 2 identity inverse bind matrices for the 2 joints.
	ibm := make([]float32, 2*16)
	for j := range 2 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	// 60fps over 1.0 second = 61 keyframes.
	const nKeys = 61
	times := make([]float32, nKeys)
	linearTrans := make([]float32, 0, nKeys*3)
	curvedTrans := make([]float32, 0, nKeys*3)
	constScale := make([]float32, 0, nKeys*3)
	curvedRot := make([]float32, 0, nKeys*4)
	curvedWeights := make([]float32, 0, nKeys)

	for i := range nKeys {
		u := float64(i) / float64(nKeys-1)
		times[i] = float32(u)

		// Purely linear translation from (0,0,0) to (2,0,0).
		linearTrans = append(linearTrans, float32(2.0*u), 0, 0)

		// Curved translation: sine wave along Y.
		curvedTrans = append(curvedTrans, float32(u), float32(0.5*math.Sin(2*math.Pi*u)), 0)

		// Constant scale: (1, 1, 1) everywhere.
		constScale = append(constScale, 1, 1, 1)

		// Curved rotation around Z: 0 -> 90 deg with cubic ease + small sine ripple.
		angleRad := (math.Pi / 2.0) * (0.5 - 0.5*math.Cos(math.Pi*u))
		half := 0.5 * angleRad
		curvedRot = append(curvedRot, 0, 0, float32(math.Sin(half)), float32(math.Cos(half)))

		// Curved morph weight: 0 -> 1 -> 0 bell curve.
		curvedWeights = append(curvedWeights, float32(math.Sin(math.Pi*u)))
	}

	timesAcc := addFloatAcc(times, "SCALAR", 1, true)
	linearTransAcc := addFloatAcc(linearTrans, "VEC3", 3, false)
	curvedTransAcc := addFloatAcc(curvedTrans, "VEC3", 3, false)
	constScaleAcc := addFloatAcc(constScale, "VEC3", 3, false)
	curvedRotAcc := addFloatAcc(curvedRot, "VEC4", 4, false)
	curvedWeightsAcc := addFloatAcc(curvedWeights, "SCALAR", 1, false)

	// Second clip "idle": 21 keyframes over 2.0s (10fps), linear translation.
	const idleKeys = 21
	idleTimes := make([]float32, idleKeys)
	idleTrans := make([]float32, 0, idleKeys*3)
	for i := range idleKeys {
		u := float64(i) / float64(idleKeys-1)
		idleTimes[i] = float32(2.0 * u)
		idleTrans = append(idleTrans, 0, float32(0.1*math.Sin(math.Pi*u)), 0)
	}
	idleTimesAcc := addFloatAcc(idleTimes, "SCALAR", 1, true)
	idleTransAcc := addFloatAcc(idleTrans, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"materials": []map[string]any{
			{"name": "HeroMat"},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "skin": 0, "children": []int{1}},
			{"name": "Arm"},
		},
		"skins": []map[string]any{
			{
				"name":                "Rig",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1},
			},
		},
		"meshes": []map[string]any{
			{
				"name":    "HeroMesh",
				"weights": []float32{0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"material":   0,
						"targets": []map[string]int{
							{"POSITION": morphDeltaAcc},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": timesAcc, "output": linearTransAcc, "interpolation": "LINEAR"},
					{"input": timesAcc, "output": curvedTransAcc, "interpolation": "LINEAR"},
					{"input": timesAcc, "output": constScaleAcc, "interpolation": "LINEAR"},
					{"input": timesAcc, "output": curvedRotAcc, "interpolation": "LINEAR"},
					{"input": timesAcc, "output": curvedWeightsAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 4, "target": map[string]any{"node": 0, "path": "weights"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": idleTimesAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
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

func arespWriteTempGLB(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAnimResampleUniformFPS(t *testing.T) {
	dir := t.TempDir()
	inPath := arespWriteTempGLB(t, dir, "in.glb", arespBuildTestGLB(t))
	outPath := filepath.Join(dir, "out.glb")

	rep, err := ResampleAnimGLB(inPath, outPath, AnimResampleOptions{
		Clip:     "walk",
		FPS:      15,
		Simplify: false,
	})
	if err != nil {
		t.Fatalf("ResampleAnimGLB: %v", err)
	}

	if rep.ClipsProcessed != 1 {
		t.Fatalf("ClipsProcessed = %d, want 1", rep.ClipsProcessed)
	}
	if rep.ChannelsProcessed != 5 {
		t.Fatalf("ChannelsProcessed = %d, want 5", rep.ChannelsProcessed)
	}
	// 5 channels * 61 keys = 305 before; 5 channels * 16 keys (0, 1/15..14/15, 1.0) = 80 after.
	if rep.KeysBefore != 305 || rep.KeysAfter != 80 {
		t.Fatalf("keys before/after = %d/%d, want 305/80", rep.KeysBefore, rep.KeysAfter)
	}
	if rep.FPS != 15 {
		t.Fatalf("FPS = %g, want 15", rep.FPS)
	}
	if rep.ReductionPct <= 70 {
		t.Fatalf("ReductionPct = %g, want > 70", rep.ReductionPct)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Animations) != 2 {
		t.Fatalf("output animations = %d, want 2", len(doc.Animations))
	}

	walk := doc.Animations[0]
	for ci, ch := range walk.Channels {
		if len(ch.Times) != 16 {
			t.Errorf("walk channel %d len(Times) = %d, want 16", ci, len(ch.Times))
		}
		if ch.Times[0] != 0 {
			t.Errorf("walk channel %d first time = %g, want 0", ci, ch.Times[0])
		}
		if math.Abs(float64(ch.Times[len(ch.Times)-1])-1.0) > 1e-6 {
			t.Errorf("walk channel %d last time = %g, want 1.0", ci, ch.Times[len(ch.Times)-1])
		}
		for k := 1; k < len(ch.Times); k++ {
			dt := float64(ch.Times[k] - ch.Times[k-1])
			if math.Abs(dt-1.0/15.0) > 1e-4 {
				t.Errorf("walk channel %d step %d dt = %g, want ~%g", ci, k, dt, 1.0/15.0)
			}
		}
	}

	// Untouched clip "idle" must keep all 21 keyframes intact.
	idle := doc.Animations[1]
	if idle.Name != "idle" || len(idle.Channels) != 1 || len(idle.Channels[0].Times) != 21 {
		t.Fatalf("untouched idle clip was altered: name=%q channels=%d keys=%d",
			idle.Name, len(idle.Channels), len(idle.Channels[0].Times))
	}
}

func TestAnimResampleRDPSimplificationAndAccuracy(t *testing.T) {
	dir := t.TempDir()
	inBytes := arespBuildTestGLB(t)
	inPath := arespWriteTempGLB(t, dir, "in.glb", inBytes)
	outPath := filepath.Join(dir, "out.glb")

	opts := AnimResampleOptions{
		Clip:      "walk",
		FPS:       0,
		Simplify:  true,
		PosTol:    0.002,
		RotTolDeg: 0.25,
		ScaleTol:  0.001,
		WeightTol: 0.002,
	}
	rep, err := ResampleAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ResampleAnimGLB: %v", err)
	}
	if rep.KeysAfter >= rep.KeysBefore {
		t.Fatalf("expected keyframe reduction, got %d -> %d", rep.KeysBefore, rep.KeysAfter)
	}

	srcDoc, err := gltf.Load(inBytes, nil)
	if err != nil {
		t.Fatal(err)
	}
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}

	srcWalk := srcDoc.Animations[0]
	outWalk := outDoc.Animations[0]
	if len(outWalk.Channels) != 5 {
		t.Fatalf("channels = %d, want 5", len(outWalk.Channels))
	}

	// Channel 0: purely linear translation -> collapsed to 2 endpoints.
	if got := len(outWalk.Channels[0].Times); got != 2 {
		t.Errorf("linear translation keys = %d, want 2", got)
	}
	// Channel 2: constant scale -> collapsed to 2 endpoints.
	if got := len(outWalk.Channels[2].Times); got != 2 {
		t.Errorf("constant scale keys = %d, want 2", got)
	}
	// Channel 1: curved translation -> reduced, and max Euclidean error <= PosTol.
	if got := len(outWalk.Channels[1].Times); got <= 2 || got >= 61 {
		t.Errorf("curved translation keys = %d, want strictly between 2 and 61", got)
	}
	// Channel 3: curved rotation -> reduced, and max SLERP geodesic error <= RotTolDeg.
	if got := len(outWalk.Channels[3].Times); got <= 2 || got >= 61 {
		t.Errorf("curved rotation keys = %d, want strictly between 2 and 61", got)
	}
	// Channel 4: curved morph weights -> reduced, and max error <= WeightTol.
	if got := len(outWalk.Channels[4].Times); got <= 2 || got >= 61 {
		t.Errorf("curved weights keys = %d, want strictly between 2 and 61", got)
	}

	// Verify reconstruction accuracy at every original timestamp for every channel.
	for ci := range srcWalk.Channels {
		sCh := srcWalk.Channels[ci]
		oCh := outWalk.Channels[ci]
		for _, ts := range sCh.Times {
			sv := animcore.SampleOrigChannelFlat(sCh, ts)
			ov := animcore.SampleOrigChannelFlat(oCh, ts)
			switch sCh.Path {
			case gltf.PathTranslation:
				d := math.Sqrt(
					math.Pow(float64(sv[0]-ov[0]), 2) +
						math.Pow(float64(sv[1]-ov[1]), 2) +
						math.Pow(float64(sv[2]-ov[2]), 2),
				)
				if d > opts.PosTol+1e-5 {
					t.Errorf("ch %d translation error at t=%g: %g > %g", ci, ts, d, opts.PosTol)
				}
			case gltf.PathRotation:
				qa := arespQuatNorm(arespQuat{float64(sv[0]), float64(sv[1]), float64(sv[2]), float64(sv[3])})
				qb := arespQuatNorm(arespQuat{float64(ov[0]), float64(ov[1]), float64(ov[2]), float64(ov[3])})
				ang := arespQuatAngleDeg(qa, qb)
				if ang > opts.RotTolDeg+1e-3 {
					t.Errorf("ch %d rotation error at t=%g: %g deg > %g deg", ci, ts, ang, opts.RotTolDeg)
				}
			case gltf.PathScale:
				d := math.Sqrt(
					math.Pow(float64(sv[0]-ov[0]), 2) +
						math.Pow(float64(sv[1]-ov[1]), 2) +
						math.Pow(float64(sv[2]-ov[2]), 2),
				)
				if d > opts.ScaleTol+1e-5 {
					t.Errorf("ch %d scale error at t=%g: %g > %g", ci, ts, d, opts.ScaleTol)
				}
			case gltf.PathWeights:
				d := math.Abs(float64(sv[0] - ov[0]))
				if d > opts.WeightTol+1e-5 {
					t.Errorf("ch %d weight error at t=%g: %g > %g", ci, ts, d, opts.WeightTol)
				}
			}
		}
	}
}

func TestAnimResampleAllClipsPreservesSceneAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := arespWriteTempGLB(t, dir, "in.glb", arespBuildTestGLB(t))
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := AnimResampleOptions{
		FPS:      30,
		Simplify: true,
	}
	rep1, err := ResampleAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	rep2, err := ResampleAnimGLB(inPath, out2, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}

	if rep1.ClipsProcessed != 2 || len(rep1.ClipReports) != 2 {
		t.Fatalf("ClipsProcessed = %d, ClipReports = %d, want 2", rep1.ClipsProcessed, len(rep1.ClipReports))
	}
	if rep1.ClipReports[0].Name != "walk" || rep1.ClipReports[1].Name != "idle" {
		t.Fatalf("clip names = %q, %q, want walk, idle", rep1.ClipReports[0].Name, rep1.ClipReports[1].Name)
	}
	if rep1.KeysBefore != rep2.KeysBefore || rep1.KeysAfter != rep2.KeysAfter {
		t.Fatalf("non-deterministic counts: %+v vs %+v", rep1, rep2)
	}

	b1, err := os.ReadFile(out1)
	if err != nil {
		t.Fatal(err)
	}
	b2, err := os.ReadFile(out2)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("output GLB is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}

	// Verify non-animation scene data is preserved.
	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if len(doc.Meshes) != 1 || doc.Meshes[0].Name != "HeroMesh" {
		t.Errorf("meshes not preserved: %+v", doc.Meshes)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 2 {
		t.Errorf("skins not preserved: %+v", doc.Skins)
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "HeroMat" {
		t.Errorf("materials not preserved: %+v", doc.Materials)
	}
	if len(doc.Nodes) != 2 || doc.Nodes[0].Name != "Root" || doc.Nodes[1].Name != "Arm" {
		t.Errorf("nodes not preserved: %+v", doc.Nodes)
	}
}

func TestAnimResampleErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := arespWriteTempGLB(t, dir, "in.glb", arespBuildTestGLB(t))
	outPath := filepath.Join(dir, "out.glb")

	if _, err := ResampleAnimGLB(inPath, outPath, AnimResampleOptions{Clip: "nonexistent"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, err := ResampleAnimGLB(inPath, outPath, AnimResampleOptions{FPS: -10}); err == nil {
		t.Fatal("expected error for negative FPS")
	}
	if _, err := ResampleAnimGLB(inPath, outPath, AnimResampleOptions{PosTol: -0.01}); err == nil {
		t.Fatal("expected error for negative PosTol")
	}
	if _, err := ResampleAnimGLB(inPath, outPath, AnimResampleOptions{RotTolDeg: math.NaN()}); err == nil {
		t.Fatal("expected error for NaN RotTolDeg")
	}
}
