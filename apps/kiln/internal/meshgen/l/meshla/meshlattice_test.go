package meshla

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

func mltcWriteTestPillarGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -1, Y: 0, Z: -1},
		{X: 1, Y: 0, Z: -1},
		{X: 1, Y: 2, Z: -1},
		{X: -1, Y: 2, Z: -1},
		{X: -1, Y: 0, Z: 1},
		{X: 1, Y: 0, Z: 1},
		{X: 1, Y: 2, Z: 1},
		{X: -1, Y: 2, Z: 1},
	}
	indices := []uint32{
		0, 2, 1, 0, 3, 2,
		4, 5, 6, 4, 6, 7,
		0, 1, 5, 0, 5, 4,
		3, 7, 6, 3, 6, 2,
		0, 4, 7, 0, 7, 3,
		1, 2, 6, 1, 6, 5,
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
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "stone",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1},
							Roughness: 0.8,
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

func TestMeshLatticeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "pillar.glb")
	outPath := filepath.Join(dir, "pillar-lattice.glb")
	mltcWriteTestPillarGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshlattice", inPath,
		"-preset", "cartoon-lean",
		"-top-scale-x", "1.1",
		"-strength", "0.8",
		"-smooth",
		"-recompute-normals",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlattice exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mltcResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshlattice" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed == 0 ||
		doc.Preset != "cartoon-lean" || !doc.Smooth ||
		math.Abs(doc.Strength-0.8) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if doc.MaxDisplacement <= 0 {
		t.Fatalf("expected positive maxDisplacement, got %v", doc.MaxDisplacement)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with custom top-scale-x.
	outCustom := filepath.Join(dir, "pillar-custom.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshlattice", inPath,
		"-top-scale-x", "2.0",
		"-o", outCustom,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshlattice plain exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outCustom) || !strings.Contains(stdout.String(), "preset=custom") {
		t.Fatalf("unexpected plain stdout: %q", stdout.String())
	}
}

func TestMeshLatticeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "pillar.glb")
	outPath := filepath.Join(dir, "out.glb")
	mltcWriteTestPillarGLB(t, inPath)

	cases := [][]string{
		{"meshlattice"},
		{"meshlattice", inPath},
		{"meshlattice", inPath, "-preset", "invalid", "-o", outPath},
		{"meshlattice", inPath, "-top-scale-x", "0", "-o", outPath},
		{"meshlattice", inPath, "-top-scale-z", "-1", "-o", outPath},
		{"meshlattice", inPath, "-bottom-scale-x", "0", "-o", outPath},
		{"meshlattice", inPath, "-bottom-scale-z", "-0.5", "-o", outPath},
		{"meshlattice", inPath, "-front-scale-y", "0", "-o", outPath},
		{"meshlattice", inPath, "-back-scale-y", "-2", "-o", outPath},
		{"meshlattice", inPath, "-top-shift-x", "NaN", "-o", outPath},
		{"meshlattice", inPath, "-top-shift-z", "Inf", "-o", outPath},
		{"meshlattice", inPath, "-strength", "-0.1", "-o", outPath},
		{"meshlattice", inPath, "-strength", "2.5", "-o", outPath},
	}

	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
