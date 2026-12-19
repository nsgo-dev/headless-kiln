package sceneclothedit1

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore7"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore8"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
)

// pointerFixtureGLB is a textured triangle with a node clip, a point light, a spot light and a perspective camera.
func pointerFixtureGLB(t *testing.T) []byte {
	t.Helper()
	var bin []byte
	f32 := func(vs ...float32) (int, int) {
		for len(bin)%4 != 0 {
			bin = append(bin, 0)
		}
		off := len(bin)
		for _, v := range vs {
			bin = binary.LittleEndian.AppendUint32(bin, math.Float32bits(v))
		}
		return off, len(bin) - off
	}
	pos, posLen := f32(0, 0, 0, 1, 0, 0, 0, 1, 0)
	uv, uvLen := f32(0, 0, 1, 0, 0, 1)
	tim, timLen := f32(0, 1)
	tra, traLen := f32(0, 0, 0, 0, 1, 0)
	var img bytes.Buffer
	if err := png.Encode(&img, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	imgOff := len(bin)
	bin = append(bin, img.Bytes()...)
	for len(bin)%4 != 0 {
		bin = append(bin, 0)
	}
	doc := map[string]any{
		"asset":          map[string]any{"version": "2.0"},
		"extensionsUsed": []string{"KHR_lights_punctual"},
		"scene":          0,
		"scenes":         []any{map[string]any{"nodes": []int{0, 1, 2, 3}}},
		"nodes": []any{
			map[string]any{"name": "Body", "mesh": 0},
			map[string]any{"name": "Torch", "translation": []float32{0, 1, 0}, "extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 0}}},
			map[string]any{"name": "Spot", "extensions": map[string]any{"KHR_lights_punctual": map[string]any{"light": 1}}},
			map[string]any{"name": "Cam", "camera": 0},
		},
		"meshes": []any{map[string]any{"primitives": []any{map[string]any{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "material": 0}}}},
		"materials": []any{
			map[string]any{"name": "Rune", "emissiveFactor": []float32{1, 0.5, 0}, "pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": 0}}},
			map[string]any{"name": "Material.001", "alphaMode": "BLEND"},
		},
		"textures": []any{map[string]any{"source": 0, "sampler": 0}},
		"samplers": []any{map[string]any{}},
		"images":   []any{map[string]any{"bufferView": 4, "mimeType": "image/png"}},
		"extensions": map[string]any{"KHR_lights_punctual": map[string]any{"lights": []any{
			map[string]any{"type": "point", "intensity": 5, "color": []float32{1, 0.6, 0.2}},
			map[string]any{"type": "spot", "spot": map[string]any{"outerConeAngle": 0.6}},
		}}},
		"cameras": []any{map[string]any{"type": "perspective", "perspective": map[string]any{"yfov": 0.8, "znear": 0.1}}},
		"animations": []any{map[string]any{
			"name":     "Walk",
			"channels": []any{map[string]any{"sampler": 0, "target": map[string]any{"node": 0, "path": "translation"}}},
			"samplers": []any{map[string]any{"input": 2, "output": 3}},
		}},
		"buffers": []any{map[string]any{"byteLength": len(bin)}},
		"bufferViews": []any{
			map[string]any{"buffer": 0, "byteOffset": pos, "byteLength": posLen},
			map[string]any{"buffer": 0, "byteOffset": uv, "byteLength": uvLen},
			map[string]any{"buffer": 0, "byteOffset": tim, "byteLength": timLen},
			map[string]any{"buffer": 0, "byteOffset": tra, "byteLength": traLen},
			map[string]any{"buffer": 0, "byteOffset": imgOff, "byteLength": img.Len()},
		},
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
			map[string]any{"bufferView": 2, "componentType": 5126, "count": 2, "type": "SCALAR", "min": []float32{0}, "max": []float32{1}},
			map[string]any{"bufferView": 3, "componentType": 5126, "count": 2, "type": "VEC3"},
		},
	}
	js, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return scenecore1.PackGLB(js, bin)
}

