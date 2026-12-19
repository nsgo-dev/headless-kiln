package clitest3

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func WriteSocketTestGLB(t *testing.T, dir, name string, minP, maxP [3]float32, rigged bool) string {
	t.Helper()
	verts := [][3]float32{
		{minP[0], minP[1], minP[2]},
		{maxP[0], minP[1], minP[2]},
		{maxP[0], maxP[1], minP[2]},
		{minP[0], maxP[1], minP[2]},
		{minP[0], minP[1], maxP[2]},
		{maxP[0], minP[1], maxP[2]},
		{maxP[0], maxP[1], maxP[2]},
		{minP[0], maxP[1], maxP[2]},
	}
	indices := []uint16{0, 1, 2, 0, 2, 3, 4, 6, 5, 4, 7, 6}
	var bin []byte
	for _, v := range verts {
		for _, c := range v {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
		}
	}
	posLen := len(bin)
	idxOff := len(bin)
	for _, idx := range indices {
		bin = binary.LittleEndian.AppendUint16(bin, idx)
	}
	idxLen := len(bin) - idxOff
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}

	nodes := []map[string]any{{"name": "MeshNode", "mesh": 0}}
	sceneNodes := []int{0}
	doc := map[string]any{
		"asset": map[string]any{"version": "2.0"},
		"buffers": []map[string]any{
			{"byteLength": len(bin)},
		},
		"bufferViews": []map[string]any{
			{"buffer": 0, "byteOffset": 0, "byteLength": posLen, "target": 34962},
			{"buffer": 0, "byteOffset": idxOff, "byteLength": idxLen, "target": 34963},
		},
		"accessors": []map[string]any{
			{"bufferView": 0, "componentType": 5126, "count": len(verts), "type": "VEC3", "min": []float32{minP[0], minP[1], minP[2]}, "max": []float32{maxP[0], maxP[1], maxP[2]}},
			{"bufferView": 1, "componentType": 5123, "count": len(indices), "type": "SCALAR"},
		},
		"materials": []map[string]any{
			{"name": "Mat0", "pbrMetallicRoughness": map[string]any{"baseColorFactor": []float64{0.7, 0.7, 0.7, 1}}},
		},
		"meshes": []map[string]any{
			{"name": "MeshNode", "primitives": []map[string]any{{"attributes": map[string]int{"POSITION": 0}, "indices": 1, "material": 0}}},
		},
	}

	if rigged {
		nodes[0]["skin"] = 0
		nodes = append(nodes,
			map[string]any{"name": "Hips", "translation": []float64{0, 0.9, 0}, "children": []int{2, 7, 8}},
			map[string]any{"name": "Spine", "translation": []float64{0, 0.15, 0}, "children": []int{3}},
			map[string]any{"name": "Chest", "translation": []float64{0, 0.25, 0}, "children": []int{4, 5, 6}},
			map[string]any{"name": "Head", "translation": []float64{0, 0.25, 0}},
			map[string]any{"name": "LeftHand", "translation": []float64{0.55, 0, 0}},
			map[string]any{"name": "RightHand", "translation": []float64{-0.55, 0, 0}},
			map[string]any{"name": "LeftUpperLeg", "translation": []float64{0.1, -0.05, 0}, "children": []int{9}},
			map[string]any{"name": "RightUpperLeg", "translation": []float64{-0.1, -0.05, 0}, "children": []int{10}},
			map[string]any{"name": "LeftFoot", "translation": []float64{0, -0.85, 0}},
			map[string]any{"name": "RightFoot", "translation": []float64{0, -0.85, 0}},
		)
		sceneNodes = append(sceneNodes, 1)
		doc["skins"] = []map[string]any{
			{"name": "Skin0", "joints": []int{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}, "skeleton": 1},
		}
	}
	doc["nodes"] = nodes
	doc["scenes"] = []map[string]any{{"nodes": sceneNodes}}
	doc["scene"] = 0

	jb, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	jPad := (4 - len(jb)%4) % 4
	jLen := len(jb) + jPad
	total := 12 + 8 + jLen + 8 + len(bin)
	out := make([]byte, 0, total)
	out = binary.LittleEndian.AppendUint32(out, 0x46546C67)
	out = binary.LittleEndian.AppendUint32(out, 2)
	out = binary.LittleEndian.AppendUint32(out, uint32(total))
	out = binary.LittleEndian.AppendUint32(out, uint32(jLen))
	out = binary.LittleEndian.AppendUint32(out, 0x4E4F534A)
	out = append(out, jb...)
	for range jPad {
		out = append(out, 0x20)
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(bin)))
	out = binary.LittleEndian.AppendUint32(out, 0x004E4942)
	out = append(out, bin...)

	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, out, 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}
