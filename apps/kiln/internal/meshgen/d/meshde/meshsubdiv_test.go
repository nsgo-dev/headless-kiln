package meshde

import (
	"bytes"
	"encoding/json"
	"math"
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

func msbdModWriteTestCubeGLB(t *testing.T, path string) {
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

func TestMeshSubdivCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outLoop := filepath.Join(dir, "box-loop.glb")
	msbdModWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshsubdiv", inPath,
		"-mode", "loop",
		"-levels", "2",
		"-recompute-normals",
		"-json",
		"-o", outLoop,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsubdiv loop exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc msbdModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshsubdiv" || doc.Output != outLoop ||
		doc.PrimitivesProcessed != 1 || doc.Mode != "loop" || doc.Levels != 2 ||
		doc.TrianglesBefore != 12 || doc.TrianglesAfter != 192 ||
		doc.VerticesBefore != 24 || doc.VerticesAfter <= doc.VerticesBefore {
		t.Fatalf("unexpected json report: %+v", doc)
	}
	if doc.BoundsMax[0] >= 0.5 || doc.BoundsMin[0] <= -0.5 {
		t.Fatalf("expected loop subdivision to round bounds inward, got [%v, %v]", doc.BoundsMin[0], doc.BoundsMax[0])
	}

	// Verify output GLB parses cleanly and preserves materials.
	outBytes, err := os.ReadFile(outLoop)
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

	// Plain-text mode check with simple subdivision.
	outSimple := filepath.Join(dir, "box-simple.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshsubdiv", inPath,
		"-mode", "simple",
		"-levels", "1",
		"-o", outSimple,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsubdiv simple exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSimple) || !strings.Contains(stdout.String(), "mode=simple") || !strings.Contains(stdout.String(), "tris=12->48") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// Simple mode with -json should preserve exact cube bounds.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshsubdiv", inPath,
		"-mode", "simple",
		"-levels", "1",
		"-json",
		"-o", outSimple,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshsubdiv simple json exit %d, stderr=%s", code, stderr.String())
	}
	var simpleDoc msbdModResult
	if err := json.Unmarshal(stdout.Bytes(), &simpleDoc); err != nil {
		t.Fatalf("unmarshal simple json: %v", err)
	}
	if math.Abs(simpleDoc.BoundsMin[0]-(-0.5)) > 1e-6 || math.Abs(simpleDoc.BoundsMax[0]-0.5) > 1e-6 {
		t.Fatalf("expected simple mode to preserve exact bounds, got [%v, %v]", simpleDoc.BoundsMin[0], simpleDoc.BoundsMax[0])
	}
}

func TestMeshSubdivCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "out.glb")
	msbdModWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no_args", []string{"meshsubdiv"}, ExitUsage},
		{"missing_output", []string{"meshsubdiv", inPath}, ExitUsage},
		{"bad_mode", []string{"meshsubdiv", inPath, "-mode", "invalid", "-o", outPath}, ExitUsage},
		{"levels_zero", []string{"meshsubdiv", inPath, "-levels", "0", "-o", outPath}, ExitUsage},
		{"levels_too_high", []string{"meshsubdiv", inPath, "-levels", "5", "-o", outPath}, ExitUsage},
		{"missing_input", []string{"meshsubdiv", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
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
