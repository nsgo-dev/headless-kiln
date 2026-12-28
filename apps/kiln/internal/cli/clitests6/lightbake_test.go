package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/diag"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gametest"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeLightbakeTestGLB(t *testing.T, path string, withUV2 bool) {
	t.Helper()
	floorUV := []math3d.Vec2{
		{X: 0.1, Y: 0.1},
		{X: 0.9, Y: 0.1},
		{X: 0.9, Y: 0.9},
		{X: 0.1, Y: 0.9},
	}
	floor := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -5, Y: 0, Z: -5},
			{X: 5, Y: 0, Z: -5},
			{X: 5, Y: 0, Z: 5},
			{X: -5, Y: 0, Z: 5},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		UVs:     floorUV,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	if withUV2 {
		floor.UV2s = floorUV
	}

	// Floating blocker quad directly above the floor center at y=2.
	blockerUV := []math3d.Vec2{
		{X: 0.01, Y: 0.01},
		{X: 0.05, Y: 0.01},
		{X: 0.05, Y: 0.05},
		{X: 0.01, Y: 0.05},
	}
	blocker := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: 2, Z: -1},
			{X: 1, Y: 2, Z: -1},
			{X: 1, Y: 2, Z: 1},
			{X: -1, Y: 2, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		UVs:     blockerUV,
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	if withUV2 {
		blocker.UV2s = blockerUV
	}

	node := scene3d.NewNode("stage")
	built := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{
				Object: "stage",
				Node:   node,
				Parts: []scenemodel.Part{
					{MeshID: 0, Mesh: floor},
					{MeshID: 1, Mesh: blocker},
				},
			},
		},
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB failed: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB failed: %v", err)
	}
}

func TestCLILightbakeEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "stage.glb")
	writeLightbakeTestGLB(t, inGLB, true)

	outLM := filepath.Join(dir, "lightmap.png")
	outAO := filepath.Join(dir, "ao.png")
	outDirect := filepath.Join(dir, "direct.png")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lightbake", inGLB,
		"-o", outLM,
		"-ao", outAO,
		"-direct", outDirect,
		"-size", "64",
		"-sun-dir", "0,1,0",
		"-sun-color", "#ffffff",
		"-sun-intensity", "1.0",
		"-sun-angle", "0",
		"-samples", "4",
		"-ao-samples", "16",
		"-dilate", "4",
		"-seed", "99",
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lightbake exited %d: stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc climatops.LightbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON output: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "lightbake" {
		t.Fatalf("unexpected envelope: ok=%v command=%q error=%q", doc.OK, doc.Command, doc.Error)
	}
	if doc.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected TEXCOORD_1, got %q", doc.UVChannel)
	}
	if doc.Size != 64 || doc.TriangleCount != 4 || doc.RayCount <= 0 || doc.DilatedPixels <= 0 {
		t.Fatalf("unexpected report metrics: %+v", doc.LightmapBakeReport)
	}
	if doc.TexelCoveragePct <= 0 || doc.MinLuminance > doc.MeanLuminance || doc.MeanLuminance > doc.MaxLuminance {
		t.Fatalf("invalid coverage/luminance stats: %+v", doc.LightmapBakeReport)
	}

	// Verify all three PNGs exist and have 64x64 dimensions.
	for _, p := range []string{outLM, outAO, outDirect} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, err := png.Decode(f)
		f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
			t.Fatalf("%s: expected 64x64, got %v", p, img.Bounds())
		}
		if p == outDirect {
			rShadow, _, _, _ := img.At(32, 32).RGBA()
			rLit, _, _, _ := img.At(54, 54).RGBA()
			if rShadow >= rLit {
				t.Fatalf("expected direct shadow center (%d) darker than lit corner (%d); doc=%+v", rShadow, rLit, doc.LightmapBakeReport)
			}
		}
	}
}

func TestCLILightbakeAutoUV2AndUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "uv0only.glb")
	writeLightbakeTestGLB(t, inGLB, false)

	outLM := filepath.Join(dir, "auto_uv2.png")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"lightbake", inGLB,
		"-auto-uv2",
		"-size", "32",
		"-samples", "2",
		"-ao-samples", "4",
		"-o", outLM,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln lightbake -auto-uv2 exited %d: stderr=%s", code, stderr.String())
	}
	var doc climatops.LightbakeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if !doc.OK || !doc.AutoUV2 || doc.UVChannel != "TEXCOORD_1" {
		t.Fatalf("expected autoUV2 TEXCOORD_1 report, got %+v", doc)
	}

	// Usage error checks.
	for _, args := range [][]string{
		{"lightbake"},
		{"lightbake", inGLB, "-size", "4"},
		{"lightbake", inGLB, "-sun-dir", "0,0,0"},
		{"lightbake", inGLB, "-o", filepath.Join(dir, "bad.jpg")},
	} {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Fatalf("expected ExitUsage for %v, got %d (stderr=%s)", args, got, stderr.String())
		}
	}
}

