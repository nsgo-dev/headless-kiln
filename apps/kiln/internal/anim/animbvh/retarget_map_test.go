package animbvh

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/anim/animcore"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type testJointSpec struct {
	slot   string
	parent string // empty for root
	pos    [3]float32
}

// humanoidTemplate defines a standard 22-core-bone humanoid standing on Y=0 facing +Z (+X is character left).
var humanoidTemplate = []testJointSpec{
	{slot: "hips", parent: "", pos: [3]float32{0, 1.00, 0}},
	{slot: "spine", parent: "hips", pos: [3]float32{0, 1.15, 0}},
	{slot: "chest", parent: "spine", pos: [3]float32{0, 1.32, 0}},
	{slot: "upper_chest", parent: "chest", pos: [3]float32{0, 1.48, 0}},
	{slot: "neck", parent: "upper_chest", pos: [3]float32{0, 1.58, 0}},
	{slot: "head", parent: "neck", pos: [3]float32{0, 1.72, 0}},

	{slot: "shoulder_l", parent: "upper_chest", pos: [3]float32{0.08, 1.48, 0}},
	{slot: "upper_arm_l", parent: "shoulder_l", pos: [3]float32{0.20, 1.48, 0}},
	{slot: "lower_arm_l", parent: "upper_arm_l", pos: [3]float32{0.48, 1.48, 0}},
	{slot: "hand_l", parent: "lower_arm_l", pos: [3]float32{0.73, 1.48, 0}},

	{slot: "shoulder_r", parent: "upper_chest", pos: [3]float32{-0.08, 1.48, 0}},
	{slot: "upper_arm_r", parent: "shoulder_r", pos: [3]float32{-0.20, 1.48, 0}},
	{slot: "lower_arm_r", parent: "upper_arm_r", pos: [3]float32{-0.48, 1.48, 0}},
	{slot: "hand_r", parent: "lower_arm_r", pos: [3]float32{-0.73, 1.48, 0}},

	{slot: "upper_leg_l", parent: "hips", pos: [3]float32{0.10, 0.95, 0}},
	{slot: "lower_leg_l", parent: "upper_leg_l", pos: [3]float32{0.10, 0.50, 0}},
	{slot: "foot_l", parent: "lower_leg_l", pos: [3]float32{0.10, 0.05, 0}},
	{slot: "toe_l", parent: "foot_l", pos: [3]float32{0.10, 0.02, 0.14}},

	{slot: "upper_leg_r", parent: "hips", pos: [3]float32{-0.10, 0.95, 0}},
	{slot: "lower_leg_r", parent: "upper_leg_r", pos: [3]float32{-0.10, 0.50, 0}},
	{slot: "foot_r", parent: "lower_leg_r", pos: [3]float32{-0.10, 0.05, 0}},
	{slot: "toe_r", parent: "foot_r", pos: [3]float32{-0.10, 0.02, 0.14}},
}

type syntheticRigOptions struct {
	convention   string
	customNames  map[string]string
	omitSlots    map[string]bool
	withFingers  bool
	extraBones   []string
	scale        float32
	legScale     float32
	armScale     float32
	vrmExtension bool
}

