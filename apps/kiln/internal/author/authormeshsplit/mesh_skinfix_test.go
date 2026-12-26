package authormeshsplit

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type mskfTestSpec struct {
	jointNames      []string
	joints0         [][4]uint16
	jointsCompType  int // 0 defaults to mskfCompUShort
	weights0        [][4]float32
	weightsCompType int // 0 defaults to mskfCompFloat
	withAnimation   bool
	// joints1 and weights1, when set, add a second JOINTS_1/WEIGHTS_1 set of unsigned shorts and floats.
	joints1  [][4]uint16
	weights1 [][4]float32
}

func mskfBuildTestGLB(t *testing.T, spec mskfTestSpec) []byte {
	t.Helper()

	var bin bytes.Buffer
	var bufferViews []map[string]any
	var accessors []map[string]any

	appendBuf := func(raw []byte, compType int, accType string, count int, normalized bool) int {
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
		acc := map[string]any{
			"bufferView":    bvIdx,
			"componentType": compType,
			"count":         count,
			"type":          accType,
		}
		if normalized {
			acc["normalized"] = true
		}
		accessors = append(accessors, acc)
		return accIdx
	}

	vCount := len(spec.joints0)
	posBytes := make([]byte, vCount*12)
	for i := 0; i < vCount; i++ {
		binary.LittleEndian.PutUint32(posBytes[i*12+0:], math.Float32bits(float32(i)*0.25))
		binary.LittleEndian.PutUint32(posBytes[i*12+4:], math.Float32bits(float32(i%2)*0.5))
		binary.LittleEndian.PutUint32(posBytes[i*12+8:], math.Float32bits(0))
	}
	posAcc := appendBuf(posBytes, mskfCompFloat, "VEC3", vCount, false)

	jComp := spec.jointsCompType
	if jComp == 0 {
		jComp = mskfCompUShort
	}
	var jAcc int
	switch jComp {
	case mskfCompUByte:
		b := make([]byte, vCount*4)
		for i, j4 := range spec.joints0 {
			b[i*4+0] = byte(j4[0])
			b[i*4+1] = byte(j4[1])
			b[i*4+2] = byte(j4[2])
			b[i*4+3] = byte(j4[3])
		}
		jAcc = appendBuf(b, mskfCompUByte, "VEC4", vCount, false)
	default:
		b := make([]byte, vCount*8)
		for i, j4 := range spec.joints0 {
			binary.LittleEndian.PutUint16(b[i*8+0:], j4[0])
			binary.LittleEndian.PutUint16(b[i*8+2:], j4[1])
			binary.LittleEndian.PutUint16(b[i*8+4:], j4[2])
			binary.LittleEndian.PutUint16(b[i*8+6:], j4[3])
		}
		jAcc = appendBuf(b, mskfCompUShort, "VEC4", vCount, false)
	}

	wComp := spec.weightsCompType
	if wComp == 0 {
		wComp = mskfCompFloat
	}
	var wAcc int
	switch wComp {
	case mskfCompUByte:
		b := make([]byte, vCount*4)
		for i, w4 := range spec.weights0 {
			for k := 0; k < 4; k++ {
				v := math.Round(float64(w4[k]) * 255.0)
				if v < 0 {
					v = 0
				}
				if v > 255 {
					v = 255
				}
				b[i*4+k] = byte(v)
			}
		}
		wAcc = appendBuf(b, mskfCompUByte, "VEC4", vCount, true)
	case mskfCompUShort:
		b := make([]byte, vCount*8)
		for i, w4 := range spec.weights0 {
			for k := 0; k < 4; k++ {
				v := math.Round(float64(w4[k]) * 65535.0)
				if v < 0 {
					v = 0
				}
				if v > 65535 {
					v = 65535
				}
				binary.LittleEndian.PutUint16(b[i*8+k*2:], uint16(v))
			}
		}
		wAcc = appendBuf(b, mskfCompUShort, "VEC4", vCount, true)
	default:
		b := make([]byte, vCount*16)
		for i, w4 := range spec.weights0 {
			binary.LittleEndian.PutUint32(b[i*16+0:], math.Float32bits(w4[0]))
			binary.LittleEndian.PutUint32(b[i*16+4:], math.Float32bits(w4[1]))
			binary.LittleEndian.PutUint32(b[i*16+8:], math.Float32bits(w4[2]))
			binary.LittleEndian.PutUint32(b[i*16+12:], math.Float32bits(w4[3]))
		}
		wAcc = appendBuf(b, mskfCompFloat, "VEC4", vCount, false)
	}

	j1Acc, w1Acc := -1, -1
	if len(spec.joints1) > 0 {
		b := make([]byte, vCount*8)
		for i, j4 := range spec.joints1 {
			for k := range 4 {
				binary.LittleEndian.PutUint16(b[i*8+k*2:], j4[k])
			}
		}
		j1Acc = appendBuf(b, mskfCompUShort, "VEC4", vCount, false)
		b = make([]byte, vCount*16)
		for i, w4 := range spec.weights1 {
			for k := range 4 {
				binary.LittleEndian.PutUint32(b[i*16+k*4:], math.Float32bits(w4[k]))
			}
		}
		w1Acc = appendBuf(b, mskfCompFloat, "VEC4", vCount, false)
	}

	ibmBytes := make([]byte, len(spec.jointNames)*64)
	id := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := range spec.jointNames {
		for k := 0; k < 16; k++ {
			binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(id[k]))
		}
	}
	ibmAcc := appendBuf(ibmBytes, mskfCompFloat, "MAT4", len(spec.jointNames), false)

	nodes := make([]map[string]any, 0, len(spec.jointNames)+1)
	skinJoints := make([]int, len(spec.jointNames))
	for i, name := range spec.jointNames {
		nd := map[string]any{"name": name, "translation": []float64{0, float64(i) * 0.25, 0}}
		if i+1 < len(spec.jointNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
		skinJoints[i] = i
	}
	meshNodeIdx := len(nodes)
	nodes = append(nodes, map[string]any{"name": "HeroMesh", "mesh": 0, "skin": 0})

	root := map[string]any{
		"asset":  map[string]any{"version": "2.0"},
		"scene":  0,
		"scenes": []map[string]any{{"nodes": []int{0, meshNodeIdx}}},
		"nodes":  nodes,
		"skins": []map[string]any{
			{
				"name":                "HeroRig",
				"joints":              skinJoints,
				"inverseBindMatrices": ibmAcc,
			},
		},
		"materials": []map[string]any{
			{
				"name": "HeroMat",
				"pbrMetallicRoughness": map[string]any{
					"baseColorFactor": []float64{0.8, 0.2, 0.2, 1.0},
					"metallicFactor":  0.1,
					"roughnessFactor": 0.6,
				},
			},
		},
		"meshes": []map[string]any{
			{
				"name": "Body",
				"primitives": []map[string]any{
					{
						"material": 0,
						"attributes": map[string]any{
							"POSITION":  posAcc,
							"JOINTS_0":  jAcc,
							"WEIGHTS_0": wAcc,
						},
					},
				},
			},
		},
	}

	if j1Acc >= 0 {
		attrs := root["meshes"].([]map[string]any)[0]["primitives"].([]map[string]any)[0]["attributes"].(map[string]any)
		attrs["JOINTS_1"] = j1Acc
		attrs["WEIGHTS_1"] = w1Acc
	}

	if spec.withAnimation {
		tBytes := make([]byte, 8)
		binary.LittleEndian.PutUint32(tBytes[0:4], math.Float32bits(0))
		binary.LittleEndian.PutUint32(tBytes[4:8], math.Float32bits(1))
		tAcc := appendBuf(tBytes, mskfCompFloat, "SCALAR", 2, false)

		trBytes := make([]byte, 24)
		binary.LittleEndian.PutUint32(trBytes[16:20], math.Float32bits(0.5))
		trAcc := appendBuf(trBytes, mskfCompFloat, "VEC3", 2, false)

		root["animations"] = []map[string]any{
			{
				"name": "Idle",
				"samplers": []map[string]any{
					{"input": tAcc, "output": trAcc, "interpolation": "LINEAR"},
				},
				"channels": []map[string]any{
					{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}},
				},
			},
		}
	}

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}
	root["buffers"] = []map[string]any{{"byteLength": bin.Len()}}
	root["bufferViews"] = bufferViews
	root["accessors"] = accessors

	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal test glTF JSON: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, 0x20)
	}
	binBytes := bin.Bytes()

	total := 12 + 8 + len(jb) + 8 + len(binBytes)
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, mskfGLBMagic)
	_ = binary.Write(&out, binary.LittleEndian, mskfGLBVersion)
	_ = binary.Write(&out, binary.LittleEndian, uint32(total))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, mskfChunkJSON)
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(binBytes)))
	_ = binary.Write(&out, binary.LittleEndian, mskfChunkBIN)
	out.Write(binBytes)
	return out.Bytes()
}

