package meshde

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
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mdclWriteTestPlaneGLB(t *testing.T, path string) {
	t.Helper()
	positions := []math3d.Vec3{
		{X: -2, Y: 0, Z: 2},
		{X: 2, Y: 0, Z: 2},
		{X: 2, Y: 0, Z: -2},
		{X: -2, Y: 0, Z: -2},
	}
	normals := []math3d.Vec3{
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
		{X: 0, Y: 1, Z: 0},
	}
	uvs := []math3d.Vec2{
		{X: 0, Y: 0},
		{X: 1, Y: 0},
		{X: 1, Y: 1},
		{X: 0, Y: 1},
	}
	indices := []uint32{0, 1, 2, 0, 2, 3}

	root := scene3d.NewNode("main")
	node := scene3d.NewNode("ground")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"ground": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "ground",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "ground",
					BaseColor: math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1},
					Roughness: 0.8,
				},
			}},
		}},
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

func TestMeshDecalCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ground.glb")
	outPath := filepath.Join(dir, "decal.glb")
	mdclWriteTestPlaneGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshdecal",
		"-origin", "0,0,0",
		"-dir", "0,-1,0",
		"-width", "1",
		"-height", "1",
		"-depth", "1",
		"-roll", "45",
		"-offset", "0.01",
		"-max-angle", "75",
		"-material", "scorch",
		"-color", "#ff8800",
		"-include-surface",
		"-json",
		"-o", outPath,
		inPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecal exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mdclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshdecal" || doc.Output != outPath ||
		doc.SurfaceTriangles != 2 || doc.DecalTriangles < 2 || doc.DecalVertices < 4 ||
		doc.ClippedTriangles != 2 || doc.RejectedAngle != 0 ||
		!doc.IncludeSurface || math.Abs(doc.Offset-0.01) > 1e-6 {
		t.Fatalf("unexpected doc: %+v", doc)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output GLB at %s: %v", outPath, err)
	}

	// Human-readable output without -json.
	outHuman := filepath.Join(dir, "decal-human.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshdecal",
		"-o", outHuman,
		inPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshdecal human exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outHuman) || !strings.Contains(stdout.String(), "decal tris") {
		t.Fatalf("unexpected human stdout: %q", stdout.String())
	}
}

func TestMeshDecalCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "ground.glb")
	outPath := filepath.Join(dir, "out.glb")
	mdclWriteTestPlaneGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", []string{"meshdecal", "-o", outPath}, ExitUsage},
		{"missing -o", []string{"meshdecal", inPath}, ExitUsage},
		{"zero dir", []string{"meshdecal", "-dir", "0,0,0", "-o", outPath, inPath}, ExitUsage},
		{"bad width", []string{"meshdecal", "-width", "0", "-o", outPath, inPath}, ExitUsage},
		{"negative offset", []string{"meshdecal", "-offset", "-0.1", "-o", outPath, inPath}, ExitUsage},
		{"bad max-angle", []string{"meshdecal", "-max-angle", "0", "-o", outPath, inPath}, ExitUsage},
		{"bad color", []string{"meshdecal", "-color", "nope", "-o", outPath, inPath}, ExitUsage},
		{"missing input file", []string{"meshdecal", "-o", outPath, filepath.Join(dir, "missing.glb")}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.want {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
