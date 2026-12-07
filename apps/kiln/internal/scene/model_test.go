package scene

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestUnrenderedMaterialAndEnvLint covers #20: unrendered environment fields, material-file fields, deduplication across objects, disabled flags, drawn-only materials, and broken material files.
func TestUnrenderedMaterialAndEnvLint(t *testing.T) {
	dir := t.TempDir()
	matDir := filepath.Join(dir, "materials")
	if err := os.MkdirAll(matDir, 0o755); err != nil {
		t.Fatal(err)
	}
	unrenderedMat := `type: material
version: 1
name: Unrendered
baseColor: '#c8323c'
blend: multiply
vertexColors: true
`
	drawnMat := `type: material
version: 1
name: Drawn
baseColor: '#4080c0'
roughness: 0.4
metallic: 0.2
shading: toon
toon:
  bands: 3
cull: front
uv:
  scale: [2, 2]
`
	if err := os.WriteFile(filepath.Join(matDir, "unrendered.material.yaml"), []byte(unrenderedMat), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(matDir, "drawn.material.yaml"), []byte(drawnMat), 0o644); err != nil {
		t.Fatal(err)
	}
	sceneYAML := `version: 4
name: Unrendered
environment:
  sky:
    kind: gradient
    rotation: [0, 1.2, 0]
  adjustments:
    contrast: 1.4
  autoExposure:
    minEV: -2
    maxEV: 2
  ssr:
    maxSteps: 16
layers:
  - name: main
    objects:
      - id: cam
        "y": 1
        posZ: 3
        camera:
          fov: 40
          current: true
      - id: sun
        "y": 3
        rotX: -0.9
        light:
          kind: directional
      - id: box_a
        mesh: box
        material: materials/unrendered.material.yaml
      - id: box_b
        x: 2
        mesh: box
        material: materials/unrendered.material.yaml
      - id: box_drawn
        x: -2
        mesh: box
        material: materials/drawn.material.yaml
      - id: box_missing
        x: 4
        mesh: box
        material: materials/missing.material.yaml
`
	scenePath := filepath.Join(dir, "scene.yaml")
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ds, err := Load(scenePath, LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	var unrendered []diag.Diagnostic
	for _, d := range ds {
		if d.Code == diag.CodeUnrenderedField {
			unrendered = append(unrendered, d)
		}
	}
	// Expect exactly 3 unrendered-field findings: autoExposure, blend (once), vertexColors (once).
	// Drawn fields (sky.rotation, adjustments, ssr, shading/toon/cull/uv) and missing material must NOT trigger unrendered-field.
	if len(unrendered) != 3 {
		t.Fatalf("got %d unrendered-field diagnostics, want 3:\n%s", len(unrendered), dump(unrendered))
	}
	var gotKeys []string
	for _, d := range unrendered {
		gotKeys = append(gotKeys, filepath.Base(d.File)+":"+d.Field)
		if d.Line == 0 || d.Column == 0 {
			t.Errorf("%s missing line/col: %+v", d.Field, d)
		}
		if strings.HasSuffix(d.File, "unrendered.material.yaml") {
			if d.File != "materials/unrendered.material.yaml" {
				t.Errorf("material File = %q, want materials/unrendered.material.yaml", d.File)
			}
			if !strings.Contains(d.Message, `used by "box_a"`) {
				t.Errorf("material message %q does not name first user box_a", d.Message)
			}
		}
	}
	wantKeys := []string{"scene.yaml:environment.autoExposure", "unrendered.material.yaml:blend", "unrendered.material.yaml:vertexColors"}
	slices.Sort(gotKeys)
	slices.Sort(wantKeys)
	if !slices.Equal(gotKeys, wantKeys) {
		t.Errorf("unrendered keys = %v, want %v", gotKeys, wantKeys)
	}

	// Disabled autoExposure must produce no finding.
	disabledYAML := strings.Replace(sceneYAML, "  autoExposure:\n    minEV: -2\n    maxEV: 2", "  autoExposure:\n    enabled: false\n    minEV: -2\n    maxEV: 2", 1)
	disabledPath := filepath.Join(dir, "disabled.scene.yaml")
	if err := os.WriteFile(disabledPath, []byte(disabledYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	_, dds, err := Load(disabledPath, LoadOptions{})
	if err != nil {
		t.Fatalf("Load disabled: %v", err)
	}
	for _, d := range dds {
		if d.Code == diag.CodeUnrenderedField && d.Field == "environment.autoExposure" {
			t.Errorf("disabled autoExposure reported: %s", d)
		}
	}
}

// TestSpotShadowLimitFour checks that up to 4 shadowed spot lights are accepted without extra-shadow-light and a 5th triggers it.
func TestSpotShadowLimitFour(t *testing.T) {
	dir := t.TempDir()
	var b strings.Builder
	b.WriteString("version: 4\nname: Spots\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 5\n        camera:\n          current: true\n      - id: box\n        mesh: box\n")
	for i := 1; i <= 5; i++ {
		b.WriteString("      - id: spot" + string(rune('0'+i)) + "\n        y: 3\n        light:\n          kind: spot\n          shadows: true\n")
	}
	p := filepath.Join(dir, "spots.scene.yaml")
	if err := os.WriteFile(p, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := Load(p, LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	var extra []string
	for _, d := range ds {
		if d.Code == diag.CodeExtraShadowLight {
			extra = append(extra, d.Object)
		}
	}
	if !slices.Equal(extra, []string{"spot5"}) {
		t.Errorf("extra-shadow-light on %v, want [spot5]", extra)
	}
	rep, _ := Inspect(s, InspectOptions{Width: 64, Height: 36})
	active := 0
	for _, l := range rep.Lights {
		if l.Kind == "spot" && l.ShadowActive {
			active++
		}
	}
	if active != 4 {
		t.Errorf("active shadowed spot lights = %d, want 4", active)
	}
}

// countingFS wraps an fs.FS and counts Open calls per path.
type countingFS struct {
	base  fs.FS
	opens map[string]int
}

func (c *countingFS) Open(name string) (fs.File, error) {
	c.opens[name]++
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

// TestModelDroppedContent covers #21: point/line primitives warning, unimported KHR_lights_punctual info, clean triangle glTF silent, and single open per path through Assets cache.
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
	_, ds, err := Load(scenePath, LoadOptions{FS: cfs})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	byObj := map[string]diag.Diagnostic{}
	for _, d := range ds {
		if d.Code == diag.CodeModelDroppedContent {
			byObj[d.Object] = d
		}
	}
	if d, ok := byObj["wire"]; !ok || d.Severity != diag.Warning || !strings.Contains(d.Message, "point/line") || !strings.Contains(d.Message, "draws nothing") || d.Stage != diag.StageBuild {
		t.Errorf("wire diagnostic = %+v, want warning mentioning point/line and draws nothing", d)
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
		s, _, err := Load(scenePath, LoadOptions{FS: cfs})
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
