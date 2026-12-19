package meshcu

import (
	"bytes"
	"encoding/json"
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

func mcutWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	half := float32(0.5)
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: half}, {X: half, Y: -half, Z: half}, {X: half, Y: half, Z: half}, {X: -half, Y: half, Z: half}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: -half}, {X: -half, Y: half, Z: -half}, {X: half, Y: half, Z: -half}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: half, Y: -half, Z: half}, {X: half, Y: -half, Z: -half}, {X: half, Y: half, Z: -half}, {X: half, Y: half, Z: half}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: -half, Y: -half, Z: half}, {X: -half, Y: half, Z: half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -half, Y: half, Z: half}, {X: half, Y: half, Z: half}, {X: half, Y: half, Z: -half}, {X: -half, Y: half, Z: -half}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -half, Y: -half, Z: -half}, {X: half, Y: -half, Z: -half}, {X: half, Y: -half, Z: half}, {X: -half, Y: -half, Z: half}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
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
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.5, Z: 0.3, W: 1},
							Roughness: 0.6,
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

func TestMeshCutCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "box-cut.glb")
	mcutWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcut", inPath,
		"-axis", "y",
		"-offset", "0.5",
		"-relative=true",
		"-keep", "both",
		"-gap", "0.05",
		"-cap=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcut exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcutResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcut" || doc.Output != outPath ||
		doc.TrianglesSplit != 8 || doc.CutEdges != 8 || doc.CapTriangles == 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with custom -normal, -keep pos, -cap=false.
	outDiag := filepath.Join(dir, "box-diag.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcut", inPath,
		"-normal", "1,1,0",
		"-keep", "pos",
		"-cap=false",
		"-o", outDiag,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcut diag exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outDiag) || !strings.Contains(stdout.String(), "keep=pos") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCutCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "box.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcutWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshcut"},
		{"meshcut", inPath},
		{"meshcut", inPath, "-axis", "w", "-o", outPath},
		{"meshcut", inPath, "-normal", "0,0,0", "-o", outPath},
		{"meshcut", inPath, "-normal", "1,2", "-o", outPath},
		{"meshcut", inPath, "-keep", "upper", "-o", outPath},
		{"meshcut", inPath, "-gap", "-0.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
