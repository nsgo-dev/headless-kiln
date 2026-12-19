package meshsh

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mshrWriteTestWallGLB(t *testing.T, path string) {
	t.Helper()
	// 1x2x1 box resting on y=0.
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 2, Z: 0},
		{X: 0, Y: 2, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 2, Z: 1},
		{X: 0, Y: 2, Z: 1},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		3, 7, 6, 3, 6, 2, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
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
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "concrete",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.8,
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

func TestMeshShearCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "wall-sheared.glb")
	mshrWriteTestWallGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshshear", inPath,
		"-axis", "y",
		"-shear-axis", "x",
		"-angle", "45",
		"-pivot", "min",
		"-limit-min", "0",
		"-limit-max", "1",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mshrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshshear" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 36 ||
		doc.Axis != "y" || doc.ShearAxis != "x" || doc.Pivot != "min" ||
		math.Abs(doc.Factor-1.0) > 1e-6 || math.Abs(doc.MaxDisplacement-2.0) > 1e-4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[0]-0.0) > 1e-4 || math.Abs(doc.BoundsMax[0]-3.0) > 1e-4 {
		t.Fatalf("expected X bounds [0, 3], got [%v, %v]", doc.BoundsMin[0], doc.BoundsMax[0])
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with default auto shear-axis and center pivot.
	outCenter := filepath.Join(dir, "wall-center.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshshear", inPath,
		"-axis", "z",
		"-factor", "0.5",
		"-pivot", "center",
		"-o", outCenter,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshear plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCenter) || !strings.Contains(stdout.String(), "axis=z->x") || !strings.Contains(stdout.String(), "pivot=center") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshShearCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "wall.glb")
	outPath := filepath.Join(dir, "out.glb")
	mshrWriteTestWallGLB(t, inPath)

	cases := [][]string{
		{"meshshear"},
		{"meshshear", inPath},
		{"meshshear", inPath, "-axis", "y", "-shear-axis", "y", "-o", outPath},
		{"meshshear", inPath, "-axis", "w", "-o", outPath},
		{"meshshear", inPath, "-shear-axis", "w", "-o", outPath},
		{"meshshear", inPath, "-angle", "85", "-o", outPath},
		{"meshshear", inPath, "-angle", "-85", "-o", outPath},
		{"meshshear", inPath, "-angle", "NaN", "-o", outPath},
		{"meshshear", inPath, "-factor", "NaN", "-o", outPath},
		{"meshshear", inPath, "-pivot", "top", "-o", outPath},
		{"meshshear", inPath, "-limit-min", "0.5", "-limit-max", "0.5", "-o", outPath},
		{"meshshear", inPath, "-limit-min", "0.8", "-limit-max", "0.2", "-o", outPath},
		{"meshshear", inPath, "-limit-min", "-0.1", "-o", outPath},
		{"meshshear", inPath, "-limit-max", "1.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should exit with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshshear", filepath.Join(dir, "missing.glb"), "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