func mskfReadBackSkin0(t *testing.T, glb []byte) ([][4]uint32, [][4]float64) {
	t.Helper()
	g, rawJSON, err := mskfUnpackGLB(glb)
	if err != nil {
		t.Fatalf("unpack output GLB: %v", err)
	}
	var view mskfDocView
	if err := json.Unmarshal(rawJSON, &view); err != nil {
		t.Fatalf("unmarshal output JSON: %v", err)
	}
	prim := view.Meshes[0].Primitives[0]
	js, okJ := mskfReadJoints(&view, g.bin, prim.Attributes["JOINTS_0"])
	ws, okW := mskfReadWeights(&view, g.bin, prim.Attributes["WEIGHTS_0"])
	if !okJ || !okW {
		t.Fatalf("failed to read output JOINTS_0/WEIGHTS_0")
	}
	return js, ws
}

func TestMeshSkinFixRepairDirtyRig(t *testing.T) {
	nan32 := float32(math.NaN())
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0: [][4]uint16{
			{1, 2, 3, 0},  // v0: unnormalized + tiny weight 0.0005
			{0, 1, 2, 3},  // v1: zero-weight vertex
			{1, 2, 3, 0},  // v2: negative and NaN weights
			{99, 2, 0, 0}, // v3: out-of-range joint 99
			{0, 3, 1, 2},  // v4: all weights below PruneThreshold -> keep largest (joint 3)
		},
		weights0: [][4]float32{
			{0.4, 0.2, 0.0005, 0},
			{0, 0, 0, 0},
			{-0.3, nan32, 0.6, 0.2},
			{0.5, 0.25, 0, 0},
			{0.0001, 0.0006, 0.0002, 0},
		},
		withAnimation: true,
	})

	opts := DefaultMeshSkinFixOptions()
	opts.FallbackJoint = 1

	outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("FixMeshSkinGLBBytes failed: %v", err)
	}

	if rep.SkinnedPrimitives != 1 || rep.SkinnedVertices != 5 {
		t.Fatalf("unexpected primitive/vertex counts: %+v", rep)
	}
	if rep.FixedZeroWeight != 1 {
		t.Fatalf("expected FixedZeroWeight=1, got %d", rep.FixedZeroWeight)
	}
	if rep.FixedOutOfRangeJoint != 1 {
		t.Fatalf("expected FixedOutOfRangeJoint=1, got %d", rep.FixedOutOfRangeJoint)
	}
	if rep.FixedUnnormalized < 4 {
		t.Fatalf("expected FixedUnnormalized>=4, got %d", rep.FixedUnnormalized)
	}
	if rep.PrunedWeights < 3 {
		t.Fatalf("expected PrunedWeights>=3 (v0 tiny + v4 two tinies), got %d", rep.PrunedWeights)
	}
	if rep.MaxWeightErrorBefore < 0.3 {
		t.Fatalf("expected MaxWeightErrorBefore>=0.3, got %v", rep.MaxWeightErrorBefore)
	}
	if rep.MaxWeightErrorAfter >= 1e-5 {
		t.Fatalf("expected MaxWeightErrorAfter < 1e-5, got %v", rep.MaxWeightErrorAfter)
	}

	// Verify gltf.Load parses the repaired GLB cleanly and preserves materials, skins, animations.
	doc, err := gltf.Load(outGLB, nil)
	if err != nil {
		t.Fatalf("gltf.Load repaired GLB failed: %v", err)
	}
	if len(doc.Materials) != 1 || doc.Materials[0].Name != "HeroMat" {
		t.Fatalf("material not preserved: %+v", doc.Materials)
	}
	if len(doc.Skins) != 1 || len(doc.Skins[0].Joints) != 4 {
		t.Fatalf("skin not preserved: %+v", doc.Skins)
	}
	if len(doc.Animations) != 1 || doc.Animations[0].Name != "Idle" {
		t.Fatalf("animation not preserved: %+v", doc.Animations)
	}

	js, ws := mskfReadBackSkin0(t, outGLB)

	// v0: (1: 0.4, 2: 0.2, 3: 0.0005 pruned) -> (1: 2/3, 2: 1/3, 0: 0, 0: 0)
	if js[0] != [4]uint32{1, 2, 0, 0} {
		t.Fatalf("v0 joints = %v, want [1 2 0 0]", js[0])
	}
	if math.Abs(ws[0][0]-2.0/3.0) > 1e-5 || math.Abs(ws[0][1]-1.0/3.0) > 1e-5 || ws[0][2] != 0 || ws[0][3] != 0 {
		t.Fatalf("v0 weights = %v, want [0.66667 0.33333 0 0]", ws[0])
	}

	// v1: zero-weight -> (FallbackJoint=1, 1.0)
	if js[1] != [4]uint32{1, 0, 0, 0} || math.Abs(ws[1][0]-1.0) > 1e-6 || ws[1][1] != 0 {
		t.Fatalf("v1 = joints %v weights %v, want fallback joint 1 weight 1.0", js[1], ws[1])
	}

	// v2: (-0.3, NaN, 0.6, 0.2) -> (3: 0.75, 0: 0.25, 0: 0, 0: 0)
	if js[2] != [4]uint32{3, 0, 0, 0} || math.Abs(ws[2][0]-0.75) > 1e-5 || math.Abs(ws[2][1]-0.25) > 1e-5 {
		t.Fatalf("v2 = joints %v weights %v, want joints [3 0 0 0] weights [0.75 0.25 0 0]", js[2], ws[2])
	}

	// v3: (99: 0.5 out-of-range -> dropped, 2: 0.25) -> (2: 1.0)
	if js[3] != [4]uint32{2, 0, 0, 0} || math.Abs(ws[3][0]-1.0) > 1e-6 {
		t.Fatalf("v3 = joints %v weights %v, want joint 2 weight 1.0", js[3], ws[3])
	}

	// v4: all below PruneThreshold -> keep largest (joint 3: 0.0006 -> 1.0)
	if js[4] != [4]uint32{3, 0, 0, 0} || math.Abs(ws[4][0]-1.0) > 1e-6 {
		t.Fatalf("v4 = joints %v weights %v, want joint 3 weight 1.0", js[4], ws[4])
	}
}

