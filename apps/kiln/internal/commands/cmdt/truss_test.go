package cmdt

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

func trssWriteTestCubeGLB(t *testing.T, path string) {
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
	uvs := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvs[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	root.AddChild(node)
	b := &scenemodel.Built{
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
							Name:      "base",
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
	data, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("export test cube: %v", err)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write test cube: %v", err)
	}
}

func TestTrussCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-truss.glb")
	outPath2 := filepath.Join(dir, "cube-truss-2.glb")
	trssWriteTestCubeGLB(t, inPath)

	// 1. JSON run with -feature-angle 15 and -keep-original.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"truss", inPath,
		"-radius", "0.03",
		"-sides", "6",
		"-feature-angle", "15",
		"-nodes=true",
		"-node-scale", "1.25",
		"-keep-original",
		"-color", "#4a5568",
		"-metallic", "0.8",
		"-roughness", "0.3",
		"-o", outPath,
		"-json",
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("kiln truss exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc trssResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "truss" {
		t.Fatalf("unexpected header: %+v", doc)
	}
	if doc.UniqueEdges != 18 || doc.KeptEdges != 12 || doc.SkippedFlatEdges != 6 || doc.JointNodes != 8 {
		t.Fatalf("unexpected truss counts: %+v", doc.TrussReport)
	}
	if doc.TrianglesBefore != 12 || doc.TrianglesAfter <= 12 {
		t.Fatalf("unexpected triangles: before=%d after=%d", doc.TrianglesBefore, doc.TrianglesAfter)
	}

	// Verify GLB round-trip.
	b1, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read out1: %v", err)
	}
	if _, err := gltf.Load(b1, nil); err != nil {
		t.Fatalf("gltf.Load failed: %v", err)
	}

	// 2. Text run & byte determinism.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{
		"truss", inPath,
		"-radius", "0.03",
		"-sides", "6",
		"-feature-angle", "15",
		"-nodes=true",
		"-node-scale", "1.25",
		"-keep-original",
		"-color", "#4a5568",
		"-metallic", "0.8",
		"-roughness", "0.3",
		"-o", outPath2,
	}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("second run exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "edges 12 kept/18 unique") {
		t.Fatalf("unexpected text summary:\n%s", stdout.String())
	}
	b2, err := os.ReadFile(outPath2)
	if err != nil {
		t.Fatalf("read out2: %v", err)
	}
	if !bytes.Equal(b1, b2) {
		t.Fatalf("truss GLB output is not byte-deterministic (%d vs %d bytes)", len(b1), len(b2))
	}
}

func TestTrussCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	trssWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing input", []string{"truss", "-o", outPath}, ExitUsage},
		{"missing -o", []string{"truss", inPath}, ExitUsage},
		{"zero radius", []string{"truss", inPath, "-radius", "0", "-o", outPath}, ExitUsage},
		{"sides out of range", []string{"truss", inPath, "-sides", "20", "-o", outPath}, ExitUsage},
		{"feature-angle out of range", []string{"truss", inPath, "-feature-angle", "200", "-o", outPath}, ExitUsage},
		{"node-scale out of range", []string{"truss", inPath, "-node-scale", "0.1", "-o", outPath}, ExitUsage},
		{"invalid color", []string{"truss", inPath, "-color", "xyz", "-o", outPath}, ExitUsage},
		{"metallic out of range", []string{"truss", inPath, "-metallic", "1.5", "-o", outPath}, ExitUsage},
		{"roughness out of range", []string{"truss", inPath, "-roughness", "-0.2", "-o", outPath}, ExitUsage},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
