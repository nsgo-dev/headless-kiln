// Package assetlinktest builds the small source model kiln link's tests link: a crate mesh with a lid_open morph target drawing Paint, a bolt mesh drawing Metal, and a rusty KHR_materials_variants variant that switches the crate to Rust.
package assetlinktest

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
)

// Source returns the crate as a binary glTF whose Metal material has roughness metalRoughness, so a test can change the source and see the change reach every link.
func Source(t testing.TB, metalRoughness float64) []byte {
	t.Helper()
	var bin []byte
	put := func(vs ...[3]float32) {
		for _, v := range vs {
			for _, c := range v {
				bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(c))
			}
		}
	}
	put([3]float32{0, 0, 0}, [3]float32{1, 0, 0}, [3]float32{0, 1, 0})
	put([3]float32{0, 0, 0}, [3]float32{0, 0, 0}, [3]float32{0, 0.5, 0})
	pbr := func(r, g, b, metal, rough float64) map[string]any {
		return map[string]any{"baseColorFactor": []float64{r, g, b, 1}, "metallicFactor": metal, "roughnessFactor": rough}
	}
	accessor := func(view int, lo, hi [3]float32) map[string]any {
		return map[string]any{"bufferView": view, "componentType": 5126, "count": 3, "type": "VEC3", "min": lo, "max": hi}
	}
	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0", "generator": "assetlinktest", "extras": map[string]any{"author": "test"}},
		"extensionsUsed": []string{"KHR_materials_variants"},
		"extensions":     map[string]any{"KHR_materials_variants": map[string]any{"variants": []any{map[string]any{"name": "rusty"}}}},
		"buffers":        []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": 36},
			map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 36},
		},
		"accessors": []any{
			accessor(0, [3]float32{0, 0, 0}, [3]float32{1, 1, 0}),
			accessor(1, [3]float32{0, 0, 0}, [3]float32{0, 0.5, 0}),
		},
		"materials": []any{
			map[string]any{"name": "Paint", "pbrMetallicRoughness": pbr(0.8, 0.1, 0.1, 0, 0.5)},
			map[string]any{"name": "Metal", "pbrMetallicRoughness": pbr(0.6, 0.6, 0.6, 1, metalRoughness)},
			map[string]any{"name": "Rust", "pbrMetallicRoughness": pbr(0.4, 0.2, 0.1, 0.2, 0.9)},
		},
		"meshes": []any{
			map[string]any{
				"name": "crate",
				"primitives": []any{map[string]any{
					"attributes": map[string]any{"POSITION": 0},
					"targets":    []any{map[string]any{"POSITION": 1}},
					"material":   0,
					"extensions": map[string]any{"KHR_materials_variants": map[string]any{"mappings": []any{map[string]any{"material": 2, "variants": []int{0}}}}},
				}},
				"extras": map[string]any{"targetNames": []string{"lid_open"}},
			},
			map[string]any{
				"name":       "bolt",
				"primitives": []any{map[string]any{"attributes": map[string]any{"POSITION": 0}, "material": 1}},
			},
		},
		"nodes": []any{
			map[string]any{"name": "crate", "mesh": 0},
			map[string]any{"name": "bolt", "mesh": 1, "translation": []float64{0.5, 1, 0}},
		},
		"scenes": []any{map[string]any{"nodes": []int{0, 1}}},
		"scene":  0,
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin)
}
