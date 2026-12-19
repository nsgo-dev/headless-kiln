package clitests2

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	_ "image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliuv"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/fbx/scenefbx"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/lod/scenelod"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"
)

func writeAtlasFixtureGLB(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("root")
	layer := scene3d.NewNode("main")
	_ = root.AddChild(layer)

	mkQuad := func() render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{
				{X: 0, Y: 0, Z: 0},
				{X: 1, Y: 0, Z: 0},
				{X: 1, Y: 1, Z: 0},
				{X: 0, Y: 1, Z: 0},
			},
			Normals: []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
			Indices: []uint32{0, 1, 2, 0, 2, 3},
		}
	}

	n1 := scene3d.NewNode("Body")
	_ = layer.AddChild(n1)
	n2 := scene3d.NewNode("Armor")
	n2.SetPosition(math3d.Vec3{X: 2, Y: 0, Z: 0})
	_ = layer.AddChild(n2)
	n3 := scene3d.NewNode("Cape")
	n3.SetPosition(math3d.Vec3{X: -2, Y: 0, Z: 0})
	_ = layer.AddChild(n3)

	baseImg := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	normImg := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			baseImg.SetNRGBA(x, y, color.NRGBA{R: 200, G: 120, B: 80, A: 255})
			normImg.SetNRGBA(x, y, color.NRGBA{R: 160, G: 128, B: 235, A: 255})
		}
	}
	sampler := render3d.SamplerOptions{
		MinFilter:    gpu.FilterLinear,
		MagFilter:    gpu.FilterLinear,
		MipmapFilter: gpu.FilterLinear,
		AddressU:     gpu.AddressRepeat,
		AddressV:     gpu.AddressRepeat,
	}

	matBody := scenemodel.Material{
		Name:      "Leather",
		BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1},
		Roughness: 0.7,
		Metallic:  0.0,
		BaseColorTexture: &scenemodel.Texture{
			Name:    "leather_base.png",
			Image:   baseImg,
			Mipmaps: true,
			Sampler: sampler,
		},
		NormalTexture: &scenemodel.Texture{
			Name:    "leather_norm.png",
			Image:   normImg,
			Mipmaps: true,
			Sampler: sampler,
		},
		NormalScale: 1,
	}
	matArmor := scenemodel.Material{
		Name:      "Steel",
		BaseColor: math3d.Vec4{X: 0.7, Y: 0.72, Z: 0.75, W: 1},
		Roughness: 0.25,
		Metallic:  0.95,
	}
	matCape := scenemodel.Material{
		Name:      "Crimson",
		BaseColor: math3d.Vec4{X: 0.6, Y: 0.05, Z: 0.05, W: 1},
		Roughness: 0.9,
		Metallic:  0.0,
	}

	b := &scenemodel.Built{
		Drawables: []*scenemodel.Drawable{
			{Node: n1, Object: "Body", Parts: []scenemodel.Part{{Mesh: mkQuad(), MeshID: 1, Material: matBody, MaterialID: 1}}},
			{Node: n2, Object: "Armor", Parts: []scenemodel.Part{{Mesh: mkQuad(), MeshID: 2, Material: matArmor, MaterialID: 2}}},
			{Node: n3, Object: "Cape", Parts: []scenemodel.Part{{Mesh: mkQuad(), MeshID: 3, Material: matCape, MaterialID: 3}}},
		},
		Meshes:    3,
		Materials: 3,
		Layers:    map[string]*scene3d.Node{"main": layer},
		Objects:   map[string]*scene3d.Node{"Body": n1, "Armor": n2, "Cape": n3},
	}

	data, err := sceneexportglb.EncodeGLBFull(b, nil)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	glbPath := filepath.Join(dir, "hero.glb")
	if err := os.WriteFile(glbPath, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return glbPath
}

