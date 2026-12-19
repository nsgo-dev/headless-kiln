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

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

func amrxBuildTestGLB(t *testing.T, multiClip bool) []byte {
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

	normQ := func(x, y, z, w float64) (float32, float32, float32, float32) {
		n := math.Sqrt(x*x + y*y + z*z + w*w)
		return float32(x / n), float32(y / n), float32(z / n), float32(w / n)
	}

	posAcc := addFloatAcc([]float32{0, 0, 0, 1, 0, 0, 0, 1, 0}, "VEC3", 3, false)
	tAcc := addFloatAcc([]float32{0, 0.5}, "SCALAR", 1, true)

	// Node 0: Hips (center)
	hipsTrans := addFloatAcc([]float32{0.5, 1.0, -0.25, 1.5, 1.2, 0.25}, "VEC3", 3, false)
	hqx0, hqy0, hqz0, hqw0 := normQ(0.05, 0.15, -0.25, 0.955)
	hqx1, hqy1, hqz1, hqw1 := normQ(-0.1, 0.2, 0.3, 0.927)
	hipsRot := addFloatAcc([]float32{hqx0, hqy0, hqz0, hqw0, hqx1, hqy1, hqz1, hqw1}, "VEC4", 4, false)

	// Node 1: Arm.L -> paired with Node 2: Arm.R
	armLTrans := addFloatAcc([]float32{1, 2, 3, 2, 3, 4}, "VEC3", 3, false)
	aqx, aqy, aqz, aqw := normQ(0.1, 0.2, 0.3, 0.927)
	armLRot := addFloatAcc([]float32{aqx, aqy, aqz, aqw, aqx, aqy, aqz, aqw}, "VEC4", 4, false)
	armLScale := addFloatAcc([]float32{1.2, 0.8, 1.5, 1.2, 0.8, 1.5}, "VEC3", 3, false)

	// Node 3: LeftLeg -> paired with Node 4: RightLeg (CUBICSPLINE rotation)
	lqx, lqy, lqz, lqw := normQ(0.2, -0.1, 0.4, 0.888)
	legCubicRot := addFloatAcc([]float32{
		// key 0: inTangent, value, outTangent
		0.01, 0.02, 0.03, 0.04,
		lqx, lqy, lqz, lqw,
		0.05, -0.06, 0.07, 0.08,
		// key 1: inTangent, value, outTangent
		-0.02, 0.03, -0.04, 0.01,
		lqx, lqy, lqz, lqw,
		0.03, 0.04, -0.05, 0.02,
	}, "VEC4", 4, false)

	// Node 5: mixamorig:LeftHand -> paired with Node 6: mixamorig:RightHand
	handTrans := addFloatAcc([]float32{-0.4, 0.8, 0.2, -0.6, 0.9, 0.3}, "VEC3", 3, false)

	animations := []map[string]any{
		{
			"name": "sword_swing",
			"samplers": []map[string]any{
				{"input": tAcc, "output": hipsTrans, "interpolation": "LINEAR"},
				{"input": tAcc, "output": hipsRot, "interpolation": "LINEAR"},
				{"input": tAcc, "output": armLTrans, "interpolation": "LINEAR"},
				{"input": tAcc, "output": armLRot, "interpolation": "LINEAR"},
				{"input": tAcc, "output": armLScale, "interpolation": "LINEAR"},
				{"input": tAcc, "output": legCubicRot, "interpolation": "CUBICSPLINE"},
				{"input": tAcc, "output": handTrans, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 0, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 1, "path": "translation"}},
				{"sampler": 3, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 4, "target": map[string]any{"node": 1, "path": "scale"}},
				{"sampler": 5, "target": map[string]any{"node": 3, "path": "rotation"}},
				{"sampler": 6, "target": map[string]any{"node": 5, "path": "translation"}},
			},
		},
	}

	if multiClip {
		animations = append(animations, map[string]any{
			"name": "strafe_left",
			"samplers": []map[string]any{
				{"input": tAcc, "output": hipsTrans, "interpolation": "LINEAR"},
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
			{"nodes": []int{0}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "mesh": 0, "children": []int{1, 2, 3, 4, 5, 6}},
			{"name": "Arm.L"},
			{"name": "Arm.R"},
			{"name": "LeftLeg"},
			{"name": "RightLeg"},
			{"name": "mixamorig:LeftHand"},
			{"name": "mixamorig:RightHand"},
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

func amrxFindChannel(a gltf.Animation, node int, path string) *gltf.AnimationChannel {
	for i := range a.Channels {
		if a.Channels[i].TargetNode == node && string(a.Channels[i].Path) == path {
			return &a.Channels[i]
		}
	}
	return nil
}

func amrxAssertNearSlice(t *testing.T, label string, got, want []float32, tol float64) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("%s: len=%d want %d", label, len(got), len(want))
	}
	for i := range got {
		if math.Abs(float64(got[i]-want[i])) > tol {
			t.Fatalf("%s[%d]: got %v want %v (tol %g)", label, i, got[i], want[i], tol)
		}
	}
}

func TestAnimMirrorXHumanoidAndInvolution(t *testing.T) {
	inGLB := amrxBuildTestGLB(t, false)
	opts := DefaultAnimMirrorXOptions()

	mirroredGLB, rep, err := MirrorAnimXGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("MirrorAnimXGLBBytes: %v", err)
	}
	if rep.ProcessedClips != 1 {
		t.Fatalf("ProcessedClips=%d want 1", rep.ProcessedClips)
	}
	if rep.PairedLRNodes != 6 {
		t.Fatalf("PairedLRNodes=%d want 6", rep.PairedLRNodes)
	}
	if rep.SwappedChannels != 5 {
		t.Fatalf("SwappedChannels=%d want 5", rep.SwappedChannels)
	}
	if rep.MirroredChannels != 6 {
		t.Fatalf("MirroredChannels=%d want 6", rep.MirroredChannels)
	}
	if rep.Append {
		t.Fatalf("Append=%v want false", rep.Append)
	}

	doc, err := gltf.Load(mirroredGLB, nil)
	if err != nil {
		t.Fatalf("load mirrored glb: %v", err)
	}
	if len(doc.Animations) != 1 {
		t.Fatalf("animations=%d want 1", len(doc.Animations))
	}
	anim := doc.Animations[0]

	// Arm.L (1) channels should now target Arm.R (2).
	if amrxFindChannel(anim, 1, "translation") != nil {
		t.Fatalf("Arm.L translation should have been swapped to Arm.R")
	}
	armRTrans := amrxFindChannel(anim, 2, "translation")
	if armRTrans == nil {
		t.Fatalf("expected Arm.R translation channel")
	}
	amrxAssertNearSlice(t, "Arm.R translation", armRTrans.Values, []float32{-1, 2, 3, -2, 3, 4}, 1e-5)

	armRRot := amrxFindChannel(anim, 2, "rotation")
	if armRRot == nil {
		t.Fatalf("expected Arm.R rotation channel")
	}
	n := math.Sqrt(0.1*0.1 + 0.2*0.2 + 0.3*0.3 + 0.927*0.927)
	wantQ := []float32{
		float32(0.1 / n), float32(-0.2 / n), float32(-0.3 / n), float32(0.927 / n),
		float32(0.1 / n), float32(-0.2 / n), float32(-0.3 / n), float32(0.927 / n),
	}
	amrxAssertNearSlice(t, "Arm.R rotation", armRRot.Values, wantQ, 1e-5)

	// Scale is swapped to Arm.R but values unchanged.
	armRScale := amrxFindChannel(anim, 2, "scale")
	if armRScale == nil {
		t.Fatalf("expected Arm.R scale channel")
	}
	amrxAssertNearSlice(t, "Arm.R scale", armRScale.Values, []float32{1.2, 0.8, 1.5, 1.2, 0.8, 1.5}, 1e-5)

	// Center bone Hips (0) stays on Hips with mirrored X translation and (qx, -qy, -qz, qw) rotation.
	hipsTrans := amrxFindChannel(anim, 0, "translation")
	if hipsTrans == nil {
		t.Fatalf("expected Hips translation channel")
	}
	amrxAssertNearSlice(t, "Hips translation", hipsTrans.Values, []float32{-0.5, 1.0, -0.25, -1.5, 1.2, 0.25}, 1e-5)

	hipsRot := amrxFindChannel(anim, 0, "rotation")
	if hipsRot == nil {
		t.Fatalf("expected Hips rotation channel")
	}
	origDoc, err := gltf.Load(inGLB, nil)
	if err != nil {
		t.Fatal(err)
	}
	origHipsRot := amrxFindChannel(origDoc.Animations[0], 0, "rotation")
	wantHipsRot := []float32{
		origHipsRot.Values[0], -origHipsRot.Values[1], -origHipsRot.Values[2], origHipsRot.Values[3],
		origHipsRot.Values[4], -origHipsRot.Values[5], -origHipsRot.Values[6], origHipsRot.Values[7],
	}
	amrxAssertNearSlice(t, "Hips rotation", hipsRot.Values, wantHipsRot, 1e-5)

	// LeftLeg (3) -> RightLeg (4) CUBICSPLINE preserved with reflected tangents and values.
	rightLegRot := amrxFindChannel(anim, 4, "rotation")
	if rightLegRot == nil {
		t.Fatalf("expected RightLeg rotation channel")
	}
	if rightLegRot.Interpolation != gltf.InterpolationCubicSpline {
		t.Fatalf("RightLeg interpolation=%v want CUBICSPLINE", rightLegRot.Interpolation)
	}
	// Check key 0 inTangent: (0.01, -0.02, -0.03, 0.04)
	amrxAssertNearSlice(t, "RightLeg cubic inTangent0", rightLegRot.Values[0:4], []float32{0.01, -0.02, -0.03, 0.04}, 1e-5)

	// mixamorig:LeftHand (5) -> mixamorig:RightHand (6)
	rightHandTrans := amrxFindChannel(anim, 6, "translation")
	if rightHandTrans == nil {
		t.Fatalf("expected mixamorig:RightHand translation channel")
	}
	amrxAssertNearSlice(t, "RightHand translation", rightHandTrans.Values, []float32{0.4, 0.8, 0.2, 0.6, 0.9, 0.3}, 1e-5)

	// Involution: mirroring twice restores original targets and keyframes within 1e-5.
	twiceGLB, _, err := MirrorAnimXGLBBytes(mirroredGLB, opts)
	if err != nil {
		t.Fatalf("second MirrorAnimXGLBBytes: %v", err)
	}
	twiceDoc, err := gltf.Load(twiceGLB, nil)
	if err != nil {
		t.Fatalf("load twice-mirrored glb: %v", err)
	}
	origAnim := origDoc.Animations[0]
	twiceAnim := twiceDoc.Animations[0]
	if len(twiceAnim.Channels) != len(origAnim.Channels) {
		t.Fatalf("twice channels=%d want %d", len(twiceAnim.Channels), len(origAnim.Channels))
	}
	for i := range origAnim.Channels {
		oc := origAnim.Channels[i]
		tc := twiceAnim.Channels[i]
		if tc.TargetNode != oc.TargetNode || tc.Path != oc.Path || tc.Interpolation != oc.Interpolation {
			t.Fatalf("channel %d mismatch: got (node=%d path=%s interp=%v) want (node=%d path=%s interp=%v)",
				i, tc.TargetNode, tc.Path, tc.Interpolation, oc.TargetNode, oc.Path, oc.Interpolation)
		}
		amrxAssertNearSlice(t, "involution values", tc.Values, oc.Values, 1e-5)
	}
}

func TestAnimMirrorXAppendAndSwapLRFalse(t *testing.T) {
	inGLB := amrxBuildTestGLB(t, true)

	// Append=true doubles clip count (2 -> 4).
	appendOpts := DefaultAnimMirrorXOptions()
	appendOpts.Append = true
	appendOpts.Suffix = "_R"
	outAppend, rep, err := MirrorAnimXGLBBytes(inGLB, appendOpts)
	if err != nil {
		t.Fatalf("append mirror: %v", err)
	}
	if !rep.Append || rep.ProcessedClips != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	doc, err := gltf.Load(outAppend, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 4 {
		t.Fatalf("animations=%d want 4", len(doc.Animations))
	}
	wantNames := []string{"sword_swing", "strafe_left", "sword_swing_R", "strafe_left_R"}
	for i, want := range wantNames {
		if doc.Animations[i].Name != want {
			t.Fatalf("anim[%d].Name=%q want %q", i, doc.Animations[i].Name, want)
		}
	}

	// SwapLR=false reflects without swapping targets.
	noSwapOpts := AnimMirrorXOptions{
		Clip:   "0",
		SwapLR: false,
		Rename: "flipped_inplace",
	}
	outNoSwap, rep2, err := MirrorAnimXGLBBytes(inGLB, noSwapOpts)
	if err != nil {
		t.Fatalf("no-swap mirror: %v", err)
	}
	if rep2.SwappedChannels != 0 || rep2.PairedLRNodes != 0 || rep2.ProcessedClips != 1 {
		t.Fatalf("unexpected no-swap report: %+v", rep2)
	}
	doc2, err := gltf.Load(outNoSwap, nil)
	if err != nil {
		t.Fatal(err)
	}
	if doc2.Animations[0].Name != "flipped_inplace" {
		t.Fatalf("clip name=%q want flipped_inplace", doc2.Animations[0].Name)
	}
	// Arm.L (1) keeps targeting Arm.L (1) with negated X.
	armLTrans := amrxFindChannel(doc2.Animations[0], 1, "translation")
	if armLTrans == nil {
		t.Fatalf("expected Arm.L translation to remain on Arm.L when SwapLR=false")
	}
	amrxAssertNearSlice(t, "Arm.L no-swap translation", armLTrans.Values, []float32{-1, 2, 3, -2, 3, 4}, 1e-5)
}

func TestAnimMirrorXDeterminismAndFileRoundTrip(t *testing.T) {
	inGLB := amrxBuildTestGLB(t, false)
	opts := DefaultAnimMirrorXOptions()

	out1, _, err := MirrorAnimXGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatal(err)
	}
	out2, _, err := MirrorAnimXGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("MirrorAnimXGLBBytes is not deterministic")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := MirrorAnimXGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("MirrorAnimXGLB: %v", err)
	}
	if rep.ProcessedClips != 1 {
		t.Fatalf("ProcessedClips=%d want 1", rep.ProcessedClips)
	}
	diskBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(diskBytes, out1) {
		t.Fatalf("file output differs from bytes output")
	}
}

