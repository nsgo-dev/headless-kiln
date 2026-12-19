package texl

import (
	"bytes"
	"encoding/json"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit/clikittest"
	"github.com/nsgo-dev/nsgo-game/pkg/resource"
)

func TestTexLayerCLIWritesTextureSetAndMaterial(t *testing.T) {
	dir := t.TempDir()
	clikittest.WriteNRGBA(t, filepath.Join(dir, "paint.png"), clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 200, G: 40, B: 30, A: 255}))
	clikittest.WriteNRGBA(t, filepath.Join(dir, "mask.png"), clikittest.SolidNRGBA(16, 16, color.NRGBA{R: 255, G: 255, B: 255, A: 255}))
	spec := `version: 1
name: crate
alphaMode: cutout
alphaCutoff: 0.4
doubleSided: true
base:
  colorMap: paint.png
  roughness: 0.6
layers:
  - name: Rust Patch
    material: {color: '#5a3010', roughness: 0.9, emissive: '#ff4000', emissiveStrength: 3}
    mask: {file: mask.png, ramp: [0, 1]}
    opacity: 0.25
`
	specPath := filepath.Join(dir, "crate.texlayer.yaml")
	if err := os.WriteFile(specPath, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlayer", "-out-dir", out, "-masks", "-json", specPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("texlayer exit %d: %s %s", code, stderr.String(), stdout.String())
	}
	var doc texlayerResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("%v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Size != 16 || len(doc.Layers) != 1 || doc.Layers[0].Coverage != 0.25 || doc.EmissiveScale != 3 {
		t.Fatalf("report %+v", doc)
	}
	for _, f := range []string{"albedo.png", "normal.png", "orm.png", "height.png", "emissive.png", "mask-00-rust-patch.png", "crate.material.yaml"} {
		if _, err := os.Stat(filepath.Join(out, f)); err != nil {
			t.Fatalf("missing %s: %v", f, err)
		}
	}
	data, err := os.ReadFile(doc.Material)
	if err != nil {
		t.Fatal(err)
	}
	m, err := resource.ParseAs[*resource.Material](data)
	if err != nil {
		t.Fatalf("material does not load: %v\n%s", err, data)
	}
	if m.Alpha.Mode != "cutout" || m.Alpha.Cutoff == nil || *m.Alpha.Cutoff != 0.4 || !m.DoubleSided || m.ORMMap != "orm.png" || m.EmissiveMap == nil || *m.EmissiveMap.Strength != 3 {
		t.Fatalf("material %s", data)
	}
}

func TestTexLayerCLIRejectsUnknownKeys(t *testing.T) {
	dir := t.TempDir()
	specPath := filepath.Join(dir, "bad.yaml")
	if err := os.WriteFile(specPath, []byte("version: 1\nbase: {colour: '#ffffff'}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"texlayer", "-out-dir", filepath.Join(dir, "o"), specPath}, nil, &stdout, &stderr); code == ExitOK || !strings.Contains(stderr.String(), "colour") {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
}
