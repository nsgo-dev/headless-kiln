package animbvh

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type rigchkTestSpec struct {
	jointNames    []string
	jointParents  []int         // -1 for root
	extraChildren map[int][]int // optional extra children (e.g., to inject cycles)
	jointScales   map[int][3]float64
	skinJoints    []int         // if nil, defaults to [0..len(jointNames)-1]
	ibms          [][16]float32 // if nil, defaults to identity per skinJoint
	joints0       [][4]uint16
	weights0      [][4]float32
	omitSkins     bool
}

func rigchkIdentityMat4() [16]float32 {
	return [16]float32{
		1, 0, 0, 0,
		0, 1, 0, 0,
		0, 0, 1, 0,
		0, 0, 0, 1,
	}
}

func rigchkBuildTestGLB(t *testing.T, spec rigchkTestSpec) []byte {
	t.Helper()

	var bin bytes.Buffer
	var bufferViews []map[string]any
	var accessors []map[string]any

	appendBuf := func(raw []byte, compType int, accType string, count int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(raw)
		bvIdx := len(bufferViews)
		bufferViews = append(bufferViews, map[string]any{
			"buffer":     0,
			"byteOffset": off,
			"byteLength": len(raw),
		})
		accIdx := len(accessors)
		accessors = append(accessors, map[string]any{
			"bufferView":    bvIdx,
			"componentType": compType,
			"count":         count,
			"type":          accType,
		})
		return accIdx
	}

	vCount := len(spec.joints0)
	if vCount == 0 {
		vCount = 3
		spec.joints0 = [][4]uint16{{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}}
		spec.weights0 = [][4]float32{{1, 0, 0, 0}, {1, 0, 0, 0}, {1, 0, 0, 0}}
	}

	// Positions.
	posBytes := make([]byte, vCount*12)
	for i := 0; i < vCount; i++ {
		binary.LittleEndian.PutUint32(posBytes[i*12+0:], math.Float32bits(float32(i)*0.1))
		binary.LittleEndian.PutUint32(posBytes[i*12+4:], math.Float32bits(0))
		binary.LittleEndian.PutUint32(posBytes[i*12+8:], math.Float32bits(0))
	}
	posAcc := appendBuf(posBytes, rigchkCompFloat, "VEC3", vCount)

	// JOINTS_0.
	jBytes := make([]byte, vCount*8)
	for i, j4 := range spec.joints0 {
		binary.LittleEndian.PutUint16(jBytes[i*8+0:], j4[0])
		binary.LittleEndian.PutUint16(jBytes[i*8+2:], j4[1])
		binary.LittleEndian.PutUint16(jBytes[i*8+4:], j4[2])
		binary.LittleEndian.PutUint16(jBytes[i*8+6:], j4[3])
	}
	jAcc := appendBuf(jBytes, rigchkCompUShort, "VEC4", vCount)

	// WEIGHTS_0.
	wBytes := make([]byte, vCount*16)
	for i, w4 := range spec.weights0 {
		binary.LittleEndian.PutUint32(wBytes[i*16+0:], math.Float32bits(w4[0]))
		binary.LittleEndian.PutUint32(wBytes[i*16+4:], math.Float32bits(w4[1]))
		binary.LittleEndian.PutUint32(wBytes[i*16+8:], math.Float32bits(w4[2]))
		binary.LittleEndian.PutUint32(wBytes[i*16+12:], math.Float32bits(w4[3]))
	}
	wAcc := appendBuf(wBytes, rigchkCompFloat, "VEC4", vCount)

	// Nodes for joints.
	children := make([][]int, len(spec.jointNames))
	for i, p := range spec.jointParents {
		if p >= 0 && p < len(spec.jointNames) {
			children[p] = append(children[p], i)
		}
	}
	for p, extra := range spec.extraChildren {
		if p >= 0 && p < len(spec.jointNames) {
			children[p] = append(children[p], extra...)
		}
	}

	nodes := make([]map[string]any, 0, len(spec.jointNames)+1)
	for i, name := range spec.jointNames {
		nd := map[string]any{
			"name":        name,
			"translation": []float64{0, float64(i) * 0.25, 0},
		}
		if len(children[i]) > 0 {
			nd["children"] = children[i]
		}
		if sc, ok := spec.jointScales[i]; ok {
			nd["scale"] = []float64{sc[0], sc[1], sc[2]}
		}
		nodes = append(nodes, nd)
	}

	meshNodeIdx := len(nodes)
	meshNode := map[string]any{
		"name": "SkinnedMesh",
		"mesh": 0,
	}
	if !spec.omitSkins {
		meshNode["skin"] = 0
	}
	nodes = append(nodes, meshNode)

	root := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0, meshNodeIdx}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"name": "Body", "primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc, "JOINTS_0": jAcc, "WEIGHTS_0": wAcc}}}}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
	}

	if !spec.omitSkins {
		skinJoints := spec.skinJoints
		if skinJoints == nil {
			skinJoints = make([]int, len(spec.jointNames))
			for i := range spec.jointNames {
				skinJoints[i] = i
			}
		}
		ibms := spec.ibms
		if ibms == nil {
			ibms = make([][16]float32, len(skinJoints))
			for i := range ibms {
				ibms[i] = rigchkIdentityMat4()
			}
		}
		ibmBytes := make([]byte, len(ibms)*64)
		for i, m := range ibms {
			for k := 0; k < 16; k++ {
				binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(m[k]))
			}
		}
		ibmAcc := appendBuf(ibmBytes, rigchkCompFloat, "MAT4", len(ibms))
		root["bufferViews"] = bufferViews
		root["accessors"] = accessors
		root["skins"] = []map[string]any{{
			"name":                "Armature",
			"joints":              skinJoints,
			"inverseBindMatrices": ibmAcc,
		}}
	}

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	root["buffers"] = []map[string]any{{"byteLength": bin.Len()}}

	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal test glb json: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}

	totalLen := 12 + 8 + len(jb) + 8 + bin.Len()
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkGLBMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkChunkJSON))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(rigchkChunkBIN))
	out.Write(bin.Bytes())
	return out.Bytes()
}

