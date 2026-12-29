package sceneclothedit1

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
)

// countingFS wraps an fs.FS and counts Open calls per path. NSGo Game loads a scene's models in parallel, so mu guards opens while a load runs.
type countingFS struct {
	base  fs.FS
	mu    sync.Mutex
	opens map[string]int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.mu.Lock()
	c.opens[name]++
	c.mu.Unlock()
	return c.base.Open(name)
}

// writeMinimalGLTF writes a tiny self-contained glTF 2.0 file with embedded data URI buffer.
func writeMinimalGLTF(t *testing.T, path string, mode int, withLight bool) {
	t.Helper()
	var buf []byte
	pts := [][3]float32{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}
	for _, p := range pts {
		for _, v := range p {
			var b [4]byte
			binary.LittleEndian.PutUint32(b[:], math.Float32bits(v))
			buf = append(buf, b[:]...)
		}
	}
	uri := "data:application/octet-stream;base64," + base64.StdEncoding.EncodeToString(buf)
	node := map[string]any{"name": "part", "mesh": 0}
	doc := map[string]any{
		"asset":       map[string]any{"version": "2.0"},
		"scene":       0,
		"scenes":      []any{map[string]any{"nodes": []int{0}}},
		"nodes":       []any{node},
		"meshes":      []any{map[string]any{"name": "m0", "primitives": []any{map[string]any{"mode": mode, "attributes": map[string]int{"POSITION": 0}}}}},
		"accessors":   []any{map[string]any{"bufferView": 0, "componentType": 5126, "count": 3, "type": "VEC3", "min": []float32{0, 0, 0}, "max": []float32{1, 1, 0}}},
		"bufferViews": []any{map[string]any{"buffer": 0, "byteOffset": 0, "byteLength": len(buf)}},
		"buffers":     []any{map[string]any{"byteLength": len(buf), "uri": uri}},
	}
	if withLight {
		doc["extensionsUsed"] = []string{"KHR_lights_punctual"}
		doc["extensions"] = map[string]any{
			"KHR_lights_punctual": map[string]any{
				"lights": []any{map[string]any{"type": "point", "color": []float32{1, 1, 1}, "intensity": 2}},
			},
		}
		node["extensions"] = map[string]any{
			"KHR_lights_punctual": map[string]any{"light": 0},
		}
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestModelDroppedContent covers #21: no warning for point/line primitives, which NSGo Game draws, unimported KHR_lights_punctual info, clean triangle glTF silent, and single open per path through Assets cache.
func TestModelDroppedContent(t *testing.T) {
	dir := t.TempDir()
	writeMinimalGLTF(t, filepath.Join(dir, "lines.gltf"), 1, false)
	writeMinimalGLTF(t, filepath.Join(dir, "lit.gltf"), 4, true)
	writeMinimalGLTF(t, filepath.Join(dir, "clean.gltf"), 4, false)

	sceneYAML := `version: 4
name: Models
layers:
  - name: main
    objects:
      - id: cam
        posZ: 4
        camera:
          current: true
      - id: sun
        rotX: -0.9
        light:
          kind: directional
      - id: wire
        model: lines.gltf
      - id: lamp_unimported
        model: lit.gltf
      - id: lamp_imported
        model: lit.gltf
        modelLights: true
      - id: plain
        model: clean.gltf
`
	scenePath := filepath.Join(dir, "models.scene.yaml")
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	cfs := &countingFS{base: os.DirFS(dir), opens: map[string]int{}}
	_, ds, err := Load(scenePath, scenecore2.LoadOptions{FS: cfs})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	byObj := map[string]diag.Diagnostic{}
	for _, d := range ds {
		if d.Code == diag.CodeModelDroppedContent {
			byObj[d.Object] = d
		}
	}
	// NSGo Game draws glTF points and lines, so a model of lines drops nothing.
	if d, ok := byObj["wire"]; ok {
		t.Errorf("a glTF of lines should not report dropped content, got %+v", d)
	}
	if d, ok := byObj["lamp_unimported"]; !ok || d.Severity != diag.Info || !strings.Contains(d.Message, "KHR_lights_punctual") || !strings.Contains(d.Fix, "modelLights: true") {
		t.Errorf("lamp_unimported diagnostic = %+v, want info mentioning KHR_lights_punctual and modelLights: true", d)
	}
	if d, ok := byObj["lamp_imported"]; ok {
		t.Errorf("lamp_imported with modelLights: true should not report dropped content, got %+v", d)
	}
	if d, ok := byObj["plain"]; ok {
		t.Errorf("clean triangle glTF should not report dropped content, got %+v", d)
	}
	// Verify checkModels reuses Assets.Model's cache and does not reopen any model file.
	opensAfterLoad := map[string]int{}
	for _, f := range []string{"lines.gltf", "lit.gltf", "clean.gltf"} {
		opensAfterLoad[f] = cfs.opens[f]
	}
	if opensAfterLoad["lit.gltf"] != opensAfterLoad["clean.gltf"] {
		t.Errorf("lit.gltf (used by 2 objects) opened %d times vs clean.gltf %d times", opensAfterLoad["lit.gltf"], opensAfterLoad["clean.gltf"])
	}
	if _, err := os.Stat(scenePath); err == nil {
		// Calling checkModels again must perform zero additional opens.
		s, _, err := Load(scenePath, scenecore2.LoadOptions{FS: cfs})
		if err != nil {
			t.Fatal(err)
		}
		before := cfs.opens["clean.gltf"]
		_ = s.checkModels()
		if after := cfs.opens["clean.gltf"]; after != before {
			t.Errorf("checkModels reopened clean.gltf (%d -> %d)", before, after)
		}
	}
}

// TestModelMaterialConverted checks that a model whose material is KHR_materials_pbrSpecularGlossiness, which the glTF loader converts to metallic-roughness, gets one info note, and a plain model none.
func TestModelMaterialConverted(t *testing.T) {
	dir := t.TempDir()
	writeMinimalGLTF(t, filepath.Join(dir, "clean.gltf"), 4, false)
	data, err := os.ReadFile(filepath.Join(dir, "clean.gltf"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	doc["extensionsUsed"] = []string{"KHR_materials_pbrSpecularGlossiness"}
	doc["materials"] = []any{map[string]any{"name": "old", "extensions": map[string]any{"KHR_materials_pbrSpecularGlossiness": map[string]any{"diffuseFactor": []float32{0.8, 0.2, 0.2, 1}, "glossinessFactor": 0.5}}}}
	doc["meshes"].([]any)[0].(map[string]any)["primitives"].([]any)[0].(map[string]any)["material"] = 0
	if data, err = json.Marshal(doc); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "specgloss.gltf"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	scenePath := filepath.Join(dir, "m.scene.yaml")
	if err := os.WriteFile(scenePath, []byte("version: 4\nname: Models\nlayers:\n  - name: main\n    objects:\n      - id: old\n        model: specgloss.gltf\n      - id: plain\n        model: clean.gltf\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ds, err := Load(scenePath, scenecore2.LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var got []diag.Diagnostic
	for _, d := range ds {
		if d.Code == diag.CodeModelConverted {
			got = append(got, d)
		}
	}
	if len(got) != 1 || got[0].Object != "old" || got[0].Severity != diag.Info || !strings.Contains(got[0].Message, "1 material from KHR_materials_pbrSpecularGlossiness") {
		t.Errorf("model-material-converted = %+v, want one info on old naming the extension", got)
	}
}
