package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func msymWriteTestStraddlingBoxGLB(t *testing.T, path string) {
	t.Helper()
	minX, maxX := float32(-0.3), float32(1.0)
	minY, maxY := float32(0.0), float32(1.0)
	minZ, maxZ := float32(0.0), float32(1.0)
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxX, Y: minY, Z: maxZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: maxY, Z: minZ}, {X: maxX, Y: maxY, Z: maxZ}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: minX, Y: minY, Z: maxZ}, {X: minX, Y: maxY, Z: maxZ}, {X: minX, Y: maxY, Z: minZ}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: maxZ}, {X: maxX, Y: maxY, Z: minZ}, {X: minX, Y: maxY, Z: minZ}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: minZ}, {X: maxX, Y: minY, Z: maxZ}, {X: minX, Y: minY, Z: maxZ}}},
	}

	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i%2) * 0.5, Y: float32(i/2) * 0.5})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("body")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"body": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "body",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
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
		t.Fatalf("export test box glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test box glb: %v", err)
	}
}

func TestMeshSymmetryCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "sym.glb")
	msymWriteTestStraddlingBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshsymmetry", inPath,
		"-direction", "+x-to--x",
		"-offset", "0",
		"-weld", "0.0001",
		"-shift-uv", "1.0",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshsymmetry exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.MsymResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshsymmetry" || doc.Output != outPath ||
		doc.Direction != "+x-to--x" ||
		doc.InputTriangles != 12 ||
		doc.OutputTriangles != 2*doc.KeptHalfTriangles ||
		doc.CenterSnappedVerts == 0 ||
		math.Abs(doc.BoundsMin[0]+1.0) > 1e-4 || math.Abs(doc.BoundsMax[0]-1.0) > 1e-4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
}

func TestMeshSymmetryCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	msymWriteTestStraddlingBoxGLB(t, inPath)

	cases := []struct {
		name string
		args []string
	}{
		{"missing_output", []string{"meshsymmetry", inPath}},
		{"missing_input", []string{"meshsymmetry", "-o", outPath}},
		{"bad_direction", []string{"meshsymmetry", inPath, "-direction", "invalid", "-o", outPath}},
		{"negative_weld", []string{"meshsymmetry", inPath, "-weld", "-0.1", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := cliassetgraph.Run(tc.args, nil, &stdout, &stderr); code != clicore.ExitUsage {
				t.Fatalf("case %s: exit=%d, want %d (stderr=%s)", tc.name, code, clicore.ExitUsage, stderr.String())
			}
		})
	}
}
