package meshj

import (
	"bytes"
	"encoding/json"
	"math"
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

func mjtrWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	// 8 vertices of a unit cube [0,1]^3 with 12 triangles.
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 1, Z: 1},
		{X: 0, Y: 1, Z: 1},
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
	node := scene3d.NewNode("rock")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"rock": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "rock",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
							Roughness: 0.85,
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

func TestMeshJitterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rock.glb")
	outPath := filepath.Join(dir, "rock-jittered.glb")
	mjtrWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshjitter", inPath,
		"-amount", "0.08",
		"-mode", "normal",
		"-uniformity", "0.5",
		"-frequency", "2.5",
		"-seed", "17",
		"-lock-base",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjitter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mjtrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshjitter" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 36 || doc.UniquePositions != 8 ||
		doc.VerticesLocked != 18 || doc.Mode != "normal" || doc.Seed != 17 ||
		math.Abs(doc.Amount-0.08) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected locked base BoundsMin[1]=0, got %v", doc.BoundsMin[1])
	}
	if doc.MaxDisplacement <= 0 || doc.MeanDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got max=%v mean=%v", doc.MaxDisplacement, doc.MeanDisplacement)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run in axes mode.
	outAxes := filepath.Join(dir, "rock-axes.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshjitter", inPath,
		"-amount", "0.04",
		"-mode", "axes",
		"-axes", "xz",
		"-seed", "5",
		"-o", outAxes,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshjitter plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAxes) || !strings.Contains(stdout.String(), "mode=axes") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshJitterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "rock.glb")
	outPath := filepath.Join(dir, "out.glb")
	mjtrWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshjitter"},
		{"meshjitter", inPath},
		{"meshjitter", inPath, "-amount", "0", "-o", outPath},
		{"meshjitter", inPath, "-amount", "-0.1", "-o", outPath},
		{"meshjitter", inPath, "-amount", "NaN", "-o", outPath},
		{"meshjitter", inPath, "-mode", "invalid", "-o", outPath},
		{"meshjitter", inPath, "-axes", "xyw", "-o", outPath},
		{"meshjitter", inPath, "-axes", "", "-o", outPath},
		{"meshjitter", inPath, "-uniformity", "-0.1", "-o", outPath},
		{"meshjitter", inPath, "-uniformity", "1.5", "-o", outPath},
		{"meshjitter", inPath, "-frequency", "0", "-o", outPath},
		{"meshjitter", inPath, "-frequency", "-1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
