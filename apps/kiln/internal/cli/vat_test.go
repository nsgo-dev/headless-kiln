package cli

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func writeTestRiggedGLBForVAT(t *testing.T, dir string) string {
	t.Helper()

	root := scene3d.NewNode("main")
	meshNode := scene3d.NewNode("panel")
	j0 := scene3d.NewNode("j0")
	j1 := scene3d.NewNode("j1")
	j1.SetPosition(math3d.Vec3{Y: 1})
	if err := root.AddChild(meshNode); err != nil {
		t.Fatalf("AddChild meshNode: %v", err)
	}
	if err := root.AddChild(j0); err != nil {
		t.Fatalf("AddChild j0: %v", err)
	}
	if err := j0.AddChild(j1); err != nil {
		t.Fatalf("AddChild j1: %v", err)
	}

	mesh := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.5, Y: 0, Z: 0},
			{X: 0.5, Y: 0, Z: 0},
			{X: -0.5, Y: 1, Z: 0},
			{X: 0.5, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.25, Y: 0.25},
			{X: 0.75, Y: 0.25},
			{X: 0.25, Y: 0.75},
			{X: 0.75, Y: 0.75},
		},
		Indices: []uint32{0, 1, 2, 1, 3, 2},
	}
	skin := &scenemodel.Skin{
		Name:        "rig",
		Joints:      []*scene3d.Node{j0, j1},
		InverseBind: []math3d.Mat4{math3d.Mat4Identity(), math3d.Translate(math3d.Vec3{Y: -1})},
	}
	partSkin := &scenemodel.PartSkin{
		Joints:  [][4]uint16{{0}, {0}, {1}, {1}},
		Weights: []math3d.Vec4{{X: 1}, {X: 1}, {X: 1}, {X: 1}},
	}
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"panel": meshNode},
		Drawables: []*scenemodel.Drawable{{
			Node:   meshNode,
			Object: "panel",
			Skin:   skin,
			Parts: []scenemodel.Part{{
				Mesh:       mesh,
				MeshID:     1,
				MaterialID: 1,
				Skin:       partSkin,
			}},
		}},
		Skins:     []*scenemodel.Skin{skin},
		Meshes:    1,
		Materials: 1,
	}

	anims := []scenemodel.GLBAnimation{{
		Name:  "walk",
		Times: []float32{0, 0.5, 1.0},
		Channels: []scenemodel.GLBChannel{{
			Node: j1,
			Path: scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{
				{X: 0, Y: 1, Z: 0},
				{X: 0, Y: 1.4, Z: 0.3},
				{X: 0, Y: 1, Z: 0},
			},
		}},
	}}

	glbBytes, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	p := filepath.Join(dir, "rig.glb")
	if err := os.WriteFile(p, glbBytes, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func TestVATCommandJSONAndArtifacts(t *testing.T) {
	dir := t.TempDir()
	rigPath := writeTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat-out")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"vat", rigPath, "-out-dir", outDir, "-clip", "walk", "-fps", "10", "-bit-depth", "16", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln vat exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var res vatResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal stdout JSON: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "vat" {
		t.Fatalf("unexpected envelope: %+v", res.result)
	}
	if res.Clip != "walk" || res.VertexCount != 4 || res.FrameCount != 10 || res.FPS != 10 || res.TexWidth != 4 || res.TexHeight != 10 || res.RowsPerFrame != 1 || res.DeltaMode || res.BitDepth != 16 {
		t.Fatalf("unexpected vatResult: %+v", res)
	}

	// Verify vat.json on disk.
	metaRaw, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatalf("read vat.json: %v", err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		t.Fatalf("unmarshal vat.json: %v", err)
	}
	if meta.Clip != "walk" || meta.PosTexture != "pos.png" || meta.NormTexture != "norm.png" || meta.MeshFile != "mesh.glb" {
		t.Fatalf("unexpected vat.json: %+v", meta)
	}

	// Verify pos.png and norm.png decode as 16-bit PNGs with exact dimensions.
	for _, name := range []string{"pos.png", "norm.png"} {
		raw, err := os.ReadFile(filepath.Join(outDir, name))
		if err != nil {
			t.Fatalf("read %s: %v", name, err)
		}
		img, err := png.Decode(bytes.NewReader(raw))
		if err != nil {
			t.Fatalf("decode %s: %v", name, err)
		}
		switch img.(type) {
		case *image.NRGBA64, *image.RGBA64:
		default:
			t.Errorf("%s decoded as %T, want 16-bit *image.NRGBA64 or *image.RGBA64", name, img)
		}
		if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 10 {
			t.Errorf("%s size = %dx%d, want 4x10", name, b.Dx(), b.Dy())
		}
	}

	// Verify mesh.glb has 0 skins, 0 animations, preserved UV0, and valid UV2.
	meshRaw, err := os.ReadFile(filepath.Join(outDir, "mesh.glb"))
	if err != nil {
		t.Fatalf("read mesh.glb: %v", err)
	}
	doc, err := gltf.Load(meshRaw, nil)
	if err != nil {
		t.Fatalf("gltf.Load mesh.glb: %v", err)
	}
	if len(doc.Skins) != 0 || len(doc.Animations) != 0 {
		t.Errorf("mesh.glb skins=%d animations=%d, want 0, 0", len(doc.Skins), len(doc.Animations))
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 4 || len(prim.TexCoords1) != 4 {
		t.Fatalf("UV counts: UV0=%d UV2=%d, want 4, 4", len(prim.TexCoords0), len(prim.TexCoords1))
	}
	if math.Abs(float64(prim.TexCoords0[0].X-0.25)) > 1e-6 || math.Abs(float64(prim.TexCoords0[0].Y-0.25)) > 1e-6 {
		t.Errorf("UV0[0] = %v, want (0.25, 0.25)", prim.TexCoords0[0])
	}
}

func TestVATCommandDelta8BitAndErrors(t *testing.T) {
	dir := t.TempDir()
	rigPath := writeTestRiggedGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "vat-delta")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"vat", rigPath, "-out-dir", outDir, "-delta", "-bit-depth", "8", "-frames", "5"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln vat -delta exit=%d stderr=%s", code, stderr.String())
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "pos.png"))
	if err != nil {
		t.Fatalf("read pos.png: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode pos.png: %v", err)
	}
	if b := img.Bounds(); b.Dx() != 4 || b.Dy() != 5 {
		t.Errorf("pos.png size = %dx%d, want 4x5", b.Dx(), b.Dy())
	}

	// Usage error on invalid bit-depth.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"vat", rigPath, "-bit-depth", "24"}, nil, &stdout, &stderr); code != ExitUsage {
		t.Errorf("invalid bit-depth exit=%d, want %d", code, ExitUsage)
	}

	// Missing clip returns ExitFailed with JSON envelope when -json is set.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"vat", rigPath, "-clip", "missing", "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Errorf("missing clip exit=%d, want %d", code, ExitFailed)
	}
	var failRes result
	if err := json.Unmarshal(stdout.Bytes(), &failRes); err != nil {
		t.Fatalf("unmarshal failure JSON: %v", err)
	}
	if failRes.OK || failRes.Error == "" {
		t.Errorf("expected ok=false with error message, got %+v", failRes)
	}
}
