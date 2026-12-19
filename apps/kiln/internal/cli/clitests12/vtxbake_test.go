package clitests12

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/cliassetgraph"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clicore"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clirestored"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func vbakTestCubeMesh() render3d.Mesh {
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
	}
	var m render3d.Mesh
	for _, f := range faces {
		base := uint32(len(m.Positions))
		for i, v := range f.verts {
			m.Positions = append(m.Positions, v)
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, math3d.Vec2{X: float32(i % 2), Y: float32(i / 2)})
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func TestVtxBakeCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outPack := filepath.Join(dir, "cube-pack.glb")
	outHeight := filepath.Join(dir, "cube-height.glb")

	clitest3.WriteTestGLB(t, inPath, "cube", vbakTestCubeMesh(), nil)

	// 1. Pack mode with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"vtxbake", inPath, "-mode", "pack", "-samples", "16", "-contrast", "1.0", "-o", outPack, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vtxbake pack exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clirestored.VbakResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal vtxbake json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "vtxbake" || res.Mode != "pack" {
		t.Fatalf("unexpected vtxbake json result: %+v", res)
	}
	if res.Vertices != 24 || res.Triangles != 12 || res.Islands != 1 || res.Bytes <= 0 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if res.MinRGBA[2] > 1e-4 || math.Abs(res.MaxRGBA[2]-1.0) > 1e-4 {
		t.Fatalf("unexpected packed height (B) range: min=%v max=%v", res.MinRGBA[2], res.MaxRGBA[2])
	}

	glbData, err := os.ReadFile(outPack)
	if err != nil {
		t.Fatalf("read output glb: %v", err)
	}
	doc, err := gltf.LoadFS(fstest.MapFS{"out.glb": {Data: glbData}}, "out.glb")
	if err != nil {
		t.Fatalf("gltf.LoadFS: %v", err)
	}
	prim := doc.Meshes[0].Primitives[0]
	if len(prim.Colors0) != 24 {
		t.Fatalf("COLOR_0 len = %d, want 24", len(prim.Colors0))
	}

	// 2. Human-readable output with -mode height -invert.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"vtxbake", inPath, "-mode", "height", "-invert", "-o", outHeight}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vtxbake height exit=%d stderr=%s", code, stderr.String())
	}
	if !bytes.Contains(stdout.Bytes(), []byte("height")) {
		t.Fatalf("expected height in stdout, got %q", stdout.String())
	}

	// 3. Usage errors.
	cases := []struct {
		name string
		args []string
	}{
		{"missing args", []string{"vtxbake"}},
		{"missing -o", []string{"vtxbake", inPath}},
		{"bad ext", []string{"vtxbake", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"bad mode", []string{"vtxbake", inPath, "-mode", "bogus", "-o", outPack}},
		{"low samples", []string{"vtxbake", inPath, "-samples", "2", "-o", outPack}},
		{"high samples", []string{"vtxbake", inPath, "-samples", "128", "-o", outPack}},
		{"bad contrast", []string{"vtxbake", inPath, "-contrast", "5.0", "-o", outPack}},
		{"negative radius", []string{"vtxbake", inPath, "-radius", "-1", "-o", outPack}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var o, e bytes.Buffer
			if got := cliassetgraph.Run(tc.args, nil, &o, &e); got != clicore.ExitUsage {
				t.Errorf("Run(%v) = %d, want ExitUsage (%d); stderr=%s", tc.args, got, clicore.ExitUsage, e.String())
			}
		})
	}
}
