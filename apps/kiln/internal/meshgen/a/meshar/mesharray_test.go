package meshar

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
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func marrModWriteTestBoxGLB(t *testing.T, path string, minX, minY, minZ, maxX, maxY, maxZ float32) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: minX, Y: minY, Z: minZ},
			{X: maxX, Y: minY, Z: minZ},
			{X: maxX, Y: maxY, Z: minZ},
			{X: minX, Y: maxY, Z: minZ},
			{X: minX, Y: minY, Z: maxZ},
			{X: maxX, Y: minY, Z: maxZ},
			{X: maxX, Y: maxY, Z: maxZ},
			{X: minX, Y: maxY, Z: maxZ},
		},
		Normals: []math3d.Vec3{
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
			{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
		},
		Indices: []uint32{
			0, 1, 2, 0, 2, 3,
			4, 6, 5, 4, 7, 6,
		},
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("pillar")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"pillar": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "pillar",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "marble",
							BaseColor: math3d.Vec4{X: 0.85, Y: 0.85, Z: 0.82, W: 1},
							Roughness: 0.6,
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

func TestMeshArrayCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inLinear := filepath.Join(dir, "unit.glb")
	outLinear := filepath.Join(dir, "linear.glb")
	marrModWriteTestBoxGLB(t, inLinear, 0, 0, 0, 1, 1, 1)

	// 1. Linear mode with -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"mesharray", inLinear,
		"-mode", "linear",
		"-count", "4",
		"-json",
		"-o", outLinear,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mesharray linear exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc marrModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal linear json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "mesharray" || doc.Output != outLinear ||
		doc.Mode != "linear" || doc.InstancesCreated != 4 ||
		doc.PrimitivesProcessed != 1 || doc.VerticesBefore != 8 || doc.VerticesAfter != 32 ||
		doc.TrianglesBefore != 4 || doc.TrianglesAfter != 16 {
		t.Fatalf("unexpected linear doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[0]) > 1e-5 || math.Abs(doc.BoundsMax[0]-4.0) > 1e-5 {
		t.Fatalf("expected linear X bounds [0,4], got [%v,%v]", doc.BoundsMin[0], doc.BoundsMax[0])
	}

	// Verify the output GLB is valid and parses cleanly.
	raw, err := os.ReadFile(outLinear)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(raw, nil); err != nil {
		t.Fatalf("gltf.Load output glb: %v", err)
	}

	// 2. Radial mode.
	inCentered := filepath.Join(dir, "centered.glb")
	outRadial := filepath.Join(dir, "radial.glb")
	marrModWriteTestBoxGLB(t, inCentered, -0.5, -0.5, -0.5, 0.5, 0.5, 0.5)

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"mesharray", inCentered,
		"-mode", "radial",
		"-count", "6",
		"-radius", "3",
		"-axis", "y",
		"-align-tangent=true",
		"-json",
		"-o", outRadial,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mesharray radial exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var radialDoc marrModResult
	if err := json.Unmarshal(stdout.Bytes(), &radialDoc); err != nil {
		t.Fatalf("unmarshal radial json: %v\n%s", err, stdout.String())
	}
	if !radialDoc.OK || radialDoc.Mode != "radial" || radialDoc.InstancesCreated != 6 || radialDoc.TrianglesAfter != 24 {
		t.Fatalf("unexpected radial doc: %+v", radialDoc)
	}
	if math.Abs(radialDoc.BoundsMin[0]+radialDoc.BoundsMax[0]) > 1e-5 ||
		math.Abs(radialDoc.BoundsMin[2]+radialDoc.BoundsMax[2]) > 1e-5 {
		t.Fatalf("expected symmetric radial bounds, got min=%v max=%v", radialDoc.BoundsMin, radialDoc.BoundsMax)
	}

	// 3. Grid mode (human text output).
	outGrid := filepath.Join(dir, "grid.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"mesharray", inLinear,
		"-mode", "grid",
		"-cols", "2",
		"-rows", "3",
		"-o", outGrid,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("mesharray grid exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "6 instances") || !strings.Contains(stdout.String(), "mode=grid") {
		t.Fatalf("unexpected grid text output: %q", stdout.String())
	}
}

func TestMeshArrayCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	marrModWriteTestBoxGLB(t, inPath, 0, 0, 0, 1, 1, 1)

	cases := []struct {
		name string
		args []string
	}{
		{"missing input", []string{"mesharray", "-o", outPath}},
		{"missing output", []string{"mesharray", inPath}},
		{"invalid mode", []string{"mesharray", inPath, "-mode", "helix", "-o", outPath}},
		{"invalid axis", []string{"mesharray", inPath, "-axis", "q", "-o", outPath}},
		{"count zero", []string{"mesharray", inPath, "-count", "0", "-o", outPath}},
		{"cols zero", []string{"mesharray", inPath, "-mode", "grid", "-cols", "0", "-o", outPath}},
		{"arc zero", []string{"mesharray", inPath, "-mode", "radial", "-arc", "0", "-o", outPath}},
		{"negative radius", []string{"mesharray", inPath, "-mode", "radial", "-radius", "-1", "-o", outPath}},
		{"step-scale too low", []string{"mesharray", inPath, "-step-scale", "0.05", "-o", outPath}},
		{"negative jitter", []string{"mesharray", inPath, "-jitter", "-0.2", "-o", outPath}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != ExitUsage {
				t.Fatalf("%s: expected ExitUsage (%d), got %d (stderr=%s)", tc.name, ExitUsage, code, stderr.String())
			}
		})
	}

	// Verify -json failure envelope on invalid input file.
	var stdout, stderr bytes.Buffer
	missingIn := filepath.Join(dir, "does-not-exist.glb")
	if code := Run([]string{"mesharray", missingIn, "-o", outPath, "-json"}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("expected ExitFailed for missing file, got %d", code)
	}
	var errDoc clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &errDoc); err != nil {
		t.Fatalf("unmarshal error json: %v\n%s", err, stdout.String())
	}
	if errDoc.OK || errDoc.Command != "mesharray" || errDoc.Error == "" {
		t.Fatalf("unexpected error json envelope: %+v", errDoc)
	}
}
