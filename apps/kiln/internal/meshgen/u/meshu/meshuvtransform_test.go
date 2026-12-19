package meshu

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
)

func muvtWriteTestQuadGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0.0, Y: 0.0},
			{X: 1.0, Y: 0.0},
			{X: 1.0, Y: 1.0},
			{X: 0.0, Y: 1.0},
		},
		UV2s: []math3d.Vec2{
			{X: 0.2, Y: 0.2},
			{X: 0.8, Y: 0.2},
			{X: 0.8, Y: 0.8},
			{X: 0.2, Y: 0.8},
		},
		Indices: []uint32{0, 1, 2, 0, 2, 3},
	}
	_ = m.GenerateTangents()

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

func TestMeshUVTransformCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "quad-uv.glb")
	muvtWriteTestQuadGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvtransform", inPath,
		"-scale-u", "2",
		"-scale-v", "3",
		"-offset-u", "0.5",
		"-offset-v", "-0.25",
		"-rotate", "90",
		"-pivot-u", "0.5",
		"-pivot-v", "0.5",
		"-flip-v",
		"-normalize",
		"-margin", "0.05",
		"-keep-aspect",
		"-recompute-tangents",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvtransform exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvtResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvtransform" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.UVsTransformed != 4 || doc.Channel != 0 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.UVMinAfter[0] < 0.05-1e-5 || doc.UVMaxAfter[0] > 0.95+1e-5 ||
		doc.UVMinAfter[1] < 0.05-1e-5 || doc.UVMaxAfter[1] > 0.95+1e-5 {
		t.Fatalf("normalized bounds outside [0.05, 0.95]: min=%v max=%v", doc.UVMinAfter, doc.UVMaxAfter)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	loaded, err := gltf.Load(data, nil)
	if err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}
	if len(loaded.Meshes) == 0 || len(loaded.Meshes[0].Primitives) == 0 || len(loaded.Meshes[0].Primitives[0].TexCoords0) != 4 {
		t.Fatalf("reloaded GLB missing TEXCOORD_0")
	}

	// Plain text run on channel 1.
	outCh1 := filepath.Join(dir, "quad-ch1.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshuvtransform", inPath,
		"-channel", "1",
		"-flip-u",
		"-o", outCh1,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvtransform ch1 exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCh1) || !strings.Contains(stdout.String(), "ch=1") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
	dataCh1, err := os.ReadFile(outCh1)
	if err != nil {
		t.Fatalf("read ch1 glb: %v", err)
	}
	loadedCh1, err := gltf.Load(dataCh1, nil)
	if err != nil {
		t.Fatalf("gltf.Load ch1 failed: %v", err)
	}
	tc1 := loadedCh1.Meshes[0].Primitives[0].TexCoords1
	if len(tc1) != 4 || math.Abs(float64(tc1[0].X)-0.8) > 1e-5 {
		t.Fatalf("unexpected TEXCOORD_1 after -flip-u: %+v", tc1)
	}
}

func TestMeshUVTransformCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "quad.glb")
	outPath := filepath.Join(dir, "out.glb")
	muvtWriteTestQuadGLB(t, inPath)

	cases := [][]string{
		{"meshuvtransform"},
		{"meshuvtransform", inPath},
		{"meshuvtransform", inPath, "-channel", "2", "-o", outPath},
		{"meshuvtransform", inPath, "-channel", "-1", "-o", outPath},
		{"meshuvtransform", inPath, "-scale-u", "0", "-o", outPath},
		{"meshuvtransform", inPath, "-scale-v", "0", "-o", outPath},
		{"meshuvtransform", inPath, "-scale-u", "NaN", "-o", outPath},
		{"meshuvtransform", inPath, "-offset-u", "Inf", "-o", outPath},
		{"meshuvtransform", inPath, "-rotate", "NaN", "-o", outPath},
		{"meshuvtransform", inPath, "-pivot-u", "Inf", "-o", outPath},
		{"meshuvtransform", inPath, "-margin", "-0.1", "-o", outPath},
		{"meshuvtransform", inPath, "-margin", "0.3", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Errorf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Non-existent input returns ExitFailed with JSON envelope when -json is set.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshuvtransform", filepath.Join(dir, "missing.glb"), "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("missing input: exit %d, want %d", code, ExitFailed)
	}
	var failDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Command != "meshuvtransform" || failDoc.Error == "" {
		t.Fatalf("unexpected failure json: %+v", failDoc)
	}
}