func TestMeshSkinFixMaxInfluencesAndSort(t *testing.T) {
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"J0", "J1", "J2", "J3"},
		joints0:    [][4]uint16{{0, 1, 2, 3}},
		weights0:   [][4]float32{{0.1, 0.5, 0.3, 0.1}},
	})

	opts := DefaultMeshSkinFixOptions()
	opts.MaxInfluences = 2

	outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("FixMeshSkinGLBBytes failed: %v", err)
	}
	if rep.MaxInfluences != 2 || rep.PrunedWeights != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if rep.MaxWeightErrorAfter >= 1e-5 {
		t.Fatalf("expected MaxWeightErrorAfter < 1e-5, got %v", rep.MaxWeightErrorAfter)
	}

	js, ws := mskfReadBackSkin0(t, outGLB)
	// Top 2 are joint 1 (0.5) and joint 2 (0.3) -> normalized to 0.625 and 0.375.
	if js[0] != [4]uint32{1, 2, 0, 0} {
		t.Fatalf("joints = %v, want [1 2 0 0]", js[0])
	}
	if math.Abs(ws[0][0]-0.625) > 1e-5 || math.Abs(ws[0][1]-0.375) > 1e-5 || ws[0][2] != 0 || ws[0][3] != 0 {
		t.Fatalf("weights = %v, want [0.625 0.375 0 0]", ws[0])
	}
}