func rigchkIssueByCode(rep RigCheckReport, code string) (RigCheckIssue, bool) {
	for _, iss := range rep.Issues {
		if iss.Code == code {
			return iss, true
		}
	}
	return RigCheckIssue{}, false
}

func TestRigCheckClean(t *testing.T) {
	glb := rigchkBuildTestGLB(t, rigchkTestSpec{
		jointNames:   []string{"Hips", "Spine", "Head"},
		jointParents: []int{-1, 0, 1},
		joints0: [][4]uint16{
			{0, 1, 0, 0},
			{1, 2, 0, 0},
			{2, 0, 0, 0},
		},
		weights0: [][4]float32{
			{0.6, 0.4, 0, 0},
			{0.5, 0.5, 0, 0},
			{1.0, 0, 0, 0},
		},
	})

	rep, err := CheckRig(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("CheckRig failed: %v", err)
	}
	if rep.Status != RigCheckStatusOK {
		t.Fatalf("expected status ok, got %q (issues: %+v)", rep.Status, rep.Issues)
	}
	if len(rep.Issues) != 0 {
		t.Fatalf("expected zero issues, got %+v", rep.Issues)
	}
	if rep.Skins != 1 || rep.Joints != 3 || rep.SkinnedPrimitives != 1 || rep.SkinnedVertices != 3 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.MaxActiveInfluences != 2 {
		t.Fatalf("expected MaxActiveInfluences=2, got %d", rep.MaxActiveInfluences)
	}
}

