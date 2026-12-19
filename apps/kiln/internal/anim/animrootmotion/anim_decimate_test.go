package animrootmotion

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

func adecTestRotY(deg float64) (float32, float32, float32, float32) {
	h := deg * math.Pi / 360.0
	return 0, float32(math.Sin(h)), 0, float32(math.Cos(h))
}

func adecBuildTestGLB(t *testing.T) []byte {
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
	morph0 := addFloatAcc([]float32{0, 0.1, 0, 0, 0.1, 0, 0, 0.1, 0}, "VEC3", 3, false)
	morph1 := addFloatAcc([]float32{0.1, 0, 0, 0.1, 0, 0, 0.1, 0, 0}, "VEC3", 3, false)

	// 61 densely sampled keyframes over [0, 2.0]s (30 fps).
	const nKeys = 61
	times := make([]float32, nKeys)
	transLinear := make([]float32, 0, nKeys*3)
	rotSpin := make([]float32, 0, nKeys*4)
	scaleConst := make([]float32, 0, nKeys*3)
	weightsVals := make([]float32, 0, nKeys*2)
	stepVals := make([]float32, 0, nKeys*3)

	for i := range nKeys {
		u := float64(i) / float64(nKeys-1)
		tf := float32(u * 2.0)
		times[i] = tf

		// Translation: linear ramp on X (collinear) + smooth sine bump on Y.
		transLinear = append(transLinear,
			float32(u*4.0),
			float32(0.25*math.Sin(u*math.Pi)),
			0,
		)

		// Rotation: smooth 360-degree spin around Y plus slight wobble.
		deg := u*360.0 + 3.0*math.Sin(u*2.0*math.Pi)
		qx, qy, qz, qw := adecTestRotY(deg)
		rotSpin = append(rotSpin, qx, qy, qz, qw)

		// Scale: constant (1, 1, 1) with tiny 1e-5 noise well below 1e-3 tol.
		scaleConst = append(scaleConst, 1.0+float32(1e-5*math.Sin(u*10)), 1.0, 1.0)

		// Morph weights (2 targets): target 0 ramps linearly (collinear), target 1 has a curve.
		weightsVals = append(weightsVals,
			float32(u),
			float32(0.5*(1.0-math.Cos(u*2.0*math.Pi))),
		)

		// STEP channel: 3 plateaus (0..19 -> 0, 20..39 -> 2, 40..60 -> 5).
		var sx float32
		switch {
		case i < 20:
			sx = 0
		case i < 40:
			sx = 2
		default:
			sx = 5
		}
		stepVals = append(stepVals, sx, 0, 0)
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	transAcc := addFloatAcc(transLinear, "VEC3", 3, false)
	rotAcc := addFloatAcc(rotSpin, "VEC4", 4, false)
	scaleAcc := addFloatAcc(scaleConst, "VEC3", 3, false)
	weightsAcc := addFloatAcc(weightsVals, "SCALAR", 1, false)
	stepAcc := addFloatAcc(stepVals, "VEC3", 3, false)

	// CUBICSPLINE channel with 3 keys and non-zero tangents.
	tCubic := addFloatAcc([]float32{0.0, 1.0, 2.0}, "SCALAR", 1, true)
	cubicAcc := addFloatAcc([]float32{
		0, 0, 0, 0, 0, 0, 1.5, 0.5, 0,
		0.5, -0.5, 0, 2, 1, 0, 0.5, 1.0, 0,
		-1.0, 0.5, 0, 4, 0, 0, 0, 0, 0,
	}, "VEC3", 3, false)

	// Second clip "idle" (41 collinear keyframes) to test -clip filtering and multi-clip mode.
	const idleKeys = 41
	idleTimes := make([]float32, idleKeys)
	idleTrans := make([]float32, 0, idleKeys*3)
	for i := range idleKeys {
		u := float64(i) / float64(idleKeys-1)
		idleTimes[i] = float32(u * 1.0)
		idleTrans = append(idleTrans, float32(u*2.0), 0, 0)
	}
	tIdle := addFloatAcc(idleTimes, "SCALAR", 1, true)
	idleTransAcc := addFloatAcc(idleTrans, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Root", "mesh": 0, "children": []int{1, 2}},
			{"name": "Child"},
			{"name": "CubicNode"},
		},
		"meshes": []map[string]any{
			{
				"name":    "TestMesh",
				"weights": []float32{0, 0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": morph0},
							{"POSITION": morph1},
						},
					},
				},
			},
		},
		"animations": []map[string]any{
			{
				"name": "walk",
				"samplers": []map[string]any{
					{"input": tAcc, "output": transAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": rotAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": scaleAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": weightsAcc, "interpolation": "LINEAR"},
					{"input": tAcc, "output": stepAcc, "interpolation": "STEP"},
					{"input": tCubic, "output": cubicAcc, "interpolation": "CUBICSPLINE"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 0, "path": "weights"}},
					{"sampler": 4, "target": map[string]any{"node": 1, "path": "translation"}},
					{"sampler": 5, "target": map[string]any{"node": 2, "path": "translation"}},
				},
			},
			{
				"name": "idle",
				"samplers": []map[string]any{
					{"input": tIdle, "output": idleTransAcc, "interpolation": "LINEAR"},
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

func TestAnimDecimateErrorBoundsAndPreservation(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	inGLB := adecBuildTestGLB(t)
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimDecimateOptions()
	rep, err := DecimateAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("DecimateAnimGLB: %v", err)
	}

	if rep.ClipsProcessed != 2 || rep.TotalAnimations != 2 {
		t.Fatalf("expected 2 clips processed & total, got processed=%d total=%d", rep.ClipsProcessed, rep.TotalAnimations)
	}
	if rep.OutputKeyframes >= rep.OriginalKeyframes {
		t.Fatalf("expected fewer output keyframes, got %d -> %d", rep.OriginalKeyframes, rep.OutputKeyframes)
	}
	if rep.OutputBytes >= rep.OriginalBytes {
		t.Fatalf("expected smaller output GLB, got %d -> %d bytes", rep.OriginalBytes, rep.OutputBytes)
	}
	if rep.ReductionPct <= 0 {
		t.Fatalf("expected positive reductionPct, got %v", rep.ReductionPct)
	}

	inDoc, err := gltf.Load(inGLB, nil)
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

	if len(outDoc.Nodes) != len(inDoc.Nodes) || len(outDoc.Meshes) != len(inDoc.Meshes) {
		t.Fatalf("nodes/meshes not preserved: nodes %d->%d, meshes %d->%d",
			len(inDoc.Nodes), len(outDoc.Nodes), len(inDoc.Meshes), len(outDoc.Meshes))
	}

	// Verify walk clip channels against strict error bounds at every original keyframe timestamp.
	origWalk := inDoc.Animations[0]
	outWalk := outDoc.Animations[0]
	if len(outWalk.Channels) != len(origWalk.Channels) {
		t.Fatalf("walk channel count mismatch: %d -> %d", len(origWalk.Channels), len(outWalk.Channels))
	}

	for ci, origCh := range origWalk.Channels {
		outCh := outWalk.Channels[ci]

		// CUBICSPLINE must be completely untouched.
		if origCh.Interpolation == gltf.InterpolationCubicSpline {
			if outCh.Interpolation != gltf.InterpolationCubicSpline {
				t.Fatalf("ch %d: expected CUBICSPLINE preserved, got %v", ci, outCh.Interpolation)
			}
			if len(outCh.Times) != len(origCh.Times) || len(outCh.Values) != len(origCh.Values) {
				t.Fatalf("ch %d: CUBICSPLINE key/value count changed", ci)
			}
			for i := range origCh.Values {
				if outCh.Values[i] != origCh.Values[i] {
					t.Fatalf("ch %d: CUBICSPLINE value[%d] changed: %v -> %v", ci, i, origCh.Values[i], outCh.Values[i])
				}
			}
			continue
		}

		// Endpoints must be preserved when CollapseConstant is false.
		if outCh.Times[0] != origCh.Times[0] || outCh.Times[len(outCh.Times)-1] != origCh.Times[len(origCh.Times)-1] {
			t.Fatalf("ch %d (%s): endpoints drifted: [%g..%g] -> [%g..%g]",
				ci, origCh.Path, origCh.Times[0], origCh.Times[len(origCh.Times)-1],
				outCh.Times[0], outCh.Times[len(outCh.Times)-1])
		}

		// Constant scale channel should collapse to 2 endpoints by default.
		if origCh.Path == gltf.PathScale {
			if len(outCh.Times) != 2 {
				t.Fatalf("constant scale channel expected 2 endpoint keys, got %d", len(outCh.Times))
			}
		}

		// STEP channel had 3 plateaus -> should keep 4 keys: t=0, jump1 (k=20), jump2 (k=40), and end (k=60).
		if origCh.Interpolation == gltf.InterpolationStep {
			if len(outCh.Times) != 4 {
				t.Fatalf("STEP channel expected 4 keys (start, 2 jumps, end), got %d", len(outCh.Times))
			}
		}

		// Evaluate decimated channel at every original keyframe time and check error <= tol.
		tol := adecToleranceForPath(origCh.Path, adecTolerances{
			pos:    opts.PosTol,
			rotDeg: opts.RotTolDeg,
			scale:  opts.ScaleTol,
			weight: opts.WeightTol,
		})
		for k, kt := range origCh.Times {
			origVal := origCh.Values[k*origCh.Stride : (k+1)*origCh.Stride]
			decVal := animcore.SampleOrigChannelFlat(outCh, kt)
			errVal := adecKeyDistance(origCh.Path, origVal, decVal)
			if errVal > tol+1e-4 {
				t.Fatalf("ch %d (%s/%v) at k=%d t=%g: error %g exceeds tol %g",
					ci, origCh.Path, origCh.Interpolation, k, kt, errVal, tol)
			}
		}
	}

	// Verify idle clip (pure collinear ramp) reduced from 41 keys to 2 keys.
	outIdle := outDoc.Animations[1]
	if len(outIdle.Channels[0].Times) != 2 {
		t.Fatalf("collinear idle channel expected 2 keys, got %d", len(outIdle.Channels[0].Times))
	}

	// Verify reported walk errors are <= tolerances.
	walkRep := rep.Clips[0]
	if walkRep.MaxPosError > opts.PosTol+1e-6 {
		t.Fatalf("walk maxPosError %g > posTol %g", walkRep.MaxPosError, opts.PosTol)
	}
	if walkRep.MaxRotErrorDeg > opts.RotTolDeg+1e-6 {
		t.Fatalf("walk maxRotErrorDeg %g > rotTolDeg %g", walkRep.MaxRotErrorDeg, opts.RotTolDeg)
	}
	if walkRep.CubicPreserved != 1 {
		t.Fatalf("expected 1 cubic channel preserved, got %d", walkRep.CubicPreserved)
	}
}

func TestAnimDecimateCollapseConstantAndSingleClip(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	inGLB := adecBuildTestGLB(t)
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimDecimateOptions()
	opts.Clip = "walk"
	opts.CollapseConstant = true

	rep, err := DecimateAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("DecimateAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.TotalAnimations != 2 {
		t.Fatalf("expected 1 clip processed of 2 total, got processed=%d total=%d", rep.ClipsProcessed, rep.TotalAnimations)
	}
	if rep.Clips[0].ConstantCollapsed != 1 {
		t.Fatalf("expected 1 constant channel collapsed, got %d", rep.Clips[0].ConstantCollapsed)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	outDoc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Scale channel (index 2 in walk) should be collapsed to 1 keyframe.
	if got := len(outDoc.Animations[0].Channels[2].Times); got != 1 {
		t.Fatalf("expected constant scale channel collapsed to 1 keyframe, got %d", got)
	}
	// Untouched "idle" clip should still have all 41 keyframes.
	if got := len(outDoc.Animations[1].Channels[0].Times); got != 41 {
		t.Fatalf("expected untouched idle clip to keep 41 keyframes, got %d", got)
	}
}

func TestAnimDecimateDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	if err := os.WriteFile(inPath, adecBuildTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := DecimateAnimGLB(inPath, out1, DefaultAnimDecimateOptions()); err != nil {
		t.Fatal(err)
	}
	if _, err := DecimateAnimGLB(inPath, out2, DefaultAnimDecimateOptions()); err != nil {
		t.Fatal(err)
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
		t.Fatalf("DecimateAnimGLB output is not deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestAnimDecimateValidationErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, adecBuildTestGLB(t), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := DecimateAnimGLB("", outPath, AnimDecimateOptions{}); err == nil {
		t.Fatal("expected error for empty input path")
	}
	if _, err := DecimateAnimGLB(inPath, "", AnimDecimateOptions{}); err == nil {
		t.Fatal("expected error for empty output path")
	}
	if _, err := DecimateAnimGLB(inPath, outPath, AnimDecimateOptions{PosTol: -0.1, PosTolSet: true}); err == nil {
		t.Fatal("expected error for negative pos-tol")
	}
	if _, err := DecimateAnimGLB(inPath, outPath, AnimDecimateOptions{RotTolDeg: math.NaN(), RotTolSet: true}); err == nil {
		t.Fatal("expected error for NaN rot-tol-deg")
	}
	if _, err := DecimateAnimGLB(inPath, outPath, AnimDecimateOptions{Clip: "nonexistent"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected clip not found error, got %v", err)
	}
}
