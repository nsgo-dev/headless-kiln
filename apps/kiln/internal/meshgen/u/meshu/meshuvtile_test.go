package meshu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func muvtlWriteTestQuadGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 2, Y: 0, Z: 0},
			{X: 2, Y: 2, Z: 0},
			{X: 0, Y: 2, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.0, Y: 0.0},
			{X: 1.0, Y: 0.0},
			{X: 1.0, Y: 1.0},
			{X: 0.0, Y: 1.0},
		},
		UV2s: []math3d.Vec2{
			{X: 0.0, Y: 0.0},
			{X: 0.5, Y: 0.0},
			{X: 0.5, Y: 0.5},
			{X: 0.0, Y: 0.5},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("wall")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"wall": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "wall",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "BrickWall",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshUVTileCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "wall-tiled.glb")
	muvtlWriteTestQuadGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvtile", inPath,
		"-texel-density", "1024",
		"-tex-size", "1024",
		"-repeat-u", "2",
		"-repeat-v", "1",
		"-udim", "1002",
		"-match", "brick",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvtile exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvtlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvtile" || doc.Output != outPath ||
		doc.Vertices != 4 || doc.Triangles != 2 || doc.UVChannel != 0 || doc.UDIM != 1002 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.TexelDensityBefore-512.0) > 1e-3 || math.Abs(doc.ScaleFactorApplied-2.0) > 1e-3 {
		t.Fatalf("unexpected texel density calibration: before=%v scale=%v", doc.TexelDensityBefore, doc.ScaleFactorApplied)
	}
	// [0,1] * 2 (TD) * (2, 1) (repeat) + (1, 0) (UDIM 1002) -> U in [1, 5], V in [0, 2]
	if math.Abs(doc.UVMin[0]-1.0) > 1e-4 || math.Abs(doc.UVMax[0]-5.0) > 1e-4 ||
		math.Abs(doc.UVMin[1]-0.0) > 1e-4 || math.Abs(doc.UVMax[1]-2.0) > 1e-4 {
		t.Fatalf("unexpected UV bounds: min=%v max=%v", doc.UVMin, doc.UVMax)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	loaded, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 || len(loaded.Meshes[0].Primitives[0].TexCoords0) != 4 {
		t.Fatalf("reloaded GLB missing TEXCOORD_0")
	}

	// Plain text run on UV channel 1.
	outCh1 := filepath.Join(dir, "wall-ch1.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshuvtile", inPath,
		"-uv-channel", "1",
		"-udim", "1012",
		"-o", outCh1,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvtile ch1 exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCh1) || !strings.Contains(stdout.String(), "ch=1") || !strings.Contains(stdout.String(), "udim=1012") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshUVTileCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "out.glb")
	muvtlWriteTestQuadGLB(t, inPath)

	cases := [][]string{
		{"meshuvtile"},
		{"meshuvtile", inPath},
		{"meshuvtile", inPath, "-uv-channel", "2", "-o", outPath},
		{"meshuvtile", inPath, "-texel-density", "-1", "-o", outPath},
		{"meshuvtile", inPath, "-tex-size", "8", "-o", outPath},
		{"meshuvtile", inPath, "-repeat-u", "0", "-o", outPath},
		{"meshuvtile", inPath, "-repeat-v", "0", "-o", outPath},
		{"meshuvtile", inPath, "-udim", "999", "-o", outPath},
		{"meshuvtile", inPath, "-udim", "1101", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Non-existent input returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshuvtile", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: exit %d, want %d", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "meshuvtile" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
