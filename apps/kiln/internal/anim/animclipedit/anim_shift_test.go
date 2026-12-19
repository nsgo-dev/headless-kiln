package animclipedit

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

func ashfBuildTestGLB(t *testing.T, extraClip bool) []byte {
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
			lo := make([]float32, comps)
			hi := make([]float32, comps)
			n := len(vals) / comps
			for i := range n {
				for c := range comps {
					v := vals[i*comps+c]
					if i == 0 {
						lo[c], hi[c] = v, v
					} else {
						lo[c] = min(lo[c], v)
						hi[c] = max(hi[c], v)
					}
				}
			}
			acc["min"] = lo
			acc["max"] = hi
		}
		idx := len(accessors)
		accessors = append(accessors, acc)
		return idx
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, true)
	ibm := make([]float32, 2*16)
	for j := range 2 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	times := []float32{0.0, 0.5, 1.0}
	hipsTrans := []float32{
		0.0, 0.0, 0.0,
		1.0, 0.5, 2.0,
		2.0, 1.0, 4.0,
	}
	// Non-identity X rotations (30, 45, 60 deg) so pre vs post Y rotation differs.
	hipsRot := make([]float32, 0, len(times)*4)
	for _, deg := range []float64{30, 45, 60} {
		rad := deg * math.Pi / 180.0
		hipsRot = append(hipsRot, float32(math.Sin(rad/2)), 0, 0, float32(math.Cos(rad/2)))
	}
	hipsScale := []float32{
		1.0, 1.0, 1.0,
		1.5, 2.0, 0.5,
		2.0, 1.0, 1.5,
	}

	spineTrans := []float32{
		0.0, 1.0, 0.0,
		0.0, 1.2, 0.0,
		0.0, 1.0, 0.0,
	}
	spineRot := []float32{
		0, 0, 0, 1,
		0, 0, 0, 1,
		0, 0, 0, 1,
	}

	tAcc := addFloatAcc(times, "SCALAR", 1, true)
	hipsTransAcc := addFloatAcc(hipsTrans, "VEC3", 3, true)
	hipsRotAcc := addFloatAcc(hipsRot, "VEC4", 4, true)
	hipsScaleAcc := addFloatAcc(hipsScale, "VEC3", 3, true)
	spineTransAcc := addFloatAcc(spineTrans, "VEC3", 3, true)
	spineRotAcc := addFloatAcc(spineRot, "VEC4", 4, true)

	animations := []map[string]any{
		{
			"name": "walk",
			"samplers": []map[string]any{
				{"input": tAcc, "output": hipsTransAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": hipsRotAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": hipsScaleAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": spineTransAcc, "interpolation": "LINEAR"},
				{"input": tAcc, "output": spineRotAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 0, "path": "scale"}},
				{"sampler": 3, "target": map[string]any{"node": 1, "path": "translation"}},
				{"sampler": 4, "target": map[string]any{"node": 1, "path": "rotation"}},
			},
		},
	}

	if extraClip {
		idleTAcc := addFloatAcc([]float32{0.0, 1.0}, "SCALAR", 1, true)
		idleTransAcc := addFloatAcc([]float32{0, 5, 0, 0, 5.5, 0}, "VEC3", 3, true)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": idleTAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
			},
		})
	}

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, 2}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "children": []int{1}},
			{"name": "Spine"},
			{"name": "BodyMesh", "mesh": 0, "skin": 0},
		},
		"skins": []map[string]any{
			{
				"name":                "Armature",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1},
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
		"animations":  animations,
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

func ashfWriteTestFile(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func ashfReadGLBJSON(t *testing.T, raw []byte) map[string]any {
	t.Helper()
	jLen := int(binary.LittleEndian.Uint32(raw[12:16]))
	var out map[string]any
	if err := json.Unmarshal(raw[20:20+jLen], &out); err != nil {
		t.Fatalf("unmarshal GLB JSON: %v", err)
	}
	return out
}

func TestAnimShiftTranslationAndMinMax(t *testing.T) {
	dir := t.TempDir()
	inPath := ashfWriteTestFile(t, dir, "walk.glb", ashfBuildTestGLB(t, true))
	outPath := filepath.Join(dir, "walk_shifted.glb")

	rep, err := ShiftAnimGLB(inPath, outPath, AnimShiftOptions{
		Clip:      "walk",
		Translate: [3]float64{1.0, 2.0, -0.5},
	})
	if err != nil {
		t.Fatalf("ShiftAnimGLB: %v", err)
	}
	if rep.ClipsProcessed != 1 || rep.ChannelsModified != 2 || rep.KeyframesModified != 6 {
		t.Fatalf("unexpected report counts: %+v", rep)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(doc.Animations) != 2 || doc.Animations[1].Name != "idle" {
		t.Fatalf("idle clip not preserved: %d", len(doc.Animations))
	}
	// Verify idle clip translation was NOT modified.
	if math.Abs(float64(doc.Animations[1].Channels[0].Values[1])-5.0) > 1e-5 {
		t.Fatalf("idle clip modified: got y=%v, want 5.0", doc.Animations[1].Channels[0].Values[1])
	}

	// Verify Hips translation keyframes shifted by (+1, +2, -0.5).
	wantHips := []float32{
		1.0, 2.0, -0.5,
		2.0, 2.5, 1.5,
		3.0, 3.0, 3.5,
	}
	gotHips := doc.Animations[0].Channels[0].Values
	for i, w := range wantHips {
		if math.Abs(float64(gotHips[i]-w)) > 1e-5 {
			t.Fatalf("hips trans[%d] = %v, want %v", i, gotHips[i], w)
		}
	}

	// Verify GLB accessor min/max bounds for Hips translation channel were updated.
	jDoc := ashfReadGLBJSON(t, raw)
	anims := jDoc["animations"].([]any)
	walkObj := anims[0].(map[string]any)
	samplers := walkObj["samplers"].([]any)
	hipsSampler := samplers[0].(map[string]any)
	outAccIdx := int(hipsSampler["output"].(float64))
	accs := jDoc["accessors"].([]any)
	outAcc := accs[outAccIdx].(map[string]any)

	minArr, okMin := outAcc["min"].([]any)
	maxArr, okMax := outAcc["max"].([]any)
	if !okMin || !okMax || len(minArr) != 3 || len(maxArr) != 3 {
		t.Fatalf("expected 3-component min/max on output accessor, got min=%v max=%v", outAcc["min"], outAcc["max"])
	}
	wantMin := [3]float64{1.0, 2.0, -0.5}
	wantMax := [3]float64{3.0, 3.0, 3.5}
	for c := range 3 {
		if math.Abs(minArr[c].(float64)-wantMin[c]) > 1e-5 {
			t.Fatalf("accessor min[%d] = %v, want %v", c, minArr[c], wantMin[c])
		}
		if math.Abs(maxArr[c].(float64)-wantMax[c]) > 1e-5 {
			t.Fatalf("accessor max[%d] = %v, want %v", c, maxArr[c], wantMax[c])
		}
	}
}

func TestAnimShiftRotationPreAndPost(t *testing.T) {
	dir := t.TempDir()
	inPath := ashfWriteTestFile(t, dir, "walk.glb", ashfBuildTestGLB(t, false))
	outPre := filepath.Join(dir, "pre.glb")
	outPost := filepath.Join(dir, "post.glb")

	repPre, err := ShiftAnimGLB(inPath, outPre, AnimShiftOptions{
		Mask:        "Hips",
		RotateDeg:   [3]float64{0, 90, 0},
		RotateOrder: "pre",
	})
	if err != nil {
		t.Fatalf("ShiftAnimGLB pre: %v", err)
	}
	if repPre.RotateOrder != "pre" || repPre.ChannelsModified != 1 || repPre.KeyframesModified != 3 {
		t.Fatalf("unexpected pre report: %+v", repPre)
	}

	repPost, err := ShiftAnimGLB(inPath, outPost, AnimShiftOptions{
		Mask:        "Hips",
		RotateDeg:   [3]float64{0, 90, 0},
		RotateOrder: "post",
	})
	if err != nil {
		t.Fatalf("ShiftAnimGLB post: %v", err)
	}
	if repPost.RotateOrder != "post" || repPost.ChannelsModified != 1 {
		t.Fatalf("unexpected post report: %+v", repPost)
	}

	loadHipsRot := func(path string) []float32 {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		d, err := gltf.Load(b, nil)
		if err != nil {
			t.Fatal(err)
		}
		return d.Animations[0].Channels[1].Values
	}

	preVals := loadHipsRot(outPre)
	postVals := loadHipsRot(outPost)

	// Verify unit quaternion invariant and exact pre vs post multiplication for keyframe 0 (30 deg X).
	qBias := ashfEulerXYZToQuat(0, 90, 0)
	rad0 := 30.0 * math.Pi / 180.0
	q0 := ashfQuat{X: math.Sin(rad0 / 2), W: math.Cos(rad0 / 2)}
	wantPre := ashfQuatNormalize(ashfQuatMul(qBias, q0))
	wantPost := ashfQuatNormalize(ashfQuatMul(q0, qBias))

	checkQuat := func(label string, vals []float32, want ashfQuat) {
		t.Helper()
		for i := 0; i+3 < len(vals); i += 4 {
			x, y, z, w := float64(vals[i]), float64(vals[i+1]), float64(vals[i+2]), float64(vals[i+3])
			norm := math.Sqrt(x*x + y*y + z*z + w*w)
			if math.Abs(norm-1.0) > 1e-5 {
				t.Fatalf("%s key %d non-unit quaternion norm=%v", label, i/4, norm)
			}
		}
		dot := math.Abs(float64(vals[0])*want.X + float64(vals[1])*want.Y + float64(vals[2])*want.Z + float64(vals[3])*want.W)
		if math.Abs(dot-1.0) > 1e-5 {
			t.Fatalf("%s key 0 mismatch: got [%v %v %v %v], want [%v %v %v %v]",
				label, vals[0], vals[1], vals[2], vals[3], want.X, want.Y, want.Z, want.W)
		}
	}

	checkQuat("pre", preVals, wantPre)
	checkQuat("post", postVals, wantPost)

	// Confirm pre and post produce distinct rotations (Z sign flips: pre has -z, post has +z).
	if math.Abs(float64(preVals[2]-postVals[2])) < 0.1 {
		t.Fatalf("expected pre and post rotations to differ, got pre=%v post=%v", preVals[:4], postVals[:4])
	}
}

func TestAnimShiftScaleAndScaleTranslation(t *testing.T) {
	dir := t.TempDir()
	inPath := ashfWriteTestFile(t, dir, "walk.glb", ashfBuildTestGLB(t, false))
	outPath := filepath.Join(dir, "scaled.glb")

	rep, err := ShiftAnimGLB(inPath, outPath, AnimShiftOptions{
		Mask:             "Hips",
		Scale:            [3]float64{2.0, 0.5, 3.0},
		ScaleExplicit:    true,
		ScaleTranslation: true,
		Translate:        [3]float64{0.0, 1.0, 0.0},
	})
	if err != nil {
		t.Fatalf("ShiftAnimGLB: %v", err)
	}
	// Hips has translation + scale channels = 2 channels, 3 keys each = 6 keyframes.
	if rep.ChannelsModified != 2 || rep.KeyframesModified != 6 || !rep.ScaleTranslation {
		t.Fatalf("unexpected report: %+v", rep)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}

	// Hips translation key 1 was (1.0, 0.5, 2.0) -> * (2, 0.5, 3) + (0, 1, 0) = (2.0, 1.25, 6.0).
	trans := doc.Animations[0].Channels[0].Values
	wantTrans1 := [3]float32{2.0, 1.25, 6.0}
	for c := range 3 {
		if math.Abs(float64(trans[3+c]-wantTrans1[c])) > 1e-5 {
			t.Fatalf("scaled trans[1][%d] = %v, want %v", c, trans[3+c], wantTrans1[c])
		}
	}

	// Hips scale key 1 was (1.5, 2.0, 0.5) -> * (2, 0.5, 3) = (3.0, 1.0, 1.5).
	scl := doc.Animations[0].Channels[2].Values
	wantScale1 := [3]float32{3.0, 1.0, 1.5}
	for c := range 3 {
		if math.Abs(float64(scl[3+c]-wantScale1[c])) > 1e-5 {
			t.Fatalf("scaled scale[1][%d] = %v, want %v", c, scl[3+c], wantScale1[c])
		}
	}
}

func TestAnimShiftMaskLeavesNonMatchingUntouched(t *testing.T) {
	dir := t.TempDir()
	inPath := ashfWriteTestFile(t, dir, "walk.glb", ashfBuildTestGLB(t, false))
	outPath := filepath.Join(dir, "masked.glb")

	rep, err := ShiftAnimGLB(inPath, outPath, AnimShiftOptions{
		Mask:      "HIPS",
		Translate: [3]float64{5.0, -2.0, 1.0},
		RotateDeg: [3]float64{0, 180, 0},
	})
	if err != nil {
		t.Fatalf("ShiftAnimGLB: %v", err)
	}
	if rep.ChannelsModified != 2 {
		t.Fatalf("channelsModified = %d, want 2 (Hips translation + rotation)", rep.ChannelsModified)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Spine translation (channel 3) and rotation (channel 4) must be completely untouched.
	spineTrans := doc.Animations[0].Channels[3].Values
	if math.Abs(float64(spineTrans[0])) > 1e-6 || math.Abs(float64(spineTrans[1]-1.0)) > 1e-6 || math.Abs(float64(spineTrans[2])) > 1e-6 {
		t.Fatalf("Spine translation unexpectedly modified: %v", spineTrans[:3])
	}
	spineRot := doc.Animations[0].Channels[4].Values
	if math.Abs(float64(spineRot[3]-1.0)) > 1e-6 || math.Abs(float64(spineRot[1])) > 1e-6 {
		t.Fatalf("Spine rotation unexpectedly modified: %v", spineRot[:4])
	}
}

func TestAnimShiftDeterminismAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := ashfWriteTestFile(t, dir, "walk.glb", ashfBuildTestGLB(t, false))
	out1 := filepath.Join(dir, "out1.glb")
	out2 := filepath.Join(dir, "out2.glb")

	opts := AnimShiftOptions{
		Mask:             "Hips,Spine",
		Translate:        [3]float64{0.1, 0.2, -0.3},
		RotateDeg:        [3]float64{10, 20, 30},
		RotateOrder:      "post",
		Scale:            [3]float64{1.2, 1.2, 1.2},
		ScaleExplicit:    true,
		ScaleTranslation: true,
	}
	if _, err := ShiftAnimGLB(inPath, out1, opts); err != nil {
		t.Fatalf("run 1: %v", err)
	}
	if _, err := ShiftAnimGLB(inPath, out2, opts); err != nil {
		t.Fatalf("run 2: %v", err)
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
		t.Fatal("ShiftAnimGLB is not byte-deterministic")
	}

	errCases := []struct {
		name string
		in   string
		out  string
		opts AnimShiftOptions
	}{
		{"empty input", "", out1, AnimShiftOptions{}},
		{"empty output", inPath, "", AnimShiftOptions{}},
		{"negative scale", inPath, out1, AnimShiftOptions{Scale: [3]float64{-1, 1, 1}}},
		{"partial zero scale", inPath, out1, AnimShiftOptions{Scale: [3]float64{0, 1, 1}}},
		{"explicit zero scale", inPath, out1, AnimShiftOptions{Scale: [3]float64{0, 0, 0}, ScaleExplicit: true}},
		{"nan translate", inPath, out1, AnimShiftOptions{Translate: [3]float64{math.NaN(), 0, 0}}},
		{"inf rotate", inPath, out1, AnimShiftOptions{RotateDeg: [3]float64{0, math.Inf(1), 0}}},
		{"invalid rotate order", inPath, out1, AnimShiftOptions{RotateOrder: "invalid"}},
		{"missing clip", inPath, out1, AnimShiftOptions{Clip: "nonexistent"}},
	}
	for _, tc := range errCases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ShiftAnimGLB(tc.in, tc.out, tc.opts); err == nil {
				t.Fatalf("expected error for %s", tc.name)
			}
		})
	}
}
