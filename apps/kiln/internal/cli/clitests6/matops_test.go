package clitests6

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climatops"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest2"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest4"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitintmask"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeMatOpsFixtureGLB(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)

	mkMesh := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
			Indices:   []uint32{0, 1, 2},
		}
	}

	n1 := scene3d.NewNode("Body")
	_ = layer.AddChild(n1)
	n2 := scene3d.NewNode("Shield_Left")
	n2.SetPosition(math3d.Vec3{X: 2, Y: 0, Z: 0})
	_ = layer.AddChild(n2)
	n3 := scene3d.NewNode("Shield_Right")
	n3.SetPosition(math3d.Vec3{X: -2, Y: 0, Z: 0})
	_ = layer.AddChild(n3)

	matBody := scenemodel.Material{
		Name:      "Cloth",
		BaseColor: math3d.Vec4{X: 0.1, Y: 0.2, Z: 0.7, W: 1},
		Roughness: 0.85,
		Metallic:  0.0,
	}
	matSteelA := scenemodel.Material{
		Name:      "Steel_A",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
		Roughness: 0.3,
		Metallic:  0.95,
	}
	matSteelB := scenemodel.Material{
		Name:      "Steel_B",
		BaseColor: math3d.Vec4{X: 0.602, Y: 0.6, Z: 0.598, W: 1},
		Roughness: 0.304,
		Metallic:  0.95,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "Body", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 1, Material: matBody, MaterialID: 1}}},
			{Node: n2, Object: "Shield_Left", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 2, Material: matSteelA, MaterialID: 2}}},
			{Node: n3, Object: "Shield_Right", Parts: []scenemodel.Part{{Mesh: mkMesh(), MeshID: 3, Material: matSteelB, MaterialID: 3}}},
		},
		Meshes:    3,
		Materials: 3,
	}
	b.Layers = map[string]*scene3d.Node{"main": layer}
	b.Objects = map[string]*scene3d.Node{"Body": n1, "Shield_Left": n2, "Shield_Right": n3}

	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	glbPath := filepath.Join(dir, "knight.glb")
	if err := os.WriteFile(glbPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return glbPath
}

// TestMatSwapListAudit checks what matswap -list took over from the former kiln matops list: each slot's parts, triangles and textures, the draw calls and the warnings.
func TestMatSwapListAudit(t *testing.T) {
	glb := writeMatOpsFixtureGLB(t, t.TempDir())
	code, stdout, stderr := clitest1.RunCapture(t, "matswap", glb, "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr, stdout)
	}
	var doc clipose.MatswapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.MaterialsTotal != 3 || doc.Audit == nil || doc.Audit.ActiveCount != 3 || doc.Audit.DuplicateCount != 1 || doc.Audit.DrawCalls != 3 || doc.Audit.Triangles != 3 {
		t.Fatalf("report = %+v, audit = %+v, want 3 materials, 1 duplicate, 3 draw calls and 3 triangles", doc.MatSwapReport, doc.Audit)
	}
	if len(doc.Audit.Warnings) != 1 || !strings.Contains(doc.Audit.Warnings[0], "kiln matops merge") {
		t.Errorf("warnings = %q, want one about the duplicate materials", doc.Audit.Warnings)
	}
	for _, s := range doc.Slots {
		if s.Parts != 1 || s.Triangles != 1 || s.Unused {
			t.Errorf("slot %+v, want 1 part of 1 triangle", s)
		}
	}
	code, stdout, stderr = clitest1.RunCapture(t, "matswap", glb, "-list")
	if code != clicore.ExitOK || !strings.Contains(stdout, "Steel_A") || !strings.Contains(stdout, "draw calls: 3") || !strings.Contains(stdout, "warning:") {
		t.Errorf("list: exit %d, stderr %s, stdout\n%s", code, stderr, stdout)
	}
}

