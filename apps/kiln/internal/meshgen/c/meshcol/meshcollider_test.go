package meshcol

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

func mcolWriteTestPropGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 2, Y: 0, Z: 0},
		{X: 2, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 2, Y: 0, Z: 1},
		{X: 2, Y: 1, Z: 1},
		{X: 0, Y: 1, Z: 1},
	}
	indices := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "crate",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material:   scenemodel.Material{Name: "wood"},
			}},
		}},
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

func TestMeshColliderCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outHull := filepath.Join(dir, "crate-hull.glb")
	mcolWriteTestPropGLB(t, inPath)

	// JSON hull run with custom Unreal-style UCX_ name and margin.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcollider", inPath,
		"-shape", "hull",
		"-margin", "0.05",
		"-name", "UCX_crate",
		"-json",
		"-o", outHull,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcollider exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcolResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcollider" || doc.Output != outHull ||
		doc.Shape != "hull" || math.Abs(doc.Margin-0.05) > 1e-9 ||
		doc.VerticesBefore < 8 || doc.VerticesAfter != 8 ||
		doc.TrianglesBefore != 12 || doc.TrianglesAfter != 12 ||
		math.Abs(doc.Volume-2.541) > 1e-3 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outHull)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	g, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	foundNode := false
	for _, n := range g.Nodes {
		if n.Name == "UCX_crate" {
			foundNode = true
			break
		}
	}
	if !foundNode {
		t.Fatalf("output GLB missing node UCX_crate")
	}

	// Plain text capsule run along X axis.
	outCap := filepath.Join(dir, "crate-capsule.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcollider", inPath,
		"-shape", "capsule",
		"-axis", "x",
		"-segments", "12",
		"-o", outCap,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcollider capsule exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCap) || !strings.Contains(stdout.String(), "shape=capsule") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshColliderCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcolWriteTestPropGLB(t, inPath)

	cases := [][]string{
		{"meshcollider"},
		{"meshcollider", inPath},
		{"meshcollider", inPath, "-shape", "cone", "-o", outPath},
		{"meshcollider", inPath, "-margin", "-0.1", "-o", outPath},
		{"meshcollider", inPath, "-margin", "NaN", "-o", outPath},
		{"meshcollider", inPath, "-segments", "5", "-o", outPath},
		{"meshcollider", inPath, "-segments", "65", "-o", outPath},
		{"meshcollider", inPath, "-axis", "w", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