func TestRigCheckCorrupted(t *testing.T) {
	nanMat := rigchkIdentityMat4()
	nanMat[0] = float32(math.NaN())
	singularMat := [16]float32{} // all zeros -> det = 0

	glb := rigchkBuildTestGLB(t, rigchkTestSpec{
		jointNames:    []string{"Hips", "Spine", "Head", "Unused"},
		jointParents:  []int{-1, 0, 1, 0},
		extraChildren: map[int][]int{2: {1}}, // Spine -> Head -> Spine cycle (2 cyclic joint nodes)
		jointScales: map[int][3]float64{
			0: {-1, 1, 1},  // negative bone scale
			1: {1.5, 1, 1}, // non-unit bone scale
		},
		skinJoints: []int{0, 1, 2, 3, 2}, // duplicate joint 2
		ibms: [][16]float32{
			rigchkIdentityMat4(),
			nanMat,      // non-finite IBM
			singularMat, // singular IBM
			rigchkIdentityMat4(),
			rigchkIdentityMat4(),
		},
		joints0: [][4]uint16{
			{0, 1, 0, 0},  // v0: unnormalized (sum = 0.5)
			{0, 0, 0, 0},  // v1: zero weight
			{0, 1, 0, 0},  // v2: negative weight (-0.2, 1.2)
			{1, 1, 0, 0},  // v3: duplicate active joint slot (0.6 + 0.4 on joint 1)
			{99, 0, 0, 0}, // v4: out-of-range joint index 99
			{0, 1, 0, 0},  // v5: NaN weight
		},
		weights0: [][4]float32{
			{0.3, 0.2, 0, 0},
			{0, 0, 0, 0},
			{-0.2, 1.2, 0, 0},
			{0.6, 0.4, 0, 0},
			{1.0, 0, 0, 0},
			{float32(math.NaN()), 1.0, 0, 0},
		},
	})

	rep, err := CheckRig(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("CheckRig failed: %v", err)
	}
	if rep.Status != RigCheckStatusFail {
		t.Fatalf("expected status fail, got %q", rep.Status)
	}

	wantCounts := map[string]int{
		"unnormalized_weight":  1,
		"zero_weight_vertex":   1,
		"negative_weight":      1,
		"non_finite_weight":    1,
		"duplicate_joint_slot": 1,
		"out_of_range_joint":   1,
		"non_finite_ibm":       1,
		"singular_ibm":         1,
		"duplicate_skin_joint": 1,
		"cyclic_hierarchy":     2,
		"negative_bone_scale":  1,
		"non_unit_bone_scale":  1,
		"unused_bones":         2, // Head (node 2) and Unused (node 3) have zero weight
	}
	for code, want := range wantCounts {
		iss, ok := rigchkIssueByCode(rep, code)
		if !ok {
			t.Errorf("expected issue %q not found in %+v", code, rep.Issues)
			continue
		}
		if iss.Count != want {
			t.Errorf("issue %q: expected count %d, got %d (%s)", code, want, iss.Count, iss.Message)
		}
	}
}

func TestRigCheckFixMode(t *testing.T) {
	glb := rigchkBuildTestGLB(t, rigchkTestSpec{
		jointNames:   []string{"Hips", "Spine"},
		jointParents: []int{-1, 0},
		joints0: [][4]uint16{
			{0, 1, 0, 0},  // v0: unnormalized (0.3 + 0.2 = 0.5)
			{0, 0, 0, 0},  // v1: zero weight -> root joint 0 with weight 1.0
			{0, 1, 0, 0},  // v2: negative weight (-0.2, 1.2) -> clamp -0.2 to 0, normalize 1.2 -> 1.0
			{1, 1, 0, 0},  // v3: duplicate joint slot (0.6 + 0.4 on joint 1) -> merged (1.0 on joint 1)
			{42, 0, 0, 0}, // v4: out-of-range joint 42 -> clamped to 0, assigned root joint 0 weight 1.0
			{0, 1, 0, 0},  // v5: NaN weight + 0.5 -> clamped NaN to 0, normalized 0.5 -> 1.0
		},
		weights0: [][4]float32{
			{0.3, 0.2, 0, 0},
			{0, 0, 0, 0},
			{-0.2, 1.2, 0, 0},
			{0.6, 0.4, 0, 0},
			{1.0, 0, 0, 0},
			{float32(math.NaN()), 0.5, 0, 0},
		},
	})

	before, err := CheckRig(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("CheckRig before fix failed: %v", err)
	}
	if before.Status != RigCheckStatusFail {
		t.Fatalf("expected fail before fix, got %q", before.Status)
	}

	fixedGLB, rep, err := FixRigGLB(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("FixRigGLB failed: %v", err)
	}
	if rep.Fixed == nil {
		t.Fatalf("expected Fixed summary to be populated")
	}
	if rep.Fixed.RepairedPrimitives != 1 {
		t.Errorf("expected RepairedPrimitives=1, got %d", rep.Fixed.RepairedPrimitives)
	}
	if rep.Fixed.ClampedWeights != 2 {
		t.Errorf("expected ClampedWeights=2 (negative + NaN), got %d", rep.Fixed.ClampedWeights)
	}
	if rep.Fixed.MergedDuplicateSlots != 1 {
		t.Errorf("expected MergedDuplicateSlots=1, got %d", rep.Fixed.MergedDuplicateSlots)
	}
	if rep.Fixed.ZeroWeightAssigned != 2 {
		t.Errorf("expected ZeroWeightAssigned=2 (zero vertex + OOR-only vertex), got %d", rep.Fixed.ZeroWeightAssigned)
	}
	if rep.Fixed.OutOfRangeClamped != 1 {
		t.Errorf("expected OutOfRangeClamped=1, got %d", rep.Fixed.OutOfRangeClamped)
	}
	if rep.Status != RigCheckStatusOK {
		t.Fatalf("expected post-fix status ok, got %q (issues: %+v)", rep.Status, rep.Issues)
	}

	// Re-running CheckRig on the repaired GLB must pass cleanly.
	recheck, err := CheckRig(fixedGLB, RigCheckOptions{})
	if err != nil {
		t.Fatalf("recheck failed: %v", err)
	}
	if recheck.Status != RigCheckStatusOK || len(recheck.Issues) != 0 {
		t.Fatalf("recheck expected ok with 0 issues, got %q (%+v)", recheck.Status, recheck.Issues)
	}

	// Repaired GLB must also load cleanly via gltf.Load.
	if _, err := gltf.Load(fixedGLB, nil); err != nil {
		t.Fatalf("gltf.Load on repaired GLB failed: %v", err)
	}
}

