package meshcap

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

func mcapWriteTestOpenBoxGLB(t *testing.T, path string) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	root.AddChild(node)

	type faceSpec struct {
		verts  [4]math3d.Vec3
		normal math3d.Vec3
	}
	// Open-top cube: 5 faces (10 triangles), 1 open 4-edge loop on Y=1.
	faces := []faceSpec{
		{verts: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}, normal: math3d.Vec3{Y: -1}},
		{verts: [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}, normal: math3d.Vec3{Z: 1}},
		{verts: [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}, normal: math3d.Vec3{Z: -1}},
		{verts: [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}, normal: math3d.Vec3{X: 1}},
		{verts: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}, normal: math3d.Vec3{X: -1}},
	}
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		positions = append(positions, f.verts[:]...)
		for range 4 {
			normals = append(normals, f.normal)
		}
		uvs = append(uvs,
			math3d.Vec2{X: 0, Y: 0},
			math3d.Vec2{X: 1, Y: 0},
			math3d.Vec2{X: 1, Y: 1},
			math3d.Vec2{X: 0, Y: 1},
		)
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "crate",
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
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.55, Y: 0.35, Z: 0.2, W: 1},
							Roughness: 0.85,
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

func TestMeshCapCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "open-crate.glb")
	outFan := filepath.Join(dir, "capped-fan.glb")
	outEar := filepath.Join(dir, "capped-earclip.glb")
	mcapWriteTestOpenBoxGLB(t, inPath)

	// JSON mode with fan triangulation.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcap", inPath,
		"-method", "fan",
		"-json",
		"-o", outFan,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcap fan exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcap" || doc.Output != outFan ||
		doc.PrimitivesProcessed != 1 || doc.LoopsFound != 1 || doc.LoopsCapped != 1 || doc.LoopsSkipped != 0 ||
		doc.TrianglesBefore != 10 || doc.CapTrianglesAdded != 4 || doc.TrianglesAfter != 14 ||
		doc.OpenEdgesBefore != 4 || doc.OpenEdgesAfter != 0 || doc.Method != "fan" {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outFan)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text mode with earclip triangulation.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcap", inPath,
		"-method", "earclip",
		"-o", outEar,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcap earclip exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outEar) || !strings.Contains(stdout.String(), "10->12 tris") || !strings.Contains(stdout.String(), "open edges 4->0") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "open-crate.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcapWriteTestOpenBoxGLB(t, inPath)

	cases := [][]string{
		{"meshcap"},
		{"meshcap", inPath},
		{"meshcap", inPath, "-max-sides", "-1", "-o", outPath},
		{"meshcap", inPath, "-method", "quad", "-o", outPath},
		{"meshcap", inPath, "-method", "invalid", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