func TestAtlasCLI(t *testing.T) {
	dir := t.TempDir()
	inGLB := writeAtlasFixtureGLB(t, dir)
	outGLB := filepath.Join(dir, "hero-atlas.glb")
	atlasDir := filepath.Join(dir, "maps")

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{
		"atlas", inGLB,
		"-o", outGLB,
		"-size", "256",
		"-margin", "4",
		"-atlas-dir", atlasDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc cliuv.AtlasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "atlas" {
		t.Fatalf("unexpected result: %+v", doc)
	}
	if doc.MaterialsBefore != 3 || doc.MaterialsAfter != 1 {
		t.Errorf("materials = %d -> %d, want 3 -> 1", doc.MaterialsBefore, doc.MaterialsAfter)
	}
	if doc.DrawCallsBefore != 3 || doc.DrawCallsAfter != 1 {
		t.Errorf("drawCalls = %d -> %d, want 3 -> 1", doc.DrawCallsBefore, doc.DrawCallsAfter)
	}
	if doc.AtlasSize != 256 || len(doc.Tiles) != 3 {
		t.Errorf("atlasSize=%d tiles=%d, want 256, 3", doc.AtlasSize, len(doc.Tiles))
	}
	if doc.AtlasFiles == nil || doc.AtlasFiles.BaseColor == "" || doc.AtlasFiles.Normal == "" || doc.AtlasFiles.ORM == "" {
		t.Fatalf("expected all 3 standalone atlas files, got %+v", doc.AtlasFiles)
	}

	for _, p := range []string{doc.AtlasFiles.BaseColor, doc.AtlasFiles.Normal, doc.AtlasFiles.ORM} {
		f, err := os.Open(p)
		if err != nil {
			t.Fatalf("open %s: %v", p, err)
		}
		img, _, err := image.Decode(f)
		_ = f.Close()
		if err != nil {
			t.Fatalf("decode %s: %v", p, err)
		}
		if img.Bounds().Dx() != 256 || img.Bounds().Dy() != 256 {
			t.Errorf("%s size = %dx%d, want 256x256", p, img.Bounds().Dx(), img.Bounds().Dy())
		}
	}

	// Reload the exported GLB and verify it genuinely has 1 material and 1 draw call.
	sc, ds, err := climesh.LoadMeshInput(outGLB)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload output GLB failed: err=%v ds=%+v", err, ds)
	}
	listRep := scenelod.ListMaterials(sc.Built)
	if listRep.ActiveCount != 1 || listRep.DrawCalls != 1 {
		t.Errorf("reloaded GLB activeMaterials=%d drawCalls=%d, want 1, 1", listRep.ActiveCount, listRep.DrawCalls)
	}

	// Human-readable output with -join-parts=false.
	outNoJoin := filepath.Join(dir, "hero-nojoin.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"atlas", inGLB, "-o", outNoJoin, "-size", "128", "-join-parts=false"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("human run exit %d: %s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "materials: 3 -> 1, draw calls: 3 -> 3") {
		t.Errorf("unexpected human output:\n%s", stdout.String())
	}
}

func TestAtlasCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"atlas"},
		{"atlas", "a.glb", "-size", "8"},
		{"atlas", "a.glb", "-margin", "-1"},
		{"atlas", "a.glb", "-o", "out.obj"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}

