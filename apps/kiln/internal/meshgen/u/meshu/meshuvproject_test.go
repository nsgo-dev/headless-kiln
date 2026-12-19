package meshu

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

func muvpWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	h := float32(0.5)
	s := float32(0.57735027)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -h, Y: -h, Z: -h},
			{X: +h, Y: -h, Z: -h},
			{X: +h, Y: +h, Z: -h},
			{X: -h, Y: +h, Z: -h},
			{X: -h, Y: -h, Z: +h},
			{X: +h, Y: -h, Z: +h},
			{X: +h, Y: +h, Z: +h},
			{X: -h, Y: +h, Z: +h},
		},
		Normals: []math3d.Vec3{
			{X: -s, Y: -s, Z: -s},
			{X: +s, Y: -s, Z: -s},
			{X: +s, Y: +s, Z: -s},
			{X: -s, Y: +s, Z: -s},
			{X: -s, Y: -s, Z: +s},
			{X: +s, Y: -s, Z: +s},
			{X: +s, Y: +s, Z: +s},
			{X: -s, Y: +s, Z: +s},
		},
		Indices: []uint32{
			4, 5, 6, 4, 6, 7,
			1, 0, 3, 1, 3, 2,
			5, 1, 2, 5, 2, 6,
			0, 4, 7, 0, 7, 3,
			7, 6, 2, 7, 2, 3,
			0, 1, 5, 0, 5, 4,
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "cube",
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

func TestMeshUVProjectCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube_uv.glb")
	muvpWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvproject", inPath,
		"-mode", "box",
		"-scale", "2",
		"-normalize",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvproject exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvproject" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesBefore != 8 || doc.VerticesAfter != 24 ||
		doc.Triangles != 12 || doc.Mode != "box" || doc.Axis != "y" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.UVMin[0] < 0 || doc.UVMin[1] < 0 || doc.UVMax[0] > 1 || doc.UVMax[1] > 1 {
		t.Fatalf("expected normalized UV bounds in [0,1], got min=%v max=%v", doc.UVMin, doc.UVMax)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("load output glb: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected mesh/primitive count")
	}
	prim := parsed.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 24 || len(prim.Tangents) != 24 {
		t.Fatalf("expected 24 UVs and 24 tangents, got uvs=%d tangents=%d", len(prim.TexCoords0), len(prim.Tangents))
	}

	// Non-JSON text output
	outText := filepath.Join(dir, "cube_planar.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshuvproject", inPath,
		"-mode", "planar",
		"-axis", "z",
		"-o", outText,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvproject text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=planar") {
		t.Fatalf("expected human summary in stdout, got %q", stdout.String())
	}
}

func TestMeshUVProjectCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	muvpWriteTestGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", []string{"meshuvproject"}, ExitUsage},
		{"missing -o", []string{"meshuvproject", inPath}, ExitUsage},
		{"invalid mode", []string{"meshuvproject", inPath, "-mode", "bogus", "-o", outPath}, ExitUsage},
		{"invalid axis", []string{"meshuvproject", inPath, "-axis", "w", "-o", outPath}, ExitUsage},
		{"non-positive scale", []string{"meshuvproject", inPath, "-scale", "0", "-o", outPath}, ExitUsage},
		{"missing input file", []string{"meshuvproject", filepath.Join(dir, "missing.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("args=%v: got exit %d, want %d (stderr=%s stdout=%s)", tc.args, code, tc.want, stderr.String(), stdout.String())
			}
		})
	}
}
