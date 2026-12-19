package cli

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nsgo-dev/game/pkg/math3d"
	"github.com/nsgo-dev/game/pkg/render3d"
	"github.com/nsgo-dev/game/pkg/scene3d"
	"github.com/nsgo-dev/game/pkg/scenemodel"
	"github.com/nsgo-dev/kiln-app/apps/kiln/internal/scene/export/sceneexportglb"
)

func mbndWriteTestBoxGLB(t *testing.T, path string, minP, maxP math3d.Vec3) {
	t.Helper()
	type faceSpec struct {
		n math3d.Vec3
		p [4]math3d.Vec3
	}
	faces := []faceSpec{
		{math3d.Vec3{Z: 1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{Z: -1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{X: 1}, [4]math3d.Vec3{{X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}}},
		{math3d.Vec3{X: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: 1}, [4]math3d.Vec3{{X: minP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: maxP.Z}, {X: maxP.X, Y: maxP.Y, Z: minP.Z}, {X: minP.X, Y: maxP.Y, Z: minP.Z}}},
		{math3d.Vec3{Y: -1}, [4]math3d.Vec3{{X: minP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: minP.Z}, {X: maxP.X, Y: minP.Y, Z: maxP.Z}, {X: minP.X, Y: minP.Y, Z: maxP.Z}}},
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
	node := scene3d.NewNode("crate")
	root.AddChild(node)
	built := &scenemodel.Built{
		Layers:  map[string]*scene3d.Node{"main": root},
		Objects: map[string]*scene3d.Node{"crate": node},
		Drawables: []*scenemodel.Drawable{
			{
				Node:   node,
				Object: "crate",
				Parts: []scenemodel.Part{
					{
						Mesh:       m,
						MeshID:     0,
						MaterialID: 0,
						Material: scenemodel.Material{
							Name:      "wood",
							BaseColor: math3d.Vec4{X: 0.6, Y: 0.5, Z: 0.4, W: 1},
							Roughness: 0.6,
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

func TestMeshBoundsCLIOperations(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	mbndWriteTestBoxGLB(t, inPath, math3d.Vec3{X: -1, Y: 0, Z: -1}, math3d.Vec3{X: 1, Y: 4, Z: 1})

	// 1. JSON output with -per-primitive and passing gates.
	var stdout, stderr bytes.Buffer
	if code := Run([]string{
		"meshbounds", inPath,
		"-per-primitive",
		"-max-extent", "5",
		"-max-radius", "3",
		"-require-grounded",
		"-json",
	}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbounds json exit=%d, stderr=%s stdout=%s", code, stderr.String(), stdout.String())
	}

	var doc mbndResult
	if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
		t.Fatalf("unmarshal json: %v\n%s", err, stdout.String())
	}
	if !doc.OK || doc.Command != "meshbounds" || !doc.Pass || !doc.Grounded {
		t.Fatalf("unexpected doc status: %+v", doc)
	}
	if doc.VertexCount != 24 || doc.TriangleCount != 12 || doc.PrimitiveCount != 1 || len(doc.Primitives) != 1 {
		t.Fatalf("unexpected counts: verts=%d tris=%d prims=%d len(Primitives)=%d",
			doc.VertexCount, doc.TriangleCount, doc.PrimitiveCount, len(doc.Primitives))
	}
	if math.Abs(doc.SignedVolume-16) > 1e-4 || math.Abs(doc.SurfaceArea-40) > 1e-4 {
		t.Fatalf("unexpected mass props: vol=%v area=%v", doc.SignedVolume, doc.SurfaceArea)
	}

	// 2. Human-readable table output with -per-primitive.
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{"meshbounds", "-per-primitive", inPath}, nil, &stdout, &stderr); code != ExitOK {
		t.Fatalf("meshbounds plain exit=%d, stderr=%s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"PASS", "AABB min:", "Sphere:", "OBB:", "Nav/Capsule:", "Mass props:", "PRIM"} {
		if !strings.Contains(out, want) {
			t.Fatalf("plain output missing %q:\n%s", want, out)
		}
	}

	// 3. Budget gate failure returns ExitFailed and writes JSON error envelope when -json is set.
	floatingPath := filepath.Join(dir, "floating.glb")
	mbndWriteTestBoxGLB(t, floatingPath, math3d.Vec3{X: 0, Y: 1, Z: 0}, math3d.Vec3{X: 2, Y: 5, Z: 2})
	stdout.Reset()
	stderr.Reset()
	if code := Run([]string{
		"meshbounds", floatingPath,
		"-max-extent", "3",
		"-max-radius", "1",
		"-require-grounded",
		"-json",
	}, nil, &stdout, &stderr); code != ExitFailed {
		t.Fatalf("meshbounds gate fail exit=%d, want %d; stdout=%s stderr=%s", code, ExitFailed, stdout.String(), stderr.String())
	}
	var failDoc mbndResult
	if err := json.Unmarshal(stdout.Bytes(), &failDoc); err != nil {
		t.Fatalf("unmarshal fail json: %v\n%s", err, stdout.String())
	}
	if failDoc.OK || failDoc.Pass || len(failDoc.Violations) != 3 || failDoc.Error == "" {
		t.Fatalf("unexpected fail doc: %+v", failDoc)
	}
}

func TestMeshBoundsCLIUsageErrors(t *testing.T) {
	dir := t.TempDir()
	inPath := filepath.Join(dir, "crate.glb")
	mbndWriteTestBoxGLB(t, inPath, math3d.Vec3{X: 0, Y: 0, Z: 0}, math3d.Vec3{X: 1, Y: 1, Z: 1})

	cases := [][]string{
		{"meshbounds"},
		{"meshbounds", inPath, inPath},
		{"meshbounds", inPath, "-ground-tol", "-0.1"},
		{"meshbounds", inPath, "-ground-tol", "NaN"},
		{"meshbounds", inPath, "-max-extent", "-1"},
		{"meshbounds", inPath, "-max-radius", "Inf"},
	}
	for _, args := range cases {
		var stdout, stderr bytes.Buffer
		if code := Run(args, nil, &stdout, &stderr); code != ExitUsage {
			t.Fatalf("args %v: got exit %d, want ExitUsage (%d); stderr=%s", args, code, ExitUsage, stderr.String())
		}
	}
}
