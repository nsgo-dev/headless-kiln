package meshwe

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

func mwldmWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	// 2 triangles forming a quad (6 duplicated vertices) plus a micro-sliver triangle (3 vertices).
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
			{X: 0, Y: 1, Z: 0},
			// Micro-sliver with two vertices 0.0005 apart (within default distance 0.001).
			{X: 1, Y: 0, Z: 0},
			{X: 1.0005, Y: 0, Z: 0},
			{X: 1, Y: 1, Z: 0},
		},
		Normals: []math3d.Vec3{
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1},
			{Z: 1}, {Z: 1}, {Z: 1},
		},
		UVs: []math3d.Vec2{
			{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1},
			{X: 0, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1},
			{X: 1, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1},
		},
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

func TestMeshWeldCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	outPath := filepath.Join(dir, "welded.glb")
	mwldmWriteTestGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshweld", inPath,
		"-distance", "0.001",
		"-respect-uvs=true",
		"-respect-normals=true",
		"-normal-angle", "30",
		"-drop-degenerates=true",
		"-recompute-normals=false",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshweld exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mwldmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshweld" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesBefore != 9 || doc.VerticesAfter != 4 ||
		doc.VerticesMerged != 5 || doc.TrianglesBefore != 3 || doc.TrianglesAfter != 2 ||
		doc.DegeneratesDropped != 1 {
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
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives[0].Positions) != 4 ||
		len(gdoc.Meshes[0].Primitives[0].Indices) != 6 {
		t.Fatalf("unexpected output glb primitive: pos=%d idx=%d",
			len(gdoc.Meshes[0].Primitives[0].Positions), len(gdoc.Meshes[0].Primitives[0].Indices))
	}

	// Plain text run on already-welded GLB.
	outPlain := filepath.Join(dir, "welded_plain.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshweld", outPath,
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshweld plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "merged=0") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshWeldCLIUsageAndErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "input.glb")
	outPath := filepath.Join(dir, "out.glb")
	mwldmWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"meshweld"},
		{"meshweld", inPath},
		{"meshweld", inPath, "-distance", "0", "-o", outPath},
		{"meshweld", inPath, "-distance", "-0.1", "-o", outPath},
		{"meshweld", inPath, "-uv-threshold", "-1", "-o", outPath},
		{"meshweld", inPath, "-normal-angle", "-5", "-o", outPath},
		{"meshweld", inPath, "-normal-angle", "200", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit %d, want %d (stderr=%s)", args, code, ExitUsage, stderr.String())
		}
	}

	// Missing input file with -json emits a valid failure envelope.
	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshweld", filepath.Join(dir, "missing.glb"),
		"-json", "-o", outPath,
	}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("missing input: exit %d, want %d", code, ExitFailed)
	}
	var failDoc struct {
		OK    bool   `json:"ok"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal failure json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Error == "" {
		t.Fatalf("unexpected failure envelope: %+v", failDoc)
	}
}
