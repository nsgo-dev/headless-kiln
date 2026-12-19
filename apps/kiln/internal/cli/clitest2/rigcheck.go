package clitest2

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"
)

func BuildRigCheckTestGLB(t *testing.T, joints0 [][4]uint16, weights0 [][4]float32, jointNames []string) []byte {
	t.Helper()
	var bin bytes.Buffer
	var bvs []map[string]any
	var accs []map[string]any

	addBuf := func(raw []byte, comp int, typ string, count int) int {
		for bin.Len()%4 != 0 {
			bin.WriteByte(0)
		}
		off := bin.Len()
		bin.Write(raw)
		bv := len(bvs)
		bvs = append(bvs, map[string]any{"buffer": 0, "byteOffset": off, "byteLength": len(raw)})
		acc := len(accs)
		accs = append(accs, map[string]any{"bufferView": bv, "componentType": comp, "count": count, "type": typ})
		return acc
	}

	vCount := len(joints0)
	posBytes := make([]byte, vCount*12)
	posAcc := addBuf(posBytes, 5126, "VEC3", vCount)

	jBytes := make([]byte, vCount*8)
	for i, j4 := range joints0 {
		binary.LittleEndian.PutUint16(jBytes[i*8+0:], j4[0])
		binary.LittleEndian.PutUint16(jBytes[i*8+2:], j4[1])
		binary.LittleEndian.PutUint16(jBytes[i*8+4:], j4[2])
		binary.LittleEndian.PutUint16(jBytes[i*8+6:], j4[3])
	}
	jAcc := addBuf(jBytes, 5123, "VEC4", vCount)

	wBytes := make([]byte, vCount*16)
	for i, w4 := range weights0 {
		binary.LittleEndian.PutUint32(wBytes[i*16+0:], math.Float32bits(w4[0]))
		binary.LittleEndian.PutUint32(wBytes[i*16+4:], math.Float32bits(w4[1]))
		binary.LittleEndian.PutUint32(wBytes[i*16+8:], math.Float32bits(w4[2]))
		binary.LittleEndian.PutUint32(wBytes[i*16+12:], math.Float32bits(w4[3]))
	}
	wAcc := addBuf(wBytes, 5126, "VEC4", vCount)

	ibmBytes := make([]byte, len(jointNames)*64)
	id := [16]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1}
	for i := range jointNames {
		for k := 0; k < 16; k++ {
			binary.LittleEndian.PutUint32(ibmBytes[i*64+k*4:], math.Float32bits(id[k]))
		}
	}
	ibmAcc := addBuf(ibmBytes, 5126, "MAT4", len(jointNames))

	nodes := make([]map[string]any, 0, len(jointNames)+1)
	skinJoints := make([]int, len(jointNames))
	for i, name := range jointNames {
		nd := map[string]any{"name": name, "translation": []float64{0, float64(i) * 0.25, 0}}
		if i+1 < len(jointNames) {
			nd["children"] = []int{i + 1}
		}
		nodes = append(nodes, nd)
		skinJoints[i] = i
	}
	meshNodeIdx := len(nodes)
	nodes = append(nodes, map[string]any{"name": "Mesh", "mesh": 0, "skin": 0})

	for bin.Len()%4 != 0 {
		bin.WriteByte(0)
	}

	root := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []map[string]any{{"nodes": []int{0, meshNodeIdx}}},
		"nodes":       nodes,
		"meshes":      []map[string]any{{"primitives": []map[string]any{{"attributes": map[string]any{"POSITION": posAcc, "JOINTS_0": jAcc, "WEIGHTS_0": wAcc}}}}},
		"skins":       []map[string]any{{"joints": skinJoints, "inverseBindMatrices": ibmAcc}},
		"bufferViews": bvs,
		"accessors":   accs,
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
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x46546C67))
	_ = binary.Write(&out, binary.LittleEndian, uint32(2))
	_ = binary.Write(&out, binary.LittleEndian, uint32(totalLen))
	_ = binary.Write(&out, binary.LittleEndian, uint32(len(jb)))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x4E4F534A))
	out.Write(jb)
	_ = binary.Write(&out, binary.LittleEndian, uint32(bin.Len()))
	_ = binary.Write(&out, binary.LittleEndian, uint32(0x004E4942))
	out.Write(bin.Bytes())
	return out.Bytes()
}
