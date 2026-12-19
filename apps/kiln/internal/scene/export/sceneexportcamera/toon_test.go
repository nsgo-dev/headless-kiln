package sceneexportcamera

import (
	"encoding/binary"
	"encoding/json"
	"math"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
)

// toonTestGLB is a binary glTF of the JSON document js with an empty binary chunk.
func toonTestGLB(t *testing.T, js string) []byte {
	t.Helper()
	return scenecore1.PackGLB([]byte(js), []byte{0, 0, 0, 0})
}

func glbJSON(t *testing.T, glb []byte) map[string]json.RawMessage {
	t.Helper()
	n := int(binary.LittleEndian.Uint32(glb[12:16]))
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(glb[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	return doc
}

func TestWriteGLBToon(t *testing.T) {
	in := toonTestGLB(t, `{"asset":{"version":"2.0"},"extensionsUsed":["KHR_texture_transform"],"materials":[
		{"name":"hair","pbrMetallicRoughness":{"baseColorTexture":{"index":3,"texCoord":0}},"extras":{"note":"keep"}},
		{"name":"cloth"},
		{"name":"other","extras":{"note":"untouched"}}]}`)
	looks := map[string]scenefbx.ToonLook{
		"hair":  {Part: "hair", Toon: scenefbx.ToonBands{Bands: 2, Smoothness: 0.05, Threshold: 0.05, ShadowColor: "#a9b2dc", Rim: 0.2}, Outline: &scenefbx.ToonOutline{Color: "#2a404d", Width: 1.62}},
		"cloth": {Part: "cloth", Toon: scenefbx.ToonBands{Bands: 2, Threshold: -0.25}},
	}
	out, err := scenefbx.WriteGLBToon(in, looks)
	if err != nil {
		t.Fatal(err)
	}
	// Writing again changes nothing: the looks replace themselves and the extension is declared once.
	again, err := scenefbx.WriteGLBToon(out, looks)
	if err != nil {
		t.Fatal(err)
	}
	if string(again) != string(out) {
		t.Error("a second WriteGLBToon changed the file")
	}
	doc := glbJSON(t, out)
	var used []string
	_ = json.Unmarshal(doc["extensionsUsed"], &used)
	if len(used) != 2 || used[1] != scenefbx.ExtMToon {
		t.Errorf("extensionsUsed = %v", used)
	}
	var mats []struct {
		Name       string                     `json:"name"`
		Extras     map[string]json.RawMessage `json:"extras"`
		Extensions map[string]json.RawMessage `json:"extensions"`
	}
	if err := json.Unmarshal(doc["materials"], &mats); err != nil {
		t.Fatal(err)
	}
	if string(mats[0].Extras["note"]) != `"keep"` {
		t.Errorf("hair extras lost their note: %s", mats[0].Extras)
	}
	var hair scenefbx.ToonLook
	if err := json.Unmarshal(mats[0].Extras[scenefbx.ToonExtrasKey], &hair); err != nil || hair.Outline == nil || hair.Outline.Width != 1.62 || hair.Toon.ShadowColor != "#a9b2dc" {
		t.Errorf("hair look = %+v (%v)", hair, err)
	}
	var mt map[string]any
	if err := json.Unmarshal(mats[0].Extensions[scenefbx.ExtMToon], &mt); err != nil {
		t.Fatal(err)
	}
	if mt["specVersion"] != "1.0" || mt["outlineWidthMode"] != "screenCoordinates" || math.Abs(mt["outlineWidthFactor"].(float64)-1.62/1080) > 1e-6 {
		t.Errorf("hair MToon = %v", mt)
	}
	if tex, _ := mt["shadeMultiplyTexture"].(map[string]any); tex == nil || tex["index"] != 3.0 {
		t.Errorf("shadeMultiplyTexture = %v, want the base colour texture", mt["shadeMultiplyTexture"])
	}
	if mt["shadingShiftFactor"].(float64) != -0.05 {
		t.Errorf("shadingShiftFactor = %v, want -threshold", mt["shadingShiftFactor"])
	}
	var cloth map[string]any
	_ = json.Unmarshal(mats[1].Extensions[scenefbx.ExtMToon], &cloth)
	if cloth["outlineWidthMode"] != "none" || cloth["shadeMultiplyTexture"] != nil {
		t.Errorf("untextured cloth without an outline: MToon = %v", cloth)
	}
	if _, ok := mats[2].Extensions[scenefbx.ExtMToon]; ok || string(mats[2].Extras["note"]) != `"untouched"` || mats[2].Extras[scenefbx.ToonExtrasKey] != nil {
		t.Errorf("material without a look changed: %+v", mats[2])
	}
	// No look for any material leaves the bytes as they are.
	if same, err := scenefbx.WriteGLBToon(in, map[string]scenefbx.ToonLook{"nothing": {}}); err != nil || string(same) != string(in) {
		t.Errorf("unmatched looks rewrote the file (%v)", err)
	}
	if _, err := scenefbx.WriteGLBToon([]byte("not a glb"), looks); err == nil {
		t.Error("WriteGLBToon accepted a file that is not a glb")
	}
}
