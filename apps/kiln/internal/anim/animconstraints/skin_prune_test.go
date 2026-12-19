package animconstraints

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

type skprnTestSpec struct {
	jointNames []string
	joints0    [][4]uint16
	weights0   [][4]float32
	joints1    [][4]uint16
	weights1   [][4]float32
}

func skprnBuildTestGLB(t *testing.T, spec skprnTestSpec) []byte {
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
	posBytes := make([]byte, vCount*12)
	for i := 0; i < vCount; i++ {
		binary.LittleEndian.PutUint32(posBytes[i*12+0:], math.Float32bits(float32(i)*0.1))
		binary.LittleEndian.PutUint32(posBytes[i*12+4:], math.Float32bits(0))
		binary.LittleEndian.PutUint32(posBytes[i*12+8:], math.Float32bits(0))
	}
	posAcc := appendBuf(posBytes, skprnCompFloat, "VEC3", vCount)

	encodeJoints := func(js [][4]uint16) int {
		b := make([]byte, len(js)*8)
		for i, j4 := range js {
			binary.LittleEndian.PutUint16(b[i*8+0:], j4[0])
			binary.LittleEndian.PutUint16(b[i*8+2:], j4[1])
			binary.LittleEndian.PutUint16(b[i*8+4:], j4[2])
			binary.LittleEndian.PutUint16(b[i*8+6:], j4[3])
		}
		return appendBuf(b, skprnCompUShort, "VEC4", len(js))
	}
	encodeWeights := func(ws [][4]float32) int {
		b := make([]byte, len(ws)*16)
		for i, w4 := range ws {
			binary.LittleEndian.PutUint32(b[i*16+0:], math.Float32bits(w4[0]))
			binary.LittleEndian.PutUint32(b[i*16+4:], math.Float32bits(w4[1]))
			binary.LittleEndian.PutUint32(b[i*16+8:], math.Float32bits(w4[2]))
			binary.LittleEndian.PutUint32(b[i*16+12:], math.Float32bits(w4[3]))
		}
		return appendBuf(b, skprnCompFloat, "VEC4", len(ws))
	}

	attrs := map[string]any{
		"POSITION":  posAcc,
		"JOINTS_0":  encodeJoints(spec.joints0),
		"WEIGHTS_0": encodeWeights(spec.weights0),
	}
	if len(spec.joints1) > 0 && len(spec.weights1) > 0 {
		attrs["JOINTS_1"] = encodeJoints(spec.joints1)
		attrs["WEIGHTS_1"] = encodeWeights(spec.weights1)
	}

	ibmBytes := make([]byte, len(spec.jointNames)*64)
	id := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := range spec.jointNames {
		for k := 0; k < 16; k++ {
			binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(id[k]))
		}
	}
	ibmAcc := appendBuf(ibmBytes, skprnCompFloat, "MAT4", len(spec.jointNames))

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
	nodes = append(nodes, map[string]any{"name": "SkinnedMesh", "mesh": 0, "skin": 0})

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	root := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0, meshNodeIdx}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"name": "Body", "primitives": []map[string]any{{"attributes": attrs}}}},
		"skins":       []map[string]any{{"name": "Armature", "joints": skinJoints, "inverseBindMatrices": ibmAcc}},
		"materials":   []map[string]any{{"name": "SkinMat"}},
		"bufferViews": bufferViews,
		"accessors":   accessors,
		"buffers":     []map[string]any{{"byteLength": bin.Len()}},
	}
	jb, err := json.Marshal(root)
	if err != nil {
		t.Fatalf("marshal json: %v", err)
	}
	for len(jb)%4 != 0 {
		jb = append(jb, ' ')
	}
	totalLen := 12 + 8 + len(jb) + 8 + bin.Len()
	var out bytes.Buffer
	_ = binary.Write(&out, binary.LittleEndian, uint32(skprnGLBMagic))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(skprnChunkJSON))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(skprnChunkBIN))
	out.Write(bin.Bytes())
	return out.Bytes()
}

func skprnReadOutputAttr0(t *testing.T, glb []byte) ([][4]uint32, [][4]float64, map[string]int) {
	t.Helper()
	rawJSON, bin, err := skprnParseGLB(glb)
	if err != nil {
		t.Fatalf("parse output GLB: %v", err)
	}
	var doc skprnDoc
	if err := json.Unmarshal(rawJSON, &doc); err != nil {
		t.Fatalf("unmarshal output JSON: %v", err)
	}
	attrs := doc.Meshes[0].Primitives[0].Attributes
	js, ok := skprnReadJoints(&doc, bin, attrs["JOINTS_0"])
	if !ok {
		t.Fatalf("failed reading JOINTS_0")
	}
	ws, ok := skprnReadWeights(&doc, bin, attrs["WEIGHTS_0"])
	if !ok {
		t.Fatalf("failed reading WEIGHTS_0")
	}
	return js, ws, attrs
}

