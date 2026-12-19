package meshcol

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

func mcbkWriteTestCubeGLB(t *testing.T, path string) {
	t.Helper()
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	m := render3d.Mesh{}
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.p[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("cube")
	_ = root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"cube": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "cube",
			Parts: []scenemodel.Part{{
				Mesh:       m,
				MeshID:     0,
				MaterialID: 0,
				Material: scenemodel.Material{
					Name:      "mat0",
					BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
					Roughness: 0.6,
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

func TestMeshColorBakeCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-baked.glb")
	mcbkWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshcolorbake", inPath,
		"-mode", "height",
		"-contrast", "1.2",
		"-color-a", "#1E293B",
		"-color-b", "#FFFFFF",
		"-mix", "1.0",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcolorbake exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mcbkResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshcolorbake" || doc.Output != outPath {
		t.Fatalf("unexpected json envelope: %+v", doc)
	}
	if doc.Mode != "height" || doc.PrimitivesProcessed != 1 || doc.VerticesBaked != 24 {
		t.Fatalf("unexpected report fields: %+v", doc.MeshColorBakeReport)
	}
	if math.Abs(doc.MinValue-0) > 1e-5 || math.Abs(doc.MaxValue-1) > 1e-5 {
		t.Fatalf("unexpected scalar range: min=%.4f max=%.4f", doc.MinValue, doc.MaxValue)
	}

	raw, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	gdoc, err := gltf.Load(raw, nil)
	if err != nil {
		t.Fatalf("gltf.Load output: %v", err)
	}
	if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 1 {
		t.Fatalf("unexpected gltf mesh count: %d", len(gdoc.Meshes))
	}
	if len(gdoc.Meshes[0].Primitives[0].Colors0) != 24 {
		t.Fatalf("got %d COLOR_0 entries, want 24", len(gdoc.Meshes[0].Primitives[0].Colors0))
	}

	// Non-JSON text output smoke test with AO mode.
	outAO := filepath.Join(dir, "cube-ao.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshcolorbake", inPath,
		"-mode", "ao",
		"-samples", "16",
		"-o", outAO,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshcolorbake text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=ao") {
		t.Fatalf("expected text summary with mode=ao, got %q", stdout.String())
	}
}

func TestMeshColorBakeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mcbkWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"missing input", []string{"meshcolorbake", "-o", outPath}, ExitUsage},
		{"missing output", []string{"meshcolorbake", inPath}, ExitUsage},
		{"bad mode", []string{"meshcolorbake", inPath, "-mode", "invalid", "-o", outPath}, ExitUsage},
		{"samples too low", []string{"meshcolorbake", inPath, "-samples", "2", "-o", outPath}, ExitUsage},
		{"negative radius", []string{"meshcolorbake", inPath, "-radius", "-1", "-o", outPath}, ExitUsage},
		{"bad contrast", []string{"meshcolorbake", inPath, "-contrast", "12", "-o", outPath}, ExitUsage},
		{"bad mix", []string{"meshcolorbake", inPath, "-mix", "1.5", "-o", outPath}, ExitUsage},
		{"bad color hex", []string{"meshcolorbake", inPath, "-color-a", "#1234", "-o", outPath}, ExitFailed},
		{"missing file", []string{"meshcolorbake", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.want {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, code, tc.want, stderr.String())
			}
		})
	}
}
