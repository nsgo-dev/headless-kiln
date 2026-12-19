package clitests12

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
)

func TestUVPackPinAndTile(t *testing.T) {
	spinScene := filepath.Join("testdata", "spin.scene.yaml")
	dir := t.TempDir()
	code, stdout, stderr := clitest1.RunCapture(t, "uv", spinScene, "-pack", "-pin-object", "ground", "-udim-tile", "1002", "-o", filepath.Join(dir, "pinned.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -pack -pin-object: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.Packed || doc.PinnedIslands != 1 || !slices.Equal(doc.UDIMTiles, []int{1002}) {
		t.Errorf("unexpected doc: packed %v, pinned %d, tiles %v", doc.Packed, doc.PinnedIslands, doc.UDIMTiles)
	}
	if got := doc.Objects["crate"].UDIMTiles; !slices.Equal(got, []int{1002}) {
		t.Errorf("crate tiles %v, want [1002]", got)
	}
	if got := doc.Objects["ground"]; !slices.Equal(got.UDIMTiles, []int{1001}) || got.Coverage < 0.99 {
		t.Errorf("pinned ground moved: %+v", got)
	}
	for _, args := range [][]string{
		{"uv", spinScene, "-udim-tile", "1002"},
		{"uv", spinScene, "-pack", "-udim-tile", "1000"},
		{"uv", spinScene, "-pack", "-udim-tile", "1002", "-udim", "2"},
		{"uv", spinScene, "-pin-object", "ground"},
		{"uv", spinScene, "-pack", "-pin-material", "red", "-project", "box"},
		{"uv", spinScene, "-pack", "-pin-object", "ground", "-flip-u"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}

// TestUVPackPinMaterialFile pins a part whose material file has no name by the file's path, the name an exported .glb gives the material.
func TestUVPackPinMaterialFile(t *testing.T) {
	dir := t.TempDir()
	clitest2.WriteFile(t, filepath.Join(dir, "plain.material.yaml"), "type: material\nversion: 1\nbaseColor: '#808080'\n")
	clitest2.WriteFile(t, filepath.Join(dir, "pin.scene.yaml"), `version: 4
layers:
  - name: main
    objects:
      - id: ground
        scaleX: 4
        scaleZ: 4
        mesh: plane
        material: plain.material.yaml
      - id: crate
        "y": 1
        mesh: box
`)
	code, stdout, stderr := clitest1.RunCapture(t, "uv", filepath.Join(dir, "pin.scene.yaml"), "-pack", "-pin-material", "plain.material.yaml", "-udim-tile", "1002", "-o", filepath.Join(dir, "pinned.glb"), "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln uv -pack -pin-material: exit %d, stderr=%s", code, stderr)
	}
	var doc cliuv.UvResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.PinnedIslands != 1 {
		t.Errorf("pinned islands %d, want 1", doc.PinnedIslands)
	}
}