// buildSyntheticHumanoidGLB creates a valid, self-contained skinned GLB with mesh geometry,
// skin inverse-bind matrices, a sample animation, and optional finger/extra bones.
func buildSyntheticHumanoidGLB(t *testing.T, opts syntheticRigOptions) []byte {
	t.Helper()
	if opts.scale == 0 {
		opts.scale = 1
	}
	if opts.legScale == 0 {
		opts.legScale = opts.scale
	}
	if opts.armScale == 0 {
		opts.armScale = opts.scale
	}

	type jointDef struct {
		slot   string
		name   string
		parent string
		world  [3]float32
	}

	resolveName := func(slot string) string {
		if opts.customNames != nil {
			if n, ok := opts.customNames[slot]; ok {
				return n
			}
		}
		if opts.convention != "" {
			if n, ok := animcore.StandardBoneName(opts.convention, slot); ok {
				return n
			}
		}
		return slot
	}

	scalePos := func(slot string, p [3]float32) [3]float32 {
		switch slot {
		case "upper_leg_l", "lower_leg_l", "foot_l", "toe_l", "upper_leg_r", "lower_leg_r", "foot_r", "toe_r":
			// Scale downward from hips height so leg length scales by legScale while hips scales by scale.
			hipsY := float32(1.00) * opts.scale
			dy := p[1] - 1.00
			return [3]float32{p[0] * opts.scale, hipsY + dy*opts.legScale, p[2] * opts.scale}
		case "shoulder_l", "upper_arm_l", "lower_arm_l", "hand_l", "shoulder_r", "upper_arm_r", "lower_arm_r", "hand_r":
			// Scale X offset from center by armScale.
			return [3]float32{p[0] * opts.armScale, p[1] * opts.scale, p[2] * opts.scale}
		default:
			return [3]float32{p[0] * opts.scale, p[1] * opts.scale, p[2] * opts.scale}
		}
	}

	var defs []jointDef
	present := map[string]bool{}
	for _, spec := range humanoidTemplate {
		if opts.omitSlots[spec.slot] {
			continue
		}
		present[spec.slot] = true
		defs = append(defs, jointDef{
			slot:   spec.slot,
			name:   resolveName(spec.slot),
			parent: spec.parent,
			world:  scalePos(spec.slot, spec.pos),
		})
	}
	if opts.withFingers {
		for _, side := range []string{"l", "r"} {
			handSlot := "hand_" + side
			if !present[handSlot] {
				continue
			}
			sign := float32(1)
			if side == "r" {
				sign = -1
			}
			for fi, finger := range []string{"thumb", "index", "middle", "ring", "pinky"} {
				pSlot := finger + "_proximal_" + side
				iSlot := finger + "_intermediate_" + side
				dSlot := finger + "_distal_" + side
				zOff := float32(fi-2) * 0.015
				defs = append(defs,
					jointDef{slot: pSlot, name: resolveName(pSlot), parent: handSlot, world: scalePos(handSlot, [3]float32{sign * 0.78, 1.48, zOff})},
					jointDef{slot: iSlot, name: resolveName(iSlot), parent: pSlot, world: scalePos(handSlot, [3]float32{sign * 0.82, 1.48, zOff})},
					jointDef{slot: dSlot, name: resolveName(dSlot), parent: iSlot, world: scalePos(handSlot, [3]float32{sign * 0.85, 1.48, zOff})},
				)
			}
		}
	}
	for i, extra := range opts.extraBones {
		parent := "head"
		if !present[parent] && len(defs) > 0 {
			parent = defs[0].slot
		}
		defs = append(defs, jointDef{
			slot:   "extra_" + extra,
			name:   extra,
			parent: parent,
			world:  [3]float32{0, float32(1.80+float64(i)*0.05) * opts.scale, -0.05},
		})
	}

	// Node 0 is the skinned mesh node; joints start at node 1.
	slotToNodeIdx := make(map[string]int, len(defs))
	slotWorld := make(map[string][3]float32, len(defs))
	for i, d := range defs {
		slotToNodeIdx[d.slot] = i + 1
		slotWorld[d.slot] = d.world
	}

	// Build local translations and children lists.
	children := make(map[int][]int)
	nodes := make([]map[string]any, 1+len(defs))
	nodes[0] = map[string]any{
		"name": "BodyMesh",
		"mesh": 0,
		"skin": 0,
	}

	rootJointNode := 1
	jointIndices := make([]int, len(defs))
	for i, d := range defs {
		nodeIdx := i + 1
		jointIndices[i] = nodeIdx
		local := d.world
		if d.parent != "" {
			if pIdx, ok := slotToNodeIdx[d.parent]; ok {
				pw := slotWorld[d.parent]
				local = [3]float32{d.world[0] - pw[0], d.world[1] - pw[1], d.world[2] - pw[2]}
				children[pIdx] = append(children[pIdx], nodeIdx)
			}
		}
		nodes[nodeIdx] = map[string]any{
			"name":        d.name,
			"translation": []float32{local[0], local[1], local[2]},
		}
	}
	for pIdx, kids := range children {
		nodes[pIdx]["children"] = kids
	}

	// Build binary buffer:
	// 0: 3 positions (3*12 = 36 bytes)
	// 1: 3 indices uint16 (6 bytes -> padded to 8)
	// 2: 3 joints_0 uint16x4 (24 bytes)
	// 3: 3 weights_0 float32x4 (48 bytes)
	// 4: N inverseBindMatrices float32x16 (N*64 bytes)
	// 5: 2 anim timestamps float32 (8 bytes)
	// 6: 2 anim rotations float32x4 (32 bytes)
	var bin bytes.Buffer
	appendPad4 := func() {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
	}

	posOffset := bin.Len()
	verts := [][3]float32{{0, 0, 0}, {0.2, 0, 0}, {0, 1.7, 0}}
	for _, v := range verts {
		_ = binary.Write(&bin, binary.LittleEndian, v)
	}
	posLen := bin.Len() - posOffset
	appendPad4()

	idxOffset := bin.Len()
	for _, ix := range []uint16{0, 1, 2} {
		_ = binary.Write(&bin, binary.LittleEndian, ix)
	}
	idxLen := bin.Len() - idxOffset
	appendPad4()

	j0Offset := bin.Len()
	for range 3 {
		_ = binary.Write(&bin, binary.LittleEndian, [4]uint16{0, 0, 0, 0})
	}
	j0Len := bin.Len() - j0Offset
	appendPad4()

	w0Offset := bin.Len()
	for range 3 {
		_ = binary.Write(&bin, binary.LittleEndian, [4]float32{1, 0, 0, 0})
	}
	w0Len := bin.Len() - w0Offset
	appendPad4()

	ibmOffset := bin.Len()
	for _, d := range defs {
		// Column-major translation inverse matrix.
		mat := [16]float32{
			1, 0, 0, 0,
			0, 1, 0, 0,
			0, 0, 1, 0,
			-d.world[0], -d.world[1], -d.world[2], 1,
		}
		_ = binary.Write(&bin, binary.LittleEndian, mat)
	}
	ibmLen := bin.Len() - ibmOffset
	appendPad4()

	timeOffset := bin.Len()
	_ = binary.Write(&bin, binary.LittleEndian, [2]float32{0, 1})
	timeLen := bin.Len() - timeOffset
	appendPad4()

	rotOffset := bin.Len()
	_ = binary.Write(&bin, binary.LittleEndian, [8]float32{0, 0, 0, 1, 0, 0.1, 0, 0.9949874})
	rotLen := bin.Len() - rotOffset
	appendPad4()

	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"scene": 0,
		"scenes": []map[string]any{
			{"nodes": []int{0, rootJointNode}},
		},
		"nodes": nodes,
		"meshes": []map[string]any{
			{
				"name": "Body",
				"primitives": []map[string]any{
					{
						"attributes": map[string]any{
							"POSITION":  0,
							"JOINTS_0":  2,
							"WEIGHTS_0": 3,
						},
						"indices": 1,
					},
				},
			},
		},
		"skins": []map[string]any{
			{
				"name":                "Armature",
				"joints":              jointIndices,
				"skeleton":            rootJointNode,
				"inverseBindMatrices": 4,
			},
		},
		"animations": []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": 5, "output": 6, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": rootJointNode, "path": "rotation"}},
				},
			},
		},
		"buffers": []map[string]any{
			{"byteLength": bin.Len()},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": posOffset, "byteLength": posLen},
			{"buffer": 0, "byteOffset": idxOffset, "byteLength": idxLen},
			{"buffer": 0, "byteOffset": j0Offset, "byteLength": j0Len},
			{"buffer": 0, "byteOffset": w0Offset, "byteLength": w0Len},
			{"buffer": 0, "byteOffset": ibmOffset, "byteLength": ibmLen},
			{"buffer": 0, "byteOffset": timeOffset, "byteLength": timeLen},
			{"buffer": 0, "byteOffset": rotOffset, "byteLength": rotLen},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{0.2, 1.7, 0}},
			{"bufferView": 1, "componentType": 5123, "count": 3, "type": "SCALAR"},
			{"bufferView": 2, "componentType": 5123, "count": 3, "type": "VEC4"},
			{"bufferView": 3, "componentType": 5126, "count": 3, "type": "VEC4"},
			{"bufferView": 4, "componentType": 5126, "count": len(defs), "type": "MAT4"},
			{"bufferView": 5, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}},
			{"bufferView": 6, "componentType": 5126, "count": 2, "type": "VEC4"},
		},
	}

	if opts.vrmExtension {
		humanBones := map[string]any{}
		for vrmKey, slot := range animcore.VrmBoneToSlot {
			if idx, ok := slotToNodeIdx[slot]; ok {
				humanBones[vrmKey] = map[string]any{"node": idx}
			}
		}
		doc["extensionsUsed"] = []string{"VRMC_vrm"}
		doc["extensions"] = map[string]any{
			"VRMC_vrm": map[string]any{
				"specVersion": "1.0",
				// VRM 1.0 requires meta, and NSGo Game's glTF loader holds files to it.
				"meta": map[string]any{"name": "Fixture", "authors": []string{"Kiln"}, "licenseUrl": "https://vrm.dev/licenses/1.0/"},
				"humanoid": map[string]any{
					"humanBones": humanBones,
				},
			},
		}
	}

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatalf("marshal synthetic gltf: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	binBytes := bin.Bytes()
	totalLen := 12 + 8 + len(jb) + 8 + len(binBytes)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(binBytes)
	return out.Bytes()
}