func TestMeshSkinFixNormalizedIntWeights(t *testing.T) {
	for _, tc := range []struct {
		name     string
		jComp    int
		wComp    int
		weights0 [4]float32
	}{
		{
			name:     "ubyte",
			jComp:    mskfCompUByte,
			wComp:    mskfCompUByte,
			weights0: [4]float32{0.6, 0.2, 0, 0},
		},
		{
			name:     "ushort",
			jComp:    mskfCompUShort,
			wComp:    mskfCompUShort,
			weights0: [4]float32{0.3, 0.1, 0, 0},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			inGLB := mskfBuildTestGLB(t, mskfTestSpec{
				jointNames:      []string{"Root", "Tip"},
				joints0:         [][4]uint16{{0, 1, 0, 0}},
				jointsCompType:  tc.jComp,
				weights0:        [][4]float32{tc.weights0},
				weightsCompType: tc.wComp,
			})
			outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, DefaultMeshSkinFixOptions())
			if err != nil {
				t.Fatalf("FixMeshSkinGLBBytes(%s) failed: %v", tc.name, err)
			}
			if rep.MaxWeightErrorAfter >= 1e-5 {
				t.Fatalf("MaxWeightErrorAfter=%v", rep.MaxWeightErrorAfter)
			}
			if _, err := gltf.Load(outGLB, nil); err != nil {
				t.Fatalf("gltf.Load(%s) failed: %v", tc.name, err)
			}
			_, ws := mskfReadBackSkin0(t, outGLB)
			if math.Abs(ws[0][0]-0.75) > 0.01 || math.Abs(ws[0][1]-0.25) > 0.01 {
				t.Fatalf("unexpected normalized weights for %s: %v", tc.name, ws[0])
			}
		})
	}
}

