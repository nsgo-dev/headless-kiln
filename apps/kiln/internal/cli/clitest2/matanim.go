package clitest2

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"os"
	"testing"
)

// matanimTestGLB writes a triangle with material Rune, a point light on node Torch, a camera on node Cam and a node clip Idle.
func MatanimTestGLB(t *testing.T, path string) {
	t.Helper()
	var bin []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 0, 0, 0, 0, 0.5, 0} {
		bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
	}
	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0"},
		"extensionsUsed": []string{"KHR_lights_punctual"},
		"scene":          0,
		"scenes":         []any{map[string]any{"nodes": []int{0, 1, 2}}},
		"nodes": []any{
			map[string]any{"name": "Body", "mesh": 0},
			map[string]any{"name": "Torch", "extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}},
			map[string]any{"name": "Cam", "camera": 0},
		},
		"meshes":     []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0}, "material": 0}}}},
		"materials":  []any{map[string]any{"name": "Rune", "emissiveFactor": []float32{1, 0.5, 0}}},
		"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{map[string]any{"type": "point", "intensity": 5}}}},
		"cameras":    []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 0.8, "znear": 0.1}}},
		"animations": []any{map[string]any{
			"name":     "Idle",
			"channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
			"samplers": []any{map[string]any{"input": 1, "output": 2}},
		}},
		"buffers":     []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36}, map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 8}, map[string]any{"buffer": 0, "byteOffset": 44, "byteLength": 24}},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	for len(js)%4 != 0 {
		js = append(js, ' ')
	}
	var glb []byte
	glb = binary.LittleEndian.AppendUint32(glb, 0x46546C67)
	glb = binary.LittleEndian.AppendUint32(glb, 2)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(12+8+len(js)+8+len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(js)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x4E4F534A)
	glb = append(glb, js...)
	glb = binary.LittleEndian.AppendUint32(glb, uint32(len(bin)))
	glb = binary.LittleEndian.AppendUint32(glb, 0x004E4942)
	glb = append(glb, bin...)
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}
