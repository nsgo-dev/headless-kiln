package meshu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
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

func muvcpyWriteTestGLB(t *testing.T, path string) (uv0, uv1 []math3d.Vec2) {
	t.Helper()
	uv0 = []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}
	uv1 = []math3d.Vec2{{X: 0.1, Y: 0.2}, {X: 0.5, Y: 0.2}, {X: 0.5, Y: 0.8}, {X: 0.1, Y: 0.8}}
	makeQuad := func(u0, u1 []math3d.Vec2) render3d.Mesh {
		return render3d.Mesh{
			Positions: []math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}},
			Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1}},
			UVs:       u0,
			UV2s:      u1,
			Indices:   []uint32{0, 1, 2, 0, 2, 3},
		}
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
						Mesh:       makeQuad(uv0, uv1),
						MeshID:     0,
						MaterialID: 0,
						Material:   scenemodel.Material{Name: "Wall_Concrete", BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1}, Roughness: 0.7},
					},
					{
						Mesh:       makeQuad(uv0, nil),
						MeshID:     1,
						MaterialID: 1,
						Material:   scenemodel.Material{Name: "Trim_Metal", BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1}, Metallic: 0.9, Roughness: 0.2},
					},
				},
			},
		},
		Meshes:    2,
		Materials: 2,
	}
	glb, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("export test glb: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("write test glb: %v", err)
	}
	return uv0, uv1
}

func TestMeshUVCopyCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outCopy := filepath.Join(dir, "prop-copy.glb")
	outSwap := filepath.Join(dir, "prop-swap.glb")
	uv0, uv1 := muvcpyWriteTestGLB(t, inPath)

	// Copy UV0 -> UV1 with -only-missing and -json.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshuvcopy", inPath,
		"-mode", "copy",
		"-from", "0",
		"-to", "1",
		"-only-missing",
		"-json",
		"-o", outCopy,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcopy copy exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc muvcpyResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshuvcopy" || doc.Output != outCopy ||
		doc.Mode != "copy" || doc.From != 0 || doc.To != 1 ||
		doc.TotalPrimitives != 2 || doc.ModifiedPrimitives != 1 || doc.SkippedPrimitives != 1 {
		t.Fatalf("unexpected json report: %+v", doc)
	}

	outBytes, err := os.ReadFile(outCopy)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	parsed, err := gltf.Load(outBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load: %v", err)
	}
	if !slices.Equal(parsed.Meshes[0].Primitives[0].TexCoords1, uv1) {
		t.Fatalf("Wall_Concrete TexCoords1 should be preserved")
	}
	if !slices.Equal(parsed.Meshes[0].Primitives[1].TexCoords1, uv0) {
		t.Fatalf("Trim_Metal TexCoords1 should be copied from UV0")
	}

	// Swap UV0 <-> UV1 on -match wall (human output).
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshuvcopy", inPath,
		"-mode", "swap",
		"-match", "wall",
		"-o", outSwap,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshuvcopy swap exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	if !strings.Contains(stdout.String(), "1/2 primitives modified") {
		t.Fatalf("unexpected human output: %s", stdout.String())
	}
	swapBytes, err := os.ReadFile(outSwap)
	if err != nil {
		t.Fatalf("read swap glb: %v", err)
	}
	parsedSwap, err := gltf.Load(swapBytes, nil)
	if err != nil {
		t.Fatalf("gltf.Load swap: %v", err)
	}
	if !slices.Equal(parsedSwap.Meshes[0].Primitives[0].TexCoords0, uv1) ||
		!slices.Equal(parsedSwap.Meshes[0].Primitives[0].TexCoords1, uv0) {
		t.Fatalf("Wall_Concrete UVs not swapped")
	}
}

func TestMeshUVCopyCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")
	muvcpyWriteTestGLB(t, inPath)

	usageCases := [][]string{
		{"meshuvcopy"},
		{"meshuvcopy", inPath},
		{"meshuvcopy", inPath, "-mode", "invalid", "-o", outPath},
		{"meshuvcopy", inPath, "-from", "0", "-to", "0", "-o", outPath},
		{"meshuvcopy", inPath, "-from", "-1", "-to", "1", "-o", outPath},
		{"meshuvcopy", inPath, "-from", "0", "-to", "4", "-o", outPath},
	}
	for _, args := range usageCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}

	failCases := [][]string{
		{"meshuvcopy", filepath.Join(dir, "missing.glb"), "-o", outPath},
	}
	for _, args := range failCases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitFailed {
			t.Fatalf("args %v: got exit %d, want ExitFailed (%d); stderr=%s", args, code, ExitFailed, stderr.String())
		}
	}
}
