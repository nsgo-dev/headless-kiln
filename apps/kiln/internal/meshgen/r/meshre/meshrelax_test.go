package meshre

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

func mrlxWriteTestGridGLB(t *testing.T, path string, n int) {
	t.Helper()
	positions := make([]math3d.Vec3, 0, n*n)
	for iz := range n {
		for ix := range n {
			spike := float32(0.2)
			if (ix+iz)%2 == 0 {
				spike = -0.2
			}
			positions = append(positions, math3d.Vec3{
				X: float32(ix),
				Y: spike,
				Z: float32(iz),
			})
		}
	}
	var indices []uint32
	for iz := range n - 1 {
		for ix := range n - 1 {
			v00 := uint32(iz*n + ix)
			v10 := uint32(iz*n + ix + 1)
			v01 := uint32((iz+1)*n + ix)
			v11 := uint32((iz+1)*n + ix + 1)
			indices = append(indices, v00, v01, v11, v00, v11, v10)
		}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("terrain")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"terrain": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "terrain",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "ground",
							BaseColor: math3d.Vec4{X: 0.45, Y: 0.5, Z: 0.4, W: 1},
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

func TestMeshRelaxCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "terrain.glb")
	outPath := filepath.Join(dir, "terrain-relaxed.glb")
	mrlxWriteTestGridGLB(t, inPath, 5)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshrelax", inPath,
		"-method", "taubin",
		"-iterations", "8",
		"-factor", "0.5",
		"-axes", "xyz",
		"-pin-boundaries",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrelax exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrlxResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshrelax" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.UniquePositions != 25 ||
		doc.BoundaryVerticesPinned != 16 || doc.Method != "taubin" ||
		doc.Iterations != 8 || math.Abs(doc.Factor-0.5) > 1e-9 ||
		doc.Axes != "xyz" || !doc.PinBoundaries || !doc.RecomputeNormals {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 || doc.MeanDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got max=%v mean=%v", doc.MaxDisplacement, doc.MeanDisplacement)
	}
	if math.Abs(doc.BoundsMin[0]) > 1e-5 || math.Abs(doc.BoundsMax[0]-4) > 1e-5 {
		t.Fatalf("unexpected X bounds: min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with laplacian on Y axis and unpinned boundaries.
	outLap := filepath.Join(dir, "terrain-lap.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshrelax", inPath,
		"-method", "laplacian",
		"-iterations", "4",
		"-factor", "0.4",
		"-axes", "y",
		"-pin-boundaries=false",
		"-o", outLap,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshrelax plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outLap) ||
		!strings.Contains(stdout.String(), "method=laplacian") ||
		!strings.Contains(stdout.String(), "axes=y") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshRelaxCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "terrain.glb")
	outPath := filepath.Join(dir, "out.glb")
	mrlxWriteTestGridGLB(t, inPath, 3)

	cases := [][]string{
		{"meshrelax"},
		{"meshrelax", inPath},
		{"meshrelax", inPath, "-method", "unknown", "-o", outPath},
		{"meshrelax", inPath, "-method", "", "-o", outPath},
		{"meshrelax", inPath, "-iterations", "0", "-o", outPath},
		{"meshrelax", inPath, "-iterations", "101", "-o", outPath},
		{"meshrelax", inPath, "-factor", "0", "-o", outPath},
		{"meshrelax", inPath, "-factor", "0.005", "-o", outPath},
		{"meshrelax", inPath, "-factor", "1.5", "-o", outPath},
		{"meshrelax", inPath, "-factor", "NaN", "-o", outPath},
		{"meshrelax", inPath, "-axes", "xyw", "-o", outPath},
		{"meshrelax", inPath, "-axes", "", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
