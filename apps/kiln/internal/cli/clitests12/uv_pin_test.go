package clitests12

import (
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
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

// TestUVPackChannelAndKeepScale covers what kiln uv -pack took over from kiln meshuvpack: -pack -channel 1 packs TEXCOORD_1 alone, after a -copy-uv 0:1 in the same run, and -keep-scale keeps the islands' relative UV sizes instead of equalising their texel density, while -channel 0 packs as plain -pack does.
func TestUVPackChannelAndKeepScale(t *testing.T) {
	dir := t.TempDir()
	scene := filepath.Join(dir, "two.scene.yaml")
	clitest2.WriteFile(t, scene, `version: 4
layers:
  - name: main
    objects:
      - id: ground
        scaleX: 4
        scaleZ: 4
        mesh: plane
      - id: crate
        "y": 1
        mesh: box
`)
	run := func(in string, args ...string) cliuv.UvResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, append(append([]string{"uv", in}, args...), "-json")...)
		if code != clicore.ExitOK {
			t.Fatalf("kiln uv %v: exit %d, stderr=%s", args, code, stderr)
		}
		var doc cliuv.UvResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc
	}
	load := func(path string) []gltf.Primitive {
		t.Helper()
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		doc, err := gltf.Load(data, nil)
		if err != nil {
			t.Fatal(err)
		}
		var prims []gltf.Primitive
		for _, m := range doc.Meshes {
			prims = append(prims, m.Primitives...)
		}
		return prims
	}
	ratio := func(doc cliuv.UvResult) float64 {
		return doc.Objects["ground"].TexelDensity / doc.Objects["crate"].TexelDensity
	}

	packedPath := filepath.Join(dir, "packed.glb")
	packed := run(scene, "-pack", "-o", packedPath)
	channel0Path := filepath.Join(dir, "channel0.glb")
	run(scene, "-pack", "-channel", "0", "-o", channel0Path)
	a, errA := os.ReadFile(packedPath)
	b, errB := os.ReadFile(channel0Path)
	if errA != nil || errB != nil {
		t.Fatal(errA, errB)
	}
	if !slices.Equal(a, b) {
		t.Error("uv -pack -channel 0 wrote other bytes than uv -pack")
	}
	if r := ratio(packed); math.Abs(r-1) > 0.05 {
		t.Errorf("uv -pack texel density ground/crate = %v, want 1", r)
	}
	original := ratio(run(scene))
	if r := ratio(run(scene, "-pack", "-keep-scale", "-o", filepath.Join(dir, "keep.glb"))); math.Abs(r-original) > 0.02*original || math.Abs(r-1) < 0.2 {
		t.Errorf("uv -pack -keep-scale texel density ground/crate = %v, want the unpacked %v", r, original)
	}

	withUV2 := filepath.Join(dir, "uv2.glb")
	run(scene, "-copy-uv", "0:1", "-o", withUV2)
	uv1Packed := filepath.Join(dir, "uv1-packed.glb")
	if doc := run(withUV2, "-pack", "-channel", "1", "-o", uv1Packed); !doc.Packed || doc.Channel != 1 {
		t.Errorf("uv -pack -channel 1: packed %v, channel %d", doc.Packed, doc.Channel)
	}
	oneRun := filepath.Join(dir, "one-run.glb")
	if doc := run(scene, "-copy-uv", "0:1", "-pack", "-channel", "1", "-o", oneRun); doc.ChannelOp != "copy:0:1" {
		t.Errorf("uv -copy-uv 0:1 -pack -channel 1: channel op %q", doc.ChannelOp)
	}
	before := load(withUV2)
	for _, path := range []string{uv1Packed, oneRun} {
		after := load(path)
		if len(after) != len(before) {
			t.Fatalf("%s has %d primitives, want %d", path, len(after), len(before))
		}
		moved := false
		for i := range after {
			if !slices.Equal(after[i].TexCoords0, before[i].TexCoords0) {
				t.Errorf("%s: primitive %d TEXCOORD_0 changed", path, i)
			}
			if len(after[i].TexCoords1) != len(after[i].TexCoords0) {
				t.Fatalf("%s: primitive %d has %d TEXCOORD_1, want %d", path, i, len(after[i].TexCoords1), len(after[i].TexCoords0))
			}
			for _, uv := range after[i].TexCoords1 {
				if uv.X < 0 || uv.X > 1 || uv.Y < 0 || uv.Y > 1 {
					t.Fatalf("%s: primitive %d TEXCOORD_1 %v outside [0,1]", path, i, uv)
				}
			}
			moved = moved || !slices.Equal(after[i].TexCoords1, before[i].TexCoords1)
		}
		if !moved {
			t.Errorf("%s: TEXCOORD_1 was not repacked", path)
		}
	}

	if code, _, stderr := clitest1.RunCapture(t, "uv", scene, "-pack", "-channel", "1", "-o", filepath.Join(dir, "none.glb")); code != clicore.ExitFailed || !strings.Contains(stderr, "UV2s") {
		t.Errorf("uv -pack -channel 1 without UV2s: exit %d, stderr=%s", code, stderr)
	}
	for _, args := range [][]string{
		{"uv", scene, "-keep-scale"},
		{"uv", scene, "-pack", "-keep-scale", "-texel-density", "100"},
		{"uv", scene, "-pack", "-keep-scale", "-merge-overlapping"},
		{"uv", scene, "-pack", "-channel", "1", "-project", "box"},
		{"uv", scene, "-pack", "-channel", "1", "-copy-uv", "1:0"},
	} {
		if code, _, _ := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want ExitUsage", args, code)
		}
	}
}
