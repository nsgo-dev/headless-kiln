package meshsp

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

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/core/scenedistillery"
	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/marina/scenemarina"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/mesh/scenemesh"
	_ "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/scenevertex"
)

func msplModCLICube(center math3d.Vec3, half float32) render3d.Mesh {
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

func msplModCLIWriteKitGLB(t *testing.T, dir, name string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("kit")
	_ = root.AddChild(node)

	parts := []scenemodel.Part{
		{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       msplModCLICube(math3d.Vec3{X: 3, Y: 2, Z: -1}, 0.5),
			Material:   scenemodel.Material{Name: "OakWood", BaseColor: math3d.Vec4{X: 0.55, Y: 0.35, Z: 0.15, W: 1}, Roughness: 0.8},
		},
		{
			MeshID:     2,
			MaterialID: 2,
			Mesh:       msplModCLICube(math3d.Vec3{X: -4, Y: 3, Z: 2}, 0.5),
			Material:   scenemodel.Material{Name: "IronTrim", BaseColor: math3d.Vec4{X: 0.5, Y: 0.52, Z: 0.55, W: 1}, Metallic: 0.9, Roughness: 0.3},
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
		Objects: map[string]*scene3d.Node{"kit": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "kit",
			Parts:  parts,
		}},
		Meshes:    2,
		Materials: 2,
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

func TestMeshSplitCLI(t *testing.T) {
	dir := t.TempDir()
	inPath := msplModCLIWriteKitGLB(t, dir, "kit.glb")

	t.Run("loose recenter json", func(t *testing.T) {
		outDir := filepath.Join(dir, "loose_out")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshsplit", "-out-dir", outDir, "-mode", "loose", "-recenter", "-json", inPath}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s stdout=%s)", code, stderr.String(), stdout.String())
		}
		var doc msplModResult
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			t.Fatalf("unmarshal json: %v\nraw: %s", err, stdout.String())
		}
		if !doc.OK || doc.Command != "meshsplit" {
			t.Fatalf("unexpected header: %+v", doc.Result)
		}
		if doc.Mode != "loose" || doc.InputTriangles != 24 || doc.PartCount != 2 || doc.SkippedParts != 0 {
			t.Fatalf("unexpected report: %+v", doc.MeshSplitModReport)
		}
		for i, p := range doc.Parts {
			if p.Triangles != 12 {
				t.Errorf("part[%d].Triangles = %d, want 12", i, p.Triangles)
			}
			cx := (p.BoundsMin[0] + p.BoundsMax[0]) * 0.5
			cz := (p.BoundsMin[2] + p.BoundsMax[2]) * 0.5
			if math.Abs(cx) > 1e-5 || math.Abs(cz) > 1e-5 || math.Abs(p.BoundsMin[1]) > 1e-5 {
				t.Errorf("part[%d] not recentered: min=%v max=%v", i, p.BoundsMin, p.BoundsMax)
			}
			raw, err := os.ReadFile(filepath.Join(outDir, p.Filename))
			if err != nil {
				t.Fatalf("read %s: %v", p.Filename, err)
			}
			if _, err := gltf.Load(raw, nil); err != nil {
				t.Fatalf("gltf.Load(%s): %v", p.Filename, err)
			}
		}
	})

	t.Run("material mode text output", func(t *testing.T) {
		outDir := filepath.Join(dir, "mat_out")
		var stdout, stderr bytes.Buffer
		code := Run([]string{"meshsplit", "-out-dir", outDir, "-mode", "material", "-prefix", "prop", inPath}, nil, &stdout, &stderr)
		if code != ExitOK {
			t.Fatalf("exit %d (stderr=%s)", code, stderr.String())
		}
		out := stdout.String()
		if !strings.Contains(out, "prop_IronTrim.glb") || !strings.Contains(out, "prop_OakWood.glb") {
			t.Errorf("unexpected text output: %q", out)
		}
		for _, fn := range []string{"prop_IronTrim.glb", "prop_OakWood.glb"} {
			if info, err := os.Stat(filepath.Join(outDir, fn)); err != nil || info.Size() == 0 {
				t.Errorf("expected non-empty %s: %v", fn, err)
			}
		}
	})
}

func TestMeshSplitCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := msplModCLIWriteKitGLB(t, dir, "err_in.glb")
	outDir := filepath.Join(dir, "err_out")

	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"missing input", []string{"meshsplit", "-out-dir", outDir}, ExitUsage},
		{"too many args", []string{"meshsplit", "-out-dir", outDir, inPath, inPath}, ExitUsage},
		{"missing out-dir", []string{"meshsplit", inPath}, ExitUsage},
		{"bad mode", []string{"meshsplit", "-out-dir", outDir, "-mode", "bogus", inPath}, ExitUsage},
		{"min-tris zero", []string{"meshsplit", "-out-dir", outDir, "-min-tris", "0", inPath}, ExitUsage},
		{"missing input file", []string{"meshsplit", "-out-dir", outDir, filepath.Join(dir, "nope.glb")}, ExitFailed},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := Run(tc.args, nil, &stdout, &stderr)
			if code != tc.wantCode {
				t.Errorf("exit %d, want %d (stderr=%s)", code, tc.wantCode, stderr.String())
			}
		})
	}

	// Verify -json emits a valid failure document on error.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"meshsplit", "-out-dir", outDir, "-json", filepath.Join(dir, "missing.glb")}, nil, &stdout, &stderr)
	if code == ExitOK {
		t.Fatalf("expected failure for missing input")
	}
	var res clikit.Result
	if err := json.Unmarshal(stdout.Bytes(), &res); err != nil {
		t.Fatalf("expected valid JSON error doc, got %v: %s", err, stdout.String())
	}
	if res.OK {
		t.Errorf("expected ok=false in JSON failure document")
	}
}
