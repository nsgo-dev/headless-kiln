package cli

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
)

func TestCADPaletteAtlas(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "fittings.cad.yaml"), filepath.Join(dir, "fittings.glb")
	if err := os.WriteFile(in, []byte(materialMergeCAD), 0644); err != nil {
		t.Fatal(err)
	}
	build := func() []byte {
		t.Helper()
		if code, stdout, stderr := runCLIForTest(t, "cad", "-ground", "-palette-atlas", "-o", out, in); code != ExitOK {
			t.Fatalf("cad exit %d: %s %s", code, stdout, stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	b := build()
	if !bytes.Equal(b, build()) {
		t.Fatal("non-deterministic output")
	}
	doc, err := gltf.Load(b, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 || len(doc.Materials) != 1 || len(doc.Images) != 2 {
		t.Fatal("expected one primitive, one material and two images")
	}
	prim := doc.Meshes[0].Primitives[0]
	mat := doc.Materials[prim.Material]
	if len(prim.TexCoords0) != len(prim.Positions) || mat.BaseColorTexture == nil || mat.MetallicRoughnessTexture == nil {
		t.Fatal("missing UVs or packed textures")
	}
	albedo, err := doc.DecodeImage(doc.Textures[mat.BaseColorTexture.TextureIndex].Source)
	if err != nil {
		t.Fatal(err)
	}
	orm, err := doc.DecodeImage(doc.Textures[mat.MetallicRoughnessTexture.TextureIndex].Source)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[color.NRGBA]bool{}
	for _, uv := range prim.TexCoords0 {
		x, y := int(uv.X*float32(albedo.Bounds().Dx())), int(uv.Y*float32(albedo.Bounds().Dy()))
		c := color.NRGBAModel.Convert(albedo.At(x, y)).(color.NRGBA)
		mr := color.NRGBAModel.Convert(orm.At(x, y)).(color.NRGBA)
		seen[c] = true
		switch c {
		case color.NRGBA{212, 162, 62, 255}:
			if mr.G < 76 || mr.G > 77 || mr.B < 229 || mr.B > 230 {
				t.Fatalf("brass ORM = %v", mr)
			}
		case color.NRGBA{90, 58, 34, 255}:
			if mr.G != 204 || mr.B != 0 {
				t.Fatalf("leather ORM = %v", mr)
			}
		default:
			t.Fatalf("unexpected swatch %v", c)
		}
	}
	if len(seen) != 2 {
		t.Fatal("lost a material")
	}
}

func TestCADPaletteRefusesLoss(t *testing.T) {
	dir := t.TempDir()
	in := filepath.Join(dir, "fittings.cad.yaml")
	for _, field := range []string{"alpha: 0.5", "clearcoat: 0.5", "emissive: '#ffffff'", "transmission: 0.3"} {
		body := strings.Replace(materialMergeCAD, "roughness: 0.3", field, 1)
		if err := os.WriteFile(in, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := runCLIForTest(t, "cad", "-palette-atlas", "-o", filepath.Join(dir, "bad.glb"), in); code == ExitOK || !strings.Contains(stdout+stderr, "brass") {
			t.Fatalf("%s: %d %s %s", field, code, stdout, stderr)
		}
	}
}

func TestCADPaletteVertexAO(t *testing.T) {
	dir := t.TempDir()
	src, out := filepath.Join(dir, "cove.cad.yaml"), filepath.Join(dir, "cove.glb")
	const cove = `version: 1
units: m
parts:
  - name: shelf
    primitive: box
    size: [0.4, 0.1, 0.4]
  - name: roof
    primitive: box
    size: [1, 0.1, 1]
    move: [0, 0.12, 0]
`
	if err := os.WriteFile(src, []byte(cove), 0644); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-vertex-ao", "1"}, {"-palette-atlas", "-vertex-ao", "NaN"}, {"-palette-atlas", "-vertex-ao", "1.1"}, {"-palette-atlas", "-vertex-ao", "-0.1"}} {
		if code, _, _ := runCLIForTest(t, append(append([]string{"cad"}, args...), "-o", out, src)...); code != ExitUsage {
			t.Fatalf("invalid flags %v returned %d", args, code)
		}
	}
	bake := func(strength string) []byte {
		t.Helper()
		if code, stdout, stderr := runCLIForTest(t, "cad", "-palette-atlas", "-vertex-ao", strength, "-o", out, src); code != ExitOK {
			t.Fatalf("cad: %s %s", stdout, stderr)
		}
		b, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	raw := bake("0.65")
	if !bytes.Equal(raw, bake("0.65")) {
		t.Fatal("nondeterministic vertex occlusion")
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != len(prim.Positions) {
		t.Fatal("missing vertex colors")
	}
	low, high := float32(1), float32(0)
	for _, c := range prim.Colors0 {
		if c.W != 1 || c.X != c.Y || c.Y != c.Z || c.X < .349 || c.X > 1 {
			t.Fatalf("bad AO %v", c)
		}
		low, high = min(low, c.X), max(high, c.X)
	}
	if low > .55 || high < .99 {
		t.Fatalf("sheltered and exposed vertices: %v..%v", low, high)
	}
	plain, err := gltf.Load(bake("0"), nil)
	if err != nil || len(plain.Meshes[0].Primitives[0].Colors0) != 0 {
		t.Fatalf("unexpected default colors: %v", err)
	}
}
