package meshso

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

func msldWriteTestQuadGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cape")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cape": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cape",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: []math3d.Vec3{
								{X: 0, Y: 0, Z: 0},
								{X: 0, Y: 0, Z: 1},
								{X: 1, Y: 0, Z: 1},
								{X: 1, Y: 0, Z: 0},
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
							Name:      "velvet",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.1, Z: 0.15, W: 1},
							Roughness: 0.75,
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

func TestMeshSolidifyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cape.glb")
	outPath := filepath.Join(dir, "cape-solid.glb")
	msldWriteTestQuadGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshsolidify", inPath,
		"-thickness", "0.06",
		"-offset", "-1",
		"-fill-rim",
		"-even",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolidify exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msldResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshsolidify" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.TrianglesBefore != 2 || doc.TrianglesAfter != 12 ||
		doc.BoundaryEdgesStitched != 4 || doc.RimTrianglesAdded != 8 ||
		math.Abs(doc.Thickness-0.06) > 1e-9 || math.Abs(doc.Offset-(-1.0)) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]-(-0.06)) > 1e-4 || math.Abs(doc.BoundsMax[1]) > 1e-4 {
		t.Fatalf("unexpected Y bounds: [%v, %v]", doc.BoundsMin[1], doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with centered offset and no rim.
	outNoRim := filepath.Join(dir, "cape-norim.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshsolidify", inPath,
		"-thickness", "0.04",
		"-offset", "0",
		"-fill-rim=false",
		"-flip-normals",
		"-o", outNoRim,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsolidify plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outNoRim) || !strings.Contains(stdout.String(), "2->4 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshSolidifyCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cape.glb")
	outPath := filepath.Join(dir, "out.glb")
	msldWriteTestQuadGLB(t, inPath)

	cases := [][]string{
		{"meshsolidify"},
		{"meshsolidify", inPath},
		{"meshsolidify", inPath, "-thickness", "0", "-o", outPath},
		{"meshsolidify", inPath, "-thickness", "-0.05", "-o", outPath},
		{"meshsolidify", inPath, "-thickness", "NaN", "-o", outPath},
		{"meshsolidify", inPath, "-offset", "-1.5", "-o", outPath},
		{"meshsolidify", inPath, "-offset", "1.5", "-o", outPath},
		{"meshsolidify", inPath, "-offset", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
