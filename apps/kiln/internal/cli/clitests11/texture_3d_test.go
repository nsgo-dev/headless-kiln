package clitests11

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clibakemaps"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportmtlx"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTestUVCubeGLB(t *testing.T, path string) {
	t.Helper()
	type face struct {
		n        math3d.Vec3
		verts    [4]math3d.Vec3
		col, row int
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{n: math3d.Vec3{Y: 1}, verts: [4]math3d.Vec3{v3(-0.5, 0.5, 0.5), v3(0.5, 0.5, 0.5), v3(0.5, 0.5, -0.5), v3(-0.5, 0.5, -0.5)}, col: 0, row: 0},
		{n: math3d.Vec3{Y: -1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(0.5, -0.5, -0.5), v3(0.5, -0.5, 0.5), v3(-0.5, -0.5, 0.5)}, col: 1, row: 0},
		{n: math3d.Vec3{Z: 1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, 0.5), v3(0.5, -0.5, 0.5), v3(0.5, 0.5, 0.5), v3(-0.5, 0.5, 0.5)}, col: 2, row: 0},
		{n: math3d.Vec3{Z: -1}, verts: [4]math3d.Vec3{v3(0.5, -0.5, -0.5), v3(-0.5, -0.5, -0.5), v3(-0.5, 0.5, -0.5), v3(0.5, 0.5, -0.5)}, col: 0, row: 1},
		{n: math3d.Vec3{X: 1}, verts: [4]math3d.Vec3{v3(0.5, -0.5, 0.5), v3(0.5, -0.5, -0.5), v3(0.5, 0.5, -0.5), v3(0.5, 0.5, 0.5)}, col: 1, row: 1},
		{n: math3d.Vec3{X: -1}, verts: [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(-0.5, -0.5, 0.5), v3(-0.5, 0.5, 0.5), v3(-0.5, 0.5, -0.5)}, col: 2, row: 1},
	}
	var m render3d.Mesh
	cellW, cellH, pad := float32(1.0/3.0), float32(0.5), float32(0.04)
	for _, f := range faces {
		base := uint32(len(m.Positions))
		u0, u1 := float32(f.col)*cellW+pad, float32(f.col+1)*cellW-pad
		v0, v1 := float32(f.row)*cellH+pad, float32(f.row+1)*cellH-pad
		uvs := [4]math3d.Vec2{{X: u0, Y: v0}, {X: u1, Y: v0}, {X: u1, Y: v1}, {X: u0, Y: v1}}
		for k := range 4 {
			m.Positions = append(m.Positions, f.verts[k])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[k])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	root := scene3d.NewNode("main")
	obj := scene3d.NewNode("cube")
	_ = root.AddChild(obj)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": obj},
		Drawables: []*scenemodel.Drawable{{
			Node:   obj,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:     m,
				Material: scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write glb: %v", err)
	}
}

func TestTextureBake3DSmartMaterialAndApplyTo(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "cube.glb")
	outDir := filepath.Join(dir, "mossy_out")
	outGLB := filepath.Join(dir, "cube_mossy.glb")
	writeTestUVCubeGLB(t, inGLB)

	code, out, errOut := clitest3.RunCLIForTest(t,
		"texture",
		"-bake-3d", inGLB,
		"-smart-material", "mossy-stone",
		"-size", "128",
		"-margin", "4",
		"-seed", "9",
		"-o", outDir,
		"-apply-to", outGLB,
		"-json",
	)
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture -bake-3d failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, out)
	}
	if !tr.OK || tr.SmartMaterial != "mossy-stone" || tr.Size != 128 || tr.Margin != 4 || tr.UVCoverage <= 0 {
		t.Fatalf("unexpected textureResult: %+v", tr)
	}
	for _, fname := range []string{"basecolor.png", "normal.png", "orm.png", "material.yaml"} {
		if _, err := os.Stat(filepath.Join(outDir, fname)); err != nil {
			t.Fatalf("expected %s in %s: %v", fname, outDir, err)
		}
	}
	if tr.File != outGLB || tr.Bytes == 0 {
		t.Fatalf("expected applied GLB at %s, got file=%q bytes=%d", outGLB, tr.File, tr.Bytes)
	}
	sc, _, _, err := clibakemaps.LoadBakeInput(outGLB)
	if err != nil || sc == nil || sc.Built == nil || len(sc.Built.Drawables) == 0 {
		t.Fatalf("reload applied GLB failed: err=%v", err)
	}
	mat := sc.Built.Drawables[0].Parts[0].Material
	if mat.BaseColorTexture == nil || mat.NormalTexture == nil || mat.MetallicRoughnessTexture == nil {
		t.Fatalf("applied GLB missing baked PBR textures: base=%v norm=%v orm=%v",
			mat.BaseColorTexture != nil, mat.NormalTexture != nil, mat.MetallicRoughnessTexture != nil)
	}
}

