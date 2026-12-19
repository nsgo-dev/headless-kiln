package meshu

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

func muvpkWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	// Two separate quads (2x2 and 1x1) with overlapping [0,1]^2 UVs.
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 2, Y: 0, Z: 0},
			{X: 2, Y: 2, Z: 0},
			{X: 0, Y: 2, Z: 0},
			{X: 3, Y: 0, Z: 0},
			{X: 4, Y: 0, Z: 0},
			{X: 4, Y: 1, Z: 0},
			{X: 3, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
			{X: 0, Y: 0},
			{X: 1, Y: 0},
			{X: 1, Y: 1},
			{X: 0, Y: 1},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3, 4, 5, 6, 4, 6, 7},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("quads")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"quads": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "quads",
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

func TestMeshUVPackCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quads.glb")
	outPath := filepath.Join(dir, "quads_packed.glb")
	muvpkWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvpack", inPath,
		"-margin", "0.02",
		"-normalize-scale=true",
		"-rotate=true",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvpack exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvpkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvpack" || doc.Output != outPath ||
		doc.UVChannel != 0 || doc.IslandCount != 2 || doc.Triangles != 4 ||
		!doc.NormalizeScale || !doc.AllowRotate || doc.Coverage <= 0 || doc.Coverage > 1 {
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
	if len(gdoc.Meshes) == 0 || len(gdoc.Meshes[0].Primitives[0].TexCoords0) != 8 {
		t.Fatalf("output glb missing TEXCOORD_0 attribute")
	}

	// Plain text run packing UV1 with -copy-from-uv0.
	outUV1 := filepath.Join(dir, "quads_uv1.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshuvpack", inPath,
		"-uv-channel", "1",
		"-copy-from-uv0",
		"-rotate=false",
		"-o", outUV1,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvpack uv1 exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outUV1) || !strings.Contains(stdout.String(), "uv1, 2 islands") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}

	dataUV1, err := os.ReadFile(outUV1)
	if err != nil {
		t.Fatalf("read uv1 glb: %v", err)
	}
	gdocUV1, err := gltf.Load(dataUV1, nil)
	if err != nil {
		t.Fatalf("gltf.Load uv1 failed: %v", err)
	}
	if len(gdocUV1.Meshes) == 0 || len(gdocUV1.Meshes[0].Primitives[0].TexCoords1) != 8 {
		t.Fatalf("output uv1 glb missing TEXCOORD_1 attribute")
	}
}

func TestMeshUVPackCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quads.glb")
	outPath := filepath.Join(dir, "out.glb")
	muvpkWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"meshuvpack"},
		{"meshuvpack", inPath},
		{"meshuvpack", inPath, inPath, "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	// Runtime error cases (invalid margin, invalid uv-channel).
	errCases := [][]string{
		{"meshuvpack", inPath, "-margin", "0.3", "-o", outPath},
		{"meshuvpack", inPath, "-uv-channel", "2", "-o", outPath},
	}
	for _, args := range errCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == ExitOK {
			t.Fatalf("args %v: expected non-zero exit code", args)
		}
	}
}