// pointerChannel is a pointer channel read back from the raw JSON and BIN chunks.
type pointerChannel struct {
	clip, pointer, accType, interp string
	times, values                  []float32
}

// readPointerChannels checks the structure of every pointer channel of glb against the glTF and KHR_animation_pointer rules and returns them: the pointer resolves to a property of the right width, the input accessor is a FLOAT SCALAR with min and max, the output accessor matches the property's type and the input's count, and both lie inside the BIN chunk.
func readPointerChannels(t *testing.T, glb []byte) []pointerChannel {
	t.Helper()
	rawDoc, bin, err := scenecore3.UnpackGLB(glb)
	if err != nil {
		t.Fatal(err)
	}
	js, _ := json.Marshal(rawDoc)
	var doc map[string]any
	if err := json.Unmarshal(js, &doc); err != nil {
		t.Fatal(err)
	}
	used, _ := doc["extensionsUsed"].([]any)
	var out []pointerChannel
	accessors, _ := doc["accessors"].([]any)
	views, _ := doc["bufferViews"].([]any)
	read := func(ai int) (map[string]any, []float32) {
		acc := accessors[ai].(map[string]any)
		if acc["componentType"].(float64) != 5126 {
			t.Fatalf("accessor %d componentType %v", ai, acc["componentType"])
		}
		width := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[acc["type"].(string)]
		count := int(acc["count"].(float64))
		bv := views[int(acc["bufferView"].(float64))].(map[string]any)
		off, _ := bv["byteOffset"].(float64)
		if int(off)+count*width*4 > len(bin) || int(bv["byteLength"].(float64)) != count*width*4 {
			t.Fatalf("accessor %d does not fit its bufferView or the BIN chunk", ai)
		}
		vals := make([]float32, count*width)
		for i := range vals {
			vals[i] = math.Float32frombits(binary.LittleEndian.Uint32(bin[int(off)+4*i:]))
		}
		return acc, vals
	}
	for _, a := range doc["animations"].([]any) {
		anim := a.(map[string]any)
		samplers := anim["samplers"].([]any)
		for _, c := range anim["channels"].([]any) {
			ch := c.(map[string]any)
			target := ch["target"].(map[string]any)
			if target["path"] != "pointer" {
				continue
			}
			if _, hasNode := target["node"]; hasNode {
				t.Fatal("a pointer channel must not name a node")
			}
			if !containsAny(used, scenecore2.ExtAnimationPointer) {
				t.Fatal("extensionsUsed lacks KHR_animation_pointer")
			}
			ptr := target["extensions"].(map[string]any)[scenecore2.ExtAnimationPointer].(map[string]any)["pointer"].(string)
			var v any = doc
			for _, tok := range strings.Split(ptr, "/")[1:] {
				switch cur := v.(type) {
				case map[string]any:
					v = cur[tok]
				case []any:
					i, err := strconv.Atoi(tok)
					if err != nil || i >= len(cur) {
						t.Fatalf("pointer %s: bad index %q", ptr, tok)
					}
					v = cur[i]
				default:
					v = nil
				}
				if v == nil {
					t.Fatalf("pointer %s does not resolve at %q", ptr, tok)
				}
			}
			propWidth := 1
			if arr, ok := v.([]any); ok {
				propWidth = len(arr)
			}
			if strings.Contains(ptr, "/extensions/"+scenecore2.ExtTextureTransform+"/") && !containsAny(used, scenecore2.ExtTextureTransform) {
				t.Fatal("extensionsUsed lacks KHR_texture_transform")
			}
			s := samplers[int(ch["sampler"].(float64))].(map[string]any)
			inAcc, times := read(int(s["input"].(float64)))
			if inAcc["type"] != "SCALAR" || inAcc["min"] == nil || inAcc["max"] == nil {
				t.Fatalf("%s: input accessor %v", ptr, inAcc)
			}
			outAcc, values := read(int(s["output"].(float64)))
			outWidth := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[outAcc["type"].(string)]
			if outWidth != propWidth || len(values) != len(times)*outWidth {
				t.Fatalf("%s: output %s with %d values for %d keys, property width %d", ptr, outAcc["type"], len(values), len(times), propWidth)
			}
			interp, _ := s["interpolation"].(string)
			out = append(out, pointerChannel{clip: anim["name"].(string), pointer: ptr, accType: outAcc["type"].(string), interp: interp, times: times, values: values})
		}
	}
	return out
}

