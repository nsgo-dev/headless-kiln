package meshta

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

func mtanWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		// glTF layout: V runs down the image, against +Y.
		UVs: []math3d.Vec2{
			{X: 0, Y: 1},
			{X: 1, Y: 1},
			{X: 1, Y: 0},
			{X: 0, Y: 0},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quad")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quad": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quad",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "card",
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
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
}

func TestMeshTangentsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "quad_tan.glb")
	mtanWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshtangents", inPath,
		"-flip-handedness",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangents exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mtanResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshtangents" || doc.Output != outPath ||
		doc.Primitives != 1 || doc.PrimitivesUpdated != 1 || doc.Vertices != 4 ||
		doc.NegHanded != 4 || doc.PosHanded != 0 || doc.FallbackVertices != 0 ||
		!doc.FlipHandedness || !doc.RecomputeNormals || !doc.AngleWeight || !doc.Overwrite {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives[0].Tangents) != 4 {
		t.Fatalf("output glb missing TANGENT attribute")
	}

	// Plain text run with -angle-weight=false and -overwrite=false on already-tangentized GLB.
	outPlain := filepath.Join(dir, "quad_plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshtangents", outPath,
		"-angle-weight=false",
		"-overwrite=false",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshtangents plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "0/1 prims updated") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshTangentsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "out.glb")
	mtanWriteTestGLB(t, inPath)

	cases := [][]string{
		{"meshtangents"},
		{"meshtangents", inPath},
		{"meshtangents", inPath, inPath, "-o", outPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
