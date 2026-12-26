package meshdo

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

func mdblWriteTestFoliageGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("plant")
	root.AddChild(node)

	makeQuad := func(matName string, id uint32) scenemodel.Part {
		return scenemodel.Part{
			Mesh: render3d.Mesh{
				Positions: []math3d.Vec3{
					{X: 0, Y: 0, Z: 0},
					{X: 1, Y: 0, Z: 0},
					{X: 1, Y: 1, Z: 0},
					{X: 0, Y: 1, Z: 0},
				},
				Normals: []math3d.Vec3{
					{X: 0, Y: 0, Z: 1},
					{X: 0, Y: 0, Z: 1},
					{X: 0, Y: 0, Z: 1},
					{X: 0, Y: 0, Z: 1},
				},
				UVs: []math3d.Vec2{
					{X: 0, Y: 0},
					{X: 1, Y: 0},
					{X: 1, Y: 1},
					{X: 0, Y: 1},
				},
				Indices: []uint32{0, 1, 2, 0, 2, 3},
			},
			MeshID:     id,
			MaterialID: id,
			Material: scenemodel.Material{
				Name:      matName,
				BaseColor: math3d.Vec4{X: 0.2, Y: 0.6, Z: 0.2, W: 1},
				Roughness: 0.7,
			},
		}
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"plant": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "plant",
				Parts: []scenemodel.Part{
					makeQuad("leaf_card", 0),
					makeQuad("stem_bark", 1),
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}

	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshDoubleCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plant.glb")
	outGeom := filepath.Join(dir, "plant-geom.glb")
	mdblWriteTestFoliageGLB(t, inPath)

	// Geometry mode with -offset, -flip-back-u, -match, and -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshdouble", inPath,
		"-mode", "geometry",
		"-offset", "0.005",
		"-flip-back-u",
		"-match", "leaf",
		"-json",
		"-o", outGeom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdouble geometry exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdblResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdouble" || doc.Output != outGeom ||
		doc.Mode != "geometry" || doc.ModifiedSubmeshes != 1 ||
		doc.InputVertices != 8 || doc.OutputVertices != 12 ||
		doc.InputTriangles != 4 || doc.OutputTriangles != 6 ||
		math.Abs(doc.Offset-0.005) > 1e-9 || !doc.FlipBackU {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outGeom)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text output, and the mode that kiln matswap took over.
	stdout.Reset()
	stderr.Reset()
	outPlain := filepath.Join(dir, "plant-plain.glb")
	if code := Run([]string{"meshdouble", inPath, "-o", outPlain}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdouble exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "4->8 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	stderr.Reset()
	if code := Run([]string{"meshdouble", inPath, "-mode", "material", "-o", outPlain}, nil, &stdout, &stderr); code != ExitUsage || !strings.Contains(stderr.String(), "kiln matswap <model> -double-sided true") {
		t.Fatalf("meshdouble -mode material: exit %d, stderr=%s", code, stderr.String())
	}
}

func TestMeshDoubleCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "plant.glb")
	outPath := filepath.Join(dir, "out.glb")
	mdblWriteTestFoliageGLB(t, inPath)

	cases := [][]string{
		{"meshdouble"},
		{"meshdouble", inPath},
		{"meshdouble", inPath, "-mode", "invalid", "-o", outPath},
		{"meshdouble", inPath, "-offset", "-0.01", "-o", outPath},
		{"meshdouble", inPath, "-offset", "NaN", "-o", outPath},
		{"meshdouble", inPath, "-offset", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