func TestRigCheckMaxBonesAndHumanoid(t *testing.T) {
	fullGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention: animcore.RigConventionUnity,
	})

	// Exceed bone budget (22 bones > 16).
	budgetRep, err := CheckRig(fullGLB, RigCheckOptions{MaxBones: 16})
	if err != nil {
		t.Fatalf("CheckRig budget failed: %v", err)
	}
	if budgetRep.Status != RigCheckStatusFail {
		t.Fatalf("expected fail on bone budget violation, got %q", budgetRep.Status)
	}
	if iss, ok := rigchkIssueByCode(budgetRep, "bone_budget_exceeded"); !ok || iss.Count != 6 {
		t.Fatalf("expected bone_budget_exceeded count=6, got ok=%v iss=%+v", ok, iss)
	}

	// Full humanoid rig with -humanoid flag should have all 22 core bones mapped.
	fullHumanRep, err := CheckRig(fullGLB, RigCheckOptions{Humanoid: true})
	if err != nil {
		t.Fatalf("CheckRig full humanoid failed: %v", err)
	}
	if fullHumanRep.HumanoidCoverage == nil {
		t.Fatalf("expected HumanoidCoverage to be present")
	}
	if fullHumanRep.HumanoidCoverage.CoreMapped != len(animcore.CoreHumanoidSlots) {
		t.Fatalf("expected all %d core bones mapped, got %d (missing: %v)",
			len(animcore.CoreHumanoidSlots), fullHumanRep.HumanoidCoverage.CoreMapped, fullHumanRep.HumanoidCoverage.MissingCoreBones)
	}
	if _, ok := rigchkIssueByCode(fullHumanRep, "missing_humanoid_bones"); ok {
		t.Fatalf("did not expect missing_humanoid_bones on complete humanoid rig")
	}

	// Partial humanoid rig missing head and upper_arm_l.
	partialGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention: animcore.RigConventionUnity,
		omitSlots:  map[string]bool{"head": true, "upper_arm_l": true},
	})
	partialRep, err := CheckRig(partialGLB, RigCheckOptions{Humanoid: true})
	if err != nil {
		t.Fatalf("CheckRig partial humanoid failed: %v", err)
	}
	if iss, ok := rigchkIssueByCode(partialRep, "missing_humanoid_bones"); !ok || iss.Count < 2 {
		t.Fatalf("expected missing_humanoid_bones with count >= 2, got ok=%v iss=%+v", ok, iss)
	}
}

func TestRigCheckDeterminism(t *testing.T) {
	glb := rigchkBuildTestGLB(t, rigchkTestSpec{
		jointNames:   []string{"Hips", "Spine"},
		jointParents: []int{-1, 0},
		joints0:      [][4]uint16{{0, 1, 0, 0}, {0, 0, 0, 0}, {1, 1, 0, 0}},
		weights0:     [][4]float32{{0.3, 0.2, 0, 0}, {0, 0, 0, 0}, {0.6, 0.4, 0, 0}},
	})

	rep1, err := CheckRig(glb, RigCheckOptions{Humanoid: true})
	if err != nil {
		t.Fatalf("CheckRig 1: %v", err)
	}
	rep2, err := CheckRig(glb, RigCheckOptions{Humanoid: true})
	if err != nil {
		t.Fatalf("CheckRig 2: %v", err)
	}
	j1, _ := json.Marshal(rep1)
	j2, _ := json.Marshal(rep2)
	if !bytes.Equal(j1, j2) {
		t.Fatalf("CheckRig is not deterministic:\n%s\nvs\n%s", j1, j2)
	}

	out1, fixRep1, err := FixRigGLB(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("FixRigGLB 1: %v", err)
	}
	out2, fixRep2, err := FixRigGLB(glb, RigCheckOptions{})
	if err != nil {
		t.Fatalf("FixRigGLB 2: %v", err)
	}
	if !bytes.Equal(out1, out2) {
		t.Fatalf("FixRigGLB output bytes are not deterministic")
	}
	fj1, _ := json.Marshal(fixRep1)
	fj2, _ := json.Marshal(fixRep2)
	if !bytes.Equal(fj1, fj2) {
		t.Fatalf("FixRigGLB report is not deterministic")
	}
}

