package meshal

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

func malnWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0.123, Y: 1.074, Z: -0.231},
			{X: 0.876, Y: 1.074, Z: -0.231},
			{X: 0.876, Y: 1.926, Z: 0.482},
			{X: 0.123, Y: 1.926, Z: 0.482},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.1234, Y: 0.2468},
			{X: 0.7512, Y: 0.2468},
			{X: 0.7512, Y: 0.8819},
			{X: 0.1234, Y: 0.8819},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("tile")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"tile": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "tile",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.7,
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

func TestMeshAlignCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tile.glb")
	outPath := filepath.Join(dir, "tile-aligned.glb")
	malnWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshalign", inPath,
		"-grid", "0.1",
		"-axes", "xyz",
		"-mode", "nearest",
		"-texel-size", "256",
		"-ground",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshalign exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc malnResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshalign" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesSnapped != 4 || doc.UVsSnapped != 4 ||
		doc.Axes != "xyz" || doc.Mode != "nearest" || math.Abs(doc.Grid-0.1) > 1e-9 ||
		math.Abs(doc.UVGrid-1.0/256.0) > 1e-9 || !doc.Ground || !doc.RecomputeNormals {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected grounded BoundsMin[1]=0, got %v", doc.BoundsMin[1])
	}
	if doc.MaxDisplacement <= 0 || doc.MeanDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got max=%v mean=%v", doc.MaxDisplacement, doc.MeanDisplacement)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with UV-only snapping (-grid 0 -uv-grid 0.0625).
	outUV := filepath.Join(dir, "tile-uv.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshalign", inPath,
		"-grid", "0",
		"-uv-grid", "0.0625",
		"-mode", "floor",
		"-o", outUV,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshalign uv-only exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outUV) || !strings.Contains(stdout.String(), "mode=floor") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshAlignCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "tile.glb")
	outPath := filepath.Join(dir, "out.glb")
	malnWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshalign"},
		{"meshalign", inPath},
		{"meshalign", inPath, "-grid", "-0.1", "-o", outPath},
		{"meshalign", inPath, "-grid", "0", "-o", outPath},
		{"meshalign", inPath, "-grid", "NaN", "-o", outPath},
		{"meshalign", inPath, "-uv-grid", "0.1", "-texel-size", "256", "-o", outPath},
		{"meshalign", inPath, "-texel-size", "-64", "-o", outPath},
		{"meshalign", inPath, "-axes", "xyw", "-o", outPath},
		{"meshalign", inPath, "-axes", "", "-o", outPath},
		{"meshalign", inPath, "-mode", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
