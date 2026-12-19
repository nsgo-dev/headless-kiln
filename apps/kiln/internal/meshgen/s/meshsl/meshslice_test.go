package meshsl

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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mslcWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	v3 := func(x, y, z float32) math3d.Vec3 { return math3d.Vec3{X: x, Y: y, Z: z} }
	faces := []face{
		{v3(0, 0, 1), [4]math3d.Vec3{v3(-0.5, -0.5, 0.5), v3(0.5, -0.5, 0.5), v3(0.5, 0.5, 0.5), v3(-0.5, 0.5, 0.5)}},
		{v3(0, 0, -1), [4]math3d.Vec3{v3(0.5, -0.5, -0.5), v3(-0.5, -0.5, -0.5), v3(-0.5, 0.5, -0.5), v3(0.5, 0.5, -0.5)}},
		{v3(1, 0, 0), [4]math3d.Vec3{v3(0.5, -0.5, 0.5), v3(0.5, -0.5, -0.5), v3(0.5, 0.5, -0.5), v3(0.5, 0.5, 0.5)}},
		{v3(-1, 0, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(-0.5, -0.5, 0.5), v3(-0.5, 0.5, 0.5), v3(-0.5, 0.5, -0.5)}},
		{v3(0, 1, 0), [4]math3d.Vec3{v3(-0.5, 0.5, 0.5), v3(0.5, 0.5, 0.5), v3(0.5, 0.5, -0.5), v3(-0.5, 0.5, -0.5)}},
		{v3(0, -1, 0), [4]math3d.Vec3{v3(-0.5, -0.5, -0.5), v3(0.5, -0.5, -0.5), v3(0.5, -0.5, 0.5), v3(-0.5, -0.5, 0.5)}},
	}
	uvsQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvsQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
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
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							UVs:       uvs,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "crate",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.6, Z: 0.5, W: 1},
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

func TestMeshSliceCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-sliced.glb")
	mslcWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshslice", inPath,
		"-axis", "y",
		"-offset", "0",
		"-keep", "both",
		"-gap", "0.2",
		"-cap",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshslice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mslcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshslice" || doc.Output != outPath ||
		doc.InputTriangles != 12 || doc.SplitTriangles <= 0 ||
		doc.CapTriangles < 4 || doc.CutLoops < 2 ||
		doc.Keep != "both" || doc.Axis != "y" ||
		math.Abs(doc.Gap-0.2) > 1e-6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs((doc.BoundsMax[1]-doc.BoundsMin[1])-1.2) > 1e-4 {
		t.Fatalf("expected Y extent 1.2, got min=%v max=%v", doc.BoundsMin, doc.BoundsMax)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output GLB at %s: %v", outPath, err)
	}

	// Custom diagonal normal without -json (human-readable stdout).
	outDiag := filepath.Join(dir, "cube-diag.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshslice", inPath,
		"-normal", "1,1,0",
		"-keep", "above",
		"-cap=false",
		"-o", outDiag,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshslice custom normal exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDiag) || !strings.Contains(stdout.String(), "axis=custom") {
		t.Fatalf("unexpected human stdout: %q", stdout.String())
	}
}

func TestMeshSliceCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mslcWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", []string{"meshslice", "-o", outPath}, ExitUsage},
		{"missing -o", []string{"meshslice", inPath}, ExitUsage},
		{"bad axis", []string{"meshslice", inPath, "-axis", "w", "-o", outPath}, ExitUsage},
		{"custom without normal", []string{"meshslice", inPath, "-axis", "custom", "-o", outPath}, ExitUsage},
		{"bad normal", []string{"meshslice", inPath, "-normal", "0,0,0", "-o", outPath}, ExitUsage},
		{"bad keep", []string{"meshslice", inPath, "-keep", "middle", "-o", outPath}, ExitUsage},
		{"negative gap", []string{"meshslice", inPath, "-gap", "-0.1", "-o", outPath}, ExitUsage},
		{"missing input", []string{"meshslice", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("expected exit %d, got %d (stderr=%s stdout=%s)", tc.want, code, stderr.String(), stdout.String())
			}
		})
	}
}
