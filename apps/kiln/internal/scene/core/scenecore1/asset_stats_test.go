package scenecore1

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/sceneformat"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// TestTextureName loads images named and unnamed, some shaped like the label NSGo Game gives a loaded texture, and checks that TextureName and an exported GLB give each the name it has in the file, and that a texture Kiln renamed or made keeps its Name.
func TestTextureName(t *testing.T) {
	names := []string{"FaceDecals_baseColor", "tide-healer-mesh_baseColor (toon)", "image 1 (front)", "", "image 2", "a (b) c", "(", "wood.png"}
	uri := func(mime string, data []byte) string {
		return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
	}
	var pos []byte // three positions, then three UVs
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1} {
		pos = binary.LittleEndian.AppendUint32(pos, math.Float32bits(v))
	}
	var images, textures, materials, prims []any
	for i, name := range names {
		img := image.NewNRGBA(image.Rect(0, 0, 1, 1))
		img.SetNRGBA(0, 0, color.NRGBA{R: uint8(10 * i), A: 255})
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			t.Fatal(err)
		}
		im := map[string]any{"uri": uri("image/png", buf.Bytes())}
		if name != "" {
			im["name"] = name
		}
		images = append(images, im)
		textures = append(textures, map[string]any{"source": i})
		materials = append(materials, map[string]any{"pbrMetallicRoughness": map[string]any{"baseColorTexture": map[string]any{"index": i}}})
		prims = append(prims, map[string]any{"attributes": map[string]int{"POSITION": 0, "TEXCOORD_0": 1}, "material": i})
	}
	js, err := json.Marshal(map[string]any{
		"asset": map[string]any{"version": "2.0"}, "scene": 0,
		"scenes": []any{map[string]any{"nodes": []int{0}}},
		"nodes":  []any{map[string]any{"name": "tri", "mesh": 0}},
		"meshes": []any{map[string]any{"primitives": prims}},
		"images": images, "textures": textures, "materials": materials,
		"accessors": []any{
			map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []int{0, 0, 0}, "max": []int{1, 1, 0}},
			map[string]any{"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC2"},
		},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteLength": 36}, map[string]any{"buffer": 0, "byteOffset": 36, "byteLength": 24}},
		"buffers":     []any{map[string]any{"byteLength": len(pos), "uri": uri("application/octet-stream", pos)}},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc := &sceneformat.SceneDoc{Version: sceneformat.CurrentVersion, Layers: []sceneformat.LayerDoc{{Name: "world", Objects: []sceneformat.ObjectDoc{{ID: "tri", Model: "tri.gltf"}}}}}
	b, err := scenemodel.Build(doc, scene3d.NewScene().Root(), scenemodel.NewAssets(fstest.MapFS{"tri.gltf": {Data: js}}))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Drawables) != 1 || len(b.Drawables[0].Parts) != len(names) {
		t.Fatalf("built %d drawables", len(b.Drawables))
	}
	for i, p := range b.Drawables[0].Parts {
		if got := TextureName(p.Material.BaseColorTexture); got != names[i] {
			t.Errorf("image %d (Name %q): TextureName %q, want %q", i, p.Material.BaseColorTexture.Name, got, names[i])
		}
	}
	var out bytes.Buffer
	if err := scenemodel.ExportGLB(b, &out, scenemodel.ExportOptions{}); err != nil {
		t.Fatal(err)
	}
	got, err := gltf.Load(out.Bytes(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Images) != len(names) {
		t.Fatalf("exported %d images, want %d", len(got.Images), len(names))
	}
	for i, im := range got.Images {
		if im.Name != names[i] {
			t.Errorf("exported image %d is named %q, want %q", i, im.Name, names[i])
		}
	}

	renamed := *b.Drawables[0].Parts[0].Material.BaseColorTexture
	for _, name := range []string{"hair", "hair (image 4 (x))", "image x (y)", "image 7 (unbalanced", "image 0 (other)", ""} {
		renamed.Name = name
		if got := TextureName(&renamed); got != name {
			t.Errorf("renamed %q: TextureName %q", name, got)
		}
		if got := TextureName(&scenemodel.Texture{Name: name}); got != name {
			t.Errorf("made %q: TextureName %q", name, got)
		}
	}
}
