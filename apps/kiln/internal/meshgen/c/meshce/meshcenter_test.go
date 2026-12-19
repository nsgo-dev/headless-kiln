package meshce

import (
	"bytes"
	"encoding/json"
	"math"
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

func mctrWriteTestBoxGLB(t *testing.T, path string) {
	t.Helper()
	m := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 3, Y: 2, Z: -4},
			{X: 7, Y: 2, Z: -4},
			{X: 7, Y: 6, Z: -4},
			{X: 3, Y: 6, Z: -4},
			{X: 3, Y: 2, Z: -2},
			{X: 7, Y: 2, Z: -2},
			{X: 7, Y: 6, Z: -2},
			{X: 3, Y: 6, Z: -2},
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
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.4, Z: 0.2, W: 1},
							Roughness: 0.75,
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

func TestMeshCenterCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "crate-centered.glb")
	mctrWriteTestBoxGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcenter", inPath,
		"-anchor", "bottom",
		"-mode", "bounds",
		"-fit-size", "2.0",
		"-fit-axis", "y",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcenter exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mctrResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcenter" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 8 ||
		doc.Anchor != "bottom" || doc.Mode != "bounds" {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.ScaleApplied-0.5) > 1e-6 {
		t.Fatalf("expected ScaleApplied=0.5, got %v", doc.ScaleApplied)
	}
	if math.Abs(doc.BoundsMinAfter[1]) > 1e-5 || math.Abs(doc.BoundsMaxAfter[1]-2.0) > 1e-5 {
		t.Fatalf("expected grounded height 2.0, got minY=%v maxY=%v", doc.BoundsMinAfter[1], doc.BoundsMaxAfter[1])
	}
	if math.Abs(doc.SizeAfter[0]-2.0) > 1e-5 || math.Abs(doc.SizeAfter[1]-2.0) > 1e-5 || math.Abs(doc.SizeAfter[2]-1.0) > 1e-5 {
		t.Fatalf("unexpected SizeAfter: %+v", doc.SizeAfter)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with top anchor and offset.
	outPlain := filepath.Join(dir, "crate-top.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcenter", inPath,
		"-anchor", "top",
		"-offset-y", "1.0",
		"-o", outPlain,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcenter plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPlain) || !strings.Contains(stdout.String(), "anchor=top") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshCenterCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	outPath := filepath.Join(dir, "out.glb")
	mctrWriteTestBoxGLB(t, inPath)

	cases := [][]string{
		{"meshcenter"},
		{"meshcenter", inPath},
		{"meshcenter", inPath, "-anchor", "side", "-o", outPath},
		{"meshcenter", inPath, "-mode", "median", "-o", outPath},
		{"meshcenter", inPath, "-fit-size", "-1.0", "-o", outPath},
		{"meshcenter", inPath, "-fit-size", "NaN", "-o", outPath},
		{"meshcenter", inPath, "-fit-axis", "w", "-o", outPath},
		{"meshcenter", inPath, "-offset-x", "NaN", "-o", outPath},
		{"meshcenter", inPath, "-offset-y", "Inf", "-o", outPath},
		{"meshcenter", inPath, "-offset-z", "-Inf", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
