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