func TestSkinPruneLimitAndClean(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0: [][4]uint16{
			{0, 1, 2, 3},
			{3, 2, 1, 0},
			{1, 0, 3, 2},
		},
		weights0: [][4]float32{
			{0.55, 0.35, 0.09, 0.01},
			{0.55, 0.35, 0.09, 0.01},
			{0.55, 0.35, 0.09, 0.01},
		},
	})

	out, rep, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 2,
		Threshold:     0.02,
	})
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}

	if rep.PrimitivesProcessed != 1 || rep.VerticesProcessed != 3 {
		t.Fatalf("unexpected counts: %+v", rep)
	}
	if rep.VerticesPruned != 3 || rep.WeightsDropped != 6 {
		t.Fatalf("expected 3 pruned vertices and 6 dropped weights, got %+v", rep)
	}
	if rep.AvgInfluencesBefore != 4.0 {
		t.Fatalf("expected avgInfluencesBefore=4.0, got %g", rep.AvgInfluencesBefore)
	}
	if rep.AvgInfluencesAfter > 2.0 || rep.AvgInfluencesAfter != 2.0 {
		t.Fatalf("expected avgInfluencesAfter=2.0, got %g", rep.AvgInfluencesAfter)
	}
	if rep.HistogramBefore.FourPlus != 3 || rep.HistogramAfter.Two != 3 {
		t.Fatalf("unexpected histograms: before=%+v after=%+v", rep.HistogramBefore, rep.HistogramAfter)
	}

	js, ws, _ := skprnReadOutputAttr0(t, out)
	wantW0 := 0.55 / 0.90
	wantW1 := 0.35 / 0.90
	for v := 0; v < 3; v++ {
		sum := ws[v][0] + ws[v][1] + ws[v][2] + ws[v][3]
		if math.Abs(sum-1.0) > 1e-6 {
			t.Fatalf("v%d weight sum=%g, want 1.0", v, sum)
		}
		if math.Abs(ws[v][0]-wantW0) > 1e-5 || math.Abs(ws[v][1]-wantW1) > 1e-5 {
			t.Fatalf("v%d weights=%v, want [%g %g 0 0]", v, ws[v], wantW0, wantW1)
		}
		if ws[v][2] != 0 || ws[v][3] != 0 || js[v][2] != 0 || js[v][3] != 0 {
			t.Fatalf("v%d trailing slots not zeroed: j=%v w=%v", v, js[v], ws[v])
		}
	}

	// Verify gltf.Load round-trip.
	loaded, err := gltf.Load(out, nil)
	if err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
	if len(loaded.Meshes) != 1 || len(loaded.Skins) != 1 || len(loaded.Materials) != 1 {
		t.Fatalf("gltf.Load lost scene data: meshes=%d skins=%d materials=%d", len(loaded.Meshes), len(loaded.Skins), len(loaded.Materials))
	}

	// Verify byte determinism.
	out2, _, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 2,
		Threshold:     0.02,
	})
	if err != nil {
		t.Fatalf("second PruneSkinWeightsGLB: %v", err)
	}
	if !bytes.Equal(out, out2) {
		t.Fatalf("output GLB is not byte-deterministic")
	}
}

func TestSkinPruneMaxInfluencesOne(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0:    [][4]uint16{{0, 1, 2, 3}, {2, 3, 0, 1}},
		weights0:   [][4]float32{{0.55, 0.35, 0.09, 0.01}, {0.10, 0.60, 0.20, 0.10}},
	})

	out, rep, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 1,
		Threshold:     0.01,
	})
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}
	if rep.AvgInfluencesAfter != 1.0 || rep.HistogramAfter.One != 2 {
		t.Fatalf("expected 1 influence per vertex, got %+v", rep)
	}

	js, ws, _ := skprnReadOutputAttr0(t, out)
	if js[0][0] != 0 || math.Abs(ws[0][0]-1.0) > 1e-6 || ws[0][1] != 0 {
		t.Fatalf("v0 unexpected: j=%v w=%v", js[0], ws[0])
	}
	if js[1][0] != 3 || math.Abs(ws[1][0]-1.0) > 1e-6 || ws[1][1] != 0 {
		t.Fatalf("v1 unexpected: j=%v w=%v", js[1], ws[1])
	}
}

