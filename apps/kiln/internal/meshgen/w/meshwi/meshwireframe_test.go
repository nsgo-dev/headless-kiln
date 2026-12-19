package meshwi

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

func mwfrWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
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
	node := scene3d.NewNode("cage")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cage": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cage",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "frame",
							BaseColor: math3d.Vec4{X: 0.4, Y: 0.7, Z: 0.9, W: 1},
							Metallic:  0.8,
							Roughness: 0.3,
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

func TestMeshWireframeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-wire.glb")
	mwfrWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshwireframe", inPath,
		"-radius", "0.025",
		"-sides", "6",
		"-crease", "10",
		"-hubs=true",
		"-replace=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwireframe exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwfrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshwireframe" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.EdgesTotal != 18 || doc.EdgesEmitted != 12 ||
		doc.HubsEmitted != 8 || doc.TrianglesBefore != 12 || doc.Sides != 6 ||
		math.Abs(doc.Radius-0.025) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	wantTris := 12*(4*6) + 8*8
	if doc.TrianglesAfter != wantTris {
		t.Fatalf("TrianglesAfter=%d, want %d", doc.TrianglesAfter, wantTris)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run overlaying struts on the original cube without hubs.
	outOverlay := filepath.Join(dir, "cube-overlay.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshwireframe", inPath,
		"-radius", "0.02",
		"-sides", "4",
		"-replace=false",
		"-hubs=false",
		"-o", outOverlay,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshwireframe plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outOverlay) || !strings.Contains(stdout.String(), "18/18 edges") || !strings.Contains(stdout.String(), "0 hubs") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWireframeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mwfrWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshwireframe"},
		{"meshwireframe", inPath},
		{"meshwireframe", inPath, "-radius", "0", "-o", outPath},
		{"meshwireframe", inPath, "-radius", "-0.01", "-o", outPath},
		{"meshwireframe", inPath, "-radius", "NaN", "-o", outPath},
		{"meshwireframe", inPath, "-sides", "2", "-o", outPath},
		{"meshwireframe", inPath, "-sides", "25", "-o", outPath},
		{"meshwireframe", inPath, "-crease", "-5", "-o", outPath},
		{"meshwireframe", inPath, "-crease", "185", "-o", outPath},
		{"meshwireframe", inPath, "-crease", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file should exit with ExitFailed.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshwireframe", filepath.Join(dir, "missing.glb"), "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
