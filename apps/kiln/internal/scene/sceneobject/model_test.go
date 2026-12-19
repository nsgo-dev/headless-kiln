package sceneobject

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothedit1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenecore2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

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
	box, _, err := sceneclothedit1.Load(filepath.Join(dir, "box.scene.yaml"), scenecore2.LoadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	glb, _, err := sceneexportglb.ExportGLB(box.Built, nil)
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
	sc, ds, err := sceneclothedit1.Load(scenePath, scenecore2.LoadOptions{})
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