func TestDetectRigBoneMapConventions(t *testing.T) {
	for _, conv := range animcore.StandardRigConventions {
		t.Run(conv, func(t *testing.T) {
			glb := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
				convention:  conv,
				withFingers: true,
				extraBones:  []string{"Hair_01", "Weapon_Socket"},
			})
			doc, err := gltf.Load(glb, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			bm, err := animcore.DetectRigBoneMap(doc)
			if err != nil {
				t.Fatalf("DetectRigBoneMap: %v", err)
			}
			if bm.DetectedConvention != conv {
				t.Errorf("detectedConvention = %q, want %q", bm.DetectedConvention, conv)
			}
			if bm.CoreMappedCount != len(animcore.CoreHumanoidSlots) {
				t.Errorf("coreMappedCount = %d, want %d (missing=%v)", bm.CoreMappedCount, len(animcore.CoreHumanoidSlots), bm.MissingCoreBones)
			}
			if bm.FingerMappedCount != len(animcore.FingerHumanoidSlots) {
				t.Errorf("fingerMappedCount = %d, want %d", bm.FingerMappedCount, len(animcore.FingerHumanoidSlots))
			}
			if bm.Confidence != 1.0 {
				t.Errorf("confidence = %v, want 1.0", bm.Confidence)
			}
			if len(bm.MissingCoreBones) != 0 {
				t.Errorf("missingCoreBones = %v, want empty", bm.MissingCoreBones)
			}
			if len(bm.UnmappedBones) != 2 || bm.UnmappedBones[0] != "Hair_01" || bm.UnmappedBones[1] != "Weapon_Socket" {
				t.Errorf("unmappedBones = %v, want [Hair_01 Weapon_Socket]", bm.UnmappedBones)
			}
		})
	}
}

