package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/media/mediaexr"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/cloth/sceneclothproxy"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

// writeTestRigidGLBForVAT writes two rigid quads with a "spin" clip turning one of them and a "lift" clip raising the other and setting it back down.
func writeTestRigidGLBForVAT(t *testing.T, dir string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	a := scene3d.NewNode("shard_a")
	b := scene3d.NewNode("shard_b")
	b.SetPosition(math3d.Vec3{X: 2})
	quad := func() render3d.Mesh {
		n := math3d.Vec3{Z: 1}
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: -0.5, Y: -0.5}, {X: 0.5, Y: -0.5}, {X: -0.5, Y: 0.5}, {X: 0.5, Y: 0.5}},
			Normals:   []math3d.Vec3{n, n, n, n},
			UVs:       []math3d.Vec2{{}, {X: 1}, {Y: 1}, {X: 1, Y: 1}},
			Indices:   []uint32{0, 1, 2, 1, 3, 2},
		}
	}
	var drawables []*scenemodel.Drawable
	for i, n := range []*scene3d.Node{a, b} {
		if err := root.AddChild(n); err != nil {
			t.Fatalf("AddChild: %v", err)
		}
		drawables = append(drawables, &scenemodel.Drawable{Node: n, Object: n.Name, Parts: []scenemodel.Part{{Mesh: quad(), MeshID: uint32(i + 1), MaterialID: uint32(i + 1)}}})
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"shard_a": a, "shard_b": b},
		Drawables: drawables,
		Meshes:    2,
		Materials: 2,
	}
	anims := []scenemodel.GLBAnimation{
		{Name: "spin", Times: []float32{0, 1}, Channels: []scenemodel.GLBChannel{{
			Node: a, Path: scenemodel.GLBPathRotation,
			Rotations: []math3d.Quat{math3d.QuatIdentity(), math3d.QuatFromAxisAngle(math3d.Vec3{Y: 1}, math.Pi/2)},
		}}},
		{Name: "lift", Times: []float32{0, 0.5, 1}, Channels: []scenemodel.GLBChannel{{
			Node: b, Path: scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{{X: 2}, {X: 2, Y: 1}, {X: 2}},
		}}},
	}
	glb, err := sceneexportglb.EncodeGLBFull(built, anims)
	if err != nil {
		t.Fatalf("EncodeGLBFull: %v", err)
	}
	p := filepath.Join(dir, "shards.glb")
	if err := os.WriteFile(p, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func TestVATCommandRigidClipsEXR(t *testing.T) {
	dir := t.TempDir()
	in := writeTestRigidGLBForVAT(t, dir)
	outDir := filepath.Join(dir, "out")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"vat", in, "-mode", "rigid", "-clips", "spin, lift", "-fps", "10", "-format", "exr-float", "-out-dir", outDir, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("exit %d, stdout %s, stderr %s", code, stdout.String(), stderr.String())
	}
	var res clitexpack.VatResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal: %v\n%s", err, stdout.String())
	}
	if res.Mode != "rigid" || res.Format != "exr-float" || res.PieceCount != 2 || res.TexWidth != 2 || res.FrameCount != 20 || res.PosTexture != "pos.exr" || res.RotTexture != "rot.exr" || res.NormTexture != "" {
		t.Fatalf("unexpected result: %+v", res)
	}
	if len(res.Clips) != 2 || res.Clips[0].Name != "spin" || res.Clips[0].Loop || res.Clips[1].Name != "lift" || res.Clips[1].StartRow != 10 || !res.Clips[1].Loop {
		t.Fatalf("clip table = %+v", res.Clips)
	}

	metaRaw, err := os.ReadFile(filepath.Join(outDir, "vat.json"))
	if err != nil {
		t.Fatalf("read vat.json: %v", err)
	}
	var meta sceneclothproxy.VATMetadata
	if err := json.Unmarshal(metaRaw, &meta); err != nil {
		t.Fatalf("unmarshal vat.json: %v", err)
	}
	if meta.Decode.Vertex == "" || meta.Decode.Rotation == "" || meta.Decode.Mesh == "" || len(meta.Clips) != 2 {
		t.Fatalf("vat.json lacks the decoding contract: %s", metaRaw)
	}
	for _, name := range []string{"pos.exr", "rot.exr", "mesh.glb"} {
		if _, err := os.Stat(filepath.Join(outDir, name)); err != nil {
			t.Fatalf("missing %s: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outDir, "norm.exr")); err == nil {
		t.Fatal("rigid bundle wrote norm.exr")
	}
	f, err := os.Open(filepath.Join(outDir, "pos.exr"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	w, h, ch, err := mediaexr.DecodeMultiLayerEXR(f)
	if err != nil {
		t.Fatalf("decode pos.exr: %v", err)
	}
	// Row 15 is frame 5 of lift (t = 0.5): shard_b's pivot is at its peak, (2, 1, 0).
	if w != 2 || h != 20 || math.Abs(float64(ch["R"][15*2+1])-2) > 1e-5 || math.Abs(float64(ch["G"][15*2+1])-1) > 1e-5 {
		t.Fatalf("pos.exr %dx%d, lift frame 5 shard_b = (%v, %v)", w, h, ch["R"][15*2+1], ch["G"][15*2+1])
	}
}

func TestVATCommandModeFlagErrors(t *testing.T) {
	dir := t.TempDir()
	in := writeTestRigidGLBForVAT(t, dir)
	for _, args := range [][]string{
		{"-mode", "cloth"},
		{"-mode", "rigid", "-delta"},
		{"-clip", "spin", "-clips", "lift"},
		{"-clips", "spin,,lift"},
		{"-format", "tiff"},
		{"-format", "png8", "-bit-depth", "16"},
	} {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(append([]string{"vat", in}, args...), nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Errorf("%v: exit %d, want %d (%s)", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