func TestTextureBake3DTextureYAML(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "cube.glb")
	writeTestUVCubeGLB(t, inGLB)

	specPath := filepath.Join(dir, "granite.texture.yaml")
	specYAML := `version: 1
name: granite
color: '#5a5a5a'
roughness: 0.8
layers:
  - pattern: voronoi
    period: 6
    color: ['#3a3a3a', '#8c8c8c']
    height: 0.35
`
	if err := os.WriteFile(specPath, []byte(specYAML), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "granite_3d")
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", specPath, "-bake-3d", inGLB, "-size", "128", "-o", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture spec -bake-3d failed (exit %d): stdout=%s stderr=%s", code, out, errOut)
	}
	var tr climesh.TextureResult
	if err := json.Unmarshal([]byte(out), &tr); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !tr.OK || tr.Texture != specPath || tr.Bake3D != inGLB || tr.Size != 128 {
		t.Fatalf("unexpected result: %+v", tr)
	}
	for _, fname := range []string{"basecolor.png", "normal.png", "orm.png", "material.yaml"} {
		if _, err := os.Stat(filepath.Join(outDir, fname)); err != nil {
			t.Fatalf("expected %s: %v", fname, err)
		}
	}
}

func TestTextureBake3DValidation(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "cube.glb")
	writeTestUVCubeGLB(t, inGLB)

	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-smart-material", "worn-metal"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for -smart-material without -bake-3d, got %d", code)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-bake-3d", inGLB, "-smart-material", "nonexistent"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for unknown smart material, got %d", code)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-bake-3d", inGLB, "-smart-material", "worn-metal", "-apply-to", "bad.obj"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for non-.glb -apply-to, got %d", code)
	}
	if code, _, _ := clitest3.RunCLIForTest(t, "texture", "-bake-3d", inGLB, "-size", "128x256"); code != clicore.ExitUsage {
		t.Fatalf("expected ExitUsage for non-square -size with -bake-3d, got %d", code)
	}
}

// TestTextureGraphCLI bakes a texture graph that samples object-space noise onto a model with -bake-3d, exports it with -mtlx, and checks that a flat bake of it and misplaced -mtlx flags are refused.
func TestTextureGraphCLI(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "cube.glb")
	writeTestUVCubeGLB(t, inGLB)
	stack := filepath.Join(dir, "speckle.texture.yaml")
	src := `version: 1
color: '#404040'
graph:
  nodes:
    - {name: p, node: position, space: object}
    - {name: grain, node: fbm3d, vector: p, frequency: 3, octaves: 4}
    - {name: up, node: normal}
    - {name: top, node: separate, of: [up], output: y, levels: [0.5, 0.9]}
  paint:
    - {field: grain, color: ['#202020', '#c0c0c0'], roughness: [0.4, 0.9]}
    - {field: top, color: '#e0e0e0', metallic: 1}
  height: grain
`
	if err := os.WriteFile(stack, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "baked")
	code, out, errOut := clitest3.RunCLIForTest(t, "texture", stack, "-bake-3d", inGLB, "-size", "128", "-o", outDir, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("kiln texture graph -bake-3d: exit %d\n%s\n%s", code, out, errOut)
	}
	for _, f := range []string{"basecolor.png", "normal.png", "orm.png", "material.yaml"} {
		if _, err := os.Stat(filepath.Join(outDir, f)); err != nil {
			t.Errorf("-bake-3d of a graph: %v", err)
		}
	}

	if code, out, errOut := clitest3.RunCLIForTest(t, "texture", stack, "-size", "64", "-o", filepath.Join(dir, "flat")); code == clicore.ExitOK || !strings.Contains(out+errOut, "-bake-3d") {
		t.Errorf("flat bake of a spatial graph: exit %d, output %q %q, want an error pointing at -bake-3d", code, out, errOut)
	}

	for shader, node := range map[string]string{"standard_surface": "<standard_surface ", "openpbr": "<open_pbr_surface "} {
		mtlx := filepath.Join(dir, shader, "speckle.mtlx")
		code, out, errOut := clitest3.RunCLIForTest(t, "texture", stack, "-mtlx", mtlx, "-mtlx-shader", shader, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("kiln texture -mtlx %s: exit %d\n%s\n%s", shader, code, out, errOut)
		}
		var tr climesh.TextureResult
		if err := json.Unmarshal([]byte(out), &tr); err != nil {
			t.Fatal(err)
		}
		if tr.Mtlx != mtlx || tr.Texture != stack {
			t.Errorf("-mtlx result: %+v", tr)
		}
		data, err := os.ReadFile(mtlx)
		if err != nil {
			t.Fatal(err)
		}
		if err := sceneexportmtlx.ValidateMaterialX(data); err != nil {
			t.Errorf("%s does not validate: %v", mtlx, err)
		}
		if !strings.Contains(string(data), "<fractal3d ") || !strings.Contains(string(data), node) {
			t.Errorf("%s lacks the fractal3d node or the %s shader:\n%s", mtlx, shader, data)
		}
	}

	for _, args := range [][]string{
		{"texture", stack, "-mtlx", filepath.Join(dir, "x.mtlx"), "-size", "64"},
		{"texture", stack, "-mtlx-shader", "standard_surface"},
		{"texture", stack, "-mtlx", filepath.Join(dir, "x.mtlx"), "-mtlx-shader", "lambert"},
		{"texture", "-mtlx", filepath.Join(dir, "x.mtlx")},
	} {
		if code, _, _ := clitest3.RunCLIForTest(t, args...); code != clicore.ExitUsage {
			t.Errorf("kiln %v: exit %d, want %d", args, code, clicore.ExitUsage)
		}
	}
}
