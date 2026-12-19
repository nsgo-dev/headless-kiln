package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func msphWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -1, Y: -1, Z: -1},
		{X: 1, Y: -1, Z: -1},
		{X: 1, Y: 1, Z: -1},
		{X: -1, Y: 1, Z: -1},
		{X: -1, Y: -1, Z: 1},
		{X: 1, Y: -1, Z: 1},
		{X: 1, Y: 1, Z: 1},
		{X: -1, Y: 1, Z: 1},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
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
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "clay",
							BaseColor: math3d.Vec4{X: 0.75, Y: 0.6, Z: 0.5, W: 1},
							Roughness: 0.6,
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

func TestMeshSpherizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outSphere := filepath.Join(dir, "cube-sphere.glb")
	msphWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshspherize", inPath,
		"-shape", "sphere",
		"-factor", "1",
		"-radius", "1",
		"-center", "bounds",
		"-recompute-normals",
		"-json",
		"-o", outSphere,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshspherize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msphResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshspherize" || doc.Output != outSphere ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 36 ||
		doc.Shape != "sphere" || math.Abs(doc.Factor-1.0) > 1e-9 ||
		math.Abs(doc.TargetRadius-1.0) > 1e-6 || math.Abs(doc.MeanRadiusAfter-1.0) > 1e-5 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive maxDisplacement, got %v", doc.MaxDisplacement)
	}

	data, err := os.ReadFile(outSphere)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with cylinder shape.
	outCyl := filepath.Join(dir, "cube-cyl.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshspherize", inPath,
		"-shape", "cylinder",
		"-axis", "y",
		"-radius", "1.5",
		"-axes", "xz",
		"-o", outCyl,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshspherize cylinder exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCyl) || !strings.Contains(stdout.String(), "shape=cylinder") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSpherizeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	msphWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshspherize"},
		{"meshspherize", inPath},
		{"meshspherize", inPath, "-shape", "cone", "-o", outPath},
		{"meshspherize", inPath, "-factor", "2.5", "-o", outPath},
		{"meshspherize", inPath, "-factor", "-1.5", "-o", outPath},
		{"meshspherize", inPath, "-factor", "NaN", "-o", outPath},
		{"meshspherize", inPath, "-radius", "-1", "-o", outPath},
		{"meshspherize", inPath, "-radius", "NaN", "-o", outPath},
		{"meshspherize", inPath, "-axis", "w", "-o", outPath},
		{"meshspherize", inPath, "-axes", "xyw", "-o", outPath},
		{"meshspherize", inPath, "-axes", "", "-o", outPath},
		{"meshspherize", inPath, "-center", "world", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should fail with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshspherize", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing file: got exit %d, want ExitFailed", code)
	}
}