func TestMeshSkinFixDeterminismAndFileIO(t *testing.T) {
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"Root", "Mid", "Tip"},
		joints0:    [][4]uint16{{2, 0, 1, 0}, {0, 0, 0, 0}},
		weights0:   [][4]float32{{0.2, 0.5, 0.1, 0}, {0, 0, 0, 0}},
	})
	opts := DefaultMeshSkinFixOptions()
	a, _, err := FixMeshSkinGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("run 1: %v", err)
	}
	b, _, err := FixMeshSkinGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatalf("run 2: %v", err)
	}
	if !bytes.Equal(a, b) {
		t.Fatalf("non-deterministic output bytes between runs")
	}

	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	if err := os.WriteFile(inPath, inGLB, 0o644); err != nil {
		t.Fatalf("write input: %v", err)
	}
	rep, err := FixMeshSkinGLB(inPath, outPath, opts)
	if err != nil {
		t.Fatalf("FixMeshSkinGLB: %v", err)
	}
	if rep.Input != inPath || rep.Output != outPath || rep.SkinnedVertices != 2 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	diskBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if !bytes.Equal(diskBytes, a) {
		t.Fatalf("file output differs from bytes output")
	}
}

func TestMeshSkinFixInvalidOptions(t *testing.T) {
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"Root"},
		joints0:    [][4]uint16{{0, 0, 0, 0}},
		weights0:   [][4]float32{{1, 0, 0, 0}},
	})

	cases := []MeshSkinFixOptions{
		{PruneThreshold: 0.001, MaxInfluences: 0, FallbackJoint: 0, SortDescending: true},
		{PruneThreshold: 0.001, MaxInfluences: 5, FallbackJoint: 0, SortDescending: true},
		{PruneThreshold: -0.01, MaxInfluences: 4, FallbackJoint: 0, SortDescending: true},
		{PruneThreshold: 0.6, MaxInfluences: 4, FallbackJoint: 0, SortDescending: true},
		{PruneThreshold: math.NaN(), MaxInfluences: 4, FallbackJoint: 0, SortDescending: true},
		{PruneThreshold: 0.001, MaxInfluences: 4, FallbackJoint: -1, SortDescending: true},
	}
	for i, opts := range cases {
		if _, _, err := FixMeshSkinGLBBytes(inGLB, opts); err == nil {
			t.Fatalf("case %d (%+v): expected error, got nil", i, opts)
		}
	}
}

// TestMeshSkinFixMergesSecondarySet keeps the four strongest of eight influences spread over JOINTS_0 and JOINTS_1 and drops the second set.
func TestMeshSkinFixMergesSecondarySet(t *testing.T) {
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"J0", "J1", "J2", "J3", "J4", "J5", "J6", "J7"},
		joints0:    [][4]uint16{{0, 1, 2, 3}},
		weights0:   [][4]float32{{0.3, 0.05, 0.05, 0.05}},
		joints1:    [][4]uint16{{4, 5, 6, 7}},
		weights1:   [][4]float32{{0.25, 0.2, 0.05, 0.05}},
	})
	outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, DefaultMeshSkinFixOptions())
	if err != nil {
		t.Fatal(err)
	}
	if rep.SecondarySetsRemoved != 1 || rep.SkinnedVertices != 1 {
		t.Fatalf("unexpected report: %+v", rep)
	}
	if _, err := gltf.Load(outGLB, nil); err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	_, rawJSON, err := mskfUnpackGLB(outGLB)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(rawJSON, []byte("JOINTS_1")) || bytes.Contains(rawJSON, []byte("WEIGHTS_1")) {
		t.Fatal("second joint set left in the output")
	}
	js, ws := mskfReadBackSkin0(t, outGLB)
	wantJ := [4]uint32{0, 4, 5, 1}
	wantW := [4]float64{0.375, 0.3125, 0.25, 0.0625}
	for k := range 4 {
		if js[0][k] != wantJ[k] || math.Abs(ws[0][k]-wantW[k]) > 1e-6 {
			t.Fatalf("got joints %v weights %v, want %v %v", js[0], ws[0], wantJ, wantW)
		}
	}
}

