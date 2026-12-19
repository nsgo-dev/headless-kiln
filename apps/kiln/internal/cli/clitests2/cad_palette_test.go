package clitests2

import (
	"bytes"
	"image/color"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
)

func TestCADPaletteAtlas(t *testing.T) {
	dir := t.TempDir()
	in, out := filepath.Join(dir, "fittings.cad.yaml"), filepath.Join(dir, "fittings.glb")
	if err := os.WriteFile(in, []byte(clitest1.MaterialMergeCAD), 0644); err != nil {
		t.Fatal(err)
	}
	build := func() []byte {
		t.Helper()
		if code, stdout, stderr := clitest3.RunCLIForTest(t, "cad", "-ground", "-palette-atlas", "-o", out, in); code != clicore.ExitOK {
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
		body := strings.Replace(clitest1.MaterialMergeCAD, "roughness: 0.3", field, 1)
		if err := os.WriteFile(in, []byte(body), 0644); err != nil {
			t.Fatal(err)
		}
		if code, stdout, stderr := clitest3.RunCLIForTest(t, "cad", "-palette-atlas", "-o", filepath.Join(dir, "bad.glb"), in); code == clicore.ExitOK || !strings.Contains(stdout+stderr, "brass") {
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
		if code, _, _ := clitest3.RunCLIForTest(t, append(append([]string{"cad"}, args...), "-o", out, src)...); code != clicore.ExitUsage {
			t.Fatalf("invalid flags %v returned %d", args, code)
		}
	}
	bake := func(strength string) []byte {
		t.Helper()
		if code, stdout, stderr := clitest3.RunCLIForTest(t, "cad", "-palette-atlas", "-vertex-ao", strength, "-o", out, src); code != clicore.ExitOK {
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

func TestCADPaletteAdaptiveAO(t *testing.T) {
	dir := t.TempDir()
	src, out := filepath.Join(dir, "shade.cad.yaml"), filepath.Join(dir, "shade.glb")
	const shade = `version: 1
units: m
parts:
  - name: floor
    primitive: box
    size: [2, 0.1, 2]
  - name: canopy
    primitive: box
    size: [0.5, 0.1, 0.5]
    move: [0, 0.15, 0]
`
	if err := os.WriteFile(src, []byte(shade), 0644); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) (int, string, string) {
		return clitest3.RunCLIForTest(t, append([]string{"cad", "-json", "-palette-atlas", "-o", out, src}, args...)...)
	}
	for _, args := range [][]string{
		{"-ao-triangles", "81"}, {"-ao-distance", "0.3"},
		{"-vertex-ao", "1", "-ao-distance", "NaN"}, {"-vertex-ao", "1", "-ao-distance", "+Inf"},
		{"-vertex-ao", "1", "-ao-distance", "-1"}, {"-vertex-ao", "1", "-ao-triangles", "-1"},
		{"-vertex-ao", "1", "-ao-triangles", "23"},
	} {
		if code, _, _ := run(args...); code != clicore.ExitUsage {
			t.Fatalf("invalid flags %v returned %d", args, code)
		}
	}
	bake := func(distance string) ([]byte, clicore.CadResult) {
		t.Helper()
		code, stdout, stderr := run("-vertex-ao", "0.8", "-ao-distance", distance, "-ao-triangles", "81")
		if code != clicore.ExitOK {
			t.Fatalf("cad: %s %s", stdout, stderr)
		}
		var result clicore.CadResult
		clitest1.DecodeOne(t, stdout, &result)
		raw, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		return raw, result
	}
	if _, near := bake("0.01"); near.Triangles != 24 {
		t.Fatalf("unoccluded surface gained triangles: %d", near.Triangles)
	}
	raw, result := bake("0.32")
	if again, _ := bake("0.32"); !bytes.Equal(raw, again) {
		t.Fatal("nondeterministic refinement")
	}
	doc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatal(err)
	}
	p := doc.Meshes[0].Primitives[0]
	if n := len(p.Indices) / 3; n <= 24 || n > 81 || n != result.Triangles {
		t.Fatalf("triangles %d, reported %d", n, result.Triangles)
	}
	if n := len(p.Positions); n != result.Vertices || n != len(p.Normals) || n != len(p.TexCoords0) || n != len(p.TexCoords1) || n != len(p.Colors0) {
		t.Fatalf("inconsistent vertex streams for %d vertices", n)
	}
	shaded := false
	for i, v := range p.Positions {
		if v.X == 0 && v.Z == 0 && v.Y < .1 && p.Normals[i].Y > .99 && p.Colors0[i].X < .5 {
			shaded = true
		}
	}
	if !shaded {
		t.Fatal("missing contact shadow in the interior of the floor")
	}
	// Weld only positions so a hanging midpoint at a UV or normal seam fails this check.
	type edge struct{ a, b math3d.Vec3 }
	seen := map[edge]int{}
	for i := 0; i < len(p.Indices); i += 3 {
		tri := p.Indices[i : i+3]
		a, b, c := p.Positions[tri[0]], p.Positions[tri[1]], p.Positions[tri[2]]
		if b.Sub(a).Cross(c.Sub(a)).LenSq() == 0 {
			t.Fatal("degenerate face")
		}
		for k, j := range tri {
			seen[edge{p.Positions[j], p.Positions[tri[(k+1)%3]]}]++
		}
	}
	for e, n := range seen {
		if n != 1 || seen[edge{e.b, e.a}] != 1 {
			t.Fatalf("unpaired edge %v", e)
		}
	}
}
