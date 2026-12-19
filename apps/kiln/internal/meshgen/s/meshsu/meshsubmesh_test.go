package meshsu

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo-game/pkg/gltf"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func msbmCLICube(center math3d.Vec3, half float32) render3d.Mesh {
	type face struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	h := half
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
		for i := range 4 {
			m.Positions = append(m.Positions, math3d.Vec3{
				X: f.p[i].X + center.X,
				Y: f.p[i].Y + center.Y,
				Z: f.p[i].Z + center.Z,
			})
			m.Normals = append(m.Normals, f.n)
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	return m
}

func msbmCLIWriteTestGLB(t *testing.T, dir, name string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("prop")
	_ = root.AddChild(node)

	parts := []scenemodel.Part{
		{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       msbmCLICube(math3d.Vec3{X: 0, Y: 0.5, Z: 0}, 0.5),
			Material:   scenemodel.Material{Name: "Body", BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1}, Roughness: 0.5, AlphaMode: render3d.AlphaOpaque},
		},
		{
			MeshID:     2,
			MaterialID: 2,
			Mesh:       msbmCLICube(math3d.Vec3{X: 2, Y: 0.5, Z: 0}, 0.4),
			Material:   scenemodel.Material{Name: "Glass", BaseColor: math3d.Vec4{X: 0.8, Y: 0.9, Z: 1.0, W: 0.35}, Roughness: 0.1, AlphaMode: render3d.AlphaBlend},
		},
		{
			MeshID:     3,
			MaterialID: 3,
			Mesh:       msbmCLICube(math3d.Vec3{X: -2, Y: 0.5, Z: 0}, 0.5),
			Material:   scenemodel.Material{Name: "Helper_Box", BaseColor: math3d.Vec4{X: 0.2, Y: 0.9, Z: 0.2, W: 1}, Roughness: 0.8, AlphaMode: render3d.AlphaOpaque},
		},
	}
	aabb := math3d.AABBEmpty()
	for _, p := range parts {
		for _, pos := range p.Mesh.Positions {
			aabb = aabb.ExpandPoint(pos)
		}
	}
	node.SetLocalBounds(aabb)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"prop": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "prop",
			Parts:  parts,
		}},
		Meshes:    len(parts),
		Materials: len(parts),
	}
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return path
}

func TestMeshSubmeshCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := msbmCLIWriteTestGLB(t, dir, "prop.glb")

	t.Run("inspect-only text output", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshsubmesh", inPath}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		out := stdout.String()
		for _, want := range []string{"Body", "Glass", "Helper_Box", "OPAQUE", "BLEND"} {
			if !strings.Contains(out, want) {
				t.Fatalf("expected %q in stdout:\n%s", want, out)
			}
		}
	})

	t.Run("drop glob and sort draw-order with json", func(t *testing.T) {
		outPath := filepath.Join(dir, "filtered.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshsubmesh", "-drop", "Helper_*", "-sort", "draw-order", "-o", outPath, "-json", inPath}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc msbmResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "meshsubmesh" {
			t.Fatalf("unexpected header: %+v", doc.Result)
		}
		if doc.InputSubmeshes != 3 || doc.OutputSubmeshes != 2 || doc.DroppedSubmeshes != 1 {
			t.Fatalf("unexpected report counts: %+v", doc.MeshSubmeshReport)
		}
		if doc.Sort != "draw-order" || doc.Output != outPath {
			t.Fatalf("unexpected sort/output: %+v", doc.MeshSubmeshReport)
		}
		raw, err := os.ReadFile(outPath)
		if err != nil {
			t.Fatalf("read output: %v", err)
		}
		gdoc, err := gltf.Load(raw, nil)
		if err != nil {
			t.Fatalf("gltf.Load output: %v", err)
		}
		if len(gdoc.Meshes) != 1 || len(gdoc.Meshes[0].Primitives) != 2 {
			t.Fatalf("expected 1 mesh with 2 primitives, got %d meshes", len(gdoc.Meshes))
		}
	})

	t.Run("usage errors", func(t *testing.T) {
		cases := [][]string{
			{"meshsubmesh"},
			{"meshsubmesh", "-keep", "Body", "-drop", "Glass", inPath},
			{"meshsubmesh", "-sort", "invalid", inPath},
			{"meshsubmesh", "-min-tris", "-5", inPath},
		}
		for _, args := range cases {
			var stdout, stderr bytes.Buffer
			code := Run(args, nil, &stdout, &stderr)
			if code != ExitUsage {
				t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
			}
		}
	})

	t.Run("empty output fails with json envelope", func(t *testing.T) {
		outPath := filepath.Join(dir, "none.glb")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshsubmesh", "-keep", "NonExistent", "-o", outPath, "-json", inPath}, nil, &stdout, &stderr)
		if code != ExitFailed {
			t.Fatalf("got exit %d, want ExitFailed (%d)", code, ExitFailed)
		}
		var doc clikit.Result
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal failure json: %v\nraw: %s", err, stdout.String())
		}
		if doc.OK || doc.Command != "meshsubmesh" || doc.Error == "" {
			t.Fatalf("unexpected failure envelope: %+v", doc)
		}
	})
}
