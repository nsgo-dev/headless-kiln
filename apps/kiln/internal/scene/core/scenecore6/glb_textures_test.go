package scenecore6

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestGLBImageRolesClearcoatNormal(t *testing.T) {
	doc := map[string]json.RawMessage{
		"textures": json.RawMessage(`[{"source":0},{"source":1},{"source":2},{"source":3}]`),
		"materials": json.RawMessage(`[
			{"pbrMetallicRoughness":{"baseColorTexture":{"index":0}},"normalTexture":{"index":1},
			 "extensions":{"KHR_materials_clearcoat":{"clearcoatFactor":1,"clearcoatTexture":{"index":3},"clearcoatNormalTexture":{"index":2}}}}
		]`),
	}
	got := GlbImageRoles(doc, 4)
	want := []string{"baseColor", "normal", "normal", "other"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("roles = %v, want %v", got, want)
	}
}