func TestDetectRigBoneMapVRMExtension(t *testing.T) {
	opaque := make(map[string]string, len(animcore.CoreHumanoidSlots))
	for i, s := range animcore.CoreHumanoidSlots {
		opaque[s] = "vrm_node_" + string(rune('a'+i))
	}
	glb := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		customNames:  opaque,
		vrmExtension: true,
	})
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		t.Fatalf("DetectRigBoneMap: %v", err)
	}
	if bm.DetectedConvention != animcore.RigConventionVRM {
		t.Errorf("detectedConvention = %q, want %q", bm.DetectedConvention, animcore.RigConventionVRM)
	}
	if bm.CoreMappedCount != len(animcore.CoreHumanoidSlots) {
		t.Errorf("coreMappedCount = %d, want %d", bm.CoreMappedCount, len(animcore.CoreHumanoidSlots))
	}
}

func TestDetectRigBoneMapCustomAndTopology(t *testing.T) {
	// Completely opaque bone names: topology + symmetry fallback must still map all 22 core bones.
	opaque := make(map[string]string, len(animcore.CoreHumanoidSlots))
	for i, s := range animcore.CoreHumanoidSlots {
		opaque[s] = "bn_" + string(rune('A'+i))
	}
	glb := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		customNames: opaque,
		extraBones:  []string{"upperarm_twist_01_l", "ik_hand_r"},
	})
	doc, err := gltf.Load(glb, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	bm, err := animcore.DetectRigBoneMap(doc)
	if err != nil {
		t.Fatalf("DetectRigBoneMap: %v", err)
	}
	if bm.DetectedConvention != animcore.RigConventionCustom {
		t.Errorf("detectedConvention = %q, want custom", bm.DetectedConvention)
	}
	if bm.CoreMappedCount != len(animcore.CoreHumanoidSlots) {
		t.Errorf("topology fallback coreMappedCount = %d, want %d (missing=%v)", bm.CoreMappedCount, len(animcore.CoreHumanoidSlots), bm.MissingCoreBones)
	}
	for _, slot := range animcore.CoreHumanoidSlots {
		if bm.Bones[slot] != opaque[slot] {
			t.Errorf("slot %s = %q, want %q", slot, bm.Bones[slot], opaque[slot])
		}
	}
	if bm.Confidence < 0.9 {
		t.Errorf("confidence = %v, want >= 0.9", bm.Confidence)
	}
}

