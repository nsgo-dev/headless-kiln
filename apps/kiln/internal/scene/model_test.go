package scene

import (
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/diag"
)

// TestUnrenderedMaterialAndEnvLint covers #20: a 3D blend mode drawn as alpha blending is flagged once across objects, while drawn environment and material fields (autoExposure, multiply, vertexColors) and missing material files are not.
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
blend: overlay
vertexColors: true
`
	drawnMat := `type: material
version: 1
name: Drawn
baseColor: '#4080c0'
roughness: 0.4
metallic: 0.2
blend: multiply
vertexColors: true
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
	// Expect exactly one unrendered-field finding: blend: overlay, once across box_a and box_b.
	// Drawn fields (sky.rotation, adjustments, autoExposure, ssr, blend: multiply, vertexColors, shading/toon/cull/uv) and the missing material must not trigger it.
	if len(unrendered) != 1 {
		t.Fatalf("got %d unrendered-field diagnostics, want 1:\n%s", len(unrendered), dump(unrendered))
	}
	d := unrendered[0]
	if d.File != "materials/unrendered.material.yaml" || d.Field != "blend" {
		t.Errorf("finding at %s:%s, want materials/unrendered.material.yaml:blend", d.File, d.Field)
	}
	if d.Line == 0 || d.Column == 0 {
		t.Errorf("blend missing line/col: %+v", d)
	}
	if !strings.Contains(d.Message, `used by "box_a"`) || !strings.Contains(d.Message, `"overlay"`) {
		t.Errorf("material message %q does not name first user box_a and mode overlay", d.Message)
	}
}

// TestMaterialOverlayKeepsModelMaterialNames checks that an object laying a material file over its model's own materials with materialOverlay neither names those materials after the file nor reports the file's blend, which the overlay never draws, while an object whose file replaces its model's materials still gets both.
func TestMaterialOverlayKeepsModelMaterialNames(t *testing.T) {
	dir := t.TempDir()
	for name, data := range map[string]string{
		"materials/red.material.yaml":   "type: material\nversion: 1\nname: Red\nbaseColor: '#c8323c'\n",
		"materials/toon.material.yaml":  "type: material\nversion: 1\nname: Toon\nbaseColor: '#ff00ff'\nblend: overlay\nshading: toon\n",
		"materials/paint.material.yaml": "type: material\nversion: 1\nname: Paint\nbaseColor: '#4080c0'\n",
		"box.scene.yaml":                "version: 4\nname: Box\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n        material: materials/red.material.yaml\n",
	} {
		p := filepath.Join(dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	box, _, err := Load(filepath.Join(dir, "box.scene.yaml"), LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := ExportGLB(box.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "models"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "models", "box.glb"), glb, 0o644); err != nil {
		t.Fatal(err)
	}
	sceneYAML := `version: 4
name: Overlay
layers:
  - name: main
    objects:
      - id: overlaid
        model: models/box.glb
        material: materials/toon.material.yaml
        materialOverlay: true
      - id: replaced
        x: 2
        model: models/box.glb
        material: materials/paint.material.yaml
`
	scenePath := filepath.Join(dir, "scene.yaml")
	if err := os.WriteFile(scenePath, []byte(sceneYAML), 0o644); err != nil {
		t.Fatal(err)
	}
	sc, ds, err := Load(scenePath, LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.Code == diag.CodeUnrenderedField {
			t.Errorf("unexpected unrendered-field diagnostic for an overlay-only material: %+v", d)
		}
	}
	names := slices.Sorted(maps.Values(MaterialNames(sc)))
	if !slices.Equal(names, []string{"paint"}) {
		t.Errorf("MaterialNames = %v, want only the replacing file's [paint]", names)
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

// TestMissingLabelFont checks that a label3d whose font file is missing is reported as missing-asset at its font field, and only that object is left out.
func TestMissingLabelFont(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "font.scene.yaml")
	src := "version: 4\nname: Font\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera:\n          current: true\n      - id: box\n        mesh: box\n      - id: sign\n        label3d:\n          text: Hello\n          font: fonts/missing.ttf\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := Load(p, LoadOptions{})
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if s.Built == nil {
		t.Fatal("scene was not built without the label")
	}
	var found bool
	for _, d := range ds {
		if d.Code == diag.CodeMissingAsset {
			found = true
			if d.Object != "sign" || d.Line != 15 || !strings.Contains(d.Message, "fonts/missing.ttf") {
				t.Errorf("missing-asset = %+v, want object sign at line 15 naming fonts/missing.ttf", d)
			}
		}
	}
	if !found {
		t.Fatalf("no missing-asset diagnostic:\n%s", dump(ds))
	}
}

// TestMissingOBJTexture checks that an OBJ whose .mtl names a missing texture, or that names a missing .mtl, is reported as missing-asset naming the file that is missing and the file and line that name it.
func TestMissingOBJTexture(t *testing.T) {
	for _, tt := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"texture", map[string]string{"models/box.mtl": "newmtl m\nKd 1 1 1\nmap_Kd tex/missing.png\n"}, []string{`material library "models/box.mtl"`, "line 3", `"models/tex/missing.png"`}},
		{"mtllib", nil, []string{`material library "models/box.mtl"`, "mtllib"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			files := map[string]string{
				"models/box.obj": "mtllib box.mtl\nv 0 0 0\nv 1 0 0\nv 0 1 0\nvt 0 0\nvt 1 0\nvt 0 1\nusemtl m\nf 1/1 2/2 3/3\n",
				"s.scene.yaml":   "version: 4\nname: S\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera:\n          current: true\n      - id: thing\n        model: models/box.obj\n",
			}
			maps.Copy(files, tt.files)
			for name, body := range files {
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			_, ds, err := Load(filepath.Join(dir, "s.scene.yaml"), LoadOptions{})
			if err != nil {
				t.Fatalf("Load: %v", err)
			}
			i := slices.IndexFunc(ds, func(d diag.Diagnostic) bool { return d.Code == diag.CodeMissingAsset })
			if i < 0 {
				t.Fatalf("no missing-asset diagnostic:\n%s", dump(ds))
			}
			d := ds[i]
			if d.Object != "thing" || d.Line != 11 {
				t.Errorf("missing-asset at %q line %d, want thing line 11", d.Object, d.Line)
			}
			for _, w := range tt.want {
				if !strings.Contains(d.Message+" "+d.Fix, w) {
					t.Errorf("missing-asset %q (fix %q) does not contain %q", d.Message, d.Fix, w)
				}
			}
		})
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
	_, ds, err := Load(scenePath, LoadOptions{})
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
