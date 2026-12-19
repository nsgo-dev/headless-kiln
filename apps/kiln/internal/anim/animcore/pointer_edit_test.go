package animcore

import (
	"encoding/json"
	"testing"
)

func TestPointerTargetExists(t *testing.T) {
	doc := map[string]json.RawMessage{
		"materials":  json.RawMessage(`[{"name":"a"}]`),
		"extensions": json.RawMessage(`{"KHR_lights_punctual":{"lights":[{"intensity":1}]}}`),
	}
	for ptr, want := range map[string]bool{
		"/materials/0/emissiveFactor":                       true,
		"/materials/0/pbrMetallicRoughness/baseColorFactor": true,
		"/materials/1/emissiveFactor":                       false,
		"/extensions/KHR_lights_punctual/lights/0/color":    true,
		"/extensions/KHR_lights_punctual/lights/2/color":    false,
		"/cameras/0/perspective/yfov":                       false,
	} {
		if got := pointerTargetExists(doc, ptr); got != want {
			t.Errorf("%s: %v, want %v", ptr, got, want)
		}
	}
}
