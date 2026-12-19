package cmdm

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/headless-kiln/apps/kiln/internal/scene/export/sceneexportglb"
	"github.com/nsgo-dev/nsgo-game/pkg/math3d"
	"github.com/nsgo-dev/nsgo-game/pkg/render3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scene3d"
	"github.com/nsgo-dev/nsgo-game/pkg/scenemodel"
)

func mnfdTestWriteBoxGLB(t *testing.T, path string, openTop, addDefects bool) {
	t.Helper()
	type faceDef struct {
		n     math3d.Vec3
		verts [4]math3d.Vec3
	}
	faces := []faceDef{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 1}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 0}, {X: 0, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 0}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: 1, Y: 0, Z: 1}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 1, Z: 0}, {X: 1, Y: 1, Z: 1}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 0, Y: 0, Z: 1}, {X: 0, Y: 1, Z: 1}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: 0, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 1}, {X: 1, Y: 1, Z: 0}, {X: 0, Y: 1, Z: 0}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: 0, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 0}, {X: 1, Y: 0, Z: 1}, {X: 0, Y: 0, Z: 1}}},
	}
	uvQuad := [4]math3d.Vec2{{X: 0, Y: 0}, {X: 1, Y: 0}, {X: 1, Y: 1}, {X: 0, Y: 1}}

	var m render3d.Mesh
	for fi, f := range faces {
		if openTop && fi == 4 {
			continue
		}
		base := uint32(len(m.Positions))
		for i := range 4 {
			m.Positions = append(m.Positions, f.verts[i])
			m.Normals = append(m.Normals, f.n)
			m.UVs = append(m.UVs, uvQuad[i])
		}
		m.Indices = append(m.Indices, base, base+1, base+2, base, base+2, base+3)
	}
	if addDefects {
		m.Indices = append(m.Indices,
			0, 0, 1, // degenerate
			m.Indices[0], m.Indices[1], m.Indices[2], // duplicate
		)
	}

	root := scene3d.NewNode("root")
	node := scene3d.NewNode("box")
	root.AddChild(node)
	b := &scenemodel.Built{
		Layers:    map[string]*scene3d.Node{"main": root},
		Meshes:    1,
		Materials: 1,
		Objects:   map[string]*scene3d.Node{"box": node},
		Drawables: []*scenemodel.Drawable{{
			Node:   node,
			Object: "box",
			Parts: []scenemodel.Part{{
				MeshID:     1,
				MaterialID: 1,
				Mesh:       m,
				Material: scenemodel.Material{
					Name:      "mat",
					BaseColor: math3d.Vec4{X: 0.8, Y: 0.8, Z: 0.8, W: 1},
					Roughness: 0.5,
					AlphaMode: render3d.AlphaOpaque,
				},
			}},
		}},
	}
	glb, _, err := sceneexportglb.ExportGLB(b, nil)
	if err != nil {
		t.Fatalf("ExportGLB: %v", err)
	}
	if err := os.WriteFile(path, glb, 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
}

func TestManifoldCLIClosedAndStrict(t *testing.T) {
	dir := t.TempDir()
	boxPath := filepath.Join(dir, "box.glb")
	mnfdTestWriteBoxGLB(t, boxPath, false, false)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"manifold", boxPath, "-strict", "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK, got %d (stderr=%q stdout=%q)", code, stderr.String(), stdout.String())
	}

	var doc mnfdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v (raw=%q)", err, stdout.String())
	}
	if !doc.OK || doc.Command != "manifold" {
		t.Fatalf("unexpected envelope: %+v", doc.Result)
	}
	if !doc.Watertight || !doc.Manifold || doc.EulerChar != 2 || doc.Shells != 1 {
		t.Fatalf("unexpected report: %+v", doc.ManifoldReport)
	}
}

func TestManifoldCLIOpenStrictFails(t *testing.T) {
	dir := t.TempDir()
	openPath := filepath.Join(dir, "open.glb")
	mnfdTestWriteBoxGLB(t, openPath, true, false)

	// Without -strict: exits 0 and prints human summary.
	var stdout, stderr bytes.Buffer
	code := Run([]string{"manifold", openPath}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK without -strict, got %d (stderr=%q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "ISSUES") || !strings.Contains(stdout.String(), "boundary=4") {
		t.Fatalf("unexpected text output: %q", stdout.String())
	}

	// With -strict -json: exits 1 with ok=false and full report.
	stdout.Reset()
	stderr.Reset()
	code = Run([]string{"manifold", openPath, "-strict", "-json"}, nil, &stdout, &stderr)
	if code != ExitFailed {
		t.Fatalf("expected ExitFailed with -strict, got %d (stdout=%q)", code, stdout.String())
	}
	var doc mnfdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v (raw=%q)", err, stdout.String())
	}
	if doc.OK || doc.Watertight || doc.BoundaryEdges != 4 {
		t.Fatalf("expected ok=false watertight=false boundary=4, got %+v", doc)
	}
}

func TestManifoldCLIRepair(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "defects.glb")
	outPath := filepath.Join(dir, "fixed.glb")
	mnfdTestWriteBoxGLB(t, inPath, false, true)

	var stdout, stderr bytes.Buffer
	code := Run([]string{"manifold", inPath, "-repair", "-strict", "-o", outPath, "-json"}, nil, &stdout, &stderr)
	if code != ExitOK {
		t.Fatalf("expected ExitOK after repair, got %d (stderr=%q stdout=%q)", code, stderr.String(), stdout.String())
	}

	var doc mnfdResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if !doc.OK || !doc.Watertight || !doc.Manifold || doc.RemovedTriangles != 2 || doc.Output != outPath {
		t.Fatalf("unexpected repair report: %+v", doc)
	}
	if _, err := os.Stat(outPath); err != nil {
		t.Fatalf("expected repaired GLB at %s: %v", outPath, err)
	}
}

func TestManifoldCLIUsageErrors(t *testing.T) {
	cases := [][]string{
		{"manifold"},
		{"manifold", "a.glb", "b.glb"},
		{"manifold", "a.glb", "-repair"},
		{"manifold", "a.glb", "-repair", "-o", "out.obj"},
		{"manifold", "a.glb", "-weld-tol", "-1"},
		{"manifold", "a.glb", "-min-area", "-1"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: expected ExitUsage (%d), got %d (stderr=%q)", args, ExitUsage, code, stderr.String())
		}
	}
}
