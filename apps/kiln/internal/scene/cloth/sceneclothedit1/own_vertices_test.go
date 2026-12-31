package sceneclothedit1

import (
	"encoding/base64"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// TestLoadOwnsVertices loads a model whose two parts read the same accessors: the vertices of one part can be changed without changing the other's.
func TestLoadOwnsVertices(t *testing.T) {
	var buf []byte
	for _, v := range []float32{0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1, 0, 0, 1} {
		buf = binary.LittleEndian.AppendUint32(buf, math.Float32bits(v))
	}
	for _, i := range []uint32{0, 1, 2} {
		buf = binary.LittleEndian.AppendUint32(buf, i)
	}
	const prim = `{"attributes": {"POSITION": 0, "NORMAL": 1, "TEXCOORD_0": 2, "TEXCOORD_1": 2}, "indices": 3, "material": %d}`
	model := fmt.Sprintf(`{
  "asset": {"version": "2.0"}, "scene": 0, "scenes": [{"nodes": [0]}], "nodes": [{"mesh": 0}],
  "meshes": [{"primitives": [`+prim+`, `+prim+`]}],
  "materials": [{"name": "wall"}, {"name": "trim"}],
  "accessors": [
    {"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": [0, 0, 0], "max": [1, 1, 0]},
    {"bufferView": 1, "componentType": 5126, "count": 3, "type": "VEC3"},
    {"bufferView": 2, "componentType": 5126, "count": 3, "type": "VEC2"},
    {"bufferView": 3, "componentType": 5125, "count": 3, "type": "SCALAR"}],
  "bufferViews": [{"buffer": 0, "byteLength": 36}, {"buffer": 0, "byteOffset": 36, "byteLength": 36}, {"buffer": 0, "byteOffset": 72, "byteLength": 24}, {"buffer": 0, "byteOffset": 96, "byteLength": 12}],
  "buffers": [{"byteLength": %d, "uri": "data:application/octet-stream;base64,%s"}]
}`, 0, 1, len(buf), base64.StdEncoding.EncodeToString(buf))
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "two.gltf"), []byte(model), 0o644); err != nil {
		t.Fatal(err)
	}
	const scene = `version: 4
layers:
  - name: main
    objects:
      - id: two
        model: two.gltf
`
	sc, ds, err := LoadBytes(filepath.Join(dir, "two.scene.yaml"), []byte(scene), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("%v: %v", err, ds)
	}
	if len(sc.Built.Drawables) != 1 || len(sc.Built.Drawables[0].Parts) != 2 {
		t.Fatalf("built %d drawables, want one of two parts", len(sc.Built.Drawables))
	}
	a, b := &sc.Built.Drawables[0].Parts[0].Mesh, &sc.Built.Drawables[0].Parts[1].Mesh
	pos, normal, uv, uv2, index := b.Positions[1], b.Normals[1], b.UVs[1], b.UV2s[1], b.Indices[1]
	a.Positions[1].X, a.Normals[1].X, a.UVs[1].X, a.Indices[1] = 7, 7, 7, 0
	if b.Positions[1] != pos || b.Normals[1] != normal || b.UVs[1] != uv || b.Indices[1] != index {
		t.Errorf("changing the first part changed the second: position %v, normal %v, UV %v, index %d", b.Positions[1], b.Normals[1], b.UVs[1], b.Indices[1])
	}
	if a.UV2s[1] != uv2 {
		t.Errorf("changing TEXCOORD_0 changed TEXCOORD_1 to %v, want %v", a.UV2s[1], uv2)
	}
}
