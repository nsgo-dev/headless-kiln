package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"

	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene"
)

func dynpaintRun(t *testing.T, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Run(append([]string{"dynpaint"}, args...), nil, &stdout, &stderr)
	return code, stdout.String(), stderr.String()
}

func TestDynpaintCLIImageSequenceFinalAndVertex(t *testing.T) {
	dir := t.TempDir()
	canvas := filepath.Join(dir, "ground.glb")
	writeTransformedTestGLB(t, canvas, "ground", makeCLISubdivFlatGrid(8, 8), math3d.TransformIdentity())
	route := "0.1,0,0.5;0.9,0,0.5"

	seq := filepath.Join(dir, "seq")
	code, out, errOut := dynpaintRun(t, "-canvas", canvas, "-path", route, "-radius", "0.15", "-size", "32", "-frames", "3", "-out-dir", seq, "-json")
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	var doc dynpaintResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if !doc.OK || doc.Brush != "" || doc.DynPaintReport.Brush != "path" || len(doc.Images) != 3 || doc.Painted == 0 {
		t.Fatalf("unexpected result: %+v", doc)
	}
	for i, want := range []string{"paint-0001.png", "paint-0002.png", "paint-0003.png"} {
		if filepath.Base(doc.Images[i]) != want {
			t.Fatalf("image %d is %s, want %s", i, doc.Images[i], want)
		}
	}

	// -final writes only the last frame, byte-identical to the sequence's last one and across runs.
	for _, d := range []string{"final1", "final2"} {
		code, _, errOut = dynpaintRun(t, "-canvas", canvas, "-path", route, "-radius", "0.15", "-size", "32", "-frames", "3", "-final", "-out-dir", filepath.Join(dir, d))
		if code != ExitOK {
			t.Fatalf("final exit=%d stderr=%s", code, errOut)
		}
	}
	last, _ := os.ReadFile(filepath.Join(seq, "paint-0003.png"))
	f1, _ := os.ReadFile(filepath.Join(dir, "final1", "paint.png"))
	f2, _ := os.ReadFile(filepath.Join(dir, "final2", "paint.png"))
	if len(f1) == 0 || !bytes.Equal(f1, f2) || !bytes.Equal(f1, last) {
		t.Fatalf("final frames differ (%d, %d, %d bytes)", len(f1), len(f2), len(last))
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "final1")); len(entries) != 1 {
		t.Fatalf("-final wrote %d files", len(entries))
	}

	glb := filepath.Join(dir, "wet.glb")
	code, out, errOut = dynpaintRun(t, "-canvas", canvas, "-path", route, "-surface", "wetmap", "-dry", "5", "-format", "vertex", "-frames", "4", "-o", glb)
	if code != ExitOK {
		t.Fatalf("vertex exit=%d stderr=%s", code, errOut)
	}
	if !strings.Contains(out, "wet.glb (wetmap vertex, 4 frames") {
		t.Fatalf("unexpected summary: %s", out)
	}
	sc, ds, err := loadMeshInput(glb)
	if err != nil || len(ds) > 0 || sc == nil || sc.Built == nil {
		t.Fatalf("reload: %v %v", err, ds)
	}
	if cols := sc.Built.Drawables[0].Parts[0].VertexColors; len(cols) != 81 {
		t.Fatalf("COLOR_0 has %d entries, want 81", len(cols))
	}
}

func TestDynpaintCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	canvas := filepath.Join(dir, "ground.glb")
	writeTransformedTestGLB(t, canvas, "ground", makeCLISubdivFlatGrid(2, 2), math3d.TransformIdentity())
	cases := [][]string{
		{"-path", "0,0,0"},
		{"-canvas", canvas},
		{"-canvas", canvas, "-path", "0,0,0", "-brush", canvas},
		{"-canvas", canvas, "-path", "0,0"},
		{"-canvas", canvas, "-path", "0,0,0", "-surface", "waves"},
		{"-canvas", canvas, "-path", "0,0,0", "-brush-mode", "touch"},
		{"-canvas", canvas, "-path", "0,0,0", "-falloff", "sharp"},
		{"-canvas", canvas, "-path", "0,0,0", "-radius", "0"},
		{"-canvas", canvas, "-path", "0,0,0", "-dry", "1"},
		{"-canvas", canvas, "-path", "0,0,0", "-clip", "roll"},
		{"-canvas", canvas, "-brush", canvas, "-spline"},
		{"-canvas", canvas, "-path", "0,0,0", "-o", "x.glb"},
		{"-canvas", canvas, "-path", "0,0,0", "-format", "vertex", "-final"},
		{"-canvas", canvas, "-path", "0,0,0", "-format", "vertex", "-o", "x.png"},
		{"-canvas", canvas, "-path", "0,0,0", "-size", "4"},
		{"-canvas", canvas, "-path", "0,0,0", "-color", "red"},
		{"-canvas", canvas, "-path", "0,0,0", "-substeps", "-2"},
		{"-canvas", canvas, "-brush-node", "[", "-format", "vertex"},
		{"-canvas", canvas, "-path", "0,0,0", "extra"},
	}
	for _, args := range cases {
		if code, out, errOut := dynpaintRun(t, args...); code != ExitUsage {
			t.Errorf("%v: exit=%d, want usage (stdout=%s stderr=%s)", args, code, out, errOut)
		}
	}
}

func TestDynpaintCLIBrushNodeFromCanvasFile(t *testing.T) {
	dir := t.TempDir()
	both := filepath.Join(dir, "scene.glb")
	root := scene3d.NewNode("main")
	ground := scene3d.NewNode("ground")
	ground.SetPosition(math3d.Vec3{X: -0.5, Z: -0.5})
	wheel := scene3d.NewNode("wheel")
	_ = root.AddChild(ground)
	_ = root.AddChild(wheel)
	mat := scenemodel.Material{BaseColor: math3d.Vec4{X: 1, Y: 1, Z: 1, W: 1}, Roughness: 0.5}
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ground": ground, "wheel": wheel},
		Drawables: []*scenemodel.Drawable{
			{Node: ground, Object: "ground", Parts: []scenemodel.Part{{Mesh: makeCLISubdivFlatGrid(4, 4), MeshID: 1, Material: mat, MaterialID: 1}}},
			{Node: wheel, Object: "wheel", Parts: []scenemodel.Part{{Mesh: makeCLILODSphereMesh(8, 16, 0.1), MeshID: 2, Material: mat, MaterialID: 1}}},
		},
		Meshes: 2, Materials: 1,
	}
	anims := []scenemodel.GLBAnimation{{
		Name:  "roll",
		Times: []float32{0, 1},
		Channels: []scenemodel.GLBChannel{{
			Node: wheel, Path: scenemodel.GLBPathTranslation,
			Translations: []math3d.Vec3{{X: -0.4}, {X: 0.4}},
		}},
	}}
	data, err := scene.EncodeGLBFull(b, anims)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(both, data, 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := dynpaintRun(t, "-canvas", both, "-brush-node", "wheel", "-brush-mode", "volume", "-size", "32", "-final", "-out-dir", filepath.Join(dir, "maps"), "-json")
	if code != ExitOK {
		t.Fatalf("exit=%d stderr=%s stdout=%s", code, errOut, out)
	}
	var doc dynpaintResult
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Clip != "roll" || doc.Frames != 31 || doc.Painted == 0 || doc.BrushTriangles == 0 {
		t.Fatalf("unexpected report: %+v", doc.DynPaintReport)
	}
	// Only the ground is canvas: its 25 vertices.
	code, out, _ = dynpaintRun(t, "-canvas", both, "-brush-node", "wh*", "-format", "vertex", "-o", filepath.Join(dir, "v.glb"), "-json")
	if err := json.Unmarshal([]byte(out), &doc); code != ExitOK || err != nil || doc.Samples != 25 {
		t.Fatalf("vertex canvas: exit=%d samples=%d", code, doc.Samples)
	}
	if code, _, _ := dynpaintRun(t, "-canvas", both, "-brush-node", "nothing*", "-final", "-out-dir", filepath.Join(dir, "none")); code != ExitFailed {
		t.Fatalf("unmatched -brush-node: exit=%d, want failure", code)
	}
}
