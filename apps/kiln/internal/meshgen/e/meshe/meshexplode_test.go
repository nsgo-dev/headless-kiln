package meshe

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

func mexpModCLICube(center math3d.Vec3, half float32) render3d.Mesh {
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

func mexpModCLIWriteGLB(t *testing.T, dir, name string) string {
	t.Helper()
	root := scene3d.NewNode("main")
	node := scene3d.NewNode("assembly")
	_ = root.AddChild(node)

	parts := []scenemodel.Part{
		{
			MeshID:     1,
			MaterialID: 1,
			Mesh:       mexpModCLICube(math3d.Vec3{X: -1, Y: 0, Z: 0}, 0.25),
			Material:   scenemodel.Material{Name: "Left", BaseColor: math3d.Vec4{X: 0.7, Y: 0.3, Z: 0.2, W: 1}, Roughness: 0.5},
		},
		{
			MeshID:     2,
			MaterialID: 2,
			Mesh:       mexpModCLICube(math3d.Vec3{X: 1, Y: 0, Z: 0}, 0.25),
			Material:   scenemodel.Material{Name: "Right", BaseColor: math3d.Vec4{X: 0.2, Y: 0.5, Z: 0.8, W: 1}, Roughness: 0.4},
		},
	}
	built := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Objects:   map[string]*scene3d.Node{"assembly": node},
		Drawables: []*scenemodel.Drawable{{Node: node, Object: "assembly", Parts: parts}},
		Meshes:    2,
		Materials: 2,
	}
	raw, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, raw, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	return p
}

func TestMeshExplodeCLIJSON(t *testing.T) {
	dir := t.TempDir()
	inPath := mexpModCLIWriteGLB(t, dir, "prop.glb")
	outPath := filepath.Join(dir, "exploded.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshexplode",
		"-o", outPath,
		"-group", "loose",
		"-mode", "radial",
		"-distance", "1.0",
		"-json",
		inPath,
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mexpModResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshexplode" {
		t.Fatalf("unexpected header: ok=%v cmd=%q", doc.OK, doc.Command)
	}
	if doc.PartCount != 2 || doc.MovedParts != 2 || doc.Triangles != 24 {
		t.Fatalf("unexpected counts: %+v", doc.MeshExplodeReport)
	}
	if math.Abs((doc.BoundsAfterSize[0]-doc.BoundsBeforeSize[0])-2.0) > 1e-4 {
		t.Fatalf("expected +2.0 X-size growth, got %.6f", doc.BoundsAfterSize[0]-doc.BoundsBeforeSize[0])
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("output GLB missing: %v", err)
	}
}

func TestMeshExplodeCLIPlainAndFace(t *testing.T) {
	dir := t.TempDir()
	inPath := mexpModCLIWriteGLB(t, dir, "prop.glb")
	outPath := filepath.Join(dir, "faces.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{
		"meshexplode",
		"-o", outPath,
		"-group", "face",
		"-distance", "0.2",
		inPath,
	}, nil, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("exit %d, stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "24/24 parts moved") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}
}

func TestMeshExplodeCLIErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := mexpModCLIWriteGLB(t, dir, "prop.glb")
	outPath := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"meshexplode"},
		{"meshexplode", inPath}, // missing -o
		{"meshexplode", "-o", outPath, "-group", "invalid", inPath},
		{"meshexplode", "-o", outPath, "-mode", "invalid", inPath},
		{"meshexplode", "-o", outPath, "-axis", "w", inPath},
		{"meshexplode", "-o", outPath, "-distance", "-1", inPath},
		{"meshexplode", "-o", outPath, filepath.Join(dir, "missing.glb")},
	}
	for i, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code == 0 {
			t.Fatalf("case %d (%v): expected non-zero exit code", i, args)
		}
	}
}
