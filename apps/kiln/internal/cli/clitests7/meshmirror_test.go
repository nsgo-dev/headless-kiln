package clitests7

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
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

func mmirModWriteTestHalfBoxGLB(t *testing.T, path string) {
	t.Helper()
	minX, maxX := float32(0.0004), float32(1.0)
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

	m := render3d.Mesh{}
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
	node := scene3d.NewNode("half")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"half": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "half",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "armor",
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
		t.Fatalf("export test half box glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test half box glb: %v", err)
	}
}

func TestMeshMirrorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "half.glb")
	outPath := filepath.Join(dir, "mirrored.glb")
	mmirModWriteTestHalfBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := cliassetgraph.Run([]string{
		"meshmirror", inPath,
		"-axes", "xz",
		"-plane", "0",
		"-clip",
		"-merge-threshold", "0.001",
		"-flip-u",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshmirror exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.MmirModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshmirror" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.Axes != "xz" ||
		doc.TrianglesBefore != 12 || doc.TrianglesAfter != 48 ||
		doc.VerticesClipped == 0 ||
		math.Abs(doc.BoundsMin[0]+1.0) > 1e-4 || math.Abs(doc.BoundsMax[0]-1.0) > 1e-4 ||
		math.Abs(doc.BoundsMin[2]+1.0) > 1e-4 || math.Abs(doc.BoundsMax[2]-1.0) > 1e-4 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with default -axes x.
	outPlain := filepath.Join(dir, "mirrored_x.glb")
	stdout.Reset()
	stderr.Reset()
	if code := cliassetgraph.Run([]string{
		"meshmirror", inPath,
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != clicore.ExitOK {
		t.Fatalf("meshmirror plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "axes=x") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshMirrorCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "half.glb")
	outPath := filepath.Join(dir, "out.glb")
	mmirModWriteTestHalfBoxGLB(t, inPath)

	cases := [][]string{
		{"meshmirror"},
		{"meshmirror", inPath},
		{"meshmirror", inPath, "-axes", "w", "-o", outPath},
		{"meshmirror", inPath, "-axes", "xx", "-o", outPath},
		{"meshmirror", inPath, "-merge-threshold", "-0.1", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := cliassetgraph.Run(args, nil, &stdout, &stderr); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr.String())
		}
	}
}
