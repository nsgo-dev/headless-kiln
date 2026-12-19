package cmdsn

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

func mstkCLITestBoxGLB(t *testing.T, dir, name string, w, h, d float32, color math3d.Vec4) string {
	t.Helper()
	hx, hy, hz := w*0.5, h*0.5, d*0.5
	type face struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []face{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: hz}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: hx, Y: -hy, Z: hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: hy, Z: -hz}, {X: hx, Y: hy, Z: hz}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: -hx, Y: -hy, Z: hz}, {X: -hx, Y: hy, Z: hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: -hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: hz}, {X: hx, Y: hy, Z: -hz}, {X: -hx, Y: hy, Z: -hz}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: -hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: -hz}, {X: hx, Y: -hy, Z: hz}, {X: -hx, Y: -hy, Z: hz}}},
	}

	positions := make([]math3d.Vec3, 0, 24)
	normals := make([]math3d.Vec3, 0, 24)
	indices := make([]uint32, 0, 36)
	for _, f := range faces {
		base := uint32(len(positions))
		for i := range 4 {
			positions = append(positions, f.verts[i])
			normals = append(normals, f.n)
		}
		indices = append(indices, base, base+1, base+2, base, base+2, base+3)
	}

	root := scene3d.NewNode("root")
	n := scene3d.NewNode("box")
	n.SetParent(root, false)

	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"box": n},
		Drawables: []*scenemodel.Drawable{{
			Node:   n,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Material: scenemodel.Material{
					Name:      name,
					BaseColor: color,
					Roughness: 0.6,
				},
				Mesh: render3d.Mesh{
					Positions: positions,
					Normals:   normals,
					Indices:   indices,
				},
			}},
		}},
		Meshes:    1,
		Materials: 1,
	}

	b, _, err := sceneexportglb.ExportGLB(built, nil)
	if err != nil {
		t.Fatalf("ExportGLB(%s): %v", name, err)
	}
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, b, 0o644); err != nil {
		t.Fatalf("WriteFile(%s): %v", p, err)
	}
	return p
}

func TestSnapCLIStackY(t *testing.T) {
	dir := t.TempDir()
	a := mstkCLITestBoxGLB(t, dir, "base.glb", 2.0, 0.5, 2.0, math3d.Vec4{X: 0.5, Y: 0.5, Z: 0.5, W: 1})
	b := mstkCLITestBoxGLB(t, dir, "top.glb", 1.0, 1.5, 1.0, math3d.Vec4{X: 0.8, Y: 0.3, Z: 0.2, W: 1})
	out := filepath.Join(dir, "stacked.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"snap", a, b, "-layout", "stack-y", "-gap", "0.2", "-o", out}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s", code, stderr.String())
	}
	if _, err := os.Stat(out); err != nil {
		t.Fatalf("output missing: %v", err)
	}
	if !strings.Contains(stdout.String(), "layout=stack-y") {
		t.Fatalf("unexpected stdout: %s", stdout.String())
	}
}

func TestSnapCLIRowXJSON(t *testing.T) {
	dir := t.TempDir()
	a := mstkCLITestBoxGLB(t, dir, "a.glb", 1.0, 1.0, 1.0, math3d.Vec4{X: 1, W: 1})
	b := mstkCLITestBoxGLB(t, dir, "b.glb", 2.0, 1.5, 1.0, math3d.Vec4{Y: 1, W: 1})
	c := mstkCLITestBoxGLB(t, dir, "c.glb", 0.5, 0.5, 1.0, math3d.Vec4{Z: 1, W: 1})
	out := filepath.Join(dir, "row.glb")

	var stdout, stderr bytes.Buffer
	code := Run([]string{"snap", a, b, c, "-layout", "row-x", "-align", "min", "-gap", "0.5", "-o", out, "-json"}, strings.NewReader(""), &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("Run exit=%d stderr=%s", code, stderr.String())
	}

	var doc mstkSnapResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "snap" {
		t.Fatalf("unexpected result header: %+v", doc.Result)
	}
	if doc.Count != 3 || doc.TotalMaterials != 3 || doc.Bytes <= 0 {
		t.Fatalf("unexpected counts: count=%d mats=%d bytes=%d", doc.Count, doc.TotalMaterials, doc.Bytes)
	}
	wantSpanX := 1.0 + 2.0 + 0.5 + 2*0.5
	if math.Abs((doc.BoundsMax[0]-doc.BoundsMin[0])-wantSpanX) > 1e-4 {
		t.Fatalf("X span = %.4f, want %.4f", doc.BoundsMax[0]-doc.BoundsMin[0], wantSpanX)
	}
	if math.Abs(doc.BoundsMin[1]) > 1e-4 {
		t.Fatalf("BoundsMin.Y = %.4f, want 0", doc.BoundsMin[1])
	}
}

func TestSnapCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	a := mstkCLITestBoxGLB(t, dir, "a.glb", 1, 1, 1, math3d.Vec4{X: 1, W: 1})
	out := filepath.Join(dir, "out.glb")

	cases := [][]string{
		{"snap", a, "-o", out},
		{"snap", a, a},
		{"snap", a, a, "-o", filepath.Join(dir, "out.obj")},
		{"snap", a, a, "-layout", "invalid", "-o", out},
		{"snap", a, a, "-align", "invalid", "-o", out},
		{"snap", a, a, "-gap", "-1", "-o", out},
		{"snap", a, a, "-cols", "-2", "-o", out},
		{"snap", a, a, "-radius", "-1", "-o", out},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, strings.NewReader(""), &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: exit=%d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
