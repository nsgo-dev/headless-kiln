package meshsh

import (
	"bytes"
	"encoding/json"
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mshwCLIWriteGLB(t *testing.T, path, name string, m render3d.Mesh) {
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
							Name:      "mat",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.6,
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

func mshwCLIQuadMesh(minX, maxX, minZ, maxZ, y float32) render3d.Mesh {
	return render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: minZ},
			{X: maxX, Y: y, Z: maxZ},
			{X: minX, Y: y, Z: maxZ},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		Indices: []uint32{0, 3, 2, 0, 2, 1},
	}
}

func mshwCLIWriteHeightPNG(t *testing.T, path string, c color.NRGBA) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, 4, 4))
	for y := range 4 {
		for x := range 4 {
			img.SetNRGBA(x, y, c)
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create height png: %v", err)
	}
	if err := png.Encode(f, img); err != nil {
		_ = f.Close()
		t.Fatalf("encode height png: %v", err)
	}
	if err := f.Close(); err != nil {
		t.Fatalf("close height png: %v", err)
	}
}

func TestMeshShrinkwrapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "quad.glb")
	tgtPath := filepath.Join(dir, "ground.glb")
	hmPath := filepath.Join(dir, "terrain.png")
	outTarget := filepath.Join(dir, "wrapped-target.glb")
	outHM := filepath.Join(dir, "wrapped-heightmap.glb")

	mshwCLIWriteGLB(t, srcPath, "quad", mshwCLIQuadMesh(-0.5, 0.5, -0.5, 0.5, 2.0))
	mshwCLIWriteGLB(t, tgtPath, "ground", mshwCLIQuadMesh(-2.0, 2.0, -2.0, 2.0, 0.0))
	mshwCLIWriteHeightPNG(t, hmPath, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	// 1. Target GLB mode (nearest + offset).
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshshrinkwrap", srcPath,
		"-target", tgtPath,
		"-method", "nearest",
		"-offset", "0.05",
		"-json",
		"-o", outTarget,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshrinkwrap -target exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var docA mshwResult
	if err := json.Unmarshal(stdout.Bytes(), &docA); err != nil {
		t.Fatalf("unmarshal target json: %v\n%s", err, stdout.String())
	}
	if !docA.OK || docA.Command != "meshshrinkwrap" || docA.Output != outTarget ||
		docA.Method != "nearest" || docA.PrimitivesProcessed != 1 ||
		docA.VerticesProcessed != 4 || docA.VerticesWrapped != 4 || docA.VerticesMissed != 0 {
		t.Fatalf("unexpected target doc: %+v", docA)
	}
	if math.Abs(docA.BoundsMin[1]-0.05) > 1e-4 || math.Abs(docA.BoundsMax[1]-0.05) > 1e-4 {
		t.Fatalf("expected Y bounds [0.05, 0.05], got [%v, %v]", docA.BoundsMin[1], docA.BoundsMax[1])
	}
	rawA, err := os.ReadFile(outTarget)
	if err != nil {
		t.Fatalf("read outTarget: %v", err)
	}
	if _, err := gltf.Load(rawA, nil); err != nil {
		t.Fatalf("gltf.Load outTarget failed: %v", err)
	}

	// 2. Heightmap PNG mode (-heightmap + -terrain-height + -offset).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshshrinkwrap", srcPath,
		"-heightmap", hmPath,
		"-terrain-height", "3.0",
		"-offset", "0.1",
		"-json",
		"-o", outHM,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshshrinkwrap -heightmap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var docB mshwResult
	if err := json.Unmarshal(stdout.Bytes(), &docB); err != nil {
		t.Fatalf("unmarshal heightmap json: %v\n%s", err, stdout.String())
	}
	if !docB.OK || docB.Command != "meshshrinkwrap" || docB.Method != "project" ||
		docB.VerticesWrapped != 4 || docB.VerticesMissed != 0 {
		t.Fatalf("unexpected heightmap doc: %+v", docB)
	}
	if math.Abs(docB.BoundsMin[1]-3.1) > 1e-4 || math.Abs(docB.BoundsMax[1]-3.1) > 1e-4 {
		t.Fatalf("expected Y bounds [3.1, 3.1], got [%v, %v]", docB.BoundsMin[1], docB.BoundsMax[1])
	}
	rawB, err := os.ReadFile(outHM)
	if err != nil {
		t.Fatalf("read outHM: %v", err)
	}
	if _, err := gltf.Load(rawB, nil); err != nil {
		t.Fatalf("gltf.Load outHM failed: %v", err)
	}
}

func TestMeshShrinkwrapCLIErrors(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "quad.glb")
	tgtPath := filepath.Join(dir, "ground.glb")
	hmPath := filepath.Join(dir, "terrain.png")
	outPath := filepath.Join(dir, "out.glb")
	mshwCLIWriteGLB(t, srcPath, "quad", mshwCLIQuadMesh(-0.5, 0.5, -0.5, 0.5, 1.0))
	mshwCLIWriteGLB(t, tgtPath, "ground", mshwCLIQuadMesh(-1.0, 1.0, -1.0, 1.0, 0.0))
	mshwCLIWriteHeightPNG(t, hmPath, color.NRGBA{R: 128, G: 128, B: 128, A: 255})

	cases := []struct {
		name string
		args []string
	}{
		{"missing-input", []string{"meshshrinkwrap", "-target", tgtPath, "-o", outPath}},
		{"neither-target-nor-heightmap", []string{"meshshrinkwrap", srcPath, "-o", outPath}},
		{"both-target-and-heightmap", []string{"meshshrinkwrap", srcPath, "-target", tgtPath, "-heightmap", hmPath, "-o", outPath}},
		{"missing-output", []string{"meshshrinkwrap", srcPath, "-target", tgtPath}},
		{"invalid-method", []string{"meshshrinkwrap", srcPath, "-target", tgtPath, "-method", "bogus", "-o", outPath}},
		{"invalid-axis", []string{"meshshrinkwrap", srcPath, "-target", tgtPath, "-axis", "w", "-o", outPath}},
		{"invalid-strength", []string{"meshshrinkwrap", srcPath, "-target", tgtPath, "-strength", "1.5", "-o", outPath}},
		{"invalid-terrain-size", []string{"meshshrinkwrap", srcPath, "-heightmap", hmPath, "-terrain-size", "-2", "-o", outPath}},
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
