package clitests11

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeSwatchTestGLB(t *testing.T, dir string) string {
	t.Helper()

	mats := []scenemodel.Material{
		{
			Name:      "red_wood",
			BaseColor: math3d.Vec4{X: 0.6, Y: 0.1, Z: 0.05, W: 1},
			Metallic:  0.0,
			Roughness: 0.85,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "gold_metal",
			BaseColor: math3d.Vec4{X: 0.95, Y: 0.72, Z: 0.15, W: 1},
			Metallic:  1.0,
			Roughness: 0.15,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "cyan_crystal",
			BaseColor: math3d.Vec4{X: 0.05, Y: 0.85, Z: 0.95, W: 1},
			Metallic:  0.1,
			Roughness: 0.2,
			Emissive:  math3d.Vec3{X: 0.0, Y: 0.8, Z: 1.0},
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
		{
			Name:      "rough_stone",
			BaseColor: math3d.Vec4{X: 0.35, Y: 0.35, Z: 0.38, W: 1},
			Metallic:  0.0,
			Roughness: 0.95,
			IOR:       1.5,
			AlphaMode: render3d.AlphaOpaque,
		},
	}

	parts := make([]scenemodel.Part, len(mats))
	for i, m := range mats {
		x0 := float32(i) * 2.0
		parts[i] = scenemodel.Part{
			MeshID:     uint32(i + 1),
			MaterialID: uint32(i + 1),
			Material:   m,
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{
					{X: x0, Y: 0, Z: 0},
					{X: x0 + 1, Y: 0, Z: 0},
					{X: x0 + 0.5, Y: 1, Z: 0},
				},
				Normals: []math3d.Vec3{
					{Z: 1}, {Z: 1}, {Z: 1},
				},
				Indices: []uint32{0, 1, 2},
			},
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("asset")
	node.SetParent(root, false)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"asset": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "asset",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(mats),
	}

	data, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	inPath := filepath.Join(dir, "multi_mat.glb")
	if err := os.WriteFile(inPath, data, 0o644); err != nil {
		t.Fatalf("write input GLB: %v", err)
	}
	return inPath
}

func TestSwatchCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := writeSwatchTestGLB(t, dir)
	outPath := filepath.Join(dir, "baked.glb")
	palPath := filepath.Join(dir, "palette.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"swatch", inPath,
		"-cell-size", "8",
		"-pack-pbr",
		"-palette-out", palPath,
		"-o", outPath,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, want 0; stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res clirestored.SwatchResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal json: %v\nraw=%s", err, stdout.String())
	}
	if !res.OK {
		t.Fatalf("expected ok=true, got error=%q", res.Error)
	}
	if res.Command != "swatch" {
		t.Fatalf("command = %q, want swatch", res.Command)
	}
	if res.MaterialsBefore != 4 || res.MaterialsAfter != 1 {
		t.Fatalf("materials = %d -> %d, want 4 -> 1", res.MaterialsBefore, res.MaterialsAfter)
	}
	if res.PrimitivesBefore != 4 || res.PrimitivesAfter != 1 {
		t.Fatalf("primitives = %d -> %d, want 4 -> 1", res.PrimitivesBefore, res.PrimitivesAfter)
	}
	if !res.HasMetallicRoughnessMap || !res.HasEmissiveMap {
		t.Fatalf("maps mr=%t emissive=%t, want true/true", res.HasMetallicRoughnessMap, res.HasEmissiveMap)
	}
	if res.PaletteOut != palPath {
		t.Fatalf("paletteOut = %q, want %q", res.PaletteOut, palPath)
	}

	// Verify output GLB loads cleanly with 1 material and 1 primitive.
	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	doc, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(doc.Materials) != 1 || len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) != 1 {
		t.Fatalf("loaded mats=%d meshes=%d prims=%d, want 1/1/1",
			len(doc.Materials), len(doc.Meshes), len(doc.Meshes[0].Primitives))
	}

	// Verify exported palette PNG decodes cleanly.
	palBytes, err := os.ReadFile(palPath)
	if err != nil {
		t.Fatalf("read palette PNG: %v", err)
	}
	palImg, err := png.Decode(bytes.NewReader(palBytes))
	if err != nil {
		t.Fatalf("png.Decode palette: %v", err)
	}
	if palImg.Bounds().Dx() != 16 || palImg.Bounds().Dy() != 16 {
		t.Fatalf("palette PNG = %dx%d, want 16x16", palImg.Bounds().Dx(), palImg.Bounds().Dy())
	}

	// Text output mode with -pack-pbr=false.
	outText := filepath.Join(dir, "baked_nopbr.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"swatch", inPath,
		"-cell-size", "4",
		"-pack-pbr=false",
		"-o", outText,
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("text mode exit %d, want 0; stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mats 4->1") {
		t.Fatalf("unexpected text summary: %q", stdout.String())
	}
}

func TestSwatchCLIInvalidFlags(t *testing.T) {
	dir := t.TempDir()
	inPath := writeSwatchTestGLB(t, dir)
	outPath := filepath.Join(dir, "out.glb")

	cases := []struct {
		name string
		args []string
	}{
		{"no_args", []string{"swatch", "-o", outPath}},
		{"missing_o", []string{"swatch", inPath}},
		{"bad_o_ext", []string{"swatch", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"bad_cell_size", []string{"swatch", inPath, "-cell-size", "0", "-o", outPath}},
		{"bad_palette_ext", []string{"swatch", inPath, "-palette-out", filepath.Join(dir, "pal.jpg"), "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := cliassetgraph.Run(tc.args, strings.NewReader(""), &stdout, &stderr)
			if code != clicore.ExitUsage {
				t.Fatalf("exit %d, want ExitUsage (%d); stderr=%s", code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}

func TestSwatchCLIWarnsOfLostTextures(t *testing.T) {
	dir := t.TempDir()
	crate, textured := filepath.Join(dir, "crate.glb"), filepath.Join(dir, "textured.glb")
	run := func(args ...string) clirestored.SwatchResult {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitOK {
			t.Fatalf("kiln %s: exit %d\n%s%s", strings.Join(args, " "), code, stdout.String(), stderr.String())
		}
		var res clirestored.SwatchResult
		if args[0] == "swatch" {
			if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
		}
		return res
	}
	run("gen", "mesh", "crate", "-o", crate)
	run("texture", "-preset", "wood", "-size", "64", "-o", textured, crate)

	res := run("swatch", "-json", "-o", filepath.Join(dir, "out.glb"), textured)
	if len(res.Diagnostics) == 0 {
		t.Fatal("no warning of the lost textures")
	}
	for _, d := range res.Diagnostics {
		if d.Code != diag.CodeSwatchTextureFlattened || d.Severity != diag.Warning || !strings.Contains(d.Message, "base colour map") || !strings.Contains(d.Message, "normal map") || !strings.Contains(d.Fix, "kiln atlas") {
			t.Errorf("diagnostic %+v", d)
		}
	}

	res = run("swatch", "-json", "-o", filepath.Join(dir, "flat.glb"), writeSwatchTestGLB(t, dir))
	if len(res.Diagnostics) != 0 {
		t.Errorf("flat materials give %+v", res.Diagnostics)
	}
}
