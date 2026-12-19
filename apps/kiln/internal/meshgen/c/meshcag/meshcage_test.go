package meshcag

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

func mcagWriteTestCubeGLB(t *testing.T, path string, scale, bumpCorner float32) {
	t.Helper()
	h := 0.5 * scale
	positions := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	if bumpCorner != 0 {
		positions[6] = math3d.Vec3{X: h + bumpCorner, Y: h + bumpCorner, Z: h + bumpCorner}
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
	node := scene3d.NewNode("prop")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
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

func TestMeshCageCLIOperations(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	highPath := filepath.Join(dir, "high.glb")
	outPath := filepath.Join(dir, "cage.glb")
	mcagWriteTestCubeGLB(t, lowPath, 1.0, 0)
	mcagWriteTestCubeGLB(t, highPath, 1.04, 0.05)

	// Uniform cage with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcage", lowPath,
		"-push", "0.05",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcage exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcagResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcage" || doc.Output != outPath ||
		!doc.TopologyPreserved || doc.UsedHighPoly || doc.Triangles != 12 ||
		math.Abs(doc.MinPush-0.05) > 1e-9 || math.Abs(doc.MaxPush-0.05) > 1e-9 {
		t.Fatalf("unexpected uniform doc: %+v", doc)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// High-poly auto-fit with -json.
	outFit := filepath.Join(dir, "cage-fit.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcage", lowPath,
		"-high", highPath,
		"-push", "0.01",
		"-margin", "0.01",
		"-smooth-passes", "0",
		"-json",
		"-o", outFit,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcage -high exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var fitDoc mcagResult
	if err := json.Unmarshal(stdout.Bytes(), &fitDoc); err != nil {
		t.Fatalf("unmarshal fit json: %v\n%s", err, stdout.String())
	}
	if !fitDoc.OK || !fitDoc.UsedHighPoly || !fitDoc.TopologyPreserved ||
		fitDoc.MaxPush <= 0.01 || fitDoc.TotalHighVerts == 0 ||
		fitDoc.EnclosedHighVerts != fitDoc.TotalHighVerts {
		t.Fatalf("unexpected auto-fit doc: %+v", fitDoc)
	}

	// Plain text run with -high.
	outPlain := filepath.Join(dir, "cage-plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcage", lowPath,
		"-high", highPath,
		"-relative",
		"-push", "0.02",
		"-max-push", "0.5",
		"-smooth-passes", "2",
		"-recompute-normals",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcage plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "enclosed=") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCageCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	lowPath := filepath.Join(dir, "low.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcagWriteTestCubeGLB(t, lowPath, 1.0, 0)

	cases := [][]string{
		{"meshcage"},
		{"meshcage", lowPath},
		{"meshcage", lowPath, "-push", "-0.01", "-o", outPath},
		{"meshcage", lowPath, "-push", "NaN", "-o", outPath},
		{"meshcage", lowPath, "-margin", "-0.01", "-o", outPath},
		{"meshcage", lowPath, "-max-push", "-0.5", "-o", outPath},
		{"meshcage", lowPath, "-smooth-passes", "-1", "-o", outPath},
		{"meshcage", lowPath, "-smooth-passes", "17", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
