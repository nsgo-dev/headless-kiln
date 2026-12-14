package cli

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

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/nsgo/gpu"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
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

	data, err := scene.EncodeGLBFull(b, nil)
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
	code := Run([]string{
		"atlas", inGLB,
		"-o", outGLB,
		"-size", "256",
		"-margin", "4",
		"-atlas-dir", atlasDir,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc atlasResult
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
	sc, ds, err := loadMeshInput(outGLB)
	if err != nil || sc == nil || sc.Built == nil {
		t.Fatalf("reload output GLB failed: err=%v ds=%+v", err, ds)
	}
	listRep := scene.ListMaterials(sc.Built)
	if listRep.ActiveCount != 1 || listRep.DrawCalls != 1 {
		t.Errorf("reloaded GLB activeMaterials=%d drawCalls=%d, want 1, 1", listRep.ActiveCount, listRep.DrawCalls)
	}

	// Human-readable output with -join-parts=false.
	outNoJoin := filepath.Join(dir, "hero-nojoin.glb")
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"atlas", inGLB, "-o", outNoJoin, "-size", "128", "-join-parts=false"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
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
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, code, ExitUsage)
		}
	}
}
