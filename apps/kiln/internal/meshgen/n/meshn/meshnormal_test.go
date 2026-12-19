package meshn

import (
	"bytes"
	"encoding/json"
	"math"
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

func mnrmModWriteTestCubeGLB(t *testing.T, path string, inverted bool) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: 0, Y: 0, Z: 0},
		{X: 1, Y: 0, Z: 0},
		{X: 1, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 1, Z: 1},
		{X: 0, Y: 1, Z: 1},
	}
	indices := []uint32{
		4, 5, 6, 4, 6, 7,
		1, 0, 3, 1, 3, 2,
		5, 1, 2, 5, 2, 6,
		0, 4, 7, 0, 7, 3,
		7, 6, 2, 7, 2, 3,
		0, 1, 5, 0, 5, 4,
	}
	if inverted {
		for i := 0; i < len(indices); i += 3 {
			indices[i+1], indices[i+2] = indices[i+2], indices[i+1]
		}
	}
	normals := make([]math3d.Vec3, len(positions))
	for i := range normals {
		normals[i] = math3d.Vec3{Y: 1}
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("prop")
	root.AddChild(node)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "prop",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Normals:   normals,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.65, W: 1},
							Metallic:  0.8,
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

func TestMeshNormalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "inverted.glb")
	outPath := filepath.Join(dir, "autosmooth.glb")
	mnrmModWriteTestCubeGLB(t, inPath, true)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshnormal", inPath,
		"-mode", "autosmooth",
		"-angle", "35",
		"-weight-power", "2.5",
		"-recalc-outside",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnormal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mnrmModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshnormal" || doc.Output != outPath ||
		doc.Mode != "autosmooth" || doc.InputVertices != 8 || doc.OutputVertices != 24 ||
		doc.Triangles != 12 || doc.FlippedComponents != 1 || doc.FlippedTriangles != 12 ||
		doc.SplitVertices != 16 || math.Abs(doc.SmoothAngle-35) > 1e-9 || math.Abs(doc.WeightPower-2.5) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with radial + flip.
	outRadial := filepath.Join(dir, "radial.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshnormal", inPath,
		"-mode", "radial",
		"-flip",
		"-o", outRadial,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshnormal radial exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outRadial) || !strings.Contains(stdout.String(), "mode=radial") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshNormalCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mnrmModWriteTestCubeGLB(t, inPath, false)

	cases := []struct {
		name     string
		args     []string
		wantExit int
	}{
		{"missing args", []string{"meshnormal", "-o", outPath}, ExitUsage},
		{"missing output", []string{"meshnormal", inPath}, ExitUsage},
		{"bad mode", []string{"meshnormal", inPath, "-mode", "invalid", "-o", outPath}, ExitUsage},
		{"bad angle", []string{"meshnormal", inPath, "-angle", "200", "-o", outPath}, ExitUsage},
		{"bad weight power", []string{"meshnormal", inPath, "-weight-power", "15", "-o", outPath}, ExitUsage},
		{"missing input file", []string{"meshnormal", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantExit {
				t.Fatalf("got exit %d, want %d (stderr=%s)", code, tc.wantExit, stderr.String())
			}
		})
	}
}
