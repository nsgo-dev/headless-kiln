package cmdi

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshdecimate"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/author/authormeshislands"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func mislWriteTestGLB(t *testing.T, path string) {
	t.Helper()
	makeHardCube := func(cx, cy, cz, h float32) render3d.Mesh {
		type face struct {
			n math3d.Vec3
			p [4]math3d.Vec3
		}
		faces := []face{
			{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: h}, {X: h, Y: -h, Z: h}, {X: h, Y: h, Z: h}, {X: -h, Y: h, Z: h}}},
			{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: -h}, {X: -h, Y: h, Z: -h}, {X: h, Y: h, Z: -h}}},
			{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: h, Y: -h, Z: h}, {X: h, Y: -h, Z: -h}, {X: h, Y: h, Z: -h}, {X: h, Y: h, Z: h}}},
			{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: -h, Y: -h, Z: h}, {X: -h, Y: h, Z: h}, {X: -h, Y: h, Z: -h}}},
			{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -h, Y: h, Z: h}, {X: h, Y: h, Z: h}, {X: h, Y: h, Z: -h}, {X: -h, Y: h, Z: -h}}},
			{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -h, Y: -h, Z: -h}, {X: h, Y: -h, Z: -h}, {X: h, Y: -h, Z: h}, {X: -h, Y: -h, Z: h}}},
		}
		var m render3d.Mesh
		for _, f := range faces {
			base := uint32(len(m.Positions))
			for _, pt := range f.p {
				m.Positions = append(m.Positions, math3d.Vec3{X: pt.X + cx, Y: pt.Y + cy, Z: pt.Z + cz})
				m.Normals = append(m.Normals, f.n)
				m.UVs = append(m.UVs, math3d.Vec2{X: 0.5, Y: 0.5})
			}
			m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
		}
		return m
	}

	stray := render3d.Mesh{
		Positions: []math3d.Vec3{{X: 10, Y: 1, Z: 0}, {X: 10.05, Y: 1, Z: 0}, {X: 10, Y: 1.05, Z: 0}},
		Normals:   []math3d.Vec3{{Z: 1}, {Z: 1}, {Z: 1}},
		UVs:       []math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 0, Y: 1}},
		Indices:   []uint32{0, 1, 2},
	}

	mat := scenemodel.Material{Name: "stone", BaseColor: math3d.Vec4{X: 0.6, Y: 0.6, Z: 0.6, W: 1}}
	root := scene3d.NewNode("root")
	n := scene3d.NewNode("prop")
	n.SetParent(root, false)
	b := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "prop",
			Parts: []scenemodel.Part{
				{MeshID: 1, MaterialID: 1, Material: mat, Mesh: makeHardCube(-4, 3, 0, 1)},
				{MeshID: 2, MaterialID: 1, Material: mat, Mesh: makeHardCube(4, 5, 0, 0.4)},
				{MeshID: 3, MaterialID: 1, Material: mat, Mesh: stray},
			},
		}},
		Meshes:    3,
		Materials: 1,
	}
	glbBytes, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glbBytes, 0o644); err != nil {
		t.Fatalf("write test GLB: %v", err)
	}
}

func TestIslandsCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "prop.glb")
	mislWriteTestGLB(t, inPath)

	// 1. Inspect-only with -json.
	{
		var stdout, stderr bytes.Buffer
		code := Run([]string{"islands", inPath, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("inspect failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var res struct {
			OK      bool   `json:"ok"`
			Command string `json:"command"`
			authormeshislands.IslandsReport
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal inspect JSON: %v\nraw: %s", err, stdout.String())
		}
		if !res.OK || res.Command != "islands" {
			t.Fatalf("unexpected envelope: ok=%v command=%q", res.OK, res.Command)
		}
		if res.TotalIslands != 3 || res.KeptIslands != 3 || res.TrianglesBefore != 25 {
			t.Fatalf("inspect = (%d total, %d kept, %d tris), want (3, 3, 25)",
				res.TotalIslands, res.KeptIslands, res.TrianglesBefore)
		}
	}

	// 2. Filter with -min-tris 4 into -o.
	{
		outFile := filepath.Join(dir, "cleaned.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"islands", inPath, "-min-tris", "4", "-o", outFile, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("filter -o failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		var res struct {
			OK bool `json:"ok"`
			authormeshislands.IslandsReport
		}
		if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
			t.Fatalf("unmarshal filter JSON: %v", err)
		}
		if !res.OK || res.KeptIslands != 2 || res.DroppedIslands != 1 || res.TrianglesAfter != 24 {
			t.Fatalf("filter = (%d kept, %d dropped, %d tris), want (2, 1, 24)",
				res.KeptIslands, res.DroppedIslands, res.TrianglesAfter)
		}
		raw, err := os.ReadFile(outFile)
		if err != nil {
			t.Fatalf("read cleaned.glb: %v", err)
		}
		if _, err := gltf.Load(raw, nil); err != nil {
			t.Fatalf("gltf.Load(cleaned.glb): %v", err)
		}
	}

	// 3. Export per-island GLBs with -out-dir and -center-each.
	{
		outDir := filepath.Join(dir, "loose")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"islands", inPath, "-min-tris", "4", "-center-each", "-out-dir", outDir, "-json"}, strings.NewReader(""), &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("out-dir failed (code=%d): stderr=%s stdout=%s", code, stderr.String(), stdout.String())
		}
		if _, err := os.Stat(filepath.Join(outDir, "islands.json")); err != nil {
			t.Fatalf("islands.json missing: %v", err)
		}
		for _, name := range []string{"island_00.glb", "island_01.glb"} {
			raw, err := os.ReadFile(filepath.Join(outDir, name))
			if err != nil {
				t.Fatalf("read %s: %v", name, err)
			}
			doc, err := gltf.Load(raw, nil)
			if err != nil {
				t.Fatalf("gltf.Load(%s): %v", name, err)
			}
			minY := math.Inf(1)
			for _, m := range doc.Meshes {
				for _, prim := range m.Primitives {
					for _, p := range prim.Positions {
						if float64(p.Y) < minY {
							minY = float64(p.Y)
						}
					}
				}
			}
			if math.Abs(minY) > 1e-4 {
				t.Fatalf("%s minY = %v, want 0", name, minY)
			}
		}
	}

	// 4. Usage error checks.
	{
		var stdout, stderr bytes.Buffer
		if code := Run([]string{"islands"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("no args code = %d, want ExitUsage", code)
		}
		if code := Run([]string{"islands", inPath, "-min-tris", "0"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("min-tris 0 code = %d, want ExitUsage", code)
		}
		if code := Run([]string{"islands", inPath, "-weld-tol", "0"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("weld-tol 0 code = %d, want ExitUsage", code)
		}
		if code := Run([]string{"islands", inPath, "-min-size", "-1"}, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("min-size -1 code = %d, want ExitUsage", code)
		}
	}
}