func TestAnimMirrorXErrors(t *testing.T) {
	inGLB := amrxBuildTestGLB(t, true)

	// Unknown clip name.
	opts := DefaultAnimMirrorXOptions()
	opts.Clip = "nonexistent"
	if _, _, err := MirrorAnimXGLBBytes(inGLB, opts); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected unknown clip error, got %v", err)
	}

	// Out-of-range clip index.
	opts.Clip = "99"
	if _, _, err := MirrorAnimXGLBBytes(inGLB, opts); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("expected out-of-range index error, got %v", err)
	}

	// Rename with multiple clips.
	multiRename := DefaultAnimMirrorXOptions()
	multiRename.Rename = "single_name"
	if _, _, err := MirrorAnimXGLBBytes(inGLB, multiRename); err == nil || !strings.Contains(err.Error(), "rename") {
		t.Fatalf("expected rename multi-clip error, got %v", err)
	}

	// Empty paths.
	if _, err := MirrorAnimXGLB("", "/tmp/out.glb", DefaultAnimMirrorXOptions()); err == nil {
		t.Fatalf("expected error for empty inPath")
	}
	if _, err := MirrorAnimXGLB("/tmp/in.glb", "", DefaultAnimMirrorXOptions()); err == nil {
		t.Fatalf("expected error for empty outPath")
	}
}
