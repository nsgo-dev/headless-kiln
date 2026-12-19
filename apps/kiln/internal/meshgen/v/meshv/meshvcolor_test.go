package meshv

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

func mvclWriteTestCubeGLB(t *testing.T, path string) {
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

func TestMeshVColorCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "cube-grad.glb")
	mvclWriteTestCubeGLB(t, inPath)

	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshvcolor", inPath,
		"-mode", "gradient",
		"-axis", "y",
		"-color-a", "#ff0000",
		"-color-b", "#0000ff",
		"-power", "1.0",
		"-blend", "replace",
		"-channels", "rgba",
		"-json",
		"-o", outPath,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshvcolor exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mvclResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshvcolor" || doc.Output != outPath {
		t.Fatalf("unexpected json envelope: %+v", doc)
	}
	if doc.Mode != "gradient" || doc.Blend != "replace" || doc.Axis != "y" || doc.Channels != "rgba" {
		t.Fatalf("unexpected report fields: %+v", doc.MeshVColorReport)
	}
	if doc.Vertices != 24 || doc.Triangles != 12 {
		t.Fatalf("unexpected counts: verts=%d tris=%d", doc.Vertices, doc.Triangles)
	}
	if math.Abs(doc.MeanRGBA[0]-0.5) > 1e-4 || math.Abs(doc.MeanRGBA[2]-0.5) > 1e-4 {
		t.Fatalf("unexpected MeanRGBA: %+v", doc.MeanRGBA)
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

	// Non-JSON text output smoke test with channel-masked solid mode.
	outText := filepath.Join(dir, "cube-solid.glb")
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshvcolor", outPath,
		"-mode", "solid",
		"-color-a", "#00ff00",
		"-channels", "g",
		"-o", outText,
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshvcolor text exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "mode=solid") || !strings.Contains(stdout.String(), "channels=g") {
		t.Fatalf("expected text summary with mode=solid and channels=g, got %q", stdout.String())
	}
}

func TestMeshVColorCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPath := filepath.Join(dir, "out.glb")
	mvclWriteTestCubeGLB(t, inPath)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{"no args", []string{"meshvcolor"}, ExitUsage},
		{"missing -o", []string{"meshvcolor", inPath}, ExitUsage},
		{"bad mode", []string{"meshvcolor", inPath, "-mode", "invalid", "-o", outPath}, ExitUsage},
		{"bad blend", []string{"meshvcolor", inPath, "-blend", "screen", "-o", outPath}, ExitUsage},
		{"bad axis", []string{"meshvcolor", inPath, "-axis", "w", "-o", outPath}, ExitUsage},
		{"bad power", []string{"meshvcolor", inPath, "-power", "0", "-o", outPath}, ExitUsage},
		{"bad mix", []string{"meshvcolor", inPath, "-mix", "1.5", "-o", outPath}, ExitUsage},
		{"bad channels", []string{"meshvcolor", inPath, "-channels", "xyz", "-o", outPath}, ExitUsage},
		{"empty channels", []string{"meshvcolor", inPath, "-channels", "", "-o", outPath}, ExitUsage},
		{"missing file", []string{"meshvcolor", filepath.Join(dir, "nope.glb"), "-o", outPath}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			got := Run(tc.args, nil, &stdout, &stderr)
			if got != tc.want {
				t.Fatalf("Run(%v) = %d, want %d (stderr=%s)", tc.args, got, tc.want, stderr.String())
			}
		})
	}
}