// writeSkinnedAtlasFixtureGLB writes two quads on separate nodes, skinned to one two-joint skeleton with a wave clip, the second one tiling a 2x2 checker four times along its UVs and glowing.
func writeSkinnedAtlasFixtureGLB(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("root")
	j0 := scene3d.NewNode("hip")
	_ = root.AddChild(j0)
	j1 := scene3d.NewNode("chest")
	j1.SetPosition(math3d.Vec3{Y: 1})
	_ = j0.AddChild(j1)
	skin := &scenemodel.Skin{Name: "rig", Joints: []*scene3d.Node{j0, j1}, InverseBind: []math3d.Mat4{
		math3d.Mat4Identity(),
		math3d.Mat4FromCols(math3d.Vec4{X: 1}, math3d.Vec4{Y: 1}, math3d.Vec4{Z: 1}, math3d.Vec4{Y: -1, W: 1}),
	}}
	checker := image.NewNRGBA(image.Rect(0, 0, 16, 16))
	for y := range 16 {
		for x := range 16 {
			v := uint8(0)
			if (x/8+y/8)%2 == 1 {
				v = 255
			}
			checker.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: 255})
		}
	}
	repeat := render3d.SamplerOptions{MinFilter: gpu.FilterNearest, MagFilter: gpu.FilterNearest, AddressU: gpu.AddressRepeat, AddressV: gpu.AddressRepeat}
	mats := []scenemodel.Material{
		{Name: "Cloth", BaseColor: math3d.Vec4{X: 0.2, Y: 0.4, Z: 0.8, W: 1}, Roughness: 0.8},
		{Name: "Plate", BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.3, Metallic: 1, Emissive: math3d.Vec3{X: 1, Y: 0.5}, BaseColorTexture: &scenemodel.Texture{Name: "checker.png", Image: checker, Sampler: repeat}},
	}
	var ds []*scenemodel.Drawable
	objects := map[string]*scene3d.Node{"hip": j0, "chest": j1}
	for i, name := range []string{"Body", "Plate"} {
		n := scene3d.NewNode(name)
		_ = root.AddChild(n)
		objects[name] = n
		x := float32(2 * i)
		m := render3d.Mesh{
			Positions: []math3d.Vec3{{X: x}, {X: x + 1}, {X: x + 1, Y: 1}, {X: x, Y: 1}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       []math3d.Vec2{{X: 0, Y: 4}, {X: 4, Y: 4}, {X: 4, Y: 0}, {X: 0, Y: 0}},
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
		ps := &scenemodel.PartSkin{
			Joints:  [][4]uint16{{0}, {0}, {1}, {1}},
			Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
		}
		ds = append(ds, &scenemodel.Drawable{Node: n, Object: name, Skin: skin, Parts: []scenemodel.Part{{Mesh: m, MeshID: uint32(i + 1), MaterialID: uint32(i + 1), Material: mats[i], Skin: ps}}})
	}
	b := &scenemodel.Built{Drawables: ds, Meshes: 2, Materials: 2, Objects: objects}
	anim := scenemodel.GLBAnimation{
		Name:  "wave",
		Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{
			Node:      j1,
			NodeName:  "chest",
			Path:      scenemodel.GLBPathRotation,
			Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Z: 1}, 0.5)},
		}},
	}
	data, err := sceneexportglb.EncodeGLBFull(b, []scenemodel.GLBAnimation{anim})
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	path := filepath.Join(dir, "rigged.glb")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestAtlasCLIRebakeKeepSkins(t *testing.T) {
	dir := t.TempDir()
	in := writeSkinnedAtlasFixtureGLB(t, dir)
	out := filepath.Join(dir, "rigged-atlas.glb")
	maps := filepath.Join(dir, "maps")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"atlas", in, "-o", out, "-size", "128", "-margin", "2", "-mode", "rebake", "-maps", "+emissive,opacity", "-keep-skins", "-atlas-dir", maps, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliuv.AtlasResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if doc.Mode != "rebake" || doc.MaterialsBefore != 2 || doc.MaterialsAfter != 1 || doc.DrawCallsAfter != 1 || !doc.HasEmissive || !doc.HasOpacity {
		t.Fatalf("report = %+v", doc.MaterialAtlasReport)
	}
	if doc.AtlasFiles == nil || doc.AtlasFiles.Emissive == "" || doc.AtlasFiles.Opacity == "" {
		t.Fatalf("atlas files = %+v, want emissive and opacity", doc.AtlasFiles)
	}
	for _, p := range []string{doc.AtlasFiles.BaseColor, doc.AtlasFiles.Emissive, doc.AtlasFiles.Opacity} {
		if _, err := os.Stat(p); err != nil {
			t.Error(err)
		}
	}

	sc, ds, err := climesh.LoadMeshInput(out)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload: err=%v ds=%+v", err, ds)
	}
	var skinned []*scenemodel.Drawable
	for _, d := range sc.Built.Drawables {
		if d.Skin != nil {
			skinned = append(skinned, d)
		}
	}
	if len(skinned) != 1 || len(skinned[0].Parts) != 1 {
		t.Fatalf("reloaded %d skinned drawables, want one joined skinned part", len(skinned))
	}
	d := skinned[0]
	p := d.Parts[0]
	if len(d.Skin.Joints) != 2 || p.Skin == nil || len(p.Skin.Joints) != len(p.Mesh.Positions) {
		t.Fatalf("reloaded skin: %d joints, part skin %v", len(d.Skin.Joints), p.Skin != nil)
	}
	if p.Material.EmissiveTexture == nil || p.Material.BaseColorTexture == nil {
		t.Error("reloaded material lost the basecolor or emissive atlas")
	}
	clips, _ := scenefbx.ModelClips(sc.Built, 30)
	if len(clips) != 1 || clips[0].Animation.Name != "wave" {
		t.Fatalf("reloaded clips = %d, want the wave clip", len(clips))
	}
}

func TestAtlasCLIRebakeUsageErrors(t *testing.T) {
	cases := [][]string{
		{"atlas", "a.glb", "-mode", "bake"},
		{"atlas", "a.glb", "-mode", "rebake", "-size", "100"},
		{"atlas", "a.glb", "-mode", "rebake", "-size", "32"},
		{"atlas", "a.glb", "-maps", "+height"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, code, clicore.ExitUsage)
		}
	}
}