func TestRigCheckMissingSkinAndGLTF(t *testing.T) {
	noSkinGLB := rigchkBuildTestGLB(t, rigchkTestSpec{
		jointNames:   []string{"Root"},
		jointParents: []int{-1},
		omitSkins:    true,
	})
	rep, err := CheckRig(noSkinGLB, RigCheckOptions{})
	if err != nil {
		t.Fatalf("CheckRig noSkin: %v", err)
	}
	if rep.Status != RigCheckStatusFail {
		t.Fatalf("expected fail for missing skin, got %q", rep.Status)
	}
	if _, ok := rigchkIssueByCode(rep, "missing_skin"); !ok {
		t.Fatalf("expected missing_skin issue, got %+v", rep.Issues)
	}

	// Build a minimal .gltf JSON with embedded data URI buffer.
	var bin bytes.Buffer
	// 3 vertices: positions (36B), joints (24B), weights (48B), 1 IBM (64B)
	pos := make([]byte, 36)
	joints := make([]byte, 24)
	weights := make([]byte, 48)
	// Vertex 0 unnormalized (0.5, 0, 0, 0), vertices 1 and 2 normalized (1, 0, 0, 0).
	binary.LittleEndian.PutUint32(weights[0:4], math.Float32bits(0.5))
	binary.LittleEndian.PutUint32(weights[16:20], math.Float32bits(1.0))
	binary.LittleEndian.PutUint32(weights[32:36], math.Float32bits(1.0))
	ibm := make([]byte, 64)
	id := rigchkIdentityMat4()
	for k := 0; k < 16; k++ {
		binary.LittleEndian.PutUint32(ibm[k*4:], math.Float32bits(id[k]))
	}
	bin.Write(pos)
	bin.Write(joints)
	bin.Write(weights)
	bin.Write(ibm)

	gltfDoc := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, 1}}},
		"nodes": []map[string]any{
			{"name": "Hips"},
			{"name": "Mesh", "mesh": 0, "skin": 0},
		},
		"meshes": []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]any{"POSITION": 0, "JOINTS_0": 1, "WEIGHTS_0": 2}}}}},
		"skins":  []map[string]any{{"joints": []int{0}, "inverseBindMatrices": 3}},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": 36},
			{"buffer": 0, "byteOffset": 36, "byteLength": 24},
			{"buffer": 0, "byteOffset": 60, "byteLength": 48},
			{"buffer": 0, "byteOffset": 108, "byteLength": 64},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": rigchkCompFloat, "count": 3, "type": "VEC3"},
			{"bufferView": 1, "componentType": rigchkCompUShort, "count": 3, "type": "VEC4"},
			{"bufferView": 2, "componentType": rigchkCompFloat, "count": 3, "type": "VEC4"},
			{"bufferView": 3, "componentType": rigchkCompFloat, "count": 1, "type": "MAT4"},
		},
		"buffers": []map[string]any{{
			"byteLength": bin.Len(),
			"uri":        "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(bin.Bytes()),
		}},
	}
	gltfBytes, err := json.Marshal(gltfDoc)
	if err != nil {
		t.Fatalf("marshal gltf: %v", err)
	}

	gltfRep, err := CheckRig(gltfBytes, RigCheckOptions{})
	if err != nil {
		t.Fatalf("CheckRig gltf: %v", err)
	}
	if gltfRep.Status != RigCheckStatusFail {
		t.Fatalf("expected fail on unnormalized gltf, got %q", gltfRep.Status)
	}

	fixedFromGLTF, fixRep, err := FixRigGLB(gltfBytes, RigCheckOptions{})
	if err != nil {
		t.Fatalf("FixRigGLB from gltf: %v", err)
	}
	if fixRep.Status != RigCheckStatusOK {
		t.Fatalf("expected ok after fixing gltf, got %q (%+v)", fixRep.Status, fixRep.Issues)
	}
	if _, err := gltf.Load(fixedFromGLTF, nil); err != nil {
		t.Fatalf("gltf.Load on fixed GLB from gltf failed: %v", err)
	}
}