// mskfReadBackRawWeights returns WEIGHTS_0's component type and its per-vertex integer sums, for normalized integer storage.
func mskfReadBackRawWeights(t *testing.T, glb []byte) (jointComp, weightComp int, sums []int) {
	t.Helper()
	g, rawJSON, err := mskfUnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	var view mskfDocView
	if err := json.Unmarshal(rawJSON, &view); err != nil {
		t.Fatal(err)
	}
	prim := view.Meshes[0].Primitives[0]
	jointComp = view.Accessors[prim.Attributes["JOINTS_0"]].ComponentType
	acc := view.Accessors[prim.Attributes["WEIGHTS_0"]]
	weightComp = acc.ComponentType
	size := 4
	if weightComp == mskfCompUShort {
		size = 8
	}
	buf, off, stride, count, ok := mskfAccessorSlice(&view, g.bin, prim.Attributes["WEIGHTS_0"], size)
	if !ok {
		t.Fatal("unreadable WEIGHTS_0")
	}
	for i := range count {
		sum := 0
		for k := range 4 {
			if size == 4 {
				sum += int(buf[off+i*stride+k])
			} else {
				sum += int(binary.LittleEndian.Uint16(buf[off+i*stride+k*2:]))
			}
		}
		sums = append(sums, sum)
	}
	return jointComp, weightComp, sums
}

// TestMeshSkinFixQuantizeAndWeightFormats snaps weights to tenths, and stores them as bytes or shorts that sum exactly to their maximum, narrowing the joints beside them.
func TestMeshSkinFixQuantizeAndWeightFormats(t *testing.T) {
	inGLB := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0:    [][4]uint16{{0, 1, 2, 3}, {2, 3, 0, 0}},
		weights0:   [][4]float32{{0.5, 0.3, 0.15, 0.05}, {1.0 / 3, 2.0 / 3, 0, 0}},
	})

	opts := DefaultMeshSkinFixOptions()
	opts.Quantize = 10
	outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, opts)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Quantize != 10 || rep.WeightFormat != "" {
		t.Fatalf("unexpected report: %+v", rep)
	}
	_, ws := mskfReadBackSkin0(t, outGLB)
	// The 0.15 and 0.05 remainders tie at a half tick; the larger weight takes it.
	for v, want := range [][4]float64{{0.5, 0.3, 0.2, 0}, {0.7, 0.3, 0, 0}} {
		for k := range 4 {
			if math.Abs(ws[v][k]-want[k]) > 1e-6 {
				t.Fatalf("vertex %d weights %v, want %v", v, ws[v], want)
			}
		}
	}

	for _, tc := range []struct {
		format     string
		comp, want int
	}{
		{MeshSkinWeightU8, mskfCompUByte, 255},
		{MeshSkinWeightU16, mskfCompUShort, 65535},
	} {
		t.Run(tc.format, func(t *testing.T) {
			opts := DefaultMeshSkinFixOptions()
			opts.WeightFormat = tc.format
			outGLB, rep, err := FixMeshSkinGLBBytes(inGLB, opts)
			if err != nil {
				t.Fatal(err)
			}
			if rep.WeightFormat != tc.format || rep.JointsNarrowed != 1 {
				t.Fatalf("unexpected report: %+v", rep)
			}
			if _, err := gltf.Load(outGLB, nil); err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			jComp, wComp, sums := mskfReadBackRawWeights(t, outGLB)
			if jComp != mskfCompUByte || wComp != tc.comp {
				t.Fatalf("joints component %d, weights component %d", jComp, wComp)
			}
			for v, sum := range sums {
				if sum != tc.want {
					t.Fatalf("vertex %d weights sum to %d, want %d", v, sum, tc.want)
				}
			}
		})
	}

	opts = DefaultMeshSkinFixOptions()
	opts.WeightFormat = "u32"
	if _, _, err := FixMeshSkinGLBBytes(inGLB, opts); err == nil {
		t.Fatal("weight format u32 accepted")
	}
	opts = DefaultMeshSkinFixOptions()
	opts.Quantize = -1
	if _, _, err := FixMeshSkinGLBBytes(inGLB, opts); err == nil {
		t.Fatal("negative quantize accepted")
	}
}