func TestRenameRigGLBRoundTrip(t *testing.T) {
	mixamoGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention:  animcore.RigConventionMixamo,
		withFingers: true,
		extraBones:  []string{"Hair_01", "Weapon_Socket"},
	})
	origDoc, err := gltf.Load(mixamoGLB, nil)
	if err != nil {
		t.Fatalf("load original: %v", err)
	}

	// Round-trip: Mixamo -> Unreal -> Unity -> Rigify -> VRM -> Mixamo
	chain := []string{animcore.RigConventionUnreal, animcore.RigConventionUnity, animcore.RigConventionRigify, animcore.RigConventionVRM, animcore.RigConventionMixamo}
	cur := mixamoGLB
	prevConv := animcore.RigConventionMixamo

	for _, target := range chain {
		next, rep, err := animcore.RenameRigGLB(cur, target)
		if err != nil {
			t.Fatalf("RenameRigGLB(%s -> %s): %v", prevConv, target, err)
		}
		if rep.SourceConvention != prevConv {
			t.Errorf("%s -> %s: sourceConvention = %q, want %q", prevConv, target, rep.SourceConvention, prevConv)
		}
		if rep.TargetConvention != target {
			t.Errorf("%s -> %s: targetConvention = %q, want %q", prevConv, target, rep.TargetConvention, target)
		}
		if rep.RenamedCount == 0 {
			t.Errorf("%s -> %s: expected renamed joints, got 0", prevConv, target)
		}

		doc, err := gltf.Load(next, nil)
		if err != nil {
			t.Fatalf("gltf.Load after %s: %v", target, err)
		}
		// Verify mesh, skin, inverse-bind matrices, and animations are preserved.
		if len(doc.Meshes) != len(origDoc.Meshes) || len(doc.Skins) != len(origDoc.Skins) || len(doc.Animations) != len(origDoc.Animations) {
			t.Fatalf("%s: structural mismatch meshes=%d skins=%d anims=%d", target, len(doc.Meshes), len(doc.Skins), len(doc.Animations))
		}
		if len(doc.Skins[0].Joints) != len(origDoc.Skins[0].Joints) {
			t.Fatalf("%s: joint count changed %d != %d", target, len(doc.Skins[0].Joints), len(origDoc.Skins[0].Joints))
		}
		if len(doc.Skins[0].InverseBindMatrices) != len(origDoc.Skins[0].InverseBindMatrices) {
			t.Fatalf("%s: IBM count changed", target)
		}
		for i := range origDoc.Skins[0].InverseBindMatrices {
			if doc.Skins[0].InverseBindMatrices[i] != origDoc.Skins[0].InverseBindMatrices[i] {
				t.Fatalf("%s: IBM[%d] mutated", target, i)
			}
		}

		// Verify newly detected convention and unmapped extra bones preserved.
		bm, err := animcore.DetectRigBoneMap(doc)
		if err != nil {
			t.Fatalf("DetectRigBoneMap after %s: %v", target, err)
		}
		if bm.DetectedConvention != target {
			t.Errorf("after rename to %s: detectedConvention = %q", target, bm.DetectedConvention)
		}
		wantHips, _ := animcore.StandardBoneName(target, "hips")
		if bm.Bones["hips"] != wantHips {
			t.Errorf("after rename to %s: hips = %q, want %q", target, bm.Bones["hips"], wantHips)
		}
		if len(bm.UnmappedBones) != 2 || bm.UnmappedBones[0] != "Hair_01" || bm.UnmappedBones[1] != "Weapon_Socket" {
			t.Errorf("after rename to %s: unmappedBones = %v, want [Hair_01 Weapon_Socket]", target, bm.UnmappedBones)
		}

		cur = next
		prevConv = target
	}
}