// writeLightbakeGLBStage writes a 10x10 floor and a 2x2 blocker floating 2 units above its centre, both facing up and wound counter-clockwise seen from above, with TEXCOORD_0 only.
func writeLightbakeGLBStage(t *testing.T, path string) {
	t.Helper()
	quad := func(half, y float32) render3d.Mesh {
		m := render3d.Mesh{Indices: []uint32{0, 2, 1, 0, 3, 2}}
		for _, c := range [4][2]float32{{-1, -1}, {1, -1}, {1, 1}, {-1, 1}} {
			m.Positions = append(m.Positions, math3d.Vec3{X: c[0] * half, Y: y, Z: c[1] * half})
			m.Normals = append(m.Normals, math3d.Vec3{Y: 1})
			m.UVs = append(m.UVs, math3d.Vec2{X: (c[0] + 1) / 2, Y: (c[1] + 1) / 2})
		}
		return m
	}
	node := scene3d.NewNode("stage")
	mat := scenemodel.Material{Name: "Stage", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.8}
	built := &scenemodel.Built{Drawables: []*scenemodel.Drawable{{
		Object: "stage",
		Node:   node,
		Parts: []scenemodel.Part{
			{MeshID: 0, Mesh: quad(5, 0), Material: mat},
			{MeshID: 1, Mesh: quad(1, 2), Material: mat},
		},
	}}}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatal(err)
	}
}

// lightbakeGLBRender renders model under a camera looking down at the stage at 64x36 on the CPU, through NSGo Game's scenemodel renderer.
func lightbakeGLBRender(t *testing.T, dir, name, model string) image.Image {
	t.Helper()
	scene := filepath.Join(dir, name+".scene.yaml")
	yaml := `version: 4
name: ` + name + `
layers:
  - name: main
    objects:
      - id: cam
        "y": 9
        posZ: 9
        rotX: -0.785
        camera: {fov: 50, current: true}
      - id: stage
        model: ` + model + "\n"
	if err := os.WriteFile(scene, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(dir, name+".png")
	if code, _, stderr := clitest1.RunCapture(t, "render", scene, "-size", "64x36", "-device", "cpu", "-o", out); code != clicore.ExitOK {
		t.Fatalf("render %s: exit %d\n%s", scene, code, stderr)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	return img
}

// TestCLILightbakeGLB bakes a UV0-only stage with -auto-uv2 -glb: NSGo Game's gltf package reads the written MOZ_lightmap on every material as the embedded lightmap on TEXCOORD_1 at intensity 1, its scene loader binds the lightmap to every part, and its renderer draws the stage differently with it than without. Without -auto-uv2 a model lacking TEXCOORD_1 is a usage error.
func TestCLILightbakeGLB(t *testing.T) {
	dir := t.TempDir()
	inGLB := filepath.Join(dir, "stage.glb")
	writeLightbakeGLBStage(t, inGLB)
	outGLB := filepath.Join(dir, "stage-lit.glb")

	code, stdout, stderr := clitest1.RunCapture(t, "lightbake", inGLB, "-auto-uv2", "-size", "64", "-samples", "4", "-ao-samples", "8", "-seed", "7", "-o", filepath.Join(dir, "lm.png"), "-glb", outGLB, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("lightbake -glb exit %d: %s %s", code, stderr, stdout)
	}
	var doc climatops.LightbakeResult
	if err := json.Unmarshal([]byte(stdout), &doc); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout)
	}
	if doc.GLBFile != outGLB || doc.UVChannel != "TEXCOORD_1" {
		t.Fatalf("glbFile %q uvChannel %q", doc.GLBFile, doc.UVChannel)
	}

	data, err := os.ReadFile(outGLB)
	if err != nil {
		t.Fatal(err)
	}
	gd, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatal(err)
	}
	prims := 0
	for mi, m := range gd.Meshes {
		for pi, prim := range m.Primitives {
			prims++
			if len(prim.TexCoords1) == 0 {
				t.Fatalf("mesh %d primitive %d has no TEXCOORD_1", mi, pi)
			}
			ref, err := gd.MaterialLightmap(prim.Material)
			if err != nil || ref == nil {
				t.Fatalf("mesh %d primitive %d material %d lightmap %v %v", mi, pi, prim.Material, ref, err)
			}
			if ref.Texture.EffectiveTexCoord() != 1 || ref.Intensity != 1 || ref.Encoding != "srgb" {
				t.Fatalf("lightmap ref %+v", ref)
			}
			img, err := gd.DecodeImage(gd.Textures[ref.Texture.TextureIndex].Source)
			if err != nil {
				t.Fatal(err)
			}
			if img.Bounds().Dx() != 64 || img.Bounds().Dy() != 64 {
				t.Fatalf("lightmap image %v, want 64x64", img.Bounds())
			}
		}
	}
	if prims != 2 {
		t.Fatalf("%d primitives, want 2", prims)
	}

	if code, stdout, _ := clitest1.RunCapture(t, "gltfcheck", outGLB); code != clicore.ExitOK || !strings.Contains(stdout, "UNSUPPORTED_EXTENSION") || !strings.Contains(stdout, "UNUSED_OBJECT") {
		t.Fatalf("gltfcheck %s: exit %d\n%s", outGLB, code, stdout)
	}

	sc, _, err := climesh.LoadMeshInput(outGLB)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("load %s: %v", outGLB, err)
	}
	parts := 0
	for _, d := range sc.Built.Drawables {
		for _, p := range d.Parts {
			parts++
			if p.Lightmap == nil || p.Lightmap.Texture == nil || len(p.Mesh.UV2s) != len(p.Mesh.Positions) {
				t.Fatalf("part of %s has no lightmap bound: %+v", d.Object, p.Lightmap)
			}
		}
	}
	if parts != 2 {
		t.Fatalf("%d parts, want 2", parts)
	}

	lit := lightbakeGLBRender(t, dir, "lit", "stage-lit.glb")
	plain := lightbakeGLBRender(t, dir, "plain", "stage.glb")
	var diff, n float64
	b := lit.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r1, g1, b1, _ := lit.At(x, y).RGBA()
			r2, g2, b2, _ := plain.At(x, y).RGBA()
			diff += absDiff16(r1, r2) + absDiff16(g1, g2) + absDiff16(b1, b2)
			n += 3
		}
	}
	if diff/n < 4 {
		t.Fatalf("the lightmapped render differs from the plain one by %.2f/255 per channel, want the lightmap applied", diff/n)
	}
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests6", "testdata", "lightbake-glb-lit.png"), lit, clitest1.PixelTolerance)
	gametest.AssertGoldenTolerant(t, filepath.Join("clitests6", "testdata", "lightbake-glb-plain.png"), plain, clitest1.PixelTolerance)

	code, _, stderr = clitest1.RunCapture(t, "lightbake", inGLB, "-size", "32", "-glb", filepath.Join(dir, "no-uv2.glb"))
	if code != clicore.ExitUsage || !strings.Contains(stderr, "-auto-uv2") {
		t.Fatalf("-glb without TEXCOORD_1: exit %d %s", code, stderr)
	}
	code, _, _ = clitest1.RunCapture(t, "lightbake", inGLB, "-auto-uv2", "-glb", filepath.Join(dir, "bad.gltf"))
	if code != clicore.ExitUsage {
		t.Fatalf("-glb bad.gltf: exit %d, want usage", code)
	}
}