// TestMeshSkinFixGLTF repairs a .gltf whose vertices, and whose image, are in files or data URIs of their own: the result is the repaired GLB of the same rig, with the image in it.
func TestMeshSkinFixGLTF(t *testing.T) {
	glb := mskfBuildTestGLB(t, mskfTestSpec{
		jointNames: []string{"Root", "Spine"},
		joints0:    [][4]uint16{{0, 1, 0, 0}, {42, 0, 0, 0}, {0, 1, 0, 0}},
		weights0:   [][4]float32{{0.3, 0.2, 0, 0}, {1, 0, 0, 0}, {float32(math.NaN()), 0.5, 0, 0}},
	})
	want, wantRep, err := FixMeshSkinGLBBytes(glb, DefaultMeshSkinFixOptions())
	if err != nil {
		t.Fatal(err)
	}
	wantJoints, wantWeights := mskfReadBackSkin0(t, want)

	g, _, err := mskfUnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	png := []byte("\x89PNG\r\n\x1a\nnot a whole picture")
	dir := t.TempDir()
	for name, data := range map[string][]byte{"rig data.bin": g.bin, "skin.png": png} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for name, uri := range map[string]string{
		"file": "rig%20data.bin",
		"data": "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(g.bin),
	} {
		t.Run(name, func(t *testing.T) {
			// The rig's buffer comes second, so every offset into it moves.
			doc := map[string]any{}
			for k, v := range g.doc {
				doc[k] = v
			}
			var views []map[string]any
			if err := json.Unmarshal(g.doc["bufferViews"], &views); err != nil {
				t.Fatal(err)
			}
			for _, v := range views {
				v["buffer"] = 1
			}
			doc["bufferViews"] = views
			doc["buffers"] = []map[string]any{
				{"byteLength": 5, "uri": "data:application/octet-stream;base64,AAAAAAA="},
				{"byteLength": len(g.bin), "uri": uri},
			}
			doc["images"] = []map[string]any{{"uri": "skin.png"}}
			raw, err := json.Marshal(doc)
			if err != nil {
				t.Fatal(err)
			}
			in, out := filepath.Join(dir, name+".gltf"), filepath.Join(t.TempDir(), "out.glb")
			if err := os.WriteFile(in, raw, 0o644); err != nil {
				t.Fatal(err)
			}
			rep, err := FixMeshSkinGLB(in, out, DefaultMeshSkinFixOptions())
			if err != nil {
				t.Fatal(err)
			}
			if rep.FixedUnnormalized != wantRep.FixedUnnormalized || rep.FixedOutOfRangeJoint != 1 || rep.FixedZeroWeight != 1 {
				t.Errorf("report %+v, want the counts of the GLB, %+v", rep, wantRep)
			}
			fixed, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			joints, weights := mskfReadBackSkin0(t, fixed)
			for v := range wantJoints {
				if joints[v] != wantJoints[v] || weights[v] != wantWeights[v] {
					t.Errorf("vertex %d: %v %v, want %v %v", v, joints[v], weights[v], wantJoints[v], wantWeights[v])
				}
			}
			loaded, err := gltf.Load(fixed, nil)
			if err != nil {
				t.Fatalf("gltf.Load: %v", err)
			}
			if len(loaded.Skins) != 1 {
				t.Errorf("%d skins, want 1", len(loaded.Skins))
			}
			if !bytes.Contains(fixed, png) || bytes.Contains(fixed, []byte("skin.png")) {
				t.Error("the image is not in the GLB")
			}
		})
	}

	in := filepath.Join(dir, "lost.gltf")
	if err := os.WriteFile(in, []byte(`{"asset":{"version":"2.0"},"buffers":[{"byteLength":4,"uri":"none.bin"}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := FixMeshSkinGLB(in, filepath.Join(dir, "lost.glb"), DefaultMeshSkinFixOptions()); err == nil {
		t.Error("a .gltf whose buffer file is missing was repaired")
	}
}
