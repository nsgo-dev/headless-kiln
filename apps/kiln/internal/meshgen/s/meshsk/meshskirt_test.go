package meshsk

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

func mskrWriteTestTerrainGLB(t *testing.T, path string) {
	t.Helper()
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
							Positions: []math3d.Vec3{
								{X: 0, Y: 0, Z: 0},
								{X: 0, Y: 0, Z: 1},
								{X: 1, Y: 0.25, Z: 1},
								{X: 1, Y: 0.25, Z: 0},
							},
							Normals: []math3d.Vec3{
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
								{X: 0, Y: 1, Z: 0},
							},
							UVs: []math3d.Vec2{
								{X: 0, Y: 0},
								{X: 0, Y: 1},
								{X: 1, Y: 1},
								{X: 1, Y: 0},
							},
							Indices: []uint32{0, 1, 2, 0, 2, 3},
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "terrain",
							BaseColor: math3d.Vec4{X: 0.3, Y: 0.5, Z: 0.25, W: 1},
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

func TestMeshSkirtCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "terrain.glb")
	outPath := filepath.Join(dir, "terrain-skirt.glb")
	mskrWriteTestTerrainGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshskirt", inPath,
		"-depth", "0.6",
		"-flat-bottom",
		"-cap-bottom",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskirt exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mskrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshskirt" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.BoundaryEdgesFound != 4 || doc.EdgesSkirted != 4 ||
		doc.SkirtTrianglesAdded != 12 || doc.TrianglesBefore != 2 || doc.TrianglesAfter != 14 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BottomElevation-(-0.6)) > 1e-4 || math.Abs(doc.BoundsMin[1]-(-0.6)) > 1e-4 {
		t.Fatalf("unexpected bottom elevation / bounds: bottom=%v min=%v", doc.BottomElevation, doc.BoundsMin)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with contour mode and taper.
	outContour := filepath.Join(dir, "terrain-contour.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshskirt", inPath,
		"-depth", "0.5",
		"-flat-bottom=false",
		"-taper", "0.1",
		"-o", outContour,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshskirt plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outContour) || !strings.Contains(stdout.String(), "2->10 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSkirtCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "terrain.glb")
	outPath := filepath.Join(dir, "out.glb")
	mskrWriteTestTerrainGLB(t, inPath)

	cases := [][]string{
		{"meshskirt"},
		{"meshskirt", inPath},
		{"meshskirt", inPath, "-depth", "0", "-o", outPath},
		{"meshskirt", inPath, "-depth", "-0.5", "-o", outPath},
		{"meshskirt", inPath, "-depth", "NaN", "-o", outPath},
		{"meshskirt", inPath, "-taper", "-0.6", "-o", outPath},
		{"meshskirt", inPath, "-taper", "0.6", "-o", outPath},
		{"meshskirt", inPath, "-taper", "Inf", "-o", outPath},
		{"meshskirt", inPath, "-max-height", "-0.1", "-o", outPath},
		{"meshskirt", inPath, "-max-height", "NaN", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