func TestBuildRigPairMapAndScaleRatios(t *testing.T) {
	srcGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention: animcore.RigConventionMixamo,
		scale:      1.0,
		armScale:   1.0,
		legScale:   1.0,
	})
	dstGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention: animcore.RigConventionUnreal,
		scale:      1.5,
		armScale:   0.8,
		legScale:   1.6,
		omitSlots:  map[string]bool{"toe_l": true, "toe_r": true},
	})
	srcDoc, err := gltf.Load(srcGLB, nil)
	if err != nil {
		t.Fatalf("load src: %v", err)
	}
	dstDoc, err := gltf.Load(dstGLB, nil)
	if err != nil {
		t.Fatalf("load dst: %v", err)
	}

	pair, err := animcore.BuildRigPairMap(srcDoc, dstDoc)
	if err != nil {
		t.Fatalf("BuildRigPairMap: %v", err)
	}
	if pair.SourceConvention != animcore.RigConventionMixamo || pair.TargetConvention != animcore.RigConventionUnreal {
		t.Errorf("conventions = %s -> %s, want mixamo -> unreal", pair.SourceConvention, pair.TargetConvention)
	}
	if pair.MatchedCount != 20 || pair.CoreMatchedCount != 20 {
		t.Errorf("matched = %d (core=%d), want 20", pair.MatchedCount, pair.CoreMatchedCount)
	}
	if pair.BoneMap["mixamorig:Hips"] != "pelvis" {
		t.Errorf("BoneMap[mixamorig:Hips] = %q, want pelvis", pair.BoneMap["mixamorig:Hips"])
	}
	if pair.BoneMap["mixamorig:LeftUpLeg"] != "thigh_l" {
		t.Errorf("BoneMap[mixamorig:LeftUpLeg] = %q, want thigh_l", pair.BoneMap["mixamorig:LeftUpLeg"])
	}
	if len(pair.MissingInTarget) != 2 || pair.MissingInTarget[0] != "toe_l" || pair.MissingInTarget[1] != "toe_r" {
		t.Errorf("missingInTarget = %v, want [toe_l toe_r]", pair.MissingInTarget)
	}

	approx := func(name string, got, want float64) {
		t.Helper()
		if math.Abs(got-want) > 0.01 {
			t.Errorf("%s = %.4f, want %.4f", name, got, want)
		}
	}
	approx("hipsHeightRatio", pair.ScaleRatios.HipsHeightRatio, 1.5)
	approx("armLengthRatio", pair.ScaleRatios.ArmLengthRatio, 0.8)
	approx("legLengthRatio", pair.ScaleRatios.LegLengthRatio, 1.6)
	approx("spineLengthRatio", pair.ScaleRatios.SpineLengthRatio, 1.5)
}

func TestRetargetMapDeterminism(t *testing.T) {
	srcGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention:  animcore.RigConventionMixamo,
		withFingers: true,
		extraBones:  []string{"Hair_01"},
	})
	dstGLB := buildSyntheticHumanoidGLB(t, syntheticRigOptions{
		convention: animcore.RigConventionUnreal,
		scale:      1.25,
	})

	doc1, _ := gltf.Load(srcGLB, nil)
	doc2, _ := gltf.Load(srcGLB, nil)
	bm1, err := animcore.DetectRigBoneMap(doc1)
	if err != nil {
		t.Fatal(err)
	}
	bm2, err := animcore.DetectRigBoneMap(doc2)
	if err != nil {
		t.Fatal(err)
	}
	j1, _ := json.Marshal(bm1)
	j2, _ := json.Marshal(bm2)
	if !bytes.Equal(j1, j2) {
		t.Fatalf("DetectRigBoneMap not deterministic:\n%s\nvs\n%s", j1, j2)
	}

	ren1, _, err := animcore.RenameRigGLB(srcGLB, animcore.RigConventionUnity)
	if err != nil {
		t.Fatal(err)
	}
	ren2, _, err := animcore.RenameRigGLB(srcGLB, animcore.RigConventionUnity)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(ren1, ren2) {
		t.Fatalf("RenameRigGLB not byte-for-byte deterministic")
	}

	dst1, _ := gltf.Load(dstGLB, nil)
	dst2, _ := gltf.Load(dstGLB, nil)
	p1, err := animcore.BuildRigPairMap(doc1, dst1)
	if err != nil {
		t.Fatal(err)
	}
	p2, err := animcore.BuildRigPairMap(doc2, dst2)
	if err != nil {
		t.Fatal(err)
	}
	pj1, _ := json.Marshal(p1)
	pj2, _ := json.Marshal(p2)
	if !bytes.Equal(pj1, pj2) {
		t.Fatalf("BuildRigPairMap not deterministic")
	}
}
