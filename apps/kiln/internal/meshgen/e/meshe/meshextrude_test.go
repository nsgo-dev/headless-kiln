package meshe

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

func mextWriteTestCubeGLB(t *testing.T, path string) {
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
		0, 2, 1, 0, 3, 2, // -Z
		4, 5, 6, 4, 6, 7, // +Z
		0, 1, 5, 0, 5, 4, // -Y
		3, 7, 6, 3, 6, 2, // +Y
		0, 4, 7, 0, 7, 3, // -X
		1, 2, 6, 1, 6, 5, // +X
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("hull")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"hull": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "hull",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "alloy",
							BaseColor: math3d.Vec4{X: 0.55, Y: 0.6, Z: 0.65, W: 1},
							Roughness: 0.4,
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

func TestMeshExtrudeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hull.glb")
	outPath := filepath.Join(dir, "hull-extruded.glb")
	mextWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshextrude", inPath,
		"-distance", "0.25",
		"-inset", "0.4",
		"-select", "up",
		"-min-dot", "0.5",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshextrude exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mextResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshextrude" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.TrianglesBefore != 12 || doc.TrianglesAfter != 24 ||
		doc.FacesExtruded != 2 || doc.FacesUnchanged != 10 ||
		doc.Select != "up" || math.Abs(doc.Distance-0.25) > 1e-9 || math.Abs(doc.Inset-0.4) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMax[1]-1.25) > 1e-4 {
		t.Fatalf("expected top BoundsMax[1]=1.25, got %v", doc.BoundsMax[1])
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with random greeble selection and jitter.
	outGreeble := filepath.Join(dir, "hull-greeble.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshextrude", inPath,
		"-distance", "0.15",
		"-inset", "0.5",
		"-select", "random",
		"-ratio", "0.5",
		"-jitter", "0.4",
		"-seed", "7",
		"-o", outGreeble,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshextrude plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outGreeble) || !strings.Contains(stdout.String(), "select=random") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshExtrudeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hull.glb")
	outPath := filepath.Join(dir, "out.glb")
	mextWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshextrude"},
		{"meshextrude", inPath},
		{"meshextrude", inPath, "-distance", "0", "-o", outPath},
		{"meshextrude", inPath, "-distance", "NaN", "-o", outPath},
		{"meshextrude", inPath, "-inset", "-0.1", "-o", outPath},
		{"meshextrude", inPath, "-inset", "0.96", "-o", outPath},
		{"meshextrude", inPath, "-select", "bogus", "-o", outPath},
		{"meshextrude", inPath, "-min-dot", "1.5", "-o", outPath},
		{"meshextrude", inPath, "-ratio", "0", "-o", outPath},
		{"meshextrude", inPath, "-ratio", "1.2", "-o", outPath},
		{"meshextrude", inPath, "-jitter", "-0.1", "-o", outPath},
		{"meshextrude", inPath, "-jitter", "1.5", "-o", outPath},
		{"meshextrude", inPath, "-faces", "cone:1", "-o", outPath},
		{"meshextrude", inPath, "-region", "-inset", "0.2", "-o", outPath},
		{"meshextrude", inPath, "-faces", "all", "-select", "up", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}

func TestMeshExtrudeCLIRegion(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "hull.glb")
	outPath := filepath.Join(dir, "hull-region.glb")
	mextWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"meshextrude", inPath, "-region", "-faces", "normal:0,1,0", "-distance", "0.25", "-json", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshextrude -region exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var doc mextRegionResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Faces != "normal:0,1,0" || doc.Mode != "region" || doc.FacesSelected != 2 || doc.Regions != 1 || doc.BoundaryEdges != 4 || doc.TrianglesBefore != 12 || doc.TrianglesAfter != 20 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMax[1]-1.25) > 1e-4 {
		t.Fatalf("expected top BoundsMax[1]=1.25, got %v", doc.BoundsMax[1])
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshextrude", inPath, "-faces", "normal:0,1,0", "-distance", "0.25", "-o", outPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshextrude -faces exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=individual") || !strings.Contains(stdout.String(), "12->24 tris") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}
