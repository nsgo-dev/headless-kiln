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
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/climesh"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitest3"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/cli/clitexpack"
	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
)

func vcolTestUnitCubeMesh() render3d.Mesh {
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

func TestVColCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "cube.glb")
	outHeight := filepath.Join(dir, "cube-height.glb")
	outPass1 := filepath.Join(dir, "cube-pass1.glb")
	outPass2 := filepath.Join(dir, "cube-pass2.glb")

	clitest3.WriteTestGLB(t, inPath, "cube", vcolTestUnitCubeMesh(), nil)

	// 1. Default height bake with -json.
	var stdout, stderr bytes.Buffer
	code := cliassetgraph.Run([]string{"vcol", inPath, "-mode", "height", "-o", outHeight, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcol height exit=%d stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}
	var res clitexpack.VcolResult
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("unmarshal vcol json: %v\n%s", err, stdout.String())
	}
	if !res.OK || res.Command != "vcol" || res.Mode != "height" || res.Channel != "rgba" {
		t.Fatalf("unexpected vcol json result: %+v", res)
	}
	if res.VerticesColored != 24 || res.Islands != 1 {
		t.Fatalf("unexpected counts: vertices=%d islands=%d", res.VerticesColored, res.Islands)
	}
	if res.MinRGBA[0] > 1e-4 || math.Abs(res.MaxRGBA[0]-1.0) > 1e-4 {
		t.Fatalf("unexpected height R range: min=%v max=%v", res.MinRGBA[0], res.MaxRGBA[0])
	}

	glbData, err := os.ReadFile(outHeight)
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

	// 2. Multi-pass -channel packing via CLI: height -> R, then slope -> G.
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"vcol", inPath, "-mode", "height", "-channel", "r", "-o", outPass1, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcol pass1 exit=%d stderr=%s", code, stderr.String())
	}
	stdout.Reset()
	stderr.Reset()
	code = cliassetgraph.Run([]string{"vcol", outPass1, "-mode", "slope", "-channel", "g", "-o", outPass2, "-json"}, nil, &stdout, &stderr)
	if code != clicore.ExitOK {
		t.Fatalf("vcol pass2 exit=%d stderr=%s", code, stderr.String())
	}
	var pass2Res clitexpack.VcolResult
	if err := json.Unmarshal(stdout.Bytes(), &pass2Res); err != nil {
		t.Fatalf("unmarshal pass2 json: %v", err)
	}
	if !pass2Res.OK || pass2Res.Mode != "slope" || pass2Res.Channel != "g" {
		t.Fatalf("unexpected pass2 result: %+v", pass2Res)
	}

	reloaded, ds, err := climesh.LoadMeshInput(outPass2)
	if err != nil || (len(ds) > 0 && reloaded == nil) {
		t.Fatalf("reload pass2: %v", err)
	}
	part := reloaded.Built.Drawables[0].Parts[0]
	for i, pos := range part.Mesh.Positions {
		c := part.VertexColors[i]
		nm := part.Mesh.Normals[i]
		if math.Abs(float64(c.X)-float64(pos.Y)) > 1e-3 {
			t.Errorf("pass2 vert %d: R=%v, want preserved height %v", i, c.X, pos.Y)
		}
		if nm.Y > 0.99 && math.Abs(float64(c.Y)-1.0) > 1e-3 {
			t.Errorf("pass2 top vert %d: G=%v, want 1", i, c.Y)
		}
		if nm.Y < -0.99 && math.Abs(float64(c.Y)) > 1e-3 {
			t.Errorf("pass2 bottom vert %d: G=%v, want 0", i, c.Y)
		}
	}

	// 3. Usage error handling.
	cases := []struct {
		name string
		args []string
	}{
		{"missing args", []string{"vcol"}},
		{"missing -o", []string{"vcol", inPath}},
		{"bad ext", []string{"vcol", inPath, "-o", filepath.Join(dir, "out.obj")}},
		{"bad mode", []string{"vcol", inPath, "-mode", "bogus", "-o", outHeight}},
		{"bad channel", []string{"vcol", inPath, "-channel", "xyz", "-o", outHeight}},
		{"bad hex", []string{"vcol", inPath, "-bottom-color", "zzz", "-o", outHeight}},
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
