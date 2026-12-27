package animslice

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// amirrBuildRiggedTestGLB builds a synthetic rigged GLB with Hips (0), LeftArm (1),
// RightArm (2), Leg_L (3), Leg_R (4), a skin, a triangle mesh, and one or more clips.
func amirrBuildRiggedTestGLB(t *testing.T, extraClips bool) []byte {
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

	// 5 identity inverse bind matrices (4x4 float32 each) for the 5 joints.
	ibm := make([]float32, 5*16)
	for j := range 5 {
		ibm[j*16+0] = 1
		ibm[j*16+5] = 1
		ibm[j*16+10] = 1
		ibm[j*16+15] = 1
	}
	ibmAcc := addFloatAcc(ibm, "MAT4", 16, false)

	timesAcc := addFloatAcc([]float32{0, 0.5, 1.0}, "SCALAR", 1, true)

	// Hips (node 0): translates along +X from 0 to +1 with non-zero Y, Z.
	hipsTransAcc := addFloatAcc([]float32{
		0.0, 0.9, 0.1,
		0.5, 0.95, 0.2,
		1.0, 1.0, -0.25,
	}, "VEC3", 3, false)

	// LeftArm (node 1): rotates around Z (0, 45, 90 deg).
	rotZ := func(deg float64) (float32, float32, float32, float32) {
		h := deg * math.Pi / 360.0
		return 0, 0, float32(math.Sin(h)), float32(math.Cos(h))
	}
	var leftArmRot []float32
	for _, deg := range []float64{0, 45, 90} {
		x, y, z, w := rotZ(deg)
		leftArmRot = append(leftArmRot, x, y, z, w)
	}
	leftArmRotAcc := addFloatAcc(leftArmRot, "VEC4", 4, false)

	// RightArm (node 2): general normalized quaternion (non-zero x, y, z, w) + scale.
	normQ := func(x, y, z, w float64) (float32, float32, float32, float32) {
		n := math.Sqrt(x*x + y*y + z*z + w*w)
		return float32(x / n), float32(y / n), float32(z / n), float32(w / n)
	}
	rx0, ry0, rz0, rw0 := normQ(0.1, 0.2, 0.3, 0.9)
	rx1, ry1, rz1, rw1 := normQ(0.2, -0.3, 0.15, 0.92)
	rx2, ry2, rz2, rw2 := normQ(-0.1, 0.25, -0.2, 0.94)
	rightArmRotAcc := addFloatAcc([]float32{
		rx0, ry0, rz0, rw0,
		rx1, ry1, rz1, rw1,
		rx2, ry2, rz2, rw2,
	}, "VEC4", 4, false)
	rightArmScaleAcc := addFloatAcc([]float32{
		1.0, 1.0, 1.0,
		1.1, 0.95, 1.05,
		1.2, 1.0, 0.8,
	}, "VEC3", 3, false)

	// Leg_L (node 3): rotates around X/Y/Z.
	lx0, ly0, lz0, lw0 := normQ(0.3, 0.1, -0.2, 0.93)
	lx1, ly1, lz1, lw1 := normQ(0.4, 0.2, -0.1, 0.89)
	lx2, ly2, lz2, lw2 := normQ(0.2, -0.15, 0.1, 0.96)
	legLRotAcc := addFloatAcc([]float32{
		lx0, ly0, lz0, lw0,
		lx1, ly1, lz1, lw1,
		lx2, ly2, lz2, lw2,
	}, "VEC4", 4, false)

	// Leg_R (node 4): translates.
	legRTransAcc := addFloatAcc([]float32{
		0.15, -0.5, 0.0,
		0.20, -0.45, 0.1,
		0.25, -0.5, 0.2,
	}, "VEC3", 3, false)

	animations := []map[string]any{
		{
			"name": "dodge_left",
			"samplers": []map[string]any{
				{"input": timesAcc, "output": hipsTransAcc, "interpolation": "LINEAR"},
				{"input": timesAcc, "output": leftArmRotAcc, "interpolation": "LINEAR"},
				{"input": timesAcc, "output": rightArmRotAcc, "interpolation": "LINEAR"},
				{"input": timesAcc, "output": rightArmScaleAcc, "interpolation": "LINEAR"},
				{"input": timesAcc, "output": legLRotAcc, "interpolation": "LINEAR"},
				{"input": timesAcc, "output": legRTransAcc, "interpolation": "LINEAR"},
			},
			"channels": []map[string]any{
				{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				{"sampler": 1, "target": map[string]any{"node": 1, "path": "rotation"}},
				{"sampler": 2, "target": map[string]any{"node": 2, "path": "rotation"}},
				{"sampler": 3, "target": map[string]any{"node": 2, "path": "scale"}},
				{"sampler": 4, "target": map[string]any{"node": 3, "path": "rotation"}},
				{"sampler": 5, "target": map[string]any{"node": 4, "path": "translation"}},
			},
		},
	}

	if extraClips {
		idleTimesAcc := addFloatAcc([]float32{0, 2.0}, "SCALAR", 1, true)
		idleTransAcc := addFloatAcc([]float32{0, 0.9, 0, 0, 0.92, 0}, "VEC3", 3, false)
		animations = append(animations, map[string]any{
			"name": "idle",
			"samplers": []map[string]any{
				{"input": idleTimesAcc, "output": idleTransAcc, "interpolation": "LINEAR"},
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
			{"nodes": []int{0, 5}},
		},
		"nodes": []map[string]any{
			{"name": "Hips", "children": []int{1, 2, 3, 4}},
			{"name": "LeftArm"},
			{"name": "RightArm"},
			{"name": "Leg_L"},
			{"name": "Leg_R"},
			{"name": "BodyMesh", "mesh": 0, "skin": 0},
		},
		"skins": []map[string]any{
			{
				"name":                "Armature",
				"inverseBindMatrices": ibmAcc,
				"joints":              []int{0, 1, 2, 3, 4},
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

func amirrFindChannel(a gltf.Animation, node int, path gltf.TargetPath) *gltf.AnimationChannel {
	for i := range a.Channels {
		if a.Channels[i].TargetNode == node && a.Channels[i].Path == path {
			return &a.Channels[i]
		}
	}
	return nil
}

func TestAnimMirrorXSwapAndValues(t *testing.T) {
	glb := amirrBuildRiggedTestGLB(t, false)
	origDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("load orig: %v", err)
	}

	outGLB, rep, err := MirrorGLBAnimation(glb, AnimMirrorOptions{
		Clip: "dodge_left",
		Axis: "x",
	})
	if err != nil {
		t.Fatalf("MirrorGLBAnimation: %v", err)
	}

	if rep.Axis != "x" {
		t.Fatalf("axis = %q, want x", rep.Axis)
	}
	if rep.ClipsMirrored != 1 {
		t.Fatalf("clipsMirrored = %d, want 1", rep.ClipsMirrored)
	}
	if rep.BonePairsSwapped != 2 {
		t.Fatalf("bonePairsSwapped = %d, want 2 (LeftArm/RightArm, Leg_L/Leg_R)", rep.BonePairsSwapped)
	}
	if rep.CenterBonesMirrored != 1 {
		t.Fatalf("centerBonesMirrored = %d, want 1 (Hips)", rep.CenterBonesMirrored)
	}
	if rep.ChannelsMirrored != 6 {
		t.Fatalf("channelsMirrored = %d, want 6", rep.ChannelsMirrored)
	}
	if len(rep.Clips) != 1 || rep.Clips[0].SourceName != "dodge_left" || rep.Clips[0].OutputName != "dodge_left" {
		t.Fatalf("unexpected clip report: %+v", rep.Clips)
	}

	outDoc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load mirrored glb: %v", err)
	}
	if len(outDoc.Meshes) != 1 || len(outDoc.Skins) != 1 || len(outDoc.Nodes) != 6 {
		t.Fatalf("meshes/skins/nodes not preserved: meshes=%d skins=%d nodes=%d",
			len(outDoc.Meshes), len(outDoc.Skins), len(outDoc.Nodes))
	}
	if len(outDoc.Animations) != 1 {
		t.Fatalf("animations = %d, want 1", len(outDoc.Animations))
	}

	origAnim := origDoc.Animations[0]
	mirrAnim := outDoc.Animations[0]

	// 1. Hips (0) stays on Hips with negated X translation (+1 -> -1), Y and Z unchanged.
	hipsCh := amirrFindChannel(mirrAnim, 0, gltf.PathTranslation)
	if hipsCh == nil {
		t.Fatal("missing Hips translation channel")
	}
	wantHips := []float32{0, 0.9, 0.1, -0.5, 0.95, 0.2, -1.0, 1.0, -0.25}
	for i, w := range wantHips {
		if math.Abs(float64(hipsCh.Values[i]-w)) > 1e-5 {
			t.Fatalf("Hips translation[%d] = %v, want %v", i, hipsCh.Values[i], w)
		}
	}

	// 2. LeftArm (1) rotation moved to RightArm (2) with (qx, -qy, -qz, qw).
	origLeftArm := amirrFindChannel(origAnim, 1, gltf.PathRotation)
	mirrRightArm := amirrFindChannel(mirrAnim, 2, gltf.PathRotation)
	if mirrRightArm == nil {
		t.Fatal("missing swapped RightArm rotation channel")
	}
	for k := 0; k < len(origLeftArm.Values); k += 4 {
		want := [4]float32{
			origLeftArm.Values[k],
			-origLeftArm.Values[k+1],
			-origLeftArm.Values[k+2],
			origLeftArm.Values[k+3],
		}
		for c := range 4 {
			if math.Abs(float64(mirrRightArm.Values[k+c]-want[c])) > 1e-5 {
				t.Fatalf("RightArm rot[%d] = %v, want %v", k+c, mirrRightArm.Values[k+c], want[c])
			}
		}
	}

	// 3. RightArm (2) rotation & scale moved to LeftArm (1); scale unchanged.
	origRightArmRot := amirrFindChannel(origAnim, 2, gltf.PathRotation)
	mirrLeftArmRot := amirrFindChannel(mirrAnim, 1, gltf.PathRotation)
	if mirrLeftArmRot == nil {
		t.Fatal("missing swapped LeftArm rotation channel")
	}
	for k := 0; k < len(origRightArmRot.Values); k += 4 {
		want := [4]float32{
			origRightArmRot.Values[k],
			-origRightArmRot.Values[k+1],
			-origRightArmRot.Values[k+2],
			origRightArmRot.Values[k+3],
		}
		for c := range 4 {
			if math.Abs(float64(mirrLeftArmRot.Values[k+c]-want[c])) > 1e-5 {
				t.Fatalf("LeftArm rot[%d] = %v, want %v", k+c, mirrLeftArmRot.Values[k+c], want[c])
			}
		}
	}
	origRightArmScale := amirrFindChannel(origAnim, 2, gltf.PathScale)
	mirrLeftArmScale := amirrFindChannel(mirrAnim, 1, gltf.PathScale)
	if mirrLeftArmScale == nil {
		t.Fatal("missing swapped LeftArm scale channel")
	}
	for i := range origRightArmScale.Values {
		if math.Abs(float64(mirrLeftArmScale.Values[i]-origRightArmScale.Values[i])) > 1e-5 {
			t.Fatalf("LeftArm scale[%d] = %v, want %v", i, mirrLeftArmScale.Values[i], origRightArmScale.Values[i])
		}
	}

	// 4. Leg_L (3) rotation moved to Leg_R (4), and Leg_R (4) translation moved to Leg_L (3) with negated X.
	if amirrFindChannel(mirrAnim, 4, gltf.PathRotation) == nil {
		t.Fatal("Leg_L rotation did not swap to Leg_R")
	}
	mirrLegLTrans := amirrFindChannel(mirrAnim, 3, gltf.PathTranslation)
	origLegRTrans := amirrFindChannel(origAnim, 4, gltf.PathTranslation)
	if mirrLegLTrans == nil {
		t.Fatal("Leg_R translation did not swap to Leg_L")
	}
	for k := 0; k < len(origLegRTrans.Values); k += 3 {
		if math.Abs(float64(mirrLegLTrans.Values[k]+origLegRTrans.Values[k])) > 1e-5 {
			t.Fatalf("Leg_L trans X[%d] = %v, want %v", k, mirrLegLTrans.Values[k], -origLegRTrans.Values[k])
		}
		if math.Abs(float64(mirrLegLTrans.Values[k+1]-origLegRTrans.Values[k+1])) > 1e-5 {
			t.Fatalf("Leg_L trans Y[%d] = %v, want %v", k+1, mirrLegLTrans.Values[k+1], origLegRTrans.Values[k+1])
		}
		if math.Abs(float64(mirrLegLTrans.Values[k+2]-origLegRTrans.Values[k+2])) > 1e-5 {
			t.Fatalf("Leg_L trans Z[%d] = %v, want %v", k+2, mirrLegLTrans.Values[k+2], origLegRTrans.Values[k+2])
		}
	}
}

func TestAnimMirrorInvolution(t *testing.T) {
	glb := amirrBuildRiggedTestGLB(t, false)
	origDoc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("load orig: %v", err)
	}

	for _, axis := range []string{"x", "y", "z"} {
		t.Run("axis_"+axis, func(t *testing.T) {
			once, _, err := MirrorGLBAnimation(glb, AnimMirrorOptions{Axis: axis})
			if err != nil {
				t.Fatalf("first mirror (%s): %v", axis, err)
			}
			twice, _, err := MirrorGLBAnimation(once, AnimMirrorOptions{Axis: axis})
			if err != nil {
				t.Fatalf("second mirror (%s): %v", axis, err)
			}
			doc2, err := gltf.Load(twice, nil)
			if err != nil {
				t.Fatalf("load twice-mirrored glb: %v", err)
			}

			a0 := origDoc.Animations[0]
			a2 := doc2.Animations[0]
			if len(a0.Channels) != len(a2.Channels) {
				t.Fatalf("channel count mismatch: got %d, want %d", len(a2.Channels), len(a0.Channels))
			}

			for _, ch0 := range a0.Channels {
				ch2 := amirrFindChannel(a2, ch0.TargetNode, ch0.Path)
				if ch2 == nil {
					t.Fatalf("missing recovered channel node=%d path=%s", ch0.TargetNode, ch0.Path)
				}
				if len(ch2.Values) != len(ch0.Values) {
					t.Fatalf("node=%d path=%s values len=%d, want %d", ch0.TargetNode, ch0.Path, len(ch2.Values), len(ch0.Values))
				}
				for i := range ch0.Values {
					diff := math.Abs(float64(ch2.Values[i] - ch0.Values[i]))
					if diff > 1e-5 {
						t.Fatalf("axis=%s node=%d path=%s val[%d]: got %v, want %v (diff=%g)",
							axis, ch0.TargetNode, ch0.Path, i, ch2.Values[i], ch0.Values[i], diff)
					}
				}
			}
		})
	}
}

func TestAnimMirrorKeepOriginalAndUntouchedClips(t *testing.T) {
	glb := amirrBuildRiggedTestGLB(t, true)

	outGLB, rep, err := MirrorGLBAnimation(glb, AnimMirrorOptions{
		Clip:         "dodge_left",
		Name:         "dodge_right",
		Axis:         "x",
		KeepOriginal: true,
	})
	if err != nil {
		t.Fatalf("MirrorGLBAnimation: %v", err)
	}
	if rep.ClipsMirrored != 1 {
		t.Fatalf("clipsMirrored = %d, want 1", rep.ClipsMirrored)
	}
	if len(rep.Clips) != 1 || rep.Clips[0].SourceName != "dodge_left" || rep.Clips[0].OutputName != "dodge_right" {
		t.Fatalf("unexpected clip info: %+v", rep.Clips)
	}

	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("load output: %v", err)
	}
	if len(doc.Animations) != 3 {
		t.Fatalf("animations = %d, want 3 (dodge_left, idle, dodge_right)", len(doc.Animations))
	}
	names := []string{doc.Animations[0].Name, doc.Animations[1].Name, doc.Animations[2].Name}
	wantNames := []string{"dodge_left", "idle", "dodge_right"}
	for i := range wantNames {
		if names[i] != wantNames[i] {
			t.Fatalf("clip[%d] name = %q, want %q (all=%v)", i, names[i], wantNames[i], names)
		}
	}

	// Verify dodge_left retained +X translation while dodge_right has -X translation.
	origHips := amirrFindChannel(doc.Animations[0], 0, gltf.PathTranslation)
	mirrHips := amirrFindChannel(doc.Animations[2], 0, gltf.PathTranslation)
	if origHips == nil || mirrHips == nil {
		t.Fatal("missing Hips translation in original or mirrored clip")
	}
	if math.Abs(float64(origHips.Values[6]-1.0)) > 1e-5 {
		t.Fatalf("original dodge_left Hips X = %v, want +1.0", origHips.Values[6])
	}
	if math.Abs(float64(mirrHips.Values[6]+1.0)) > 1e-5 {
		t.Fatalf("mirrored dodge_right Hips X = %v, want -1.0", mirrHips.Values[6])
	}
}

func TestAnimMirrorDeterminism(t *testing.T) {
	glb := amirrBuildRiggedTestGLB(t, true)
	opts := AnimMirrorOptions{
		Clip:         "dodge_left",
		Name:         "dodge_right",
		Axis:         "x",
		KeepOriginal: true,
	}
	out1, _, err := MirrorGLBAnimation(glb, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	out2, _, err := MirrorGLBAnimation(glb, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatal("MirrorGLBAnimation is not byte-deterministic")
	}
}

func TestAnimMirrorBoneNamingConventions(t *testing.T) {
	doc := &gltf.Document{
		Nodes: []gltf.Node{
			{Name: "Hips"},
			{Name: "Spine"},
			{Name: "UpperArm.L"},
			{Name: "UpperArm.R"},
			{Name: "Leg_L"},
			{Name: "Leg_R"},
			{Name: "Hand-l"},
			{Name: "Hand-r"},
			{Name: "Foot_Left"},
			{Name: "Foot_Right"},
			{Name: "mixamorig:LeftHand"},
			{Name: "mixamorig:RightHand"},
			{Name: "L_Thigh"},
			{Name: "R_Thigh"},
			{Name: "Arm.L.001"},
			{Name: "Arm.R.001"},
		},
	}

	pairs := amirrBuildBonePairs(doc)
	wantPairs := [][2]int{
		{2, 3},
		{4, 5},
		{6, 7},
		{8, 9},
		{10, 11},
		{12, 13},
		{14, 15},
	}
	for _, wp := range wantPairs {
		if pairs[wp[0]] != wp[1] || pairs[wp[1]] != wp[0] {
			t.Fatalf("expected pair %q <-> %q, got %v", doc.Nodes[wp[0]].Name, doc.Nodes[wp[1]].Name, pairs)
		}
	}
	if _, ok := pairs[0]; ok {
		t.Fatal("Hips should be centerline, not paired")
	}
	if _, ok := pairs[1]; ok {
		t.Fatal("Spine should be centerline, not paired")
	}
}

func TestAnimMirrorErrors(t *testing.T) {
	glb := amirrBuildRiggedTestGLB(t, true)

	if _, _, err := MirrorGLBAnimation(glb, AnimMirrorOptions{Axis: "w"}); err == nil {
		t.Fatal("expected error for invalid axis")
	}
	if _, _, err := MirrorGLBAnimation(glb, AnimMirrorOptions{Clip: "does_not_exist"}); err == nil {
		t.Fatal("expected error for missing clip")
	}
	if _, _, err := MirrorGLBAnimation(glb, AnimMirrorOptions{Name: "only_one"}); err == nil {
		t.Fatal("expected error when -name is set while mirroring multiple clips")
	}
}

// amirrEditJSON rewrites the JSON chunk of glb.
func amirrEditJSON(t *testing.T, glb []byte, edit func(doc map[string]any)) []byte {
	t.Helper()
	n := binary.LittleEndian.Uint32(glb[12:16])
	var doc map[string]any
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	edit(doc)
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return animcore.PackAnimGLB(js, glb[28+n:])
}

// TestAnimMirrorSwapsEventSides mirrors a clip whose events name the foot that lands: the mirrored clip lands the other one, the kept original keeps its own, and -swap-lr=false changes neither.
func TestAnimMirrorSwapsEventSides(t *testing.T) {
	glb := amirrEditJSON(t, amirrBuildRiggedTestGLB(t, false), func(doc map[string]any) {
		doc["animations"].([]any)[0].(map[string]any)["extras"] = map[string]any{"events": []any{
			map[string]any{"time": 0.25, "name": "footstep_left"},
			map[string]any{"time": 0.75, "name": "footstep", "payload": "right"},
		}}
	})
	for _, c := range []struct {
		keepSides bool
		want      [2]string
	}{{false, [2]string{"footstep_right", "left"}}, {true, [2]string{"footstep_left", "right"}}} {
		out, _, err := MirrorGLBAnimation(glb, AnimMirrorOptions{KeepOriginal: true, KeepSides: c.keepSides})
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(out, nil)
		if err != nil {
			t.Fatal(err)
		}
		for ai, want := range [][2]string{{"footstep_left", "right"}, c.want} {
			_, ev, err := animcore.CevxParseExtras(doc.Animations[ai].Extras)
			if err != nil || len(ev) != 2 || ev[0].Name != want[0] || ev[1].Payload() != want[1] || ev[0].Time != 0.25 || ev[1].Time != 0.75 {
				t.Errorf("keepSides %v: clip %q has events %+v (%v), want %v at their times", c.keepSides, doc.Animations[ai].Name, ev, err, want)
			}
		}
	}
}

// TestAnimMirrorSwapsMorphs swaps the weights of a left and a right morph target in every key and leaves an unpaired one alone.
func TestAnimMirrorSwapsMorphs(t *testing.T) {
	vals := []float32{0.1, 0.2, 0.3, 0.4, 0.5, 0.6}
	doc := &gltf.Document{
		Nodes:  []gltf.Node{{Name: "Face", Mesh: 0}},
		Meshes: []gltf.Mesh{{Extras: json.RawMessage(`{"targetNames":["eyeBlinkLeft","jawOpen","eyeBlinkRight"]}`), Primitives: []gltf.Primitive{{Targets: make([]gltf.MorphTarget, 3)}}}},
	}
	amirrSwapMorphs(vals, 3, amirrMorphPairs(doc, 0))
	if want := []float32{0.3, 0.2, 0.1, 0.6, 0.5, 0.4}; !slices.Equal(vals, want) {
		t.Errorf("weights = %v, want %v", vals, want)
	}
}
