package meshn

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mnrmWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 0, Y: 1, Z: 0},
			{X: 2, Y: 0, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Tangents: []math3d.Vec4{
			{X: 2, Y: 0, Z: 1, W: 1},
			{X: 0, Y: 2, Z: 1, W: -1},
			{X: 1, Y: 0, Z: 0, W: 1},
			{X: 1, Y: 0, Z: 0, W: 1},
		},
		UVs: []math3d.Vec2{
			{X: -0.2, Y: 1.4},
			{X: 0.5, Y: 0.5},
			{X: 0, Y: 1},
			{X: 1, Y: 0},
		},
		Indices: []uint32{
			0, 1, 2,
			0, 1, 1, // repeated index degenerate
			0, 1, 3, // collinear zero-area degenerate
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("mesh")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"mesh": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "mesh",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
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

func TestMeshNormalizeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	outPath := filepath.Join(dir, "clean.glb")
	mnrmWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshnormalize", inPath,
		"-clamp-uvs",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnormalize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mnrmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshnormalize" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.TrianglesBefore != 3 || doc.TrianglesAfter != 1 ||
		doc.DegeneratesRemoved != 2 || doc.TangentsFixed != 2 ||
		doc.UVsClamped != 1 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives[0].Indices) != 3 {
		t.Fatalf("unexpected output glb primitive indices")
	}

	// Plain text run on already-clean GLB.
	outPlain := filepath.Join(dir, "clean_plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshnormalize", outPath,
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnormalize plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "degen=0") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshNormalizeCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "dirty.glb")
	outPath := filepath.Join(dir, "out.glb")
	mnrmWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"meshnormalize"},
		{"meshnormalize", inPath},
		{"meshnormalize", inPath, inPath, "-o", outPath},
		{"meshnormalize", inPath, "-area-eps", "-1", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshnormalize", filepath.Join(dir, "missing.glb"), "-o", outPath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: got exit %d, want ExitFailed (%d)", code, ExitFailed)
	}
}
