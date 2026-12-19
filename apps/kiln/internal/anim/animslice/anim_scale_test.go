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

func asclRotAxisAngle(ax, ay, az, deg float64) (float32, float32, float32, float32) {
	n := math.Sqrt(ax*ax + ay*ay + az*az)
	if n == 0 {
		return 0, 0, 0, 1
	}
	h := deg * math.Pi / 360.0
	s := math.Sin(h) / n
	return float32(ax * s), float32(ay * s), float32(az * s), float32(math.Cos(h))
}

func asclBuildTestGLB(t *testing.T, cubic bool) []byte {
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
	morphDeltaAcc := addFloatAcc([]float32{0, 0.5, 0, 0, 0.5, 0, 0, 0.5, 0}, "VEC3", 3, false)

	// Node 0: Root (rest T=(10, 0, 0), rest R=identity, rest S=(1,1,1))
	// Node 1: Arm_L (rest T=(1, 2, 0), rest R=Y+30deg, rest S=(2, 2, 2))
	// Node 2: Face (mesh with 2 morph targets)
	rx, ry, rz, rw := asclRotAxisAngle(0, 1, 0, 30)

	// Walk clip: 3 keyframes at 0.0, 0.5, 1.0
	tWalk := addFloatAcc([]float32{0.0, 0.5, 1.0}, "SCALAR", 1, true)

	// Root translation: (10, 0, 0) -> (12, 0, 0) -> (14, 0, 0) (or CUBICSPLINE)
	var rootTransAcc int
	rootInterp := "LINEAR"
	if cubic {
		rootInterp = "CUBICSPLINE"
		rootTransAcc = addFloatAcc([]float32{
			0, 0, 0, 10, 0, 0, 1, 0, 0,
			1, 0, 0, 12, 0, 0, 1, 0, 0,
			1, 0, 0, 14, 0, 0, 0, 0, 0,
		}, "VEC3", 3, false)
	} else {
		rootTransAcc = addFloatAcc([]float32{
			10, 0, 0,
			12, 0, 0,
			14, 0, 0,
		}, "VEC3", 3, false)
	}

	// Arm_L rotation: Y+30deg (0 deg from rest) -> Y+60deg (30 deg from rest) -> Y+90deg (60 deg from rest)
	r0x, r0y, r0z, r0w := asclRotAxisAngle(0, 1, 0, 30)
	r1x, r1y, r1z, r1w := asclRotAxisAngle(0, 1, 0, 60)
	r2x, r2y, r2z, r2w := asclRotAxisAngle(0, 1, 0, 90)
	armRotAcc := addFloatAcc([]float32{
		r0x, r0y, r0z, r0w,
		r1x, r1y, r1z, r1w,
		r2x, r2y, r2z, r2w,
	}, "VEC4", 4, false)

	// Arm_L scale (STEP): (2,2,2) -> (1.5, 2.5, 2.0) -> (1.0, 3.0, 2.0)
	armScaleAcc := addFloatAcc([]float32{
		2.0, 2.0, 2.0,
		1.5, 2.5, 2.0,
		1.0, 3.0, 2.0,
	}, "VEC3", 3, false)

	// Face morph weights (2 targets per keyframe): (0.0, 0.2) -> (0.5, 0.8) -> (0.4, 0.9)
	faceWeightsAcc := addFloatAcc([]float32{
		0.0, 0.2,
		0.5, 0.8,
		0.4, 0.9,
	}, "SCALAR", 1, false)

	// Idle clip: 2 keyframes at 0.0, 1.0 on Root translation (10, 0, 0) -> (10, 1, 0)
	tIdle := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
	idleTransAcc := addFloatAcc([]float32{
		10, 0, 0,
		10, 1, 0,
	}, "VEC3", 3, false)

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{
				"name":        "Root",
				"translation": []float32{10, 0, 0},
				"children":    []int{1, 2},
			},
			{
				"name":        "Arm_L",
				"translation": []float32{1, 2, 0},
				"rotation":    []float32{rx, ry, rz, rw},
				"scale":       []float32{2, 2, 2},
			},
			{
				"name": "Face",
				"mesh": 0,
			},
		},
		"meshes": []map[string]any{
			{
				"name":    "HeadMesh",
				"weights": []float32{0, 0},
				"primitives": []map[string]any{
					{
						"attributes": map[string]int{"POSITION": posAcc},
						"targets": []map[string]int{
							{"POSITION": morphDeltaAcc},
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
					{"input": tWalk, "output": rootTransAcc, "interpolation": rootInterp},
					{"input": tWalk, "output": armRotAcc, "interpolation": "LINEAR"},
					{"input": tWalk, "output": armScaleAcc, "interpolation": "STEP"},
					{"input": tWalk, "output": faceWeightsAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
					{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
					{"sampler": 2, "target": map[string]any{"node": 1, "path": "scale"}},
					{"sampler": 3, "target": map[string]any{"node": 2, "path": "weights"}},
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

func TestAnimScaleUnitAndAroundRest(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(inPath, asclBuildTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Pure unit scaling (cm -> m: 0.01) on walk clip only.
	outUnit := filepath.Join(dir, "unit.glb")
	opts := DefaultAnimScaleOptions()
	opts.Clip = "walk"
	opts.PosScale = 0.01
	rep, err := ScaleAnimGLB(inPath, outUnit, opts)
	if err != nil {
		t.Fatalf("ScaleAnimGLB unit: %v", err)
	}
	if rep.ClipsProcessed != 1 || len(rep.ClipReports) != 1 {
		t.Fatalf("expected 1 clip processed, got %+v", rep)
	}
	cr := rep.ClipReports[0]
	if cr.TranslationModified != 1 || cr.RotationModified != 0 || cr.ScaleModified != 0 || cr.WeightsModified != 0 {
		t.Fatalf("unexpected channel counts: %+v", cr)
	}
	if math.Abs(cr.MaxTranslationBefore-14.0) > 1e-4 || math.Abs(cr.MaxTranslationAfter-0.14) > 1e-4 {
		t.Fatalf("unexpected max translation: before=%v after=%v", cr.MaxTranslationBefore, cr.MaxTranslationAfter)
	}

	raw, err := os.ReadFile(outUnit)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Nodes) != 3 || len(doc.Animations) != 2 {
		t.Fatalf("unexpected asset counts: meshes=%d nodes=%d anims=%d", len(doc.Meshes), len(doc.Nodes), len(doc.Animations))
	}
	// Walk Root translation should be 0.10, 0.12, 0.14.
	walkCh := doc.Animations[0].Channels[0]
	if math.Abs(float64(walkCh.Values[0])-0.10) > 1e-5 || math.Abs(float64(walkCh.Values[6])-0.14) > 1e-5 {
		t.Fatalf("unexpected scaled walk translation: %v", walkCh.Values)
	}
	// Idle clip must be preserved untouched: (10, 0, 0) -> (10, 1, 0).
	idleCh := doc.Animations[1].Channels[0]
	if math.Abs(float64(idleCh.Values[0])-10.0) > 1e-5 || math.Abs(float64(idleCh.Values[4])-1.0) > 1e-5 {
		t.Fatalf("untouched idle clip was altered: %v", idleCh.Values)
	}

	// 2. Around-rest translation scaling (posScale=2.0, aroundRest=true):
	// rest=(10,0,0), keys=(10,12,14) -> (10,14,18).
	outRest := filepath.Join(dir, "around_rest.glb")
	opts = DefaultAnimScaleOptions()
	opts.Clip = "walk"
	opts.PosScale = 2.0
	opts.AroundRest = true
	repRest, err := ScaleAnimGLB(inPath, outRest, opts)
	if err != nil {
		t.Fatalf("ScaleAnimGLB around-rest: %v", err)
	}
	if math.Abs(repRest.ClipReports[0].MaxTranslationAfter-18.0) > 1e-4 {
		t.Fatalf("expected max translation 18, got %v", repRest.ClipReports[0].MaxTranslationAfter)
	}
	rawRest, _ := os.ReadFile(outRest)
	docRest, _ := gltf.Load(rawRest, nil)
	restVals := docRest.Animations[0].Channels[0].Values
	if math.Abs(float64(restVals[0])-10.0) > 1e-4 || math.Abs(float64(restVals[3])-14.0) > 1e-4 || math.Abs(float64(restVals[6])-18.0) > 1e-4 {
		t.Fatalf("unexpected around-rest translation values: %v", restVals)
	}
}

func TestAnimScaleRotationGeodesic(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(inPath, asclBuildTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	// Rest rotation of Arm_L is Y+30deg; keys are Y+30deg (0deg delta), Y+60deg (30deg delta), Y+90deg (60deg delta).
	cases := []struct {
		name         string
		rotScale     float64
		wantMaxAfter float64
		wantKey2DegY float64
	}{
		{name: "freeze", rotScale: 0.0, wantMaxAfter: 0.0, wantKey2DegY: 30.0},
		{name: "dampen", rotScale: 0.5, wantMaxAfter: 30.0, wantKey2DegY: 60.0},
		{name: "exaggerate", rotScale: 1.5, wantMaxAfter: 90.0, wantKey2DegY: 120.0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			outPath := filepath.Join(dir, tc.name+".glb")
			opts := DefaultAnimScaleOptions()
			opts.Clip = "walk"
			opts.RotScale = tc.rotScale
			rep, err := ScaleAnimGLB(inPath, outPath, opts)
			if err != nil {
				t.Fatalf("ScaleAnimGLB %s: %v", tc.name, err)
			}
			cr := rep.ClipReports[0]
			if cr.RotationModified != 1 {
				t.Fatalf("expected RotationModified=1, got %d", cr.RotationModified)
			}
			if math.Abs(cr.MaxRotationDegBefore-60.0) > 1e-3 {
				t.Fatalf("expected MaxRotationDegBefore=60, got %v", cr.MaxRotationDegBefore)
			}
			if math.Abs(cr.MaxRotationDegAfter-tc.wantMaxAfter) > 1e-3 {
				t.Fatalf("expected MaxRotationDegAfter=%v, got %v", tc.wantMaxAfter, cr.MaxRotationDegAfter)
			}

			raw, _ := os.ReadFile(outPath)
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatal(err)
			}
			rotCh := doc.Animations[0].Channels[1]
			q2 := asclQuatNorm(asclQuat{
				X: float64(rotCh.Values[8]),
				Y: float64(rotCh.Values[9]),
				Z: float64(rotCh.Values[10]),
				W: float64(rotCh.Values[11]),
			})
			wx, wy, wz, ww := asclRotAxisAngle(0, 1, 0, tc.wantKey2DegY)
			qWant := asclQuat{X: float64(wx), Y: float64(wy), Z: float64(wz), W: float64(ww)}
			if diffDeg := asclQuatAngleDeg(q2, qWant); diffDeg > 1e-2 {
				t.Fatalf("key 2 rotation differs from Y+%g deg by %g deg", tc.wantKey2DegY, diffDeg)
			}
		})
	}
}

func TestAnimScaleScaleAmpAndWeights(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	if err := os.WriteFile(inPath, asclBuildTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	// Arm_L rest scale=(2,2,2), key 2 scale=(1.0, 3.0, 2.0).
	// With scaleAmp=3.0: x = 2 + (1-2)*3 = -1 -> clamped positive (asclMinScale), y = 2 + (3-2)*3 = 5, z = 2.
	// Face weights key 2: (0.4, 0.9) * 1.5 = (0.6, 1.35) -> clamped to (0.6, 1.0) with ClampWeights=true.
	outPath := filepath.Join(dir, "styled.glb")
	opts := DefaultAnimScaleOptions()
	opts.Clip = "walk"
	opts.ScaleAmp = 3.0
	opts.WeightScale = 1.5
	opts.ClampWeights = true

	rep, err := ScaleAnimGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("ScaleAnimGLB: %v", err)
	}
	cr := rep.ClipReports[0]
	if cr.ScaleModified != 1 || cr.WeightsModified != 1 || cr.ChannelsModified != 2 {
		t.Fatalf("unexpected modified counts: %+v", cr)
	}

	raw, _ := os.ReadFile(outPath)
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	scaleCh := doc.Animations[0].Channels[2]
	if scaleCh.Interpolation != gltf.InterpolationStep {
		t.Fatalf("expected STEP interpolation preserved, got %v", scaleCh.Interpolation)
	}
	// Key 2 scale at offset 6..8.
	if scaleCh.Values[6] <= 0 || math.Abs(float64(scaleCh.Values[6])-asclMinScale) > 1e-7 {
		t.Fatalf("expected clamped positive scale X=%g, got %g", asclMinScale, scaleCh.Values[6])
	}
	if math.Abs(float64(scaleCh.Values[7])-5.0) > 1e-4 || math.Abs(float64(scaleCh.Values[8])-2.0) > 1e-4 {
		t.Fatalf("unexpected key 2 scale: %v", scaleCh.Values[6:9])
	}

	weightCh := doc.Animations[0].Channels[3]
	// Key 2 weights at offset 4..5.
	if math.Abs(float64(weightCh.Values[4])-0.6) > 1e-4 || math.Abs(float64(weightCh.Values[5])-1.0) > 1e-4 {
		t.Fatalf("unexpected key 2 clamped weights: %v", weightCh.Values[4:6])
	}
}

func TestAnimScaleNodeFilterCubicAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cubic.glb")
	if err := os.WriteFile(inPath, asclBuildTestGLB(t, true), 0o644); err != nil {
		t.Fatal(err)
	}

	// Filter to "root" (case-insensitive) across all clips, scaling translation by 0.5 and rotation by 0.5.
	// Only Root translation should change; Arm_L rotation must remain untouched.
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")
	opts := DefaultAnimScaleOptions()
	opts.Node = "root"
	opts.PosScale = 0.5
	opts.RotScale = 0.5

	rep1, err := ScaleAnimGLB(inPath, out1, opts)
	if err != nil {
		t.Fatalf("ScaleAnimGLB out1: %v", err)
	}
	if _, err := ScaleAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("ScaleAnimGLB out2: %v", err)
	}
	if rep1.ClipsProcessed != 2 {
		t.Fatalf("expected 2 clips processed, got %d", rep1.ClipsProcessed)
	}
	if rep1.ClipReports[0].TranslationModified != 1 || rep1.ClipReports[0].RotationModified != 0 {
		t.Fatalf("node filter failed on walk: %+v", rep1.ClipReports[0])
	}

	b1, _ := os.ReadFile(out1)
	b2, _ := os.ReadFile(out2)
	if !bytes.Equal(b1, b2) {
		t.Fatal("output GLB is not deterministic")
	}

	doc, err := gltf.Load(b1, nil)
	if err != nil {
		t.Fatal(err)
	}
	rootCh := doc.Animations[0].Channels[0]
	if rootCh.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("expected CUBICSPLINE preserved, got %v", rootCh.Interpolation)
	}
	// Key 0: in=(0,0,0), val=(5,0,0), out=(0.5,0,0)
	if math.Abs(float64(rootCh.Values[3])-5.0) > 1e-4 || math.Abs(float64(rootCh.Values[6])-0.5) > 1e-4 {
		t.Fatalf("unexpected cubic scaled values/tangents: %v", rootCh.Values[:9])
	}
}

func TestAnimScaleErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, asclBuildTestGLB(t, false), 0o644); err != nil {
		t.Fatal(err)
	}

	opts := DefaultAnimScaleOptions()
	opts.PosScale = -1
	if _, err := ScaleAnimGLB(inPath, outPath, opts); err == nil {
		t.Fatal("expected error for negative pos-scale")
	}

	opts = DefaultAnimScaleOptions()
	opts.RotScale = math.NaN()
	if _, err := ScaleAnimGLB(inPath, outPath, opts); err == nil {
		t.Fatal("expected error for NaN rot-scale")
	}

	opts = DefaultAnimScaleOptions()
	opts.Clip = "nonexistent"
	if _, err := ScaleAnimGLB(inPath, outPath, opts); err == nil {
		t.Fatal("expected error for missing clip")
	}

	opts = DefaultAnimScaleOptions()
	opts.Node = "does_not_exist"
	if _, err := ScaleAnimGLB(inPath, outPath, opts); err == nil {
		t.Fatal("expected error for unmatched node filter")
	}
}
