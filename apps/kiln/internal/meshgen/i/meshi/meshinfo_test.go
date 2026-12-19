package meshi

import (
	"bytes"
	"encoding/json"
	"math"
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

func minfoWriteTestGLB(t *testing.T, path string, mesh render3d.Mesh, matName string) {
	t.Helper()
	root := scene3d.NewNode("root")
	node := scene3d.NewNode("obj")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"obj": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "obj",
				Parts: []scenemodel.Part{
					{
						Mesh:       mesh,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      matName,
							BaseColor: math3d.Vec4{X: 0.7, Y: 0.7, Z: 0.7, W: 1},
							Roughness: 0.5,
						},
					},
				},
			},
		},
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

func minfoTestCubeMeshCLI() render3d.Mesh {
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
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
	return m
}

func TestMeshInfoCLIOperations(t *testing.T) {
	dir := t.TempDir()
	cubePath := filepath.Join(dir, "cube.glb")
	minfoWriteTestGLB(t, cubePath, minfoTestCubeMeshCLI(), "steel")

	// 1. JSON output with all budget gates passing.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshinfo", cubePath,
		"-max-tris", "12",
		"-max-verts", "24",
		"-require-watertight",
		"-require-uvs",
		"-require-unit-uv",
		"-no-nonmanifold",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshinfo json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc minfoResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshinfo" || !doc.Pass || !doc.Watertight {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.Triangles != 12 || doc.Vertices != 24 || doc.UniquePositions != 8 || doc.ConnectedComponents != 1 {
		t.Fatalf("unexpected counts: tris=%d verts=%d unique=%d comps=%d",
			doc.Triangles, doc.Vertices, doc.UniquePositions, doc.ConnectedComponents)
	}
	if math.Abs(doc.SurfaceArea-6.0) > 1e-4 || math.Abs(doc.AbsVolume-1.0) > 1e-4 {
		t.Fatalf("unexpected metrics: area=%v absVol=%v", doc.SurfaceArea, doc.AbsVolume)
	}
	if doc.FileBytes <= 0 || doc.Materials != 1 {
		t.Fatalf("unexpected file/scene metadata: fileBytes=%d materials=%d", doc.FileBytes, doc.Materials)
	}

	// 2. Plain-text output.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshinfo", cubePath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshinfo plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"meshinfo: PASS", "Geometry:", "Topology:", "watertight=true", "Bounds:", "Metrics:", "Attributes:", "Scene:", "steel"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plain output missing %q:\n%s", want, out)
		}
	}

	// 3. Budget failure in JSON mode: prints JSON report AND exits non-zero.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshinfo", "-max-tris", "6", "-json", cubePath}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("meshinfo fail json exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	var failDoc minfoResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || len(failDoc.Violations) != 1 || failDoc.Error == "" {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}

	// 4. Open plane with out-of-unit UVs failing plain-text gates.
	plane := render3d.Mesh{
		Positions: []math3d.Vec3{
			{X: 0, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 0},
			{X: 1, Y: 0, Z: 1},
			{X: 0, Y: 0, Z: 1},
		},
		Normals: []math3d.Vec3{{Y: 1}, {Y: 1}, {Y: 1}, {Y: 1}},
		UVs:     []math3d.Vec2{{X: 0, Y: 0}, {X: 1.5, Y: 0.5}, {X: 1, Y: 1}, {X: 0, Y: 1}},
		Indices: []uint32{0, 2, 1, 0, 3, 2},
	}
	planePath := filepath.Join(dir, "plane.glb")
	minfoWriteTestGLB(t, planePath, plane, "ground")

	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshinfo",
		"-require-watertight",
		"-require-unit-uv",
		planePath,
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("meshinfo plane fail exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	failOut := stdout.String()
	for _, want := range []string{"meshinfo: FAIL", "Violations:", "watertight", "[0, 1]"} {
		if !strings.Contains(failOut, want) {
			t.Fatalf("plain fail output missing %q:\n%s", want, failOut)
		}
	}
}

func TestMeshInfoCLIErrors(t *testing.T) {
	cases := []struct {
		name     string
		args     []string
		wantCode int
	}{
		{"no args", []string{"meshinfo"}, ExitUsage},
		{"too many args", []string{"meshinfo", "a.glb", "b.glb"}, ExitUsage},
		{"negative max-tris", []string{"meshinfo", "-max-tris", "-1", "a.glb"}, ExitUsage},
		{"negative max-verts", []string{"meshinfo", "-max-verts", "-5", "a.glb"}, ExitUsage},
		{"missing file", []string{"meshinfo", "/nonexistent/meshinfo.glb"}, ExitFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := Run(tc.args, nil, &stdout, &stderr); code != tc.wantCode {
				t.Fatalf("Run(%v) = %d, want %d; stderr=%s", tc.args, code, tc.wantCode, stderr.String())
			}
		})
	}
}
