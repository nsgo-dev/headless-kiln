package meshli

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

func mlmpWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	h := float32(0.5)
	s := float32(0.57735027)
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: -h, Y: -h, Z: -h},
			{X: +h, Y: -h, Z: -h},
			{X: +h, Y: +h, Z: -h},
			{X: -h, Y: +h, Z: -h},
			{X: -h, Y: -h, Z: +h},
			{X: +h, Y: -h, Z: +h},
			{X: +h, Y: +h, Z: +h},
			{X: -h, Y: +h, Z: +h},
		},
		Normals: []math3d.Vec3{
			{X: -s, Y: -s, Z: -s},
			{X: +s, Y: -s, Z: -s},
			{X: +s, Y: +s, Z: -s},
			{X: -s, Y: +s, Z: -s},
			{X: -s, Y: -s, Z: +s},
			{X: +s, Y: -s, Z: +s},
			{X: +s, Y: +s, Z: +s},
			{X: -s, Y: +s, Z: +s},
		},
		UVs: []math3d.Vec2{
			{X: 0.1, Y: 0.1},
			{X: 0.2, Y: 0.2},
			{X: 0.3, Y: 0.3},
			{X: 0.4, Y: 0.4},
			{X: 0.5, Y: 0.5},
			{X: 0.6, Y: 0.6},
			{X: 0.7, Y: 0.7},
			{X: 0.8, Y: 0.8},
		},
		Indices: []uint32{
			4, 5, 6, 4, 6, 7,
			1, 0, 3, 1, 3, 2,
			5, 1, 2, 5, 2, 6,
			0, 4, 7, 0, 7, 3,
			7, 6, 2, 7, 2, 3,
			0, 1, 5, 0, 5, 4,
		},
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
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "mat",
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

func TestMeshLightmapCLIEndToEnd(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube_lm.glb")
	mlmpWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshlightmap", inPath,
		"-uv-channel", "1",
		"-angle", "66",
		"-resolution", "512",
		"-pad-pixels", "4",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlightmap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mlmpResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshlightmap" || doc.Output != outPath ||
		doc.UVChannel != 1 || doc.Resolution != 512 || doc.PadPixels != 4 ||
		doc.ChartCount != 6 || doc.Vertices != 24 || doc.Triangles != 12 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.Coverage <= 0 || doc.Coverage > 1 || doc.TexelDensity <= 0 {
		t.Fatalf("unexpected coverage/density: %+v", doc)
	}
	if doc.UVMin[0] <= 0 || doc.UVMin[1] <= 0 || doc.UVMax[0] >= 1 || doc.UVMax[1] >= 1 {
		t.Fatalf("expected UV bounds strictly in (0,1): min=%v max=%v", doc.UVMin, doc.UVMax)
	}

	glbBytes, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	decoded, err := gltf.Load(glbBytes, nil)
	if err != nil {
		t.Fatalf("decode output glb: %v", err)
	}
	prim := decoded.Meshes[0].Primitives[0]
	if len(prim.TexCoords0) != 24 || len(prim.TexCoords1) != 24 {
		t.Fatalf("expected 24 TEXCOORD_0 and 24 TEXCOORD_1, got %d and %d", len(prim.TexCoords0), len(prim.TexCoords1))
	}

	// Non-JSON text output path.
	outText := filepath.Join(dir, "cube_text.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshlightmap", inPath, "-o", outText,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlightmap text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "uv=TEXCOORD_1") || !strings.Contains(stdout.String(), "charts=6") {
		t.Fatalf("unexpected text stdout: %q", stdout.String())
	}
}

func TestMeshLightmapCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mlmpWriteTestGLB(t, inPath)

	cases := []struct {
		name string
		args []string
	}{
		{"missing-input", []string{"meshlightmap", "-o", outPath}},
		{"missing-output", []string{"meshlightmap", inPath}},
		{"bad-uv-channel", []string{"meshlightmap", inPath, "-uv-channel", "2", "-o", outPath}},
		{"bad-angle", []string{"meshlightmap", inPath, "-angle", "0", "-o", outPath}},
		{"bad-resolution", []string{"meshlightmap", inPath, "-resolution", "8", "-o", outPath}},
		{"bad-pad-pixels", []string{"meshlightmap", inPath, "-pad-pixels", "-1", "-o", outPath}},
		{"pad-too-large", []string{"meshlightmap", inPath, "-resolution", "32", "-pad-pixels", "16", "-o", outPath}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code == ExitOK {
				t.Fatalf("expected non-zero exit for %s, got ExitOK (stdout=%s)", tc.name, stdout.String())
			}
		})
	}
}
