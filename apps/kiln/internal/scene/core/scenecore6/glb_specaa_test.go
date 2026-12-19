package scenecore6

import (
	"encoding/json"
	"testing"
)

func TestGLBSpecularAAPairsConflicts(t *testing.T) {
	doc := map[string]json.RawMessage{
		"textures": json.RawMessage(`[{"source":0},{"source":1},{"source":2},{"source":3}]`),
		"materials": json.RawMessage(`[
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":0}},"normalTexture":{"index":1}},
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":0}},"normalTexture":{"index":2}},
			{"pbrMetallicRoughness":{"baseColorTexture":{"index":3},"metallicRoughnessTexture":{"index":3}},"normalTexture":{"index":1}},
			{"pbrMetallicRoughness":{"metallicRoughnessTexture":{"index":2,"extensions":{"KHR_texture_transform":{"scale":[2,2]}}}},"normalTexture":{"index":1}},
			{"normalTexture":{"index":1}}]`),
	}
	pairs, mats := GLBSpecularAAPairs(doc, 4)
	if len(pairs) != 0 {
		t.Fatalf("pairs %v, want none", pairs)
	}
	want := []string{
		"materials sharing its metallic-roughness image use different normal maps",
		"materials sharing its metallic-roughness image use different normal maps",
		"its metallic-roughness image is also sampled as baseColorTexture",
		"its normal and metallic-roughness textures use different UVs",
		"it has no metallic-roughness texture to carry the variance",
	}
	for i, m := range mats {
		if m.Reason != want[i] {
			t.Fatalf("material %d: %q, want %q", i, m.Reason, want[i])
		}
	}
}
