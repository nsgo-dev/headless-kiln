package cli

import (
	"bytes"
	"encoding/json"
	"math"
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

func mbvlModWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type faceDef struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceDef{
		{n: math3d.Vec3{Z: 1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{n: math3d.Vec3{Z: -1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		{n: math3d.Vec3{X: 1}, p: [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{n: math3d.Vec3{X: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: 1}, p: [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{n: math3d.Vec3{Y: -1}, p: [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	var positions, normals []math3d.Vec3
	var uvs []math3d.Vec2
	var indices []uint32
	for _, f := range faces {
		base := uint32(len(positions))
		for i := 0; i < 4; i++ {
			positions = append(positions, f.p[i])
			normals = append(normals, f.n)
			uvs = append(uvs, uvQuad[i])
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("crate")
	root.AddChild(node)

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
							Name:      "armor",
							BaseColor: math3d.Vec4{X: 0.5, Y: 0.55, Z: 0.6, W: 1},
							Metallic:  0.85,
							Roughness: 0.3,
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

func TestMeshBevelCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "crate-bevel.glb")
	mbvlModWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbevel", inPath,
		"-width", "0.1",
		"-angle", "30",
		"-clamp-overlap",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbevel exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbvlModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbevel" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.CreaseEdgesBeveled != 12 || doc.CornersFilled != 8 ||
		doc.TrianglesBefore != 12 || doc.TrianglesAfter != 44 ||
		math.Abs(doc.Width-0.1) > 1e-9 || math.Abs(doc.AngleDeg-30.0) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	for axis := 0; axis < 3; axis++ {
		if math.Abs(doc.BoundsMin[axis]) > 1e-4 || math.Abs(doc.BoundsMax[axis]-1.0) > 1e-4 {
			t.Fatalf("unexpected bounds on axis %d: [%v, %v]", axis, doc.BoundsMin[axis], doc.BoundsMax[axis])
		}
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with smooth normals.
	outSmooth := filepath.Join(dir, "crate-smooth.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshbevel", inPath,
		"-width", "0.05",
		"-angle", "30",
		"-smooth-normals",
		"-o", outSmooth,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbevel plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outSmooth) || !strings.Contains(stdout.String(), "12->44 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshBevelCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "out.glb")
	mbvlModWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshbevel"},
		{"meshbevel", inPath},
		{"meshbevel", inPath, "-width", "0", "-o", outPath},
		{"meshbevel", inPath, "-width", "-0.05", "-o", outPath},
		{"meshbevel", inPath, "-width", "NaN", "-o", outPath},
		{"meshbevel", inPath, "-angle", "-1", "-o", outPath},
		{"meshbevel", inPath, "-angle", "181", "-o", outPath},
		{"meshbevel", inPath, "-angle", "Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
