package meshre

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

func mrmshWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 0.5, Y: -0.5, Z: 0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: 0.5, Y: 0.5, Z: 0.5}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: -0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: 0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: 0.5}, {X: 0.5, Y: 0.5, Z: -0.5}, {X: -0.5, Y: 0.5, Z: -0.5}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: -0.5}, {X: 0.5, Y: -0.5, Z: 0.5}, {X: -0.5, Y: -0.5, Z: 0.5}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	uvs := make([]math3d.Vec2, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "box",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "box_mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
							Roughness: 0.4,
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

func TestMeshRemeshCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-remesh.glb")
	mrmshWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshremesh", inPath,
		"-target-edge", "0.35",
		"-iterations", "3",
		"-smooth", "0.25",
		"-preserve-borders",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshremesh exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mrmshResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshremesh" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.Iterations != 3 ||
		doc.EdgesSplit <= 0 || doc.TrianglesAfter <= doc.TrianglesBefore ||
		doc.MaxEdgeAfter >= 1.0 {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	outBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load output glb: %v", err)
	}
	if len(parsed.Meshes) != 1 || len(parsed.Materials) != 1 {
		t.Fatalf("expected 1 mesh and 1 material, got meshes=%d materials=%d", len(parsed.Meshes), len(parsed.Materials))
	}

	// Plain-text mode check with auto target-edge.
	outAuto := filepath.Join(dir, "box-auto.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshremesh", inPath,
		"-o", outAuto,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshremesh auto exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outAuto) || !strings.Contains(stdout.String(), "iters=3") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}
}

func TestMeshRemeshCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "out.glb")
	mrmshWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no_args", []string{"meshremesh"}, ExitUsage},
		{"missing_output", []string{"meshremesh", inPath}, ExitUsage},
		{"neg_target", []string{"meshremesh", inPath, "-target-edge", "-0.5", "-o", outPath}, ExitUsage},
		{"iters_zero", []string{"meshremesh", inPath, "-iterations", "0", "-o", outPath}, ExitUsage},
		{"iters_high", []string{"meshremesh", inPath, "-iterations", "13", "-o", outPath}, ExitUsage},
		{"smooth_high", []string{"meshremesh", inPath, "-smooth", "0.9", "-o", outPath}, ExitUsage},
		{"max_tris_low", []string{"meshremesh", inPath, "-max-triangles", "50", "-o", outPath}, ExitUsage},
		{"missing_input", []string{"meshremesh", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("args=%v: got exit %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