func absDiff16(a, b uint32) float64 {
	if a > b {
		return float64(a-b) / 257
	}
	return float64(b-a) / 257
}

func TestCLILightbakeWarnsOfSceneLights(t *testing.T) {
	dir := t.TempDir()
	scene := func(name, light string) string {
		p := filepath.Join(dir, name+".scene.yaml")
		if err := os.WriteFile(p, []byte("version: 4\nname: Box\nlayers:\n  - name: main\n    objects:\n      - id: box\n        mesh: box\n"+light), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}
	bake := func(in string) []diag.Diagnostic {
		code, stdout, stderr := clitest1.RunCapture(t, "lightbake", "-json", "-auto-uv2", "-size", "32", "-samples", "1", "-ao-samples", "1", "-o", filepath.Join(dir, "out.png"), in)
		if code != clicore.ExitOK {
			t.Fatalf("exit %d\n%s%s", code, stdout, stderr)
		}
		var res climatops.LightbakeResult
		if err := json.Unmarshal([]byte(stdout), &res); err != nil {
			t.Fatal(err)
		}
		return res.Diagnostics
	}
	ds := bake(scene("lit", "      - id: lamp\n        \"y\": 3\n        light: {kind: point}\n"))
	if len(ds) != 1 || ds[0].Code != diag.CodeBakeInputIgnored || ds[0].Severity != diag.Warning || !strings.Contains(ds[0].Message, "lamp") || !strings.Contains(ds[0].Fix, "kiln bake") || !strings.Contains(ds[0].Fix, "kiln vbake") {
		t.Errorf("a scene with a light gives %+v", ds)
	}
	if ds := bake(scene("unlit", "")); len(ds) != 0 {
		t.Errorf("a scene without lights gives %+v", ds)
	}
}
