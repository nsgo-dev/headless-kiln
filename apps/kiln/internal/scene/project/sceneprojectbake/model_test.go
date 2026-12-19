package sceneprojectbake

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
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
	_, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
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

// TestMissingLabelFont checks that a label3d whose font file is missing is reported as missing-asset at its font field, and only that object is left out.
func TestMissingLabelFont(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "font.scene.yaml")
	src := "version: 4\nname: Font\nlayers:\n  - name: main\n    objects:\n      - id: cam\n        posZ: 4\n        camera:\n          current: true\n      - id: box\n        mesh: box\n      - id: sign\n        label3d:\n          text: Hello\n          font: fonts/missing.ttf\n"
	if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	s, ds, err := sceneclothedit1.Load(p, scenecore2.LoadOptions{})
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
			_, ds, err := sceneclothedit1.Load(filepath.Join(dir, "s.scene.yaml"), scenecore2.LoadOptions{})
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
