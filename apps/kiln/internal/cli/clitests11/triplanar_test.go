package clitests11

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassemble3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func writeTriplanarTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	h := float32(1)
	pos := []math3d.Vec3{
		{X: -h, Y: -h, Z: -h},
		{X: h, Y: -h, Z: -h},
		{X: h, Y: h, Z: -h},
		{X: -h, Y: h, Z: -h},
		{X: -h, Y: -h, Z: h},
		{X: h, Y: -h, Z: h},
		{X: h, Y: h, Z: h},
		{X: -h, Y: h, Z: h},
	}
	norms := make([]math3d.Vec3, len(pos))
	for i, p := range pos {
		norms[i] = p.Norm()
	}
	idx := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("cube")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "cube",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material:   scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}},
				Mesh: render3d.Mesh{
					Positions: pos,
					Normals:   norms,
					Indices:   idx,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestTriplanarCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	writeTriplanarTestCubeGLB(t, inPath)

	// 1. Default flags + -json.
	outPath := filepath.Join(dir, "cube-triplanar.glb")
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"triplanar", inPath, "-o", outPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln triplanar failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc cliassemble3.TriplanarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "triplanar" {
		t.Fatalf("unexpected JSON envelope: ok=%v command=%q", doc.OK, doc.Command)
	}
	if doc.TileSize != 1.0 || doc.Channel != 0 || doc.Triangles != 12 {
		t.Fatalf("unexpected report: %+v", doc.TriplanarUVReport)
	}
	if doc.XPlaneTris != 4 || doc.YPlaneTris != 4 || doc.ZPlaneTris != 4 {
		t.Fatalf("unexpected plane counts: X=%d Y=%d Z=%d", doc.XPlaneTris, doc.YPlaneTris, doc.ZPlaneTris)
	}
	if doc.VerticesBefore != 8 || doc.VerticesAfter != 24 {
		t.Fatalf("unexpected vert split: %d -> %d", doc.VerticesBefore, doc.VerticesAfter)
	}
	if doc.UVBoundsMin != [2]float64{-1, -1} || doc.UVBoundsMax != [2]float64{1, 1} {
		t.Fatalf("unexpected uv bounds: %v..%v", doc.UVBoundsMin, doc.UVBoundsMax)
	}
	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output GLB: %v", err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives) == 0 || len(gdoc.Meshes[0].Primitives[0].TexCoords0) != 24 {
		t.Fatalf("output GLB missing expected 24 TEXCOORD_0 UVs")
	}

	// 2. -tile-size 2.0, -channel 1, -normalize, -rotate, -offset, plain text output.
	outScaled := filepath.Join(dir, "cube-scaled.glb")
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{
		"triplanar", inPath,
		"-tile-size", "2.0",
		"-rotate", "45",
		"-offset", "0.5,0.25",
		"-channel", "1",
		"-normalize",
		"-o", outScaled,
		"-json",
	}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("kiln triplanar scaled failed (code=%d): stderr=%s", code, stderr.String())
	}
	var doc2 cliassemble3.TriplanarResult
	if err := json.Unmarshal(stdout.Bytes(), &doc2); err != nil {
		t.Fatalf("unmarshal scaled JSON: %v", err)
	}
	if doc2.TileSize != 2.0 || doc2.Channel != 1 {
		t.Fatalf("unexpected scaled report: %+v", doc2.TriplanarUVReport)
	}
	if doc2.UVBoundsMin[0] < -1e-6 || doc2.UVBoundsMax[0] > 1+1e-6 ||
		doc2.UVBoundsMin[1] < -1e-6 || doc2.UVBoundsMax[1] > 1+1e-6 {
		t.Fatalf("normalized bounds out of [0,1]: %v..%v", doc2.UVBoundsMin, doc2.UVBoundsMax)
	}

	// 3. Invalid flag errors return ExitUsage.
	invalidCases := [][]string{
		{"triplanar"},
		{"triplanar", inPath, "-tile-size", "0", "-o", outPath},
		{"triplanar", inPath, "-tile-size", "-2", "-o", outPath},
		{"triplanar", inPath, "-channel", "2", "-o", outPath},
		{"triplanar", inPath, "-offset", "bad", "-o", outPath},
		{"triplanar", inPath, "-o", filepath.Join(dir, "out.txt")},
	}
	for _, args := range invalidCases {
		stdout.Reset()
		stderr.Reset()
		if got := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr); got != clicore.ExitUsage {
			t.Errorf("args %v: exit = %d, want ExitUsage (%d)", args, got, clicore.ExitUsage)
		}
	}
}
