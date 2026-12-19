package cli

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/gltf"
	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func mexpWriteTestAssemblyGLB(t *testing.T, path string) {
	t.Helper()
	makeBox := func(cx float32) render3d.Mesh {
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
				p := f.p[i]
				m.Positions = append(m.Positions, math3d.Vec3{X: p.X + cx, Y: p.Y, Z: p.Z})
				m.Normals = append(m.Normals, f.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
		return m
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("assembly")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"assembly": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "assembly",
				Parts: []scenemodel.Part{
					{
						Mesh:       makeBox(-1.5),
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "left_mat",
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
					{
						Mesh:       makeBox(1.5),
						MeshID:     1,
						MaterialID: 1,
						Material: scenemodel.Material{
							Name:      "right_mat",
							BaseColor: math3d.Vec4{X: 0.3, Y: 0.5, Z: 0.8, W: 1},
							Roughness: 0.4,
						},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test assembly glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test assembly glb: %v", err)
	}
}

func TestExplodeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "assembly.glb")
	outPath := filepath.Join(dir, "assembly-exploded.glb")
	mexpWriteTestAssemblyGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"explode", inPath,
		"-factor", "0.5",
		"-axis", "radial",
		"-by", "islands",
		"-weld-tol", "1e-5",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("explode exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mexpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "explode" || doc.Output != outPath ||
		doc.PartCount != 2 || doc.TotalTriangles != 24 || doc.MaxDisplacement <= 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with -by primitives -axis x -uniform.
	outPrim := filepath.Join(dir, "assembly-prim.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"explode", inPath,
		"-axis", "x",
		"-by", "primitives",
		"-uniform",
		"-o", outPrim,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("explode primitives exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPrim) || !strings.Contains(stdout.String(), "2 parts") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestExplodeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "assembly.glb")
	outPath := filepath.Join(dir, "out.glb")
	mexpWriteTestAssemblyGLB(t, inPath)

	cases := [][]string{
		{"explode"},
		{"explode", inPath},
		{"explode", inPath, "-factor", "-0.5", "-o", outPath},
		{"explode", inPath, "-axis", "diag", "-o", outPath},
		{"explode", inPath, "-by", "faces", "-o", outPath},
		{"explode", inPath, "-weld-tol", "0", "-o", outPath},
		{"explode", inPath, "-weld-tol", "-1e-5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