func containsAny(list []any, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// stripPointerChannels removes the pointer channels NSGo Game's parser refuses, so the rest of the file can be checked with it.
func stripPointerChannels(t *testing.T, glb []byte) []byte {
	t.Helper()
	ed, err := scenecore8.NewGLBEditor(glb)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range ed.Animations {
		var chans []map[string]json.RawMessage
		_ = json.Unmarshal(a["channels"], &chans)
		kept := chans[:0]
		for _, c := range chans {
			var tg struct {
				Path string `json:"path"`
			}
			_ = json.Unmarshal(c["target"], &tg)
			if tg.Path != "pointer" {
				kept = append(kept, c)
			}
		}
		a["channels"], _ = json.Marshal(kept)
	}
	out, err := ed.Pack()
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func mustTarget(t *testing.T, s string) scenecore2.PointerTarget {
	t.Helper()
	tg, err := scenecore7.ParsePointerTarget(s)
	if err != nil {
		t.Fatal(err)
	}
	return tg
}

func TestWritePointerAnimationGLB(t *testing.T) {
	src := pointerFixtureGLB(t)
	tracks := []scenecore4.PointerTrack{
		{Target: mustTarget(t, "material:Rune.emissiveFactor"), Interpolation: "LINEAR", Times: []float32{0, 0.5, 1}, Values: []float32{0, 0, 0, 1, 0.4, 0, 0, 0, 0}},
		{Target: mustTarget(t, "material:Rune.emissiveStrength"), Interpolation: "LINEAR", Times: []float32{0, 1}, Values: []float32{1, 6}},
		{Target: mustTarget(t, "material:Material.001.baseColorFactor"), Interpolation: "LINEAR", Times: []float32{0, 2}, Values: []float32{1, 1, 1, 1, 1, 1, 1, 0}},
		{Target: mustTarget(t, "material:Rune.roughnessFactor"), Interpolation: "STEP", Times: []float32{0, 1}, Values: []float32{0.2, 0.9}},
		{Target: mustTarget(t, "material:Rune.baseColorTexture.offset"), Interpolation: "LINEAR", Times: []float32{0, 4}, Values: []float32{0, 0, 1, 0}},
		{Target: mustTarget(t, "material:#0.baseColorTexture.rotation"), Interpolation: "LINEAR", Times: []float32{0, 4}, Values: []float32{0, 1.5}},
		{Target: mustTarget(t, "light:Torch.intensity"), Interpolation: "LINEAR", Times: []float32{0, 0.1, 0.2}, Values: []float32{5, 2, 6}},
		{Target: mustTarget(t, "light:Torch.color"), Interpolation: "LINEAR", Times: []float32{0, 1}, Values: []float32{1, 0.6, 0.2, 1, 0.3, 0.1}},
		{Target: mustTarget(t, "light:Spot.spot.outerConeAngle"), Interpolation: "LINEAR", Times: []float32{0, 1}, Values: []float32{0.6, 0.3}},
		{Target: mustTarget(t, "camera:Cam.yfov"), Interpolation: "LINEAR", Times: []float32{0, 3}, Values: []float32{0.8, 0.3}},
	}
	out, rep, err := scenecore8.WritePointerAnimationGLB(src, "fx", tracks)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.Created || len(rep.Channels) != len(tracks) {
		t.Fatalf("report %+v", rep)
	}
	wantAdded := []string{scenecore2.ExtAnimationPointer, scenecore2.ExtMaterialsEmissiveStrength, scenecore2.ExtTextureTransform}
	if !reflect.DeepEqual(rep.ExtensionsAdded, wantAdded) {
		t.Fatalf("extensions added %v, want %v", rep.ExtensionsAdded, wantAdded)
	}

	got := readPointerChannels(t, out)
	want := map[string]struct {
		accType string
		interp  string
		times   []float32
		values  []float32
	}{
		"/materials/0/emissiveFactor": {"VEC3", "LINEAR", tracks[0].Times, tracks[0].Values},
		"/materials/0/extensions/KHR_materials_emissive_strength/emissiveStrength":                     {"SCALAR", "LINEAR", tracks[1].Times, tracks[1].Values},
		"/materials/1/pbrMetallicRoughness/baseColorFactor":                                            {"VEC4", "LINEAR", tracks[2].Times, tracks[2].Values},
		"/materials/0/pbrMetallicRoughness/roughnessFactor":                                            {"SCALAR", "STEP", tracks[3].Times, tracks[3].Values},
		"/materials/0/pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/offset":   {"VEC2", "LINEAR", tracks[4].Times, tracks[4].Values},
		"/materials/0/pbrMetallicRoughness/baseColorTexture/extensions/KHR_texture_transform/rotation": {"SCALAR", "LINEAR", tracks[5].Times, tracks[5].Values},
		"/extensions/KHR_lights_punctual/lights/0/intensity":                                           {"SCALAR", "LINEAR", tracks[6].Times, tracks[6].Values},
		"/extensions/KHR_lights_punctual/lights/0/color":                                               {"VEC3", "LINEAR", tracks[7].Times, tracks[7].Values},
		"/extensions/KHR_lights_punctual/lights/1/spot/outerConeAngle":                                 {"SCALAR", "LINEAR", tracks[8].Times, tracks[8].Values},
		"/cameras/0/perspective/yfov":                                                                  {"SCALAR", "LINEAR", tracks[9].Times, tracks[9].Values},
	}
	if len(got) != len(want) {
		t.Fatalf("%d pointer channels, want %d", len(got), len(want))
	}
	for _, c := range got {
		w, ok := want[c.pointer]
		if !ok {
			t.Fatalf("unexpected pointer %s", c.pointer)
		}
		if c.clip != "fx" || c.accType != w.accType || c.interp != w.interp || !reflect.DeepEqual(c.times, w.times) || !reflect.DeepEqual(c.values, w.values) {
			t.Fatalf("%s: got %+v, want %+v", c.pointer, c, w)
		}
	}

	// The node clip and everything NSGo Game reads stay as they were.
	before, err := gltf.Load(src, nil)
	if err != nil {
		t.Fatal(err)
	}
	after, err := gltf.Load(stripPointerChannels(t, out), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(after.Animations) != 2 || !reflect.DeepEqual(before.Animations[0], after.Animations[0]) {
		t.Fatalf("node clip changed: %+v", after.Animations)
	}
	if !reflect.DeepEqual(before.Nodes, after.Nodes) || !reflect.DeepEqual(before.Meshes, after.Meshes) {
		t.Fatal("nodes or meshes changed")
	}
	// Added properties hold glTF's defaults, so the still model is unchanged.
	if es, err := after.Materials[0].EmissiveStrength(); err != nil || es != 1 || after.Materials[0].BaseColorTexture.Transform == nil {
		t.Fatalf("material 0: %+v", after.Materials[0])
	}

	// The same input gives the same bytes.
	again, _, err := scenecore8.WritePointerAnimationGLB(src, "fx", tracks)
	if err != nil || !bytes.Equal(again, out) {
		t.Fatalf("not deterministic (err %v)", err)
	}
}

func TestWritePointerAnimationGLBExistingClip(t *testing.T) {
	src := pointerFixtureGLB(t)
	strength := mustTarget(t, "material:Rune.emissiveStrength")
	out, rep, err := scenecore8.WritePointerAnimationGLB(src, "Walk", []scenecore4.PointerTrack{{Target: strength, Interpolation: "LINEAR", Times: []float32{0, 1}, Values: []float32{1, 2}}})
	if err != nil || rep.Created {
		t.Fatalf("err %v report %+v", err, rep)
	}
	// Writing the same pointer again replaces its channel rather than adding a second one.
	out, rep, err = scenecore8.WritePointerAnimationGLB(out, "Walk", []scenecore4.PointerTrack{{Target: strength, Interpolation: "STEP", Times: []float32{0, 0.5, 1}, Values: []float32{3, 4, 5}}})
	if err != nil || !rep.Channels[0].Replaced || len(rep.ExtensionsAdded) != 0 {
		t.Fatalf("err %v report %+v", err, rep)
	}
	got := readPointerChannels(t, out)
	if len(got) != 1 || got[0].clip != "Walk" || got[0].interp != "STEP" || !reflect.DeepEqual(got[0].values, []float32{3, 4, 5}) {
		t.Fatalf("channels %+v", got)
	}
	doc, err := gltf.Load(stripPointerChannels(t, out), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Animations) != 1 || len(doc.Animations[0].Channels) != 1 || doc.Animations[0].Channels[0].Path != gltf.PathTranslation {
		t.Fatalf("animations %+v", doc.Animations)
	}
}

func TestWritePointerAnimationGLBErrors(t *testing.T) {
	src := pointerFixtureGLB(t)
	cases := map[string]struct {
		target, want string
	}{
		"unknown material":  {"material:Nope.emissiveFactor", `no material named "Nope"`},
		"missing texture":   {"material:Material.001.emissiveTexture.offset", "has no emissiveTexture"},
		"not a light":       {"light:Body.intensity", "has no KHR_lights_punctual light"},
		"point is no spot":  {"light:Torch.spot.outerConeAngle", `needs "spot"`},
		"not a camera":      {"camera:Torch.yfov", "has no camera"},
		"infinite zfar":     {"camera:Cam.zfar", "no default"},
		"node out of range": {"camera:#9.yfov", "out of range"},
	}
	for name, c := range cases {
		tg := mustTarget(t, c.target)
		vals := make([]float32, tg.Width)
		_, _, err := scenecore8.WritePointerAnimationGLB(src, "fx", []scenecore4.PointerTrack{{Target: tg, Interpolation: "LINEAR", Times: []float32{0}, Values: vals}})
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err %v, want %q", name, err, c.want)
		}
	}
	for _, bad := range []string{"material:Rune.glow", "mesh:Body.weights", "material:.emissiveFactor", "Rune.emissiveFactor"} {
		if _, err := scenecore7.ParsePointerTarget(bad); err == nil {
			t.Errorf("ParsePointerTarget(%q) accepted", bad)
		}
	}
	if tg, err := scenecore7.ParsePointerTarget("material:Lava.v2.baseColorTexture.scale"); err != nil || tg.Name != "Lava.v2" || tg.Width != 2 {
		t.Fatalf("dotted name: %+v %v", tg, err)
	}
}

func TestWritePointerAnimationGLBWarnings(t *testing.T) {
	src := pointerFixtureGLB(t)
	_, rep, err := scenecore8.WritePointerAnimationGLB(src, "fx", []scenecore4.PointerTrack{
		{Target: mustTarget(t, "material:Rune.baseColorFactor"), Interpolation: "LINEAR", Times: []float32{0, 1}, Values: []float32{1, 1, 1, 1, 1, 1, 1, 0}},
		{Target: mustTarget(t, "material:Rune.alphaCutoff"), Interpolation: "LINEAR", Times: []float32{0}, Values: []float32{0.3}},
	})
	if err != nil || len(rep.Warnings) != 2 {
		t.Fatalf("err %v warnings %v", err, rep.Warnings)
	}
}
