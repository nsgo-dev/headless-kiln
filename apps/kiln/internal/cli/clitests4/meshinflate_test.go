package clitests4

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clipose"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest1"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func minfWriteTestCubeGLB(t *testing.T, path string) {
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
	node := scene3d.NewNode("armor")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"armor": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "armor",
				Parts: []scenemodel.Part{
					{
						Mesh: render3d.Mesh{
							Positions: positions,
							Indices:   indices,
						},
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "steel",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.65, Z: 0.7, W: 1},
							Roughness: 0.35,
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

func TestMeshInflateCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "armor.glb")
	outPath := filepath.Join(dir, "armor-inflated.glb")
	minfWriteTestCubeGLB(t, inPath)

	code, stdout, stderr := clitest1.RunCapture(t, "meshinflate", inPath, "-amount", "0.05", "-even", "-axes", "xyz", "-lock-base", "-recompute-normals", "-json", "-o", outPath)
	if code != clicore.ExitOK {
		t.Fatalf("meshinflate exit %d, stderr=%s stdout=%s", code, stderr, stdout)
	}
	var doc clipose.MeshinflateResult
	clitest1.DecodeOne(t, stdout, &doc)
	if !doc.OK || doc.Command != "meshinflate" || doc.Output != outPath ||
		doc.PrimitivesProcessed != 1 || doc.VerticesProcessed != 36 || doc.UniquePositions != 8 ||
		doc.VerticesLocked != 18 || !doc.EvenOffset || doc.Axes != "xyz" ||
		math.Abs(doc.Amount-0.05) > 1e-9 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-5 {
		t.Fatalf("expected locked base BoundsMin[1]=0, got %v", doc.BoundsMin[1])
	}
	if math.Abs(doc.BoundsMax[1]-1.05) > 1e-4 {
		t.Fatalf("expected top face BoundsMax[1]=1.05, got %v", doc.BoundsMax[1])
	}
	if doc.MaxDisplacement <= 0 || doc.MeanDisplacement <= 0 {
		t.Fatalf("expected positive displacement, got max=%v mean=%v", doc.MaxDisplacement, doc.MeanDisplacement)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	if _, err := gltf.Load(data, nil); err != nil {
		t.Fatalf("gltf.Load output failed: %v", err)
	}

	// Plain text run with negative shrink on xz axes.
	outShrink := filepath.Join(dir, "armor-shrunk.glb")
	code, stdout, stderr = clitest1.RunCapture(t, "meshinflate", inPath, "-amount", "-0.04", "-axes", "xz", "-clamp", "0.05", "-o", outShrink)
	if code != clicore.ExitOK {
		t.Fatalf("meshinflate plain exit %d, stderr=%s", code, stderr)
	}
	if !strings.Contains(stdout, outShrink) || !strings.Contains(stdout, "axes=xz") {
		t.Fatalf("unexpected plain stdout: %q", stdout)
	}
}

func TestMeshInflateCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "armor.glb")
	outPath := filepath.Join(dir, "out.glb")
	minfWriteTestCubeGLB(t, inPath)

	cases := [][]string{
		{"meshinflate"},
		{"meshinflate", inPath},
		{"meshinflate", inPath, "-amount", "NaN", "-o", outPath},
		{"meshinflate", inPath, "-amount", "Inf", "-o", outPath},
		{"meshinflate", inPath, "-clamp", "-0.1", "-o", outPath},
		{"meshinflate", inPath, "-clamp", "NaN", "-o", outPath},
		{"meshinflate", inPath, "-axes", "xyw", "-o", outPath},
		{"meshinflate", inPath, "-axes", "", "-o", outPath},
	}

	for _, args := range cases {
		if code, _, stderr := clitest1.RunCapture(t, args...); code != clicore.ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, clicore.ExitUsage, stderr)
		}
	}
}
