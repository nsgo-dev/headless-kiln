package clitests11

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func symmTestWriteBoxGLB(t *testing.T, path string, minP, maxP [3]float32) {
	t.Helper()
	x0, y0, z0 := minP[0], minP[1], minP[2]
	x1, y1, z1 := maxP[0], maxP[1], maxP[2]

	positions := []math3d.Vec3{
		{X: x1, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z1},
		{X: x0, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z1}, {X: x0, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x1, Y: y1, Z: z0}, {X: x0, Y: y1, Z: z0},
		{X: x0, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z0}, {X: x1, Y: y0, Z: z1}, {X: x0, Y: y0, Z: z1},
		{X: x0, Y: y0, Z: z1}, {X: x1, Y: y0, Z: z1}, {X: x1, Y: y1, Z: z1}, {X: x0, Y: y1, Z: z1},
		{X: x1, Y: y0, Z: z0}, {X: x0, Y: y0, Z: z0}, {X: x0, Y: y1, Z: z0}, {X: x1, Y: y1, Z: z0},
	}
	normals := []math3d.Vec3{
		{X: 1}, {X: 1}, {X: 1}, {X: 1},
		{X: -1}, {X: -1}, {X: -1}, {X: -1},
		{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1},
		{Y: -1}, {Y: -1}, {Y: -1}, {Y: -1},
		{Z: 1}, {Z: 1}, {Z: 1}, {Z: 1},
		{Z: -1}, {Z: -1}, {Z: -1}, {Z: -1},
	}
	uvs := make([]math3d.Vec2, 24)
	for f := range 6 {
		base := f * 4
		uvs[base+0] = math3d.Vec2{X: 0, Y: 0}
		uvs[base+1] = math3d.Vec2{X: 1, Y: 0}
		uvs[base+2] = math3d.Vec2{X: 1, Y: 1}
		uvs[base+3] = math3d.Vec2{X: 0, Y: 1}
	}
	indices := make([]uint32, 0, 36)
	for f := range 6 {
		base := uint32(f * 4)
		indices = append(indices, base+0, base+1, base+2, base+0, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	_ = root.AddChild(node)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					UVs:       uvs,
					Indices:   indices,
				},
				Material:   scenemodel.Material{Roughness: 0.5},
				MeshID:     1,
				MaterialID: 1,
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}
	raw, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestSymmetrizeCLIJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	symmTestWriteBoxGLB(t, inPath, [3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"symmetrize", "-dir", "x-to-neg-x", "-o", outPath, "-json", inPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("symmetrize exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc clirestored.SymmResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal JSON: %v\nraw=%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "symmetrize" {
		t.Fatalf("unexpected result header: %+v", doc.JSONResult)
	}
	if math.Abs(doc.BoundsMin[0]-(-2.0)) > 1e-4 || math.Abs(doc.BoundsMax[0]-2.0) > 1e-4 {
		t.Fatalf("expected X bounds [-2, 2], got [%.4f, %.4f]", doc.BoundsMin[0], doc.BoundsMax[0])
	}
	if doc.SeamVerticesWelded == 0 {
		t.Fatalf("expected SeamVerticesWelded > 0")
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected output GLB at %s: %v", outPath, err)
	}
}

func TestSymmetrizeCLIOffsetAndMirrorUV(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	symmTestWriteBoxGLB(t, inPath, [3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})

	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"symmetrize", "-dir", "x-to-neg-x", "-offset", "1.0", "-mirror-uv", "-o", outPath, inPath}, strings.NewReader(""), &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("symmetrize exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), outPath) {
		t.Fatalf("expected output path in stdout, got %q", stdout.String())
	}
}

func TestSymmetrizeCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "in.glb")
	outPath := filepath.Join(dir, "out.glb")
	symmTestWriteBoxGLB(t, inPath, [3]float32{-0.5, 0, 0}, [3]float32{2.0, 1.0, 1.0})

	cases := [][]string{
		{"symmetrize", "-o", outPath},
		{"symmetrize", inPath},
		{"symmetrize", "-dir", "bogus", "-o", outPath, inPath},
		{"symmetrize", "-weld-tol", "-0.1", "-o", outPath, inPath},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		code := cliassetgraph.Run(args, strings.NewReader(""), &stdout, &stderr)
		if code != clicore.ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%s)", args, clicore.ExitUsage, code, stderr.String())
		}
	}
}