// TestMatSwapListUnused checks that -list calls a slot no part draws unused, but not one that only a material variant draws.
func TestMatSwapListUnused(t *testing.T) {
	dir := t.TempDir()
	list := func(path string) clipose.MatswapResult {
		t.Helper()
		code, stdout, stderr := clitest1.RunCapture(t, "matswap", path, "-list", "-json")
		if code != clicore.ExitOK {
			t.Fatalf("exit %d, stderr=%s", code, stderr)
		}
		var doc clipose.MatswapResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc
	}
	doc := list(clitest4.WriteVariantTestGLB(t, dir))
	if doc.Audit.UnusedCount != 0 || len(doc.Slots) != 4 || doc.Slots[3].Unused || doc.Slots[3].Parts != 0 {
		t.Errorf("a model with variants: audit %+v, slots %+v, want none unused", doc.Audit, doc.Slots)
	}
	spare := filepath.Join(dir, "spare.glb")
	data, err := os.ReadFile(writeMatOpsFixtureGLB(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	data, err = clitintmask.EditGLB(data, func(root map[string]any) error {
		root["materials"] = append(root["materials"].([]any), map[string]any{"name": "Spare"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spare, data, 0o644); err != nil {
		t.Fatal(err)
	}
	doc = list(spare)
	if doc.Audit.UnusedCount != 1 || !doc.Slots[3].Unused || !strings.Contains(strings.Join(doc.Audit.Warnings, "\n"), `"Spare"`) {
		t.Errorf("a model with a spare material: audit %+v, slots %+v, want Spare unused", doc.Audit, doc.Slots)
	}
}

func TestMatOpsMergeCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	outGLB := filepath.Join(dir, "merged.glb")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matops", "merge", glb, "-o", outGLB, "-tolerance", "0.01", "-join-parts", "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsMergeResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.MaterialsBefore != 3 || doc.MaterialsAfter != 2 || doc.DrawCallsBefore != 3 || doc.DrawCallsAfter != 2 {
		t.Fatalf("unexpected merge result: %+v", doc)
	}

	// Listing the merged GLB shows 2 materials and 2 draw calls.
	code, list, errs := clitest1.RunCapture(t, "matswap", outGLB, "-list", "-json")
	if code != clicore.ExitOK {
		t.Fatalf("list merged exit %d: %s", code, errs)
	}
	var listDoc clipose.MatswapResult
	clitest1.DecodeOne(t, list, &listDoc)
	if listDoc.MaterialsTotal != 2 || listDoc.Audit.DrawCalls != 2 || listDoc.Audit.DuplicateCount != 0 {
		t.Errorf("merged list = mat:%d audit:%+v, want 2 materials, 2 draw calls, no duplicates", listDoc.MaterialsTotal, listDoc.Audit)
	}
}

// writeMatTexture writes a 4x4 PNG whose texels are c of their column and row.
func writeMatTexture(t *testing.T, path string, c func(x, y int) color.NRGBA) string {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, c(x, y))
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestMatSwapDrawsAsMatOpsEdit checks that the matswap call the former kiln matops edit points to draws the same pixels: matops edit changed the built scene with scenelod.EditMaterials, which kitbash still uses, and exported it.
func TestMatSwapDrawsAsMatOpsEdit(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	base := writeMatTexture(t, filepath.Join(dir, "base.png"), func(x, y int) color.NRGBA { return color.NRGBA{uint8(60 * x), uint8(60 * y), 200, 255} })
	normal := writeMatTexture(t, filepath.Join(dir, "normal.png"), func(x, y int) color.NRGBA { return color.NRGBA{uint8(100 + 18*x), uint8(100 + 18*y), 240, 255} })
	orm := writeMatTexture(t, filepath.Join(dir, "orm.png"), func(x, y int) color.NRGBA {
		return color.NRGBA{uint8(255 - 40*y), uint8(60 + 60*x), uint8(80 * y), 255}
	})

	sc, _, err := climesh.LoadMeshInput(glb)
	if err != nil {
		t.Fatal(err)
	}
	load := func(path string) *scenemodel.Texture {
		tex, err := scenelod.LoadTextureFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return tex
	}
	alpha, rough, metal, intensity, double, blend := 136.0/255, 0.4, 0.2, 2.5, true, render3d.AlphaBlend
	if _, err := scenelod.EditMaterials(sc.Built, scenelod.MaterialEditOptions{
		Match: "Cloth", BaseColor: &[3]float64{1, 0.2, 0.4}, BaseAlpha: &alpha, Roughness: &rough, Metallic: &metal,
		Emissive: &[3]float64{0, 0.2, 0.0666666667}, EmissiveIntensity: &intensity, DoubleSided: &double, AlphaMode: &blend, Rename: "Velvet",
		BaseColorTex: load(base), NormalTex: load(normal), ORMTex: load(orm),
	}); err != nil {
		t.Fatal(err)
	}
	data, _, err := sceneexportglb.ExportGLB(sc.Built, nil)
	if err != nil {
		t.Fatal(err)
	}
	edited := filepath.Join(dir, "edited.glb")
	if err := os.WriteFile(edited, data, 0o644); err != nil {
		t.Fatal(err)
	}

	swapped := filepath.Join(dir, "swapped.glb")
	code, stdout, stderr := clitest1.RunCapture(t, "matswap", glb, "-slot", "Cloth", "-color", "#f368", "-roughness", "0.4", "-metallic", "0.2",
		"-emissive", "#003311", "-emissive-strength", "2.5", "-double-sided", "true", "-alpha-mode", "blend", "-rename", "Velvet",
		"-basecolor-tex", base, "-normal-tex", normal, "-orm-tex", orm, "-o", swapped, "-json")
	if code != clicore.ExitOK {
		t.Fatalf("matswap: exit %d, stderr %s", code, stderr)
	}
	var doc clipose.MatswapResult
	clitest1.DecodeOne(t, stdout, &doc)
	if doc.MaterialsModified != 1 || doc.Slots[0].After == nil || !slices.Equal(doc.Slots[0].After.Textures, []string{"baseColor", "metallicRoughness", "normal", "occlusion"}) {
		t.Fatalf("report = %+v", doc.MatSwapReport)
	}
	shot := func(path string) string {
		t.Helper()
		out := path + ".png"
		code, stdout, stderr := clitest1.RunCapture(t, "render", path, "-size", "96x54", "-device", "cpu", "-o", out, "-json")
		if code != clicore.ExitOK {
			t.Fatalf("render %s: exit %d, stderr %s", path, code, stderr)
		}
		var doc climesh.RenderResult
		clitest1.DecodeOne(t, stdout, &doc)
		return doc.PixelSHA256
	}
	if a, b := shot(edited), shot(swapped); a != b {
		t.Errorf("matswap draws %s, matops edit drew %s", b, a)
	} else if a == shot(glb) {
		t.Error("the edit does not change the render, so it proves nothing")
	}
}

// TestMatSwapTexturesKeepRig embeds a texture in a skinned, animated model twice, for its base material and for a variant: the image is stored once, as the file is, and the skins, clips and geometry stay.
func TestMatSwapTexturesKeepRig(t *testing.T) {
	dir := t.TempDir()
	rig := clitest4.WriteAnimatedRigGLB(t, dir)
	tex := writeMatTexture(t, filepath.Join(dir, "base.png"), func(x, y int) color.NRGBA { return color.NRGBA{uint8(60 * x), uint8(60 * y), 200, 255} })
	out := filepath.Join(dir, "textured.glb")
	code, _, stderr := clitest1.RunCapture(t, "matswap", rig, "-basecolor-tex", tex, "-variant", "rough", "-orm-tex", tex, "-o", out)
	if code != clicore.ExitOK {
		t.Fatalf("matswap: exit %d, stderr %s", code, stderr)
	}
	before, after := clitest2.LoadGLBDoc(t, rig), clitest2.LoadGLBDoc(t, out)
	if len(after.Skins) == 0 || !reflect.DeepEqual(before.Skins, after.Skins) || len(after.Animations) == 0 || !reflect.DeepEqual(before.Animations, after.Animations) {
		t.Errorf("skins %d -> %d, clips %d -> %d, or their data changed", len(before.Skins), len(after.Skins), len(before.Animations), len(after.Animations))
	}
	if len(after.Images) != len(before.Images)+1 {
		t.Errorf("%d images, want one more than %d", len(after.Images), len(before.Images))
	}
	want, err := os.ReadFile(tex)
	if err != nil {
		t.Fatal(err)
	}
	if glb, err := os.ReadFile(out); err != nil || bytes.Count(glb, want) != 1 {
		t.Errorf("the .glb holds the image file %d times (%v), want once", bytes.Count(glb, want), err)
	}
	if code, stdout, stderr := clitest1.RunCapture(t, "gltfcheck", out); code != clicore.ExitOK {
		t.Errorf("gltfcheck: exit %d\n%s%s", code, stdout, stderr)
	}
	if code, _, stderr := clitest1.RunCapture(t, "matswap", rig, "-normal-tex", rig, "-o", out); code != clicore.ExitFailed || !strings.Contains(stderr, "-normal-tex") {
		t.Errorf("a -normal-tex that is no image: exit %d, stderr %s", code, stderr)
	}
}

// TestMatOpsRemovedOperations checks that matops list and edit exit 2 naming the matswap call, whatever flags follow them.
func TestMatOpsRemovedOperations(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"matops", "list", "a.glb"}, "kiln matops list was merged into kiln matswap: run kiln matswap <model> -list"},
		{[]string{"matops", "list", "-h"}, "kiln matswap <model> -list"},
		{[]string{"matops", "edit", "a.glb", "-match", "Cloth", "-alpha", "blend"}, "-match is -slot"},
		{[]string{"matops", "edit"}, "kiln matops edit was merged into kiln matswap: run kiln matswap <model> -o <out.glb>"},
	} {
		if code, _, stderr := clitest1.RunCapture(t, tc.args...); code != clicore.ExitUsage || strings.Count(stderr, tc.want) != 1 {
			t.Errorf("%v: exit %d, stderr %q, want %q once", tc.args, code, stderr, tc.want)
		}
	}
	code, stdout, _ := clitest1.RunCapture(t, "matops", "edit", "a.glb", "-match", "Cloth", "-json")
	var doc clicore.JSONResult
	clitest1.DecodeOne(t, stdout, &doc)
	if code != clicore.ExitUsage || doc.OK || !strings.Contains(doc.Error, "kiln matswap") {
		t.Errorf("matops edit -json: exit %d, document %+v", code, doc)
	}
}

func TestMatOpsAssignCLI(t *testing.T) {
	dir := t.TempDir()
	glb := writeMatOpsFixtureGLB(t, dir)
	outSlot := filepath.Join(dir, "assigned-slot.glb")

	// 1. Assign existing slot name to Shield_* parts.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"matops", "assign", glb, "-part", "Shield_*", "-material", "Cloth", "-o", outSlot, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("assign slot exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc climatops.MatopsAssignResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatal(err)
	}
	if !doc.OK || doc.AssignedMaterial != "Cloth" || doc.ModifiedParts != 2 {
		t.Fatalf("unexpected assign slot result: %+v", doc)
	}

	// 2. Assign a *.material.yaml file to Body.
	matFile := filepath.Join(dir, "copper.material.yaml")
	if err := os.WriteFile(matFile, []byte("version: 1\ntype: material\nbaseColor: '#b87333'\nmetallic: 0.9\nroughness: 0.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	outFile := filepath.Join(dir, "assigned-file.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"matops", "assign", outSlot, "-part", "Body", "-material", matFile, "-o", outFile, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("assign file exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc2 climatops.MatopsAssignResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2); err != nil {
		t.Fatal(err)
	}
	if !doc2.OK || doc2.AssignedMaterial != "copper" || doc2.ModifiedParts != 1 {
		t.Fatalf("unexpected assign file result: %+v", doc2)
	}
}

func TestMatOpsUsageErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{"matops"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("no subcommand exit = %d, want %d", code, clicore.ExitUsage)
	}
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{"matops", "merge", "a.glb", "-part", "Body"}, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
		t.Errorf("wrong flag for merge exit = %d, want %d", code, clicore.ExitUsage)
	}
}
