package meshcr

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mcrsWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -1, Y: -1, Z: -1},
			{X: 1, Y: -1, Z: -1},
			{X: 1, Y: 1, Z: -1},
			{X: -1, Y: 1, Z: -1},
			{X: -1, Y: -1, Z: 1},
			{X: 1, Y: -1, Z: 1},
			{X: 1, Y: 1, Z: 1},
			{X: -1, Y: 1, Z: 1},
		},
		Normals: []math3d.Vec3{
			{X: -0.57735, Y: -0.57735, Z: -0.57735},
			{X: 0.57735, Y: -0.57735, Z: -0.57735},
			{X: 0.57735, Y: 0.57735, Z: -0.57735},
			{X: -0.57735, Y: 0.57735, Z: -0.57735},
			{X: -0.57735, Y: -0.57735, Z: 0.57735},
			{X: 0.57735, Y: -0.57735, Z: 0.57735},
			{X: 0.57735, Y: 0.57735, Z: 0.57735},
			{X: -0.57735, Y: 0.57735, Z: 0.57735},
		},
		Indices: []uint32{
			4, 5, 6, 4, 6, 7,
			1, 0, 3, 1, 3, 2,
			5, 1, 2, 5, 2, 6,
			0, 4, 7, 0, 7, 3,
			7, 6, 2, 7, 2, 3,
			0, 1, 5, 0, 5, 4,
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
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

func TestMeshCreaseCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "creased.glb")
	mcrsWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcrease", inPath,
		"-angle", "30",
		"-weight", "area-angle",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcrease exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcrsResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcrease" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesBefore != 8 || doc.VerticesAfter != 24 ||
		doc.Triangles != 12 || doc.CreaseEdges != 12 || doc.SmoothEdges != 6 ||
		doc.AngleDeg != 30.0 || doc.Weight != "area-angle" {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives[0].Positions) != 24 {
		t.Fatalf("unexpected output glb primitive vertex count")
	}

	// Plain text run with smooth angle 180.
	outPlain := filepath.Join(dir, "smooth.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcrease", outPath,
		"-angle", "180",
		"-weight", "uniform",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcrease plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "crease=0") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCreaseCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcrsWriteTestCubeGLB(t, inPath)

	usageCases := [][]string{
		{"meshcrease"},
		{"meshcrease", inPath},
		{"meshcrease", inPath, inPath, "-o", outPath},
		{"meshcrease", inPath, "-angle", "-5", "-o", outPath},
		{"meshcrease", inPath, "-angle", "200", "-o", outPath},
		{"meshcrease", inPath, "-weight", "bogus", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshcrease", filepath.Join(dir, "missing.glb"), "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