func TestSkinPruneHighThresholdKeepsStrongest(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0:    [][4]uint16{{0, 1, 2, 3}},
		weights0:   [][4]float32{{0.55, 0.35, 0.09, 0.01}},
	})

	out, rep, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 4,
		Threshold:     0.99,
	})
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}
	if rep.AvgInfluencesAfter != 1.0 || rep.HistogramAfter.One != 1 {
		t.Fatalf("expected strongest bone preserved, got %+v", rep)
	}

	js, ws, _ := skprnReadOutputAttr0(t, out)
	if js[0][0] != 0 || math.Abs(ws[0][0]-1.0) > 1e-6 {
		t.Fatalf("expected joint 0 with weight 1.0, got j=%v w=%v", js[0], ws[0])
	}
}

func TestSkinPruneQuantize(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnTestSpec{
		jointNames: []string{"Root", "Spine", "Chest", "Head"},
		joints0:    [][4]uint16{{0, 1, 2, 3}, {0, 1, 2, 3}},
		weights0:   [][4]float32{{0.55, 0.35, 0.09, 0.01}, {0.34, 0.33, 0.33, 0.0}},
	})

	out, rep, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 4,
		Threshold:     0.01,
		Quantize:      10,
	})
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}
	if rep.Quantize != 10 {
		t.Fatalf("expected quantize=10 in report, got %d", rep.Quantize)
	}

	_, ws, _ := skprnReadOutputAttr0(t, out)
	for v := range ws {
		sum := 0.0
		for slot := 0; slot < 4; slot++ {
			w := ws[v][slot]
			sum += w
			scaled := w * 10.0
			if math.Abs(scaled-math.Round(scaled)) > 1e-5 {
				t.Fatalf("v%d slot %d weight %g is not a multiple of 0.1", v, slot, w)
			}
		}
		if math.Abs(sum-1.0) > 1e-5 {
			t.Fatalf("v%d quantized weights sum=%g, want 1.0", v, sum)
		}
	}
}

func TestSkinPruneSecondarySetCollapseAndDuplicateMerge(t *testing.T) {
	glb := skprnBuildTestGLB(t, skprnTestSpec{
		jointNames: []string{"J0", "J1", "J2", "J3", "J4", "J5"},
		joints0:    [][4]uint16{{0, 1, 2, 3}},
		weights0:   [][4]float32{{0.20, 0.125, 0.05, 0.05}},
		joints1:    [][4]uint16{{4, 5, 0, 1}},
		weights1:   [][4]float32{{0.35, 0.1875, 0.05, 0.0625}},
	})

	// Combined weights before pruning (0.125+0.0625 == 0.1875 exactly in float32):
	// J4=0.35, J0=0.25, J1=0.1875, J5=0.1875 (exact tie -> J1 before J5), J2=0.05, J3=0.05.
	out, rep, err := PruneSkinWeightsGLB(glb, SkinPruneOptions{
		MaxInfluences: 4,
		Threshold:     0.01,
	})
	if err != nil {
		t.Fatalf("PruneSkinWeightsGLB: %v", err)
	}
	if rep.SecondarySetsRemoved != 1 {
		t.Fatalf("expected secondarySetsRemoved=1, got %d", rep.SecondarySetsRemoved)
	}
	if rep.AvgInfluencesBefore != 6.0 || rep.AvgInfluencesAfter != 4.0 {
		t.Fatalf("expected 6->4 influences, got %g->%g", rep.AvgInfluencesBefore, rep.AvgInfluencesAfter)
	}

	js, ws, attrs := skprnReadOutputAttr0(t, out)
	if _, ok := attrs["JOINTS_1"]; ok {
		t.Fatalf("expected JOINTS_1 to be removed")
	}
	if _, ok := attrs["WEIGHTS_1"]; ok {
		t.Fatalf("expected WEIGHTS_1 to be removed")
	}
	// Top 4 should be J4(0.35), J0(0.25), J1(0.1875), J5(0.1875).
	wantJoints := [4]uint32{4, 0, 1, 5}
	if js[0] != wantJoints {
		t.Fatalf("got joints %v, want %v", js[0], wantJoints)
	}
	sum := ws[0][0] + ws[0][1] + ws[0][2] + ws[0][3]
	if math.Abs(sum-1.0) > 1e-6 {
		t.Fatalf("weight sum=%g, want 1.0", sum)
	}

	if _, err := gltf.Load(out, nil); err != nil {
		t.Fatalf("gltf.Load round-trip failed: %v", err)
	}
}
