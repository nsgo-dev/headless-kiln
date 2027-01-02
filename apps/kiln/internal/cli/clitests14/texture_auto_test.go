package clitests14

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
)

const autoCAD = `version: 1
materials:
  oak: {color: '#7a5230', roughness: 0.7}
  iron: {color: '#555a60', metallic: 1, roughness: 0.5}
  chrome: {color: '#c0c0c4', metallic: 1, roughness: 0.15}
  window_glass: {color: '#88aacc', roughness: 0.05}
parts:
  - {name: board, primitive: box, size: [0.2, 1, 0.03], pos: [0, 0.5, 0], material: oak}
  - {name: band, primitive: box, size: [0.22, 0.05, 0.05], pos: [0, 0.8, 0], material: iron}
  - {name: knob, primitive: box, size: [0.05, 0.05, 0.05], pos: [0, 0.6, 0.04], material: chrome}
  - {name: pane, primitive: box, size: [0.1, 0.1, 0.01], pos: [0.3, 0.5, 0], material: window_glass}
`

func TestTextureAuto(t *testing.T) {
	dir := t.TempDir()
	src, flat, out := filepath.Join(dir, "m.cad.yaml"), filepath.Join(dir, "m.glb"), filepath.Join(dir, "t.glb")
	if err := os.WriteFile(src, []byte(autoCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	if c, _, errOut := clitest3.RunCLIForTest(t, "cad", src, "-o", flat); c != 0 {
		t.Fatal(errOut)
	}
	run := func(to string) climesh.TextureResult {
		t.Helper()
		c, stdout, errOut := clitest3.RunCLIForTest(t, "texture", "-auto", flat, "-size", "128", "-o", to, "-json")
		if c != 0 {
			t.Fatal(stdout, errOut)
		}
		var res climesh.TextureResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		return res
	}
	res := run(out)
	got := map[string]string{}
	for _, s := range res.Surfaces {
		got[s.Material] = string(s.Surface)
	}
	if got["oak"] != "wood" || got["iron"] != "cast" || got["chrome"] != "polished" || got["window_glass"] != "plain" || res.Size != 128 {
		t.Errorf("surfaces %v at %d texels, want oak wood, iron cast, chrome polished and window_glass plain at 128", got, res.Size)
	}

	color := func(path string) map[string][4]float32 {
		sc, ds, _, err := clibakemaps.LoadBakeInput(path)
		if err != nil || len(ds) > 0 {
			t.Fatal(err, ds)
		}
		m := map[string][4]float32{}
		for _, d := range sc.Built.Drawables {
			for i := range d.Parts {
				p := &d.Parts[i]
				mat := &p.Material
				name := mat.Name
				if name == "" {
					name = p.SourceMaterialName()
				}
				textured := mat.BaseColorTexture != nil && mat.NormalTexture != nil && mat.MetallicRoughnessTexture != nil
				if path == out && textured == (name == "window_glass" || name == "chrome") {
					t.Errorf("%s: textured %v", name, textured)
				}
				if textured && len(p.Mesh.UVs) != len(p.Mesh.Positions) {
					t.Errorf("%s has no UVs", name)
				}
				m[name] = [4]float32{mat.BaseColor.X, mat.BaseColor.Y, mat.BaseColor.Z, mat.Metallic}
			}
		}
		return m
	}
	before, after := color(flat), color(out)
	for name, b := range before {
		a := after[name]
		if a[3] != b[3] {
			t.Errorf("%s: metallic factor %v, want %v kept", name, a[3], b[3])
		}
		// The factor makes up for the tile's mean, so it is brighter and keeps its hue.
		if a[0] < b[0]*0.999 || a[0] > b[0]*3 || math.Abs(float64(a[0]*b[2]-a[2]*b[0])) > 1e-4 {
			t.Errorf("%s: base colour factor %v from %v", name, a, b)
		}
	}

	// A skipped material's bytes stay as they are: its factors, its mesh and its lack of textures.
	kept := filepath.Join(dir, "kept.glb")
	if c, stdout, errOut := clitest3.RunCLIForTest(t, "texture", "-auto", flat, "-size", "128", "-skip", "iron,win*", "-as", "chrome=cast", "-o", kept); c != 0 || !strings.Contains(stdout, "iron: kept") || !strings.Contains(stdout, "chrome: cast") {
		t.Fatal(c, stdout, errOut)
	}
	is, was := primitive(t, kept, "iron"), primitive(t, flat, "iron")
	if !bytes.Equal(is, was) || len(is) == 0 {
		t.Error("a skipped material's primitive changed")
	}

	turned := filepath.Join(dir, "turned.glb")
	if c, stdout, errOut := clitest3.RunCLIForTest(t, "texture", "-auto", flat, "-size", "128", "-grain", "oak=across", "-o", turned); c != 0 {
		t.Fatal(c, stdout, errOut)
	}
	if bytes.Equal(primitive(t, turned, "oak"), primitive(t, out, "oak")) || !bytes.Equal(primitive(t, turned, "iron"), primitive(t, out, "iron")) {
		t.Error("-grain oak=across turns the oak and nothing else: it did not")
	}

	again := filepath.Join(dir, "again.glb")
	run(again)
	x, _ := os.ReadFile(out)
	y, _ := os.ReadFile(again)
	if len(x) == 0 || !bytes.Equal(x, y) {
		t.Error("two runs of -auto wrote different files")
	}
	// A model that has its textures already keeps them.
	c, stdout, errOut := clitest3.RunCLIForTest(t, "texture", "-auto", out, "-o", again)
	if c != 0 || strings.Contains(stdout, "wood") {
		t.Errorf("a textured model was textured again: %d %s%s", c, stdout, errOut)
	}

	for _, args := range [][]string{
		{"-auto"},
		{"-auto", flat, "-preset", "wood"},
		{"-auto", flat, "-size", "128x64"},
		{"-auto", flat, "-tile-size", "0"},
		{"-auto", flat, "-o", filepath.Join(dir, "maps")},
		{"-auto", flat, "-skip", "brass", "-strict"},
		{"-auto", flat, "-as", "iron"},
		{"-auto", flat, "-as", "iron=cheese"},
		{"-auto", flat, "-grain", "oak"},
		{"-auto", flat, "-grain", "oak=sideways"},
		{"-preset", "wood", "-grain", "oak=up"},
		{"-auto", flat, "-strength", "3"},
		{"-preset", "wood", "-skip", "iron"},
	} {
		if c, _, _ := clitest3.RunCLIForTest(t, append([]string{"texture"}, args...)...); c != 2 {
			t.Errorf("texture %v exits %d, want 2", args[1:], c)
		}
	}
}

// primitive returns the bytes a GLB has for the first primitive of a material: the material without its name's index, and each attribute's and the indices' data.
func primitive(t *testing.T, path, material string) []byte {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	n := binary.LittleEndian.Uint32(raw[12:])
	var doc struct {
		Accessors []struct {
			BufferView, ByteOffset, ComponentType, Count int
			Type                                         string
		}
		BufferViews []struct{ ByteOffset, ByteLength, ByteStride int }
		Materials   []json.RawMessage
		Meshes      []struct {
			Primitives []struct {
				Attributes        map[string]int
				Indices, Material int
			}
		}
	}
	if err := json.Unmarshal(raw[20:20+n], &doc); err != nil {
		t.Fatal(err)
	}
	bin := raw[28+n:]
	for _, m := range doc.Meshes {
		for _, p := range m.Primitives {
			if !bytes.Contains(doc.Materials[p.Material], []byte(`"`+material+`"`)) {
				continue
			}
			// Which number a texture has depends on the other materials.
			out := regexp.MustCompile(`"index":\d+`).ReplaceAll(doc.Materials[p.Material], nil)
			data := func(name string, i int) {
				a := doc.Accessors[i]
				v := doc.BufferViews[a.BufferView]
				size := map[string]int{"SCALAR": 1, "VEC2": 2, "VEC3": 3, "VEC4": 4}[a.Type] * map[int]int{5121: 1, 5123: 2, 5125: 4, 5126: 4}[a.ComponentType]
				out = append(out, name...)
				for k := range a.Count {
					at := v.ByteOffset + a.ByteOffset + k*max(v.ByteStride, size)
					out = append(out, bin[at:at+size]...)
				}
			}
			for _, name := range slices.Sorted(maps.Keys(p.Attributes)) {
				data(name, p.Attributes[name])
			}
			data("indices", p.Indices)
			return out
		}
	}
	t.Fatalf("%s has no primitive of %s", path, material)
	return nil
}

// TestUnsplitWords checks a command whose words the shell handed over as one argument.
func TestUnsplitWords(t *testing.T) {
	c, stdout, errOut := clitest3.RunCLIForTest(t, "clip quadruped", "-h")
	if c != 0 || !strings.Contains(stdout+errOut, "kiln clip") {
		t.Errorf(`kiln "clip quadruped" -h exits %d: %s%s`, c, stdout, errOut)
	}
	for _, args := range [][]string{{"gen", "mesh barrel", "-h"}, {"gen mesh barrel", "-h"}, {"gen mesh", "barrel", "-h"}} {
		if c, stdout, errOut := clitest3.RunCLIForTest(t, args...); c != 0 || !strings.Contains(stdout+errOut, "kiln gen mesh barrel") {
			t.Errorf("kiln %q exits %d: %s%s", args, c, stdout, errOut)
		}
	}
	if c, _, errOut := clitest3.RunCLIForTest(t, "no such", "-h"); c != 2 || !strings.Contains(errOut, `unknown command "no such"`) {
		t.Errorf(`kiln "no such" exits %d: %s`, c, errOut)
	}
}

// TestTextureAutoWear checks -wear writes one shared atlas and says what a texel of it covers, writes the same file each time, and takes no amount outside 0 to 1.
func TestTextureAutoWear(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "m.cad.yaml")
	if err := os.WriteFile(src, []byte(autoCAD), 0o644); err != nil {
		t.Fatal(err)
	}
	run := func(name string) ([]byte, climesh.TextureResult) {
		t.Helper()
		out := filepath.Join(dir, name)
		c, stdout, errOut := clitest3.RunCLIForTest(t, "texture", "-auto", src, "-wear", "0.4", "-size", "512", "-o", out, "-json")
		if c != 0 {
			t.Fatal(stdout, errOut)
		}
		var res climesh.TextureResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return raw, res
	}
	first, res := run("a.glb")
	if res.Size != 512 || res.TexelSize <= 0 || res.TexelSize > 0.01 {
		t.Errorf("an atlas of %d at %g m a texel, want 512 and under a centimetre", res.Size, res.TexelSize)
	}
	if again, _ := run("b.glb"); !bytes.Equal(first, again) {
		t.Error("two runs of -wear wrote different files")
	}
	if c, _, _ := clitest3.RunCLIForTest(t, "texture", "-auto", src, "-wear", "1.5"); c != 2 {
		t.Errorf("-wear 1.5 exits %d, want 2", c)
	}
}

// TestTextureLayerThin checks a masked layer that paints one value through a pattern which never gets near 1 is warned about, and a solid one is not.
func TestTextureLayerThin(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct {
		pattern string
		warns   bool
	}{{"fbm", true}, {"solid", false}, {"fbm, levels: [0.3, 0.5]", false}} {
		file := filepath.Join(dir, "t.texture.yaml")
		doc := "version: 1\nsize: 64\nlayers:\n  - {name: brick, pattern: bricks, output: mask}\n  - {name: moss, pattern: " + c.pattern + ", mask: brick, color: '#30502a'}\n"
		if err := os.WriteFile(file, []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
		code, stdout, errOut := clitest3.RunCLIForTest(t, "texture", file, "-o", filepath.Join(dir, "out"), "-json")
		if code != 0 {
			t.Fatal(stdout, errOut)
		}
		if got := strings.Contains(stdout, "texture-layer-thin"); got != c.warns {
			t.Errorf("pattern %s: warned %v, want %v: %s", c.pattern, got, c.warns, stdout)
		}
	}
}
