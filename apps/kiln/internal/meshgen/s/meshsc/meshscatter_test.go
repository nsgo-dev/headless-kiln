package meshsc

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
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

func msctCLIWriteGLB(t *testing.T, path, name string, m render3d.Mesh) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode(name)
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{name: node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: name,
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      name + "_mat",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.6, Z: 0.4, W: 1},
							Roughness: 0.7,
						},
					},
				},
			},
		},
		Meshes:    1,
		Materials: 1,
	}
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func msctCLIPlaneMesh(minX, maxX, minZ, maxZ, y float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: maxZ},
			{X: minX, Y: y, Z: maxZ},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

func msctCLIPropMesh() render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -0.2, Y: 0, Z: -0.2},
			{X: 0.2, Y: 0, Z: -0.2},
			{X: 0.2, Y: 0, Z: 0.2},
			{X: 0, Y: 0.5, Z: 0},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0.5, Y: 0.5}},
		Indices: []uint32{0, 2, 1, 0, 1, 3, 1, 2, 3, 2, 0, 3},
	}
}

func TestMeshScatterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	surfPath := filepath.Join(dir, "ground.glb")
	propPath := filepath.Join(dir, "rock.glb")
	outPropsOnly := filepath.Join(dir, "scattered.glb")
	outWithSurf := filepath.Join(dir, "scattered_with_surface.glb")

	msctCLIWriteGLB(t, surfPath, "ground", msctCLIPlaneMesh(-5, 5, -5, 5, 0))
	msctCLIWriteGLB(t, propPath, "rock", msctCLIPropMesh())

	// 1. JSON mode without surface.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshscatter",
		"-surface", surfPath,
		"-prop", propPath,
		"-count", "10",
		"-seed", "7",
		"-min-dist", "0.5",
		"-max-slope", "45",
		"-min-y", "-1",
		"-max-y", "1",
		"-align-normal", "0.5",
		"-scale-min", "0.9",
		"-scale-max", "1.1",
		"-sink", "-0.02",
		"-json",
		"-o", outPropsOnly,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshscatter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc msctResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshscatter" || doc.Output != outPropsOnly ||
		doc.SurfaceTriangles != 2 || doc.PropTriangles != 4 ||
		doc.RequestedCount != 10 || doc.PlacedCount != 10 ||
		doc.TotalOutputTriangles != 40 || doc.IncludeSurface || doc.Seed != 7 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	raw, err := os.ReadFile(outPropsOnly)
	if err != nil {
		t.Fatalf("read output: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}

	// 2. IncludeSurface mode (human output).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshscatter",
		"-surface", surfPath,
		"-prop", propPath,
		"-count", "5",
		"-include-surface",
		"-o", outWithSurf,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshscatter -include-surface exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	rawSurf, err := os.ReadFile(outWithSurf)
	if err != nil {
		t.Fatalf("read outWithSurf: %v", err)
	}
	if _, err := gltf.Load(rawSurf, nil); err != nil {
		t.Fatalf("gltf.Load outWithSurf failed: %v", err)
	}
}

func TestMeshScatterCLIErrors(t *testing.T) {
	dir := t.TempDir()
	surfPath := filepath.Join(dir, "ground.glb")
	propPath := filepath.Join(dir, "rock.glb")
	outPath := filepath.Join(dir, "out.glb")
	msctCLIWriteGLB(t, surfPath, "ground", msctCLIPlaneMesh(-2, 2, -2, 2, 0))
	msctCLIWriteGLB(t, propPath, "rock", msctCLIPropMesh())

	cases := []struct {
		name string
		args []string
	}{
		{"missing-surface", []string{"meshscatter", "-prop", propPath, "-o", outPath}},
		{"missing-prop", []string{"meshscatter", "-surface", surfPath, "-o", outPath}},
		{"missing-output", []string{"meshscatter", "-surface", surfPath, "-prop", propPath}},
		{"extra-positional", []string{"meshscatter", "extra.glb", "-surface", surfPath, "-prop", propPath, "-o", outPath}},
		{"invalid-count", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-count", "0", "-o", outPath}},
		{"invalid-min-dist", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-min-dist", "-1", "-o", outPath}},
		{"invalid-max-slope", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-max-slope", "200", "-o", outPath}},
		{"invalid-y-band", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-min-y", "5", "-max-y", "1", "-o", outPath}},
		{"invalid-align-normal", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-align-normal", "1.5", "-o", outPath}},
		{"invalid-scale-min", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-scale-min", "0", "-o", outPath}},
		{"invalid-scale-order", []string{"meshscatter", "-surface", surfPath, "-prop", propPath, "-scale-min", "2", "-scale-max", "1", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("expected ExitUsage (%d) for %s, got %d (stderr=%s)", ExitUsage, tc.name, code, stderr.String())
			}
		})
	}
}
