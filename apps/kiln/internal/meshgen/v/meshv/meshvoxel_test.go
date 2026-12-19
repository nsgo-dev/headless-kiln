package meshv

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/sculpt/sceneboids"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mvxlWriteTestCubeGLB(t *testing.T, path string) {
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
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "block",
					BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1},
					Roughness: 0.8,
				},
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

func TestMeshVoxelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-voxel.glb")
	mvxlWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshvoxel", inPath,
		"-resolution", "4",
		"-solid",
		"-bevel", "0.05",
		"-keep-materials",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshvoxel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvxlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshvoxel" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 ||
		doc.GridX != 4 || doc.GridY != 4 || doc.GridZ != 4 ||
		math.Abs(doc.VoxelSize-0.25) > 1e-9 ||
		doc.VoxelsOccupied != 64 || doc.FacesEmitted != 96 ||
		doc.InternalFacesCulled != 288 || doc.TrianglesAfter != 192 ||
		!doc.Solid || !doc.KeepMaterials {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with hollow shell and explicit voxel-size.
	outShell := filepath.Join(dir, "cube-shell.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshvoxel", inPath,
		"-voxel-size", "0.25",
		"-solid=false",
		"-keep-materials=false",
		"-o", outShell,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshvoxel plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outShell) ||
		!strings.Contains(stdout.String(), "56 voxels") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshVoxelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mvxlWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshvoxel"},
		{"meshvoxel", inPath},
		{"meshvoxel", inPath, "-resolution", "1", "-o", outPath},
		{"meshvoxel", inPath, "-resolution", "97", "-o", outPath},
		{"meshvoxel", inPath, "-voxel-size", "-0.1", "-o", outPath},
		{"meshvoxel", inPath, "-voxel-size", "NaN", "-o", outPath},
		{"meshvoxel", inPath, "-bevel", "-0.05", "-o", outPath},
		{"meshvoxel", inPath, "-bevel", "0.25", "-o", outPath},
		{"meshvoxel", inPath, "-bevel", "NaN", "-o", outPath},
		{"meshvoxel", inPath, "-bevel", "0.05", "-o", filepath.Join(dir, "out.vox")},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

// TestMeshVoxelCLIVox writes the solid cube as a .vox of 64 voxels in the material's colour, in sRGB.
func TestMeshVoxelCLIVox(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube.vox")
	mvxlWriteTestCubeGLB(t, inPath)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshvoxel", inPath, "-resolution", "4", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshvoxel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mvxlResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Vox == nil || doc.Vox.Voxels != 64 || doc.Vox.Models != 1 || doc.Vox.Palette != 1 || doc.Vox.Size != [3]int{4, 4, 4} {
		t.Fatalf("unexpected doc: %+v vox %+v", doc, doc.Vox)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	g, err := sceneboids.ReadVoxGrid(data)
	if err != nil {
		t.Fatal(err)
	}
	if g.Size != [3]int{4, 4, 4} || g.Report.Voxels != 64 {
		t.Fatalf("read back %v with %d voxels", g.Size, g.Report.Voxels)
	}
	if c := g.Palette[g.At(1, 2, 3)]; c != [4]uint8{203, 170, 124, 255} {
		t.Fatalf("voxel colour %v, want sRGB of linear (0.6, 0.4, 0.2)", c)
	}
}
